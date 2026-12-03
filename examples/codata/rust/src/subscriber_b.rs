//! Subscriber B in the log processing pipeline.
//!
//! Subscribes to stream_b and counts all entries it receives.
//! Demonstrates the pub-sub pattern where a subscriber performs an
//! aggregation (counting) over the data it receives from a stream.
//!
//! Reads from the stream until it receives the sentinel value (-1),
//! then reports the total count. Expects exactly 20 entries.

use std::collections::HashMap;
use std::process;
use std::thread;
use std::time::Duration;

use zeroshm::{Memory, Stream};

const SEGMENT_NAME: &str = "/zeroshm_codata";
const MAX_ENTRIES: usize = 128;

// Log levels
const LOG_DEBUG: i32 = 0;
const LOG_INFO: i32 = 1;
const LOG_WARN: i32 = 2;
const LOG_ERROR: i32 = 3;

// Sentinel value indicating end of stream
const LOG_SENTINEL: i32 = -1;

const EXPECTED_COUNT: usize = 20;

/// Waits for the shared memory segment to become available.
fn wait_until_ready(name: &str, max_retries: usize) -> Result<Memory, Box<dyn std::error::Error>> {
    for _ in 0..max_retries {
        match Memory::open(name, MAX_ENTRIES) {
            Ok(mem) => return Ok(mem),
            Err(_) => thread::sleep(Duration::from_millis(200)),
        }
    }
    Err(format!(
        "shared memory '{}' not available after {} retries",
        name, max_retries
    )
    .into())
}

fn main() {
    // Wait for the shared memory segment to become available
    println!("Subscriber B: waiting for shared memory segment...");
    let mem = wait_until_ready(SEGMENT_NAME, 100).unwrap_or_else(|e| {
        eprintln!("Subscriber B: {}", e);
        process::exit(1);
    });

    // Open stream_b
    let stream: Stream<i32> = Stream::open(&mem, "stream_b").unwrap_or_else(|e| {
        eprintln!("Subscriber B: failed to open stream_b: {}", e);
        process::exit(1);
    });

    println!("Subscriber B: subscribed to stream_b, counting all entries");

    let mut count: usize = 0;
    let mut level_counts: HashMap<i32, usize> = HashMap::new();

    // Read from the stream until sentinel or timeout
    loop {
        match stream.try_next() {
            Ok(Some(level)) => {
                if level == LOG_SENTINEL {
                    println!("Subscriber B: received sentinel, stopping");
                    break;
                }

                count += 1;
                *level_counts.entry(level).or_insert(0) += 1;
            }
            Ok(None) => {
                // No data available, wait and retry
                thread::sleep(Duration::from_millis(100));
            }
            Err(e) => {
                eprintln!("Subscriber B: error reading from stream: {}", e);
                break;
            }
        }
    }

    // Add a final wait to ensure we don't exit before all data arrives
    thread::sleep(Duration::from_secs(2));

    // Do a final drain
    loop {
        match stream.try_next() {
            Ok(Some(level)) => {
                if level == LOG_SENTINEL {
                    break;
                }
                count += 1;
                *level_counts.entry(level).or_insert(0) += 1;
            }
            _ => break,
        }
    }

    let debug = *level_counts.get(&LOG_DEBUG).unwrap_or(&0);
    let info = *level_counts.get(&LOG_INFO).unwrap_or(&0);
    let warn = *level_counts.get(&LOG_WARN).unwrap_or(&0);
    let error = *level_counts.get(&LOG_ERROR).unwrap_or(&0);

    println!("Subscriber B: received {} total entries", count);
    println!(
        "Subscriber B: breakdown: {} DEBUG, {} INFO, {} WARN, {} ERROR",
        debug, info, warn, error
    );

    // Verification: we expect exactly 20 entries
    if count == EXPECTED_COUNT {
        println!("Subscriber B: count test PASSED!");
    } else {
        eprintln!(
            "Subscriber B: count test FAILED! Expected {} entries, got {}",
            EXPECTED_COUNT, count
        );
        process::exit(1);
    }
}
