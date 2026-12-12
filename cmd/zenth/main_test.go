package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var zenthBin string

func TestMain(m *testing.M) {
	tmp, err := os.CreateTemp("", "zenth-test-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	tmp.Close()
	zenthBin = tmp.Name()

	cmd := exec.Command("go", "build", "-o", zenthBin, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build failed: %s\n%s", err, out)
		os.Exit(1)
	}

	code := m.Run()
	os.Remove(zenthBin)
	os.Exit(code)
}

// runZenth runs the test binary with the given args and returns stdout, stderr, and any error.
func runZenth(args ...string) (stdout, stderr string, err error) {
	cmd := exec.Command(zenthBin, args...)
	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err = cmd.Run()
	return outBuf.String(), errBuf.String(), err
}

// writeZenthFile creates a .zn file in dir with the given content and returns its path.
func writeZenthFile(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "test.zn")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestVersion(t *testing.T) {
	stdout, _, err := runZenth("version")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout, "0.9.6") {
		t.Errorf("expected version output to contain '0.9.6', got: %q", stdout)
	}
}

func TestHelp(t *testing.T) {
	for _, arg := range []string{"help", "--help", "-h"} {
		t.Run(arg, func(t *testing.T) {
			stdout, _, err := runZenth(arg)
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", arg, err)
			}
			if !strings.Contains(stdout, "Usage:") {
				t.Errorf("expected 'Usage:' in output for %q, got: %q", arg, stdout)
			}
			for _, sub := range []string{"build", "run", "test", "fmt", "version"} {
				if !strings.Contains(stdout, sub) {
					t.Errorf("expected %q in help output for %q", sub, arg)
				}
			}
		})
	}
}

func TestNoArgs(t *testing.T) {
	stdout, _, err := runZenth()
	if err == nil {
		t.Fatal("expected non-zero exit code when no args provided")
	}
	// Usage is printed to stdout even on error
	if !strings.Contains(stdout, "Usage:") {
		t.Errorf("expected usage output, got stdout=%q", stdout)
	}
}

func TestUnknownCommand(t *testing.T) {
	_, stderr, err := runZenth("badcmd")
	if err == nil {
		t.Fatal("expected non-zero exit code for unknown command")
	}
	if !strings.Contains(stderr, "unknown command") {
		t.Errorf("expected 'unknown command' in stderr, got: %q", stderr)
	}
}

func TestBuildMissingInput(t *testing.T) {
	_, stderr, err := runZenth("build")
	if err == nil {
		t.Fatal("expected non-zero exit code when no input file")
	}
	if !strings.Contains(stderr, "no input file") {
		t.Errorf("expected 'no input file' in stderr, got: %q", stderr)
	}
}

func TestBuildUnknownFlag(t *testing.T) {
	_, stderr, err := runZenth("build", "--badopt")
	if err == nil {
		t.Fatal("expected non-zero exit code for unknown flag")
	}
	if !strings.Contains(stderr, "unknown flag") {
		t.Errorf("expected 'unknown flag' in stderr, got: %q", stderr)
	}
}

func TestBuildAndRunHello(t *testing.T) {
	dir := t.TempDir()
	src := writeZenthFile(t, dir, `fn main() { Println("hello from test"); }`)

	stdout, stderr, err := runZenth("run", src)
	if err != nil {
		t.Fatalf("unexpected error: %v\nstderr: %s", err, stderr)
	}
	if got := strings.TrimSpace(stdout); got != "hello from test" {
		t.Errorf("expected 'hello from test', got: %q", got)
	}
}

func TestBuildOutputFlag(t *testing.T) {
	dir := t.TempDir()
	src := writeZenthFile(t, dir, `fn main() { Println("output flag test"); }`)
	binPath := filepath.Join(dir, "mybin")

	_, stderr, err := runZenth("build", "-o", binPath, src)
	if err != nil {
		t.Fatalf("build failed: %v\nstderr: %s", err, stderr)
	}

	// Verify binary exists
	if _, err := os.Stat(binPath); os.IsNotExist(err) {
		t.Fatal("expected output binary to exist")
	}

	// Run the binary and check output
	cmd := exec.Command(binPath)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("running built binary failed: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != "output flag test" {
		t.Errorf("expected 'output flag test', got: %q", got)
	}
}

