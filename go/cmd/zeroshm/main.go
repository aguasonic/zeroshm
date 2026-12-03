// zeroshm - CLI tool for inspecting and managing ZeroSHM shared memory
//
// Usage:
//
//	zeroshm <command> [arguments]
//
// Commands:
//
//	list                     List shared memory segments
//	info <shm>               Show table info for a segment
//	entries <shm>            List all entries in a segment's table
//	create <shm> <size>      Create a new shared memory segment
//	delete <shm>             Delete a shared memory segment
//	dump <shm>               Hexdump the first N bytes of a segment
//
// Structure inspection:
//
//	array <shm> <name>       Inspect an array
//	queue <shm> <name>       Inspect a queue
//	stack <shm> <name>       Inspect a stack
//	semaphore <shm> <name>   Inspect a semaphore
//	mutex <shm> <name>       Inspect a mutex
//	barrier <shm> <name>     Inspect a barrier
//	latch <shm> <name>       Inspect a latch
//	once <shm> <name>        Inspect a once flag
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/aguasonic/zeroshm/zeroshm"
)

const version = "1.0.0"

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "help", "-h", "--help":
		printUsage()
	case "version", "-v", "--version":
		fmt.Printf("zeroshm version %s\n", version)
	case "list", "ls":
		err = cmdList()
	case "info":
		err = cmdInfo(args)
	case "entries":
		err = cmdEntries(args)
	case "create":
		err = cmdCreate(args)
	case "delete", "rm":
		err = cmdDelete(args)
	case "array":
		err = cmdArray(args)
	case "queue":
		err = cmdQueue(args)
	case "stack":
		err = cmdStack(args)
	case "semaphore", "sem":
		err = cmdSemaphore(args)
	case "mutex":
		err = cmdMutex(args)
	case "barrier":
		err = cmdBarrier(args)
	case "latch":
		err = cmdLatch(args)
	case "once":
		err = cmdOnce(args)
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", cmd)
		printUsage()
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`zeroshm - CLI tool for ZeroSHM shared memory

Usage: zeroshm <command> [arguments]

Commands:
  list                     List shared memory segments
  info <shm>               Show table header for a segment
  entries <shm>            List all entries in a segment's table
  create <shm> <size>      Create a new shared memory segment
  delete <shm>             Delete a shared memory segment
Structure inspection:
  array <shm> <name>       Inspect an array
  queue <shm> <name>       Inspect a queue
  stack <shm> <name>       Inspect a stack
  semaphore <shm> <name>   Inspect a semaphore
  mutex <shm> <name>       Inspect a mutex
  barrier <shm> <name>     Inspect a barrier
  latch <shm> <name>       Inspect a latch
  once <shm> <name>        Inspect a once flag

Examples:
  zeroshm list
  zeroshm create /mydata 1048576
  zeroshm info /mydata
  zeroshm entries /mydata
  zeroshm array /mydata temperatures
  zeroshm delete /mydata

Notes:
  - <shm> is the shared memory name (e.g., /mydata or mydata)
  - Names are automatically prefixed with / if needed
`)
}

// normalizeName ensures the shm name starts with /
func normalizeName(name string) string {
	if !strings.HasPrefix(name, "/") {
		return "/" + name
	}
	return name
}

// cmdList and checkZeroSHM are defined in platform-specific files:
//   - list_linux.go: uses /dev/shm (Linux)
//   - list_darwin.go: uses sysctl/shm_open (macOS)

// formatSize formats a byte size as human-readable
func formatSize(size int64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
	)

	switch {
	case size >= GB:
		return fmt.Sprintf("%.1fG", float64(size)/GB)
	case size >= MB:
		return fmt.Sprintf("%.1fM", float64(size)/MB)
	case size >= KB:
		return fmt.Sprintf("%.1fK", float64(size)/KB)
	default:
		return fmt.Sprintf("%dB", size)
	}
}

