// Package main demonstrates ZeroSHM's Map and Set primitives in a session
// manager scenario.
//
// Producer mode:
//   - Creates a shared memory segment with a Map (sessions), Set (banned),
//     and Array (session IDs for iteration)
//   - Inserts 10 sessions (IDs 1-10) with activity timestamps
//   - Adds 3 sessions (IDs 2, 5, 8) to the banned set
//
// Consumer mode:
//   - Opens the shared memory segment
//   - Iterates over session IDs from the array
//   - Checks each session in the map and verifies it's not banned
//   - Prints only allowed (non-banned) sessions
//
// Usage:
//   go run main.go producer  (creates and populates the segment)
//   go run main.go consumer  (reads and filters sessions)
package main

import (
	"fmt"
	"os"
	"time"

	zeroshm "github.com/aguasonic/zeroshm/zeroshm"
)

const (
	segmentName    = "/zeroshm_collections"
	memorySize     = 1024 * 1024 // 1MB
	maxEntries     = 128
	perm           = os.FileMode(0666)
	mapName        = "sessions"
	mapCapacity    = 64
	setName        = "banned"
	setCapacity    = 32
	arrayName      = "session_ids"
	arrayCapacity  = 16
	numSessions    = 10
)

// Session data: (session_id, last_activity)
// Sessions 1-10 are created, with activity timestamps based on creation time.
var sessions = []struct {
	id   int64
	activity int64
}{
	{1, 1000},
	{2, 2000},
	{3, 3000},
	{4, 4000},
	{5, 5000},
	{6, 6000},
	{7, 7000},
	{8, 8000},
	{9, 9000},
	{10, 10000},
}

// Banned session IDs: 2, 5, 8
var bannedIDs = []int64{2, 5, 8}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s <producer|consumer>\n", os.Args[0])
		os.Exit(1)
	}

	switch os.Args[1] {
	case "producer":
		runProducer()
	case "consumer":
		runConsumer()
	default:
		fmt.Fprintf(os.Stderr, "Unknown mode: %s (use 'producer' or 'consumer')\n", os.Args[1])
		os.Exit(1)
	}
}

func runProducer() {
	fmt.Println("=== ZeroSHM Collections: Go Producer ===")

	// Clean up any existing segment from a previous run
	_ = zeroshm.UnlinkName(segmentName)

	// Create shared memory segment
	mem, err := zeroshm.NewMemory(segmentName, memorySize, maxEntries, perm)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create memory: %v\n", err)
		os.Exit(1)
	}
	defer mem.Unlink()

	// Create Map for sessions: session_id -> last_activity
	sessionsMap, err := zeroshm.NewMap[int64, int64](mem, mapName, mapCapacity)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create sessions map: %v\n", err)
		os.Exit(1)
	}

	// Create Set for banned sessions
	bannedSet, err := zeroshm.NewSet[int64](mem, setName, setCapacity)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create banned set: %v\n", err)
		os.Exit(1)
	}

	// Create Array for session IDs (used for iteration, especially in Rust)
	sessionIDs, err := zeroshm.NewArray[int64](mem, arrayName, arrayCapacity)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create session_ids array: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Producer: created Map (sessions), Set (banned), and Array (session_ids)")

	// Insert sessions into the map
	fmt.Println("Producer: inserting 10 sessions into the map...")
	for i, s := range sessions {
		if err := sessionsMap.Set(s.id, s.activity); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to set session %d: %v\n", s.id, err)
			os.Exit(1)
		}
		// Also store the session ID in the array for iteration
		sessionIDs.Set(i, s.id)
		fmt.Printf("Producer: inserted session %d (activity=%d)\n", s.id, s.activity)
	}

	// Add banned sessions to the set
	fmt.Println("Producer: adding banned sessions to the set...")
	for _, id := range bannedIDs {
		if err := bannedSet.Insert(id); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to insert banned session %d: %v\n", id, err)
			os.Exit(1)
		}
		fmt.Printf("Producer: banned session %d\n", id)
	}

	fmt.Printf("Producer: map size=%d, banned set size=%d\n",
		sessionsMap.Size(), bannedSet.Size())
	fmt.Println("Producer: done. Run consumer to read and filter sessions.")

	// Wait a bit for the consumer to start
	time.Sleep(3 * time.Second)

	fmt.Println("Producer: exiting and cleaning up shared memory")
}

