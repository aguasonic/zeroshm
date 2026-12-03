// Package main implements a mini job scheduler that demonstrates the
// composition of multiple ZeroSHM structures in a single program.
//
// The scheduler uses:
//   - Memory: shared memory segment containing all structures
//   - Queue: job submission queue (MPMC)
//   - Array: job results storage
//   - Mutex: protects the results array from concurrent writes
//   - Barrier: synchronizes workers at startup
//   - Channel: async completion notifications from workers
//   - Semaphore: limits concurrent job execution to 4
//   - Latest: broadcasts scheduler status (idle/processing/completed)
//
// Architecture:
//   Submitter --> Queue --> Workers (Semaphore-limited) --> Results Array
//                              |
//                              +--> Channel --> Main (verifies completion)
//                              +--> Barrier (startup sync)
//
// All inter-component communication uses ZeroSHM structures, demonstrating
// that they can compose into a coherent system even within a single process.
package main

import (
	"fmt"
	"os"
	"sync"
	"time"

	zeroshm "github.com/aguasonic/zeroshm/zeroshm"
)

const (
	segmentName   = "/zeroshm_kitchen_sink"
	memorySize    = 256 * 1024 // 256KB
	maxEntries    = 128
	perm          = os.FileMode(0666)
	numJobs       = 10
	numWorkers    = 4
	queueCapacity = 16 + 4 // 16 jobs + 4 sentinels
	channelCap    = 16
	semaphoreCap  = 4

	// Sentinel value indicating no more jobs
	jobSentinel = int64(-1)

	// Scheduler status values (for Latest)
	StatusIdle       = int32(0)
	StatusProcessing = int32(1)
	StatusCompleted  = int32(2)
)

// statusName returns a human-readable name for a scheduler status.
func statusName(status int32) string {
	switch status {
	case StatusIdle:
		return "idle"
	case StatusProcessing:
		return "processing"
	case StatusCompleted:
		return "completed"
	default:
		return "unknown"
	}
}

