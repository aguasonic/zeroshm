// Coordinator that demonstrates cross-process synchronization using ZeroSHM
// mutex and barrier primitives.
//
// Creates a shared memory segment containing a mutex, barrier (4 participants),
// and counter array (4 slots). Spawns 4 worker processes, waits for them to
// complete, then verifies the final counter values.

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
#include <zeroshm/barrier.h>
#include <zeroshm/memory.h>
#include <zeroshm/mutex.h>

static constexpr const char* SEGMENT_NAME = "/zeroshm_sync";
static constexpr int NUM_WORKERS = 4;
static constexpr int NUM_PHASES = 3;
static constexpr size_t MEMORY_SIZE = 64 * 1024;  // 64KB
static constexpr size_t MAX_ENTRIES = 64;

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
    return std::filesystem::current_path() / "coordinator";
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

    // Create mutex
    zeroshm::Mutex mtx(mem, "mutex");

    // Create barrier with NUM_WORKERS participants
    zeroshm::Barrier barrier(mem, "barrier", NUM_WORKERS);

    // Create counter array with NUM_WORKERS slots
    zeroshm::Array<int64_t> counters(mem, "counters", NUM_WORKERS);

    std::printf("Coordinator: created shared memory with mutex, barrier(%d), and counter array(%d)\n",
                NUM_WORKERS, NUM_WORKERS);

    // Find the worker binary path
    std::string worker_path = find_worker_path();
    if (worker_path.empty()) {
        std::fprintf(stderr, "Failed to find worker binary\n");
        return 1;
    }
    std::printf("Coordinator: worker binary at %s\n", worker_path.c_str());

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

    // Verify final counter values
    std::printf("\nFinal counter values:\n");
    bool test_passed = true;
    for (int i = 0; i < NUM_WORKERS; i++) {
        int64_t val = counters[i];
        std::printf("  counters[%d] = %ld (expected %d)\n", i, (long)val, NUM_PHASES);
        if (val != NUM_PHASES) {
            test_passed = false;
        }
    }

    // Clean up
    mem.unlink();

    if (test_passed) {
        std::printf("\nSync primitives test PASSED!\n");
    } else {
        std::printf("\nSync primitives test FAILED!\n");
        return 1;
    }

    return 0;
}
