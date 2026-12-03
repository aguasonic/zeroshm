# Sync Primitives Example: Mutex & Barrier

This example demonstrates cross-process synchronization using ZeroSHM's mutex and barrier primitives. Each implementation (Go, Rust, C++) is self-contained — the coordinator spawns workers of the same language.

## Scenario

A coordinator process creates 4 worker processes. All workers must:
1. Acquire a shared mutex before writing to a shared counter array
2. Wait at a barrier (count=4) before proceeding to the next phase
3. Each phase increments their slot in the counter array under mutex protection
4. After 3 phases, all workers exit

This demonstrates that mutexes and barriers work correctly across process boundaries.

## Expected Output

```
Coordinator: created shared memory with mutex, barrier(4), and counter array(4)
Worker 0: started
Worker 1: started
Worker 2: started
Worker 3: started
Worker 0: completed phase 0
Worker 1: completed phase 0
Worker 2: completed phase 0
Worker 3: completed phase 0
Worker 0: completed phase 1
Worker 1: completed phase 1
Worker 2: completed phase 1
Worker 3: completed phase 1
Worker 0: completed phase 2
Worker 1: completed phase 2
Worker 2: completed phase 2
Worker 3: completed phase 2
Worker 0: finished all phases
Worker 1: finished all phases
Worker 2: finished all phases
Worker 3: finished all phases
All workers completed successfully

Final counter values:
  counters[0] = 3 (expected 3)
  counters[1] = 3 (expected 3)
  counters[2] = 3 (expected 3)
  counters[3] = 3 (expected 3)

Sync primitives test PASSED!
```

Note: The order of worker output lines may vary since workers run as independent processes.

## Running the Go Version

```bash
cd examples/sync/go

# Build both binaries into bin/ directory (to avoid name collision with source dirs)
mkdir -p bin
go build -o bin/coordinator coordinator/main.go
go build -o bin/worker worker/main.go

# Run the coordinator (it spawns workers automatically)
./bin/coordinator
```

## Running the Rust Version

```bash
cd examples/sync/rust

# Build (creates target/debug/coordinator and target/debug/worker)
cargo build

# Run the coordinator (it spawns workers automatically)
./target/debug/coordinator
```

## Running the C++ Version

```bash
cd examples/sync/cpp

# Create build directory and configure
mkdir -p build && cd build
cmake ..
make

# Run the coordinator (it spawns workers automatically)
./coordinator
```

## Key Technical Points

- **Workers are separate OS processes**, not threads. This proves the sync primitives work across process boundaries.
- **Mutex** provides mutual exclusion: only one worker can increment the counter at a time.
- **Barrier** provides phase synchronization: all 4 workers must complete a phase before any can proceed to the next.
- **Read-write memory** is required for workers because both mutex (semaphore acquire/release) and barrier (arrived counter) modify shared memory.
- **Shared memory layout** is binary-compatible across Go, Rust, and C++, but this example runs same-language coordinators with same-language workers.

## Important Notes

- The shared memory segment `/zeroshm_sync` is automatically cleaned up by the coordinator when it exits.
- If a run is interrupted (e.g., Ctrl+C), you may need to manually clean up:
  - Go: `go run -exec '' - <<'EOF' ... EOF` or simply `rm /dev/shm/z*` (Linux) or use the zeroshm CLI
  - The segment name is hashed to a short OS-level name, so it may not appear as `/zeroshm_sync` in `/dev/shm`
