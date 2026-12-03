// Mini job scheduler that demonstrates the composition of multiple ZeroSHM
// structures in a single program.
//
// The scheduler uses:
//   - Memory: shared memory segment containing all structures
//   - Queue: job submission queue (MPMC)
//   - Array: job results storage
//   - Mutex: protects the results array from concurrent writes
//   - Barrier: synchronizes workers at startup
//   - Channel: async completion notifications from workers
//   - Semaphore: limits concurrent job execution to 4
//   - Latest: broadcasts scheduler status (idle/processing/completed)
//
// Architecture:
//   Submitter --> Queue --> Workers (Semaphore-limited) --> Results Array
//                              |
//                              +--> Channel --> Main (verifies completion)
//                              +--> Barrier (startup sync)
//
// All inter-component communication uses ZeroSHM structures, demonstrating
// that they can compose into a coherent system even within a single process.

#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <format>
#include <stdexcept>
#include <string>
#include <thread>
#include <vector>

#include <zeroshm/array.h>
#include <zeroshm/barrier.h>
#include <zeroshm/channel.h>
#include <zeroshm/latest.h>
#include <zeroshm/memory.h>
#include <zeroshm/mutex.h>
#include <zeroshm/queue.h>
#include <zeroshm/semaphore.h>

static constexpr const char *SEGMENT_NAME = "/zeroshm_kitchen_sink";
static constexpr size_t MEMORY_SIZE = 256 * 1024;   // 256KB
static constexpr size_t MAX_ENTRIES = 128;
static constexpr int NUM_JOBS = 10;
static constexpr int NUM_WORKERS = 4;
static constexpr size_t QUEUE_CAPACITY = 16 + 4;   // 16 jobs + 4 sentinels
static constexpr size_t CHANNEL_CAP = 16;
static constexpr int SEMAPHORE_CAP = 4;

// Sentinel value indicating no more jobs
static constexpr int64_t JOB_SENTINEL = -1;

// Scheduler status values (for Latest)
static constexpr int32_t STATUS_IDLE = 0;
static constexpr int32_t STATUS_PROCESSING = 1;
static constexpr int32_t STATUS_COMPLETED = 2;

/// Returns a human-readable name for a scheduler status.
static const char *status_name(int32_t status) {
   switch (status) {
   case STATUS_IDLE:
      return "idle";
   case STATUS_PROCESSING:
      return "processing";
   case STATUS_COMPLETED:
      return "completed";
   default:
      return "unknown";
   }
}

/// Represents a job processing worker.
void worker(int worker_id, zeroshm::Memory &mem,
            const std::string &barrier_name, const std::string &queue_name,
            const std::string &results_name, const std::string &mutex_name,
            const std::string &semaphore_name,
            const std::string &channel_name) {

   // Open structures from shared memory
   zeroshm::Barrier barrier(mem, barrier_name);
   zeroshm::Queue<int64_t> job_queue(mem, queue_name);
   zeroshm::Array<int64_t> results(mem, results_name);
   zeroshm::Mutex result_mutex(mem, mutex_name);
   zeroshm::Semaphore semaphore(mem, semaphore_name);
   zeroshm::Channel<int64_t> done_channel(mem, channel_name, true);

   // Wait at barrier for startup synchronization
   barrier.wait();

   std::printf("Worker %d: started\n", worker_id);

   int jobs_processed = 0;
   while (true) {
      // Acquire semaphore (limits concurrent execution)
      semaphore.acquire();

      // Try to pop a job from the queue (non-blocking)
      auto job_result = job_queue.pop();
      if (!job_result) {
         if (job_result.error() == zeroshm::Error::QueueEmpty) {
            // Queue empty, wait briefly and retry (jobs may still be arriving)
            semaphore.release();
            std::this_thread::sleep_for(std::chrono::milliseconds(10));
            continue;
         }
         std::fprintf(
             stderr, "Worker %d: failed to pop from queue: %s\n", worker_id,
             std::string(zeroshm::error_message(job_result.error())).c_str());
         std::abort();
      }

      int64_t job_id = *job_result;

      if (job_id == JOB_SENTINEL) {
         // Release semaphore and exit
         semaphore.release();
         break;
      }

      // Process the job: result = jobID * 2
      int64_t result = job_id * 2;

      // Write result to array under mutex protection
      result_mutex.lock();
      results[job_id] = result;
      result_mutex.unlock();

      // Release semaphore
      semaphore.release();

      // Notify completion via channel
      if (!done_channel.send(job_id)) {
         std::fprintf(stderr,
                      "Worker %d: failed to send completion notification: "
                      "channel closed\n",
                      worker_id);
         std::abort();
      }

      jobs_processed++;
      std::printf("Worker %d: processed job %lld (result=%lld)\n", worker_id,
                  job_id, result);
   }

   std::printf("Worker %d: finished (processed %d jobs)\n", worker_id,
               jobs_processed);
}

