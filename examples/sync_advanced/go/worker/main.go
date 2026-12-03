// Package main implements a worker that demonstrates advanced
// cross-process synchronization using ZeroSHM primitives:
// semaphore, latch, once, event, and signal.
//
// The worker opens the shared memory segment created by the manager
// and performs 3 tasks:
//   1. Ensures initialization happens exactly once using the once flag
//   2. Waits for the "work available" signal before starting
//   3. For each task: checks the shutdown event, acquires the semaphore,
//      increments its task counter, releases the semaphore
//   4. Counts down the latch to signal completion to the manager
//
// The worker ID is passed as the first command-line argument.
package main

import (
	"fmt"
	"os"
	"strconv"
	"time"

	zeroshm "github.com/aguasonic/zeroshm/zeroshm"
)

const (
	segmentName = "/zeroshm_sync_advanced"
	numTasks    = 3
	maxEntries  = 64
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: worker <worker_id>")
		os.Exit(1)
	}

	workerID, err := strconv.Atoi(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "Invalid worker ID: %v\n", err)
		os.Exit(1)
	}

	// Open shared memory segment (read-write)
	mem, err := zeroshm.OpenMemory(segmentName, maxEntries)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Worker %d: failed to open memory: %v\n", workerID, err)
		os.Exit(1)
	}
	defer mem.Close()

	// Open semaphore
	sem, err := zeroshm.OpenSemaphore(mem, "semaphore")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Worker %d: failed to open semaphore: %v\n", workerID, err)
		os.Exit(1)
	}

	// Open latch
	latch, err := zeroshm.OpenLatch(mem, "latch")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Worker %d: failed to open latch: %v\n", workerID, err)
		os.Exit(1)
	}

	// Open once flag
	once, err := zeroshm.OpenOnce(mem, "once")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Worker %d: failed to open once flag: %v\n", workerID, err)
		os.Exit(1)
	}

	// Open event (shutdown signal)
	event, err := zeroshm.OpenEvent(mem, "event")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Worker %d: failed to open event: %v\n", workerID, err)
		os.Exit(1)
	}

	// Open work signal
	workSignal, err := zeroshm.OpenSignal[int32](mem, "work_signal")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Worker %d: failed to open work signal: %v\n", workerID, err)
		os.Exit(1)
	}

	// Open task counter array
	taskCounts, err := zeroshm.OpenArray[int64](mem, "task_counts")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Worker %d: failed to open task counter array: %v\n", workerID, err)
		os.Exit(1)
	}

	// Open total tasks counter
	totalTasks, err := zeroshm.OpenArray[int64](mem, "total_tasks")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Worker %d: failed to open total tasks counter: %v\n", workerID, err)
		os.Exit(1)
	}

	fmt.Printf("Worker %d: started\n", workerID)

	// Demonstrate once: only one worker will execute the initialization
	once.Do(func() {
		fmt.Printf("Worker %d: performing one-time initialization\n", workerID)
	})

	// Wait for work available signal (version change from 0)
	if !workSignal.WaitForChange(0, 30*time.Second) {
		fmt.Fprintf(os.Stderr, "Worker %d: timeout waiting for work signal\n", workerID)
		os.Exit(1)
	}
	fmt.Printf("Worker %d: work available (signal value=%d)\n", workerID, workSignal.Get())

	// Perform tasks
	for task := 0; task < numTasks; task++ {
		// Check shutdown event before each task
		if event.IsSignaled() {
			fmt.Printf("Worker %d: shutdown event signaled, stopping after %d tasks\n", workerID, task)
			break
		}

		// Acquire semaphore (limits concurrent access to 3)
		sem.Acquire()

		// Do work: increment task counters
		taskCounts.Set(workerID, taskCounts.Get(workerID)+1)
		totalTasks.Set(0, totalTasks.Get(0)+1)

		// Release semaphore
		if err := sem.Release(); err != nil {
			fmt.Fprintf(os.Stderr, "Worker %d: failed to release semaphore: %v\n", workerID, err)
			os.Exit(1)
		}

		fmt.Printf("Worker %d: completed task %d (semaphore count=%d)\n", workerID, task, sem.Count())
	}

	// Count down latch to signal completion
	latch.CountDownOne()

	fmt.Printf("Worker %d: finished\n", workerID)
}
