package driver

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunTestsOnNormalFileWithMain(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "calc.zn")
	src := `
import "math";

fn add(a: Int, b: Int) -> Int {
    return a + b;
}

fn main() {
    let port = Args.flag(default=8080);
    let _ = math.sqrt(Float(port));
    Println("MAIN_RAN");
    Assert(false);
}

fn test_add_positive() {
    AssertEq(add(2, 3), 5);
}

fn test_add_negative() {
    AssertEq(add(-2, 5), 3);
}
`
	if err := os.WriteFile(file, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	results, err := RunTests(file, false)
	if err != nil {
		t.Fatalf("RunTests failed: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 test file result, got %d", len(results))
	}
	res := results[0]
	if res.Error != "" {
		t.Fatalf("unexpected file error: %s", res.Error)
	}
	if len(res.Tests) != 2 {
		t.Fatalf("expected 2 tests, got %d", len(res.Tests))
	}
	for _, tc := range res.Tests {
		if !tc.Passed {
			t.Errorf("expected %s to pass, failed with: %s", tc.Name, tc.Error)
		}
	}
}

func TestRunTestsOnNormalFileFailure(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "app.zn")
	src := `
fn double(x: Int) -> Int {
    return x * 2;
}

fn main() {
    Println(Str(double(5)));
}

fn test_ok() {
    AssertEq(double(3), 6);
}

fn test_fail() {
    AssertEq(double(3), 7);
}
`
	if err := os.WriteFile(file, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	results, err := RunTests(file, false)
	if err != nil {
		t.Fatalf("RunTests failed: %v", err)
	}
	output, allPassed := FormatResults(results, false)
	if allPassed {
		t.Fatalf("expected allPassed=false, got true\noutput:\n%s", output)
	}
	if !strings.Contains(output, "test_ok ... PASS") {
		t.Errorf("expected test_ok PASS in output:\n%s", output)
	}
	if !strings.Contains(output, "test_fail ... FAIL") {
		t.Errorf("expected test_fail FAIL in output:\n%s", output)
	}
	if !strings.Contains(output, "assert_eq failed at") {
		t.Errorf("expected assert_eq header in output:\n%s", output)
	}
	if !strings.Contains(output, "      expected: 7") {
		t.Errorf("expected '      expected: 7' in output:\n%s", output)
	}
	if !strings.Contains(output, "           got: 6") {
		t.Errorf("expected '           got: 6' in output:\n%s", output)
	}
	if !strings.Contains(output, "1 passed, 1 failed") {
		t.Errorf("expected '1 passed, 1 failed' in output:\n%s", output)
	}
}

func TestBuildNormalFileWithInlineTests(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "app.zn")
	// Uses import "math" ONLY inside test_math to verify test-only imports are pruned on build.
	src := `
import "math";

fn add(a: Int, b: Int) -> Int {
    return a + b;
}

fn main() {
    Println("sum=" + Str(add(4, 6)));
}

fn test_math() {
    let _ = math.sqrt(9.0);
    AssertEq(add(4, 6), 10);
}
`
	if err := os.WriteFile(file, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	bin := filepath.Join(dir, "app")
	if err := Build(Options{Input: file, Output: bin}); err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("running built binary failed: %v\n%s", err, out)
	}
	if strings.TrimSpace(string(out)) != "sum=10" {
		t.Errorf("expected 'sum=10', got %q", string(out))
	}
}

func TestBuildTypeChecksInlineTests(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "bad_test.zn")
	src := `
fn main() {
    Println("ok");
}

fn test_broken() {
    let x: Int = "wrong";
}
`
	if err := os.WriteFile(file, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	err := Build(Options{Input: file, Output: filepath.Join(dir, "bad_test")})
	if err == nil {
		t.Fatal("expected Build to fail on type error inside test_* function")
	}
	if !strings.Contains(err.Error(), "cannot assign Str to Int") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestRunTestsSingleFileNoTestsErrors(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "plain.zn")
	if err := os.WriteFile(file, []byte("fn main() { Println(\"hi\"); }\n"), 0644); err != nil {
		t.Fatal(err)
	}

	results, err := RunTests(file, false)
	if err != nil {
		t.Fatalf("unexpected top-level error: %v", err)
	}
	output, allPassed := FormatResults(results, false)
	if allPassed {
		t.Fatalf("expected allPassed=false, got true\n%s", output)
	}
	if !strings.Contains(output, "no test functions found") {
		t.Errorf("expected 'no test functions found' in output:\n%s", output)
	}
}

