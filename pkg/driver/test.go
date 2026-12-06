package driver

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mkaz/zenth/pkg/ast"
	"github.com/mkaz/zenth/pkg/checker"
	"github.com/mkaz/zenth/pkg/codegen"
	"github.com/mkaz/zenth/pkg/lexer"
	"github.com/mkaz/zenth/pkg/parser"
)

// TestResult holds the result of running a single test file.
type TestResult struct {
	File  string
	Tests []SingleTest
	Error string // non-empty if the file failed to compile
}

// SingleTest holds the result of a single test function.
type SingleTest struct {
	Name   string
	Passed bool
	Error  string // failure message (empty if passed)
	Output string // captured stdout/stderr output from the test
}

// RunTests discovers and runs test files, returning results.
func RunTests(path string, verbose bool) ([]TestResult, error) {
	files, err := discoverTestFiles(path)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no test files found in %s", path)
	}

	var results []TestResult
	for _, file := range files {
		result := runTestFile(file, verbose)
		results = append(results, result)
	}
	return results, nil
}

// discoverTestFiles finds test files in the given path.
// If path is a single .zn file, returns just that file.
// If path is a directory, returns all *_test.zn files plus any regular .zn
// files that contain top-level fn test_* declarations.
func discoverTestFiles(path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("cannot access %s: %w", path, err)
	}

	if !info.IsDir() {
		// Single file: accept any .zn file
		if !strings.HasSuffix(path, ".zn") {
			return nil, fmt.Errorf("test files must end with .zn: %s", path)
		}
		return []string{path}, nil
	}

	// Directory: include all *_test.zn files and any .zn files containing test_* functions
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read directory %s: %w", path, err)
	}

	var files []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".zn") {
			continue
		}
		fullPath := filepath.Join(path, entry.Name())
		if strings.HasSuffix(entry.Name(), "_test.zn") || hasTestFunctionDecl(fullPath) {
			files = append(files, fullPath)
		}
	}
	return files, nil
}

// hasTestFunctionDecl reports whether file defines at least one top-level fn test_* function.
func hasTestFunctionDecl(file string) bool {
	src, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	l := lexer.New(file, string(src))
	tokens, err := l.Tokenize()
	if err != nil {
		return strings.Contains(string(src), "fn test_")
	}
	p := parser.New(tokens)
	prog, err := p.Parse()
	if err != nil {
		return strings.Contains(string(src), "fn test_")
	}
	for _, stmt := range prog.Stmts {
		if fn, ok := stmt.(*ast.FnDecl); ok && strings.HasPrefix(fn.Name, "test_") {
			return true
		}
	}
	return false
}

// findTestFunctions returns the names of top-level fn test_*() functions in prog.
// Returns an error if any test_* function declares parameters.
func findTestFunctions(prog *ast.Program) ([]string, error) {
	var testNames []string
	for _, stmt := range prog.Stmts {
		fn, ok := stmt.(*ast.FnDecl)
		if !ok || !strings.HasPrefix(fn.Name, "test_") {
			continue
		}
		if len(fn.Params) > 0 {
			return nil, fmt.Errorf("test function %s() must take no parameters, got %d", fn.Name, len(fn.Params))
		}
		testNames = append(testNames, fn.Name)
	}
	return testNames, nil
}

// runTestFile compiles and runs a single test file, returning results.
func runTestFile(file string, verbose bool) TestResult {
	result := TestResult{File: file}

	// Read source
	src, err := os.ReadFile(file)
	if err != nil {
		result.Error = fmt.Sprintf("cannot read %s: %v", file, err)
		return result
	}

	// Lex and parse
	l := lexer.New(file, string(src))
	tokens, err := l.Tokenize()
	if err != nil {
		result.Error = fmt.Sprintf("lex error: %v", err)
		return result
	}

	p := parser.New(tokens)
	prog, err := p.Parse()
	if err != nil {
		result.Error = fmt.Sprintf("%v", err)
		return result
	}

	// Find and validate test functions
	testNames, err := findTestFunctions(prog)
	if err != nil {
		result.Error = err.Error()
		return result
	}

	if len(testNames) == 0 {
		result.Error = "no test functions found (functions must start with test_)"
		return result
	}

	sourceDir := filepath.Dir(file)

	// Resolve local imports: set GoPackagePath and collect module entries
	var modules []moduleEntry
	for _, stmt := range prog.Stmts {
		imp, ok := stmt.(*ast.ImportDecl)
		if !ok || !imp.IsLocal {
			continue
		}
		rel := strings.TrimPrefix(imp.Path, "./")
		rel = strings.TrimPrefix(rel, "../")
		goRelPath := filepath.ToSlash(rel)
		imp.GoPackagePath = "zenth_output/" + goRelPath

		modName := imp.Alias
		if modName == "" {
			modName = filepath.Base(rel)
		}

		znFiles, err := checker.ResolveModuleFiles(sourceDir, imp.Path)
		if err != nil {
			result.Error = fmt.Sprintf("cannot resolve module %s: %v", imp.Path, err)
			return result
		}
		modules = append(modules, moduleEntry{
			name:      modName,
			goRelPath: goRelPath,
			znFiles:   znFiles,
		})
	}

	ch := checker.NewWithDir(sourceDir)
	if err := ch.Check(prog); err != nil {
		result.Error = fmt.Sprintf("%v", err)
		return result
	}

	gen := codegen.New()
	gen.TestMode = true
	gen.TestFunctions = testNames
	goSrc := gen.Generate(prog)

	// Build to temp binary
	tmpDir, err := os.MkdirTemp("", "zenth-test-*")
	if err != nil {
		result.Error = fmt.Sprintf("cannot create temp dir: %v", err)
		return result
	}
	defer os.RemoveAll(tmpDir)

	goMod := "module zenth_output\n\ngo 1.26\n"
	if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte(goMod), 0644); err != nil {
		result.Error = fmt.Sprintf("cannot write go.mod: %v", err)
		return result
	}

	// Fetch any external Go modules needed by the generated test binary
	for _, modPath := range gen.ExternalDeps() {
		getCmd := exec.Command("go", "get", modPath)
		getCmd.Dir = tmpDir
		if getOut, err := getCmd.CombinedOutput(); err != nil {
			result.Error = fmt.Sprintf("go get %s failed: %s", modPath, string(getOut))
			return result
		}
	}

	if err := os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte(goSrc), 0644); err != nil {
		result.Error = fmt.Sprintf("cannot write main.go: %v", err)
		return result
	}

	// Build and write each local module as a Go package
	for _, mod := range modules {
		modGoSrc, err := buildModuleGoSrc(mod, sourceDir)
		if err != nil {
			result.Error = fmt.Sprintf("building module %s: %v", mod.name, err)
			return result
		}
		modDir := filepath.Join(tmpDir, filepath.FromSlash(mod.goRelPath))
		if err := os.MkdirAll(modDir, 0755); err != nil {
			result.Error = fmt.Sprintf("cannot create module dir: %v", err)
			return result
		}
		modFile := filepath.Join(modDir, mod.name+".go")
		if err := os.WriteFile(modFile, []byte(modGoSrc), 0644); err != nil {
			result.Error = fmt.Sprintf("cannot write module file: %v", err)
			return result
		}
	}

	tmpBin := filepath.Join(tmpDir, "testbin")
	cmd := exec.Command("go", "build", "-o", tmpBin, ".")
	cmd.Dir = tmpDir
	buildOut, err := cmd.CombinedOutput()
	if err != nil {
		result.Error = fmt.Sprintf("build failed: %s", string(buildOut))
		return result
	}

	// Run the test binary
	runCmd := exec.Command(tmpBin)
	out, _ := runCmd.CombinedOutput()
	// We don't check the error because the test binary exits 1 on failure

	// Parse structured output
	result.Tests = parseTestOutput(string(out), testNames)
	return result
}

