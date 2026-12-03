package zeroshm

import (
	"testing"
)

// TestTableNewCreate tests creating a new table.
func TestTableNewCreate(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	table, err := newTable(data, 64, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}

	h := table.header()
	if h.Magic != TableMagic {
		t.Errorf("Magic = 0x%08X, want 0x%08X", h.Magic, TableMagic)
	}
	if h.Version != TableVersion {
		t.Errorf("Version = %d, want %d", h.Version, TableVersion)
	}
	if h.EntryCount != 0 {
		t.Errorf("EntryCount = %d, want 0", h.EntryCount)
	}
	if h.MaxEntries != 64 {
		t.Errorf("MaxEntries = %d, want 64", h.MaxEntries)
	}
	if h.MemorySize != 1024*1024 {
		t.Errorf("MemorySize = %d, want %d", h.MemorySize, 1024*1024)
	}
}

// TestTableNewOpen tests opening an existing table.
func TestTableNewOpen(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	table, err := newTable(data, 64, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}

	// Add an entry
	if err := table.add("test_entry", 1000, 64); err != nil {
		t.Fatalf("Add failed: %v", err)
	}

	// Open the same table (validate mode)
	table2, err := newTable(data, 64, 0, false)
	if err != nil {
		t.Fatalf("newTable open failed: %v", err)
	}
	h := table2.header()
	if h.EntryCount != 1 {
		t.Errorf("EntryCount = %d, want 1", h.EntryCount)
	}
}

// TestTableHeader tests the Header method.
func TestTableHeader(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	table, err := newTable(data, 64, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}

	h := table.header()
	if h == nil {
		t.Fatal("Header() returned nil")
	}
	if h.MaxEntries != 64 {
		t.Errorf("MaxEntries = %d, want 64", h.MaxEntries)
	}
}

// TestTableEntry tests the Entry method.
func TestTableEntry(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	table, err := newTable(data, 64, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}

	// Valid index
	e := table.entry(0)
	if e == nil {
		t.Fatal("Entry(0) returned nil")
	}
	if e.nameString() != "" {
		t.Errorf("Entry(0).nameString() = %q, want empty", e.nameString())
	}

	// Invalid index should panic
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Error("Entry(-1) should panic")
			}
		}()
		table.entry(-1)
	}()

	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Error("Entry(64) should panic")
			}
		}()
		table.entry(64)
	}()
}

// TestTableFind tests the Find method.
func TestTableFind(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	table, err := newTable(data, 64, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}

	// Find non-existent entry
	e := table.find("nonexistent")
	if e != nil {
		t.Error("Find(nonexistent) should return nil")
	}

	// Add entries and find them
	if err := table.add("alpha", 1000, 64); err != nil {
		t.Fatalf("Add alpha failed: %v", err)
	}
	if err := table.add("beta", 2000, 128); err != nil {
		t.Fatalf("Add beta failed: %v", err)
	}

	e = table.find("alpha")
	if e == nil {
		t.Fatal("Find(alpha) should return entry")
	}
	if e.nameString() != "alpha" {
		t.Errorf("NameString() = %q, want alpha", e.nameString())
	}
	if e.Offset != 1000 {
		t.Errorf("Offset = %d, want 1000", e.Offset)
	}
	if e.Size != 64 {
		t.Errorf("Size = %d, want 64", e.Size)
	}

	e = table.find("beta")
	if e == nil {
		t.Fatal("Find(beta) should return entry")
	}
	if e.Offset != 2000 {
		t.Errorf("Offset = %d, want 2000", e.Offset)
	}
}

// TestTableAdd tests the Add method.
func TestTableAdd(t *testing.T) {
	data := make([]byte, calculateTableSize(4))
	table, err := newTable(data, 4, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}

	// Add valid entries
	if err := table.add("entry1", 1000, 64); err != nil {
		t.Fatalf("Add entry1 failed: %v", err)
	}
	if err := table.add("entry2", 2000, 128); err != nil {
		t.Fatalf("Add entry2 failed: %v", err)
	}
	if err := table.add("entry3", 3000, 256); err != nil {
		t.Fatalf("Add entry3 failed: %v", err)
	}
	if err := table.add("entry4", 4000, 512); err != nil {
		t.Fatalf("Add entry4 failed: %v", err)
	}

	// Table should now be full
	if table.entryCount() != 4 {
		t.Errorf("EntryCount = %d, want 4", table.entryCount())
	}

	// Adding to full table should fail
	err = table.add("entry5", 5000, 64)
	if err == nil {
		t.Error("Add to full table should fail")
	}
}

