// Producer that demonstrates ZeroSHM's Channel and Stream primitives in a
// log processing pipeline.
//
// Creates a shared memory segment containing:
//   - A buffered channel (capacity 16) for sending log entries
//   - Two streams (capacity 32 each) for fan-out to subscribers
//
// Sends 20 log entries with mixed severity levels (DEBUG, INFO, WARN,
// ERROR) to the channel, then sends a sentinel value (-1) to signal
// completion. The consumer reads from the channel and publishes to both
// streams; subscribers read from the streams.

#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <format>
#include <stdexcept>
#include <thread>
#include <vector>

#include <zeroshm/channel.h>
#include <zeroshm/memory.h>
#include <zeroshm/stream.h>

static constexpr const char *SEGMENT_NAME = "/zeroshm_codata";
static constexpr size_t MEMORY_SIZE = 256 * 1024;   // 256KB
static constexpr size_t MAX_ENTRIES = 128;

// Log levels
static constexpr int32_t LOG_DEBUG = 0;
static constexpr int32_t LOG_INFO = 1;
static constexpr int32_t LOG_WARN = 2;
static constexpr int32_t LOG_ERROR = 3;

// Sentinel value indicating end of stream
static constexpr int32_t LOG_SENTINEL = -1;

static constexpr size_t CHANNEL_CAPACITY = 16;
static constexpr size_t STREAM_CAPACITY = 32;
static constexpr int NUM_ENTRIES = 20;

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

int main() {
   // Create shared memory segment (use 0666 permissions so other processes can
   // access)
   zeroshm::Memory mem(SEGMENT_NAME, MEMORY_SIZE, MAX_ENTRIES, 0666);

   // Create buffered channel for log entries
   auto channel_result =
       zeroshm::Channel<int32_t>::create(mem, "log_channel", CHANNEL_CAPACITY);
   if (!channel_result) {
      throw std::runtime_error(
          std::format("Failed to create channel: {}",
                      zeroshm::error_message(channel_result.error())));
   }
   zeroshm::Channel<int32_t> channel = std::move(*channel_result);

   // Create two streams for fan-out to subscribers
   auto stream_a_result =
       zeroshm::Stream<int32_t>::create(mem, "stream_a", STREAM_CAPACITY);
   if (!stream_a_result) {
      throw std::runtime_error(
          std::format("Failed to create stream_a: {}",
                      zeroshm::error_message(stream_a_result.error())));
   }
   zeroshm::Stream<int32_t> stream_a = std::move(*stream_a_result);

   auto stream_b_result =
       zeroshm::Stream<int32_t>::create(mem, "stream_b", STREAM_CAPACITY);
   if (!stream_b_result) {
      throw std::runtime_error(
          std::format("Failed to create stream_b: {}",
                      zeroshm::error_message(stream_b_result.error())));
   }
   zeroshm::Stream<int32_t> stream_b = std::move(*stream_b_result);

   std::printf("Producer: created shared memory with channel(cap=%zu), "
               "stream_a(cap=%zu), stream_b(cap=%zu)\n",
               CHANNEL_CAPACITY, STREAM_CAPACITY, STREAM_CAPACITY);

   // Generate 20 log entries with mixed levels
   // Pattern: mostly INFO, some DEBUG, a few WARN, and 5 ERROR entries
   std::vector<int32_t> levels = {
       LOG_INFO,  LOG_DEBUG, LOG_INFO,  LOG_WARN,  LOG_ERROR,
       LOG_INFO,  LOG_INFO,  LOG_DEBUG, LOG_ERROR, LOG_INFO,
       LOG_WARN,  LOG_INFO,  LOG_ERROR, LOG_INFO,  LOG_INFO,
       LOG_DEBUG, LOG_ERROR, LOG_INFO,  LOG_WARN,  LOG_ERROR,
   };

   // Send all entries to the channel
   std::printf("Producer: sending log entries to channel...\n");
   for (size_t i = 0; i < levels.size(); i++) {
      if (!channel.send(levels[i])) {
         std::fprintf(stderr,
                      "Producer: failed to send entry %zu (channel closed?)\n",
                      i + 1);
         return 1;
      }
      std::printf("Producer: sent entry %2zu [%s]\n", i + 1,
                  log_level_name(levels[i]));
      std::this_thread::sleep_for(
          std::chrono::milliseconds(50));   // Simulate processing time
   }

   // Send sentinel to signal completion
   std::printf("Producer: sending completion sentinel...\n");
   if (!channel.send(LOG_SENTINEL)) {
      std::fprintf(stderr, "Producer: failed to send sentinel\n");
      return 1;
   }

   std::printf(
       "Producer: all %d entries + sentinel sent. Waiting for consumers...\n",
       NUM_ENTRIES);

   // Wait for consumers to finish processing before cleaning up
   std::this_thread::sleep_for(std::chrono::seconds(10));

   std::printf("Producer: exiting and cleaning up shared memory\n");
   // Memory is automatically unlinked when the Memory object goes out of scope
   return 0;
}
