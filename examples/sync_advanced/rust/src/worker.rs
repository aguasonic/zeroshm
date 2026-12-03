//! Worker that demonstrates advanced cross-process synchronization using
//! ZeroSHM primitives: semaphore, latch, once, event, and signal.
//!
//! Opens the shared memory segment created by the manager and performs 3
//! tasks: ensures initialization happens once, waits for work signal,
//! performs tasks under semaphore protection, counts down the latch.
//!
//! The worker ID is passed as the first command-line argument.

use std::env;
use std::process;
use std::time::Duration;

use zeroshm::{Array, Event, Latch, Memory, Once, Semaphore, Signal};

const SEGMENT_NAME: &str = "/zeroshm_sync_advanced";
const NUM_TASKS: usize = 3;
const MAX_ENTRIES: usize = 64;

fn main() {
    let args: Vec<String> = env::args().collect();
    if args.len() < 2 {
        eprintln!("Usage: worker <worker_id>");
        process::exit(1);
    }

    let worker_id: usize = match args[1].parse() {
        Ok(id) => id,
        Err(e) => {
            eprintln!("Invalid worker ID: {}", e);
            process::exit(1);
        }
    };

    // Open shared memory segment (read-write)
    let mem = Memory::open(SEGMENT_NAME, MAX_ENTRIES).unwrap_or_else(|e| {
        eprintln!("Worker {}: failed to open memory: {}", worker_id, e);
        process::exit(1);
    });

    // Open semaphore
    let sem = Semaphore::open(&mem, "semaphore").unwrap_or_else(|e| {
        eprintln!("Worker {}: failed to open semaphore: {}", worker_id, e);
        process::exit(1);
    });

    // Open latch
    let latch = Latch::open(&mem, "latch").unwrap_or_else(|e| {
        eprintln!("Worker {}: failed to open latch: {}", worker_id, e);
        process::exit(1);
    });

    // Open once flag
    let once = Once::open(&mem, "once").unwrap_or_else(|e| {
        eprintln!("Worker {}: failed to open once flag: {}", worker_id, e);
        process::exit(1);
    });

    // Open event (shutdown signal)
    let event = Event::open(&mem, "event").unwrap_or_else(|e| {
        eprintln!("Worker {}: failed to open event: {}", worker_id, e);
        process::exit(1);
    });

    // Open work signal
    let work_signal: Signal<i32> = Signal::open(&mem, "work_signal").unwrap_or_else(|e| {
        eprintln!("Worker {}: failed to open work signal: {}", worker_id, e);
        process::exit(1);
    });

    // Open task counter array
    let task_counts: Array<i64> = Array::open(&mem, "task_counts").unwrap_or_else(|e| {
        eprintln!(
            "Worker {}: failed to open task counter array: {}",
            worker_id, e
        );
        process::exit(1);
    });

    // Open total tasks counter
    let total_tasks: Array<i64> = Array::open(&mem, "total_tasks").unwrap_or_else(|e| {
        eprintln!(
            "Worker {}: failed to open total tasks counter: {}",
            worker_id, e
        );
        process::exit(1);
    });

    println!("Worker {}: started", worker_id);

    // Demonstrate once: only one worker will execute the initialization
    once.call(move || {
        println!("Worker {}: performing one-time initialization", worker_id);
    });

    // Wait for work available signal (version change from 0)
    if !work_signal
        .wait_for_change(0, Duration::from_secs(30))
        .unwrap_or(false)
    {
        eprintln!("Worker {}: timeout waiting for work signal", worker_id);
        process::exit(1);
    }
    println!(
        "Worker {}: work available (signal value={})",
        worker_id,
        work_signal.get().unwrap()
    );

    // Perform tasks
    for task in 0..NUM_TASKS {
        // Check shutdown event before each task
        if event.is_signaled() {
            println!(
                "Worker {}: shutdown event signaled, stopping after {} tasks",
                worker_id, task
            );
            break;
        }

        // Acquire semaphore (limits concurrent access to 3)
        if let Err(e) = sem.acquire() {
            eprintln!("Worker {}: failed to acquire semaphore: {}", worker_id, e);
            process::exit(1);
        }

        // Do work: increment task counters
        task_counts.set(worker_id, task_counts.get(worker_id) + 1);
        total_tasks.set(0, total_tasks.get(0) + 1);

        // Release semaphore
        if let Err(e) = sem.release() {
            eprintln!("Worker {}: failed to release semaphore: {}", worker_id, e);
            process::exit(1);
        }

        println!(
            "Worker {}: completed task {} (semaphore count={})",
            worker_id,
            task,
            sem.count()
        );
    }

    // Count down latch to signal completion
    latch.count_down(1).unwrap_or_else(|e| {
        eprintln!("Worker {}: failed to count down latch: {}", worker_id, e);
        process::exit(1);
    });

    println!("Worker {}: finished", worker_id);
}
