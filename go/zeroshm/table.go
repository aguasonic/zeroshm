package zeroshm

import (
	"encoding/binary"
	"errors"
	"fmt"
	"unsafe"

	"github.com/zeebo/xxh3"
)

// Constants are defined in constants_generated.go (auto-generated from constants.pkl)

const (
	// MinNameSize is the minimum length of entry names
	MinNameSize = 3

	// MaxNameSize is the maximum length of entry names (255 bytes including null terminator)
	MaxNameSize = 254

	// NameSize is the maximum length of entry names (including null terminator)
	// Deprecated: use MaxNameSize instead
	NameSize = 255
)

// header is the table header stored at the beginning of shared memory.
// Binary layout (32 bytes):
//   - magic: uint32 (offset 0)
//   - version: uint32 (offset 4)
//   - entry_count: uint32 (offset 8)
//   - reserved: uint32 (offset 12)
//   - memory_size: uint64 (offset 16)
//   - next_offset: uint64 (offset 24)
type header struct {
	Magic      uint32
	Version    uint32
	EntryCount uint32
	MaxEntries uint32
	MemorySize uint64
	NextOffset uint64
}

// TableHeaderInfo is a read-only view of the table header for introspection.
// This type exposes header information without exposing mutable state or write methods.
type TableHeaderInfo struct {
	Magic      uint32
	Version    uint32
	EntryCount uint32
	MaxEntries uint32
	MemorySize uint64
	NextOffset uint64
}

// TableEntryView is a read-only view of a table entry for introspection.
// This type exposes entry information without exposing mutable state or write methods.
type TableEntryView struct {
	Hash   uint64
	Offset uint64
	Size   uint64
	Name   string
}

// Entry field offsets within the 384-byte entry slot.
// These constants define the binary layout shared across C++, Go, and Rust.
const (
	EntryHashOffset   = 0
	EntryOffsetOffset = 8
	EntrySizeOffset   = 16
	EntryNameOffset   = 24
	EntryNameEnd      = EntryNameOffset + NameFieldSize
)

// entry is a table entry describing a named structure.
// Binary layout (280 bytes, matches C/C++ v3):
//   - hash: uint64 (offset 0) -- xxhash3-64 of name with seed 0x2FE7
//   - offset: uint64 (offset 8) -- Supports offsets >4GB
//   - size: uint64 (offset 16) -- Supports sizes >4GB
//   - name: [256]byte (offset 24) -- null-terminated name (max 254 chars + 1 null + 1 padding)
type entry struct {
	Hash   uint64
	Offset uint64
	Size   uint64
	Name   [NameFieldSize]byte
}

// nameString returns the name as a Go string (null-terminated).
func (e *entry) nameString() string {
	for i, b := range e.Name {
		if b == 0 {
			return string(e.Name[:i])
		}
	}
	return string(e.Name[:])
}

// table manages named structures in shared memory.
type table struct {
	data       []byte
	maxEntries int
	memorySize int
}

// newTable creates or opens a table in shared memory.
// If create is true, initializes a new table; otherwise validates existing.
// Returns an error if the table size would exceed the available memory.
func newTable(data []byte, maxEntries int, memorySize int, create bool) (*table, error) {
	t := &table{
		data:       data,
		maxEntries: maxEntries,
		memorySize: memorySize,
	}

	if create {
		// Safety check: verify there's enough space for the table
		// (when opening, the actual size is read from the header in validate())
		tableSize := calculateTableSize(maxEntries)
		if tableSize > memorySize {
			return nil, fmt.Errorf("table size %d exceeds memory size %d", tableSize, memorySize)
		}
		t.initialize()
	} else {
		t.validate()
	}

	return t, nil
}

func (t *table) initialize() {
	h := t.header()
	h.Magic = TableMagic
	h.Version = TableVersion
	h.EntryCount = 0
	h.MaxEntries = uint32(t.maxEntries)
	h.MemorySize = uint64(t.memorySize)
	h.NextOffset = uint64(calculateTableSize(t.maxEntries))

	t.writeHeader(h)

	// Zero out entries
	entriesStart := HeaderSize
	entriesEnd := entriesStart + t.maxEntries*EntrySize
	for i := entriesStart; i < entriesEnd; i++ {
		t.data[i] = 0
	}
}

