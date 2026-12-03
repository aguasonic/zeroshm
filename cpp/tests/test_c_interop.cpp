#include <cassert>
#include <cstring>
#include <iostream>
#include <string>

#include <zeroshm/array.h>
#include <zeroshm/detail/xxhash.h>
#include <zeroshm/error.h>
#include <zeroshm/memory.h>
#include <zeroshm/table.h>

using namespace zeroshm;

static void write_entries(Memory &mem, const std::string &shm_name) {
   std::cout << "C++ writer: Creating shared memory '" << shm_name << "'\n";

   // Create entries with long names
   std::string name_50(50, 'a');
   std::string name_100(100, 'b');
   std::string name_200(200, 'c');
   std::string name_254(254, 'd');

   // Write some data using Array structures (public API)
   // Array constructor handles allocation and table registration internally
   Array<char> arr50(mem, name_50, 100);
   std::memcpy(&arr50[0], "data50", 6);

   Array<char> arr100(mem, name_100, 200);
   std::memcpy(&arr100[0], "data100", 7);

   Array<char> arr200(mem, name_200, 300);
   std::memcpy(&arr200[0], "data200", 7);

   Array<char> arr254(mem, name_254, 400);
   std::memcpy(&arr254[0], "data254", 7);

   Array<char> arrShort(mem, "short_name", 500);
   std::memcpy(&arrShort[0], "data_short", 10);

   std::cout << "C++ writer: Added 5 entries (including long names up to 254 "
                "chars)\n";
   std::cout << "C++ writer: Entry count: " << mem.table_entry_count() << "\n";
}

static void read_entries(Memory &mem, const std::string &shm_name) {
   std::cout << "C++ reader: Opening shared memory '" << shm_name << "'\n";

   // Verify entries are found via hash-first lookup
   std::string name_50(50, 'a');
   std::string name_100(100, 'b');
   std::string name_200(200, 'c');
   std::string name_254(254, 'd');

   size_t off1 = 0, size1 = 0;
   if (!mem.find(name_50, off1, size1))
      throw std::runtime_error("Failed to find name_50");
   if (size1 != 108)   // Array header (8) + capacity (100)
      throw std::runtime_error("Wrong size for name_50");
   std::cout << "C++ reader: Found '" << name_50.substr(0, 10)
             << "...' (offset=" << off1 << ", size=" << size1 << ")\n";

   size_t off2 = 0, size2 = 0;
   if (!mem.find(name_100, off2, size2))
      throw std::runtime_error("Failed to find name_100");
   if (size2 != 208)   // Array header (8) + capacity (200)
      throw std::runtime_error("Wrong size for name_100");
   std::cout << "C++ reader: Found '" << name_100.substr(0, 10)
             << "...' (offset=" << off2 << ", size=" << size2 << ")\n";

   size_t off3 = 0, size3 = 0;
   if (!mem.find(name_200, off3, size3))
      throw std::runtime_error("Failed to find name_200");
   if (size3 != 308)   // Array header (8) + capacity (300)
      throw std::runtime_error("Wrong size for name_200");
   std::cout << "C++ reader: Found '" << name_200.substr(0, 10)
             << "...' (offset=" << off3 << ", size=" << size3 << ")\n";

   size_t off4 = 0, size4 = 0;
   if (!mem.find(name_254, off4, size4))
      throw std::runtime_error("Failed to find name_254");
   if (size4 != 408)   // Array header (8) + capacity (400)
      throw std::runtime_error("Wrong size for name_254");
   std::cout << "C++ reader: Found '" << name_254.substr(0, 10)
             << "...' (offset=" << off4 << ", size=" << size4 << ")\n";

   size_t off5 = 0, size5 = 0;
   if (!mem.find("short_name", off5, size5))
      throw std::runtime_error("Failed to find short_name");
   if (size5 != 508)   // Array header (8) + capacity (500)
      throw std::runtime_error("Wrong size for short_name");
   std::cout << "C++ reader: Found 'short_name' (offset=" << off5
             << ", size=" << size5 << ")\n";

   // Verify hash values match using public table introspection API
   auto views = mem.table_entry_views();
   for (size_t i = 0; i < views.size(); i++) {
      uint64_t expected_hash = XXH3_64bits_withSeed(
          views[i].name.data(), views[i].name.size(), XXHASH_SEED);
      if (views[i].hash != expected_hash)
         throw std::runtime_error("Hash mismatch for entry " +
                                  std::to_string(i));
   }
   std::cout << "C++ reader: All " << views.size()
             << " entries have correct hash values\n";

   std::cout << "C++ reader: Verified entry count: " << mem.table_entry_count()
             << "\n";
}

int main(int argc, char **argv) {
   if (argc < 3) {
      std::cerr << "Usage: " << argv[0] << " <write|read> <shm_name>\n";
      return 1;
   }

   std::string mode = argv[1];
   std::string shm_name = argv[2];

   // Ensure name starts with /
   if (!shm_name.empty() && shm_name[0] != '/') {
      shm_name = "/" + shm_name;
   }

   if (mode == "write") {
      // Clean up any existing segment before creating new one
      Memory::unlink(shm_name);
      Memory mem(shm_name, 1024 * 1024 * 4, 64);
      write_entries(mem, shm_name);
   } else if (mode == "read") {
      Memory mem(shm_name);
      read_entries(mem, shm_name);
   } else {
      std::cerr << "Unknown mode: " << mode << "\n";
      return 1;
   }

   return 0;
}
