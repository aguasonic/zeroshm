// Package main implements a service that demonstrates ZeroSHM's Future and
// Lazy primitives in a computation service scenario.
//
// Future demo:
//   - Opens the queue and 3 futures created by the client
//   - Reads computation requests from the queue
//   - Computes each result (sum of 1..N) and sets the corresponding future
//
// Lazy demo:
//   - Opens the lazy value created by the client
//   - Tries to force the computation (may win or lose the race with the
//     client process)
//   - If it wins, it computes Fibonacci(30); if it loses, it gets the cached
//     result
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
	fmt.Println("=== ZeroSHM Codata Async: Go Service ===")

	// Wait for the client to create the shared memory segment and structures
	// Retry every 100ms for up to 10 seconds
	var mem *zeroshm.Memory
	var queue *zeroshm.Queue[int64]
	var futures []*zeroshm.Future[int64]
	var lazy *zeroshm.Lazy[int64]
	futureNames := []string{"future_0", "future_1", "future_2"}

	var err error
	for attempt := 0; attempt < 100; attempt++ {
		// Try to open shared memory segment (OpenMemory, not NewMemory, to avoid overwriting)
		mem, err = zeroshm.OpenMemory(segmentName, maxEntries, perm)
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}

		// Try to open queue for computation requests
		queue, err = zeroshm.OpenQueue[int64](mem, queueName)
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}

		// Try to open 3 futures
		futures = nil
		allFuturesOpened := true
		for _, name := range futureNames {
			f, ferr := zeroshm.OpenFuture[int64](mem, name)
			if ferr != nil {
				allFuturesOpened = false
				break
			}
			futures = append(futures, f)
		}
		if !allFuturesOpened {
			time.Sleep(100 * time.Millisecond)
			continue
		}

		// Try to open lazy value
		lazy, err = zeroshm.OpenLazy[int64](mem, lazyName)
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

	fmt.Println("Service: opened shared memory with queue, 3 futures, and lazy value")

	// Start a goroutine to force the lazy computation (race with the client)
	// This demonstrates that only one process actually computes the value
	go func() {
		start := time.Now()
		result, err := lazy.Force(func() (int64, error) {
			fmt.Println("Service: computing Fibonacci(30)...")
			// Simulate an expensive computation
			time.Sleep(100 * time.Millisecond)
			return fibonacci(30), nil
		})
		elapsed := time.Since(start)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Service: lazy computation failed: %v\n", err)
			return
		}
		fmt.Printf("Service: got lazy result=%d (elapsed=%v)\n", result, elapsed)
	}()

	// Future demo: read requests from the queue and process them
	fmt.Println("Service: waiting for computation requests...")
	for i := 0; i < numFutures; i++ {
		// Read a request from the queue
		n, ok := queue.Pop()
		if !ok {
			fmt.Fprintf(os.Stderr, "Service: failed to pop request %d\n", i)
			os.Exit(1)
		}

		fmt.Printf("Service: received request %d: sum(1..%d)\n", i, n)

		// Simulate some computation time
		time.Sleep(50 * time.Millisecond)

		// Compute the result
		result := sum1toN(n)

		// Set the future with the result
		if !futures[i].SetValue(result) {
			fmt.Fprintf(os.Stderr, "Service: failed to set future %d\n", i)
			os.Exit(1)
		}
		fmt.Printf("Service: computed result %d: sum(1..%d) = %d\n", i, n, result)
	}

	// Wait for the lazy goroutine to finish
	time.Sleep(500 * time.Millisecond)

	fmt.Println("Service: all requests processed!")

	// Wait a bit for the client to finish reading before cleaning up
	time.Sleep(3 * time.Second)

	fmt.Println("Service: exiting")
}