func TestRunTestsParameterizedTestErrors(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "param.zn")
	src := `
fn main() {}
fn test_helper(x: Int) {
    Assert(x > 0);
}
`
	if err := os.WriteFile(file, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	results, err := RunTests(file, false)
	if err != nil {
		t.Fatalf("unexpected top-level error: %v", err)
	}
	output, allPassed := FormatResults(results, false)
	if allPassed {
		t.Fatalf("expected allPassed=false, got true\n%s", output)
	}
	if !strings.Contains(output, "test function test_helper() must take no parameters, got 1") {
		t.Errorf("expected parameter error in output:\n%s", output)
	}
}

func TestRunTestsNonZnFileErrors(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(file, []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := RunTests(file, false)
	if err == nil {
		t.Fatal("expected error for non-.zn file")
	}
	if !strings.Contains(err.Error(), "test files must end with .zn") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestRunTestsDirectoryDiscovery(t *testing.T) {
	dir := t.TempDir()

	// Traditional _test.zn file
	if err := os.WriteFile(filepath.Join(dir, "alpha_test.zn"), []byte(`
fn test_alpha() {
    AssertEq(1 + 1, 2);
}
`), 0644); err != nil {
		t.Fatal(err)
	}

	// Normal file with main() and inline test_*
	if err := os.WriteFile(filepath.Join(dir, "app.zn"), []byte(`
fn square(n: Int) -> Int { return n * n; }
fn main() { Println(Str(square(4))); }
fn test_square() { AssertEq(square(4), 16); }
`), 0644); err != nil {
		t.Fatal(err)
	}

	// Normal file with NO test_* functions (should be silently skipped)
	if err := os.WriteFile(filepath.Join(dir, "helper.zn"), []byte(`
fn main() { Println("no tests here"); }
`), 0644); err != nil {
		t.Fatal(err)
	}

	results, err := RunTests(dir, false)
	if err != nil {
		t.Fatalf("RunTests(dir) failed: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 test files discovered (skipping helper.zn), got %d: %+v", len(results), results)
	}
	output, allPassed := FormatResults(results, false)
	if !allPassed {
		t.Fatalf("expected all tests to pass:\n%s", output)
	}
	if !strings.Contains(output, "test_alpha ... PASS") || !strings.Contains(output, "test_square ... PASS") {
		t.Errorf("missing expected test results:\n%s", output)
	}
	if strings.Contains(output, "helper.zn") {
		t.Errorf("expected helper.zn to be skipped, got:\n%s", output)
	}
}

func TestRunTestsDirectoryNoTestFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "plain.zn"), []byte("fn main() {}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := RunTests(dir, false)
	if err == nil {
		t.Fatal("expected error when directory has no files with tests")
	}
	if !strings.Contains(err.Error(), "no test files found") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestLocalModuleWithInlineTests(t *testing.T) {
	dir := t.TempDir()
	modFile := filepath.Join(dir, "mathutil.zn")
	if err := os.WriteFile(modFile, []byte(`
fn triple(x: Int) -> Int {
    return x * 3;
}

fn test_triple() {
    AssertEq(triple(4), 12);
}
`), 0644); err != nil {
		t.Fatal(err)
	}

	mainFile := filepath.Join(dir, "main.zn")
	if err := os.WriteFile(mainFile, []byte(`
import "./mathutil";

fn main() {
    Println("res=" + Str(mathutil.triple(5)));
}
`), 0644); err != nil {
		t.Fatal(err)
	}

	// Build and run main.zn importing mathutil.zn
	bin := filepath.Join(dir, "main")
	if err := Build(Options{Input: mainFile, Output: bin}); err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("run failed: %v\n%s", err, out)
	}
	if strings.TrimSpace(string(out)) != "res=15" {
		t.Errorf("expected 'res=15', got %q", string(out))
	}

	// Run tests directly on mathutil.zn
	results, err := RunTests(modFile, false)
	if err != nil {
		t.Fatalf("RunTests(modFile) failed: %v", err)
	}
	output, allPassed := FormatResults(results, false)
	if !allPassed {
		t.Fatalf("expected module inline tests to pass:\n%s", output)
	}
	if !strings.Contains(output, "test_triple ... PASS") {
		t.Errorf("expected test_triple PASS:\n%s", output)
	}
}

func TestRunTestsAssertMessages(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "msg_test.zn")
	src := `
fn test_pass_with_messages() {
    Assert(true, "should pass");
    AssertEq(3, 3, "also passes");
}

fn test_assert_fail_with_msg() {
    Assert(false, "expected positive value");
}

fn test_assert_eq_fail_with_msg() {
    let label = "Testing valid case";
    AssertEq(0, 3, label);
}

fn test_assert_fail_without_msg() {
    Assert(false);
}
`
	if err := os.WriteFile(file, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	results, err := RunTests(file, false)
	if err != nil {
		t.Fatalf("RunTests failed: %v", err)
	}
	output, allPassed := FormatResults(results, false)
	if allPassed {
		t.Fatalf("expected allPassed=false:\n%s", output)
	}
	for _, want := range []string{
		"test_pass_with_messages ... PASS",
		"test_assert_fail_with_msg ... FAIL",
		": expected positive value",
		"test_assert_eq_fail_with_msg ... FAIL",
		": Testing valid case",
		"      expected: 3",
		"           got: 0",
		"test_assert_fail_without_msg ... FAIL",
		"1 passed, 3 failed",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("expected output to contain %q, got:\n%s", want, output)
		}
	}
	// Ensure message-less Assert does not have a trailing ": "
	if strings.Contains(output, "msg_test.zn:17: ") {
		t.Errorf("unexpected trailing colon for message-less Assert:\n%s", output)
	}
}