int main() {
   std::printf("=== ZeroSHM Kitchen Sink: Mini Job Scheduler ===\n");

   // Clean up any existing segment from a previous run
   zeroshm::Memory::unlink(SEGMENT_NAME);

   // Create shared memory segment (use 0666 permissions so other processes can
   // access)
   zeroshm::Memory mem(SEGMENT_NAME, MEMORY_SIZE, MAX_ENTRIES, 0666);

   // Create Queue for job submissions (MPMC)
   auto job_queue_result =
       zeroshm::Queue<int64_t>::create(mem, "job_queue", QUEUE_CAPACITY);
   if (!job_queue_result) {
      throw std::runtime_error(
          std::format("Failed to create job queue: {}",
                      zeroshm::error_message(job_queue_result.error())));
   }
   zeroshm::Queue<int64_t> job_queue = std::move(*job_queue_result);

   // Create Array for job results
   zeroshm::Array<int64_t> results(mem, "results", NUM_JOBS);

   // Create Mutex to protect results array
   zeroshm::Mutex result_mutex(mem, "result_mutex");

   // Create Barrier for worker synchronization
   zeroshm::Barrier barrier(mem, "worker_barrier", NUM_WORKERS);

   // Create Channel for completion notifications
   auto channel_result =
       zeroshm::Channel<int64_t>::create(mem, "done_channel", CHANNEL_CAP);
   if (!channel_result) {
      throw std::runtime_error(
          std::format("Failed to create channel: {}",
                      zeroshm::error_message(channel_result.error())));
   }
   zeroshm::Channel<int64_t> done_channel = std::move(*channel_result);

   // Create Semaphore to limit concurrent execution
   zeroshm::Semaphore semaphore(mem, "job_semaphore", SEMAPHORE_CAP,
                                SEMAPHORE_CAP);

   // Create Latest for scheduler status broadcast
   zeroshm::Latest<int32_t> status(mem, "status", STATUS_IDLE);

   std::printf("Created shared memory with: Queue(%zu), Array(%d), Mutex, "
               "Barrier(%d), Channel(%zu), Semaphore(%d), Latest\n",
               QUEUE_CAPACITY, NUM_JOBS, NUM_WORKERS, CHANNEL_CAP,
               SEMAPHORE_CAP);

   // Set status to processing
   status.set(STATUS_PROCESSING);
   std::printf("Status: %s\n", status_name(STATUS_PROCESSING));

   // Spawn submitter thread
   std::thread submitter([&]() {
      std::printf("Submitter: submitting jobs...\n");
      for (int job_id = 0; job_id < NUM_JOBS; job_id++) {
         auto push_result = job_queue.push(job_id);
         if (!push_result) {
            std::fprintf(
                stderr, "Submitter: failed to push job %d: %s\n", job_id,
                std::string(zeroshm::error_message(push_result.error()))
                    .c_str());
            std::abort();
         }
         std::printf("Submitter: submitted job %d\n", job_id);
         std::this_thread::sleep_for(
             std::chrono::milliseconds(50));   // Simulate submission delay
      }

      // Push sentinel values to signal workers to exit (one per worker)
      for (int i = 0; i < NUM_WORKERS; i++) {
         auto push_result = job_queue.push(JOB_SENTINEL);
         if (!push_result) {
            std::fprintf(
                stderr, "Submitter: failed to push sentinel %d: %s\n", i,
                std::string(zeroshm::error_message(push_result.error()))
                    .c_str());
            std::abort();
         }
      }
      std::printf("Submitter: all jobs + sentinels submitted\n");
   });

   // Spawn worker threads
   std::vector<std::thread> worker_threads;
   for (int worker_id = 0; worker_id < NUM_WORKERS; worker_id++) {
      worker_threads.emplace_back(
          worker, worker_id, std::ref(mem), "worker_barrier", "job_queue",
          "results", "result_mutex", "job_semaphore", "done_channel");
   }

   // Wait for all jobs to complete by receiving notifications from channel
   std::printf("Main: waiting for job completions...\n");
   int completed = 0;
   while (completed < NUM_JOBS) {
      if (auto job_id_opt = done_channel.recv()) {
         completed++;
         std::printf("Main: job %lld completed (total: %d/%d)\n", *job_id_opt,
                     completed, NUM_JOBS);
      } else {
         // Channel might be temporarily empty, wait briefly and retry
         std::this_thread::sleep_for(std::chrono::milliseconds(10));
      }
   }

   // Set status to completed
   status.set(STATUS_COMPLETED);
   std::printf("Status: %s\n", status_name(STATUS_COMPLETED));

   // Wait for all threads to finish
   submitter.join();
   for (auto &t : worker_threads) {
      t.join();
   }

   // Verify results
   std::printf("\nVerifying results:\n");
   bool all_correct = true;
   for (int i = 0; i < NUM_JOBS; i++) {
      int64_t result = results[i];
      int64_t expected = static_cast<int64_t>(i) * 2;
      const char *status_str = (result == expected) ? "OK" : "FAIL";
      if (result != expected) {
         all_correct = false;
      }
      std::printf("  results[%d] = %lld (expected %lld) [%s]\n", i, result,
                  expected, status_str);
   }

   // Memory is automatically unlinked when the Memory object goes out of scope

   if (all_correct) {
      std::printf("\nKitchen Sink test PASSED!\n");
   } else {
      std::printf("\nKitchen Sink test FAILED!\n");
      return 1;
   }

   return 0;
}
