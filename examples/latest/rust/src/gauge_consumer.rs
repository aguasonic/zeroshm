// Gauge consumer opens the shared memory segment created by the producer and
// uses Latest::wait_for_change() to block (zero CPU) until the producer signals
// a new value. It prints each gauge reading as it arrives.
use std::process::exit;
use std::thread::sleep;
use std::time::{Duration, Instant};

use zeroshm::{Latest, Memory};

const SHM_NAME: &str = "/zeroshm_latest";
const LATEST_NAME: &str = "gauge";
const NUM_READS: usize = 10;
const WAIT_TIMEOUT: Duration = Duration::from_secs(5);

fn main() {
    println!("=== ZeroSHM Latest: Gauge Consumer ===");

    // Open the existing shared memory segment
    // Retry in case the producer hasn't created it yet
    println!("Waiting for producer to create shared memory...");
    let mem = loop {
        match Memory::open(SHM_NAME, 32) {
            Ok(m) => break m,
            Err(_) => sleep(Duration::from_millis(100)),
        }
    };
    println!("Opened shared memory.");

    // Open the Latest<f64> created by the producer
    let gauge: Latest<f64> = match Latest::open(&mem, LATEST_NAME) {
        Ok(g) => g,
        Err(e) => {
            eprintln!("Failed to open Latest: {}", e);
            exit(1);
        }
    };
    println!(
        "Opened Latest '{}' (current version: {})",
        LATEST_NAME,
        gauge.version()
    );

    // Read the initial value and version
    let (initial_value, last_version) = gauge.get();
    println!(
        "Initial gauge value: {:.1} (version {})",
        initial_value, last_version
    );
    println!("Waiting for gauge updates (blocking with zero CPU)...");

    // Wait for NUM_READS changes from the producer
    let mut count = 0;
    let mut last_version = last_version;
    while count < NUM_READS {
        // wait_for_change blocks (via pthread_cond_timedwait) until the version
        // advances beyond last_version, or the timeout expires. This is true
        // OS-level blocking -- the thread is suspended and uses ~0% CPU.
        let start = Instant::now();
        let (value, version, changed) = gauge.wait_for_change(last_version, WAIT_TIMEOUT);

        if changed {
            let elapsed = start.elapsed();
            println!(
                "  [read {}] gauge = {:.1} (version {}) after {:?}",
                count + 1,
                value,
                version,
                elapsed
            );
            last_version = version;
            count += 1;
        } else {
            // Timeout with no new value -- the producer may have finished
            println!(
                "  Timeout waiting for update {} (last version: {})",
                count + 1,
                last_version
            );
            break;
        }
    }

    println!("Consumer received {} updates. Done.", count);
}
