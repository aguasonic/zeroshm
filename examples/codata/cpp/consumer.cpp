// Consumer that demonstrates ZeroSHM's Channel and Stream primitives in a
// log processing pipeline.
//
// Opens the shared memory segment created by the producer, reads log
// entries from the buffered channel, and publishes each entry to two
// separate streams (fan-out). This demonstrates how a single data source
// can be distributed to multiple subscribers.
//
// Upon receiving the sentinel value (-1) from the channel, the consumer
// forwards the sentinel to both streams to signal subscribers that no
// more data will arrive, then exits.

#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <format>
#include <stdexcept>
#include <thread>

#include <zeroshm/channel.h>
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
   // Wait for the producer to create the shared memory segment
   std::printf("Consumer: waiting for shared memory segment...\n");
   if (!wait_until_ready(SEGMENT_NAME, 50)) {
      std::fprintf(stderr, "Consumer: shared memory '%s' not available\n",
                   SEGMENT_NAME);
      return 1;
   }

   // Open shared memory segment (read-write, required for channel/stream
   // operations)
   zeroshm::Memory mem(SEGMENT_NAME, 0, MAX_ENTRIES);

   // Open the channel
   auto channel_result = zeroshm::Channel<int32_t>::open(mem, "log_channel");
   if (!channel_result) {
      throw std::runtime_error(
          std::format("Failed to open channel: {}",
                      zeroshm::error_message(channel_result.error())));
   }
   zeroshm::Channel<int32_t> channel = std::move(*channel_result);

   // Open both streams
   auto stream_a_result = zeroshm::Stream<int32_t>::open(mem, "stream_a");
   if (!stream_a_result) {
      throw std::runtime_error(
          std::format("Failed to open stream_a: {}",
                      zeroshm::error_message(stream_a_result.error())));
   }
   zeroshm::Stream<int32_t> stream_a = std::move(*stream_a_result);

   auto stream_b_result = zeroshm::Stream<int32_t>::open(mem, "stream_b");
   if (!stream_b_result) {
      throw std::runtime_error(
          std::format("Failed to open stream_b: {}",
                      zeroshm::error_message(stream_b_result.error())));
   }
   zeroshm::Stream<int32_t> stream_b = std::move(*stream_b_result);

   std::printf("Consumer: connected to channel and streams\n");

   // Read from channel and fan out to both streams
   int count = 0;
   while (true) {
      // Use recv_timeout to avoid infinite blocking
      auto result = channel.recv_timeout(std::chrono::seconds(5));
      if (!result) {
         // Channel closed or timed out
         std::printf("Consumer: channel closed or timeout, exiting\n");
         break;
      }

      int32_t level = *result;

      if (level == LOG_SENTINEL) {
         std::printf("Consumer: received sentinel from channel\n");
         // Forward sentinel to both streams
         if (!stream_a.emit(LOG_SENTINEL)) {
            std::fprintf(stderr,
                         "Consumer: failed to emit sentinel to stream_a\n");
         }
         if (!stream_b.emit(LOG_SENTINEL)) {
            std::fprintf(stderr,
                         "Consumer: failed to emit sentinel to stream_b\n");
         }
         std::printf("Consumer: sent sentinel to both streams\n");
         break;
      }

      // Emit to both streams (fan-out)
      if (!stream_a.emit(level)) {
         std::fprintf(stderr,
                      "Consumer: failed to emit to stream_a (buffer full?)\n");
      }
      if (!stream_b.emit(level)) {
         std::fprintf(stderr,
                      "Consumer: failed to emit to stream_b (buffer full?)\n");
      }

      count++;
      std::printf("Consumer: published entry %2d [%s] to both streams\n", count,
                  log_level_name(level));
   }

   std::printf("Consumer: processed %d entries, exiting\n", count);
   return 0;
}
