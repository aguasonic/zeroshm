// Package main implements a connection pool manager that demonstrates
// advanced cross-process synchronization using ZeroSHM primitives:
// semaphore, latch, once, event, and signal.
//
// The manager creates a shared memory segment containing:
//   - A semaphore (count=3) limiting concurrent "connections"
//   - A latch (count=5) that the manager waits on until all workers complete
//   - A once flag ensuring initialization happens exactly once
//   - An event (manual-reset) for shutdown signaling
//   - A signal for "work available" notification
//   - A task counter array (one slot per worker)
//   - A total tasks counter
//
// It spawns 5 worker processes, each of which performs 3 tasks. After all
// workers complete (latch reaches zero), the manager signals the shutdown
// event and verifies the results.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	zeroshm "github.com/aguasonic/zeroshm/zeroshm"
)

const (
	segmentName   = "/zeroshm_sync_advanced"
	numWorkers    = 5
	numTasks      = 3
	memorySize    = 64 * 1024 // 64KB
	maxEntries    = 64
	semaphoreCap  = 3
	perm          = os.FileMode(0666) // Allow other processes to read/write
)

func main() {
	// Create shared memory segment
	mem, err := zeroshm.NewMemory(segmentName, memorySize, maxEntries, perm)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create memory: %v\n", err)
		os.Exit(1)
	}
	defer mem.Unlink()

	// Create semaphore (count=3) to limit concurrent connections
	sem, err := zeroshm.NewSemaphore(mem, "semaphore", int32(semaphoreCap), int32(semaphoreCap))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create semaphore: %v\n", err)
		os.Exit(1)
	}
	_ = sem

	// Create latch (count=5) - manager waits until all 5 workers complete
	latch, err := zeroshm.NewLatch(mem, "latch", int32(numWorkers))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create latch: %v\n", err)
		os.Exit(1)
	}

	// Create once flag for idempotent initialization
	once, err := zeroshm.NewOnce(mem, "once")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create once flag: %v\n", err)
		os.Exit(1)
	}
	_ = once

	// Create event (manual-reset) for shutdown signal
	event, err := zeroshm.NewEvent(mem, "event", zeroshm.EventModeManualReset)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create event: %v\n", err)
		os.Exit(1)
	}

	// Create signal for "work available" notification
	workSignal, err := zeroshm.NewSignal[int32](mem, "work_signal", 0)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create work signal: %v\n", err)
		os.Exit(1)
	}

	// Create task counter array (one slot per worker)
	taskCounts, err := zeroshm.NewArray[int64](mem, "task_counts", numWorkers)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create task counter array: %v\n", err)
		os.Exit(1)
	}

	// Create total tasks counter
	totalTasks, err := zeroshm.NewArray[int64](mem, "total_tasks", 1)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create total tasks counter: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Manager: created shared memory with semaphore(%d), latch(%d), once, event, signal, task_counts(%d), total_tasks\n",
		semaphoreCap, numWorkers, numWorkers)

	// Signal work available (set signal to 1)
	workSignal.Set(1)
	fmt.Println("Manager: signaled work available")

	// Find the worker binary path
	workerPath, err := findWorkerPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to find worker: %v\n", err)
		os.Exit(1)
	}

	// Spawn worker processes
	var wg sync.WaitGroup
	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()

			cmd := exec.Command(workerPath, strconv.Itoa(workerID))
			output, err := cmd.CombinedOutput()
			if err != nil {
				fmt.Fprintf(os.Stderr, "Worker %d failed: %v\n%s\n", workerID, err, string(output))
				return
			}
			fmt.Printf("Worker %d completed\n", workerID)
		}(i)
	}

	// Wait for all workers to finish with a timeout
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		fmt.Println("All workers completed successfully")
	case <-time.After(60 * time.Second):
		fmt.Fprintf(os.Stderr, "Timeout waiting for workers\n")
		os.Exit(1)
	}

	// Wait on latch (should already be at 0, but demonstrate the wait)
	latch.Wait()
	fmt.Println("Manager: latch reached zero, all workers finished their tasks")

	// Signal shutdown event (workers would check this before each task)
	event.Signal()
	fmt.Println("Manager: signaled shutdown event")

	// Verify results
	fmt.Println("\nTask counts per worker:")
	allCorrect := true
	for i := 0; i < numWorkers; i++ {
		val := taskCounts.Get(i)
		fmt.Printf("  worker[%d] = %d (expected %d)\n", i, val, numTasks)
		if val != int64(numTasks) {
			allCorrect = false
		}
	}

	total := totalTasks.Get(0)
	fmt.Printf("  total = %d (expected %d)\n", total, numWorkers*numTasks)
	if total != int64(numWorkers*numTasks) {
		allCorrect = false
	}

	if allCorrect {
		fmt.Println("\nAdvanced sync primitives test PASSED!")
	} else {
		fmt.Println("\nAdvanced sync primitives test FAILED!")
		os.Exit(1)
	}
}

// findWorkerPath locates the worker binary relative to the manager's
// executable location.
func findWorkerPath() (string, error) {
	// Get the directory of the current executable
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("failed to get executable path: %w", err)
	}
	exeDir := filepath.Dir(exe)

	// Check same directory first
	workerInSameDir := filepath.Join(exeDir, "worker")
	if _, err := os.Stat(workerInSameDir); err == nil {
		return workerInSameDir, nil
	}

	// Check ../worker subdirectory
	workerInSubDir := filepath.Join(exeDir, "..", "worker", "worker")
	if abs, err := filepath.Abs(workerInSubDir); err == nil {
		if _, err := os.Stat(abs); err == nil {
			return abs, nil
		}
	}

	// Check if "worker" is in PATH
	if path, err := exec.LookPath("worker"); err == nil {
		return path, nil
	}

	return "", fmt.Errorf("worker binary not found in %s, %s, or PATH", workerInSameDir, workerInSubDir)
}
