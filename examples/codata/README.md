# ZeroSHM Codata Example — Channel & Stream

This example demonstrates ZeroSHM's **Channel** and **Stream** primitives in a log processing pipeline. It shows how these async messaging patterns work across process boundaries in shared memory.

## Scenario

A log processing pipeline with four independent processes:

```
Producer ──(channel)──> Consumer ──(stream_a)──> Subscriber A (filter ERROR)
                          │
                          └──(stream_b)──> Subscriber B (count all)
```

- **Producer**: Creates the shared memory segment with a buffered channel (capacity 16) and two streams (capacity 32 each). Sends 20 log entries with mixed severity levels (DEBUG, INFO, WARN, ERROR), then sends a sentinel value (-1) to signal completion.
- **Consumer**: Opens the channel and both streams. Reads entries from the channel and **fans out** each entry to both streams. Forwards the sentinel to both streams when done.
- **Subscriber A**: Subscribes to stream_a and **filters** for ERROR-level entries only. Reports how many errors it observed.
- **Subscriber B**: Subscribes to stream_b and **counts** all entries. Reports the total count and a breakdown by level.

This demonstrates:
- **Channel**: Buffered message passing with backpressure (1-to-1 communication)
- **Stream**: Pub-sub fan-out where a single source distributes to multiple subscribers
- **Sentinel-based completion**: A special value (-1) signals end-of-stream to downstream processes

## Directory Structure

```
examples/codata/
├── go/           # Go version
│   ├── go.mod
│   ├── go.sum
│   ├── producer/
│   │   └── main.go
│   ├── consumer/
│   │   └── main.go
│   ├── subscriber_a/
│   │   └── main.go
│   └── subscriber_b/
│       └── main.go
├── rust/         # Rust version
│   ├── Cargo.toml
│   ├── Cargo.lock
│   └── src/
│       ├── producer.rs
│       ├── consumer.rs
│       ├── subscriber_a.rs
│       └── subscriber_b.rs
├── cpp/          # C++ version
│   ├── CMakeLists.txt
│   ├── producer.cpp
│   ├── consumer.cpp
│   ├── subscriber_a.cpp
│   └── subscriber_b.cpp
└── README.md
```

## Building and Running

Each language version is self-contained and can be run independently. You need **four terminals** to run the full pipeline.

### Go Version

**Terminal 1 — Producer:**
```bash
cd examples/codata/go
go run ./producer
```

**Terminal 2 — Consumer:** (start shortly after the producer)
```bash
cd examples/codata/go
go run ./consumer
```

**Terminal 3 — Subscriber A:** (start shortly after the producer)
```bash
cd examples/codata/go
go run ./subscriber_a
```

**Terminal 4 — Subscriber B:** (start shortly after the producer)
```bash
cd examples/codata/go
go run ./subscriber_b
```

### Rust Version

**Terminal 1 — Producer:**
```bash
cd examples/codata/rust
cargo run --bin producer
```

**Terminal 2 — Consumer:**
```bash
cd examples/codata/rust
cargo run --bin consumer
```

**Terminal 3 — Subscriber A:**
```bash
cd examples/codata/rust
cargo run --bin subscriber_a
```

**Terminal 4 — Subscriber B:**
```bash
cd examples/codata/rust
cargo run --bin subscriber_b
```

### C++ Version

First, build all binaries:
```bash
cd examples/codata/cpp
mkdir -p build && cd build
cmake ..
make
```

**Terminal 1 — Producer:**
```bash
cd examples/codata/cpp/build
./producer
```

**Terminal 2 — Consumer:**
```bash
cd examples/codata/cpp/build
./consumer
```

**Terminal 3 — Subscriber A:**
```bash
cd examples/codata/cpp/build
./subscriber_a
```

**Terminal 4 — Subscriber B:**
```bash
cd examples/codata/cpp/build
./subscriber_b
```

## Expected Output

All four processes should produce output similar to:

**Producer:**
```
Producer: created shared memory with channel(cap=16), stream_a(cap=32), stream_b(cap=32)
Producer: sending log entries to channel...
Producer: sent entry  1 [INFO]
Producer: sent entry  2 [DEBUG]
...
Producer: sent entry 20 [ERROR]
Producer: sending completion sentinel...
Producer: all 20 entries + sentinel sent. Waiting for consumers...
Producer: exiting and cleaning up shared memory
```

**Consumer:**
```
Consumer: waiting for shared memory segment...
Consumer: connected to channel and streams
Consumer: published entry  1 [INFO] to both streams
Consumer: published entry  2 [DEBUG] to both streams
...
Consumer: published entry 20 [ERROR] to both streams
Consumer: received sentinel from channel
Consumer: sent sentinel to both streams
Consumer: processed 20 entries, exiting
```

**Subscriber A:**
```
Subscriber A: waiting for shared memory segment...
Subscriber A: subscribed to stream_a, filtering for ERROR entries
Subscriber A: ERROR entry 1: [ERROR]
Subscriber A: ERROR entry 2: [ERROR]
Subscriber A: ERROR entry 3: [ERROR]
Subscriber A: ERROR entry 4: [ERROR]
Subscriber A: ERROR entry 5: [ERROR]
Subscriber A: received sentinel, stopping
Subscriber A: received 20 total entries, 5 were ERROR
Subscriber A: ERROR filter test PASSED!
```

**Subscriber B:**
```
Subscriber B: waiting for shared memory segment...
Subscriber B: subscribed to stream_b, counting all entries
Subscriber B: received sentinel, stopping
Subscriber B: received 20 total entries
Subscriber B: breakdown: 3 DEBUG, 9 INFO, 3 WARN, 5 ERROR
Subscriber B: count test PASSED!
```

## Key Technical Points

- **Channel semantics**: The buffered channel (capacity 16) allows the producer to send up to 16 entries without blocking. Once full, the producer blocks until the consumer reads entries (backpressure).
- **Stream fan-out**: The consumer publishes each entry to **two separate streams**, demonstrating how a single data source can be distributed to multiple subscribers. Each stream is an independent ring buffer.
- **Sentinel-based signaling**: Instead of closing channels/streams (which requires special handling), a sentinel value (-1) is used to signal end-of-stream. This is a simple and portable pattern that works across all three language implementations.
- **Log levels as integers**: Log entries are represented as `int32` values (0=DEBUG, 1=INFO, 2=WARN, 3=ERROR) because the Go Channel and Stream types are constrained to numeric types. Rust and C++ support any trivially copyable / `Pod` type, but we use `int32` for cross-language consistency.
- **Subscriber transformations**: Each subscriber applies its own transformation to the data — Subscriber A filters (predicate), Subscriber B aggregates (fold/count). This demonstrates the reactive stream pattern where subscribers define how they process events.
- **Idiomatic error handling**: Go uses error values with early returns, Rust uses `Result<T, Error>` with pattern matching, and C++ uses `std::expected` with manual error checking.

## Cleanup

The producer cleans up the shared memory segment when it exits. If a process is killed before completing, you can manually clean up:

```bash
# macOS/Linux
rm /dev/shm/zeroshm_codata   # Linux
# or use the ZeroSHM CLI
zeroshm unlink /zeroshm_codata
```

## Verification

- **Subscriber A** should observe exactly **5 ERROR entries** out of 20 total
- **Subscriber B** should count exactly **20 entries** with breakdown: 3 DEBUG, 9 INFO, 3 WARN, 5 ERROR
- Both subscribers report `PASSED!` on successful completion
- All processes exit cleanly