func (t *table) validate() {
	h := t.header()

	if h.Magic != TableMagic {
		panic(fmt.Sprintf("invalid table magic: 0x%08X (expected 0x%08X)", h.Magic, TableMagic))
	}

	if h.Version != TableVersion {
		panic(fmt.Sprintf("incompatible table version: %d (expected %d)", h.Version, TableVersion))
	}

	if int(h.EntryCount) > t.maxEntries {
		panic(fmt.Sprintf("table corruption: entry count %d exceeds maximum %d", h.EntryCount, t.maxEntries))
	}

	// Use stored memory size
	t.memorySize = int(h.MemorySize)
}

// header returns a copy of the table header.
func (t *table) header() *header {
	return &header{
		Magic:      binary.LittleEndian.Uint32(t.data[TableMagicOffset : TableMagicOffset+U32Size]),
		Version:    binary.LittleEndian.Uint32(t.data[TableVersionOffset : TableVersionOffset+U32Size]),
		EntryCount: binary.LittleEndian.Uint32(t.data[TableEntryCountOffset : TableEntryCountOffset+U32Size]),
		MaxEntries: binary.LittleEndian.Uint32(t.data[TableMaxEntriesOffset : TableMaxEntriesOffset+U32Size]),
		MemorySize: binary.LittleEndian.Uint64(t.data[TableMemorySizeOffset : TableMemorySizeOffset+U64Size]),
		NextOffset: binary.LittleEndian.Uint64(t.data[TableNextOffsetOffset : TableNextOffsetOffset+U64Size]),
	}
}

func (t *table) writeHeader(h *header) {
	binary.LittleEndian.PutUint32(t.data[TableMagicOffset:TableMagicOffset+U32Size], h.Magic)
	binary.LittleEndian.PutUint32(t.data[TableVersionOffset:TableVersionOffset+U32Size], h.Version)
	binary.LittleEndian.PutUint32(t.data[TableEntryCountOffset:TableEntryCountOffset+U32Size], h.EntryCount)
	binary.LittleEndian.PutUint32(t.data[TableMaxEntriesOffset:TableMaxEntriesOffset+U32Size], h.MaxEntries)
	binary.LittleEndian.PutUint64(t.data[TableMemorySizeOffset:TableMemorySizeOffset+U64Size], h.MemorySize)
	binary.LittleEndian.PutUint64(t.data[TableNextOffsetOffset:TableNextOffsetOffset+U64Size], h.NextOffset)
}

// entry returns a pointer to the entry at the given index.
func (t *table) entry(index int) *entry {
	if index < 0 || index >= t.maxEntries {
		panic(fmt.Sprintf("entry index %d out of bounds", index))
	}
	offset := HeaderSize + index*EntrySize
	return (*entry)(unsafe.Pointer(&t.data[offset]))
}

// find looks up an entry by name (hash-first comparison with string fallback).
func (t *table) find(name string) *entry {
	if err := validateName(name); err != nil {
		return nil
	}
	h := t.header()
	hash := xxh3.HashStringSeed(name, XXHashSeed)
	for i := 0; i < int(h.EntryCount); i++ {
		e := t.entry(i)
		if e.Hash == hash && e.nameString() == name {
			return e
		}
	}
	return nil
}

// validateName checks that a name is within the allowed length range.
func validateName(name string) error {
	if len(name) < MinNameSize {
		return fmt.Errorf("name too short: %d characters (min %d)", len(name), MinNameSize)
	}
	if len(name) > MaxNameSize {
		return fmt.Errorf("name too long: %d characters (max %d)", len(name), MaxNameSize)
	}
	return nil
}

