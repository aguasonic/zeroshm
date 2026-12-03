// Subscriber B in the log processing pipeline.
//
// Subscribes to stream_b and counts all entries it receives.
// Demonstrates the pub-sub pattern where a subscriber performs an
// aggregation (counting) over the data it receives from a stream.
//
// Reads from the stream until it receives the sentinel value (-1),
// then reports the total count. Expects exactly 20 entries.

#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <format>
#include <map>
#include <stdexcept>
#include <thread>

#include <zeroshm/memory.h>
#include <zeroshm/stream.h>

static constexpr const char* SEGMENT_NAME = "/zeroshm_codata";
static constexpr size_t MAX_ENTRIES = 128;

// Log levels
static constexpr int32_t LOG_DEBUG = 0;
static constexpr int32_t LOG_INFO = 1;
static constexpr int32_t LOG_WARN = 2;
static constexpr int32_t LOG_ERROR = 3;

// Sentinel value indicating end of stream
static constexpr int32_t LOG_SENTINEL = -1;

static constexpr int EXPECTED_COUNT = 20;

/// Returns a human-readable name for a log level.
static const char* log_level_name(int32_t level) {
    switch (level) {
        case LOG_DEBUG: return "DEBUG";
        case LOG_INFO: return "INFO";
        case LOG_WARN: return "WARN";
        case LOG_ERROR: return "ERROR";
        case LOG_SENTINEL: return "SENTINEL";
        default: return "UNKNOWN";
    }
}

/// Waits for the shared memory segment to become available.
static bool wait_until_ready(const char* name, int max_retries) {
    for (int i = 0; i < max_retries; i++) {
        try {
            zeroshm::Memory test(name, 0, MAX_ENTRIES);
            return true;
        } catch (...) {
            std::this_thread::sleep_for(std::chrono::milliseconds(200));
        }
    }
    return false;
}

int main() {
    // Wait for the shared memory segment to become available
    std::printf("Subscriber B: waiting for shared memory segment...\n");
    if (!wait_until_ready(SEGMENT_NAME, 100)) {
        std::fprintf(stderr, "Subscriber B: shared memory '%s' not available\n", SEGMENT_NAME);
        return 1;
    }

    // Open shared memory segment
    zeroshm::Memory mem(SEGMENT_NAME, 0, MAX_ENTRIES);

    // Open stream_b
    auto stream_result = zeroshm::Stream<int32_t>::open(mem, "stream_b");
    if (!stream_result) {
        throw std::runtime_error(std::format("Failed to open stream_b: {}", zeroshm::error_message(stream_result.error())));
    }
    zeroshm::Stream<int32_t> stream = std::move(*stream_result);

    std::printf("Subscriber B: subscribed to stream_b, counting all entries\n");

    int count = 0;
    std::map<int32_t, int> level_counts;

    // Read from the stream until sentinel or timeout
    auto start_time = std::chrono::steady_clock::now();
    auto timeout = std::chrono::seconds(30);

    while (true) {
        // Check timeout to prevent hanging forever
        auto elapsed = std::chrono::steady_clock::now() - start_time;
        if (elapsed > timeout) {
            std::printf("Subscriber B: timeout reached, stopping\n");
            break;
        }

        auto result = stream.next();
        if (!result) {
            // No data available, wait and retry
            std::this_thread::sleep_for(std::chrono::milliseconds(100));
            continue;
        }

        int32_t level = *result;

        if (level == LOG_SENTINEL) {
            std::printf("Subscriber B: received sentinel, stopping\n");
            break;
        }

        count++;
        level_counts[level]++;
    }

    int debug = level_counts.count(LOG_DEBUG) ? level_counts[LOG_DEBUG] : 0;
    int info = level_counts.count(LOG_INFO) ? level_counts[LOG_INFO] : 0;
    int warn = level_counts.count(LOG_WARN) ? level_counts[LOG_WARN] : 0;
    int error = level_counts.count(LOG_ERROR) ? level_counts[LOG_ERROR] : 0;

    std::printf("Subscriber B: received %d total entries\n", count);
    std::printf("Subscriber B: breakdown: %d DEBUG, %d INFO, %d WARN, %d ERROR\n",
                debug, info, warn, error);

    // Verification: we expect exactly 20 entries
    if (count == EXPECTED_COUNT) {
        std::printf("Subscriber B: count test PASSED!\n");
        return 0;
    } else {
        std::fprintf(stderr, "Subscriber B: count test FAILED! Expected %d entries, got %d\n",
                     EXPECTED_COUNT, count);
        return 1;
    }
}
