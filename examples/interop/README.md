# ZeroSHM Cross-Language Interop Example

This example demonstrates ZeroSHM's core differentiator: **three different languages reading and writing the same shared memory segment**.

## Scenario

- A **Go producer** creates a shared memory segment, writes 10 temperature readings to a typed array, and pushes a completion signal to a lock-free queue.
- A **Rust consumer** opens the same segment, reads the temperature array, and verifies the data.
- A **C++ reader** opens the same segment, reads the temperature array, and verifies the data.

All three programs use the same shared memory name (`/zeroshm_interop`) and structure names (`temperatures` array, `events` queue). This proves binary format compatibility across Go, Rust, and C++ implementations.

## Directory Structure

```
examples/interop/
├── go/           # Go producer
│   ├── go.mod
│   └── producer/
│       └── main.go
├── rust/         # Rust consumer
│   ├── Cargo.toml
│   └── src/
│       └── consumer.rs
├── cpp/          # C++ reader
│   ├── CMakeLists.txt
│   └── reader.cpp
└── README.md
```

## Building and Running

### Step 1: Run the Go Producer (Terminal 1)

The Go producer creates the shared memory segment and writes data:

```bash
cd examples/interop/go
go run ./producer
```

The producer will write 10 temperature readings (20.0C through 24.5C), push two completion signals to the queue (one for the Rust consumer and one for the C++ reader), and then wait 30 seconds for consumers to read the data before exiting and cleaning up the shared memory.

### Step 2: Run the Rust Consumer (Terminal 2)

Start this shortly after the Go producer (it will wait for the shared memory to appear):

```bash
cd examples/interop/rust
cargo run --bin consumer
```

The Rust consumer will open the shared memory in read-only mode, wait for the completion signal, read all 10 temperature values, and verify they match what the Go producer wrote.

### Step 3: Run the C++ Reader (Terminal 3)

First, build the C++ reader:

```bash
cd examples/interop/cpp
mkdir -p build && cd build
cmake ..
make
```

Then run it (start shortly after the Go producer):

```bash
./reader
```

The C++ reader will open the shared memory in read-only mode, wait for the completion signal, read all 10 temperature values, and verify they match what the Go producer wrote.

## Expected Output

All three programs should see the same 10 temperature values:

```
arr[0] = 20.0C
arr[1] = 20.5C
arr[2] = 21.0C
arr[3] = 21.5C
arr[4] = 22.0C
arr[5] = 22.5C
arr[6] = 23.0C
arr[7] = 23.5C
arr[8] = 24.0C
arr[9] = 24.5C
```

Both the Rust consumer and C++ reader will report `Cross-language interop test PASSED!` if the data matches.

## Key Technical Points

- **Same binary format**: Go's `float64`, Rust's `f64`, and C++'s `double` all use IEEE 754 double-precision format, so the data is directly readable across languages.
- **Queue-based signaling**: The completion signals (-1) pushed to the queue by Go are correctly received by both Rust and C++, demonstrating that the queue's binary format is compatible across languages. Two signals are pushed so each consumer can pop one.
- **Read-write consumers**: Both the Rust consumer and C++ reader open the shared memory in read-write mode (not read-only) because the queue's pop operation needs to update the head pointer in shared memory. The array itself is only read, but the memory mapping must allow writes for the queue to function.
- **Idiomatic error handling**: Go uses error values, Rust uses `Result`, and C++ uses exceptions (via the `zeroshm` library).

## Cleanup

The Go producer cleans up the shared memory segment when it exits (via `defer mem.Unlink()`). If the producer is killed before completing, you can manually clean up:

```bash
# macOS/Linux
rm /dev/shm/zeroshm_interop   # Linux
# or use the ZeroSHM CLI
zeroshm unlink /zeroshm_interop
```

