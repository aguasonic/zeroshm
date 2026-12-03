# ZeroSHM Latest Example: Real-Time Gauge Reader

This example demonstrates the **Latest** structure — a single-producer, multi-reader shared memory value with built-in condition-variable signaling. This is a key zero-CPU-wait performance feature: consumers block (true OS-level sleep) until the producer signals a new value, instead of polling.

## Scenario

A real-time gauge/sensor simulation:
- A **producer** process periodically updates a `Latest<float64>` structure (simulating a gauge reading)
- The producer calls `Set(value)` after each update, which automatically broadcasts the condition variable
- A **consumer** process calls `WaitForChange(lastVersion, timeout)` which blocks (zero CPU) until the producer signals, then reads the latest value
- The consumer prints each value as it arrives with the elapsed wait time
- The producer updates 10 times with 1-second intervals, then exits

## Shared Memory Layout

- **Segment name:** `/zeroshm_latest` (distinct from other examples)
- **Size:** 1 MB (1 << 20 bytes)
- **Table max entries:** 32
- **Latest:** `gauge` — element type `float64` (8 bytes), with built-in mutex + condition variable

## Flow

1. Producer creates shared memory segment and `Latest<float64>` with initial value 0.0 (version 1)
2. Producer waits 3 seconds to let the consumer attach
3. Consumer opens the memory segment and the Latest structure
4. Consumer reads the initial value (0.0, version 1)
5. Producer starts updating the gauge: 1.5, 3.0, 4.5, ..., 15.0 (versions 2-11) at 1-second intervals
6. Consumer blocks on `WaitForChange` and receives each update as it arrives
7. After 10 updates, the consumer exits
8. Producer waits briefly for the consumer to finish, then cleans up

## Key Technical Points

1. **Zero-CPU blocking:** The consumer uses `pthread_cond_timedwait` (via `WaitForChange`) to block. The thread is suspended by the OS scheduler and uses ~0% CPU while waiting. This is in contrast to polling, which wastes CPU cycles.

2. **Condition variable signaling:** The producer's `Set()` method writes the value, increments the version atomically, and broadcasts the condition variable to wake all blocked readers.

3. **Version tracking:** The consumer tracks the last version it saw and only accepts values where the version has advanced. This prevents reading stale values and handles spurious wakeups.

4. **Single-producer constraint:** `Latest` is designed for a single producer. Multiple producers could cause version counter races. For multiple producers, use a `Queue` or `Channel` instead.

5. **Cross-process synchronization:** The mutex and condition variable are initialized with `PTHREAD_PROCESS_SHARED`, enabling true cross-process blocking. This works because both processes map the same shared memory segment.

## API Reference

| Language | Create/Open | Write | Read (blocking) | Read (non-blocking) | Version |
|----------|-------------|-------|-----------------|---------------------|---------|
| **Go** | `NewLatest[float64](mem, name, initial)` / `OpenLatest[float64](mem, name)` | `Set(value)` | `WaitForChange(lastVersion, timeout) (value, version, changed)` | `Get() (value, version)` | `Version() uint64` |
| **Rust** | `Latest::new(&mem, name, initial)` / `Latest::open(&mem, name)` | `set(value)` | `wait_for_change(last_version, timeout) -> (T, u64, bool)` | `get() -> (T, u64)` | `version() -> u64` |
| **C++** | `Latest::create(mem, name, initial)` / `Latest::open(mem, name)` | `set(value)` | `wait_for_change(last_version, timeout) -> (T, uint64_t, bool)` | `get() -> (T, uint64_t)` | `version() -> uint64_t` |

## Building

### Go
```bash
cd examples/latest/go
go mod tidy
go build -o bin/gauge_producer ./gauge_producer
go build -o bin/gauge_consumer ./gauge_consumer
```

### Rust
```bash
cd examples/latest/rust
cargo build
```

### C++
```bash
cd examples/latest/cpp
mkdir -p build && cd build
cmake ..
make
```

## Running

Run the producer in the background first, then the consumer:

### Go
```bash
cd examples/latest/go
./bin/gauge_producer &
sleep 2
./bin/gauge_consumer
wait
```

### Rust
```bash
cd examples/latest/rust
./target/debug/gauge_producer &
sleep 2
./target/debug/gauge_consumer
wait
```

### C++
```bash
cd examples/latest/cpp/build
./gauge_producer &
sleep 2
./gauge_consumer
wait
```

## Expected Output

```
=== ZeroSHM Latest: Gauge Producer ===
Created Latest 'gauge' with initial value 0.0 (version 1)
Waiting 3 seconds for consumer to attach...
=== ZeroSHM Latest: Gauge Consumer ===
Opened Latest 'gauge' (current version: 1)
Initial gauge value: 0.0 (version 1)
Waiting for gauge updates (blocking with zero CPU)...
Starting 10 updates at 1-second intervals...
  Updated gauge to 1.5 (version 2)
  [read 1] gauge = 1.5 (version 2) after ~1000ms
  Updated gauge to 3.0 (version 3)
  [read 2] gauge = 3.0 (version 3) after ~1000ms
  ...
  Updated gauge to 15.0 (version 11)
  [read 10] gauge = 15.0 (version 11) after ~1000ms
Consumer received 10 updates. Done.
Updates complete. Waiting for consumer to finish reading...
Producer done.
```

Each `[read N]` line shows that the consumer was blocked (using zero CPU) and woke up immediately when the producer signaled. The elapsed time is approximately 1 second (the interval between producer updates), demonstrating low-latency delivery.

## Performance Note

The key benefit of `Latest` is that the consumer uses **zero CPU** while waiting. You can verify this by running `top` or `htop` while the consumer is blocked — the consumer process will show ~0% CPU usage, in contrast to a polling-based approach which would show 100% CPU on one core.
