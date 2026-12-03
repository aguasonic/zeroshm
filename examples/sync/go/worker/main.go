// Package main implements a worker that demonstrates cross-process
// synchronization using ZeroSHM mutex and barrier primitives.
//
// The worker opens the shared memory segment created by the coordinator
// and performs 3 phases of work:
//   1. Acquire the mutex
//   2. Increment its slot in the counter array
//   3. Release the mutex
//   4. Wait at the barrier
//
// The worker ID is passed as the first command-line argument.
package main

import (
	"fmt"
	"os"
	"strconv"

	zeroshm "github.com/aguasonic/zeroshm/zeroshm"
)

const (
	segmentName = "/zeroshm_sync"
	numPhases   = 3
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

	// Open shared memory segment (read-write, required for mutex and barrier)
	mem, err := zeroshm.OpenMemory(segmentName, maxEntries)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Worker %d: failed to open memory: %v\n", workerID, err)
		os.Exit(1)
	}
	defer mem.Close()

	// Open mutex
	mtx, err := zeroshm.OpenMutex(mem, "mutex")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Worker %d: failed to open mutex: %v\n", workerID, err)
		os.Exit(1)
	}

	// Open barrier
	barrier, err := zeroshm.OpenBarrier(mem, "barrier")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Worker %d: failed to open barrier: %v\n", workerID, err)
		os.Exit(1)
	}

	// Open counter array
	counters, err := zeroshm.OpenArray[int64](mem, "counters")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Worker %d: failed to open counter array: %v\n", workerID, err)
		os.Exit(1)
	}

	fmt.Printf("Worker %d: started\n", workerID)

	// Perform 3 phases
	for phase := 0; phase < numPhases; phase++ {
		// Acquire mutex before writing to counter
		mtx.Lock()
		counters.Set(workerID, counters.Get(workerID)+1)
		mtx.Unlock()

		// Wait at barrier - all workers must complete this phase
		barrier.Wait()

		fmt.Printf("Worker %d: completed phase %d\n", workerID, phase)
	}

	fmt.Printf("Worker %d: finished all phases\n", workerID)
}
