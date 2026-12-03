//! Producer that demonstrates ZeroSHM's Channel and Stream primitives in a
//! log processing pipeline.
//!
//! Creates a shared memory segment containing:
//!   - A buffered channel (capacity 16) for sending log entries
//!   - Two streams (capacity 32 each) for fan-out to subscribers
//!
//! Sends 20 log entries with mixed severity levels (DEBUG, INFO, WARN,
//! ERROR) to the channel, then sends a sentinel value (-1) to signal
//! completion. The consumer reads from the channel and publishes to both
//! streams; subscribers read from the streams.

use std::process;
use std::thread;
use std::time::Duration;

use zeroshm::{Channel, Memory, Stream};

const SEGMENT_NAME: &str = "/zeroshm_codata";
const MEMORY_SIZE: usize = 256 * 1024; // 256KB
const MAX_ENTRIES: usize = 128;

// Log levels
const LOG_DEBUG: i32 = 0;
const LOG_INFO: i32 = 1;
const LOG_WARN: i32 = 2;
const LOG_ERROR: i32 = 3;

// Sentinel value indicating end of stream
const LOG_SENTINEL: i32 = -1;

const CHANNEL_CAPACITY: usize = 16;
const STREAM_CAPACITY: usize = 32;
const NUM_ENTRIES: usize = 20;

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

fn main() {
    // Create shared memory segment (Memory::create handles existing segments)
    let mem = Memory::create(SEGMENT_NAME, MEMORY_SIZE, MAX_ENTRIES)
        .unwrap_or_else(|e| {
            eprintln!("Failed to create memory: {}", e);
            process::exit(1);
        });

    // Create buffered channel for log entries
    let channel: Channel<i32> = Channel::new(&mem, "log_channel", CHANNEL_CAPACITY)
        .unwrap_or_else(|e| {
            eprintln!("Failed to create channel: {}", e);
            process::exit(1);
        });

    // Create two streams for fan-out to subscribers
    let stream_a: Stream<i32> = Stream::new(&mem, "stream_a", STREAM_CAPACITY)
        .unwrap_or_else(|e| {
            eprintln!("Failed to create stream_a: {}", e);
            process::exit(1);
        });

    let stream_b: Stream<i32> = Stream::new(&mem, "stream_b", STREAM_CAPACITY)
        .unwrap_or_else(|e| {
            eprintln!("Failed to create stream_b: {}", e);
            process::exit(1);
        });

    println!(
        "Producer: created shared memory with channel(cap={}), stream_a(cap={}), stream_b(cap={})",
        CHANNEL_CAPACITY, STREAM_CAPACITY, STREAM_CAPACITY
    );

    // Generate 20 log entries with mixed levels
    // Pattern: mostly INFO, some DEBUG, a few WARN, and 5 ERROR entries
    let levels = [
        LOG_INFO, LOG_DEBUG, LOG_INFO, LOG_WARN, LOG_ERROR,
        LOG_INFO, LOG_INFO, LOG_DEBUG, LOG_ERROR, LOG_INFO,
        LOG_WARN, LOG_INFO, LOG_ERROR, LOG_INFO, LOG_INFO,
        LOG_DEBUG, LOG_ERROR, LOG_INFO, LOG_WARN, LOG_ERROR,
    ];

    // Send all entries to the channel
    println!("Producer: sending log entries to channel...");
    for (i, &level) in levels.iter().enumerate() {
        channel
            .send(level)
            .unwrap_or_else(|e| {
                eprintln!("Producer: failed to send entry {}: {}", i + 1, e);
                process::exit(1);
            });
        println!("Producer: sent entry {:2} [{}]", i + 1, log_level_name(level));
        thread::sleep(Duration::from_millis(50)); // Simulate processing time
    }

    // Send sentinel to signal completion
    println!("Producer: sending completion sentinel...");
    channel
        .send(LOG_SENTINEL)
        .unwrap_or_else(|e| {
            eprintln!("Producer: failed to send sentinel: {}", e);
            process::exit(1);
        });

    println!(
        "Producer: all {} entries + sentinel sent. Waiting for consumers...",
        NUM_ENTRIES
    );

    // Wait for consumers to finish processing before cleaning up
    thread::sleep(Duration::from_secs(10));

    println!("Producer: exiting and cleaning up shared memory");
    // Explicitly drop streams and channel before unlinking memory
    drop(stream_a);
    drop(stream_b);
    drop(channel);
    let _ = mem.unlink();
}
