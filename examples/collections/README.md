# ZeroSHM Collections Example

This example demonstrates ZeroSHM's **Map** and **Set** primitives using a session manager scenario implemented in C++, Go, and Rust.

## Scenario

A session manager with two modes (producer and consumer):

- **Producer**: Creates a shared memory segment with a Map (sessions), Set (banned), and Array (session IDs). Inserts 10 sessions (IDs 1-10) with activity timestamps and adds 3 sessions (IDs 2, 5, 8) to the banned set.
- **Consumer**: Opens the shared memory, demonstrates Map and Set operations, iterates over sessions, checks membership in the banned set, and prints allowed sessions only.

**Expected result**: 7 allowed sessions (IDs 1, 3, 4, 6, 7, 9, 10), 3 banned (IDs 2, 5, 8).

## Directory Structure

```
collections/
├── cpp/        # C++23 example (header-only library)
│   ├── CMakeLists.txt
│   └── session_manager.cpp
├── go/         # Go example
│   ├── go.mod
│   ├── go.sum
│   └── session_manager/main.go
└── rust/       # Rust example
    ├── Cargo.toml
    ├── Cargo.lock
    └── src/session_manager.rs
```

## Shared Memory Layout

- **Segment name**: `/zeroshm_collections`
- **Map**: `sessions` — capacity 64, key=int64 (session ID), value=int64 (last activity timestamp)
- **Set**: `banned` — capacity 32, element=int64 (banned session ID)
- **Array**: `session_ids` — capacity 16, element=int64 (session IDs for cross-language iteration)

**Note**: Map/Set in all three languages are constrained to numeric types (Go: `Numeric`, Rust: `Pod`, C++: `trivially_copyable`), so the example uses `int64` session IDs.

## Building and Running

Each language uses a single binary with a CLI argument to select producer or consumer mode.

### C++

```bash
cd examples/collections/cpp
mkdir build && cd build
cmake ..
make
./session_manager producer   # Run in one terminal (waits 3s then exits)
./session_manager consumer   # Run in another terminal
```

### Go

```bash
cd examples/collections/go
go build -o bin/session_manager ./session_manager
./bin/session_manager producer   # Run in one terminal
./bin/session_manager consumer   # Run in another terminal
```

### Rust

```bash
cd examples/collections/rust
cargo build
./target/debug/session_manager producer   # Run in one terminal
./target/debug/session_manager consumer   # Run in another terminal
```

## Cross-Language Interop

Since all three implementations use the same binary format, you can mix languages:

- Start the Go producer and the Rust consumer
- Start the C++ producer and the Go consumer

Just make sure both processes use the same shared memory name (`/zeroshm_collections`).

## Iteration Approaches

This example demonstrates three ways to iterate over Map entries:

### 1. Map Iterator (Rust `iter()`, Go `Range()`)

Iterates over occupied entries, yielding (key, value) pairs:

```rust
for (key, value) in map.iter() {
    println!("{} = {}", key, value);
}
```

```go
map.Range(func(key int64, value int64) bool {
    fmt.Println(key, "=", value)
    return true // continue
})
```

### 2. Span-Based View (C++ `entries()`, Rust `entries()`)

Returns a zero-copy view of all slots (including empty/tombstone). Each entry has a state:

```cpp
for (const auto& entry : map.entries()) {
    if (entry.state.load() == Map<int64_t, int64_t>::OCCUPIED) {
        std::println("{} = {}", entry.key, entry.value);
    }
}
```

```rust
for entry in map.entries() {
    if entry.state() == 1 { // SLOT_OCCUPIED
        println!("{} = {}", entry.key(), entry.value());
    }
}
```

### 3. Array-Based (Cross-Language Compatibility)

Uses an Array to store keys in insertion order, then looks up each in the Map:

```rust
for i in 0..map.len() {
    let key = array.get(i);
    if let Some(value) = map.get(&key) {
        println!("{} = {}", key, value);
    }
}
```

