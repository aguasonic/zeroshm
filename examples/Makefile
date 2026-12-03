# ZeroSHM Examples - Makefile
# Builds all examples across Go, Rust, and C++
#
# Usage:
#   make all          - Build all examples
#   make go           - Build all Go examples
#   make rust         - Build all Rust examples
#   make cpp          - Build all C++ examples
#   make clean        - Clean all build artifacts
#   make help         - Show this help

.PHONY: all help go rust cpp clean

# Example categories (each may have go/, rust/, cpp/ subdirectories)
EXAMPLE_CATEGORIES := go interop sync sync_advanced codata codata_async collections advanced_collections kitchen_sink latest rust cpp

# --- Go Examples ---
# Top-level: go/ (no language subdirectory)
# Categories: interop/, sync/, etc. (have go/ subdirectories)
GO_EXAMPLES := go $(foreach cat,$(filter-out go rust cpp,$(EXAMPLE_CATEGORIES)),$(cat)/go)

# --- Rust Examples ---
# Top-level: rust/ (no language subdirectory)
# Categories: interop/, sync/, etc. (have rust/ subdirectories)
RUST_EXAMPLES := rust $(foreach cat,$(filter-out go rust cpp,$(EXAMPLE_CATEGORIES)),$(cat)/rust)

# --- C++ Examples ---
# Top-level: cpp/ (no language subdirectory)
# Categories: interop/, sync/, etc. (have cpp/ subdirectories)
CPP_EXAMPLES := cpp $(foreach cat,$(filter-out go rust cpp,$(EXAMPLE_CATEGORIES)),$(cat)/cpp)

# Default target
all: go rust cpp
	@echo "=== All Examples Built ==="

help:
	@echo "ZeroSHM Examples Makefile Targets:"
	@echo ""
	@echo "  all          - Build all examples (Go, Rust, C++)"
	@echo "  go           - Build all Go examples"
	@echo "  rust         - Build all Rust examples"
	@echo "  cpp          - Build all C++ examples"
	@echo "  clean        - Clean all build artifacts"

# Build all Go examples
go: $(GO_EXAMPLES:%=%.go-built)
	@echo "=== All Go Examples Built ==="

%.go-built:
	@echo "Building Go example: $*"
	cd $* && go build -o bin/ ./...
	@touch $@

# Build all Rust examples
rust: $(RUST_EXAMPLES:%=%.rust-built)
	@echo "=== All Rust Examples Built ==="

%.rust-built:
	@echo "Building Rust example: $*"
	cd $* && cargo build
	@touch $@

# Build all C++ examples
cpp: $(CPP_EXAMPLES:%=%.cpp-built)
	@echo "=== All C++ Examples Built ==="

%.cpp-built:
	@echo "Building C++ example: $*"
	cmake -B $*/build $* && cmake --build $*/build
	@touch $@

# Clean all build artifacts
clean:
	@echo "=== Cleaning all example build artifacts ==="
	# Clean Go build artifacts (binaries)
	find . -type f -perm -u+x ! -name '*.go' ! -name '*.mod' ! -name '*.sum' ! -name '*.sh' ! -name '*.py' ! -name '*.rs' -exec rm -f {} +
	# Clean C++ build directories
	find . -name build -type d -prune -exec rm -rf {} +
	# Clean Rust target directories
	find . -name target -type d -prune -exec rm -rf {} +
	# Clean stamp files
	find . \( -name '*.go-built' -o -name '*.rust-built' -o -name '*.cpp-built' \) -exec rm -f {} +
	@echo "=== Clean Complete ==="