// cmdInfo shows table header info for a segment
func cmdInfo(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: zeroshm info <shm>")
	}

	name := normalizeName(args[0])

	mem, err := zeroshm.OpenMemory(name, 64)
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", name, err)
	}
	defer mem.Close()

	header := mem.TableHeaderInfo()

	fmt.Printf("Shared Memory: %s\n", name)
	fmt.Printf("Size:          %s (%d bytes)\n", formatSize(int64(mem.Size())), mem.Size())
	fmt.Println()
	fmt.Printf("Table Header:\n")
	fmt.Printf("  Magic:       0x%08X", header.Magic)
	if header.Magic == zeroshm.TableMagic {
		fmt.Print(" (ZSHM )")
	} else {
		fmt.Print(" (invalid!)")
	}
	fmt.Println()
	fmt.Printf("  Version:     %d\n", header.Version)
	fmt.Printf("  Entries:     %d\n", header.EntryCount)
	fmt.Printf("  Max Entries: %d\n", header.MaxEntries)
	fmt.Printf("  Memory Size: %d\n", header.MemorySize)
	fmt.Printf("  Next Offset: %d (0x%X)\n", header.NextOffset, header.NextOffset)

	return nil
}

// cmdEntries lists all entries in a segment's table
func cmdEntries(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: zeroshm entries <shm>")
	}

	name := normalizeName(args[0])

	mem, err := zeroshm.OpenMemory(name, 256)
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", name, err)
	}
	defer mem.Close()

	entries := mem.TableEntryViews()

	if len(entries) == 0 {
		fmt.Printf("No entries in %s\n", name)
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tOFFSET\tSIZE\tTYPE (guess)")

	for _, entry := range entries {
		typeGuess := guessType(int(entry.Size))
		fmt.Fprintf(w, "%s\t%d\t%d\t%s\n", entry.Name, entry.Offset, entry.Size, typeGuess)
	}

	w.Flush()
	return nil
}

// guessType tries to guess the structure type based on size
func guessType(size int) string {
	switch size {
	case 4:
		return "once"
	case 8:
		return "array/signal header"
	case 12:
		return "stack header"
	case 16:
		return "semaphore/barrier/latch/queue header"
	default:
		if size > 16 {
			return "data structure"
		}
		return "unknown"
	}
}

// cmdCreate creates a new shared memory segment
func cmdCreate(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: zeroshm create <shm> <size>")
	}

	name := normalizeName(args[0])
	size, err := parseSize(args[1])
	if err != nil {
		return fmt.Errorf("invalid size: %w", err)
	}

	mem, err := zeroshm.NewMemory(name, size, 64)
	if err != nil {
		return fmt.Errorf("failed to create %s: %w", name, err)
	}
	defer mem.Close()

	fmt.Printf("Created shared memory: %s (%s)\n", name, formatSize(int64(size)))
	return nil
}

// parseSize parses a size string like "1M", "1024K", "1048576"
func parseSize(s string) (int, error) {
	s = strings.ToUpper(strings.TrimSpace(s))

	multiplier := 1
	if strings.HasSuffix(s, "K") {
		multiplier = 1024
		s = s[:len(s)-1]
	} else if strings.HasSuffix(s, "M") {
		multiplier = 1024 * 1024
		s = s[:len(s)-1]
	} else if strings.HasSuffix(s, "G") {
		multiplier = 1024 * 1024 * 1024
		s = s[:len(s)-1]
	}

	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, err
	}

	return n * multiplier, nil
}

// cmdDelete deletes a shared memory segment
func cmdDelete(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: zeroshm delete <shm>")
	}

	name := normalizeName(args[0])

	if err := zeroshm.UnlinkName(name); err != nil {
		return fmt.Errorf("failed to delete %s: %w", name, err)
	}

	fmt.Printf("Deleted shared memory: %s\n", name)
	return nil
}

