# ZeroSHM Examples

This directory contains 10 example programs in C++, Go, and Rust, demonstrating ZeroSHM's full feature set -- from basic producer-consumer patterns to advanced compositions of multiple structure types.

## Table of Examples

| Example | Category | Structures Demonstrated | Languages | Quick Run |
|---------|----------|------------------------|-----------|-----------|
| [Basic](#basic) | Core | Memory, Array, Queue | Go, Rust, C++ | `go run ./producer` + `go run ./consumer` |
| [Collections](#collections-map-and-set) | Collections | Map, Set | Go, Rust, C++ | `./session_manager producer` + `./session_manager consumer` |
| [Advanced Collections](#advanced-collections-pool-stack-ring-table) | Collections | Pool, Stack, Ring, Table | Go, Rust, C++ | `go run ./task_engine` |
| [Cross-Language Interop](#cross-language-interop-1) | Interop | Memory, Array, Queue (cross-lang) | Go, Rust, C++ | Go producer + Rust/C++ readers |
| [Latest](#latest-blocking-single-value) | Core | Latest (blocking, condvar) | Go, Rust, C++ | `./gauge_producer` + `./gauge_consumer` |
| [Sync](#sync-mutex--barrier) | Sync Primitives | Mutex, Barrier | Go, Rust, C++ | `./coordinator` (spawns workers) |
| [Sync Advanced](#sync-advanced-semaphore-latch-once-event-signal) | Sync Primitives | Semaphore, Latch, Once, Event, Signal | Go, Rust, C++ | `./manager` (spawns workers) |
| [Codata](#codata-channel--stream) | Codata | Channel, Stream | Go, Rust, C++ | 4 terminals: producer + consumer + 2 subscribers |
| [Codata Async](#codata-async-future--lazy) | Codata | Future, Lazy | Go, Rust, C++ | `./service` + `./client` |
| [Kitchen Sink](#kitchen-sink-composition) | Capstone | Memory, Queue, Array, Mutex, Barrier, Channel, Semaphore, Latest | Go, Rust, C++ | `./scheduler` |

**Coverage:** All 23 ZeroSHM interfaces (10 core data structures + 9 sync primitives + 4 codata structures) are demonstrated across these 10 examples.

All examples use the same shared memory naming conventions and binary format, enabling **cross-language interop** -- you can run a Go producer with a Rust consumer in the interop example.

## Prerequisites

- **C++**: CMake 3.15+, C++20 compiler (Clang 14+, GCC 11+, or MSVC 2019+)
- **Go**: Go 1.21+
- **Rust**: Rust 1.70+ with Cargo
- **OS**: macOS, Linux, or Windows (Windows support varies by structure)

## Directory Structure

```
examples/
├── cpp/                    # C++23 example (header-only library)
├── go/                     # Go example
├── rust/                   # Rust example
├── collections/            # Map and Set primitives example
│   ├── cpp/                # C++ collections example
│   ├── go/                 # Go collections example
│   └── rust/               # Rust collections example
├── advanced_collections/   # Pool, Stack, Ring, and Table example
│   ├── cpp/                # C++ advanced collections example
│   ├── go/                 # Go advanced collections example
│   └── rust/               # Rust advanced collections example
├── interop/                # Cross-language interop example
│   ├── cpp/                # C++ reader
│   ├── go/                 # Go producer
│   └── rust/               # Rust consumer
├── latest/                 # Latest (blocking single-value) example
│   ├── cpp/                # C++ gauge producer/consumer
│   ├── go/                 # Go gauge producer/consumer
│   └── rust/               # Rust gauge producer/consumer
├── sync/                   # Mutex and Barrier example
│   ├── cpp/                # C++ coordinator/worker
│   ├── go/                 # Go coordinator/worker
│   └── rust/               # Rust coordinator/worker
├── sync_advanced/          # Semaphore, Latch, Once, Event, Signal example
│   ├── cpp/                # C++ manager/worker
│   ├── go/                 # Go manager/worker
│   └── rust/               # Rust manager/worker
├── codata/                 # Channel and Stream example
│   ├── cpp/                # C++ producer/consumer/subscribers
│   ├── go/                 # Go producer/consumer/subscribers
│   └── rust/               # Rust producer/consumer/subscribers
├── codata_async/           # Future and Lazy example
│   ├── cpp/                # C++ future/lazy example
│   ├── go/                 # Go future/lazy example
│   └── rust/               # Rust future/lazy example
└── kitchen_sink/           # Kitchen Sink (composition) example
    ├── cpp/                # C++ scheduler
    ├── go/                 # Go scheduler
    └── rust/               # Rust scheduler
```

## Building and Running

### Basic

The basic example demonstrates the core producer-consumer pattern: creating a shared memory segment, using a typed array for data storage (zero-copy access), and using a lock-free MPMC queue for inter-process communication.

```bash
# C++
cd examples/cpp
mkdir build && cd build
cmake ..
make
./producer   # Run in one terminal
./consumer   # Run in another terminal
```

```bash
# Go
cd examples/go
go run ./producer    # Run in one terminal
go run ./consumer    # Run in another terminal
```

```bash
# Rust
cd examples/rust
cargo run --bin producer   # Run in one terminal
cargo run --bin consumer   # Run in another terminal
```

### Collections (Map and Set)

The collections example demonstrates Map and Set primitives with a session manager scenario. A producer inserts 10 sessions into a map and 3 into a banned set; a consumer iterates the map and checks membership in the set, printing only allowed sessions. See [collections/README.md](collections/README.md) for full details.

```bash
# C++
cd examples/collections/cpp && mkdir build && cd build && cmake .. && make
./session_manager producer   # Run in one terminal
./session_manager consumer   # Run in another terminal

# Go
cd examples/collections/go && go build -o bin/session_manager ./session_manager
./bin/session_manager producer   # Run in one terminal
./bin/session_manager consumer   # Run in another terminal

# Rust
cd examples/collections/rust && cargo build
./target/debug/session_manager producer   # Run in one terminal
./target/debug/session_manager consumer   # Run in another terminal
```

### Advanced Collections (Pool, Stack, Ring, Table)

The advanced collections example demonstrates Pool, Stack, Ring, and Table primitives with a task engine scenario. It shows pool allocation/reuse, LIFO stack behavior, circular ring buffer overwrite, and explicit Table enumeration. See [advanced_collections/README.md](advanced_collections/README.md) for full details.

```bash
# Go
cd examples/advanced_collections/go && go run ./task_engine

# Rust
cd examples/advanced_collections/rust && cargo run

# C++
cd examples/advanced_collections/cpp && mkdir -p build && cd build && cmake .. && make
./task_engine
```

### Cross-Language Interop

The interop example demonstrates that all three languages can read/write the same shared memory segment. A Go producer writes data, and Rust and C++ consumers read it independently, proving binary format compatibility. See [interop/README.md](interop/README.md) for full details.

```bash
cd examples/interop/go && go run ./producer & sleep 2
cd examples/interop/rust && cargo run
cd examples/interop/cpp/build && cmake .. && make && ./reader
wait
```

### Latest (Blocking Single-Value)

The latest example demonstrates the Latest structure with condition-variable signaling — a producer periodically updates a gauge value and a consumer blocks (zero CPU) until signaled, then reads the latest value. See [latest/README.md](latest/README.md) for full details.

```bash
# Go
cd examples/latest/go && go build -o bin/gauge_producer ./gauge_producer && go build -o bin/gauge_consumer ./gauge_consumer
./bin/gauge_producer & sleep 2 && ./bin/gauge_consumer && wait

# Rust
cd examples/latest/rust && cargo build
./target/debug/gauge_producer & sleep 2 && ./target/debug/gauge_consumer && wait

# C++
cd examples/latest/cpp && mkdir -p build && cd build && cmake .. && make
./gauge_producer & sleep 2 && ./gauge_consumer && wait
```

### Sync (Mutex & Barrier)

The sync example demonstrates cross-process synchronization with mutex and barrier primitives. A coordinator spawns 4 worker processes that must coordinate 3 phases using the barrier and protect shared counter updates with the mutex. See [sync/README.md](sync/README.md) for full details.

```bash
# Go
cd examples/sync/go
mkdir -p bin
go build -o bin/coordinator coordinator/main.go
go build -o bin/worker worker/main.go
./bin/coordinator

# Rust
cd examples/sync/rust
cargo build
./target/debug/coordinator

# C++
cd examples/sync/cpp && mkdir -p build && cd build && cmake .. && make
./coordinator
```

### Sync Advanced (Semaphore, Latch, Once, Event, Signal)

The sync advanced example demonstrates bounded concurrency and signaling with semaphore, latch, once, event, and signal primitives in a connection pool manager scenario. A manager spawns 5 worker processes that use the semaphore to limit concurrent access (max 3), the latch for completion coordination, once for idempotent initialization, and event/signal for shutdown and work notifications. See [sync_advanced/README.md](sync_advanced/README.md) for full details.

```bash
# Go
cd examples/sync_advanced/go
go build -o bin/manager manager/main.go
go build -o bin/worker worker/main.go
./bin/manager

# Rust
cd examples/sync_advanced/rust
cargo build
./target/debug/manager

# C++
cd examples/sync_advanced/cpp && mkdir -p build && cd build && cmake .. && make
./manager
```

### Codata (Channel & Stream)

The codata example demonstrates async messaging patterns: a producer sends 20 log entries to a buffered channel, a consumer receives them and fans out to two streams, and two subscribers process the stream entries differently (one filters ERROR entries, one counts all). See [codata/README.md](codata/README.md) for full details.

```bash
# Go (requires 4 terminals, or run sequentially)
cd examples/codata/go
go run ./producer &
sleep 1
go run ./consumer &
go run ./subscriber_a &
go run ./subscriber_b &
wait

# Rust (requires 4 terminals, or run sequentially)
cd examples/codata/rust
cargo run --bin producer &
sleep 1
cargo run --bin consumer &
cargo run --bin subscriber_a &
cargo run --bin subscriber_b &
wait

# C++ (requires 4 terminals, or run sequentially)
cd examples/codata/cpp && mkdir -p build && cd build && cmake .. && make
./producer &
sleep 1
./consumer &
./subscriber_a &
./subscriber_b &
wait
```

### Codata Async (Future & Lazy)

The codata async example demonstrates futures (request→compute→complete→wait cycle) and lazy values (compute-once-across-processes caching) in a computation service scenario. A client submits computation requests via a queue and waits on futures, while a service processes requests and completes futures. Both also demonstrate lazy Fibonacci(30) caching. See [codata_async/README.md](codata_async/README.md) for full details.

```bash
# Go (requires 2 terminals)
cd examples/codata_async/go
go build -o bin/client ./client && go build -o bin/service ./service
./bin/service & sleep 1 && ./bin/client && wait

# Rust (requires 2 terminals)
cd examples/codata_async/rust
cargo build
./target/debug/service & sleep 1 && ./target/debug/client && wait

# C++ (requires 2 terminals)
cd examples/codata_async/cpp && mkdir -p build && cd build && cmake .. && make
./service & sleep 1 && ./client && wait
```

### Kitchen Sink (Composition)

The kitchen sink example demonstrates how 8 different ZeroSHM structure types (Memory, Queue, Array, Mutex, Barrier, Channel, Semaphore, Latest) compose together in a mini job scheduler. A submitter pushes 10 jobs to a queue, 4 workers process them concurrently (limited by a semaphore), and the main thread verifies results. See [kitchen_sink/README.md](kitchen_sink/README.md) for full details.

```bash
# Go
cd examples/kitchen_sink/go && go build -o scheduler/scheduler ./scheduler && ./scheduler/scheduler

# Rust
cd examples/kitchen_sink/rust && cargo build && ./target/debug/scheduler

# C++
cd examples/kitchen_sink/cpp && mkdir -p build && cd build && cmake .. && make && ./scheduler
```

## Cross-Language Interop

Since all three implementations use the same binary format, you can mix languages freely:

- Start the Go producer and the Rust consumer
- Start the C++ producer and the Go consumer
- Mix any producer/consumer pair across languages

Just make sure both processes use the same shared memory name. The dedicated [interop](#cross-language-interop-1) example demonstrates this explicitly with a Go producer, Rust consumer, and C++ reader all accessing the same segment.
