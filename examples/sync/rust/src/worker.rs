//! Worker that demonstrates cross-process synchronization using ZeroSHM
//! mutex and barrier primitives.
//!
//! Opens the shared memory segment created by the coordinator and performs
//! 3 phases of work: lock mutex, increment counter, unlock mutex, wait at
//! barrier. The worker ID is passed as the first command-line argument.

use std::env;
use std::process;

use zeroshm::{Array, Barrier, Memory, Mutex};

const SEGMENT_NAME: &str = "/zeroshm_sync";
const NUM_PHASES: usize = 3;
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

    // Open shared memory segment (read-write, required for mutex and barrier)
    let mem = Memory::open(SEGMENT_NAME, MAX_ENTRIES)
        .unwrap_or_else(|e| {
            eprintln!("Worker {}: failed to open memory: {}", worker_id, e);
            process::exit(1);
        });

    // Open mutex
    let mtx = Mutex::open(&mem, "mutex").unwrap_or_else(|e| {
        eprintln!("Worker {}: failed to open mutex: {}", worker_id, e);
        process::exit(1);
    });

    // Open barrier
    let barrier = Barrier::open(&mem, "barrier").unwrap_or_else(|e| {
        eprintln!("Worker {}: failed to open barrier: {}", worker_id, e);
        process::exit(1);
    });

    // Open counter array
    let counters: Array<i64> = Array::open(&mem, "counters").unwrap_or_else(|e| {
        eprintln!("Worker {}: failed to open counter array: {}", worker_id, e);
        process::exit(1);
    });

    println!("Worker {}: started", worker_id);

    // Perform 3 phases
    for phase in 0..NUM_PHASES {
        // Acquire mutex before writing to counter
        let guard = mtx.lock().unwrap_or_else(|e| {
            eprintln!("Worker {}: failed to lock mutex: {}", worker_id, e);
            process::exit(1);
        });

        // Increment counter under mutex protection
        let current = counters.get(worker_id);
        counters.set(worker_id, current + 1);

        // Release mutex (guard drops here)
        drop(guard);

        // Wait at barrier - all workers must complete this phase
        barrier.wait().unwrap_or_else(|e| {
            eprintln!("Worker {}: failed to wait at barrier: {}", worker_id, e);
            process::exit(1);
        });

        println!("Worker {}: completed phase {}", worker_id, phase);
    }

    println!("Worker {}: finished all phases", worker_id);
}
