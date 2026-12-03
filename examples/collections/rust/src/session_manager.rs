//! Demonstrates ZeroSHM's Map and Set primitives in a session manager scenario.
//!
//! Producer mode:
//!   - Creates a shared memory segment with a Map (sessions), Set (banned),
//!     and Array (session IDs for iteration)
//!   - Inserts 10 sessions (IDs 1-10) with activity timestamps
//!   - Adds 3 sessions (IDs 2, 5, 8) to the banned set
//!
//! Consumer mode:
//!   - Opens the shared memory segment
//!   - Demonstrates Map operations (get, contains)
//!   - Demonstrates Set operations (contains)
//!   - Iterates over sessions using Map::iter() to filter allowed/banned
//!   - Demonstrates Map::entries() span-based view
//!   - Prints only allowed (non-banned) sessions
//!
//! Usage:
//!   cargo run --bin session_manager -- producer  (creates and populates the segment)
//!   cargo run --bin session_manager -- consumer  (reads and filters sessions)

use std::env;
use std::process;
use std::time::Duration;

use zeroshm::{Array, Map, Memory, Set};

const SEGMENT_NAME: &str = "/zeroshm_collections";
const MEMORY_SIZE: usize = 1024 * 1024; // 1MB
const MAX_ENTRIES: usize = 128;
const MAP_NAME: &str = "sessions";
const MAP_CAPACITY: usize = 64;
const SET_NAME: &str = "banned";
const SET_CAPACITY: usize = 32;
const ARRAY_NAME: &str = "session_ids";
const ARRAY_CAPACITY: usize = 16;
const NUM_SESSIONS: usize = 10;

/// Session data: (session_id, last_activity)
fn sessions() -> Vec<(i64, i64)> {
    vec![
        (1, 1000),
        (2, 2000),
        (3, 3000),
        (4, 4000),
        (5, 5000),
        (6, 6000),
        (7, 7000),
        (8, 8000),
        (9, 9000),
        (10, 10000),
    ]
}

/// Banned session IDs: 2, 5, 8
fn banned_ids() -> Vec<i64> {
    vec![2, 5, 8]
}

fn main() {
    let args: Vec<String> = env::args().collect();
    if args.len() < 2 {
        eprintln!("Usage: {} <producer|consumer>", args[0]);
        process::exit(1);
    }

    match args[1].as_str() {
        "producer" => run_producer(),
        "consumer" => run_consumer(),
        other => {
            eprintln!("Unknown mode: {} (use 'producer' or 'consumer')", other);
            process::exit(1);
        }
    }
}

fn run_producer() {
    println!("=== ZeroSHM Collections: Rust Producer ===");

    // Create shared memory segment
    let mem = Memory::create(SEGMENT_NAME, MEMORY_SIZE, MAX_ENTRIES).unwrap_or_else(|e| {
        eprintln!("Failed to create memory: {}", e);
        process::exit(1);
    });

    // Create Map for sessions: session_id -> last_activity
    let sessions_map: Map<i64, i64> = Map::new(&mem, MAP_NAME, MAP_CAPACITY).unwrap_or_else(|e| {
        eprintln!("Failed to create sessions map: {}", e);
        process::exit(1);
    });

    // Create Set for banned sessions
    let banned_set: Set<i64> = Set::new(&mem, SET_NAME, SET_CAPACITY).unwrap_or_else(|e| {
        eprintln!("Failed to create banned set: {}", e);
        process::exit(1);
    });

    // Create Array for session IDs (used for iteration)
    let session_ids: Array<i64> =
        Array::new(&mem, ARRAY_NAME, ARRAY_CAPACITY).unwrap_or_else(|e| {
            eprintln!("Failed to create session_ids array: {}", e);
            process::exit(1);
        });

    println!("Producer: created Map (sessions), Set (banned), and Array (session_ids)");

    // Insert sessions into the map
    println!(
        "Producer: inserting {} sessions into the map...",
        NUM_SESSIONS
    );
    for (i, &(id, activity)) in sessions().iter().enumerate() {
        if !sessions_map.insert(&id, &activity) {
            eprintln!("Failed to insert session {}", id);
            process::exit(1);
        }
        // Also store the session ID in the array for iteration
        session_ids.set(i, id);
        println!("Producer: inserted session {} (activity={})", id, activity);
    }

    // Add banned sessions to the set
    println!("Producer: adding banned sessions to the set...");
    for &id in banned_ids().iter() {
        if !banned_set.insert(&id) {
            eprintln!("Failed to insert banned session {}", id);
            process::exit(1);
        }
        println!("Producer: banned session {}", id);
    }

    println!(
        "Producer: map size={}, banned set size={}",
        sessions_map.len(),
        banned_set.len()
    );
    println!("Producer: done. Run consumer to read and filter sessions.");

    // Wait a bit for the consumer to start
    std::thread::sleep(Duration::from_secs(3));

    println!("Producer: exiting and cleaning up shared memory");
    // Explicitly drop structures before unlinking memory
    drop(session_ids);
    drop(banned_set);
    drop(sessions_map);
    let _ = mem.unlink();
}

