// Demonstrates ZeroSHM's Map and Set primitives in a session manager scenario.
//
// Producer mode:
//   - Creates a shared memory segment with a Map (sessions), Set (banned),
//     and Array (session IDs for iteration)
//   - Inserts 10 sessions (IDs 1-10) with activity timestamps
//   - Adds 3 sessions (IDs 2, 5, 8) to the banned set
//
// Consumer mode:
//   - Opens the shared memory segment
//   - Iterates over session IDs from the array
//   - Checks each session in the map and verifies it's not banned
//   - Prints only allowed (non-banned) sessions
//
// Usage:
//   ./session_manager producer  (creates and populates the segment)
//   ./session_manager consumer  (reads and filters sessions)

#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <format>
#include <stdexcept>
#include <thread>
#include <vector>

#include <zeroshm/array.h>
#include <zeroshm/map.h>
#include <zeroshm/memory.h>
#include <zeroshm/set.h>

static constexpr const char *SEGMENT_NAME = "/zeroshm_collections";
static constexpr size_t MEMORY_SIZE = 1024 * 1024;   // 1MB
static constexpr size_t MAX_ENTRIES = 128;
static constexpr const char *MAP_NAME = "sessions";
static constexpr size_t MAP_CAPACITY = 64;
static constexpr const char *SET_NAME = "banned";
static constexpr size_t SET_CAPACITY = 32;
static constexpr const char *ARRAY_NAME = "session_ids";
static constexpr size_t ARRAY_CAPACITY = 16;
static constexpr int NUM_SESSIONS = 10;

// Session data: (session_id, last_activity)
static std::vector<std::pair<int64_t, int64_t>> sessions() {
   return {
       {1, 1000}, {2, 2000}, {3, 3000}, {4, 4000}, {5, 5000},
       {6, 6000}, {7, 7000}, {8, 8000}, {9, 9000}, {10, 10000},
   };
}

// Banned session IDs: 2, 5, 8
static std::vector<int64_t> banned_ids() {
   return {2, 5, 8};
}

// Forward declarations
static int run_producer();
static int run_consumer();

int main(int argc, char *argv[]) {
   if (argc < 2) {
      std::fprintf(stderr, "Usage: %s <producer|consumer>\n", argv[0]);
      return 1;
   }

   std::string mode = argv[1];
   if (mode == "producer") {
      return run_producer();
   } else if (mode == "consumer") {
      return run_consumer();
   } else {
      std::fprintf(stderr, "Unknown mode: %s (use 'producer' or 'consumer')\n",
                   mode.c_str());
      return 1;
   }
}

int run_producer() {
   std::printf("=== ZeroSHM Collections: C++ Producer ===\n");

   // Create shared memory segment (use 0666 permissions so other processes can
   // access)
   zeroshm::Memory mem(SEGMENT_NAME, MEMORY_SIZE, MAX_ENTRIES, 0666);

   // Create Map for sessions: session_id -> last_activity
   auto map_result =
       zeroshm::Map<int64_t, int64_t>::create(mem, MAP_NAME, MAP_CAPACITY);
   if (!map_result) {
      throw std::runtime_error(
          std::format("Failed to create sessions map: {}",
                      zeroshm::error_message(map_result.error())));
   }
   zeroshm::Map<int64_t, int64_t> sessions_map = std::move(*map_result);

   // Create Set for banned sessions
   auto set_result = zeroshm::Set<int64_t>::create(mem, SET_NAME, SET_CAPACITY);
   if (!set_result) {
      throw std::runtime_error(
          std::format("Failed to create banned set: {}",
                      zeroshm::error_message(set_result.error())));
   }
   zeroshm::Set<int64_t> banned_set = std::move(*set_result);

   // Create Array for session IDs (used for iteration)
   zeroshm::Array<int64_t> session_ids(mem, ARRAY_NAME, ARRAY_CAPACITY);

   std::printf("Producer: created Map (sessions), Set (banned), and Array "
               "(session_ids)\n");

   // Insert sessions into the map
   std::printf("Producer: inserting %d sessions into the map...\n",
               NUM_SESSIONS);
   int i = 0;
   for (const auto &[id, activity] : sessions()) {
      auto insert_result = sessions_map.insert(id, activity);
      if (!insert_result) {
         throw std::runtime_error(
             std::format("Failed to insert session {}: {}", id,
                         zeroshm::error_message(insert_result.error())));
      }
      // Also store the session ID in the array for iteration
      session_ids.at(i) = id;
      std::printf("Producer: inserted session %ld (activity=%ld)\n", (long)id,
                  (long)activity);
      i++;
   }

   // Add banned sessions to the set
   std::printf("Producer: adding banned sessions to the set...\n");
   for (int64_t id : banned_ids()) {
      auto insert_result = banned_set.insert(id);
      if (!insert_result) {
         throw std::runtime_error(
             std::format("Failed to insert banned session {}: {}", id,
                         zeroshm::error_message(insert_result.error())));
      }
      std::printf("Producer: banned session %ld\n", (long)id);
   }

   std::printf("Producer: map size=%zu, banned set size=%zu\n",
               sessions_map.size(), banned_set.size());
   std::printf("Producer: done. Run consumer to read and filter sessions.\n");

   // Wait a bit for the consumer to start
   std::this_thread::sleep_for(std::chrono::seconds(3));

   std::printf("Producer: exiting and cleaning up shared memory\n");
   // Memory is automatically unlinked when the Memory object goes out of scope
   return 0;
}

