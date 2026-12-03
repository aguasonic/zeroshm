// Service that demonstrates ZeroSHM's Future and Lazy primitives in a
// computation service scenario.
//
// Future demo:
//   - Opens the queue and 3 futures created by the client
//   - Reads computation requests from the queue
//   - Computes each result (sum of 1..N) and sets the corresponding future
//
// Lazy demo:
//   - Opens the lazy value created by the client
//   - Reads the cached value (demonstrates shared access to lazy values)
//   - Note: C++ Lazy uses computation descriptors, not closures, so the
//     "compute once across processes" pattern is demonstrated differently
//     than in Go/Rust (see README.md for details)

#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <format>
#include <optional>
#include <stdexcept>
#include <thread>
#include <vector>

#include <zeroshm/future.h>
#include <zeroshm/lazy.h>
#include <zeroshm/memory.h>
#include <zeroshm/queue.h>

static constexpr const char* SEGMENT_NAME = "/zeroshm_codata_async";
static constexpr size_t MAX_ENTRIES = 128;
static constexpr const char* QUEUE_NAME = "requests";
static constexpr int NUM_FUTURES = 3;
static constexpr const char* LAZY_NAME = "fibonacci";

/// Computes the sum of integers from 1 to N.
static int64_t sum1to_n(int64_t n) {
    return n * (n + 1) / 2;
}

int main() {
    std::printf("=== ZeroSHM Codata Async: C++ Service ===\n");

    // Wait for the client to create the shared memory segment and structures
    // Retry every 100ms for up to 10 seconds

    // Retry opening memory, queue, futures, and lazy until all are available
    std::optional<zeroshm::Memory> mem_opt = std::nullopt;
    std::optional<zeroshm::Queue<int64_t>> queue = std::nullopt;
    std::optional<std::vector<zeroshm::Future<int64_t>>> futures = std::nullopt;
    std::optional<zeroshm::Lazy<int64_t>> lazy = std::nullopt;
    bool success = false;

    for (int attempt = 0; attempt < 100; attempt++) {
        // Try to open shared memory segment (size=0 means open existing)
        try {
            zeroshm::Memory mem_tmp(SEGMENT_NAME, 0, MAX_ENTRIES);
            mem_opt.reset();
            mem_opt.emplace(std::move(mem_tmp));
        } catch (const std::exception&) {
            mem_opt.reset();
            std::this_thread::sleep_for(std::chrono::milliseconds(100));
            continue;
        }

        // Try to open queue for computation requests
        auto queue_result = zeroshm::Queue<int64_t>::open(*mem_opt, QUEUE_NAME);
        if (!queue_result) {
            queue.reset();
            std::this_thread::sleep_for(std::chrono::milliseconds(100));
            continue;
        }
        queue.reset();
        queue.emplace(std::move(*queue_result));

        // Try to open 3 futures
        std::vector<zeroshm::Future<int64_t>> opened_futures;
        bool all_opened = true;
        for (int i = 0; i < NUM_FUTURES; i++) {
            auto name = std::format("future_{}", i);
            auto result = zeroshm::Future<int64_t>::open(*mem_opt, name);
            if (!result) {
                all_opened = false;
                break;
            }
            opened_futures.push_back(std::move(*result));
        }
        if (!all_opened) {
            futures = std::nullopt;
            std::this_thread::sleep_for(std::chrono::milliseconds(100));
            continue;
        }
        futures = std::move(opened_futures);

        // Try to open lazy value
        auto lazy_result = zeroshm::Lazy<int64_t>::open(*mem_opt, LAZY_NAME);
        if (!lazy_result) {
            lazy.reset();
            std::this_thread::sleep_for(std::chrono::milliseconds(100));
            continue;
        }
        lazy.reset();
        lazy.emplace(std::move(*lazy_result));

        // All structures opened successfully
        success = true;
        break;
    }

    if (!success) {
        throw std::runtime_error("Failed to open shared memory structures after 10 seconds");
    }

    std::printf("Service: opened shared memory with queue, 3 futures, and lazy value\n");

    // Read the lazy value (should be the pre-computed constant)
    auto peek_result = lazy->peek();
    if (!peek_result) {
        throw std::runtime_error(std::format("Failed to peek lazy value: {}", zeroshm::error_message(peek_result.error())));
    }
    std::printf("Service: lazy Fibonacci(30) = %ld\n", (long)*peek_result);

    // Future demo: read requests from the queue and process them
    std::printf("Service: waiting for computation requests...\n");
    for (int i = 0; i < NUM_FUTURES; i++) {
        // Read a request from the queue
        auto pop_result = queue->pop();
        if (!pop_result) {
            std::fprintf(stderr, "Service: failed to pop request %d\n", i);
            return 1;
        }
        int64_t n = *pop_result;

        std::printf("Service: received request %d: sum(1..%ld)\n", i, (long)n);

        // Simulate some computation time
        std::this_thread::sleep_for(std::chrono::milliseconds(50));

        // Compute the result
        int64_t result = sum1to_n(n);

        // Set the future with the result
        if (!(*futures)[i].set_value(result)) {
            std::fprintf(stderr, "Service: failed to set future %d\n", i);
            return 1;
        }
        std::printf("Service: computed result %d: sum(1..%ld) = %ld\n", i, (long)n, (long)result);
    }

    std::printf("Service: all requests processed!\n");

    // Wait a bit for the client to finish reading before cleaning up
    std::this_thread::sleep_for(std::chrono::seconds(3));

    std::printf("Service: exiting\n");
    return 0;
}
