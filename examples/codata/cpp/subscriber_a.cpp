// Subscriber A in the log processing pipeline.
//
// Subscribes to stream_a and filters for ERROR-level entries.
// Demonstrates the pub-sub pattern where a subscriber applies a
// transformation (filtering) to the data it receives from a stream.
//
// Reads from the stream until it receives the sentinel value (-1),
// then reports how many ERROR entries it observed.

#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <format>
#include <stdexcept>
#include <thread>

#include <zeroshm/memory.h>
#include <zeroshm/stream.h>

static constexpr const char *SEGMENT_NAME = "/zeroshm_codata";
static constexpr size_t MAX_ENTRIES = 128;

// Log levels
static constexpr int32_t LOG_DEBUG = 0;
static constexpr int32_t LOG_INFO = 1;
static constexpr int32_t LOG_WARN = 2;
static constexpr int32_t LOG_ERROR = 3;

// Sentinel value indicating end of stream
static constexpr int32_t LOG_SENTINEL = -1;

/// Returns a human-readable name for a log level.
static const char *log_level_name(int32_t level) {
   switch (level) {
   case LOG_DEBUG:
      return "DEBUG";
   case LOG_INFO:
      return "INFO";
   case LOG_WARN:
      return "WARN";
   case LOG_ERROR:
      return "ERROR";
   case LOG_SENTINEL:
      return "SENTINEL";
   default:
      return "UNKNOWN";
   }
}

/// Waits for the shared memory segment to become available.
static bool wait_until_ready(const char *name, int max_retries) {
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
   std::printf("Subscriber A: waiting for shared memory segment...\n");
   if (!wait_until_ready(SEGMENT_NAME, 100)) {
      std::fprintf(stderr, "Subscriber A: shared memory '%s' not available\n",
                   SEGMENT_NAME);
      return 1;
   }

   // Open shared memory segment
   zeroshm::Memory mem(SEGMENT_NAME, 0, MAX_ENTRIES);

   // Open stream_a
   auto stream_result = zeroshm::Stream<int32_t>::open(mem, "stream_a");
   if (!stream_result) {
      throw std::runtime_error(
          std::format("Failed to open stream_a: {}",
                      zeroshm::error_message(stream_result.error())));
   }
   zeroshm::Stream<int32_t> stream = std::move(*stream_result);

   std::printf(
       "Subscriber A: subscribed to stream_a, filtering for ERROR entries\n");

   int error_count = 0;
   int total_received = 0;

   // Read from the stream until sentinel or timeout
   auto start_time = std::chrono::steady_clock::now();
   auto timeout = std::chrono::seconds(30);

   while (true) {
      // Check timeout to prevent hanging forever
      auto elapsed = std::chrono::steady_clock::now() - start_time;
      if (elapsed > timeout) {
         std::printf("Subscriber A: timeout reached, stopping\n");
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
         std::printf("Subscriber A: received sentinel, stopping\n");
         break;
      }

      total_received++;

      // Filter for ERROR entries only
      if (level == LOG_ERROR) {
         error_count++;
         std::printf("Subscriber A: ERROR entry %d: [%s]\n", error_count,
                     log_level_name(level));
      }
   }

   std::printf("Subscriber A: received %d total entries, %d were ERROR\n",
               total_received, error_count);

   // Verification: we expect exactly 5 ERROR entries out of 20
   if (error_count == 5) {
      std::printf("Subscriber A: ERROR filter test PASSED!\n");
      return 0;
   } else {
      std::fprintf(
          stderr,
          "Subscriber A: ERROR filter test FAILED! Expected 5 errors, got %d\n",
          error_count);
      return 1;
   }
}