// add adds a new entry to the table.
func (t *table) add(name string, offset uint64, size uint64) error {
	if err := validateName(name); err != nil {
		return err
	}

	h := t.header()
	if int(h.EntryCount) >= t.maxEntries {
		return errors.New("table full")
	}

	if t.find(name) != nil {
		return errors.New("name already exists")
	}

	// Get the entry slot
	e := t.entry(int(h.EntryCount))

	// Compute hash and store
	e.Hash = xxh3.HashStringSeed(name, XXHashSeed)

	// Clear and set name
	for i := range e.Name {
		e.Name[i] = 0
	}
	copy(e.Name[:], name)

	// Set offset and size using struct fields (Go lays them out at the correct offsets)
	e.Offset = offset
	e.Size = size

	// Increment entry count
	h.EntryCount++
	binary.LittleEndian.PutUint32(t.data[TableEntryCountOffset:TableEntryCountOffset+U32Size], h.EntryCount)

	return nil
}

// allocate reserves space for a new structure.
func (t *table) allocate(size int, alignment int) int {
	h := t.header()

	// Align the offset
	aligned := (int(h.NextOffset) + alignment - 1) &^ (alignment - 1)
	result := aligned

	// Check bounds
	if aligned+size > t.memorySize {
		panic(fmt.Sprintf("allocation of %d bytes at offset %d would exceed memory size %d",
			size, aligned, t.memorySize))
	}

	// Update next offset
	binary.LittleEndian.PutUint64(t.data[TableNextOffsetOffset:TableNextOffsetOffset+U64Size], uint64(aligned+size))

	return result
}

// entryCount returns the number of entries in the table.
func (t *table) entryCount() int {
	return int(t.header().EntryCount)
}

// nextOffset returns the next allocation offset.
func (t *table) nextOffset() uint64 {
	return t.header().NextOffset
}

// entries returns a slice of all entries.
func (t *table) entries() []*entry {
	count := t.entryCount()
	entries := make([]*entry, count)
	for i := 0; i < count; i++ {
		entries[i] = t.entry(i)
	}
	return entries
}

// remove removes an entry from the table by name.
// Subsequent entries are shifted down to fill the gap.
func (t *table) remove(name string) error {
	h := t.header()
	if h.EntryCount == 0 {
		return errors.New("table is empty")
	}

	// Find the entry index
	index := -1
	for i := 0; i < int(h.EntryCount); i++ {
		e := t.entry(i)
		if e.nameString() == name {
			index = i
			break
		}
	}

	if index == -1 {
		return fmt.Errorf("entry '%s' not found", name)
	}

	// Shift entries down
	for i := index; i < int(h.EntryCount)-1; i++ {
		currentOffset := HeaderSize + i*EntrySize
		nextOffset := HeaderSize + (i+1)*EntrySize
		copy(t.data[currentOffset:currentOffset+EntrySize], t.data[nextOffset:nextOffset+EntrySize])
	}

	// Clear the last entry
	lastIndex := int(h.EntryCount) - 1
	lastEntry := t.entry(lastIndex)
	lastEntry.Hash = 0
	for i := range lastEntry.Name {
		lastEntry.Name[i] = 0
	}
	lastEntry.Offset = 0
	lastEntry.Size = 0

	// Decrement entry count
	h.EntryCount--
	binary.LittleEndian.PutUint32(t.data[TableEntryCountOffset:TableEntryCountOffset+U32Size], h.EntryCount)

	return nil
}

// calculateTableSize returns the total size of a table with the given max entries.
func calculateTableSize(maxEntries int) int {
	return HeaderSize + maxEntries*EntrySize
}

// headerInfo returns a read-only view of the table header.
func (t *table) headerInfo() TableHeaderInfo {
	h := t.header()
	return TableHeaderInfo{
		Magic:      h.Magic,
		Version:    h.Version,
		EntryCount: h.EntryCount,
		MaxEntries: h.MaxEntries,
		MemorySize: h.MemorySize,
		NextOffset: h.NextOffset,
	}
}

// entryViews returns read-only views of all entries in the table.
func (t *table) entryViews() []TableEntryView {
	count := t.entryCount()
	views := make([]TableEntryView, count)
	for i := 0; i < count; i++ {
		e := t.entry(i)
		views[i] = TableEntryView{
			Hash:   e.Hash,
			Offset: e.Offset,
			Size:   e.Size,
			Name:   e.nameString(),
		}
	}
	return views
}