// parseTestOutput reads the structured output from the test binary.
func parseTestOutput(output string, testNames []string) []SingleTest {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	lineMap := make(map[string]string)   // testname -> full PASS/FAIL line
	outputMap := make(map[string]string) // testname -> captured output
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "OUTPUT ") {
			parts := strings.SplitN(line, " ", 3)
			if len(parts) == 3 {
				if unquoted, err := strconv.Unquote(parts[2]); err == nil {
					outputMap[parts[1]] = unquoted
				} else {
					outputMap[parts[1]] = parts[2]
				}
			}
		} else if strings.HasPrefix(line, "PASS ") || strings.HasPrefix(line, "FAIL ") {
			parts := strings.SplitN(line, " ", 3)
			if len(parts) >= 2 {
				lineMap[parts[1]] = line
			}
		}
	}

	var tests []SingleTest
	for _, name := range testNames {
		line, ok := lineMap[name]
		if !ok {
			tests = append(tests, SingleTest{Name: name, Passed: false, Error: "no output (possible crash)", Output: outputMap[name]})
			continue
		}
		if strings.HasPrefix(line, "PASS") {
			tests = append(tests, SingleTest{Name: name, Passed: true, Output: outputMap[name]})
		} else {
			msg := strings.TrimPrefix(line, "FAIL "+name+" ")
			if unquoted, err := strconv.Unquote(msg); err == nil {
				msg = unquoted
			}
			tests = append(tests, SingleTest{Name: name, Passed: false, Error: msg, Output: outputMap[name]})
		}
	}
	return tests
}

// writeIndentedOutput writes captured test output with 4-space indentation per line.
func writeIndentedOutput(b *strings.Builder, out string) {
	normalized := strings.ReplaceAll(out, "\r\n", "\n")
	normalized = strings.TrimSuffix(normalized, "\n")
	for _, line := range strings.Split(normalized, "\n") {
		if line == "" {
			b.WriteString("\n")
		} else {
			b.WriteString(fmt.Sprintf("    %s\n", line))
		}
	}
}

// FormatResults formats test results for display.
// Captured output is always shown for failing tests, and shown for passing tests when verbose is true.
func FormatResults(results []TestResult, verbose bool) (output string, allPassed bool) {
	var b strings.Builder
	totalPassed := 0
	totalFailed := 0

	for _, r := range results {
		b.WriteString(r.File + "\n")
		if r.Error != "" {
			b.WriteString(fmt.Sprintf("  ERROR: %s\n", r.Error))
			totalFailed++
			continue
		}
		for _, t := range r.Tests {
			if t.Passed {
				b.WriteString(fmt.Sprintf("  %s ... PASS\n", t.Name))
				if verbose && t.Output != "" {
					writeIndentedOutput(&b, t.Output)
				}
				totalPassed++
			} else {
				b.WriteString(fmt.Sprintf("  %s ... FAIL\n", t.Name))
				if t.Output != "" {
					writeIndentedOutput(&b, t.Output)
				}
				if t.Error != "" {
					// Indent each line of the error
					for _, line := range strings.Split(t.Error, "\n") {
						b.WriteString(fmt.Sprintf("    %s\n", line))
					}
				}
				totalFailed++
			}
		}
	}

	b.WriteString(fmt.Sprintf("\n%d passed, %d failed\n", totalPassed, totalFailed))
	return b.String(), totalFailed == 0
}
