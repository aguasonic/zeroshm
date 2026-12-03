# ZeroSHM Codata Async Example — Future & Lazy

This example demonstrates ZeroSHM's **Future** and **Lazy** primitives in a realistic computation service scenario, implemented in Go, Rust, and C++.

## Scenario

### Future Demo: Computation Service

- **Client** creates a shared memory segment containing:
  - A **queue** for submitting computation requests
  - **3 futures** for receiving computation results
  - A **lazy** value for the Fibonacci computation
- **Client** submits 3 computation requests (sum of 1..N for N=10, 100, 1000) via the queue
- **Service** opens the queue and futures, reads requests, computes results, and sets the corresponding futures
- **Client** blocks on each future and prints the result
- This demonstrates the request→compute→complete→wait cycle across processes

### Lazy Demo: Cache Service

- **Client** creates a lazy value for an expensive computation (Fibonacci(30))
- **Both client and service** open the same lazy value and try to force the computation
- **Only one process** wins the race and actually computes the value; the other gets the cached result instantly
- This demonstrates that the expensive function is only called once across all processes

**Note on C++ Lazy:** The C++ Lazy implementation uses computation descriptors (CONSTANT, ADD, MULTIPLY, etc.) rather than closures. Therefore, the C++ version creates the lazy with a pre-computed constant value, demonstrating shared access to cached values across processes. Go and Rust use closures (`Force`/`get_or_init`) to demonstrate the "compute once across processes" pattern.

## Shared Memory Layout

- **Segment name:** `/zeroshm_codata_async` (distinct from other examples)
- **Queue:** `requests` — MPMC queue (capacity 32) for computation requests (int64)
- **Futures:** `future_0`, `future_1`, `future_2` — 3 futures for computation results (int64)
- **Lazy:** `fibonacci` — lazy value for Fibonacci(30) computation (int64)

## Files

| Language | Files |
|----------|-------|
| Go | `go/go.mod`, `go/client/main.go`, `go/service/main.go` |
| Rust | `rust/Cargo.toml`, `rust/src/client.rs`, `rust/src/service.rs` |
| C++ | `cpp/CMakeLists.txt`, `cpp/client.cpp`, `cpp/service.cpp` |

## Building

### Go
```bash
cd examples/codata_async/go
go build -o bin/client ./client
go build -o bin/service ./service
```

### Rust
```bash
cd examples/codata_async/rust
cargo build
```

### C++
```bash
cd examples/codata_async/cpp
mkdir -p build && cd build
cmake ..
make
```

## Running

Run the service and client as separate processes. The service waits for the client to create the shared memory segment.

### Go
```bash
# Terminal 1
./bin/service

# Terminal 2 (run after service starts)
./bin/client
```

### Rust
```bash
# Terminal 1
cargo run --bin service

# Terminal 2 (run after service starts)
cargo run --bin client
```

### C++
```bash
# Terminal 1
./build/service

# Terminal 2 (run after service starts)
./build/client
```

## Expected Output

### Client Output
```
=== ZeroSHM Codata Async: <Language> Client ===
Client: created shared memory with queue, 3 futures, and lazy value
Client: lazy Fibonacci(30) = 832040 (expected 832040) [OK]
Client: submitting computation requests...
Client: submitted request 0: sum(1..10)
Client: submitted request 1: sum(1..100)
Client: submitted request 2: sum(1..1000)
Client: waiting for computation results...
Client: result 0: sum(1..10) = 55 (expected 55) [OK]
Client: result 1: sum(1..100) = 5050 (expected 5050) [OK]
Client: result 2: sum(1..1000) = 500500 (expected 500500) [OK]
Client: all computations completed successfully!
Client: exiting and cleaning up shared memory
```

For Go and Rust, one of the processes (client or service) will print:
```
<Process>: computing Fibonacci(30)...
<Process>: got lazy result=832040 (elapsed=...)
```
The other process will get the cached result instantly (elapsed time much shorter).

