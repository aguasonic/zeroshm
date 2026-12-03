// Package zeroshm provides high-performance cross-language shared memory system.
//
// ZeroSHM implements a binary format for data structures in shared memory
// that can be accessed from multiple processes and programming languages.
// This Go implementation is binary-compatible with the C++ and Rust versions.
//
// # Platform support
//
// The shared-memory backend is POSIX shared memory and is supported on Linux
// and macOS: Linux maps names under /dev/shm (see memory_linux.go), while macOS
// uses the POSIX shm_open API (see memory_darwin.go). The package still compiles
// on every GOOS, but on unsupported targets NewMemory and OpenMemory return a
// clear "not supported" error rather than failing the build (see memory_windows.go
// and memory_unsupported.go). A backend for another OS only needs to implement the
// small set of methods in memory_linux.go; contributions are welcome. Note that
// cross-language interop additionally requires the C++/Rust sides to use the
// same OS shared-memory scheme, so a Go-only backend would be Go-to-Go on that platform.
package zeroshm

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"

	"github.com/zeebo/xxh3"
)

// ErrReadOnly is returned when attempting a mutating operation on read-only memory.
var ErrReadOnly = errors.New("operation not allowed on read-only memory")

// Memory wraps a POSIX shared memory segment and its metadata table.
type Memory struct {
	name       string
	size       int
	maxEntries int
	fd         int
	data       []byte
	table      *table
	owner      bool
	readonly   bool
	perm       fs.FileMode
}

// osSegmentName converts a logical segment name (message topic, up to 254 chars)
// to a short OS-level name suitable for shm_open (macOS) or /dev/shm (Linux).
// Uses xxhash3 with the same seed as the table for consistency.
// The result is "/z" + 16 hex digits = 18 chars, well under the 30-char macOS limit.
func osSegmentName(name string) string {
	if len(name) == 0 || name[0] != '/' {
		name = "/" + name
	}
	hash := xxh3.HashStringSeed(name, XXHashSeed)
	return fmt.Sprintf("/z%016x", hash)
}

// unsupportedOSError reports that POSIX shared memory is unavailable on the
// current GOOS. zeroshm supports Linux (via /dev/shm) and macOS (via shm_open).
func unsupportedOSError() error {
	return fmt.Errorf("zeroshm: shared memory requires Linux or macOS (POSIX shared memory); "+
		"GOOS %q is not supported (contributions welcome)", runtime.GOOS)
}

// NewMemory creates a new shared memory segment.
// name should start with "/" (e.g., "/myshm")
// size is the total size in bytes
// maxEntries is the maximum number of table entries (default 64 if 0)
// perm is the file permissions for the segment (default 0600, owner-only)
func NewMemory(name string, size int, maxEntries int, perm ...fs.FileMode) (*Memory, error) {
	if maxEntries == 0 {
		maxEntries = 64
	}

	p := fs.FileMode(0600)
	if len(perm) > 0 {
		p = perm[0]
	}

	m := &Memory{
		name:       name,
		size:       size,
		maxEntries: maxEntries,
		fd:         -1,
		owner:      true,
		perm:       p,
	}

	if err := m.create(); err != nil {
		return nil, err
	}

	// Initialize table
	var err error
	m.table, err = newTable(m.data, maxEntries, size, true)
	if err != nil {
		m.Close()
		return nil, err
	}

	return m, nil
}

// OpenMemory opens an existing shared memory segment.
// perm is the file permissions for the segment (default 0600, owner-only).
// Note: permissions are ignored for existing files, but stored for consistency.
func OpenMemory(name string, maxEntries int, perm ...fs.FileMode) (*Memory, error) {
	if maxEntries == 0 {
		maxEntries = 64
	}

	p := fs.FileMode(0600)
	if len(perm) > 0 {
		p = perm[0]
	}

	m := &Memory{
		name:       name,
		maxEntries: maxEntries,
		fd:         -1,
		owner:      false,
		perm:       p,
	}

	if err := m.open(); err != nil {
		return nil, err
	}

	// Open existing table
	var err error
	m.table, err = newTable(m.data, maxEntries, m.size, false)
	if err != nil {
		m.Close()
		return nil, err
	}

	return m, nil
}

