// Producer creates a shared memory segment, writes temperature readings to an
// array, and pushes a completion signal to a queue. This demonstrates that Go
// can produce data that Rust and C++ consumers can read from the same segment.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/aguasonic/zeroshm/zeroshm"
)

const (
	shmName   = "/zeroshm_interop"
	arrayName = "temperatures"
	queueName = "events"
	arraySize = 10
	queueCap  = 32
)

func main() {
	fmt.Println("=== ZeroSHM Interop: Go Producer ===")

	// Clean up any existing shared memory
	zeroshm.UnlinkName(shmName)

	// Create shared memory segment (1 MB)
	mem, err := zeroshm.NewMemory(shmName, 1024*1024, 64)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create memory: %v\n", err)
		os.Exit(1)
	}
	defer mem.Close()
	defer mem.Unlink()

	// Create a typed array for temperature readings
	arr, err := zeroshm.NewArray[float64](mem, arrayName, arraySize)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create array: %v\n", err)
		os.Exit(1)
	}

	// Create a lock-free queue for event notifications
	q, err := zeroshm.NewQueue[int64](mem, queueName, queueCap)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create queue: %v\n", err)
		os.Exit(1)
	}

	// Write 10 temperature readings to the array
	fmt.Println("Writing 10 temperature readings...")
	for i := 0; i < arraySize; i++ {
		// Generate a synthetic temperature reading: 20.0, 20.5, 21.0, ...
		temp := 20.0 + float64(i)*0.5
		arr.Set(i, temp)
		fmt.Printf("  arr[%d] = %.1fC\n", i, temp)
	}

	// Signal completion by pushing sentinel values (-1), one for each consumer
	// (Rust consumer and C++ reader). Each consumer pops one signal and exits.
	for i := 0; i < 2; i++ {
		if !q.Push(-1) {
			fmt.Fprintf(os.Stderr, "Failed to push completion signal %d\n", i)
			os.Exit(1)
		}
	}
	fmt.Println("Sent completion signals for 2 consumers.")

	// Keep the process alive so consumers can read all data
	fmt.Println("Waiting for consumers to finish reading...")
	time.Sleep(30 * time.Second)

	fmt.Println("Go producer done.")
}

