// Package main implements a log producer that demonstrates ZeroSHM's
// Channel and Stream primitives in a log processing pipeline.
//
// The producer creates a shared memory segment containing:
//   - A buffered channel (capacity 16) for sending log entries
//   - Two streams (capacity 32 each) for fan-out to subscribers
//
// It sends 20 log entries with mixed severity levels (DEBUG, INFO, WARN,
// ERROR) to the channel, then sends a sentinel value (-1) to signal
// completion. The consumer reads from the channel and publishes to both
// streams; subscribers read from the streams.
package main

import (
	"fmt"
	"os"
	"time"

	zeroshm "github.com/aguasonic/zeroshm/zeroshm"
)

const (
	segmentName = "/zeroshm_codata"
	memorySize  = 256 * 1024 // 256KB
	maxEntries  = 128
	perm        = os.FileMode(0666) // Allow other processes to read/write

	// Log levels
	LogDebug = int32(0)
	LogInfo  = int32(1)
	LogWarn  = int32(2)
	LogError = int32(3)

	// Sentinel value indicating end of stream
	LogSentinel = int32(-1)

	channelCapacity = 16
	streamCapacity  = 32
	numEntries      = 20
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

func main() {
	// Clean up any existing segment from a previous run
	_ = zeroshm.UnlinkName(segmentName)

	// Create shared memory segment
	mem, err := zeroshm.NewMemory(segmentName, memorySize, maxEntries, perm)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create memory: %v\n", err)
		os.Exit(1)
	}
	defer mem.Unlink()

	// Create buffered channel for log entries
	channel, err := zeroshm.NewChannel[int32](mem, "log_channel", channelCapacity)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create channel: %v\n", err)
		os.Exit(1)
	}

	// Create two streams for fan-out to subscribers
	streamA, err := zeroshm.NewStream[int32](mem, "stream_a", streamCapacity)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create stream_a: %v\n", err)
		os.Exit(1)
	}
	_ = streamA

	streamB, err := zeroshm.NewStream[int32](mem, "stream_b", streamCapacity)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create stream_b: %v\n", err)
		os.Exit(1)
	}
	_ = streamB

	fmt.Printf("Producer: created shared memory with channel(cap=%d), stream_a(cap=%d), stream_b(cap=%d)\n",
		channelCapacity, streamCapacity, streamCapacity)

	// Generate 20 log entries with mixed levels
	// Pattern: mostly INFO, some DEBUG, a few WARN, and 5 ERROR entries
	levels := []int32{
		LogInfo, LogDebug, LogInfo, LogWarn, LogError,
		LogInfo, LogInfo, LogDebug, LogError, LogInfo,
		LogWarn, LogInfo, LogError, LogInfo, LogInfo,
		LogDebug, LogError, LogInfo, LogWarn, LogError,
	}

	// Send all entries to the channel
	fmt.Println("Producer: sending log entries to channel...")
	for i, level := range levels {
		if !channel.Send(level) {
			fmt.Fprintf(os.Stderr, "Producer: failed to send entry %d (channel closed?)\n", i)
			os.Exit(1)
		}
		fmt.Printf("Producer: sent entry %2d [%s]\n", i+1, logLevelName(level))
		time.Sleep(50 * time.Millisecond) // Simulate processing time
	}

	// Send sentinel to signal completion
	fmt.Println("Producer: sending completion sentinel...")
	if !channel.Send(LogSentinel) {
		fmt.Fprintf(os.Stderr, "Producer: failed to send sentinel\n")
		os.Exit(1)
	}

	fmt.Printf("Producer: all %d entries + sentinel sent. Waiting for consumers...\n", numEntries)

	// Wait for consumers to finish processing before cleaning up
	// The consumer will signal completion by closing the streams
	// We wait here to give the pipeline time to complete
	time.Sleep(10 * time.Second)

	fmt.Println("Producer: exiting and cleaning up shared memory")
}
