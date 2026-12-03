// Task Engine Example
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
//   go run main.go        # Creates memory and structures, runs all demos
//   go run main.go clean  # Just cleans up the shared memory segment

package main

import (
	"fmt"
	"os"

	zeroshm "github.com/aguasonic/zeroshm/zeroshm"
)

const segmentName = "/zeroshm_advanced_collections"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "clean" {
		fmt.Println("Cleaning up shared memory segment...")
		if err := zeroshm.UnlinkName(segmentName); err != nil {
			fmt.Printf("Warning: failed to unlink: %v (may not exist)\n", err)
		} else {
			fmt.Println("Shared memory segment removed.")
		}
		return
	}

	// Clean up any existing segment from a previous run
	if err := zeroshm.UnlinkName(segmentName); err != nil {
		// Ignore errors - segment may not exist
	}

	// Create a large enough memory segment for all structures
	const memSize = 1 << 20 // 1MB
	memory, err := zeroshm.NewMemory(segmentName, memSize, 32)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create memory: %v\n", err)
		os.Exit(1)
	}
	defer memory.Close()
	_ = memory.Unlink() // Clean up on exit

	fmt.Println("=== ZeroSHM Task Engine Example ===")
	fmt.Printf("Memory: %s (%d bytes)\n\n", segmentName, memSize)

	// Create the structures
	demoPool(memory)
	demoStack(memory)
	demoRing(memory)
	demoTable(memory)

	fmt.Println("\n=== All demos complete ===")
}

// demoPool demonstrates the Pool structure: allocate, set, get, free, reuse.
func demoPool(memory *zeroshm.Memory) {
	fmt.Println("--- Pool Demo: Task Record Allocation ---")

	pool, err := zeroshm.NewPool[int64](memory, "task_pool", 5)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create pool: %v\n", err)
		return
	}

	fmt.Printf("Pool created: capacity=%d, available=%d\n", pool.Capacity(), pool.Available())

	// Allocate all 5 slots
	allocated := make([]int, 0, 5)
	for i := 0; i < 5; i++ {
		slot, err := pool.Allocate()
		if err != nil {
			fmt.Printf("  Allocate #%d failed: %v (pool exhausted)\n", i+1, err)
			break
		}
		allocated = append(allocated, slot)
		// Write a task ID into the slot
		taskID := int64((i + 1) * 100)
		if err := pool.Set(slot, taskID); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to set slot %d: %v\n", slot, err)
		}
		fmt.Printf("  Allocated slot %d, wrote task ID %d. Available: %d\n", slot, taskID, pool.Available())
	}

	fmt.Printf("All allocated: size=%d, available=%d\n", pool.Size(), pool.Available())

	// Try to allocate one more - should fail (pool exhausted)
	if _, err := pool.Allocate(); err != nil {
		fmt.Printf("  Attempt to over-allocate correctly failed: %v\n", err)
	}

	// Read back the values
	fmt.Println("\nReading back all tasks:")
	for _, slot := range allocated {
		val, err := pool.Get(slot)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to get slot %d: %v\n", slot, err)
			continue
		}
		fmt.Printf("  Slot %d: task ID %d\n", slot, val)
	}

	// Free slots 0 and 1, then reallocate to demonstrate reuse
	fmt.Println("\nFreeing slots 0 and 1:")
	for _, slot := range allocated[:2] {
		if err := pool.Free(slot); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to free slot %d: %v\n", slot, err)
		}
		fmt.Printf("  Freed slot %d. Available: %d\n", slot, pool.Available())
	}

	fmt.Println("Reallocating 2 slots (should reuse freed slots):")
	for i := 0; i < 2; i++ {
		slot, err := pool.Allocate()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to reallocate: %v\n", err)
			break
		}
		fmt.Printf("  Reallocated slot %d\n", slot)
	}
}