### Service Output
```
=== ZeroSHM Codata Async: <Language> Service ===
Service: opened shared memory with queue, 3 futures, and lazy value
Service: lazy Fibonacci(30) = 832040
Service: waiting for computation requests...
Service: received request 0: sum(1..10)
Service: computed result 0: sum(1..10) = 55
Service: received request 1: sum(1..100)
Service: computed result 1: sum(1..100) = 5050
Service: received request 2: sum(1..1000)
Service: computed result 2: sum(1..1000) = 500500
Service: all requests processed!
Service: exiting
```

## API Reference

### Go
- `NewFuture[T Numeric](mem, name)` / `OpenFuture[T Numeric](mem, name)`
- `future.SetValue(value) bool` / `future.SetError(msg) bool`
- `future.Get() (T, error)` / `future.TryGet() (T, error)` / `future.GetTimeout(timeout) (T, bool, error)`
- `NewLazy[T Numeric](mem, name)` / `OpenLazy[T Numeric](mem, name)`
- `lazy.Force(compute func() (T, error)) (T, error)` — first caller computes, others wait
- `lazy.Get() (T, error)` / `lazy.Peek() (T, error)`
- `lazy.IsComputed() bool` / `lazy.ComputeCount() int`

### Rust
- `Future::new(&mem, name)` / `Future::open(&mem, name)`
- `future.set_value(value) -> bool`
- `future.get() -> Result<T>` / `future.try_get() -> Result<Option<T>>` / `future.get_timeout(timeout) -> Result<Option<T>>`
- `Lazy::new(&mem, name)` / `Lazy::open(&mem, name)`
- `lazy.get_or_init(f: FnOnce() -> T) -> T` — first caller computes, others wait
- `lazy.get() -> Result<T>`
- `lazy.is_computed() -> bool`

### C++
- `Future<T>::create(mem, name)` / `Future<T>::open(mem, name)` — returns `std::expected<Future, Error>`
- `future.set_value(value) -> bool` / `future.set_error(msg) -> bool`
- `future.get() -> T` / `future.try_get() -> std::expected<T, Error>` / `future.get_for(timeout) -> std::expected<T, Error>`
- `Lazy<T>::create(mem, name, value)` / `Lazy<T>::create(mem, name, op)` / `Lazy<T>::open(mem, name)` — returns `std::expected<Lazy, Error>`
- `lazy.force() -> T` — computes and caches (uses ComputationOp descriptor)
- `lazy.peek() -> std::expected<T, Error>`
- `lazy.is_computed() -> bool`

**Note:** C++ `Lazy` uses computation descriptors (CONSTANT, ADD, MULTIPLY, NEGATE, CHAIN, EXTERNAL) rather than closures. The EXTERNAL op type is not yet implemented for cross-process computation.

## Key Technical Details

### Future Semantics
- A future represents a value that will be available at some point in the future
- The producer calls `set_value()` exactly once to publish the result
- Consumers call `get()` to block until the result is available
- Multiple consumers can wait on the same future
- Go/C++ use atomic state transitions (PENDING→COMPUTING→READY/ERROR)
- Rust composes `Once` + `Semaphore` primitives

### Lazy Semantics
- A lazy value is computed at most once across all processes
- The first caller to force computation wins the race (via atomic CAS)
- Subsequent callers get the cached result instantly
- Go uses atomic state transitions (NOT_COMPUTED→COMPUTING→COMPUTED/ERROR)
- Rust uses the `Once` primitive
- C++ uses `ComputationOp` descriptors stored in shared memory

### Cross-Process Coordination
- The queue provides a lock-free MPMC channel for submitting requests
- Futures provide one-shot completion signaling
- Lazy values provide memoized computation across processes
- All primitives work across process boundaries via shared memory

## Verification

- Client receives correct results for all 3 computations (sum(1..10)=55, sum(1..100)=5050, sum(1..1000)=500500)
- Lazy value is 832040 (Fibonacci(30)) for all processes
- For Go/Rust: only one process logs "computing Fibonacci(30)...", the other gets the cached result
- All processes exit cleanly
