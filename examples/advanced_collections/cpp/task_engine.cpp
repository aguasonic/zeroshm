// Task Engine Example (C++)
//
// Demonstrates the Pool, Stack, Ring, and Table structures in ZeroSHM.
//
// Scenario: A task execution engine that:
//   - Uses a Pool to allocate fixed-size task records (avoid fragmentation)
//   - Uses a Stack for backtracking search (push/pop task states)
//   - Uses a Ring as a circular buffer for recent results (overwrites oldest
//   when full)
//   - Uses Table APIs to enumerate all structures in the segment
//
// Usage:
//   ./task_engine        # Creates memory and structures, runs all demos
//   ./task_engine clean  # Just cleans up the shared memory segment

#include <zeroshm/memory.h>
#include <zeroshm/pool.h>
#include <zeroshm/ring.h>
#include <zeroshm/stack.h>

#include <cstdint>
#include <cstdlib>
#include <expected>
#include <iostream>
#include <string>
#include <vector>

using namespace zeroshm;

static constexpr std::string_view SEGMENT_NAME =
    "/zeroshm_advanced_collections";

void demo_pool(Memory &memory);
void demo_stack(Memory &memory);
void demo_ring(Memory &memory);
void demo_table(Memory &memory);

int main(int argc, char *argv[]) {
   // Handle clean argument
   if (argc > 1 && std::string_view(argv[1]) == "clean") {
      std::cout << "Cleaning up shared memory segment..." << std::endl;
      Memory::unlink(SEGMENT_NAME);
      std::cout << "Shared memory segment removed." << std::endl;
      return 0;
   }

   // Clean up any existing segment from a previous run
   Memory::unlink(SEGMENT_NAME);

   // Create a large enough memory segment for all structures
   constexpr size_t MEM_SIZE = 1 << 20;   // 1MB
   Memory memory(std::string(SEGMENT_NAME), MEM_SIZE, 32);
   // Clean up on exit (best-effort)
   memory.unlink();

   std::cout << "=== ZeroSHM Task Engine Example ===" << std::endl;
   std::cout << "Memory: " << SEGMENT_NAME << " (" << MEM_SIZE << " bytes)"
             << std::endl
             << std::endl;

   // Create the structures
   demo_pool(memory);
   demo_stack(memory);
   demo_ring(memory);
   demo_table(memory);

   std::cout << "\n=== All demos complete ===" << std::endl;
   return 0;
}

/// demoPool demonstrates the Pool structure: allocate, set, get, free, reuse.
void demo_pool(Memory &memory) {
   std::cout << "--- Pool Demo: Task Record Allocation ---" << std::endl;

   auto pool_result = Pool<int64_t>::create(memory, "task_pool", 5);
   if (!pool_result) {
      std::cerr << "Failed to create pool: "
                << error_message(pool_result.error()) << std::endl;
      return;
   }
   auto &pool = *pool_result;

   std::cout << "Pool created: capacity=" << pool.capacity()
             << ", available=" << pool.available() << std::endl;

   // Allocate all 5 slots, storing pointers
   std::vector<int64_t *> allocated;
   for (int i = 0; i < 5; i++) {
      auto alloc_result = pool.allocate();
      if (!alloc_result) {
         std::cout << "  Allocate #" << (i + 1)
                   << " failed: " << error_message(alloc_result.error())
                   << " (pool exhausted)" << std::endl;
         break;
      }
      int64_t *ptr = *alloc_result;
      allocated.push_back(ptr);
      // Write a task ID into the slot
      int64_t task_id = (i + 1) * 100;
      *ptr = task_id;
      std::cout << "  Allocated slot, wrote task ID " << task_id
                << ". Available: " << pool.available() << std::endl;
   }

   std::cout << "All allocated: allocated=" << pool.allocated()
             << ", available=" << pool.available() << std::endl;

   // Try to allocate one more - should fail (pool exhausted)
   if (auto result = pool.allocate(); !result) {
      std::cout << "  Attempt to over-allocate correctly failed: "
                << error_message(result.error()) << std::endl;
   }

   // Read back the values
   std::cout << "\nReading back all tasks:" << std::endl;
   for (size_t i = 0; i < allocated.size(); i++) {
      std::cout << "  Slot " << i << ": task ID " << *allocated[i] << std::endl;
   }

   // Free the first 2 pointers, then reallocate to demonstrate reuse
   std::cout << "\nFreeing slots 0 and 1:" << std::endl;
   for (size_t i = 0; i < 2 && i < allocated.size(); i++) {
      (void)pool.deallocate(allocated[i]);
      std::cout << "  Freed slot " << i << ". Available: " << pool.available()
                << std::endl;
   }
   allocated.erase(allocated.begin(),
                   allocated.begin() +
                       (allocated.size() >= 2 ? 2 : allocated.size()));

   std::cout << "Reallocating 2 slots (should reuse freed slots):" << std::endl;
   for (int i = 0; i < 2; i++) {
      auto result = pool.allocate();
      if (!result) {
         std::cerr << "Failed to reallocate: " << error_message(result.error())
                   << std::endl;
         break;
      }
      std::cout << "  Reallocated slot" << std::endl;
      allocated.push_back(*result);
   }
}