// demoStack demonstrates the Stack structure: push/pop in LIFO order.
func demoStack(memory *zeroshm.Memory) {
	fmt.Println("\n--- Stack Demo: Backtracking Search ---")

	stack, err := zeroshm.NewStack[int64](memory, "search_stack", 10)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create stack: %v\n", err)
		return
	}

	fmt.Printf("Stack created: capacity=%d\n", stack.Capacity())

	// Simulate a DFS: push states 1-5
	fmt.Println("Pushing states 1-5 (DFS exploration):")
	for i := int64(1); i <= 5; i++ {
		if !stack.Push(i) {
			fmt.Printf("  Push %d failed (stack full)\n", i)
			break
		}
		fmt.Printf("  Pushed %d. Size: %d\n", i, stack.Size())
	}

	// Simulate backtracking: pop states in LIFO order (5, 4, 3, 2, 1)
	fmt.Println("\nPopping states (backtracking - LIFO order):")
	for !stack.Empty() {
		val, ok := stack.Pop()
		if !ok {
			break
		}
		fmt.Printf("  Popped %d. Size: %d\n", val, stack.Size())
	}

	fmt.Printf("Stack empty: %v\n", stack.Empty())

	// Try popping from empty stack
	if _, ok := stack.Pop(); !ok {
		fmt.Println("Pop from empty stack correctly returned false")
	}
}

// demoRing demonstrates the Ring structure: circular overwrite behavior.
func demoRing(memory *zeroshm.Memory) {
	fmt.Println("\n--- Ring Demo: Circular Buffer for Recent Results ---")

	ring, err := zeroshm.NewRing[int64](memory, "results_ring", 8)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create ring: %v\n", err)
		return
	}

	fmt.Printf("Ring created: capacity=%d elements\n", ring.Capacity())

	// Write 12 items into an 8-capacity ring, popping oldest when full.
	// This demonstrates the circular buffer as a rolling window: after 12 writes
	// with eviction, the ring contains the most recent 8 items (5-12).
	fmt.Println("Writing 12 items into capacity-8 ring (evicting oldest when full):")
	for i := int64(1); i <= 12; i++ {
		// If ring is full, pop the oldest item to make room
		if ring.Full() {
			if _, err := ring.Pop(); err != nil {
				fmt.Printf("  Pop failed while making room: %v\n", err)
				break
			}
		}
		if err := ring.Push(i); err != nil {
			fmt.Printf("  Push %d failed: %v\n", i, err)
			break
		}
	}

	fmt.Printf("Ring size after 12 writes with eviction: %d\n", ring.Size())

	fmt.Println("\nReading all available items from ring:")
	var items []int64
	for ring.Size() > 0 {
		val, err := ring.Pop()
		if err != nil {
			fmt.Printf("  Pop failed: %v\n", err)
			break
		}
		items = append(items, val)
	}
	fmt.Printf("  Read %d items: %v\n", len(items), items)

	// Verify: we should have read items 5-12 (the oldest 4 were evicted)
	if len(items) == 8 && items[0] == 5 && items[7] == 12 {
		fmt.Println("  ✓ Rolling window verified: items 5-12 retained, 1-4 evicted")
	} else {
		fmt.Printf("  Note: Ring contains %v\n", items)
	}
}

// demoTable demonstrates Table APIs: enumerate all structures in the segment.
func demoTable(memory *zeroshm.Memory) {
	fmt.Println("\n--- Table Demo: Structure Enumeration ---")

	// Show header info
	header := memory.TableHeaderInfo()
	fmt.Printf("Table Header: entries=%d/%d, next_offset=%d, memory_size=%d\n",
		header.EntryCount, header.MaxEntries, header.NextOffset, header.MemorySize)

	// List all structures
	fmt.Println("\nAll structures in the segment:")
	views := memory.TableEntryViews()
	for i, view := range views {
		fmt.Printf("  [%d] name=%s, offset=%d, size=%d, hash=0x%x\n",
			i, view.Name, view.Offset, view.Size, view.Hash)
	}

	fmt.Printf("\nTotal structures: %d (via TableEntryCount())\n", memory.TableEntryCount())

	// Look up a specific structure
	if entry := memory.Find("task_pool"); entry != nil {
		fmt.Printf("\nLooked up 'task_pool': offset=%d, size=%d\n", entry.Offset, entry.Size)
	} else {
		fmt.Println("\n'task_pool' not found in table")
	}
}