// TestTableAddDuplicate tests adding a duplicate name.
func TestTableAddDuplicate(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	table, err := newTable(data, 64, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}

	if err := table.add("dup", 1000, 64); err != nil {
		t.Fatalf("Add dup failed: %v", err)
	}

	err = table.add("dup", 2000, 128)
	if err == nil {
		t.Error("Add duplicate name should fail")
	}
}

// TestTableAddLongName tests adding a name that's too long.
func TestTableAddLongName(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	table, err := newTable(data, 64, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}

	// NameSize is 255, so a 255-char name should fail
	longName := ""
	for i := 0; i < 255; i++ {
		longName += "a"
	}

	err = table.add(longName, 1000, 64)
	if err == nil {
		t.Error("Add with name too long should fail")
	}
}

// TestTableAllocate tests the Allocate method.
func TestTableAllocate(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	table, err := newTable(data, 64, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}

	// Initial NextOffset should be the table size
	tableSize := calculateTableSize(64)
	if table.nextOffset() != uint64(tableSize) {
		t.Errorf("Initial NextOffset = %d, want %d", table.nextOffset(), tableSize)
	}

	// Allocate 64 bytes with alignment 8
	offset := table.allocate(64, 8)
	if offset != tableSize {
		t.Errorf("First Allocate offset = %d, want %d", offset, tableSize)
	}

	// Next allocation should be after the first
	nextOffset := table.nextOffset()
	expectedNext := tableSize + 64
	if nextOffset != uint64(expectedNext) {
		t.Errorf("NextOffset after allocate = %d, want %d", nextOffset, expectedNext)
	}

	offset2 := table.allocate(128, 8)
	if offset2 != expectedNext {
		t.Errorf("Second Allocate offset = %d, want %d", offset2, expectedNext)
	}
}

// TestTableAllocateAlignment tests alignment handling.
func TestTableAllocateAlignment(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	table, err := newTable(data, 64, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}

	// Allocate to get to a misaligned offset
	table.allocate(1, 8) // offset = tableSize, next = tableSize+1

	// Now allocate with alignment 8 - should round up to next 8-byte boundary
	offset := table.allocate(8, 8)
	if offset%8 != 0 {
		t.Errorf("Aligned offset = %d, should be multiple of 8", offset)
	}
}

// TestTableAllocateOverflow tests allocation that exceeds memory size.
func TestTableAllocateOverflow(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	table, err := newTable(data, 64, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}

	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Error("Allocate exceeding memory size should panic")
			}
		}()
		table.allocate(2*1024*1024, 8)
	}()
}

// TestTableEntryCount tests the EntryCount method.
func TestTableEntryCount(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	table, err := newTable(data, 64, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}

	if table.entryCount() != 0 {
		t.Errorf("Initial EntryCount = %d, want 0", table.entryCount())
	}

	table.add("aaa", 1000, 64)
	if table.entryCount() != 1 {
		t.Errorf("EntryCount after 1 add = %d, want 1", table.entryCount())
	}

	table.add("bbb", 2000, 128)
	if table.entryCount() != 2 {
		t.Errorf("EntryCount after 2 adds = %d, want 2", table.entryCount())
	}
}

// TestTableMaxEntries tests the MaxEntries method.
func TestTableMaxEntries(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	table, err := newTable(data, 64, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}

	if table.maxEntries != 64 {
		t.Errorf("maxEntries = %d, want 64", table.maxEntries)
	}
}

// TestTableNextOffset tests the NextOffset method.
func TestTableNextOffset(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	table, err := newTable(data, 64, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}

	tableSize := calculateTableSize(64)
	if table.nextOffset() != uint64(tableSize) {
		t.Errorf("NextOffset = %d, want %d", table.nextOffset(), tableSize)
	}

	table.allocate(64, 8)
	if table.nextOffset() != uint64(tableSize+64) {
		t.Errorf("NextOffset after allocate = %d, want %d", table.nextOffset(), tableSize+64)
	}
}