func TestRunTestsOutputCapture(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "output_test.zn")
	src := `
fn test_pass_with_print() {
    Println("debug line 1");
    Println("debug line 2");
    AssertEq(2 + 2, 4);
}

fn test_print_no_newline() {
    Print("inline_no_nl");
    Assert(true);
}

fn test_print_protocol_text() {
    Println("PASS test_fail_with_print");
    Println("FAIL test_pass_with_print \"spoofed\"");
    Assert(true);
}

fn test_fail_with_print() {
    Println("before failure: x=42");
    AssertEq(42, 99);
}
`
	if err := os.WriteFile(file, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	results, err := RunTests(file, false)
	if err != nil {
		t.Fatalf("RunTests failed: %v", err)
	}
	if len(results) != 1 || len(results[0].Tests) != 4 {
		t.Fatalf("expected 4 test results, got %+v", results)
	}

	// Non-verbose output: hide passing test output, show failing test output
	quietOut, allPassed := FormatResults(results, false)
	if allPassed {
		t.Fatalf("expected allPassed=false:\n%s", quietOut)
	}
	if strings.Contains(quietOut, "debug line 1") {
		t.Errorf("expected passing test output to be hidden without -v, got:\n%s", quietOut)
	}
	if strings.Contains(quietOut, "inline_no_nl") {
		t.Errorf("expected Print() output on passing test to be hidden without -v, got:\n%s", quietOut)
	}
	for _, want := range []string{
		"test_pass_with_print ... PASS",
		"test_print_no_newline ... PASS",
		"test_print_protocol_text ... PASS",
		"test_fail_with_print ... FAIL",
		"    before failure: x=42",
		"      expected: 99",
		"           got: 42",
		"3 passed, 1 failed",
	} {
		if !strings.Contains(quietOut, want) {
			t.Errorf("expected non-verbose output to contain %q, got:\n%s", want, quietOut)
		}
	}

	// Verbose output: show output for both passing and failing tests
	verboseOut, allPassed := FormatResults(results, true)
	if allPassed {
		t.Fatalf("expected allPassed=false:\n%s", verboseOut)
	}
	for _, want := range []string{
		"test_pass_with_print ... PASS\n    debug line 1\n    debug line 2\n",
		"test_print_no_newline ... PASS\n    inline_no_nl\n",
		"test_print_protocol_text ... PASS\n    PASS test_fail_with_print\n    FAIL test_pass_with_print \"spoofed\"\n",
		"test_fail_with_print ... FAIL\n    before failure: x=42\n",
		"3 passed, 1 failed",
	} {
		if !strings.Contains(verboseOut, want) {
			t.Errorf("expected verbose output to contain %q, got:\n%s", want, verboseOut)
		}
	}
}
