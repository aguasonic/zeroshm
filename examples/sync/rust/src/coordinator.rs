//! Coordinator that demonstrates cross-process synchronization using ZeroSHM
//! mutex and barrier primitives.
//!
//! Creates a shared memory segment containing a mutex, barrier (4 participants),
//! and counter array (4 slots). Spawns 4 worker processes, waits for them to
//! complete, then verifies the final counter values.

use std::env;
use std::path::PathBuf;
use std::process::Command;
use std::sync::mpsc;
use std::thread;

use zeroshm::{Array, Barrier, Memory, Mutex};

const SEGMENT_NAME: &str = "/zeroshm_sync";
const NUM_WORKERS: usize = 4;
const NUM_PHASES: usize = 3;
const MEMORY_SIZE: usize = 64 * 1024; // 64KB
const MAX_ENTRIES: usize = 64;

fn main() {
    // Create shared memory segment
    let mem =
        Memory::create(SEGMENT_NAME, MEMORY_SIZE, MAX_ENTRIES).expect("failed to create memory");

    // Create mutex
    let mtx = Mutex::new(&mem, "mutex").expect("failed to create mutex");
    let _ = mtx;

    // Create barrier with NUM_WORKERS participants
    let barrier =
        Barrier::new(&mem, "barrier", NUM_WORKERS as i32).expect("failed to create barrier");
    let _ = barrier;

    // Create counter array with NUM_WORKERS slots
    let counters: Array<i64> =
        Array::new(&mem, "counters", NUM_WORKERS).expect("failed to create counter array");

    println!(
        "Coordinator: created shared memory with mutex, barrier({}), and counter array({})",
        NUM_WORKERS, NUM_WORKERS
    );

    // Find the worker binary path
    let worker_path = find_worker_path().expect("failed to find worker binary");
    println!("Coordinator: worker binary at {}", worker_path.display());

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

    // Verify final counter values
    println!("\nFinal counter values:");
    let mut test_passed = true;
    for i in 0..NUM_WORKERS {
        let val = counters.get(i);
        println!("  counters[{}] = {} (expected {})", i, val, NUM_PHASES);
        if val != NUM_PHASES as i64 {
            test_passed = false;
        }
    }

    // Clean up
    let _ = mem.unlink();

    if test_passed {
        println!("\nSync primitives test PASSED!");
    } else {
        println!("\nSync primitives test FAILED!");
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
