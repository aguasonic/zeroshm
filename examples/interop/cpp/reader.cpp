// Reader opens a shared memory segment created by a Go producer, reads
// temperature readings from an array, and verifies the data. This demonstrates
// that C++ can read data produced by Go from the same shared memory segment.
#include <cmath>
#include <iostream>
#include <thread>

#include <zeroshm/array.h>
#include <zeroshm/memory.h>
#include <zeroshm/queue.h>

int main() {
   std::cout << "=== ZeroSHM Interop: C++ Reader ===" << std::endl;

   const std::string shmName = "/zeroshm_interop";
   const std::string arrayName = "temperatures";
   const std::string queueName = "events";

   // Wait for the Go producer to create the shared memory
   // Note: We use read-write mode (not read-only) because the queue's pop
   // operation needs to update the head pointer. The array is read-only in
   // practice (we only read from it), but the memory mapping must allow
   // writes for the queue to function.
   std::cout << "Waiting for Go producer to create shared memory..."
             << std::endl;
   zeroshm::Memory mem(shmName);
   std::cout << "Opened shared memory." << std::endl;

   // Open the temperature array (capacity=0 means open existing)
   zeroshm::Array<double> arr(mem, arrayName);
   std::cout << "Opened array '" << arrayName << "' with capacity "
             << arr.capacity() << "." << std::endl;

   // Open the event queue
   zeroshm::Queue<int64_t> q(mem, queueName);

   // Wait for the completion signal from the queue
   std::cout << "Waiting for completion signal..." << std::endl;
   for (;;) {
      auto popResult = q.pop();
      if (!popResult) {
         std::this_thread::sleep_for(std::chrono::milliseconds(50));
         continue;
      }

      int64_t ts = *popResult;
      if (ts == -1) {
         std::cout << "Received completion signal." << std::endl;
         break;
      }
   }

   // Read and print all temperature values from the array
   std::cout << "\nReading temperatures from array:" << std::endl;
   double sum = 0.0;
   for (size_t i = 0; i < arr.capacity(); i++) {
      double temp = arr[i];
      sum += temp;
      std::cout << "  arr[" << i << "] = " << temp << "C" << std::endl;
   }

   if (arr.capacity() > 0) {
      double avg = sum / static_cast<double>(arr.capacity());
      std::cout << "\nAverage temperature: " << avg << "C" << std::endl;
   }

   // Verify the data matches what the Go producer wrote
   std::cout << "\nVerifying data matches Go producer output:" << std::endl;
   bool allOk = true;
   for (size_t i = 0; i < arr.capacity(); i++) {
      double expected = 20.0 + static_cast<double>(i) * 0.5;
      double actual = arr[i];
      if (std::fabs(actual - expected) < 0.001) {
         std::cout << "  arr[" << i << "] = " << actual << " (expected "
                   << expected << ") [OK]" << std::endl;
      } else {
         std::cout << "  arr[" << i << "] = " << actual << " (expected "
                   << expected << ") [MISMATCH]" << std::endl;
         allOk = false;
      }
   }

   if (allOk) {
      std::cout << "\nCross-language interop test PASSED!" << std::endl;
   } else {
      std::cout << "\nCross-language interop test FAILED!" << std::endl;
      return 1;
   }

   std::cout << "C++ reader done." << std::endl;

   return 0;
}

