// Package main implements Subscriber A in the log processing pipeline.
//
// Subscriber A subscribes to stream_a and filters for ERROR-level entries.
// It demonstrates the pub-sub pattern where a subscriber applies a
// transformation (filtering) to the data it receives from a stream.
//
// The subscriber reads from the stream until it receives the sentinel
// value (-1) or the stream is closed, then reports how many ERROR
// entries it observed.
package main

import (
	"fmt"
	"os"
	"time"

	zeroshm "github.com/aguasonic/zeroshm/zeroshm"
)

const (
	segmentName = "/zeroshm_codata"
	maxEntries  = 128
	perm        = os.FileMode(0666) // Allow other processes to read/write

	// Log levels
	LogDebug = int32(0)
	LogInfo  = int32(1)
	LogWarn  = int32(2)
	LogError = int32(3)

	// Sentinel value indicating end of stream
	LogSentinel = int32(-1)
)

// logLevelName returns a human-readable name for a log level.
func logLevelName(level int32) string {
	switch level {
	case LogDebug:
		return "DEBUG"
	case LogInfo:
		return "INFO"
	case LogWarn:
		return "WARN"
	case LogError:
		return "ERROR"
	case LogSentinel:
		return "SENTINEL"
	default:
		return "UNKNOWN"
	}
}

// waitUntilReady waits for the shared memory segment to become available.
func waitUntilReady(name string, maxRetries int) (*zeroshm.Memory, error) {
	for i := 0; i < maxRetries; i++ {
		mem, err := zeroshm.OpenMemory(name, maxEntries, perm)
		if err == nil {
			return mem, nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return nil, fmt.Errorf("shared memory '%s' not available after %d retries", name, maxRetries)
}

func main() {
	// Wait for the shared memory segment to become available
	fmt.Println("Subscriber A: waiting for shared memory segment...")
	mem, err := waitUntilReady(segmentName, 100)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Subscriber A: %v\n", err)
		os.Exit(1)
	}

	// Open stream_a
	stream, err := zeroshm.OpenStream[int32](mem, "stream_a")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Subscriber A: failed to open stream_a: %v\n", err)
		os.Exit(1)
	}

	// Subscribe to the stream (increment subscriber count)
	unsub := stream.Subscribe()
	defer unsub()

	fmt.Println("Subscriber A: subscribed to stream_a, filtering for ERROR entries")

	errorCount := 0
	totalReceived := 0

	// Read from the stream until sentinel or closed
	for {
		level, ok := stream.ReadTimeout(2 * time.Second)
		if !ok {
			// Stream closed or timed out with no data
			break
		}

		if level == LogSentinel {
			fmt.Println("Subscriber A: received sentinel, stopping")
			break
		}

		totalReceived++

		// Filter for ERROR entries only
		if level == LogError {
			errorCount++
			fmt.Printf("Subscriber A: ERROR entry %d: [%s]\n", errorCount, logLevelName(level))
		}
	}

	fmt.Printf("Subscriber A: received %d total entries, %d were ERROR\n", totalReceived, errorCount)

	// Verification: we expect exactly 5 ERROR entries out of 20
	if errorCount == 5 {
		fmt.Println("Subscriber A: ERROR filter test PASSED!")
	} else {
		fmt.Printf("Subscriber A: ERROR filter test FAILED! Expected 5 errors, got %d\n", errorCount)
		os.Exit(1)
	}
}
