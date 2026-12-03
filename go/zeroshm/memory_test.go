package zeroshm

import (
	"os"
	"testing"
)

func TestMemoryCreateAndOpen(t *testing.T) {
	name := "/test_go_memory"
	size := 1024 * 1024 // 1MB

	// Clean up any leftover
	UnlinkName(name)

	// Create
	mem, err := NewMemory(name, size, 64)
	if err != nil {
		t.Fatalf("NewMemory failed: %v", err)
	}
	defer mem.Close()
	defer mem.Unlink()

	if mem.Size() != size {
		t.Errorf("Size mismatch: got %d, want %d", mem.Size(), size)
	}

	if !mem.IsOwner() {
		t.Error("Expected IsOwner to be true")
	}

	// Verify table was initialized
	if mem.table.entryCount() != 0 {
		t.Errorf("Expected 0 entries, got %d", mem.table.entryCount())
	}

	// Open from another "process" (same process, but tests the open path)
	mem2, err := OpenMemory(name, 64)
	if err != nil {
		t.Fatalf("OpenMemory failed: %v", err)
	}
	defer mem2.Close()

	if mem2.IsOwner() {
		t.Error("Expected IsOwner to be false for opened memory")
	}

	// Verify magic number is correct
	header := mem2.table.header()
	if header.Magic != TableMagic {
		t.Errorf("Magic mismatch: got 0x%08X, want 0x%08X", header.Magic, TableMagic)
	}
}

func TestArrayCreateAndAccess(t *testing.T) {
	name := "/test_go_array"
	size := 1024 * 1024

	UnlinkName(name)

	mem, err := NewMemory(name, size, 64)
	if err != nil {
		t.Fatalf("NewMemory failed: %v", err)
	}
	defer mem.Close()
	defer mem.Unlink()

	// Create array of float64
	arr, err := NewArray[float64](mem, "temperatures", 100)
	if err != nil {
		t.Fatalf("NewArray failed: %v", err)
	}

	if arr.Capacity() != 100 {
		t.Errorf("Capacity mismatch: got %d, want 100", arr.Capacity())
	}

	// Write some values
	arr.Set(0, 25.5)
	arr.Set(50, 30.0)
	arr.Set(99, 42.0)

	// Read them back
	if arr.Get(0) != 25.5 {
		t.Errorf("Get(0) = %v, want 25.5", arr.Get(0))
	}
	if arr.Get(50) != 30.0 {
		t.Errorf("Get(50) = %v, want 30.0", arr.Get(50))
	}
	if arr.Get(99) != 42.0 {
		t.Errorf("Get(99) = %v, want 42.0", arr.Get(99))
	}

	// Open the array
	arr2, err := OpenArray[float64](mem, "temperatures")
	if err != nil {
		t.Fatalf("OpenArray failed: %v", err)
	}

	// Verify data persisted
	if arr2.Get(0) != 25.5 {
		t.Errorf("arr2.Get(0) = %v, want 25.5", arr2.Get(0))
	}
}

func TestArrayInt32(t *testing.T) {
	name := "/test_go_array_int32"
	size := 1024 * 1024

	UnlinkName(name)

	mem, err := NewMemory(name, size, 64)
	if err != nil {
		t.Fatalf("NewMemory failed: %v", err)
	}
	defer mem.Close()
	defer mem.Unlink()

	arr, err := NewArray[int32](mem, "counters", 10)
	if err != nil {
		t.Fatalf("NewArray failed: %v", err)
	}

	arr.Fill(42)

	for i := 0; i < 10; i++ {
		if arr.Get(i) != 42 {
			t.Errorf("Get(%d) = %d, want 42", i, arr.Get(i))
		}
	}

	// Test Slice
	slice := arr.Slice()
	if len(slice) != 10 {
		t.Errorf("Slice length = %d, want 10", len(slice))
	}
	for i, v := range slice {
		if v != 42 {
			t.Errorf("slice[%d] = %d, want 42", i, v)
		}
	}
}

func TestMemoryAccessors(t *testing.T) {
	name := "/test_go_accessors"
	size := 1024 * 1024

	UnlinkName(name)
	defer UnlinkName(name)

	mem, err := NewMemory(name, size, 64)
	if err != nil {
		t.Fatalf("NewMemory failed: %v", err)
	}
	defer mem.Close()

	// Test Size
	if mem.Size() != size {
		t.Errorf("Size() = %d, want %d", mem.Size(), size)
	}

	// Test Name
	if mem.Name() != name {
		t.Errorf("Name() = %q, want %q", mem.Name(), name)
	}

	// Test IsOwner
	if !mem.IsOwner() {
		t.Error("IsOwner() = false, want true")
	}

	// Test data field (internal access)
	data := mem.data
	if len(data) != size {
		t.Errorf("len(data) = %d, want %d", len(data), size)
	}
}

func TestMemoryDump(t *testing.T) {
	name := "/test_go_dump"
	size := 1024 * 1024
	tmpFile := "/tmp/test_zeroshm_dump.bin"

	UnlinkName(name)
	defer UnlinkName(name)
	defer os.Remove(tmpFile)

	mem, err := NewMemory(name, size, 64)
	if err != nil {
		t.Fatalf("NewMemory failed: %v", err)
	}
	defer mem.Close()
	defer mem.Unlink()

	// Write some data
	mem.data[100] = 0xAB
	mem.data[200] = 0xCD

	// Dump to file (internal debugging method)
	if err := mem.dump(tmpFile); err != nil {
		t.Fatalf("dump failed: %v", err)
	}

	// Read back and verify
	content, err := os.ReadFile(tmpFile)
	if err != nil {
		t.Fatalf("Failed to read dump file: %v", err)
	}

	if len(content) != size {
		t.Errorf("Dump size = %d, want %d", len(content), size)
	}
	if content[100] != 0xAB {
		t.Errorf("Dump[100] = 0x%02X, want 0xAB", content[100])
	}
	if content[200] != 0xCD {
		t.Errorf("Dump[200] = 0x%02X, want 0xCD", content[200])
	}
}