// OpenMemoryReadonly opens an existing shared memory segment in read-only mode.
// Maps with PROT_READ only -- cannot modify data.
// Mutating operations (Allocate, Remove) will fail.
//
// This is a defense-in-depth measure: if a reader process is compromised,
// the OS kernel prevents it from modifying shared memory contents.
func OpenMemoryReadonly(name string, maxEntries int, perm ...fs.FileMode) (*Memory, error) {
	if maxEntries == 0 {
		maxEntries = 64
	}

	p := fs.FileMode(0600)
	if len(perm) > 0 {
		p = perm[0]
	}

	m := &Memory{
		name:       name,
		maxEntries: maxEntries,
		fd:         -1,
		owner:      false,
		readonly:   true,
		perm:       p,
	}

	if err := m.open(); err != nil {
		return nil, err
	}

	// Open existing table
	var err error
	m.table, err = newTable(m.data, maxEntries, m.size, false)
	if err != nil {
		m.Close()
		return nil, err
	}

	return m, nil
}

// Size returns the total size of the shared memory segment.
func (m *Memory) Size() int {
	return m.size
}

// Name returns the name of the shared memory segment.
func (m *Memory) Name() string {
	return m.name
}

// IsOwner returns true if this instance created the shared memory.
func (m *Memory) IsOwner() bool {
	return m.owner
}

// IsReadOnly returns true if this Memory was opened in read-only mode.
func (m *Memory) IsReadOnly() bool {
	return m.readonly
}

// Allocate reserves space in shared memory and adds an entry to the table.
// Returns an error if the memory was opened in read-only mode.
func (m *Memory) Allocate(name string, size int) (int, error) {
	if m.readonly {
		return 0, ErrReadOnly
	}
	offset := m.table.allocate(size, 8)
	if err := m.table.add(name, uint64(offset), uint64(size)); err != nil {
		return 0, err
	}
	return offset, nil
}

// Find looks up an entry in the table, returning a read-only view.
// Returns nil if the entry is not found.
func (m *Memory) Find(name string) *TableEntryView {
	e := m.table.find(name)
	if e == nil {
		return nil
	}
	return &TableEntryView{
		Hash:   e.Hash,
		Offset: e.Offset,
		Size:   e.Size,
		Name:   e.nameString(),
	}
}

// Remove removes an entry from the table by name.
// Returns an error if the memory was opened in read-only mode.
func (m *Memory) Remove(name string) error {
	if m.readonly {
		return ErrReadOnly
	}
	return m.table.remove(name)
}

// dump writes the entire shared memory segment to a file for debugging.
// WARNING: Shared memory may contain sensitive data from multiple processes.
// The file is written with 0600 permissions (owner-only) to limit exposure.
// This method is internal (unexported) to prevent accidental data leakage.
func (m *Memory) dump(path string) error {
	return os.WriteFile(path, m.data, 0600)
}

// TableHeaderInfo returns a read-only view of the table header.
func (m *Memory) TableHeaderInfo() TableHeaderInfo {
	return m.table.headerInfo()
}

// TableEntryViews returns read-only views of all entries in the table.
func (m *Memory) TableEntryViews() []TableEntryView {
	return m.table.entryViews()
}

// TableEntryCount returns the number of entries in the table.
func (m *Memory) TableEntryCount() int {
	return m.table.entryCount()
}

// TableMaxEntries returns the maximum number of entries this table can hold.
func (m *Memory) TableMaxEntries() int {
	return m.table.maxEntries
}

// TableNextOffset returns the next allocation offset.
func (m *Memory) TableNextOffset() uint64 {
	return m.table.nextOffset()
}
