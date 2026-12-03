// Gauge consumer opens the shared memory segment created by the producer and
// uses Latest::wait_for_change() to block (zero CPU) until the producer signals
// a new value. It prints each gauge reading as it arrives.
#include <chrono>
#include <iostream>
#include <thread>
#include <tuple>

#include <zeroshm/error.h>
#include <zeroshm/latest.h>
#include <zeroshm/memory.h>

int main() {
   std::cout << "=== ZeroSHM Latest: Gauge Consumer ===" << std::endl;

   const std::string shmName = "/zeroshm_latest";
   const std::string latestName = "gauge";
   const int numReads = 10;
   const std::chrono::milliseconds waitTimeout(5000);

   // Open the existing shared memory segment
   // Retry in case the producer hasn't created it yet
   std::cout << "Waiting for producer to create shared memory..."
             << std::endl;
   zeroshm::Memory mem(shmName);
   std::cout << "Opened shared memory." << std::endl;

   // Open the Latest<double> created by the producer
   auto gaugeResult = zeroshm::Latest<double>::open(mem, latestName);
   if (!gaugeResult) {
      std::cerr << "Failed to open Latest: "
                << zeroshm::error_message(gaugeResult.error()) << std::endl;
      return 1;
   }
   zeroshm::Latest<double> gauge = *gaugeResult;
   std::cout << "Opened Latest '" << latestName << "' (current version: "
             << gauge.version() << ")" << std::endl;

   // Read the initial value and version
   auto [initialValue, lastVersion] = gauge.get();
   std::cout << "Initial gauge value: " << initialValue << " (version "
             << lastVersion << ")" << std::endl;
   std::cout << "Waiting for gauge updates (blocking with zero CPU)..."
             << std::endl;

   // Wait for numReads changes from the producer
   int count = 0;
   while (count < numReads) {
      // wait_for_change blocks (via pthread_cond_timedwait) until the version
      // advances beyond last_version, or the timeout expires. This is true
      // OS-level blocking -- the thread is suspended and uses ~0% CPU.
      auto start = std::chrono::steady_clock::now();
      auto [value, version, changed] =
          gauge.wait_for_change(lastVersion, waitTimeout);

      if (changed) {
         auto elapsed = std::chrono::steady_clock::now() - start;
         std::cout << "  [read " << count + 1 << "] gauge = " << value
                   << " (version " << version << ") after "
                   << std::chrono::duration_cast<std::chrono::milliseconds>(
                          elapsed)
                          .count()
                   << "ms" << std::endl;
         lastVersion = version;
         count++;
      } else {
         // Timeout with no new value -- the producer may have finished
         std::cout << "  Timeout waiting for update " << count + 1
                   << " (last version: " << lastVersion << ")" << std::endl;
         break;
      }
   }

   std::cout << "Consumer received " << count << " updates. Done."
             << std::endl;

   return 0;
}
