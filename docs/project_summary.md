# ZeroSHM: High-Performance Cross-Language Shared Memory System

**What it is:**
ZeroSHM is a library for zero-copy data sharing between processes on a single machine, with parallel native implementations in **C++23**, **Go**, and **Rust**. Inspired by Alex Towell's zeroipc, it drops C and Python support in favor of these three languages. No serialization, no bindings — each language reads and writes the same binary format directly.

## Core Architecture

**Shared Memory Management:**
All three languages use POSIX shared memory (`shm_open` + `mmap`) with identical APIs:
- `create()`/`new()` — creates a segment, zeros memory, initializes table
- `open()` — opens an existing segment
- `allocate(name, size)` — reserves space via the table
- `find(name)` — looks up an entry by name

**Binary Format (The Cross-Language Contract):**
The Table at the beginning of shared memory enables cross-language compatibility:

- **Header (32 bytes):** magic (`0x5A53484D` = 'ZSHM'), version (3), entry_count, max_entries, memory_size, next_offset
- **Entry (384 bytes):** hash (xxhash3-64 of name, seed `0x2FE7`), offset, size, name (256 bytes, null-terminated), padding
- **Hash-first lookup:** computes xxhash3-64 of the name (8-byte comparison) before scanning entries, with full string comparison as a collision fallback

All integers are **little-endian**. The 384-byte Entry size is identical across C++, Go, and Rust.

## Data Structures

The library provides **8 core + 10 sync + 4 codata** structures:

**Core Data Structures** (all three languages):
- `Array<T>` — contiguous typed array
- `Queue<T>` — lock-free MPMC (Vyukov algorithm)
- `Stack<T>` — LIFO structure (4-state CAS)
- `Map<K,V>` / `Table` — key-value lookup
- `Set<T>` — unique elements
- `Ring<T>` — circular buffer (SPSC)
- `Pool<T>` — object pool with free list

**Synchronization Primitives:**
- `Mutex` (wraps binary Semaphore), `RwLock`, `Semaphore` — cross-process locks
- `Barrier`, `Latch`, `Once` — coordination
- `Event`, `Signal`, `Latest` — notification (Latest supports true OS-level blocking via pthread condition variables)

**Co-data Structures** (C++ and Rust):
- `Channel<T>` — producer-consumer stream
- `Stream<T>` — append-only log
- `Future<T>` — async result
- `Lazy<T>` — on-demand initialization

## The Vyukov MPMC Queue

The flagship data structure:
- **Lock-free** multi-producer multi-consumer bounded queue
- **Binary layout:** Header (16 bytes: head, tail, capacity, elem_size) + data array + 8-aligned sequence array
- **Capacity** rounded up to power of two for wraparound safety
- **Algorithm:** Push: CAS tail → write data → publish via sequence store (release). Pop: CAS head → read data → release slot via sequence store
- **Performance:** ~1.48ns/op (Go), ~27ns (C++), 160M ops/sec single-thread (Rust)

## Design Philosophy: Simplicity Through Constraints

The project makes deliberate constraints that enable extraordinary simplicity and performance:

- **Stack/bump allocation** — O(1), no fragmentation, no individual deallocation
- **Fixed-size tables** with runtime configuration (determined at creation time)
- **Minimal metadata** — hash + offset + size + name, no type information
- **Trivially-copyable types only** — zero-copy, no serialization
- **8-byte section alignment** — every section within a structure starts on an 8-byte boundary

Explicitly rejected: complex allocators, defragmentation, serialization, network transparency, persistence.

## The Single-Machine Thesis

The project is built on the premise that shared memory IPC on a single machine is a *fundamentally different computational model* than distributed systems over a network:

- **Guaranteed delivery** — writes to RAM always succeed; no packet loss
- **Bounded latency** — 50-200ns vs 50-100μs for TCP localhost
- **Causal ordering** — provided by CPU memory fences, not vector clocks
- **Shared mutable state** — processes share actual bits, not copies

This enables **100-1000x latency improvement** over network-style IPC by eliminating serialization, protocol overhead, and kernel involvement.

## Language-Specific Details

| Aspect | C++ | Go | Rust |
|--------|-----|----|----|
| **Memory** | `Memory` class, non-copyable/movable | `Memory` struct, `unsafe.Pointer` | `Memory` struct, `Arc<AtomicUsize>` refcounting |
| **Type Safety** | Templates + `static_assert` | Generics + `Numeric` constraint | Generics + `Pod` trait |
| **Platform** | POSIX (Linux/macOS) | Linux `/dev/shm`, macOS `shm_open` | Platform-specific module (Linux/macOS) |
| **Safety** | Raw pointers, manual bounds | `unsafe` for atomic access | `unsafe` blocks, `Send + Sync` impls |
| **Hash** | `detail/xxhash.h` | `github.com/zeebo/xxh3` | `xxhash-rust` |

## Cross-Language Interop

The `interop/` directory contains tests for all language pairs:
- C++ ↔ Go
- Go ↔ C++
- Rust ↔ C++
- Rust ↔ Go

Interop tests use a writer/reader pattern: one language creates shared memory and writes data structures, another language opens the same segment and reads the data. This validates binary format compatibility.

## Build System

Top-level `Makefile` orchestrates all implementations:
- `make all` — Build C++, Go, Rust
- `make generate` — Evaluates `constants.pkl` and generates language-specific constant files
- `make test` — Run all tests
- `make interop` — Run cross-language interop tests
- `make clean` — Clean all build artifacts

The shared `constants.pkl` file defines the binary format contract (magic number, version, hash seed, sizes) that all implementations must agree on. It's evaluated by Pkl and generates:
- C++: `constants_generated.h`
- Go: `constants_generated.go`
- Rust: `constants_generated.rs`

## Examples

The `examples/` directory contains 10 working examples in all three languages, demonstrating the full feature set from basic producer-consumer patterns to advanced compositions of multiple structure types. All 23 ZeroSHM interfaces are covered.

## Performance

| Metric | Value |
|--------|-------|
| Queue latency | 1.48ns/op (Go), 27ns (C++) |
| Queue throughput | 160M ops/sec single-thread (Rust) |
| Array bandwidth | 10.8 GB/s read (Rust) |

## Key Takeaway

ZeroSHM demonstrates that **constraints are features**: by deliberately limiting scope (single-machine, trivially-copyable types, stack allocation, fixed tables), it achieves extraordinary simplicity and performance that general-purpose systems cannot match. The 384-byte Entry format and Vyukov queue algorithm are replicated identically across C++, Go, and Rust, enabling true zero-copy IPC between processes written in different languages.