## API Reference

### Map

| Operation | C++ | Go | Rust |
|-----------|-----|----|------|
| Create | `Map::create(mem, name, capacity)` | `NewMap[K,V](mem, name, capacity)` | `Map::new(&mem, name, capacity)` |
| Open | `Map::open(mem, name)` | `OpenMap[K,V](mem, name)` | `Map::open(&mem, name)` |
| Insert | `map.insert(key, value)` | `map.Set(key, value)` | `map.insert(&key, &value)` |
| Get | `map.find(key)` | `map.Get(key)` | `map.get(&key)` |
| Delete | `map.erase(key)` | `map.Delete(key)` | `map.remove(&key)` |
| Contains | `map.contains(key)` | `map.Contains(key)` | `map.contains(&key)` |
| Size | `map.size()` | `map.Size()` | `map.len()` |
| Iterate | `map.entries()` | `map.Range(fn)` | `map.iter()` / `map.for_each(fn)` |

### Set

| Operation | C++ | Go | Rust |
|-----------|-----|----|------|
| Create | `Set::create(mem, name, capacity)` | `NewSet[T](mem, name, capacity)` | `Set::new(&mem, name, capacity)` |
| Open | `Set::open(mem, name)` | `OpenSet[T](mem, name)` | `Set::open(&mem, name)` |
| Insert | `set.insert(value)` | `set.Insert(value)` | `set.insert(&value)` |
| Contains | `set.contains(value)` | `set.Contains(value)` | `set.contains(&value)` |
| Delete | `set.erase(value)` | `set.Erase(value)` | `set.remove(&value)` |
| Size | `set.size()` | `set.Size()` | `set.len()` |

### Array

| Operation | C++ | Go | Rust |
|-----------|-----|----|------|
| Create | `Array(mem, name, capacity)` | `NewArray[T](mem, name, capacity)` | `Array::new(&mem, name, capacity)` |
| Open | `Array(mem, name, 0)` | `OpenArray[T](mem, name)` | `Array::open(&mem, name)` |
| Get | `array.at(index)` | `array.Get(index)` | `array.get(index)` |
| Set | `array.at(index) = value` | `array.Set(index, value)` | `array.set(index, value)` |

## Expected Output

### Producer

```
=== ZeroSHM Collections: <Language> Producer ===
Producer: created Map (sessions), Set (banned), and Array (session_ids)
Producer: inserting 10 sessions into the map...
Producer: inserted session 1 (activity=1000)
...
Producer: inserted session 10 (activity=10000)
Producer: adding banned sessions to the set...
Producer: banned session 2
Producer: banned session 5
Producer: banned session 8
Producer: map size=10, banned set size=3
Producer: done. Run consumer to read and filter sessions.
```

### Consumer

```
=== ZeroSHM Collections: <Language> Consumer ===
Consumer: opened Map (sessions), Set (banned), and Array (session_ids)
Consumer: map size=10, banned set size=3

Consumer: map operations demo...
Consumer: get(1) = 1000
Consumer: contains(1) = true
Consumer: contains(99) = false

Consumer: set operations demo...
Consumer: contains(2) [banned] = true
Consumer: contains(1) [not banned] = false

Consumer: allowed sessions (not banned):
Consumer: session 1 (activity=1000) — ALLOWED
Consumer: session 2 (activity=2000) — BANNED
Consumer: session 3 (activity=3000) — ALLOWED
Consumer: session 4 (activity=4000) — ALLOWED
Consumer: session 5 (activity=5000) — BANNED
Consumer: session 6 (activity=6000) — ALLOWED
Consumer: session 7 (activity=7000) — ALLOWED
Consumer: session 8 (activity=8000) — BANNED
Consumer: session 9 (activity=9000) — ALLOWED
Consumer: session 10 (activity=10000) — ALLOWED

Consumer: summary: 7 allowed, 3 banned (total 10)
Consumer: done!
```