// cmdArray inspects an array
func cmdArray(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: zeroshm array <shm> <name>")
	}

	name := normalizeName(args[0])
	arrayName := args[1]

	mem, err := zeroshm.OpenMemory(name, 64)
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", name, err)
	}
	defer mem.Close()

	entry := mem.Find(arrayName)
	if entry == nil {
		return fmt.Errorf("array '%s' not found", arrayName)
	}

	// Open array using public API (type parameter doesn't affect metadata read)
	arr, err := zeroshm.OpenArray[int32](mem, arrayName)
	if err != nil {
		return fmt.Errorf("failed to open array: %w", err)
	}

	fmt.Printf("Array: %s\n", arrayName)
	fmt.Printf("  Offset:   %d\n", entry.Offset)
	fmt.Printf("  Size:     %d bytes\n", entry.Size)
	fmt.Printf("  Capacity: %d elements\n", arr.Capacity())

	return nil
}

// cmdQueue inspects a queue
func cmdQueue(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: zeroshm queue <shm> <name>")
	}

	name := normalizeName(args[0])
	queueName := args[1]

	mem, err := zeroshm.OpenMemory(name, 64)
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", name, err)
	}
	defer mem.Close()

	entry := mem.Find(queueName)
	if entry == nil {
		return fmt.Errorf("queue '%s' not found", queueName)
	}

	// Open queue using public API (type parameter doesn't affect metadata read)
	q, err := zeroshm.OpenQueue[int32](mem, queueName)
	if err != nil {
		return fmt.Errorf("failed to open queue: %w", err)
	}

	fmt.Printf("Queue: %s\n", queueName)
	fmt.Printf("  Offset:   %d\n", entry.Offset)
	fmt.Printf("  Size:     %d bytes\n", entry.Size)
	fmt.Printf("  Capacity: %d\n", q.Capacity())
	fmt.Printf("  Size:     %d elements\n", q.Size())
	fmt.Printf("  Empty:    %v\n", q.Empty())
	fmt.Printf("  Full:     %v\n", q.Full())

	return nil
}

// cmdStack inspects a stack
func cmdStack(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: zeroshm stack <shm> <name>")
	}

	name := normalizeName(args[0])
	stackName := args[1]

	mem, err := zeroshm.OpenMemory(name, 64)
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", name, err)
	}
	defer mem.Close()

	entry := mem.Find(stackName)
	if entry == nil {
		return fmt.Errorf("stack '%s' not found", stackName)
	}

	// Open stack using public API (type parameter doesn't affect metadata read)
	s, err := zeroshm.OpenStack[int32](mem, stackName)
	if err != nil {
		return fmt.Errorf("failed to open stack: %w", err)
	}

	fmt.Printf("Stack: %s\n", stackName)
	fmt.Printf("  Offset:   %d\n", entry.Offset)
	fmt.Printf("  Size:     %d bytes\n", entry.Size)
	fmt.Printf("  Capacity: %d\n", s.Capacity())
	fmt.Printf("  Size:     %d elements\n", s.Size())
	fmt.Printf("  Empty:    %v\n", s.Empty())
	fmt.Printf("  Full:     %v\n", s.Full())

	return nil
}

// cmdSemaphore inspects a semaphore
func cmdSemaphore(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: zeroshm semaphore <shm> <name>")
	}

	name := normalizeName(args[0])
	semName := args[1]

	mem, err := zeroshm.OpenMemory(name, 64)
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", name, err)
	}
	defer mem.Close()

	entry := mem.Find(semName)
	if entry == nil {
		return fmt.Errorf("semaphore '%s' not found", semName)
	}

	// Open semaphore using public API
	sem, err := zeroshm.OpenSemaphore(mem, semName)
	if err != nil {
		return fmt.Errorf("failed to open semaphore: %w", err)
	}

	fmt.Printf("Semaphore: %s\n", semName)
	fmt.Printf("  Offset: %d\n", entry.Offset)
	fmt.Printf("  Size:   %d bytes\n", entry.Size)
	fmt.Printf("  Count:  %d\n", sem.Count())

	return nil
}

