// format - CLI tool to format all source code in the ZeroSHM project
//
// Applies the following formatters:
//
//	clang-format  - C++ source files (.cpp, .h, .hpp, .cc), excluding vendor and generated code
//	rustfmt       - Rust source files (.rs) with --edition 2024 --style-edition 2024
//	gofmt         - Go source files (.go)
//
// Excludes:
//
//   - xxhash vendor code (xxhash.c, xxhash.h)
//   - Generated files (constants_generated.*)
//   - Build directories (build/, target/)
//
// Usage:
//
//	format [root-dir]
//
// If root-dir is not specified, the current working directory is used.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Files to exclude from formatting (xxhash vendor code).
var excludeFiles = map[string]bool{
	"xxhash.c": true,
	"xxhash.h": true,
}

// Prefix for generated files to exclude from formatting.
const generatedPrefix = "constants_generated"

// Directories to exclude from formatting.
var excludeDirs = map[string]bool{
	"build":  true,
	"target": true,
}

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}

	cppFiles := make([]string, 0)
	rustFiles := make([]string, 0)
	goFiles := make([]string, 0)

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		name := info.Name()

		// Skip excluded directories entirely (build/, target/).
		if info.IsDir() {
			if excludeDirs[name] {
				fmt.Printf("skip (dir): %s\n", path)
				return filepath.SkipDir
			}
			return nil
		}

		// Skip xxhash vendor files.
		if excludeFiles[name] {
			fmt.Printf("skip (vendor): %s\n", path)
			return nil
		}

		// Skip generated files.
		if strings.HasPrefix(name, generatedPrefix) {
			fmt.Printf("skip (generated): %s\n", path)
			return nil
		}

		ext := strings.ToLower(filepath.Ext(name))

		switch ext {
		case ".cpp", ".h", ".hpp", ".cc":
			cppFiles = append(cppFiles, path)
		case ".rs":
			rustFiles = append(rustFiles, path)
		case ".go":
			goFiles = append(goFiles, path)
		}

		return nil
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error walking directory: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Found %d C++ files, %d Rust files, %d Go files\n",
		len(cppFiles), len(rustFiles), len(goFiles))

	// Format C++ files with clang-format.
	if len(cppFiles) > 0 {
		if err := formatCPP(cppFiles); err != nil {
			fmt.Fprintf(os.Stderr, "Error formatting C++ files: %v\n", err)
			os.Exit(1)
		}
	}

	// Format Rust files with rustfmt.
	if len(rustFiles) > 0 {
		if err := formatRust(rustFiles); err != nil {
			fmt.Fprintf(os.Stderr, "Error formatting Rust files: %v\n", err)
			os.Exit(1)
		}
	}

	// Format Go files with gofmt.
	if len(goFiles) > 0 {
		if err := formatGo(goFiles); err != nil {
			fmt.Fprintf(os.Stderr, "Error formatting Go files: %v\n", err)
			os.Exit(1)
		}
	}

	fmt.Println("Formatting complete.")
}

func formatCPP(files []string) error {
	for _, f := range files {
		cmd := exec.Command("clang-format", "-i", f)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("clang-format failed on %s: %v", f, err)
		}
		fmt.Printf("format (cpp): %s\n", f)
	}
	return nil
}

func formatRust(files []string) error {
	for _, f := range files {
		cmd := exec.Command("rustfmt", "--edition", "2024", "--style-edition", "2024", f)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("rustfmt failed on %s: %v", f, err)
		}
		fmt.Printf("format (rust): %s\n", f)
	}
	return nil
}

func formatGo(files []string) error {
	for _, f := range files {
		cmd := exec.Command("gofmt", "-w", f)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("gofmt failed on %s: %v", f, err)
		}
		fmt.Printf("format (go): %s\n", f)
	}
	return nil
}