func TestMemoryCloseAndUnlink(t *testing.T) {
	name := "/test_go_close_unlink"
	size := 1024 * 1024

	UnlinkName(name)

	mem, err := NewMemory(name, size, 64)
	if err != nil {
		t.Fatalf("NewMemory failed: %v", err)
	}

	// Close should succeed
	if err := mem.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	// Unlink should succeed
	if err := mem.Unlink(); err != nil {
		t.Fatalf("Unlink failed: %v", err)
	}

	// Opening after unlink should fail
	_, err = OpenMemory(name, 64)
	if err == nil {
		t.Error("OpenMemory after Unlink should fail")
	}
}

func TestMemoryIsOwnerAfterOpen(t *testing.T) {
	name := "/test_go_is_owner"
	size := 1024 * 1024

	UnlinkName(name)

	mem, err := NewMemory(name, size, 64)
	if err != nil {
		t.Fatalf("NewMemory failed: %v", err)
	}
	defer mem.Close()
	defer mem.Unlink()

	// Owner should be true
	if !mem.IsOwner() {
		t.Error("Creator IsOwner() = false, want true")
	}

	// Open the same memory
	mem2, err := OpenMemory(name, 64)
	if err != nil {
		t.Fatalf("OpenMemory failed: %v", err)
	}
	defer mem2.Close()

	// Non-owner should be false
	if mem2.IsOwner() {
		t.Error("Opener IsOwner() = true, want false")
	}
}

func TestMemoryReadOnly(t *testing.T) {
	name := "/test_go_readonly"
	size := 32 * 1024   // 32KB: table (64 entries) needs ~24KB + data space

	UnlinkName(name)
	defer UnlinkName(name)

	// Create memory and write data
	mem, err := NewMemory(name, size, 64)
	if err != nil {
		t.Fatalf("NewMemory failed: %v", err)
	}

	arr, err := NewArray[int32](mem, "data", 5)
	if err != nil {
		t.Fatalf("NewArray failed: %v", err)
	}
	arr.Set(0, 42)
	arr.Set(1, 43)

	mem.Close()

	// Open in read-only mode
	memRO, err := OpenMemoryReadonly(name, 64)
	if err != nil {
		t.Fatalf("OpenMemoryReadonly failed: %v", err)
	}
	defer memRO.Close()

	if !memRO.IsReadOnly() {
		t.Error("Expected IsReadOnly to be true")
	}
	if memRO.IsOwner() {
		t.Error("Expected IsOwner to be false")
	}
	if memRO.Size() != size {
		t.Errorf("Size() = %d, want %d", memRO.Size(), size)
	}

	// Read operations should work
	arrRO, err := OpenArray[int32](memRO, "data")
	if err != nil {
		t.Fatalf("OpenArray failed: %v", err)
	}
	if arrRO.Get(0) != 42 {
		t.Errorf("arrRO.Get(0) = %d, want 42", arrRO.Get(0))
	}
	if arrRO.Get(1) != 43 {
		t.Errorf("arrRO.Get(1) = %d, want 43", arrRO.Get(1))
	}

	// Mutating operations should fail
	_, err = memRO.Allocate("new_entry", 100)
	if err != ErrReadOnly {
		t.Errorf("Allocate on read-only = %v, want ErrReadOnly", err)
	}

	err = memRO.Remove("data")
	if err != ErrReadOnly {
		t.Errorf("Remove on read-only = %v, want ErrReadOnly", err)
	}

	// Verify writer can still modify
	mem2, err := OpenMemory(name, 64)
	if err != nil {
		t.Fatalf("OpenMemory failed: %v", err)
	}
	defer mem2.Close()

	if mem2.IsReadOnly() {
		t.Error("Expected IsReadOnly to be false for normal open")
	}

	arr2, err := OpenArray[int32](mem2, "data")
	if err != nil {
		t.Fatalf("OpenArray failed: %v", err)
	}
	arr2.Set(0, 100)
	mem2.Close()

	// Verify the modification persisted via read-only view
	memRO2, err := OpenMemoryReadonly(name, 64)
	if err != nil {
		t.Fatalf("OpenMemoryReadonly failed: %v", err)
	}
	defer memRO2.Close()

	arrRO2, err := OpenArray[int32](memRO2, "data")
	if err != nil {
		t.Fatalf("OpenArray failed: %v", err)
	}
	if arrRO2.Get(0) != 100 {
		t.Errorf("arrRO2.Get(0) = %d, want 100", arrRO2.Get(0))
	}
}

func TestMain(m *testing.M) {
	// Run tests
	code := m.Run()

	// Clean up any test shared memory
	UnlinkName("/test_go_memory")
	UnlinkName("/test_go_array")
	UnlinkName("/test_go_array_int32")
	UnlinkName("/test_go_accessors")
	UnlinkName("/test_go_at_bounds")
	UnlinkName("/test_go_dump")
	UnlinkName("/test_go_close_unlink")
	UnlinkName("/test_go_is_owner")
	UnlinkName("/test_go_readonly")

	os.Exit(code)
}
