// Client that demonstrates ZeroSHM's Future and Lazy primitives in a
// computation service scenario.
//
// Future demo:
//   - Creates a shared memory segment with a queue and 3 futures
//   - Submits 3 computation requests (sum of 1..N) via the queue
//   - Waits on each future and prints the result
//
// Lazy demo:
//   - Creates a lazy value with a pre-computed constant (Fibonacci(30))
//   - Both client and service read the cached value
//   - Note: C++ Lazy uses computation descriptors, not closures, so the
//     "compute once across processes" pattern is demonstrated differently
//     than in Go/Rust (see README.md for details)

#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <format>
#include <stdexcept>
#include <thread>
#include <vector>

#include <zeroshm/future.h>
#include <zeroshm/lazy.h>
#include <zeroshm/memory.h>
#include <zeroshm/queue.h>

static constexpr const char *SEGMENT_NAME = "/zeroshm_codata_async";
static constexpr size_t MEMORY_SIZE = 1024 * 1024;   // 1MB
static constexpr size_t MAX_ENTRIES = 128;
static constexpr const char *QUEUE_NAME = "requests";
static constexpr size_t QUEUE_CAPACITY = 32;
static constexpr int NUM_FUTURES = 3;
static constexpr const char *LAZY_NAME = "fibonacci";

/// Computes the sum of integers from 1 to N.
static int64_t sum1to_n(int64_t n) {
   return n * (n + 1) / 2;
}

/// Computes the Nth Fibonacci number iteratively.
static int64_t fibonacci(int64_t n) {
   if (n <= 0)
      return 0;
   if (n == 1)
      return 1;
   int64_t a = 0, b = 1;
   for (int64_t i = 2; i <= n; i++) {
      int64_t temp = a + b;
      a = b;
      b = temp;
   }
   return b;
}

int main() {
   std::printf("=== ZeroSHM Codata Async: C++ Client ===\n");

   // Create shared memory segment (use 0666 permissions so other processes can
   // access)
   zeroshm::Memory mem(SEGMENT_NAME, MEMORY_SIZE, MAX_ENTRIES, 0666);

   // Create queue for computation requests
   auto queue_result =
       zeroshm::Queue<int64_t>::create(mem, QUEUE_NAME, QUEUE_CAPACITY);
   if (!queue_result) {
      throw std::runtime_error(
          std::format("Failed to create queue: {}",
                      zeroshm::error_message(queue_result.error())));
   }
   zeroshm::Queue<int64_t> queue = std::move(*queue_result);

   // Create 3 futures for the 3 computations
   std::vector<zeroshm::Future<int64_t>> futures;
   for (int i = 0; i < NUM_FUTURES; i++) {
      auto name = std::format("future_{}", i);
      auto result = zeroshm::Future<int64_t>::create(mem, name);
      if (!result) {
         throw std::runtime_error(
             std::format("Failed to create future {}: {}", name,
                         zeroshm::error_message(result.error())));
      }
      futures.push_back(std::move(*result));
   }

   // Create lazy value with pre-computed Fibonacci(30) constant
   // Note: C++ Lazy uses computation descriptors, so we create it with
   // a constant value. Both processes will read the same cached value.
   int64_t fib30 = fibonacci(30);
   auto lazy_result = zeroshm::Lazy<int64_t>::create(mem, LAZY_NAME, fib30);
   if (!lazy_result) {
      throw std::runtime_error(
          std::format("Failed to create lazy: {}",
                      zeroshm::error_message(lazy_result.error())));
   }
   zeroshm::Lazy<int64_t> lazy = std::move(*lazy_result);

   std::printf(
       "Client: created shared memory with queue, 3 futures, and lazy value\n");

   // Read the lazy value (should be the pre-computed constant)
   auto peek_result = lazy.peek();
   if (!peek_result) {
      throw std::runtime_error(
          std::format("Failed to peek lazy value: {}",
                      zeroshm::error_message(peek_result.error())));
   }
   std::printf("Client: lazy Fibonacci(30) = %ld (expected %ld) [%s]\n",
               (long)*peek_result, (long)fib30,
               (*peek_result == fib30 ? "OK" : "MISMATCH"));

   // Future demo: submit 3 computation requests
   // Each request is the N value for "sum of 1..N"
   std::vector<int64_t> requests = {10, 100, 1000};
   std::printf("Client: submitting computation requests...\n");
   for (int i = 0; i < NUM_FUTURES; i++) {
      auto push_result = queue.push(requests[i]);
      if (!push_result) {
         std::fprintf(stderr, "Client: failed to push request %d\n", i);
         return 1;
      }
      std::printf("Client: submitted request %d: sum(1..%ld)\n", i,
                  (long)requests[i]);
   }

   // Wait for the service to process all requests
   // The service will set each future when it completes a computation
   std::printf("Client: waiting for computation results...\n");
   for (int i = 0; i < NUM_FUTURES; i++) {
      // Wait for the future to be ready
      auto result = futures[i].get();
      int64_t expected = sum1to_n(requests[i]);
      std::string status = (result == expected) ? "OK" : "MISMATCH";
      std::printf("Client: result %d: sum(1..%ld) = %ld (expected %ld) [%s]\n",
                  i, (long)requests[i], (long)result, (long)expected,
                  status.c_str());
   }

   std::printf("Client: all computations completed successfully!\n");

   // Wait a bit for the service to finish before cleaning up
   std::this_thread::sleep_for(std::chrono::seconds(2));

   std::printf("Client: exiting and cleaning up shared memory\n");
   // Memory is automatically unlinked when the Memory object goes out of scope
   return 0;
}
