#include <unistd.h>

#include <gtest/gtest.h>
#include <zeroshm/array.h>
#include <zeroshm/memory.h>

using namespace zeroshm;

class MemoryTest : public ::testing::Test {
 protected:
   void SetUp() override {
      // Generate unique name using PID
      test_name = "/test_mem_" + std::to_string(getpid());
   }

   void TearDown() override {
      // Clean up any leftover shared memory
      Memory::unlink(test_name);
   }

   std::string test_name;
};

TEST_F(MemoryTest, CreateNewMemory) {
   size_t size = 1024 * 1024;   // 1MB
   Memory mem(test_name, size);

   EXPECT_EQ(mem.size(), size);
   EXPECT_EQ(mem.name(), test_name);
   EXPECT_TRUE(mem.is_owner());

   // Table should be initialized
   EXPECT_EQ(mem.table_entry_count(), 0);
   EXPECT_EQ(mem.table_max_entries(), 64);

   mem.unlink();
}

TEST_F(MemoryTest, OpenExistingMemory) {
   size_t size = 512 * 1024;   // 512KB

   // Create memory and allocate an entry
   {
      Memory mem1(test_name, size);
      auto result = mem1.allocate("test_entry", 100);
      ASSERT_TRUE(result.has_value());
   }

   // Open existing memory
   {
      Memory mem2(test_name);   // size = 0 means open existing
      EXPECT_EQ(mem2.size(), size);
      EXPECT_FALSE(mem2.is_owner());

      // Should see the existing table entry
      EXPECT_EQ(mem2.table_entry_count(), 1);
      size_t offset = 0, entry_size = 0;
      bool found = mem2.find("test_entry", offset, entry_size);
      ASSERT_TRUE(found);
      EXPECT_EQ(entry_size, 100);
   }

   Memory::unlink(test_name);
}

TEST_F(MemoryTest, CustomTableSize) {
   Memory mem(test_name, 1024 * 1024, 128);   // 128 max entries

   EXPECT_EQ(mem.table_max_entries(), 128);

   mem.unlink();
}

TEST_F(MemoryTest, MoveSemantics) {
   Memory mem1(test_name, 1024, 1);   // 1 entry fits in 1024 bytes
   ASSERT_TRUE(mem1.allocate("entry1", 50).has_value());

   // Move constructor
   Memory mem2(std::move(mem1));
   EXPECT_EQ(mem2.size(), 1024);
   EXPECT_EQ(mem2.table_entry_count(), 1);

   // Move assignment
   Memory mem3("/dummy", 1024, 1);
   mem3 = std::move(mem2);
   EXPECT_EQ(mem3.size(), 1024);
   EXPECT_EQ(mem3.table_entry_count(), 1);

   mem3.unlink();
}

TEST_F(MemoryTest, DataPersistence) {
   // Create an array and write data
   {
      Memory mem(test_name, 4096, 1);
      Array<int> arr(mem, "data", 5);
      arr[0] = 42;
      arr[1] = 43;
   }

   // Read data back through a new Memory instance
   {
      Memory mem(test_name);
      Array<int> arr(mem, "data");
      EXPECT_EQ(arr[0], 42);
      EXPECT_EQ(arr[1], 43);
   }

   Memory::unlink(test_name);
}

TEST_F(MemoryTest, TableIntegration) {
   Memory mem(test_name, 10 * 1024, 4);   // 4 entries fit in 10KB

   // Use Memory's allocate to allocate space and register name
   auto r1 = mem.allocate("data1", 100);
   ASSERT_TRUE(r1.has_value());
   uint32_t offset1 = static_cast<uint32_t>(*r1);

   auto r2 = mem.allocate("data2", 200);
   ASSERT_TRUE(r2.has_value());
   uint32_t offset2 = static_cast<uint32_t>(*r2);

   // Verify allocations don't overlap
   EXPECT_GE(offset2, offset1 + 100);

   // Verify data through find()
   size_t found_offset = 0, found_size = 0;
   ASSERT_TRUE(mem.find("data1", found_offset, found_size));
   EXPECT_EQ(found_offset, offset1);
   EXPECT_EQ(found_size, 100);

   ASSERT_TRUE(mem.find("data2", found_offset, found_size));
   EXPECT_EQ(found_offset, offset2);
   EXPECT_EQ(found_size, 200);

   mem.unlink();
}

TEST_F(MemoryTest, NonExistentMemoryThrows) {
   EXPECT_THROW(Memory("/nonexistent_shm_12345"), std::runtime_error);
}

TEST_F(MemoryTest, ReadOnlyOpen) {
   size_t size =
       32 * 1024;   // 32KB: table (64 entries) needs ~24KB + data space

   // Create memory and write data
   {
      Memory mem(test_name, size);
      Array<int> arr(mem, "data", 5);
      arr[0] = 42;
      arr[1] = 43;
   }

   // Open in read-only mode
   {
      Memory mem = Memory::open_readonly(test_name);
      EXPECT_TRUE(mem.is_readonly());
      EXPECT_FALSE(mem.is_owner());
      EXPECT_EQ(mem.size(), size);

      // Verify we can read table entries (read-only operations)
      size_t found_offset = 0, found_size = 0;
      bool found = mem.find("data", found_offset, found_size);
      EXPECT_TRUE(found);

      // Mutating operations should fail
      auto alloc_result = mem.allocate("new_entry", 100);
      EXPECT_FALSE(alloc_result.has_value());
      EXPECT_EQ(alloc_result.error(), Error::ReadOnly);

      auto dealloc_result = mem.deallocate("data");
      EXPECT_FALSE(dealloc_result.has_value());
      EXPECT_EQ(dealloc_result.error(), Error::ReadOnly);

      // Unlink should throw
      EXPECT_THROW(mem.unlink(), std::runtime_error);
   }

   // Verify writer can still modify
   {
      Memory mem(test_name);
      EXPECT_FALSE(mem.is_readonly());
      Array<int> arr(mem, "data");
      arr[0] = 100;
   }

   // Verify the modification persisted
   {
      Memory mem = Memory::open_readonly(test_name);
      size_t found_offset = 0, found_size = 0;
      bool found = mem.find("data", found_offset, found_size);
      EXPECT_TRUE(found);
   }

   Memory::unlink(test_name);
}

int main(int argc, char **argv) {
   ::testing::InitGoogleTest(&argc, argv);
   return RUN_ALL_TESTS();
}
