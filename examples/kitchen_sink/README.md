# Kitchen Sink Example

This example demonstrates the **composition** of multiple ZeroSHM structures in a single program, showing how they work together in a realistic system. It's a mini job scheduler that uses 8 different ZeroSHM structure types.

## Scenario

A mini distributed job scheduler running in a **single process** with multiple threads:

- **Submitter thread** submits 10 jobs to a shared memory queue
- **4 Worker threads** process jobs concurrently (limited by a semaphore)
- **Main thread** monitors completion and verifies results

All inter-component communication uses ZeroSHM structures, demonstrating that they can compose into a coherent system even within a single process (and would work equally well across processes).

## Architecture

```
                    Shared Memory Segment (/zeroshm_kitchen_sink)
                    ┌─────────────────────────────────────────────────┐
                    │                                                  │
  Submitter Thread  │  Queue(job_queue)     Array(results)            │
       │            │       │                    ▲                    │
       ▼            │       ▼                    │                    │
  Push jobs ───────►│  Workers ──────────────────┼─── Mutex           │
       │            │   (4 threads)              │   (result_mutex)   │
       │            │       │                    │                    │
       │            │       ├─► Semaphore        │                    │
       │            │       │    (job_semaphore) │                    │
       │            │       │    [max 4]         │                    │
       │            │       │                    │                    │
       │            │       ├─► Channel ─────────┼──► Main Thread     │
       │            │       │    (done_channel)  │    (receives       │
       │            │       │                    │     completions)   │
       │            │       │                    │                    │
       │            │       └─► Barrier           │                    │
       │            │          (worker_barrier)   │                    │
       │            │          [sync startup]     │                    │
       │            │                             │                    │
       │            │  Latest(status) ────────────┼──► Broadcasts      │
       │            │   [idle→processing→done]    │    status          │
       │            │                             │                    │
       └────────────┴─────────────────────────────┴────────────────────┘
```

## Structures Used

| Structure | Name | Role |
|-----------|------|------|
| **Memory** | `/zeroshm_kitchen_sink` | Shared memory segment (256KB) containing all structures |
| **Queue** | `job_queue` | MPMC queue (capacity 20) for job submissions |
| **Array** | `results` | Stores job results (10 slots, `int64`) |
| **Mutex** | `result_mutex` | Protects the results array from concurrent writes |
| **Barrier** | `worker_barrier` | Synchronizes 4 workers at startup |
| **Channel** | `done_channel` | Async completion notifications (capacity 16) |
| **Semaphore** | `job_semaphore` | Limits concurrent job execution to 4 |
| **Latest** | `status` | Broadcasts scheduler status (idle → processing → completed) |

## Flow

1. **Setup**: Main thread creates the memory segment and all 7 structures
2. **Start**: Main thread sets `Latest` status to "processing"
3. **Submit**: Submitter thread pushes 10 job IDs (0-9) into the queue, then pushes 4 sentinel values (-1) to signal workers to exit
4. **Process**: Each worker:
   - Waits at the barrier for startup synchronization
   - Acquires the semaphore (limits to 4 concurrent)
   - Pops a job from the queue (non-blocking, retries if empty)
   - Computes result = jobID × 2
   - Writes result to the array under mutex protection
   - Releases the semaphore
   - Sends completion notification via channel
   - Repeats until it receives the sentinel
5. **Monitor**: Main thread receives 10 completion notifications from the channel
6. **Complete**: Main thread sets `Latest` status to "completed"
7. **Verify**: Main thread checks that all 10 results are correct
8. **Cleanup**: Shared memory is automatically unlinked when the process exits

## Expected Output

```
=== ZeroSHM Kitchen Sink: Mini Job Scheduler ===
Created shared memory with: Queue(20), Array(10), Mutex, Barrier(4), Channel(16), Semaphore(4), Latest
Status: processing
Submitter: submitting jobs...
Worker 0: started
Worker 1: started
Worker 2: started
Worker 3: started
Main: waiting for job completions...
Submitter: submitted job 0
Worker X: processed job 0 (result=0)
Main: job 0 completed (total: 1/10)
...
Submitter: submitted job 9
Worker X: processed job 9 (result=18)
Main: job 9 completed (total: 10/10)
Status: completed
Submitter: all jobs + sentinels submitted
Worker 0: finished (processed N jobs)
Worker 1: finished (processed N jobs)
Worker 2: finished (processed N jobs)
Worker 3: finished (processed N jobs)

Verifying results:
  results[0] = 0 (expected 0) [OK]
  results[1] = 2 (expected 2) [OK]
  ...
  results[9] = 18 (expected 18) [OK]

Kitchen Sink test PASSED!
```

## Build & Run

### Go

```bash
cd examples/kitchen_sink/go
go build -o scheduler/scheduler ./scheduler
./scheduler/scheduler
```

### Rust

```bash
cd examples/kitchen_sink/rust
cargo build
./target/debug/scheduler
```

### C++

```bash
cd examples/kitchen_sink/cpp
mkdir -p build && cd build
cmake ..
make
./scheduler
```

## Key Takeaways

1. **Composition**: 8 different ZeroSHM structure types work together seamlessly in a single system
2. **Single-process demo**: Even within one process, ZeroSHM structures provide structured inter-component communication (and would work across processes)
3. **Thread safety**: Mutex, Semaphore, and Barrier demonstrate cross-thread synchronization
4. **Async notification**: Channel enables event-driven completion tracking
5. **Status broadcast**: Latest provides a simple publish-subscribe mechanism for system state
6. **Lock-free queue**: The MPMC queue handles concurrent producers and consumers without locks

## Files

- `go/go.mod` — Go module with replace directive to local library
- `go/scheduler/main.go` — Go implementation (257 lines)
- `rust/Cargo.toml` — Rust package with path dependency
- `rust/src/scheduler.rs` — Rust implementation (301 lines)
- `cpp/CMakeLists.txt` — CMake build configuration
- `cpp/scheduler.cpp` — C++ implementation (271 lines)
- `README.md` — This file
