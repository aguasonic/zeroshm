# Advanced Collections Example

This example demonstrates the **Pool**, **Stack**, **Ring**, and **Table** structures in ZeroSHM through a task execution engine scenario.

## Scenario

A task execution engine with a single process that:

- **Pool** allocates fixed-size task records (avoid fragmentation) — allocate/free/reuse pattern
- **Stack** is used for backtracking search (push/pop task states) — LIFO behavior
- **Ring** serves as a circular buffer for recent results (rolling window) — capacity 8, write 12 items with eviction, read 8 (items 5–12)
- **Table** APIs are used explicitly to list all structures in the segment, get structure info, and demonstrate structure enumeration

## Shared Memory Layout

| Structure | Name | Capacity | Element Type | Purpose |
|-----------|------|----------|--------------|---------|
| Pool | `task_pool` | 5 slots | int64 (task ID) | Fixed-size task record allocation |
| Stack | `search_stack` | 10 elements | int64 (search state) | Backtracking search (DFS) |
| Ring | `results_ring` | 8 elements | int64 (result value) | Circular buffer for recent results |

**Segment:** `/zeroshm_advanced_collections` (1 MB, 32 table entries)

## Flow

1. Create shared memory segment (1 MB) with table capacity of 32
2. Create Pool (capacity 5), Stack (capacity 10), Ring (capacity 8)
3. **Pool demo:** allocate 5 slots, write task IDs, verify exhaustion, read back, free 2 slots, reallocate
4. **Stack demo:** push states 1-5, pop in LIFO order (5,4,3,2,1), verify empty
5. **Ring demo:** write 12 items with eviction when full, read 8 items (5-12)
6. **Table demo:** enumerate all 3 structures, show header info, look up specific entry

## Expected Results

- **Pool:** All 5 allocations succeed, over-allocation fails, freed slots are reused
- **Stack:** Pop order is reverse of push order (LIFO), empty stack pop fails
- **Ring:** After 12 writes with eviction, contains items 5–12 (oldest 4 evicted)
- **Table:** Correctly enumerates all 3 structures (task_pool, search_stack, results_ring)

## Implementation Notes

### Design Decisions

1. **Single process, single binary:** This example uses a single process that creates all structures and demonstrates each one sequentially. This keeps the demo simple and focused on the structure APIs rather than IPC.

2. **Ring as rolling window:** The Ring implementation is a bounded buffer that returns an error when full (it does not auto-overwrite). To demonstrate the "circular overwrite" behavior, the demo explicitly pops/reads the oldest item before pushing/writing when the ring is full, simulating a rolling window. After 12 writes with eviction, the ring contains items 5–12.

3. **Table demo runs last:** The table enumeration demo runs while all structures still exist. Structures are cleaned up when the memory segment is unlinked at exit.

4. **Numeric types only:** All three languages constrain these structures to numeric/trivially-copyable types. The example uses `int64` throughout.

### Language-Specific API Differences

| Structure | Go | Rust | C++ |
|-----------|----|------|-----|
| **Pool allocate** | `Allocate() (int, error)` | `allocate() -> Option<PoolSlot<'_, T>>` (RAII) | `allocate() -> std::expected<T*, Error>` |
| **Pool free** | `Free(slot int) error` | Drop `PoolSlot` — automatic | `deallocate(T* ptr)` |
| **Pool read/write** | `Get(slot)` / `Set(slot, value)` | `PoolSlot::get()` / `get_mut()` | Direct pointer dereference |
| **Stack push/pop** | `Push(value) bool` / `Pop() (T, bool)` | `try_push(value) -> Result<bool>` / `try_pop() -> Result<Option<T>>` | `push(value) -> std::expected<void, Error>` / `pop() -> std::expected<T, Error>` |
| **Ring push/pop** | `Push(value) error` / `Pop() (T, error)` | `write(&T) -> bool` / `read() -> Option<T>` | `write(T) -> std::expected<void, Error>` / `read() -> std::expected<T, Error>` |
| **Ring capacity** | Number of elements | Number of elements | **Bytes** (must multiply by sizeof(T)) |
| **Table enumerate** | `TableEntryViews() []TableEntryView` | `table_entry_views() -> Result<Vec<TableEntryView>>` | `table_entry_views() -> std::vector<TableEntryView>` |

## Build and Run

### Go

```bash
cd examples/advanced_collections/go
go run ./task_engine          # Run the demo
go run ./task_engine clean    # Clean up shared memory
```

### Rust

```bash
cd examples/advanced_collections/rust
cargo run                     # Run the demo
cargo run -- clean            # Clean up shared memory
```

### C++

```bash
cd examples/advanced_collections/cpp
mkdir -p build && cd build
cmake ..
make
./task_engine                 # Run the demo
./task_engine clean           # Clean up shared memory
```

## Expected Output

```
=== ZeroSHM Task Engine Example ===
Memory: /zeroshm_advanced_collections (1048576 bytes)

--- Pool Demo: Task Record Allocation ---
Pool created: capacity=5, available=5
  Allocated slot, wrote task ID 100. Available: 4
  Allocated slot, wrote task ID 200. Available: 3
  Allocated slot, wrote task ID 300. Available: 2
  Allocated slot, wrote task ID 400. Available: 1
  Allocated slot, wrote task ID 500. Available: 0
All allocated: allocated=5, available=0
  Attempt to over-allocate correctly failed: pool is exhausted

Reading back all tasks:
  Slot 0: task ID 100
  Slot 1: task ID 200
  Slot 2: task ID 300
  Slot 3: task ID 400
  Slot 4: task ID 500

Freeing slots 0 and 1:
  Available after freeing 2: 2
Reallocating 2 slots (should reuse freed slots):
  Reallocated slot
  Reallocated slot

--- Stack Demo: Backtracking Search ---
Stack created: capacity=10
Pushing states 1-5 (DFS exploration):
  Pushed 1. Size: 1
  Pushed 2. Size: 2
  Pushed 3. Size: 3
  Pushed 4. Size: 4
  Pushed 5. Size: 5

Popping states (backtracking - LIFO order):
  Popped 5. Size: 4
  Popped 4. Size: 3
  Popped 3. Size: 2
  Popped 2. Size: 1
  Popped 1. Size: 0
Stack empty: true
Pop from empty stack correctly returned None

--- Ring Demo: Circular Buffer for Recent Results ---
Ring created: capacity=8 elements
Writing 12 items into capacity-8 ring (evicting oldest when full):
Ring size after 12 writes with eviction: 8

Reading all available items from ring:
  Read 8 items: [5, 6, 7, 8, 9, 10, 11, 12]
  ✓ Rolling window verified: items 5-12 retained, 1-4 evicted

--- Table Demo: Structure Enumeration ---
Table Header: entries=3/32, next_offset=..., memory_size=1048576

All structures in the segment:
  [0] name=task_pool, offset=..., size=..., hash=0x...
  [1] name=search_stack, offset=..., size=..., hash=0x...
  [2] name=results_ring, offset=..., size=..., hash=0x...

Total structures: 3 (via table_entry_count())

Looked up 'task_pool': offset=..., size=...

=== All demos complete ===
```