func TestEmitGo(t *testing.T) {
	dir := t.TempDir()
	src := writeZenthFile(t, dir, `fn main() { Println("emit go"); }`)

	stdout, stderr, err := runZenth("build", "--emit-go", src)
	if err != nil {
		t.Fatalf("unexpected error: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(stdout, "package main") {
		t.Errorf("expected 'package main' in emitted Go source, got: %q", stdout)
	}
}

func TestRunWithArgs(t *testing.T) {
	dir := t.TempDir()
	src := writeZenthFile(t, dir, `fn main() {
    let msg = Args.flag(default="default_val");
    Println(msg);
}`)

	stdout, stderr, err := runZenth("run", src, "--msg", "custom_val")
	if err != nil {
		t.Fatalf("unexpected error: %v\nstderr: %s", err, stderr)
	}
	if got := strings.TrimSpace(stdout); got != "custom_val" {
		t.Errorf("expected 'custom_val', got: %q", got)
	}
}

func TestBuildInvalidSource(t *testing.T) {
	dir := t.TempDir()
	src := writeZenthFile(t, dir, `fn main() { let x: int = "not an int"; }`)

	_, _, err := runZenth("build", src)
	if err == nil {
		t.Fatal("expected non-zero exit code for invalid source")
	}
}

func TestTestCommandNormalFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "app.zn")
	content := `
fn square(x: Int) -> Int { return x * x; }
fn main() { Println("running app"); }
fn test_square() { AssertEq(square(5), 25); }
`
	if err := os.WriteFile(src, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, err := runZenth("test", src)
	if err != nil {
		t.Fatalf("zenth test failed: %v\nstdout: %s\nstderr: %s", err, stdout, stderr)
	}
	if !strings.Contains(stdout, "test_square ... PASS") {
		t.Errorf("expected test_square PASS, got: %q", stdout)
	}
	if !strings.Contains(stdout, "1 passed, 0 failed") {
		t.Errorf("expected summary '1 passed, 0 failed', got: %q", stdout)
	}

	// Verify build --emit-go omits test_* functions
	goOut, stderr, err := runZenth("build", "--emit-go", src)
	if err != nil {
		t.Fatalf("zenth build --emit-go failed: %v\nstderr: %s", err, stderr)
	}
	if strings.Contains(goOut, "func test_square") {
		t.Errorf("expected test_square to be omitted from build output:\n%s", goOut)
	}
}

func TestTestCommandNormalFileNoTests(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "plain.zn")
	if err := os.WriteFile(src, []byte(`fn main() { Println("hi"); }`), 0644); err != nil {
		t.Fatal(err)
	}

	stdout, _, err := runZenth("test", src)
	if err == nil {
		t.Fatal("expected non-zero exit code when file has no test_* functions")
	}
	if !strings.Contains(stdout, "no test functions found") {
		t.Errorf("expected 'no test functions found', got: %q", stdout)
	}
}

