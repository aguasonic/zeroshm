// Task Engine Example (Rust)
//
// Demonstrates the Pool, Stack, Ring, and Table structures in ZeroSHM.
//
// Scenario: A task execution engine that:
//   - Uses a Pool to allocate fixed-size task records (avoid fragmentation)
//   - Uses a Stack for backtracking search (push/pop task states)
//   - Uses a Ring as a circular buffer for recent results (overwrites oldest when full)
//   - Uses Table APIs to enumerate all structures in the segment
//
// Usage:
//   cargo run                # Creates memory and structures, runs all demos
//   cargo run -- clean       # Just cleans up the shared memory segment

use std::env;
use std::process;

use zeroshm::{Memory, Pool, Ring, Stack};

const SEGMENT_NAME: &str = "/zeroshm_advanced_collections";

fn main() {
    // Handle clean argument
    let args: Vec<String> = env::args().collect();
    if args.len() > 1 && args[1] == "clean" {
        println!("Cleaning up shared memory segment...");
        match Memory::unlink_by_name(SEGMENT_NAME) {
            Ok(()) => println!("Shared memory segment removed."),
            Err(e) => println!("Warning: failed to unlink: {e} (may not exist)"),
        }
        return;
    }

    // Clean up any existing segment from a previous run
    let _ = Memory::unlink_by_name(SEGMENT_NAME);

    // Create a large enough memory segment for all structures
    const MEM_SIZE: usize = 1 << 20; // 1MB
    let memory = match Memory::create(SEGMENT_NAME, MEM_SIZE, 32) {
        Ok(m) => m,
        Err(e) => {
            eprintln!("Failed to create memory: {e}");
            process::exit(1);
        }
    };
    // Clean up on exit (best-effort)
    let _ = memory.unlink();

    println!("=== ZeroSHM Task Engine Example ===");
    println!("Memory: {SEGMENT_NAME} ({MEM_SIZE} bytes)\n");

    // Create the structures
    demo_pool(&memory);
    demo_stack(&memory);
    demo_ring(&memory);
    demo_table(&memory);

    println!("\n=== All demos complete ===");
}

/// demoPool demonstrates the Pool structure: allocate, set, get, free, reuse.
fn demo_pool(memory: &Memory) {
    println!("--- Pool Demo: Task Record Allocation ---");

    let pool = match Pool::<i64>::new(memory, "task_pool", 5) {
        Ok(p) => p,
        Err(e) => {
            eprintln!("Failed to create pool: {e}");
            return;
        }
    };

    println!(
        "Pool created: capacity={}, available={}",
        pool.capacity(),
        pool.available()
    );

    // Allocate all 5 slots, storing the slots so they stay alive
    let mut slots = Vec::new();
    for i in 0..5 {
        match pool.allocate() {
            Some(mut slot) => {
                // Write a task ID into the slot
                let task_id = (i as i64 + 1) * 100;
                *slot.get_mut() = task_id;
                println!(
                    "  Allocated slot, wrote task ID {}. Available: {}",
                    task_id,
                    pool.available()
                );
                slots.push(slot);
            }
            None => {
                println!("  Allocate #{} failed: pool exhausted", i + 1);
                break;
            }
        }
    }

    println!(
        "All allocated: allocated={}, available={}",
        pool.allocated(),
        pool.available()
    );

    // Try to allocate one more - should fail (pool exhausted)
    if pool.allocate().is_none() {
        println!("  Attempt to over-allocate correctly failed: pool is exhausted");
    }

    // Read back the values
    println!("\nReading back all tasks:");
    for (i, slot) in slots.iter().enumerate() {
        let val = *slot.get();
        println!("  Slot {}: task ID {}", i, val);
    }

    // Free slots 0 and 1 by dropping them (RAII), then reallocate to demonstrate reuse
    println!("\nFreeing slots 0 and 1:");
    slots.truncate(3); // Drops the first 2 slots, returning them to the pool
    println!("  Available after freeing 2: {}", pool.available());

    println!("Reallocating 2 slots (should reuse freed slots):");
    for _ in 0..2 {
        match pool.allocate() {
            Some(slot) => {
                println!("  Reallocated slot");
                slots.push(slot);
            }
            None => {
                eprintln!("Failed to reallocate");
                break;
            }
        }
    }
}

