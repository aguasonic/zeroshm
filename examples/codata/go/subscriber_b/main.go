// Package main implements Subscriber B in the log processing pipeline.
//
// Subscriber B subscribes to stream_b and counts all entries it receives.
// It demonstrates the pub-sub pattern where a subscriber performs an
// aggregation (counting) over the data it receives from a stream.
//
// The subscriber reads from the stream until it receives the sentinel
// value (-1) or the stream is closed, then reports the total count.
// It expects exactly 20 entries (matching the 20 sent by the producer).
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

	expectedCount = 20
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
	fmt.Println("Subscriber B: waiting for shared memory segment...")
	mem, err := waitUntilReady(segmentName, 100)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Subscriber B: %v\n", err)
		os.Exit(1)
	}

	// Open stream_b
	stream, err := zeroshm.OpenStream[int32](mem, "stream_b")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Subscriber B: failed to open stream_b: %v\n", err)
		os.Exit(1)
	}

	// Subscribe to the stream (increment subscriber count)
	unsub := stream.Subscribe()
	defer unsub()

	fmt.Println("Subscriber B: subscribed to stream_b, counting all entries")

	count := 0
	levelCounts := map[int32]int{
		LogDebug: 0,
		LogInfo:  0,
		LogWarn:  0,
		LogError: 0,
	}

	// Read from the stream until sentinel or closed
	for {
		level, ok := stream.ReadTimeout(2 * time.Second)
		if !ok {
			// Stream closed or timed out with no data
			break
		}

		if level == LogSentinel {
			fmt.Println("Subscriber B: received sentinel, stopping")
			break
		}

		count++
		levelCounts[level]++
	}

	fmt.Printf("Subscriber B: received %d total entries\n", count)
	fmt.Printf("Subscriber B: breakdown: %d DEBUG, %d INFO, %d WARN, %d ERROR\n",
		levelCounts[LogDebug], levelCounts[LogInfo], levelCounts[LogWarn], levelCounts[LogError])

	// Verification: we expect exactly 20 entries
	if count == expectedCount {
		fmt.Println("Subscriber B: count test PASSED!")
	} else {
		fmt.Printf("Subscriber B: count test FAILED! Expected %d entries, got %d\n", expectedCount, count)
		os.Exit(1)
	}
}
