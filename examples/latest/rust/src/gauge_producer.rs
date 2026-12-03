// Gauge producer creates a shared memory segment with a Latest<f64>
// structure (simulating a real-time gauge/sensor). It periodically updates
// the value and the built-in condition variable wakes any blocked consumers.
// This demonstrates zero-CPU-wait blocking reads via pthread condition variables.
use std::process::exit;
use std::thread::sleep;
use std::time::Duration;

use zeroshm::{Latest, Memory};

const SHM_NAME: &str = "/zeroshm_latest";
const LATEST_NAME: &str = "gauge";
const NUM_UPDATES: usize = 10;
const UPDATE_DELAY: Duration = Duration::from_secs(1);
const DRAIN_TIME: Duration = Duration::from_secs(5);

fn main() {
    println!("=== ZeroSHM Latest: Gauge Producer ===");

    // Clean up any existing shared memory from a previous run
    if let Err(e) = Memory::unlink_by_name(SHM_NAME) {
        // Ignore error if the segment doesn't exist
        eprintln!("Note: unlink failed (may not exist): {}", e);
    }

    // Create shared memory segment (1 MB, 32 table entries)
    let mem = match Memory::create(SHM_NAME, 1 << 20, 32) {
        Ok(m) => m,
        Err(e) => {
            eprintln!("Failed to create memory: {}", e);
            exit(1);
        }
    };

    // Create a Latest<f64> with initial value 0.0 (version = 1)
    let gauge: Latest<f64> = match Latest::new(&mem, LATEST_NAME, 0.0) {
        Ok(g) => g,
        Err(e) => {
            eprintln!("Failed to create Latest: {}", e);
            exit(1);
        }
    };
    println!(
        "Created Latest '{}' with initial value {:.1} (version {})",
        LATEST_NAME,
        0.0,
        gauge.version()
    );

    // Wait a moment to let the consumer attach before starting updates
    println!("Waiting 3 seconds for consumer to attach...");
    sleep(Duration::from_secs(3));

    // Update the gauge NUM_UPDATES times with 1-second intervals
    println!(
        "Starting {} updates at 1-second intervals...",
        NUM_UPDATES
    );
    for i in 1..=NUM_UPDATES {
        let value = (i as f64) * 1.5; // 1.5, 3.0, 4.5, ..., 15.0
        gauge.set(value);
        let version = gauge.version();
        println!("  Updated gauge to {:.1} (version {})", value, version);
        sleep(UPDATE_DELAY);
    }

    // Keep the process alive so the consumer can read the final values
    println!("Updates complete. Waiting for consumer to finish reading...");
    sleep(DRAIN_TIME);

    // Destroy the Latest and clean up
    gauge.destroy();
    println!("Producer done.");
}