/// demoStack demonstrates the Stack structure: push/pop in LIFO order.
fn demo_stack(memory: &Memory) {
    println!("\n--- Stack Demo: Backtracking Search ---");

    let stack = match Stack::<i64>::new(memory, "search_stack", 10) {
        Ok(s) => s,
        Err(e) => {
            eprintln!("Failed to create stack: {e}");
            return;
        }
    };

    println!("Stack created: capacity={}", stack.capacity());

    // Simulate a DFS: push states 1-5
    println!("Pushing states 1-5 (DFS exploration):");
    for i in 1..=5 {
        match stack.try_push(i) {
            Ok(true) => {
                println!("  Pushed {}. Size: {}", i, stack.len());
            }
            Ok(false) => {
                println!("  Push {} failed (stack full)", i);
                break;
            }
            Err(e) => {
                eprintln!("  Push {} failed: {}", i, e);
                break;
            }
        }
    }

    // Simulate backtracking: pop states in LIFO order (5, 4, 3, 2, 1)
    println!("\nPopping states (backtracking - LIFO order):");
    while !stack.is_empty() {
        match stack.try_pop() {
            Ok(Some(val)) => {
                println!("  Popped {}. Size: {}", val, stack.len());
            }
            Ok(None) => break,
            Err(e) => {
                eprintln!("  Pop failed: {e}");
                break;
            }
        }
    }

    println!("Stack empty: {}", stack.is_empty());

    // Try popping from empty stack
    match stack.try_pop() {
        Ok(None) => println!("Pop from empty stack correctly returned None"),
        Ok(Some(_)) => println!("Unexpected: pop from empty stack succeeded"),
        Err(e) => eprintln!("Pop from empty stack failed: {e}"),
    }
}

/// demoRing demonstrates the Ring structure: circular overwrite behavior.
fn demo_ring(memory: &Memory) {
    println!("\n--- Ring Demo: Circular Buffer for Recent Results ---");

    let ring = match Ring::<i64>::new(memory, "results_ring", 8) {
        Ok(r) => r,
        Err(e) => {
            eprintln!("Failed to create ring: {e}");
            return;
        }
    };

    println!("Ring created: capacity={} elements", ring.capacity());

    // Write 12 items into an 8-capacity ring, reading oldest when full.
    // This demonstrates the circular buffer as a rolling window: after 12 writes
    // with eviction, the ring contains the most recent 8 items (5-12).
    println!("Writing 12 items into capacity-8 ring (evicting oldest when full):");
    for i in 1..=12 {
        // If ring is full, read the oldest item to make room
        if ring.is_full() {
            if ring.read().is_none() {
                println!("  Read failed while making room");
                break;
            }
        }
        if !ring.write(&i) {
            println!("  Write {} failed: ring is full", i);
            break;
        }
    }

    println!(
        "Ring size after 12 writes with eviction: {}",
        ring.available()
    );

    println!("\nReading all available items from ring:");
    let mut items = Vec::new();
    while let Some(val) = ring.read() {
        items.push(val);
    }
    println!("  Read {} items: {:?}", items.len(), items);

    // Verify: we should have read items 5-12 (the oldest 4 were evicted)
    if items.len() == 8 && items[0] == 5 && items[7] == 12 {
        println!("  ✓ Rolling window verified: items 5-12 retained, 1-4 evicted");
    } else {
        println!("  Note: Ring contains {items:?}");
    }
}

/// demoTable demonstrates Table APIs: enumerate all structures in the segment.
fn demo_table(memory: &Memory) {
    println!("\n--- Table Demo: Structure Enumeration ---");

    // Show header info
    match memory.table_header_info() {
        Ok(header) => {
            println!(
                "Table Header: entries={}/{}, next_offset={}, memory_size={}",
                header.entry_count,
                header.max_entries,
                header.next_offset,
                header.memory_size
            );
        }
        Err(e) => eprintln!("Failed to get table header info: {e}"),
    }

    // List all structures
    println!("\nAll structures in the segment:");
    match memory.table_entry_views() {
        Ok(views) => {
            for (i, view) in views.iter().enumerate() {
                println!(
                    "  [{}] name={}, offset={}, size={}, hash=0x{:x}",
                    i, view.name, view.offset, view.size, view.hash
                );
            }
        }
        Err(e) => eprintln!("Failed to get table entry views: {e}"),
    }

    match memory.table_entry_count() {
        Ok(count) => println!("\nTotal structures: {count} (via table_entry_count())"),
        Err(e) => eprintln!("Failed to get table entry count: {e}"),
    }

    // Look up a specific structure
    match memory.find("task_pool") {
        Ok(Some((offset, size))) => {
            println!("\nLooked up 'task_pool': offset={offset}, size={size}");
        }
        Ok(None) => println!("\n'task_pool' not found in table"),
        Err(e) => eprintln!("Failed to find 'task_pool': {e}"),
    }
}
