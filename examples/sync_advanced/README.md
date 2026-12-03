# Advanced Sync Primitives Example

This example demonstrates the remaining ZeroSHM synchronization primitives (semaphore, latch, once, event, signal) in a realistic connection pool manager scenario across three languages: Go, Rust, and C++.

## Scenario

A connection pool manager that coordinates multiple worker processes using shared memory synchronization:

- **Semaphore** (count=3): Limits concurrent "connections" to a shared resource. Workers acquire before performing work and release after.
- **Latch** (count=5): The manager waits until all 5 workers complete their tasks.
- **Once**: Ensures initialization (pool metadata) happens exactly once, even if multiple workers try.
- **Event** (manual-reset): A "shutdown" signal that workers check before each task.
- **Signal** (one-shot): A "work available" notification that triggers workers to begin processing.

## Flow

1. Manager creates all primitives in shared memory, signals work available
2. Manager spawns 5 worker processes
3. Each worker: performs once-initialization, waits for work signal, executes 3 tasks (acquire semaphore → increment counters → release semaphore), counts down latch
4. Manager waits on latch, signals shutdown event, verifies results

This demonstrates bounded concurrency (semaphore), one-shot countdown (latch), idempotent initialization (once), manual-reset signaling (event), and reactive versioning (signal) — all across process boundaries.

## Expected Output

Each worker completes 3 tasks, for a total of 15 tasks across all workers:

```
Advanced sync primitives test PASSED!
```

## Building and Running

### Go

```bash
cd go
go build -o bin/manager manager/main.go
go build -o bin/worker worker/main.go
./bin/manager
```

### Rust

```bash
cd rust
cargo build
./target/debug/manager
```

### C++

```bash
cd cpp
mkdir -p build && cd build
cmake .. && make
./manager
```

## Shared Memory Layout

- **Segment name:** `/zeroshm_sync_advanced`
- **Semaphore:** `semaphore` — counting semaphore (initial_count=3, max_count=3)
- **Latch:** `latch` — 5 participants
- **Once:** `once` — idempotent initialization flag
- **Event:** `event` — manual-reset event for shutdown (creates companion `event_sem`)
- **Signal:** `work_signal` — Signal\<int32\> for work available (creates companion `work_signal_state` and `work_signal_mtx`)
- **Array:** `task_counts` — 5 int64 values, one per worker
- **Array:** `total_tasks` — 1 int64 value, total tasks completed

## Notes

- The segment is unlinked after each run, so the example can be run repeatedly.
- Workers use fork+exec (C++) or os/exec (Go) or std::process::Command (Rust) to spawn child processes.
- All three language versions produce identical results, demonstrating cross-language interoperability.