func TestTestCommandVerboseOutput(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "debug_test.zn")
	content := `
fn test_passing_debug() {
    Println("hello from passing test");
    AssertEq(1 + 1, 2);
}

fn test_failing_debug() {
    Println("hello from failing test");
    AssertEq(1 + 1, 3);
}
`
	if err := os.WriteFile(src, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	// Default run: failing test output shown, passing test output hidden
	stdout, _, err := runZenth("test", src)
	if err == nil {
		t.Fatal("expected non-zero exit code for failing test")
	}
	if strings.Contains(stdout, "hello from passing test") {
		t.Errorf("expected passing test output hidden by default, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "hello from failing test") {
		t.Errorf("expected failing test output shown by default, got:\n%s", stdout)
	}

	// Verbose runs (-v and --verbose): both passing and failing test output shown
	for _, flag := range []string{"-v", "--verbose"} {
		stdout, _, err := runZenth("test", flag, src)
		if err == nil {
			t.Fatalf("expected non-zero exit code for %s", flag)
		}
		if !strings.Contains(stdout, "hello from passing test") {
			t.Errorf("expected passing test output shown with %s, got:\n%s", flag, stdout)
		}
		if !strings.Contains(stdout, "hello from failing test") {
			t.Errorf("expected failing test output shown with %s, got:\n%s", flag, stdout)
		}
	}
}

func TestFmtInPlace(t *testing.T) {
	dir := t.TempDir()
	unformatted := "fn main(){\n\tlet x=1+2;\n\tPrintln(x);\n}\n"
	expected := "fn main() {\n    let x = 1 + 2;\n    Println(x);\n}\n"
	src := writeZenthFile(t, dir, unformatted)

	// First format rewrites file and prints filename
	stdout, stderr, err := runZenth("fmt", src)
	if err != nil {
		t.Fatalf("zenth fmt failed: %v\nstderr: %s", err, stderr)
	}
	if strings.TrimSpace(stdout) != src {
		t.Errorf("expected stdout %q, got %q", src, stdout)
	}
	got, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != expected {
		t.Errorf("formatted file mismatch:\ngot:\n%s\nwant:\n%s", string(got), expected)
	}

	// Second format is a no-op with no output
	stdout, stderr, err = runZenth("fmt", src)
	if err != nil {
		t.Fatalf("second zenth fmt failed: %v\nstderr: %s", err, stderr)
	}
	if stdout != "" {
		t.Errorf("expected empty stdout for already formatted file, got: %q", stdout)
	}
}

func TestFmtCheck(t *testing.T) {
	dir := t.TempDir()
	unformatted := "fn main(){\n\tPrintln(\"hi\");\n}\n"
	src := writeZenthFile(t, dir, unformatted)

	stdout, _, err := runZenth("fmt", "--check", src)
	if err == nil {
		t.Fatal("expected non-zero exit code for unformatted file with --check")
	}
	if !strings.Contains(stdout, src) {
		t.Errorf("expected %q in --check output, got: %q", src, stdout)
	}
	// Verify file was not modified
	got, _ := os.ReadFile(src)
	if string(got) != unformatted {
		t.Errorf("--check should not modify file, got:\n%s", string(got))
	}

	// Format it, then --check should pass
	if _, stderr, err := runZenth("fmt", src); err != nil {
		t.Fatalf("zenth fmt failed: %v\nstderr: %s", err, stderr)
	}
	stdout, stderr, err := runZenth("fmt", "--check", src)
	if err != nil {
		t.Fatalf("expected --check to pass after formatting: %v\nstderr: %s", err, stderr)
	}
	if stdout != "" {
		t.Errorf("expected empty stdout when --check passes, got: %q", stdout)
	}
}

func TestFmtDiffAndStdout(t *testing.T) {
	dir := t.TempDir()
	unformatted := "fn main(){\n\tPrintln(\"hi\");\n}\n"
	expected := "fn main() {\n    Println(\"hi\");\n}\n"
	src := writeZenthFile(t, dir, unformatted)

	// --diff shows unified diff without modifying file
	stdout, stderr, err := runZenth("fmt", "--diff", src)
	if err != nil {
		t.Fatalf("zenth fmt --diff failed: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(stdout, "--- ") || !strings.Contains(stdout, "+    Println(\"hi\");") {
		t.Errorf("expected unified diff output, got:\n%s", stdout)
	}
	got, _ := os.ReadFile(src)
	if string(got) != unformatted {
		t.Errorf("--diff should not modify file")
	}

	// --check --diff shows diff and exits non-zero
	stdout, _, err = runZenth("fmt", "--check", "--diff", src)
	if err == nil {
		t.Fatal("expected non-zero exit code for --check --diff on unformatted file")
	}
	if !strings.Contains(stdout, "+    Println(\"hi\");") {
		t.Errorf("expected diff in --check --diff output, got:\n%s", stdout)
	}

	// --stdout prints formatted source without modifying file
	stdout, stderr, err = runZenth("fmt", "--stdout", src)
	if err != nil {
		t.Fatalf("zenth fmt --stdout failed: %v\nstderr: %s", err, stderr)
	}
	if stdout != expected {
		t.Errorf("--stdout mismatch:\ngot:\n%s\nwant:\n%s", stdout, expected)
	}
	got, _ = os.ReadFile(src)
	if string(got) != unformatted {
		t.Errorf("--stdout should not modify file")
	}
}

func TestFmtDirectoryAndHiddenSkip(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	hidden := filepath.Join(dir, ".hidden")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(hidden, 0755); err != nil {
		t.Fatal(err)
	}

	unformatted := "fn main(){\n\tPrintln(1);\n}\n"
	expected := "fn main() {\n    Println(1);\n}\n"

	f1 := filepath.Join(dir, "a.zn")
	f2 := filepath.Join(sub, "b.zn")
	fHidden := filepath.Join(hidden, "skip.zn")
	for _, p := range []string{f1, f2, fHidden} {
		if err := os.WriteFile(p, []byte(unformatted), 0644); err != nil {
			t.Fatal(err)
		}
	}

	stdout, stderr, err := runZenth("fmt", dir)
	if err != nil {
		t.Fatalf("zenth fmt dir failed: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(stdout, f1) || !strings.Contains(stdout, f2) {
		t.Errorf("expected both %q and %q in stdout, got:\n%s", f1, f2, stdout)
	}
	if strings.Contains(stdout, fHidden) {
		t.Errorf("expected hidden file %q to be skipped, got:\n%s", fHidden, stdout)
	}

	for _, p := range []string{f1, f2} {
		got, _ := os.ReadFile(p)
		if string(got) != expected {
			t.Errorf("expected %s to be formatted, got:\n%s", p, string(got))
		}
	}
	gotHidden, _ := os.ReadFile(fHidden)
	if string(gotHidden) != unformatted {
		t.Errorf("expected hidden file %s to remain untouched", fHidden)
	}
}

func TestFmtStdin(t *testing.T) {
	cmd := exec.Command(zenthBin, "fmt", "-")
	cmd.Stdin = strings.NewReader("fn main(){\n\tPrintln(42);\n}\n")
	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		t.Fatalf("zenth fmt - failed: %v\nstderr: %s", err, errBuf.String())
	}
	want := "fn main() {\n    Println(42);\n}\n"
	if outBuf.String() != want {
		t.Errorf("stdin fmt mismatch:\ngot:\n%s\nwant:\n%s", outBuf.String(), want)
	}
}

func TestFmtErrors(t *testing.T) {
	dir := t.TempDir()
	bad := "fn main( {\n"
	src := writeZenthFile(t, dir, bad)

	_, stderr, err := runZenth("fmt", src)
	if err == nil {
		t.Fatal("expected non-zero exit code for syntax error")
	}
	if !strings.Contains(stderr, "error:") {
		t.Errorf("expected error message in stderr, got: %q", stderr)
	}
	// Verify file untouched
	got, _ := os.ReadFile(src)
	if string(got) != bad {
		t.Errorf("file should not be modified on syntax error")
	}

	_, stderr, err = runZenth("fmt", "--unknown-flag", src)
	if err == nil {
		t.Fatal("expected non-zero exit code for unknown flag")
	}
	if !strings.Contains(stderr, "unknown flag") {
		t.Errorf("expected 'unknown flag' in stderr, got: %q", stderr)
	}
}

func TestFmtPreservesRuntimeBehavior(t *testing.T) {
	dir := t.TempDir()
	unformatted := `// Program header

obj Rect {
	w:Int=2;
	height:Int=3;
	fn area()->Int{return self.w*self.height;}
}
enum Status {
	Ok="ok";
	NotFound="404";
}
fn main(){
	let r=Rect(w=4,height=5);
	let items=[
		1,
		2,
		3
	];
	let m={
		"a":10,
		"b":20
	};
	let label=match Status.Ok {
		Status.Ok=>"good",
		_=>"bad"
	};
	let doubled=items.map(fn(x)x*2);
	let raw='literal {brace}';
	Println("{r.area()}|{label}|{doubled[2]}|{m[\"a\"]}|{raw}");
}
`
	src := writeZenthFile(t, dir, unformatted)

	beforeOut, stderr, err := runZenth("run", src)
	if err != nil {
		t.Fatalf("run before fmt failed: %v\nstderr: %s", err, stderr)
	}

	if _, stderr, err := runZenth("fmt", src); err != nil {
		t.Fatalf("fmt failed: %v\nstderr: %s", err, stderr)
	}

	afterOut, stderr, err := runZenth("run", src)
	if err != nil {
		t.Fatalf("run after fmt failed: %v\nstderr: %s", err, stderr)
	}

	if beforeOut != afterOut {
		t.Errorf("runtime output changed after fmt:\nbefore: %q\nafter:  %q", beforeOut, afterOut)
	}
}