fn run_consumer() {
    println!("=== ZeroSHM Collections: Rust Consumer ===");

    // Wait for the producer to create the shared memory segment and structures
    let mut mem: Option<Memory> = None;
    let mut sessions_map: Option<Map<i64, i64>> = None;
    let mut banned_set: Option<Set<i64>> = None;
    let mut session_ids: Option<Array<i64>> = None;
    let mut success = false;

    for _attempt in 0..100 {
        // Try to open shared memory segment
        match Memory::open(SEGMENT_NAME, MAX_ENTRIES) {
            Ok(m) => mem = Some(m),
            Err(_) => {
                mem = None;
                std::thread::sleep(Duration::from_millis(100));
                continue;
            }
        }
        let mem_ref = mem.as_ref().unwrap();

        // Try to open sessions map
        match Map::<i64, i64>::open(mem_ref, MAP_NAME) {
            Ok(m) => sessions_map = Some(m),
            Err(_) => {
                sessions_map = None;
                std::thread::sleep(Duration::from_millis(100));
                continue;
            }
        }

        // Try to open banned set
        match Set::<i64>::open(mem_ref, SET_NAME) {
            Ok(s) => banned_set = Some(s),
            Err(_) => {
                banned_set = None;
                std::thread::sleep(Duration::from_millis(100));
                continue;
            }
        }

        // Try to open session IDs array
        match Array::<i64>::open(mem_ref, ARRAY_NAME) {
            Ok(a) => session_ids = Some(a),
            Err(_) => {
                session_ids = None;
                std::thread::sleep(Duration::from_millis(100));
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
    let sessions_map = sessions_map.unwrap();
    let banned_set = banned_set.unwrap();
    let session_ids = session_ids.unwrap();

    println!("Consumer: opened Map (sessions), Set (banned), and Array (session_ids)");
    println!(
        "Consumer: map size={}, banned set size={}",
        sessions_map.len(),
        banned_set.len()
    );

    // Demonstrate Map operations
    println!("\nConsumer: map operations demo...");

    // Get a value
    if let Some(val) = sessions_map.get(&1) {
        println!("Consumer: get(1) = {}", val);
    }

    // Check contains
    println!("Consumer: contains(1) = {}", sessions_map.contains(&1));
    println!("Consumer: contains(99) = {}", sessions_map.contains(&99));

    // Demonstrate Set operations
    println!("\nConsumer: set operations demo...");
    println!(
        "Consumer: contains(2) [banned] = {}",
        banned_set.contains(&2)
    );
    println!(
        "Consumer: contains(1) [not banned] = {}",
        banned_set.contains(&1)
    );

    // Iterate over sessions using Map::iter() and print allowed ones
    println!("\nConsumer: allowed sessions (not banned) via Map::iter():");
    let mut allowed_count = 0;
    let mut banned_count = 0;

    for (id, activity) in sessions_map.iter() {
        // Check if banned
        if banned_set.contains(id) {
            println!("Consumer: session {} (activity={}) — BANNED", id, activity);
            banned_count += 1;
        } else {
            println!("Consumer: session {} (activity={}) — ALLOWED", id, activity);
            allowed_count += 1;
        }
    }

    // Demonstrate Map::entries() span-based view
    println!(
        "\nConsumer: Map::entries() view (all {} slots):",
        sessions_map.capacity()
    );
    let entries = sessions_map.entries();
    let occupied_count = entries
        .iter()
        .filter(|e| e.state() == 1) // SLOT_OCCUPIED
        .count();
    println!(
        "Consumer: {} occupied slots out of {} total",
        occupied_count,
        entries.len()
    );

    // Also demonstrate using the array for cross-language consistency
    println!("\nConsumer: sessions via Array (cross-language compatibility):");
    let size = sessions_map.len();
    for i in 0..size {
        let id = session_ids.get(i);
        if let Some(activity) = sessions_map.get(&id) {
            if banned_set.contains(&id) {
                println!("Consumer: session {} (activity={}) — BANNED", id, activity);
            } else {
                println!("Consumer: session {} (activity={}) — ALLOWED", id, activity);
            }
        }
    }

    println!(
        "\nConsumer: summary: {} allowed, {} banned (total {})",
        allowed_count,
        banned_count,
        allowed_count + banned_count
    );

    // Verify expected results
    assert_eq!(allowed_count, 7, "Expected 7 allowed sessions");
    assert_eq!(banned_count, 3, "Expected 3 banned sessions");

    println!("Consumer: done!");
}
