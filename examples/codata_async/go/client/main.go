// Package main implements a client that demonstrates ZeroSHM's Future and
// Lazy primitives in a computation service scenario.
//
// Future demo:
//   - Creates a shared memory segment with a queue and 3 futures
//   - Submits 3 computation requests (sum of 1..N) via the queue
//   - Waits on each future and prints the result
//
// Lazy demo:
//   - Creates a lazy value for an expensive computation (Fibonacci(30))
//   - Tries to force the computation (may win or lose the race with the
//     service process)
//   - Reads and prints the cached result
package main

import (
	"fmt"
	"os"
	"time"

	zeroshm "github.com/aguasonic/zeroshm/zeroshm"
)

const (
	segmentName   = "/zeroshm_codata_async"
	memorySize    = 1024 * 1024 // 1MB
	maxEntries    = 128
	perm          = os.FileMode(0666)
	queueName     = "requests"
	queueCapacity = 32
	numFutures    = 3
	lazyName      = "fibonacci"
)

// sum1toN computes the sum of integers from 1 to N.
func sum1toN(n int64) int64 {
	return n * (n + 1) / 2
}

// fibonacci computes the Nth Fibonacci number iteratively.
func fibonacci(n int64) int64 {
	if n <= 0 {
		return 0
	}
	if n == 1 {
		return 1
	}
	a, b := int64(0), int64(1)
	for i := int64(2); i <= n; i++ {
		a, b = b, a+b
	}
	return b
}

func main() {
	fmt.Println("=== ZeroSHM Codata Async: Go Client ===")

	// Clean up any existing segment from a previous run
	_ = zeroshm.UnlinkName(segmentName)

	// Create shared memory segment
	mem, err := zeroshm.NewMemory(segmentName, memorySize, maxEntries, perm)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create memory: %v\n", err)
		os.Exit(1)
	}
	defer mem.Unlink()

	// Create queue for computation requests
	queue, err := zeroshm.NewQueue[int64](mem, queueName, queueCapacity)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create queue: %v\n", err)
		os.Exit(1)
	}

	// Create 3 futures for the 3 computations
	var futures []*zeroshm.Future[int64]
	futureNames := []string{"future_0", "future_1", "future_2"}
	for _, name := range futureNames {
		f, err := zeroshm.NewFuture[int64](mem, name)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create future %s: %v\n", name, err)
			os.Exit(1)
		}
		futures = append(futures, f)
	}

	// Create lazy value for Fibonacci computation
	lazy, err := zeroshm.NewLazy[int64](mem, lazyName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create lazy: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Client: created shared memory with queue, 3 futures, and lazy value")

	// Start a goroutine to force the lazy computation (race with the service)
	// This demonstrates that only one process actually computes the value
	go func() {
		start := time.Now()
		result, err := lazy.Force(func() (int64, error) {
			fmt.Println("Client: computing Fibonacci(30)...")
			// Simulate an expensive computation
			time.Sleep(100 * time.Millisecond)
			return fibonacci(30), nil
		})
		elapsed := time.Since(start)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Client: lazy computation failed: %v\n", err)
			return
		}
		fmt.Printf("Client: got lazy result=%d (elapsed=%v)\n", result, elapsed)
	}()

	// Future demo: submit 3 computation requests
	// Each request is the N value for "sum of 1..N"
	requests := []int64{10, 100, 1000}
	fmt.Println("Client: submitting computation requests...")
	for i, n := range requests {
		if !queue.Push(n) {
			fmt.Fprintf(os.Stderr, "Client: failed to push request %d\n", i)
			os.Exit(1)
		}
		fmt.Printf("Client: submitted request %d: sum(1..%d)\n", i, n)
	}

	// Wait for the service to process all requests
	// The service will set each future when it completes a computation
	fmt.Println("Client: waiting for computation results...")
	for i, f := range futures {
		result, err := f.Get()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Client: failed to get result for request %d: %v\n", i, err)
			os.Exit(1)
		}
		expected := sum1toN(requests[i])
		status := "OK"
		if result != expected {
			status = "MISMATCH"
		}
		fmt.Printf("Client: result %d: sum(1..%d) = %d (expected %d) [%s]\n",
			i, requests[i], result, expected, status)
	}

	// Wait for the lazy goroutine to finish
	time.Sleep(500 * time.Millisecond)

	// Read the lazy value directly (should be cached now)
	result, err := lazy.Peek()
	if err == zeroshm.LazyNotReady {
		fmt.Println("Client: lazy value not yet computed (service may be computing)")
		result, err = lazy.Get()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Client: failed to get lazy value: %v\n", err)
			os.Exit(1)
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Client: failed to peek lazy value: %v\n", err)
		os.Exit(1)
	}
	expectedFib := fibonacci(30)
	status := "OK"
	if result != expectedFib {
		status = "MISMATCH"
	}
	fmt.Printf("Client: lazy Fibonacci(30) = %d (expected %d) [%s]\n", result, expectedFib, status)

	fmt.Println("Client: all computations completed successfully!")

	// Wait a bit for the service to finish before cleaning up
	time.Sleep(2 * time.Second)

	fmt.Println("Client: exiting and cleaning up shared memory")
}