func main() {
	// Clean up any existing segment from a previous run
	_ = zeroshm.UnlinkName(segmentName)

	fmt.Println("=== ZeroSHM Kitchen Sink: Mini Job Scheduler ===")

	// Create shared memory segment
	mem, err := zeroshm.NewMemory(segmentName, memorySize, maxEntries, perm)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create memory: %v\n", err)
		os.Exit(1)
	}
	defer mem.Unlink()

	// Create Queue for job submissions (MPMC)
	jobQueue, err := zeroshm.NewQueue[int64](mem, "job_queue", queueCapacity)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create job queue: %v\n", err)
		os.Exit(1)
	}

	// Create Array for job results
	results, err := zeroshm.NewArray[int64](mem, "results", numJobs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create results array: %v\n", err)
		os.Exit(1)
	}

	// Create Mutex to protect results array
	resultMutex, err := zeroshm.NewMutex(mem, "result_mutex")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create mutex: %v\n", err)
		os.Exit(1)
	}

	// Create Barrier for worker synchronization
	barrier, err := zeroshm.NewBarrier(mem, "worker_barrier", int32(numWorkers))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create barrier: %v\n", err)
		os.Exit(1)
	}

	// Create Channel for completion notifications
	doneChannel, err := zeroshm.NewChannel[int64](mem, "done_channel", channelCap)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create channel: %v\n", err)
		os.Exit(1)
	}

	// Create Semaphore to limit concurrent execution
	semaphore, err := zeroshm.NewSemaphore(mem, "job_semaphore", int32(semaphoreCap), int32(semaphoreCap))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create semaphore: %v\n", err)
		os.Exit(1)
	}

	// Create Latest for scheduler status broadcast
	status, err := zeroshm.NewLatest[int32](mem, "status", StatusIdle)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create status Latest: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Created shared memory with: Queue(%d), Array(%d), Mutex, Barrier(%d), Channel(%d), Semaphore(%d), Latest\n",
		queueCapacity, numJobs, numWorkers, channelCap, semaphoreCap)

	// Set status to processing
	status.Set(StatusProcessing)
	fmt.Printf("Status: %s\n", statusName(StatusProcessing))

	// Wait group for all goroutines
	var wg sync.WaitGroup

	// Spawn submitter goroutine
	wg.Add(1)
	go func() {
		defer wg.Done()
		fmt.Println("Submitter: submitting jobs...")
		for jobID := int64(0); jobID < numJobs; jobID++ {
			if !jobQueue.Push(jobID) {
				fmt.Fprintf(os.Stderr, "Submitter: failed to push job %d (queue full)\n", jobID)
				os.Exit(1)
			}
			fmt.Printf("Submitter: submitted job %d\n", jobID)
			time.Sleep(50 * time.Millisecond) // Simulate submission delay
		}

		// Push sentinel values to signal workers to exit (one per worker)
		for i := 0; i < numWorkers; i++ {
			if !jobQueue.Push(jobSentinel) {
				fmt.Fprintf(os.Stderr, "Submitter: failed to push sentinel %d (queue full)\n", i)
				os.Exit(1)
			}
		}
		fmt.Println("Submitter: all jobs + sentinels submitted")
	}()

	// Spawn worker goroutines
	for workerID := 0; workerID < numWorkers; workerID++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			worker(workerID, barrier, jobQueue, results, resultMutex, semaphore, doneChannel)
		}(workerID)
	}

	// Wait for all jobs to complete by receiving notifications from channel
	fmt.Println("Main: waiting for job completions...")
	completed := 0
	for completed < numJobs {
		jobID, ok := doneChannel.Receive()
		if ok {
			completed++
			fmt.Printf("Main: job %d completed (total: %d/%d)\n", jobID, completed, numJobs)
		} else {
			// Channel might be temporarily empty, wait briefly and retry
			time.Sleep(10 * time.Millisecond)
		}
	}

	// Set status to completed
	status.Set(StatusCompleted)
	fmt.Printf("Status: %s\n", statusName(StatusCompleted))

	// Wait for all goroutines to finish
	wg.Wait()

	// Verify results
	fmt.Println("\nVerifying results:")
	allCorrect := true
	for i := 0; i < numJobs; i++ {
		result := results.Get(i)
		expected := int64(i) * 2
		status := "OK"
		if result != expected {
			status = "FAIL"
			allCorrect = false
		}
		fmt.Printf("  results[%d] = %d (expected %d) [%s]\n", i, result, expected, status)
	}

	if allCorrect {
		fmt.Println("\nKitchen Sink test PASSED!")
	} else {
		fmt.Println("\nKitchen Sink test FAILED!")
		os.Exit(1)
	}
}

// worker represents a job processing worker.
func worker(
	workerID int,
	barrier *zeroshm.Barrier,
	jobQueue *zeroshm.Queue[int64],
	results *zeroshm.Array[int64],
	resultMutex *zeroshm.Mutex,
	semaphore *zeroshm.Semaphore,
	doneChannel *zeroshm.Channel[int64],
) {
	// Wait at barrier for startup synchronization
	barrier.Wait()

	fmt.Printf("Worker %d: started\n", workerID)

	jobsProcessed := 0
	for {
		// Acquire semaphore (limits concurrent execution)
		semaphore.Acquire()

		// Try to pop a job from the queue
		jobID, ok := jobQueue.Pop()
		if !ok {
			// Queue empty, wait briefly and retry (jobs may still be arriving)
			_ = semaphore.Release()
			time.Sleep(10 * time.Millisecond)
			continue
		}

		// Check for sentinel (shutdown signal)
		if jobID == jobSentinel {
			// Release semaphore and exit
			_ = semaphore.Release()
			break
		}

		// Process the job: result = jobID * 2
		result := jobID * 2

		// Write result to array under mutex protection
		resultMutex.Lock()
		results.Set(int(jobID), result)
		resultMutex.Unlock()

		// Release semaphore
		if err := semaphore.Release(); err != nil {
			fmt.Fprintf(os.Stderr, "Worker %d: failed to release semaphore: %v\n", workerID, err)
			os.Exit(1)
		}

		// Notify completion via channel
		if !doneChannel.Send(jobID) {
			fmt.Fprintf(os.Stderr, "Worker %d: failed to send completion notification: channel closed\n", workerID)
			os.Exit(1)
		}

		jobsProcessed++
		fmt.Printf("Worker %d: processed job %d (result=%d)\n", workerID, jobID, result)
	}

	fmt.Printf("Worker %d: finished (processed %d jobs)\n", workerID, jobsProcessed)
}