/// demoStack demonstrates the Stack structure: push/pop in LIFO order.
void demo_stack(Memory &memory) {
   std::cout << "\n--- Stack Demo: Backtracking Search ---" << std::endl;

   auto stack_result = Stack<int64_t>::create(memory, "search_stack", 10);
   if (!stack_result) {
      std::cerr << "Failed to create stack: "
                << error_message(stack_result.error()) << std::endl;
      return;
   }
   auto &stack = *stack_result;

   std::cout << "Stack created: capacity=" << stack.capacity() << std::endl;

   // Simulate a DFS: push states 1-5
   std::cout << "Pushing states 1-5 (DFS exploration):" << std::endl;
   for (int64_t i = 1; i <= 5; i++) {
      auto result = stack.push(i);
      if (!result) {
         std::cout << "  Push " << i
                   << " failed: " << error_message(result.error())
                   << " (stack full)" << std::endl;
         break;
      }
      std::cout << "  Pushed " << i << ". Size: " << stack.size() << std::endl;
   }

   // Simulate backtracking: pop states in LIFO order (5, 4, 3, 2, 1)
   std::cout << "\nPopping states (backtracking - LIFO order):" << std::endl;
   while (!stack.empty()) {
      auto result = stack.pop();
      if (!result) {
         std::cout << "  Pop failed: " << error_message(result.error())
                   << std::endl;
         break;
      }
      std::cout << "  Popped " << *result << ". Size: " << stack.size()
                << std::endl;
   }

   std::cout << "Stack empty: " << (stack.empty() ? "true" : "false")
             << std::endl;

   // Try popping from empty stack
   if (auto result = stack.pop(); !result) {
      std::cout << "Pop from empty stack correctly failed: "
                << error_message(result.error()) << std::endl;
   }
}

/// demoRing demonstrates the Ring structure: circular overwrite behavior.
void demo_ring(Memory &memory) {
   std::cout << "\n--- Ring Demo: Circular Buffer for Recent Results ---"
             << std::endl;

   auto ring_result =
       Ring<int64_t>::create(memory, "results_ring", 8 * sizeof(int64_t));
   if (!ring_result) {
      std::cerr << "Failed to create ring: "
                << error_message(ring_result.error()) << std::endl;
      return;
   }
   auto &ring = *ring_result;

   std::cout << "Ring created: capacity=" << ring.capacity() << " elements"
             << std::endl;

   // Write 12 items into an 8-capacity ring, reading oldest when full.
   // This demonstrates the circular buffer as a rolling window: after 12 writes
   // with eviction, the ring contains the most recent 8 items (5-12).
   std::cout
       << "Writing 12 items into capacity-8 ring (evicting oldest when full):"
       << std::endl;
   for (int64_t i = 1; i <= 12; i++) {
      // If ring is full, read the oldest item to make room
      if (ring.full()) {
         auto read_result = ring.read();
         if (!read_result) {
            std::cout << "  Read failed while making room" << std::endl;
            break;
         }
      }
      auto write_result = ring.write(i);
      if (!write_result) {
         std::cout << "  Write " << i
                   << " failed: " << error_message(write_result.error())
                   << std::endl;
         break;
      }
   }

   std::cout << "Ring size after 12 writes with eviction: " << ring.available()
             << std::endl;

   std::cout << "\nReading all available items from ring:" << std::endl;
   std::vector<int64_t> items;
   while (!ring.empty()) {
      auto result = ring.read();
      if (!result) {
         std::cout << "  Read failed: " << error_message(result.error())
                   << std::endl;
         break;
      }
      items.push_back(*result);
   }
   std::cout << "  Read " << items.size() << " items: [";
   for (size_t i = 0; i < items.size(); i++) {
      std::cout << items[i] << (i + 1 < items.size() ? " " : "");
   }
   std::cout << "]" << std::endl;

   // Verify: we should have read items 5-12 (the oldest 4 were evicted)
   if (items.size() == 8 && items[0] == 5 && items[7] == 12) {
      std::cout << "  \u2713 Rolling window verified: items 5-12 retained, 1-4 "
                   "evicted"
                << std::endl;
   } else {
      std::cout << "  Note: Ring contains unexpected values" << std::endl;
   }
}

/// demoTable demonstrates Table APIs: enumerate all structures in the segment.
void demo_table(Memory &memory) {
   std::cout << "\n--- Table Demo: Structure Enumeration ---" << std::endl;

   // Show header info
   auto header = memory.table_header_info();
   std::cout << "Table Header: entries=" << header.entry_count << "/"
             << header.max_entries << ", next_offset=" << header.next_offset
             << ", memory_size=" << header.memory_size << std::endl;

   // List all structures
   std::cout << "\nAll structures in the segment:" << std::endl;
   auto views = memory.table_entry_views();
   for (size_t i = 0; i < views.size(); i++) {
      std::cout << "  [" << i << "] name=" << views[i].name
                << ", offset=" << views[i].offset << ", size=" << views[i].size
                << ", hash=0x" << std::hex << views[i].hash << std::dec
                << std::endl;
   }

   std::cout << "\nTotal structures: " << memory.table_entry_count()
             << " (via table_entry_count())" << std::endl;

   // Look up a specific structure
   size_t offset, size;
   if (memory.find("task_pool", offset, size)) {
      std::cout << "\nLooked up 'task_pool': offset=" << offset
                << ", size=" << size << std::endl;
   } else {
      std::cout << "\n'task_pool' not found in table" << std::endl;
   }
}
