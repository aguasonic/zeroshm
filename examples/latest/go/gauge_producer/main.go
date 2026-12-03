// Gauge producer creates a shared memory segment with a Latest[float64]
// structure (simulating a real-time gauge/sensor). It periodically updates
// the value and the built-in condition variable wakes any blocked consumers.
// This demonstrates zero-CPU-wait blocking reads via pthread condition variables.
package main

import (
	"fmt"
	"os"
	"time"

	zeroshm "github.com/aguasonic/zeroshm/zeroshm"
)

const (
	shmName      = "/zeroshm_latest"
	latestName   = "gauge"
	numUpdates   = 10
	updateDelay  = 1 * time.Second
	drainTime    = 5 * time.Second
)

func main() {
	fmt.Println("=== ZeroSHM Latest: Gauge Producer ===")

	// Clean up any existing shared memory from a previous run
	zeroshm.UnlinkName(shmName)

	// Create shared memory segment (1 MB, 32 table entries)
	mem, err := zeroshm.NewMemory(shmName, 1<<20, 32)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create memory: %v\n", err)
		os.Exit(1)
	}
	defer mem.Close()
	defer mem.Unlink()

	// Create a Latest[float64] with initial value 0.0 (version = 1)
	gauge, err := zeroshm.NewLatest[float64](mem, latestName, 0.0)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create Latest: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Created Latest '%s' with initial value %.1f (version %d)\n",
		gauge.Name(), 0.0, gauge.Version())

	// Wait a moment to let the consumer attach before starting updates
	fmt.Println("Waiting 3 seconds for consumer to attach...")
	time.Sleep(3 * time.Second)

	// Update the gauge numUpdates times with 1-second intervals
	fmt.Printf("Starting %d updates at 1-second intervals...\n", numUpdates)
	for i := 1; i <= numUpdates; i++ {
		value := float64(i) * 1.5 // 1.5, 3.0, 4.5, ..., 15.0
		gauge.Set(value)
		version := gauge.Version()
		fmt.Printf("  Updated gauge to %.1f (version %d)\n", value, version)
		time.Sleep(updateDelay)
	}

	// Keep the process alive so the consumer can read the final values
	fmt.Println("Updates complete. Waiting for consumer to finish reading...")
	time.Sleep(drainTime)

	fmt.Println("Producer done.")
}
