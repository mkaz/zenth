package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mkaz/zenth/pkg/format"
)

func handleFmt() {
	var checkMode bool
	var diffMode bool
	var stdoutMode bool
	var paths []string

	args := os.Args[2:]
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--check":
			checkMode = true
		case "--diff":
			diffMode = true
		case "--stdout":
			stdoutMode = true
		case "-h", "--help":
			printFmtUsage()
			return
		default:
			if len(arg) > 1 && arg[0] == '-' {
				fatal("unknown flag: %s", arg)
			}
			paths = append(paths, arg)
		}
	}

	// Default to current directory if no paths given (like `go fmt`)
	if len(paths) == 0 {
		paths = []string{"."}
	}

	// Handle stdin ("-")
	if len(paths) == 1 && paths[0] == "-" {
		raw, err := io.ReadAll(os.Stdin)
		if err != nil {
			fatal("cannot read stdin: %v", err)
		}
		orig := string(raw)
		formatted, err := format.Source("<stdin>", orig)
		if err != nil {
			fatal("%v", err)
		}
		if diffMode {
			if d := format.Diff("<stdin>", orig, formatted); d != "" {
				fmt.Print(d)
			}
		} else if !checkMode {
			fmt.Print(formatted)
		}
		if checkMode && orig != formatted {
			if !diffMode {
				fmt.Println("<stdin>")
			}
			os.Exit(1)
		}
		return
	}

	files, err := collectZenthFiles(paths)
	if err != nil {
		fatal("%v", err)
	}

	hasErrors := false
	needsFormat := false

	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			hasErrors = true
			continue
		}
		orig := string(raw)
		formatted, err := format.Source(file, orig)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %s: %v\n", file, err)
			hasErrors = true
			continue
		}

		changed := orig != formatted
		if changed {
			needsFormat = true
		}

		switch {
		case stdoutMode:
			fmt.Print(formatted)
		case diffMode:
			if changed {
				fmt.Print(format.Diff(file, orig, formatted))
			}
		case checkMode:
			if changed {
				fmt.Println(file)
			}
		default:
			// Overwrite in-place only if changed
			if changed {
				info, statErr := os.Stat(file)
				perm := os.FileMode(0644)
				if statErr == nil {
					perm = info.Mode().Perm()
				}
				if err := os.WriteFile(file, []byte(formatted), perm); err != nil {
					fmt.Fprintf(os.Stderr, "error: %v\n", err)
					hasErrors = true
					continue
				}
				fmt.Println(file)
			}
		}
	}

	if hasErrors || (checkMode && needsFormat) {
		os.Exit(1)
	}
}

func collectZenthFiles(paths []string) ([]string, error) {
	seen := make(map[string]bool)
	var files []string

	for _, p := range paths {
		if p == "-" {
			return nil, fmt.Errorf("stdin '-' cannot be combined with file paths")
		}
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			if !seen[p] {
				seen[p] = true
				files = append(files, p)
			}
			continue
		}
		err = filepath.WalkDir(p, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				name := d.Name()
				// Skip hidden directories (e.g. .git) except the root itself
				if path != p && strings.HasPrefix(name, ".") && name != "." && name != ".." {
					return filepath.SkipDir
				}
				return nil
			}
			if filepath.Ext(path) == ".zn" && !seen[path] {
				seen[path] = true
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	sort.Strings(files)
	return files, nil
}

func printFmtUsage() {
	fmt.Println(`Usage:
  zenth fmt [flags] [paths...]

Format Zenth source files in-place using standard formatting rules
(4-space indentation, sorted imports, aligned obj/enum blocks).

If no paths are provided, formats all .zn files under the current directory.
Use '-' to read from stdin and write formatted output to stdout.

Flags:
  --check     Check if files are formatted; exit non-zero if any differ
  --diff      Print unified diff of formatting changes without modifying files
  --stdout    Print formatted output to stdout instead of writing in-place`)
}
