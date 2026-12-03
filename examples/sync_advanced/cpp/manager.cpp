// Manager that demonstrates advanced cross-process synchronization using
// ZeroSHM primitives: semaphore, latch, once, event, and signal.
//
// Creates a shared memory segment containing:
//   - A semaphore (count=3) limiting concurrent "connections"
//   - A latch (count=5) that the manager waits on until all workers complete
//   - A once flag ensuring initialization happens exactly once
//   - An event (manual-reset) for shutdown signaling
//   - A signal for "work available" notification
//   - A task counter array (one slot per worker)
//   - A total tasks counter
//
// Spawns 5 worker processes, each performing 3 tasks. After all workers
// complete (latch reaches zero), the manager signals the shutdown event
// and verifies the results.

#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <filesystem>
#include <string>
#include <sys/wait.h>
#include <vector>

#ifdef __APPLE__
#include <mach-o/dyld.h>
#endif

#include <zeroshm/array.h>
#include <zeroshm/event.h>
#include <zeroshm/latch.h>
#include <zeroshm/memory.h>
#include <zeroshm/once.h>
#include <zeroshm/semaphore.h>
#include <zeroshm/signal.h>

static constexpr const char* SEGMENT_NAME = "/zeroshm_sync_advanced";
static constexpr int NUM_WORKERS = 5;
static constexpr int NUM_TASKS = 3;
static constexpr size_t MEMORY_SIZE = 64 * 1024;  // 64KB
static constexpr size_t MAX_ENTRIES = 64;
static constexpr int SEMAPHORE_CAP = 3;

// Get the current executable path
static std::filesystem::path get_exe_path() {
#ifdef __APPLE__
    char buf[1024];
    uint32_t size = sizeof(buf);
    if (_NSGetExecutablePath(buf, &size) == 0) {
        return std::filesystem::canonical(buf);
    }
#else
    std::error_code ec;
    auto path = std::filesystem::canonical("/proc/self/exe", ec);
    if (!ec) {
        return path;
    }
#endif
    // Fallback: current directory
    return std::filesystem::current_path() / "manager";
}

// Find the worker binary path
static std::string find_worker_path() {
    std::filesystem::path exe_dir = get_exe_path().parent_path();

    // Check same directory first
    std::filesystem::path worker_same_dir = exe_dir / "worker";
    if (std::filesystem::exists(worker_same_dir)) {
        return worker_same_dir.string();
    }

    // Check current working directory
    std::filesystem::path worker_cwd = std::filesystem::current_path() / "worker";
    if (std::filesystem::exists(worker_cwd)) {
        return worker_cwd.string();
    }

    return "";
}

int main() {
    // Create shared memory segment (use 0666 permissions so workers can access)
    zeroshm::Memory mem(SEGMENT_NAME, MEMORY_SIZE, MAX_ENTRIES, 0666);

    // Create semaphore (count=3) to limit concurrent connections
    zeroshm::Semaphore sem(mem, "semaphore", SEMAPHORE_CAP, SEMAPHORE_CAP);

    // Create latch (count=5) - manager waits until all 5 workers complete
    zeroshm::Latch latch(mem, "latch", NUM_WORKERS);

    // Create once flag for idempotent initialization
    zeroshm::Once once(mem, "once");

    // Create event (manual-reset) for shutdown signal
    zeroshm::Event event(mem, "event", zeroshm::EventMode::ManualReset);

    // Create signal for "work available" notification
    zeroshm::Signal<int32_t> work_signal(mem, "work_signal", 0);

    // Create task counter array (one slot per worker)
    zeroshm::Array<int64_t> task_counts(mem, "task_counts", NUM_WORKERS);

    // Create total tasks counter
    zeroshm::Array<int64_t> total_tasks(mem, "total_tasks", 1);

    std::printf(
        "Manager: created shared memory with semaphore(%d), latch(%d), once, event, signal, "
        "task_counts(%d), total_tasks\n",
        SEMAPHORE_CAP, NUM_WORKERS, NUM_WORKERS);

    // Signal work available (set signal to 1)
    work_signal.set(1);
    std::printf("Manager: signaled work available\n");

    // Find the worker binary path
    std::string worker_path = find_worker_path();
    if (worker_path.empty()) {
        std::fprintf(stderr, "Failed to find worker binary\n");
        return 1;
    }
    std::printf("Manager: worker binary at %s\n", worker_path.c_str());

    // Spawn worker processes using fork + exec
    std::vector<pid_t> children;
    for (int i = 0; i < NUM_WORKERS; i++) {
        pid_t pid = fork();
        if (pid == 0) {
            // Child process
            char id_str[16];
            snprintf(id_str, sizeof(id_str), "%d", i);

            const char* argv[] = {worker_path.c_str(), id_str, nullptr};
            execv(worker_path.c_str(), const_cast<char* const*>(argv));

            // If exec fails
            std::fprintf(stderr, "Worker %d: exec failed: %s\n", i, strerror(errno));
            _exit(1);
        } else if (pid > 0) {
            // Parent process
            children.push_back(pid);
        } else {
            std::fprintf(stderr, "Failed to fork worker %d: %s\n", i, strerror(errno));
            return 1;
        }
    }

    // Wait for all workers to complete
    bool all_success = true;
    for (pid_t pid : children) {
        int status;
        waitpid(pid, &status, 0);
        if (WIFEXITED(status) && WEXITSTATUS(status) == 0) {
            std::printf("Worker completed (pid=%d)\n", pid);
        } else {
            std::fprintf(stderr, "Worker failed (pid=%d, status=%d)\n", pid, status);
            all_success = false;
        }
    }

    if (!all_success) {
        std::fprintf(stderr, "Some workers failed\n");
        mem.unlink();
        return 1;
    }

    std::printf("All workers completed successfully\n");

    // Wait for latch to reach zero (should already be zero since workers completed)
    latch.wait();
    std::printf("Manager: latch reached zero, all workers finished their tasks\n");

    // Signal shutdown event
    event.signal();
    std::printf("Manager: signaled shutdown event\n");

    // Verify final task counts
    std::printf("\nTask counts per worker:\n");
    bool test_passed = true;
    int64_t total = 0;
    for (int i = 0; i < NUM_WORKERS; i++) {
        int64_t val = task_counts[i];
        std::printf("  worker[%d] = %ld (expected %d)\n", i, (long)val, NUM_TASKS);
        total += val;
        if (val != NUM_TASKS) {
            test_passed = false;
        }
    }

    int64_t total_val = total_tasks[0];
    std::printf("  total = %ld (expected %d)\n", (long)total_val, NUM_WORKERS * NUM_TASKS);
    if (total_val != NUM_WORKERS * NUM_TASKS) {
        test_passed = false;
    }

    // Clean up
    mem.unlink();

    if (test_passed) {
        std::printf("\nAdvanced sync primitives test PASSED!\n");
    } else {
        std::printf("\nAdvanced sync primitives test FAILED!\n");
        return 1;
    }

    return 0;
}