// TestTableEntries tests the Entries method.
func TestTableEntries(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	table, err := newTable(data, 64, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}

	// Empty table
	entries := table.entries()
	if len(entries) != 0 {
		t.Errorf("Entries() len = %d, want 0", len(entries))
	}

	table.add("aaa", 1000, 64)
	table.add("bbb", 2000, 128)
	table.add("ccc", 3000, 256)

	entries = table.entries()
	if len(entries) != 3 {
		t.Errorf("Entries() len = %d, want 3", len(entries))
	}
	if entries[0].nameString() != "aaa" {
		t.Errorf("Entries()[0].Name = %q, want aaa", entries[0].nameString())
	}
	if entries[1].nameString() != "bbb" {
		t.Errorf("Entries()[1].Name = %q, want bbb", entries[1].nameString())
	}
	if entries[2].nameString() != "ccc" {
		t.Errorf("Entries()[2].Name = %q, want ccc", entries[2].nameString())
	}
}

// TestCalculateTableSize tests the calculateTableSize function.
func TestCalculateTableSize(t *testing.T) {
	size := calculateTableSize(0)
	if size != HeaderSize {
		t.Errorf("calculateTableSize(0) = %d, want %d", size, HeaderSize)
	}

	size = calculateTableSize(64)
	expected := HeaderSize + 64*EntrySize
	if size != expected {
		t.Errorf("calculateTableSize(64) = %d, want %d", size, expected)
	}

	size = calculateTableSize(1024)
	expected = HeaderSize + 1024*EntrySize
	if size != expected {
		t.Errorf("calculateTableSize(1024) = %d, want %d", size, expected)
	}
}

// TestEntryNameString tests the NameString method.
func TestEntryNameString(t *testing.T) {
	e := &entry{}
	for i := 0; i < 5; i++ {
		e.Name[i] = "hello"[i]
	}
	// Name[5] is already 0 (zero value)

	if e.nameString() != "hello" {
		t.Errorf("NameString() = %q, want hello", e.nameString())
	}

	// Empty name
	e2 := &entry{}
	if e2.nameString() != "" {
		t.Errorf("Empty NameString() = %q, want empty", e2.nameString())
	}
}

// TestTableNameTooShort tests Add and Find with name too short.
func TestTableNameTooShort(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	table, err := newTable(data, 64, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}

	// Name shorter than 3 characters should fail
	err = table.add("a", 100, 10)
	if err == nil {
		t.Error("Add with 1-char name should fail")
	}

	err = table.add("ab", 100, 10)
	if err == nil {
		t.Error("Add with 2-char name should fail")
	}

	// Find with short name should return nil
	if table.find("a") != nil {
		t.Error("Find with 1-char name should return nil")
	}

	// Valid name (3 chars) should succeed
	err = table.add("abc", 100, 10)
	if err != nil {
		t.Errorf("Add with 3-char name should succeed, got: %v", err)
	}
}

// TestTableSizeExceedsMemory tests that creating a table with insufficient
// memory returns an error (safety check like Rust has).
func TestTableSizeExceedsMemory(t *testing.T) {
	// Table with 64 entries needs ~24KB, but we only provide 4KB
	data := make([]byte, 4096)
	_, err := newTable(data, 64, 4096, true)
	if err == nil {
		t.Error("newTable with table size exceeding memory size should return error")
	}
}

// TestTableValidateBadMagic tests validation with bad magic.
func TestTableValidateBadMagic(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	// Write bad magic
	data[0] = 0xFF
	data[1] = 0xFF
	data[2] = 0xFF
	data[3] = 0xFF

	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Error("newTable with bad magic should panic")
			}
		}()
		_, _ = newTable(data, 64, 1024*1024, false)
	}()
}

// TestTableValidateBadVersion tests validation with bad version.
func TestTableValidateBadVersion(t *testing.T) {
	data := make([]byte, calculateTableSize(64))
	// Write valid magic but bad version
	table, err := newTable(data, 64, 1024*1024, true)
	if err != nil {
		t.Fatalf("newTable failed: %v", err)
	}
	h := table.header()
	h.Version = 999
	table.writeHeader(h)

	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Error("newTable with bad version should panic")
			}
		}()
		_, _ = newTable(data, 64, 1024*1024, false)
	}()
}
