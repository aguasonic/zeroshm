//! Mini job scheduler that demonstrates the composition of multiple ZeroSHM
//! structures in a single program.
//!
//! The scheduler uses:
//!   - Memory: shared memory segment containing all structures
//!   - Queue: job submission queue (MPMC)
//!   - Array: job results storage
//!   - Mutex: protects the results array from concurrent writes
//!   - Barrier: synchronizes workers at startup
//!   - Channel: async completion notifications from workers
//!   - Semaphore: limits concurrent job execution to 4
//!   - Latest: broadcasts scheduler status (idle/processing/completed)
//!
//! Architecture:
//!   Submitter --> Queue --> Workers (Semaphore-limited) --> Results Array
//!                              |
//!                              +--> Channel --> Main (verifies completion)
//!                              +--> Barrier (startup sync)
//!
//! All inter-component communication uses ZeroSHM structures, demonstrating
//! that they can compose into a coherent system even within a single process.

use std::process;
use std::sync::Arc;
use std::thread;
use std::time::Duration;

use zeroshm::{Array, Barrier, Channel, Latest, Memory, Mutex, Queue, Semaphore};

const SEGMENT_NAME: &str = "/zeroshm_kitchen_sink";
const MEMORY_SIZE: usize = 256 * 1024; // 256KB
const MAX_ENTRIES: usize = 128;
const NUM_JOBS: usize = 10;
const NUM_WORKERS: usize = 4;
const QUEUE_CAPACITY: usize = 16 + 4; // 16 jobs + 4 sentinels
const CHANNEL_CAP: usize = 16;
const SEMAPHORE_CAP: usize = 4;

// Sentinel value indicating no more jobs
const JOB_SENTINEL: i64 = -1;

// Scheduler status values (for Latest)
const STATUS_IDLE: i32 = 0;
const STATUS_PROCESSING: i32 = 1;
const STATUS_COMPLETED: i32 = 2;

/// Returns a human-readable name for a scheduler status.
fn status_name(status: i32) -> &'static str {
    match status {
        STATUS_IDLE => "idle",
        STATUS_PROCESSING => "processing",
        STATUS_COMPLETED => "completed",
        _ => "unknown",
    }
}

fn main() {
    println!("=== ZeroSHM Kitchen Sink: Mini Job Scheduler ===");

    // Create shared memory segment
    let mem = Memory::create(SEGMENT_NAME, MEMORY_SIZE, MAX_ENTRIES).unwrap_or_else(|e| {
        eprintln!("Failed to create memory: {}", e);
        process::exit(1);
    });

    // Create Queue for job submissions (MPMC)
    let job_queue: Queue<i64> = Queue::new(&mem, "job_queue", QUEUE_CAPACITY).unwrap_or_else(|e| {
        eprintln!("Failed to create job queue: {}", e);
        process::exit(1);
    });

    // Create Array for job results
    let results: Array<i64> = Array::new(&mem, "results", NUM_JOBS).unwrap_or_else(|e| {
        eprintln!("Failed to create results array: {}", e);
        process::exit(1);
    });

    // Create Mutex to protect results array
    let result_mutex = Mutex::new(&mem, "result_mutex").unwrap_or_else(|e| {
        eprintln!("Failed to create mutex: {}", e);
        process::exit(1);
    });

    // Create Barrier for worker synchronization
    let barrier = Barrier::new(&mem, "worker_barrier", NUM_WORKERS as i32).unwrap_or_else(|e| {
        eprintln!("Failed to create barrier: {}", e);
        process::exit(1);
    });

    // Create Channel for completion notifications
    let done_channel: Channel<i64> = Channel::new(&mem, "done_channel", CHANNEL_CAP)
        .unwrap_or_else(|e| {
            eprintln!("Failed to create channel: {}", e);
            process::exit(1);
        });

    // Create Semaphore to limit concurrent execution
    let semaphore = Semaphore::new(
        &mem,
        "job_semaphore",
        SEMAPHORE_CAP as i32,
        SEMAPHORE_CAP as i32,
    )
    .unwrap_or_else(|e| {
        eprintln!("Failed to create semaphore: {}", e);
        process::exit(1);
    });

    // Create Latest for scheduler status broadcast
    let status: Latest<i32> = Latest::new(&mem, "status", STATUS_IDLE).unwrap_or_else(|e| {
        eprintln!("Failed to create status Latest: {}", e);
        process::exit(1);
    });

    println!(
        "Created shared memory with: Queue({}), Array({}), Mutex, Barrier({}), Channel({}), Semaphore({}), Latest",
        QUEUE_CAPACITY, NUM_JOBS, NUM_WORKERS, CHANNEL_CAP, SEMAPHORE_CAP
    );

    // Set status to processing
    status.set(STATUS_PROCESSING);
    println!("Status: {}", status_name(STATUS_PROCESSING));

    // Wrap structures in Arc for sharing between threads
    let job_queue = Arc::new(job_queue);
    let results = Arc::new(results);
    let result_mutex = Arc::new(result_mutex);
    let barrier = Arc::new(barrier);
    let done_channel = Arc::new(done_channel);
    let semaphore = Arc::new(semaphore);
    let status = Arc::new(status);

    // Spawn submitter thread
    let submitter_queue = Arc::clone(&job_queue);
    let submitter_handle = thread::spawn(move || {
        println!("Submitter: submitting jobs...");
        for job_id in 0..NUM_JOBS {
            submitter_queue.push(job_id as i64).unwrap_or_else(|e| {
                eprintln!("Submitter: failed to push job {}: {}", job_id, e);
                process::exit(1);
            });
            println!("Submitter: submitted job {}", job_id);
            thread::sleep(Duration::from_millis(50)); // Simulate submission delay
        }

        // Push sentinel values to signal workers to exit (one per worker)
        for i in 0..NUM_WORKERS {
            submitter_queue.push(JOB_SENTINEL).unwrap_or_else(|e| {
                eprintln!("Submitter: failed to push sentinel {}: {}", i, e);
                process::exit(1);
            });
        }
        println!("Submitter: all jobs + sentinels submitted");
    });

    // Spawn worker threads
    let mut worker_handles = Vec::new();
    for worker_id in 0..NUM_WORKERS {
        let queue = Arc::clone(&job_queue);
        let results = Arc::clone(&results);
        let mutex = Arc::clone(&result_mutex);
        let barrier = Arc::clone(&barrier);
        let channel = Arc::clone(&done_channel);
        let semaphore = Arc::clone(&semaphore);

        let handle = thread::spawn(move || {
            worker(
                worker_id, &barrier, &queue, &results, &mutex, &semaphore, &channel,
            );
        });
        worker_handles.push(handle);
    }

    // Wait for all jobs to complete by receiving notifications from channel
    println!("Main: waiting for job completions...");
    let mut completed = 0;
    let main_channel = Arc::clone(&done_channel);
    while completed < NUM_JOBS {
        match main_channel.recv() {
            Ok(job_id) => {
                completed += 1;
                println!(
                    "Main: job {} completed (total: {}/{})",
                    job_id, completed, NUM_JOBS
                );
            }
            Err(_) => {
                // Channel might be temporarily empty, wait briefly and retry
                thread::sleep(Duration::from_millis(10));
            }
        }
    }

    // Set status to completed
    status.set(STATUS_COMPLETED);
    println!("Status: {}", status_name(STATUS_COMPLETED));

    // Wait for all threads to finish
    submitter_handle.join().unwrap();
    for handle in worker_handles {
        handle.join().unwrap();
    }

    // Verify results
    println!("\nVerifying results:");
    let mut all_correct = true;
    for i in 0..NUM_JOBS {
        let result = results.get(i);
        let expected = (i as i64) * 2;
        let status_str = if result == expected { "OK" } else { "FAIL" };
        if result != expected {
            all_correct = false;
        }
        println!(
            "  results[{}] = {} (expected {}) [{}]",
            i, result, expected, status_str
        );
    }

    // Clean up
    let _ = mem.unlink();

    if all_correct {
        println!("\nKitchen Sink test PASSED!");
    } else {
        println!("\nKitchen Sink test FAILED!");
        process::exit(1);
    }
}

