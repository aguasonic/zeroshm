// Package main implements a log consumer that demonstrates ZeroSHM's
// Channel and Stream primitives in a log processing pipeline.
//
// The consumer opens the shared memory segment created by the producer,
// reads log entries from the buffered channel, and publishes each entry
// to two separate streams (fan-out). This demonstrates how a single
// data source can be distributed to multiple subscribers.
//
// Upon receiving the sentinel value (-1) from the channel, the consumer
// forwards the sentinel to both streams to signal subscribers that no
// more data will arrive, then closes the streams.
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
	// Wait for the producer to create the shared memory segment
	fmt.Println("Consumer: waiting for shared memory segment...")
	mem, err := waitUntilReady(segmentName, 50)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Consumer: %v\n", err)
		os.Exit(1)
	}

	// Open the channel
	channel, err := zeroshm.OpenChannel[int32](mem, "log_channel")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Consumer: failed to open channel: %v\n", err)
		os.Exit(1)
	}

	// Open both streams
	streamA, err := zeroshm.OpenStream[int32](mem, "stream_a")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Consumer: failed to open stream_a: %v\n", err)
		os.Exit(1)
	}

	streamB, err := zeroshm.OpenStream[int32](mem, "stream_b")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Consumer: failed to open stream_b: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Consumer: connected to channel and streams")

	// Subscribe to both streams (increment subscriber count)
	subA := streamA.Subscribe()
	defer subA()
	subB := streamB.Subscribe()
	defer subB()

	// Read from channel and fan out to both streams
	count := 0
	for {
		// Use ReceiveTimeout to avoid infinite blocking
		level, ok := channel.ReceiveTimeout(5 * time.Second)
		if !ok {
			// Channel closed or timed out
			fmt.Println("Consumer: channel closed or timeout, flushing remaining...")
			break
		}

		if level == LogSentinel {
			fmt.Println("Consumer: received sentinel from channel")
			// Forward sentinel to both streams
			if !streamA.Emit(LogSentinel) {
				fmt.Fprintf(os.Stderr, "Consumer: failed to emit sentinel to stream_a\n")
			}
			if !streamB.Emit(LogSentinel) {
				fmt.Fprintf(os.Stderr, "Consumer: failed to emit sentinel to stream_b\n")
			}
			fmt.Println("Consumer: sent sentinel to both streams")
			break
		}

		// Emit to both streams (fan-out)
		if !streamA.Emit(level) {
			fmt.Fprintf(os.Stderr, "Consumer: failed to emit to stream_a (buffer full?)\n")
		}
		if !streamB.Emit(level) {
			fmt.Fprintf(os.Stderr, "Consumer: failed to emit to stream_b (buffer full?)\n")
		}

		count++
		fmt.Printf("Consumer: published entry %2d [%s] to both streams\n", count, logLevelName(level))
	}

	fmt.Printf("Consumer: processed %d entries, closing streams\n", count)

	// Close both streams to signal subscribers
	streamA.Close()
	streamB.Close()

	fmt.Println("Consumer: streams closed, exiting")
}
