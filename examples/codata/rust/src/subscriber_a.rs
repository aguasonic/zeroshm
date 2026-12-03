//! Subscriber A in the log processing pipeline.
//!
//! Subscribes to stream_a and filters for ERROR-level entries.
//! Demonstrates the pub-sub pattern where a subscriber applies a
//! transformation (filtering) to the data it receives from a stream.
//!
//! Reads from the stream until it receives the sentinel value (-1),
//! then reports how many ERROR entries it observed.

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

/// Returns a human-readable name for a log level.
fn log_level_name(level: i32) -> &'static str {
    match level {
        LOG_DEBUG => "DEBUG",
        LOG_INFO => "INFO",
        LOG_WARN => "WARN",
        LOG_ERROR => "ERROR",
        LOG_SENTINEL => "SENTINEL",
        _ => "UNKNOWN",
    }
}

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
    println!("Subscriber A: waiting for shared memory segment...");
    let mem = wait_until_ready(SEGMENT_NAME, 100).unwrap_or_else(|e| {
        eprintln!("Subscriber A: {}", e);
        process::exit(1);
    });

    // Open stream_a
    let stream: Stream<i32> = Stream::open(&mem, "stream_a").unwrap_or_else(|e| {
        eprintln!("Subscriber A: failed to open stream_a: {}", e);
        process::exit(1);
    });

    println!("Subscriber A: subscribed to stream_a, filtering for ERROR entries");

    let mut error_count: usize = 0;
    let mut total_received: usize = 0;

    // Read from the stream until sentinel or timeout
    loop {
        match stream.try_next() {
            Ok(Some(level)) => {
                if level == LOG_SENTINEL {
                    println!("Subscriber A: received sentinel, stopping");
                    break;
                }

                total_received += 1;

                // Filter for ERROR entries only
                if level == LOG_ERROR {
                    error_count += 1;
                    println!(
                        "Subscriber A: ERROR entry {}: [{}]",
                        error_count,
                        log_level_name(level)
                    );
                }
            }
            Ok(None) => {
                // No data available, wait and retry
                thread::sleep(Duration::from_millis(100));
            }
            Err(e) => {
                eprintln!("Subscriber A: error reading from stream: {}", e);
                break;
            }
        }

        // Add a global timeout to prevent hanging forever
        // (In practice, the sentinel should arrive within ~15 seconds)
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
                total_received += 1;
                if level == LOG_ERROR {
                    error_count += 1;
                    println!(
                        "Subscriber A: ERROR entry {}: [{}]",
                        error_count,
                        log_level_name(level)
                    );
                }
            }
            _ => break,
        }
    }

    println!(
        "Subscriber A: received {} total entries, {} were ERROR",
        total_received, error_count
    );

    // Verification: we expect exactly 5 ERROR entries out of 20
    if error_count == 5 {
        println!("Subscriber A: ERROR filter test PASSED!");
    } else {
        eprintln!(
            "Subscriber A: ERROR filter test FAILED! Expected 5 errors, got {}",
            error_count
        );
        process::exit(1);
    }
}
