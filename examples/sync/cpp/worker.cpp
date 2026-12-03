// Worker that demonstrates cross-process synchronization using ZeroSHM
// mutex and barrier primitives.
//
// Opens the shared memory segment created by the coordinator and performs
// 3 phases of work: lock mutex, increment counter, unlock mutex, wait at
// barrier. The worker ID is passed as the first command-line argument.

#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <string>

#include <zeroshm/array.h>
#include <zeroshm/barrier.h>
#include <zeroshm/memory.h>
#include <zeroshm/mutex.h>

static constexpr const char* SEGMENT_NAME = "/zeroshm_sync";
static constexpr int NUM_PHASES = 3;
static constexpr size_t MAX_ENTRIES = 64;

int main(int argc, char* argv[]) {
    if (argc < 2) {
        std::fprintf(stderr, "Usage: worker <worker_id>\n");
        return 1;
    }

    int worker_id = std::atoi(argv[1]);

    // Open shared memory segment (read-write, required for mutex and barrier)
    zeroshm::Memory mem(SEGMENT_NAME, 0, MAX_ENTRIES);

    // Open mutex
    zeroshm::Mutex mtx(mem, "mutex");

    // Open barrier
    zeroshm::Barrier barrier(mem, "barrier");

    // Open counter array
    zeroshm::Array<int64_t> counters(mem, "counters");

    std::printf("Worker %d: started\n", worker_id);

    // Perform 3 phases
    for (int phase = 0; phase < NUM_PHASES; phase++) {
        // Acquire mutex before writing to counter
        mtx.lock();

        // Increment counter under mutex protection
        counters[worker_id] += 1;

        // Release mutex
        mtx.unlock();

        // Wait at barrier - all workers must complete this phase
        barrier.wait();

        std::printf("Worker %d: completed phase %d\n", worker_id, phase);
    }

    std::printf("Worker %d: finished all phases\n", worker_id);
    return 0;
}
