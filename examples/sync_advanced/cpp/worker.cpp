// Worker that demonstrates advanced cross-process synchronization using
// ZeroSHM primitives: semaphore, latch, once, event, and signal.
//
// Opens the shared memory segment created by the manager and performs 3
// tasks: ensures initialization happens once, waits for work signal,
// performs tasks under semaphore protection, counts down the latch.
//
// The worker ID is passed as the first command-line argument.

#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <string>

#include <zeroshm/array.h>
#include <zeroshm/event.h>
#include <zeroshm/latch.h>
#include <zeroshm/memory.h>
#include <zeroshm/once.h>
#include <zeroshm/semaphore.h>
#include <zeroshm/signal.h>

static constexpr const char* SEGMENT_NAME = "/zeroshm_sync_advanced";
static constexpr int NUM_TASKS = 3;
static constexpr size_t MAX_ENTRIES = 64;

int main(int argc, char* argv[]) {
    if (argc < 2) {
        std::fprintf(stderr, "Usage: worker <worker_id>\n");
        return 1;
    }

    int worker_id = std::atoi(argv[1]);

    // Open shared memory segment (read-write, required for sync primitives)
    zeroshm::Memory mem(SEGMENT_NAME, 0, MAX_ENTRIES);

    // Open semaphore
    zeroshm::Semaphore sem(mem, "semaphore");

    // Open latch
    zeroshm::Latch latch(mem, "latch");

    // Open once flag
    zeroshm::Once once(mem, "once");

    // Open event (shutdown signal)
    zeroshm::Event event(mem, "event");

    // Open work signal
    zeroshm::Signal<int32_t> work_signal(mem, "work_signal", 0);

    // Open task counter array
    zeroshm::Array<int64_t> task_counts(mem, "task_counts");

    // Open total tasks counter
    zeroshm::Array<int64_t> total_tasks(mem, "total_tasks");

    std::printf("Worker %d: started\n", worker_id);

    // Demonstrate once: only one worker will execute the initialization
    once.call([worker_id]() {
        std::printf("Worker %d: performing one-time initialization\n", worker_id);
    });

    // Wait for work available signal (version change from 0)
    auto signal_result =
        work_signal.wait_for_change(0, std::chrono::seconds(30));
    if (!signal_result) {
        std::fprintf(stderr, "Worker %d: timeout waiting for work signal\n",
                     worker_id);
        return 1;
    }
    std::printf("Worker %d: work available (signal value=%d)\n", worker_id,
                work_signal.get());

    // Perform tasks
    for (int task = 0; task < NUM_TASKS; task++) {
        // Check shutdown event before each task
        if (event.is_signaled()) {
            std::printf("Worker %d: shutdown event signaled, stopping after %d tasks\n",
                         worker_id, task);
            break;
        }

        // Acquire semaphore (limits concurrent access to 3)
        sem.acquire();

        // Do work: increment task counters
        task_counts[worker_id] += 1;
        total_tasks[0] += 1;

        // Release semaphore
        sem.release();

        std::printf("Worker %d: completed task %d (semaphore count=%d)\n",
                     worker_id, task, sem.count());
    }

    // Count down latch to signal completion
    latch.count_down(1);

    std::printf("Worker %d: finished\n", worker_id);
    return 0;
}
