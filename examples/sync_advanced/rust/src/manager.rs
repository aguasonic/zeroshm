//! Manager that demonstrates advanced cross-process synchronization using
//! ZeroSHM primitives: semaphore, latch, once, event, and signal.
//!
//! Creates a shared memory segment containing:
//!   - A semaphore (count=3) limiting concurrent "connections"
//!   - A latch (count=5) that the manager waits on until all workers complete
//!   - A once flag ensuring initialization happens exactly once
//!   - An event (manual-reset) for shutdown signaling
//!   - A signal for "work available" notification
//!   - A task counter array (one slot per worker)
//!   - A total tasks counter
//!
//! Spawns 5 worker processes, each performing 3 tasks. After all workers
//! complete (latch reaches zero), the manager signals the shutdown event
//! and verifies the results.

use std::env;
use std::path::PathBuf;
use std::process::Command;
use std::sync::mpsc;
use std::thread;

use zeroshm::{Array, Event, EventMode, Latch, Memory, Once, Semaphore, Signal};

const SEGMENT_NAME: &str = "/zeroshm_sync_advanced";
const NUM_WORKERS: usize = 5;
const NUM_TASKS: usize = 3;
const MEMORY_SIZE: usize = 64 * 1024; // 64KB
const MAX_ENTRIES: usize = 64;
const SEMAPHORE_CAP: i32 = 3;

fn main() {
    // Create shared memory segment
    let mem =
        Memory::create(SEGMENT_NAME, MEMORY_SIZE, MAX_ENTRIES).expect("failed to create memory");

    // Create semaphore (count=3) to limit concurrent connections
    let _sem = Semaphore::new(&mem, "semaphore", SEMAPHORE_CAP, SEMAPHORE_CAP)
        .expect("failed to create semaphore");

    // Create latch (count=5) - manager waits until all 5 workers complete
    let latch = Latch::new(&mem, "latch", NUM_WORKERS as i32).expect("failed to create latch");

    // Create once flag for idempotent initialization
    let _once = Once::new(&mem, "once").expect("failed to create once flag");

    // Create event (manual-reset) for shutdown signal
    let event = Event::new(&mem, "event", EventMode::ManualReset).expect("failed to create event");

    // Create signal for "work available" notification
    let work_signal: Signal<i32> =
        Signal::new(&mem, "work_signal", 0).expect("failed to create work signal");

    // Create task counter array (one slot per worker)
    let task_counts: Array<i64> =
        Array::new(&mem, "task_counts", NUM_WORKERS).expect("failed to create task counter array");

    // Create total tasks counter
    let total_tasks: Array<i64> =
        Array::new(&mem, "total_tasks", 1).expect("failed to create total tasks counter");

    println!(
        "Manager: created shared memory with semaphore({}), latch({}), once, event, signal, task_counts({}), total_tasks",
        SEMAPHORE_CAP, NUM_WORKERS, NUM_WORKERS
    );

    // Signal work available (set signal to 1)
    work_signal.set(1).expect("failed to set work signal");
    println!("Manager: signaled work available");

    // Find the worker binary path
    let worker_path = find_worker_path().expect("failed to find worker binary");
    println!("Manager: worker binary at {}", worker_path.display());

    // Spawn worker processes
    let mut children = Vec::new();
    let (tx, rx) = mpsc::channel();

    for i in 0..NUM_WORKERS {
        let tx = tx.clone();
        let worker_path = worker_path.clone();

        let handle = thread::spawn(move || {
            let status = Command::new(&worker_path)
                .arg(i.to_string())
                .status()
                .unwrap_or_else(|e| {
                    tx.send((i, Err(format!("failed to spawn worker {}: {}", i, e))))
                        .unwrap();
                    std::process::exit(1);
                });

            if status.success() {
                tx.send((i, Ok(()))).unwrap();
            } else {
                let code = status.code().unwrap_or(-1);
                tx.send((i, Err(format!("worker {} exited with code {}", i, code))))
                    .unwrap();
            }
        });

        children.push(handle);
    }

    // Wait for all workers to complete
    drop(tx); // Close the sender so rx iteration ends
    let mut all_success = true;
    for result in rx {
        match result.1 {
            Ok(()) => println!("Worker {} completed", result.0),
            Err(e) => {
                eprintln!("Worker failed: {}", e);
                all_success = false;
            }
        }
    }

    for handle in children {
        handle.join().unwrap();
    }

    if !all_success {
        eprintln!("Some workers failed");
        let _ = mem.unlink();
        std::process::exit(1);
    }

    println!("All workers completed successfully");

    // Wait on latch (should already be at 0, but demonstrate the wait)
    latch.wait().expect("failed to wait on latch");
    println!("Manager: latch reached zero, all workers finished their tasks");

    // Signal shutdown event (workers would check this before each task)
    event.signal().expect("failed to signal event");
    println!("Manager: signaled shutdown event");

    // Verify results
    println!("\nTask counts per worker:");
    let mut test_passed = true;
    for i in 0..NUM_WORKERS {
        let val = task_counts.get(i);
        println!("  worker[{}] = {} (expected {})", i, val, NUM_TASKS);
        if val != NUM_TASKS as i64 {
            test_passed = false;
        }
    }

    let total = total_tasks.get(0);
    println!("  total = {} (expected {})", total, NUM_WORKERS * NUM_TASKS);
    if total != (NUM_WORKERS * NUM_TASKS) as i64 {
        test_passed = false;
    }

    // Clean up
    let _ = mem.unlink();

    if test_passed {
        println!("\nAdvanced sync primitives test PASSED!");
    } else {
        println!("\nAdvanced sync primitives test FAILED!");
        std::process::exit(1);
    }
}

/// Finds the worker binary. Checks the same directory as the current
/// executable, then looks for it in the target directory.
fn find_worker_path() -> Result<PathBuf, String> {
    // Get the directory of the current executable
    let exe = env::current_exe().map_err(|e| format!("failed to get executable path: {}", e))?;
    let exe_dir = exe.parent().ok_or("failed to get executable directory")?;

    // Check same directory first
    let worker_same_dir = exe_dir.join("worker");
    if worker_same_dir.exists() {
        return Ok(worker_same_dir);
    }

    // Check in debug/release target directories
    for target_dir in ["debug", "release"] {
        let target_path = exe_dir
            .parent()
            .and_then(|p| p.parent())
            .map(|p| p.join("target").join(target_dir).join("worker"));
        if let Some(path) = target_path {
            if path.exists() {
                return Ok(path);
            }
        }
    }

    // Check current working directory
    let cwd_worker = env::current_dir()
        .map_err(|e| format!("failed to get cwd: {}", e))?
        .join("worker");
    if cwd_worker.exists() {
        return Ok(cwd_worker);
    }

    Err(format!(
        "worker binary not found in {} or target directories",
        exe_dir.display()
    ))
}