// cmdMutex inspects a mutex (which is a binary semaphore)
func cmdMutex(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: zeroshm mutex <shm> <name>")
	}

	name := normalizeName(args[0])
	mtxName := args[1]

	mem, err := zeroshm.OpenMemory(name, 64)
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", name, err)
	}
	defer mem.Close()

	entry := mem.Find(mtxName)
	if entry == nil {
		return fmt.Errorf("mutex '%s' not found", mtxName)
	}

	// Open mutex using public API (mutex is a binary semaphore)
	sem, err := zeroshm.OpenSemaphore(mem, mtxName)
	if err != nil {
		return fmt.Errorf("failed to open mutex: %w", err)
	}

	fmt.Printf("Mutex: %s\n", mtxName)
	fmt.Printf("  Offset: %d\n", entry.Offset)
	fmt.Printf("  Size:   %d bytes\n", entry.Size)
	fmt.Printf("  Locked: %v\n", sem.Count() == 0)

	return nil
}

// cmdBarrier inspects a barrier
func cmdBarrier(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: zeroshm barrier <shm> <name>")
	}

	name := normalizeName(args[0])
	barrierName := args[1]

	mem, err := zeroshm.OpenMemory(name, 64)
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", name, err)
	}
	defer mem.Close()

	entry := mem.Find(barrierName)
	if entry == nil {
		return fmt.Errorf("barrier '%s' not found", barrierName)
	}

	// Open barrier using public API
	bar, err := zeroshm.OpenBarrier(mem, barrierName)
	if err != nil {
		return fmt.Errorf("failed to open barrier: %w", err)
	}

	fmt.Printf("Barrier: %s\n", barrierName)
	fmt.Printf("  Offset:       %d\n", entry.Offset)
	fmt.Printf("  Size:         %d bytes\n", entry.Size)
	fmt.Printf("  Arrived:      %d / %d\n", bar.Arrived(), bar.NumParticipants())
	fmt.Printf("  Generation:   %d\n", bar.Generation())
	fmt.Printf("  Participants: %d\n", bar.NumParticipants())

	return nil
}

// cmdLatch inspects a latch
func cmdLatch(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: zeroshm latch <shm> <name>")
	}

	name := normalizeName(args[0])
	latchName := args[1]

	mem, err := zeroshm.OpenMemory(name, 64)
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", name, err)
	}
	defer mem.Close()

	entry := mem.Find(latchName)
	if entry == nil {
		return fmt.Errorf("latch '%s' not found", latchName)
	}

	// Open latch using public API
	lat, err := zeroshm.OpenLatch(mem, latchName)
	if err != nil {
		return fmt.Errorf("failed to open latch: %w", err)
	}

	fmt.Printf("Latch: %s\n", latchName)
	fmt.Printf("  Offset: %d\n", entry.Offset)
	fmt.Printf("  Size:   %d bytes\n", entry.Size)
	fmt.Printf("  Count:  %d\n", lat.Count())
	fmt.Printf("  Released: %v\n", lat.Count() == 0)

	return nil
}

// cmdOnce inspects a once flag
func cmdOnce(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: zeroshm once <shm> <name>")
	}

	name := normalizeName(args[0])
	onceName := args[1]

	mem, err := zeroshm.OpenMemory(name, 64)
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", name, err)
	}
	defer mem.Close()

	entry := mem.Find(onceName)
	if entry == nil {
		return fmt.Errorf("once flag '%s' not found", onceName)
	}

	// Open once flag using public API
	once, err := zeroshm.OpenOnce(mem, onceName)
	if err != nil {
		return fmt.Errorf("failed to open once flag: %w", err)
	}

	fmt.Printf("Once: %s\n", onceName)
	fmt.Printf("  Offset: %d\n", entry.Offset)
	fmt.Printf("  Size:   %d bytes\n", entry.Size)
	fmt.Printf("  Called: %v\n", once.IsCalled())

	return nil
}


