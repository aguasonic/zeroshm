//! Service that demonstrates ZeroSHM's Future and Lazy primitives in a
//! computation service scenario.
//!
//! Future demo:
//!   - Opens the queue and 3 futures created by the client
//!   - Reads computation requests from the queue
//!   - Computes each result (sum of 1..N) and sets the corresponding future
//!
//! Lazy demo:
//!   - Opens the lazy value created by the client
//!   - Tries to force the computation (may win or lose the race with the
//!     client process)
//!   - If it wins, it computes Fibonacci(30); if it loses, it gets the cached
//!     result

use std::process;
use std::sync::Arc;
use std::thread;
use std::time::Duration;

use zeroshm::{Future, Lazy, Memory, Queue};

const SEGMENT_NAME: &str = "/zeroshm_codata_async";
const MAX_ENTRIES: usize = 128;
const QUEUE_NAME: &str = "requests";
const NUM_FUTURES: usize = 3;
const LAZY_NAME: &str = "fibonacci";

/// Computes the sum of integers from 1 to N.
fn sum1to_n(n: i64) -> i64 {
    n * (n + 1) / 2
}

/// Computes the Nth Fibonacci number iteratively.
fn fibonacci(n: i64) -> i64 {
    if n <= 0 {
        return 0;
    }
    if n == 1 {
        return 1;
    }
    let mut a: i64 = 0;
    let mut b: i64 = 1;
    for _i in 2..=n {
        let temp = a + b;
        a = b;
        b = temp;
    }
    b
}

fn main() {
    println!("=== ZeroSHM Codata Async: Rust Service ===");

    // Wait for the client to create the shared memory segment and structures
    // Retry every 100ms for up to 10 seconds
    let mut mem: Option<Memory> = None;
    let mut queue: Option<Queue<i64>> = None;
    let mut futures: Option<Vec<Future<i64>>> = None;
    let mut lazy: Option<Lazy<i64>> = None;
    let mut success = false;

    for _attempt in 0..100 {
        // Try to open shared memory segment
        match Memory::open(SEGMENT_NAME, MAX_ENTRIES) {
            Ok(m) => mem = Some(m),
            Err(_) => {
                mem = None;
                thread::sleep(Duration::from_millis(100));
                continue;
            }
        }
        let mem_ref = mem.as_ref().unwrap();

        // Try to open queue for computation requests
        match Queue::open(mem_ref, QUEUE_NAME) {
            Ok(q) => queue = Some(q),
            Err(_) => {
                queue = None;
                thread::sleep(Duration::from_millis(100));
                continue;
            }
        }

        // Try to open 3 futures
        let mut opened_futures: Vec<Future<i64>> = Vec::new();
        let mut all_opened = true;
        for i in 0..NUM_FUTURES {
            let name = format!("future_{}", i);
            match Future::<i64>::open(mem_ref, &name) {
                Ok(f) => opened_futures.push(f),
                Err(_) => {
                    all_opened = false;
                    break;
                }
            }
        }
        if !all_opened {
            futures = None;
            thread::sleep(Duration::from_millis(100));
            continue;
        }
        futures = Some(opened_futures);

        // Try to open lazy value
        match Lazy::open(mem_ref, LAZY_NAME) {
            Ok(l) => lazy = Some(l),
            Err(_) => {
                lazy = None;
                thread::sleep(Duration::from_millis(100));
                continue;
            }
        }

        // All structures opened successfully
        success = true;
        break;
    }

    if !success {
        eprintln!("Failed to open shared memory structures after 10 seconds");
        process::exit(1);
    }

    let _mem = mem.unwrap();
    let queue = queue.unwrap();
    let futures = futures.unwrap();
    let lazy = lazy.unwrap();

    println!("Service: opened shared memory with queue, 3 futures, and lazy value");

    // Start a thread to force the lazy computation (race with the client)
    // This demonstrates that only one process actually computes the value
    let lazy_arc = Arc::new(lazy);
    let lazy_clone = Arc::clone(&lazy_arc);
    let lazy_thread = thread::spawn(move || {
        let start = std::time::Instant::now();
        let result = lazy_clone.get_or_init(|| {
            println!("Service: computing Fibonacci(30)...");
            // Simulate an expensive computation
            thread::sleep(Duration::from_millis(100));
            fibonacci(30)
        });
        let elapsed = start.elapsed();
        println!("Service: got lazy result={} (elapsed={:?})", result, elapsed);
    });

    // Future demo: read requests from the queue and process them
    println!("Service: waiting for computation requests...");
    for i in 0..NUM_FUTURES {
        // Read a request from the queue
        let n = queue
            .pop()
            .unwrap_or_else(|e| {
                eprintln!("Service: failed to pop request {}: {}", i, e);
                process::exit(1);
            });

        println!("Service: received request {}: sum(1..{})", i, n);

        // Simulate some computation time
        thread::sleep(Duration::from_millis(50));

        // Compute the result
        let result = sum1to_n(n);

        // Set the future with the result
        if !futures[i].set_value(result) {
            eprintln!("Service: failed to set future {}", i);
            process::exit(1);
        }
        println!("Service: computed result {}: sum(1..{}) = {}", i, n, result);
    }

    // Wait for the lazy thread to finish
    thread::sleep(Duration::from_millis(500));
    lazy_thread.join().unwrap();

    println!("Service: all requests processed!");

    // Wait a bit for the client to finish reading before cleaning up
    thread::sleep(Duration::from_secs(3));

    println!("Service: exiting");
}
