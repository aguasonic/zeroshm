// Package main implements a coordinator that demonstrates cross-process
// synchronization using ZeroSHM mutex and barrier primitives.
//
// The coordinator creates a shared memory segment containing:
//   - A mutex for mutual exclusion
//   - A barrier with 4 participants for phase synchronization
//   - A counter array with 4 slots
//
// It then spawns 4 worker processes, each of which:
//   1. Acquires the mutex before writing to the counter array
//   2. Increments its slot in the counter
//   3. Releases the mutex
//   4. Waits at the barrier
//
// This is repeated for 3 phases, so each worker increments its counter 3 times.
// After all workers exit, the coordinator verifies the final counter values.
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
	segmentName    = "/zeroshm_sync"
	numWorkers     = 4
	numPhases      = 3
	memorySize     = 64 * 1024 // 64KB
	maxEntries     = 64
	perm           = os.FileMode(0666) // Allow other processes to read/write
)

func main() {
	// Create shared memory segment
	mem, err := zeroshm.NewMemory(segmentName, memorySize, maxEntries, perm)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create memory: %v\n", err)
		os.Exit(1)
	}
	defer mem.Unlink()

	// Create mutex
	mtx, err := zeroshm.NewMutex(mem, "mutex")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create mutex: %v\n", err)
		os.Exit(1)
	}
	_ = mtx

	// Create barrier with numWorkers participants
	barrier, err := zeroshm.NewBarrier(mem, "barrier", int32(numWorkers))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create barrier: %v\n", err)
		os.Exit(1)
	}
	_ = barrier

	// Create counter array with numWorkers slots
	counters, err := zeroshm.NewArray[int64](mem, "counters", numWorkers)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create counter array: %v\n", err)
		os.Exit(1)
	}
	_ = counters

	fmt.Printf("Coordinator: created shared memory with mutex, barrier(%d), and counter array(%d)\n", numWorkers, numWorkers)

	// Find the worker binary path (assumes coordinator and worker are built
	// in the same parent directory)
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

	// Verify final counter values
	fmt.Println("\nFinal counter values:")
	allCorrect := true
	for i := 0; i < numWorkers; i++ {
		val := counters.Get(i)
		fmt.Printf("  counters[%d] = %d (expected %d)\n", i, val, numPhases)
		if val != int64(numPhases) {
			allCorrect = false
		}
	}

	if allCorrect {
		fmt.Println("\nSync primitives test PASSED!")
	} else {
		fmt.Println("\nSync primitives test FAILED!")
		os.Exit(1)
	}
}

// findWorkerPath locates the worker binary relative to the coordinator's
// executable location. It checks the same directory first, then the
// ../worker subdirectory.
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
