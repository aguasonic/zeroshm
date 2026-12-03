//! Consumer that demonstrates ZeroSHM's Channel and Stream primitives in a
//! log processing pipeline.
//!
//! Opens the shared memory segment created by the producer, reads log
//! entries from the buffered channel, and publishes each entry to two
//! separate streams (fan-out). This demonstrates how a single data source
//! can be distributed to multiple subscribers.
//!
//! Upon receiving the sentinel value (-1) from the channel, the consumer
//! forwards the sentinel to both streams to signal subscribers that no
//! more data will arrive, then exits.

use std::process;
use std::thread;
use std::time::Duration;

use zeroshm::{Channel, Memory, Stream};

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
    for i in 0..max_retries {
        match Memory::open(name, MAX_ENTRIES) {
            Ok(mem) => return Ok(mem),
            Err(_) => {
                thread::sleep(Duration::from_millis(200));
                let _ = i;
            }
        }
    }
    Err(format!(
        "shared memory '{}' not available after {} retries",
        name, max_retries
    )
    .into())
}

fn main() {
    // Wait for the producer to create the shared memory segment
    println!("Consumer: waiting for shared memory segment...");
    let mem = wait_until_ready(SEGMENT_NAME, 50).unwrap_or_else(|e| {
        eprintln!("Consumer: {}", e);
        process::exit(1);
    });

    // Open the channel
    let channel: Channel<i32> = Channel::open(&mem, "log_channel").unwrap_or_else(|e| {
        eprintln!("Consumer: failed to open channel: {}", e);
        process::exit(1);
    });

    // Open both streams
    let stream_a: Stream<i32> = Stream::open(&mem, "stream_a").unwrap_or_else(|e| {
        eprintln!("Consumer: failed to open stream_a: {}", e);
        process::exit(1);
    });

    let stream_b: Stream<i32> = Stream::open(&mem, "stream_b").unwrap_or_else(|e| {
        eprintln!("Consumer: failed to open stream_b: {}", e);
        process::exit(1);
    });

    println!("Consumer: connected to channel and streams");

    // Read from channel and fan out to both streams
    let mut count: usize = 0;
    loop {
        // Use recv_timeout to avoid infinite blocking
        match channel.recv_timeout(Duration::from_secs(5)) {
            Ok(Some(level)) => {
                if level == LOG_SENTINEL {
                    println!("Consumer: received sentinel from channel");
                    // Forward sentinel to both streams
                    if let Err(e) = stream_a.emit(LOG_SENTINEL) {
                        eprintln!("Consumer: failed to emit sentinel to stream_a: {}", e);
                    }
                    if let Err(e) = stream_b.emit(LOG_SENTINEL) {
                        eprintln!("Consumer: failed to emit sentinel to stream_b: {}", e);
                    }
                    println!("Consumer: sent sentinel to both streams");
                    break;
                }

                // Emit to both streams (fan-out)
                if let Err(e) = stream_a.emit(level) {
                    eprintln!("Consumer: failed to emit to stream_a: {}", e);
                }
                if let Err(e) = stream_b.emit(level) {
                    eprintln!("Consumer: failed to emit to stream_b: {}", e);
                }

                count += 1;
                println!(
                    "Consumer: published entry {:2} [{}] to both streams",
                    count,
                    log_level_name(level)
                );
            }
            Ok(None) => {
                // Timeout - check if channel is empty and no more data coming
                println!("Consumer: channel timeout, checking for more data...");
                // Try one more time with a shorter timeout to see if there's data
                match channel.recv_timeout(Duration::from_millis(100)) {
                    Ok(Some(_)) => continue,
                    _ => break,
                }
            }
            Err(e) => {
                eprintln!("Consumer: error receiving from channel: {}", e);
                break;
            }
        }
    }

    println!("Consumer: processed {} entries, exiting", count);
}
