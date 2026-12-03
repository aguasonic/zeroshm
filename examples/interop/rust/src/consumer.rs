// Consumer opens a shared memory segment created by a Go producer, reads
// temperature readings from an array, and verifies the data. This demonstrates
// that Rust can read data produced by Go from the same shared memory segment.
use std::process::exit;
use std::thread::sleep;
use std::time::Duration;

use zeroshm::{Array, Memory, Queue};

fn main() {
    println!("=== ZeroSHM Interop: Rust Consumer ===");

    let shm_name = "/zeroshm_interop";
    let array_name = "temperatures";
    let queue_name = "events";

    // Wait for the Go producer to create the shared memory
    // Note: We use read-write mode (not read-only) because the queue's pop
    // operation needs to update the head pointer. The array is read-only in
    // practice (we only read from it), but the memory mapping must allow
    // writes for the queue to function.
    println!("Waiting for Go producer to create shared memory...");
    let mem = loop {
        match Memory::open(shm_name, 64) {
            Ok(m) => break m,
            Err(_) => sleep(Duration::from_millis(100)),
        }
    };
    println!("Opened shared memory.");

    // Open the temperature array
    let arr: Array<f64> = match Array::open(&mem, array_name) {
        Ok(a) => a,
        Err(e) => {
            eprintln!("Failed to open array: {}", e);
            exit(1);
        }
    };
    println!(
        "Opened array '{}' with capacity {}.",
        array_name,
        arr.capacity()
    );

    // Open the event queue
    let q: Queue<i64> = match Queue::open(&mem, queue_name) {
        Ok(queue) => queue,
        Err(e) => {
            eprintln!("Failed to open queue: {}", e);
            exit(1);
        }
    };

    // Wait for the completion signal from the queue
    println!("Waiting for completion signal...");
    loop {
        match q.try_pop() {
            Ok(Some(ts)) => {
                if ts == -1 {
                    println!("Received completion signal.");
                    break;
                }
            }
            Ok(None) => {
                sleep(Duration::from_millis(50));
            }
            Err(e) => {
                eprintln!("Queue error: {}", e);
                sleep(Duration::from_millis(50));
            }
        }
    }

    // Read and print all temperature values from the array
    println!("\nReading temperatures from array:");
    let mut sum = 0.0f64;
    for i in 0..arr.capacity() {
        let temp = arr.get(i);
        sum += temp;
        println!("  arr[{}] = {}C", i, temp);
    }

    if arr.capacity() > 0 {
        let avg = sum / arr.capacity() as f64;
        println!("\nAverage temperature: {:.2}C", avg);
    }

    // Verify the data matches what the Go producer wrote
    println!("\nVerifying data matches Go producer output:");
    let mut all_ok = true;
    for i in 0..arr.capacity() {
        let expected = 20.0 + (i as f64) * 0.5;
        let actual = arr.get(i);
        if (actual - expected).abs() < 0.001 {
            println!("  arr[{}] = {} (expected {}) [OK]", i, actual, expected);
        } else {
            println!(
                "  arr[{}] = {} (expected {}) [MISMATCH]",
                i, actual, expected
            );
            all_ok = false;
        }
    }

    if all_ok {
        println!("\nCross-language interop test PASSED!");
    } else {
        println!("\nCross-language interop test FAILED!");
        exit(1);
    }

    println!("Rust consumer done.");
}