int run_consumer() {
   std::printf("=== ZeroSHM Collections: C++ Consumer ===\n");

   // Wait for the producer to create the shared memory segment and structures
   // Retry every 100ms for up to 10 seconds
   std::optional<zeroshm::Memory> mem_opt = std::nullopt;
   std::optional<zeroshm::Map<int64_t, int64_t>> sessions_map = std::nullopt;
   std::optional<zeroshm::Set<int64_t>> banned_set = std::nullopt;
   std::optional<zeroshm::Array<int64_t>> session_ids = std::nullopt;
   bool success = false;

   for (int attempt = 0; attempt < 100; attempt++) {
      // Try to open shared memory segment (size=0 means open existing)
      try {
         zeroshm::Memory mem_tmp(SEGMENT_NAME, 0, MAX_ENTRIES);
         mem_opt.reset();
         mem_opt.emplace(std::move(mem_tmp));
      } catch (const std::exception &) {
         mem_opt.reset();
         std::this_thread::sleep_for(std::chrono::milliseconds(100));
         continue;
      }

      // Try to open sessions map
      auto map_result =
          zeroshm::Map<int64_t, int64_t>::open(*mem_opt, MAP_NAME);
      if (!map_result) {
         sessions_map.reset();
         std::this_thread::sleep_for(std::chrono::milliseconds(100));
         continue;
      }
      sessions_map.reset();
      sessions_map.emplace(std::move(*map_result));

      // Try to open banned set
      auto set_result = zeroshm::Set<int64_t>::open(*mem_opt, SET_NAME);
      if (!set_result) {
         banned_set.reset();
         std::this_thread::sleep_for(std::chrono::milliseconds(100));
         continue;
      }
      banned_set.reset();
      banned_set.emplace(std::move(*set_result));

      // Try to open session IDs array
      try {
         zeroshm::Array<int64_t> arr_tmp(*mem_opt, ARRAY_NAME, 0);
         session_ids.reset();
         session_ids.emplace(std::move(arr_tmp));
      } catch (const std::exception &) {
         session_ids.reset();
         std::this_thread::sleep_for(std::chrono::milliseconds(100));
         continue;
      }

      // All structures opened successfully
      success = true;
      break;
   }

   if (!success) {
      throw std::runtime_error(
          "Failed to open shared memory structures after 10 seconds");
   }

   std::printf("Consumer: opened Map (sessions), Set (banned), and Array "
               "(session_ids)\n");
   std::printf("Consumer: map size=%zu, banned set size=%zu\n",
               sessions_map->size(), banned_set->size());

   // Demonstrate Map operations
   std::printf("\nConsumer: map operations demo...\n");

   // Get a value
   auto get_result = sessions_map->find(1);
   if (get_result) {
      std::printf("Consumer: find(1) = %ld\n", (long)*get_result);
   }

   // Check contains
   std::printf("Consumer: contains(1) = %s\n",
               sessions_map->contains(1) ? "true" : "false");
   std::printf("Consumer: contains(99) = %s\n",
               sessions_map->contains(99) ? "true" : "false");

   // Demonstrate Set operations
   std::printf("\nConsumer: set operations demo...\n");
   std::printf("Consumer: contains(2) [banned] = %s\n",
               banned_set->contains(2) ? "true" : "false");
   std::printf("Consumer: contains(1) [not banned] = %s\n",
               banned_set->contains(1) ? "true" : "false");

   // Iterate over sessions and print allowed ones
   // Note: C++ Map has no iteration method, so we use the session_ids array
   std::printf("\nConsumer: allowed sessions (not banned):\n");
   int allowed_count = 0;
   int banned_count = 0;

   size_t size = sessions_map->size();
   for (size_t i = 0; i < size; i++) {
      // Get session ID from array
      int64_t id = session_ids->at(i);

      // Check if session exists in map
      auto find_result = sessions_map->find(id);
      if (find_result) {
         int64_t activity = *find_result;
         // Check if banned
         if (banned_set->contains(id)) {
            std::printf("Consumer: session %ld (activity=%ld) — BANNED\n",
                        (long)id, (long)activity);
            banned_count++;
         } else {
            std::printf("Consumer: session %ld (activity=%ld) — ALLOWED\n",
                        (long)id, (long)activity);
            allowed_count++;
         }
      } else {
         std::printf("Consumer: session %ld not found in map\n", (long)id);
      }
   }

   std::printf("\nConsumer: summary: %d allowed, %d banned (total %d)\n",
               allowed_count, banned_count, allowed_count + banned_count);

   std::printf("Consumer: done!\n");
   return 0;
}
