// Gauge consumer opens the shared memory segment created by the producer and
// uses Latest.WaitAndRead() to block (zero CPU) until the producer signals a
// new value. It prints each gauge reading as it arrives.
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
	numReads     = 10
	waitTimeout  = 5 * time.Second
)

func main() {
	fmt.Println("=== ZeroSHM Latest: Gauge Consumer ===")

	// Open the existing shared memory segment
	mem, err := zeroshm.OpenMemory(shmName, 32)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open memory: %v\n", err)
		os.Exit(1)
	}
	defer mem.Close()

	// Open the Latest[float64] created by the producer
	gauge, err := zeroshm.OpenLatest[float64](mem, latestName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open Latest: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Opened Latest '%s' (current version: %d)\n", gauge.Name(), gauge.Version())

	// Read the initial value and version
	value, lastVersion := gauge.Get()
	fmt.Printf("Initial gauge value: %.1f (version %d)\n", value, lastVersion)
	fmt.Println("Waiting for gauge updates (blocking with zero CPU)...")

	// Wait for numReads changes from the producer
	count := 0
	for count < numReads {
		// WaitForChange blocks (via pthread_cond_timedwait) until the version
		// advances beyond lastVersion, or the timeout expires. This is true
		// OS-level blocking -- the thread is suspended and uses ~0% CPU.
		start := time.Now()
		value, version, changed := gauge.WaitForChange(lastVersion, waitTimeout)

		if changed {
			elapsed := time.Since(start)
			fmt.Printf("  [read %d] gauge = %.1f (version %d) after %v\n",
				count+1, value, version, elapsed.Round(time.Millisecond))
			lastVersion = version
			count++
		} else {
			// Timeout with no new value -- the producer may have finished
			fmt.Printf("  Timeout waiting for update %d (last version: %d)\n", count+1, lastVersion)
			break
		}
	}

	fmt.Printf("Consumer received %d updates. Done.\n", count)
}
