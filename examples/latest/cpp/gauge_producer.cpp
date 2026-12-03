// Gauge producer creates a shared memory segment with a Latest<double>
// structure (simulating a real-time gauge/sensor). It periodically updates
// the value and the built-in condition variable wakes any blocked consumers.
// This demonstrates zero-CPU-wait blocking reads via pthread condition
// variables.
#include <chrono>
#include <iostream>
#include <thread>

#include <zeroshm/error.h>
#include <zeroshm/latest.h>
#include <zeroshm/memory.h>

int main() {
   std::cout << "=== ZeroSHM Latest: Gauge Producer ===" << std::endl;

   const std::string shmName = "/zeroshm_latest";
   const std::string latestName = "gauge";
   const int numUpdates = 10;

   // Clean up any existing shared memory from a previous run
   zeroshm::Memory::unlink(shmName);

   // Create shared memory segment (1 MB, 32 table entries)
   zeroshm::Memory mem(shmName, 1 << 20, 32);

   // Create a Latest<double> with initial value 0.0 (version = 1)
   auto gaugeResult = zeroshm::Latest<double>::create(mem, latestName, 0.0);
   if (!gaugeResult) {
      std::cerr << "Failed to create Latest: "
                << zeroshm::error_message(gaugeResult.error()) << std::endl;
      return 1;
   }
   zeroshm::Latest<double> gauge = *gaugeResult;
   std::cout << "Created Latest '" << latestName
             << "' with initial value 0.0 (version " << gauge.version() << ")"
             << std::endl;

   // Wait a moment to let the consumer attach before starting updates
   std::cout << "Waiting 3 seconds for consumer to attach..." << std::endl;
   std::this_thread::sleep_for(std::chrono::seconds(3));

   // Update the gauge numUpdates times with 1-second intervals
   std::cout << "Starting " << numUpdates << " updates at 1-second intervals..."
             << std::endl;
   for (int i = 1; i <= numUpdates; i++) {
      double value = static_cast<double>(i) * 1.5;   // 1.5, 3.0, 4.5, ..., 15.0
      gauge.set(value);
      std::cout << "  Updated gauge to " << value << " (version "
                << gauge.version() << ")" << std::endl;
      std::this_thread::sleep_for(std::chrono::seconds(1));
   }

   // Keep the process alive so the consumer can read the final values
   std::cout << "Updates complete. Waiting for consumer to finish reading..."
             << std::endl;
   std::this_thread::sleep_for(std::chrono::seconds(5));

   // Destroy the Latest and clean up
   gauge.destroy();
   std::cout << "Producer done." << std::endl;

   return 0;
}
