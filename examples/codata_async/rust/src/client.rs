//! Client that demonstrates ZeroSHM's Future and Lazy primitives in a
//! computation service scenario.
//!
//! Future demo:
//!   - Creates a shared memory segment with a queue and 3 futures
//!   - Submits 3 computation requests (sum of 1..N) via the queue
//!   - Waits on each future and prints the result
//!
//! Lazy demo:
//!   - Creates a lazy value for an expensive computation (Fibonacci(30))
//!   - Tries to force the computation (may win or lose the race with the
//!     service process)
//!   - Reads and prints the cached result

use std::process;
use std::sync::Arc;
use std::thread;
use std::time::Duration;

use zeroshm::{Future, Lazy, Memory, Queue};

const SEGMENT_NAME: &str = "/zeroshm_codata_async";
const MEMORY_SIZE: usize = 1024 * 1024; // 1MB
const MAX_ENTRIES: usize = 128;
const QUEUE_NAME: &str = "requests";
const QUEUE_CAPACITY: usize = 32;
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
    println!("=== ZeroSHM Codata Async: Rust Client ===");

    // Create shared memory segment (Memory::create handles existing segments)
    let mem = Memory::create(SEGMENT_NAME, MEMORY_SIZE, MAX_ENTRIES)
        .unwrap_or_else(|e| {
            eprintln!("Failed to create memory: {}", e);
            process::exit(1);
        });

    // Create queue for computation requests
    let queue: Queue<i64> = Queue::new(&mem, QUEUE_NAME, QUEUE_CAPACITY)
        .unwrap_or_else(|e| {
            eprintln!("Failed to create queue: {}", e);
            process::exit(1);
        });

    // Create 3 futures for the 3 computations
    let futures: Vec<Future<i64>> = (0..NUM_FUTURES)
        .map(|i| {
            let name = format!("future_{}", i);
            Future::<i64>::new(&mem, &name).unwrap_or_else(|e| {
                eprintln!("Failed to create future {}: {}", name, e);
                process::exit(1);
            })
        })
        .collect();

    // Create lazy value for Fibonacci computation
    let lazy: Lazy<i64> = Lazy::new(&mem, LAZY_NAME)
        .unwrap_or_else(|e| {
            eprintln!("Failed to create lazy: {}", e);
            process::exit(1);
        });

    println!("Client: created shared memory with queue, 3 futures, and lazy value");

    // Start a thread to force the lazy computation (race with the service)
    // This demonstrates that only one process actually computes the value
    let lazy_arc = Arc::new(lazy);
    let lazy_clone = Arc::clone(&lazy_arc);
    let lazy_thread = thread::spawn(move || {
        let start = std::time::Instant::now();
        let result = lazy_clone.get_or_init(|| {
            println!("Client: computing Fibonacci(30)...");
            // Simulate an expensive computation
            thread::sleep(Duration::from_millis(100));
            fibonacci(30)
        });
        let elapsed = start.elapsed();
        println!("Client: got lazy result={} (elapsed={:?})", result, elapsed);
    });

    // Future demo: submit 3 computation requests
    // Each request is the N value for "sum of 1..N"
    let requests = [10i64, 100, 1000];
    println!("Client: submitting computation requests...");
    for (i, &n) in requests.iter().enumerate() {
        queue
            .push(n)
            .unwrap_or_else(|e| {
                eprintln!("Client: failed to push request {}: {}", i, e);
                process::exit(1);
            });
        println!("Client: submitted request {}: sum(1..{})", i, n);
    }

    // Wait for the service to process all requests
    // The service will set each future when it completes a computation
    println!("Client: waiting for computation results...");
    for (i, f) in futures.iter().enumerate() {
        let result = f
            .get()
            .unwrap_or_else(|e| {
                eprintln!("Client: failed to get result for request {}: {}", i, e);
                process::exit(1);
            });
        let expected = sum1to_n(requests[i]);
        let status = if result == expected { "OK" } else { "MISMATCH" };
        println!(
            "Client: result {}: sum(1..{}) = {} (expected {}) [{}]",
            i, requests[i], result, expected, status
        );
    }

    // Wait for the lazy thread to finish
    thread::sleep(Duration::from_millis(500));
    lazy_thread.join().unwrap();

    // Read the lazy value directly (should be cached now)
    let result = lazy_arc
        .get()
        .unwrap_or_else(|e| {
            eprintln!("Client: failed to get lazy value: {}", e);
            process::exit(1);
        });
    let expected_fib = fibonacci(30);
    let status = if result == expected_fib { "OK" } else { "MISMATCH" };
    println!(
        "Client: lazy Fibonacci(30) = {} (expected {}) [{}]",
        result, expected_fib, status
    );

    println!("Client: all computations completed successfully!");

    // Wait a bit for the service to finish before cleaning up
    thread::sleep(Duration::from_secs(2));

    println!("Client: exiting and cleaning up shared memory");
    // Explicitly drop futures and queue before unlinking memory
    drop(futures);
    drop(queue);
    drop(lazy_arc);
    let _ = mem.unlink();
}