/// Represents a job processing worker.
fn worker(
    worker_id: usize,
    barrier: &Barrier,
    job_queue: &Queue<i64>,
    results: &Array<i64>,
    result_mutex: &Mutex,
    semaphore: &Semaphore,
    done_channel: &Channel<i64>,
) {
    // Wait at barrier for startup synchronization
    barrier.wait().unwrap_or_else(|e| {
        eprintln!("Worker {}: failed to wait at barrier: {}", worker_id, e);
        process::exit(1);
    });

    println!("Worker {}: started", worker_id);

    let mut jobs_processed = 0;
    loop {
        // Acquire semaphore (limits concurrent execution)
        semaphore.acquire().unwrap_or_else(|e| {
            eprintln!("Worker {}: failed to acquire semaphore: {}", worker_id, e);
            process::exit(1);
        });

        // Try to pop a job from the queue (non-blocking)
        let job = job_queue.try_pop().unwrap_or_else(|e| {
            eprintln!("Worker {}: failed to pop from queue: {}", worker_id, e);
            // Release semaphore before exiting
            let _ = semaphore.release();
            process::exit(1);
        });

        match job {
            None => {
                // Queue empty, wait briefly and retry (jobs may still be arriving)
                let _ = semaphore.release();
                thread::sleep(Duration::from_millis(10));
                continue;
            }
            Some(job_id) if job_id == JOB_SENTINEL => {
                // Release semaphore and exit
                let _ = semaphore.release();
                break;
            }
            Some(job_id) => {
                // Process the job: result = jobID * 2
                let result = job_id * 2;

                // Write result to array under mutex protection
                let guard = result_mutex.lock().unwrap_or_else(|e| {
                    eprintln!("Worker {}: failed to lock mutex: {}", worker_id, e);
                    process::exit(1);
                });
                results.set(job_id as usize, result);
                drop(guard);

                // Release semaphore
                semaphore.release().unwrap_or_else(|e| {
                    eprintln!("Worker {}: failed to release semaphore: {}", worker_id, e);
                    process::exit(1);
                });

                // Notify completion via channel
                done_channel.send(job_id).unwrap_or_else(|e| {
                    eprintln!(
                        "Worker {}: failed to send completion notification: {}",
                        worker_id, e
                    );
                    process::exit(1);
                });

                jobs_processed += 1;
                println!(
                    "Worker {}: processed job {} (result={})",
                    worker_id, job_id, result
                );
            }
        }
    }

    println!(
        "Worker {}: finished (processed {} jobs)",
        worker_id, jobs_processed
    );
}