func runConsumer() {
	fmt.Println("=== ZeroSHM Collections: Go Consumer ===")

	// Wait for the producer to create the shared memory segment and structures
	var mem *zeroshm.Memory
	var sessionsMap *zeroshm.Map[int64, int64]
	var bannedSet *zeroshm.Set[int64]
	var sessionIDs *zeroshm.Array[int64]

	var err error
	for attempt := 0; attempt < 100; attempt++ {
		// Try to open shared memory segment
		mem, err = zeroshm.OpenMemory(segmentName, maxEntries, perm)
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}

		// Try to open sessions map
		sessionsMap, err = zeroshm.OpenMap[int64, int64](mem, mapName)
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}

		// Try to open banned set
		bannedSet, err = zeroshm.OpenSet[int64](mem, setName)
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}

		// Try to open session IDs array
		sessionIDs, err = zeroshm.OpenArray[int64](mem, arrayName)
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}

		// All structures opened successfully
		break
	}

	if mem == nil || err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open shared memory structures after 10 seconds: %v\n", err)
		os.Exit(1)
	}
	defer mem.Unlink()

	fmt.Println("Consumer: opened Map (sessions), Set (banned), and Array (session_ids)")
	fmt.Printf("Consumer: map size=%d, banned set size=%d\n",
		sessionsMap.Size(), bannedSet.Size())

	// Demonstrate Map operations
	fmt.Println("\nConsumer: map operations demo...")

	// Get a value
	if val, err := sessionsMap.Get(1); err == nil {
		fmt.Printf("Consumer: Get(1) = %d\n", val)
	}

	// Check contains
	fmt.Printf("Consumer: Contains(1) = %v\n", sessionsMap.Contains(1))
	fmt.Printf("Consumer: Contains(99) = %v\n", sessionsMap.Contains(99))

	// Demonstrate Set operations
	fmt.Println("\nConsumer: set operations demo...")
	fmt.Printf("Consumer: Contains(2) [banned] = %v\n", bannedSet.Contains(2))
	fmt.Printf("Consumer: Contains(1) [not banned] = %v\n", bannedSet.Contains(1))

	// Iterate over sessions and print allowed ones
	fmt.Println("\nConsumer: allowed sessions (not banned):")
	allowedCount := 0
	bannedCount := 0

	// Read session count from the map
	size := sessionsMap.Size()
	for i := 0; i < size; i++ {
		// Get session ID from array
		id := sessionIDs.Get(i)

		// Check if session exists in map
		activity, err := sessionsMap.Get(id)
		if err != nil {
			fmt.Printf("Consumer: session %d not found in map\n", id)
			continue
		}

		// Check if banned
		if bannedSet.Contains(id) {
			fmt.Printf("Consumer: session %d (activity=%d) — BANNED\n", id, activity)
			bannedCount++
		} else {
			fmt.Printf("Consumer: session %d (activity=%d) — ALLOWED\n", id, activity)
			allowedCount++
		}
	}

	fmt.Printf("\nConsumer: summary: %d allowed, %d banned (total %d)\n",
		allowedCount, bannedCount, allowedCount+bannedCount)

	// Demonstrate Map Range iteration (Go-specific feature)
	fmt.Println("\nConsumer: map Range iteration:")
	sessionsMap.Range(func(key int64, value int64) bool {
		status := "ALLOWED"
		if bannedSet.Contains(key) {
			status = "BANNED"
		}
		fmt.Printf("Consumer: Range: session %d (activity=%d) — %s\n", key, value, status)
		return true
	})

	fmt.Println("Consumer: done!")
}
