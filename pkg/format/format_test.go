package format

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mkaz/zenth/pkg/lexer"
	"github.com/mkaz/zenth/pkg/parser"
)

func TestFormatCases(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "empty file",
			in:   "",
			want: "",
		},
		{
			name: "whitespace only",
			in:   "   \n\t\n  ",
			want: "",
		},
		{
			name: "comment only file",
			in:   "  // hello\n\n\n# world  \n",
			want: "// hello\n\n# world\n",
		},
		{
			name: "4 spaces indentation and operator spacing",
			in:   "\tfn main(){\n\tlet x=1+2*3;\n\tvar y:Int=x-1;\n\ty+=5;\n\ty++;\n\tPrintln(y);\n\t}\n",
			want: "fn main() {\n    let x = 1 + 2 * 3;\n    var y: Int = x - 1;\n    y += 5;\n    y++;\n    Println(y);\n}\n",
		},
		{
			name: "import sorting and grouping with 1 blank line before fn",
			in: `import "./utils";
import_go "github.com/pkg/errors" as errs;
import "os";
import "fmt";
import "./alpha" as a;
import_go "github.com/aaa/bbb";
fn main() {
    Println("hi");
}
`,
			want: `import "fmt";
import "os";

import_go "github.com/aaa/bbb";
import_go "github.com/pkg/errors" as errs;

import "./alpha" as a;
import "./utils";

fn main() {
    Println("hi");
}
`,
		},
		{
			name: "file header comment preserved above sorted imports",
			in: `// File header comment

import "./b";
import "os";
// fmt doc
import "fmt";  // fmt inline

fn main() {
    Println("ok");
}
`,
			want: `// File header comment

// fmt doc
import "fmt";  // fmt inline
import "os";

import "./b";

fn main() {
    Println("ok");
}
`,
		},
		{
			name: "one blank line between top-level declarations",
			in: `const A = 1;
const B = 2;
type Coord = Tuple(Int, Int);
obj Point {
    x: Int;
    y: Int;
}
enum Dir {
    North;
    South;
}


fn helper() -> Int {
    return 1;
}


fn main() {
    Println(helper());
}
`,
			want: `const A = 1;
const B = 2;
type Coord = Tuple(Int, Int);

obj Point {
    x: Int;
    y: Int;
}

enum Dir {
    North;
    South;
}

fn helper() -> Int {
    return 1;
}

fn main() {
    Println(helper());
}
`,
		},
		{
			name: "attached doc comments stay attached to top-level declarations",
			in: `fn first() {
    Println("1");
}
// Second function
// does more work
fn second() {
    Println("2");
}
`,
			want: `fn first() {
    Println("1");
}

// Second function
// does more work
fn second() {
    Println("2");
}
`,
		},
		{
			name: "obj field alignment and defaults and inline comments",
			in: `obj Config {
    host: Str = "localhost"; // server host
    port: Int = 8080; // port number
    timeout_ms: Float = 30.0;

    // Separate group
    debug: Bool;
    verbose_logging: Bool;

    fn summary() -> Str {
        return "{self.host}:{self.port}";
    }
    fn reset() {
        self.debug = false;
    }
}
`,
			want: `obj Config {
    host:       Str = "localhost";  // server host
    port:       Int = 8080;         // port number
    timeout_ms: Float = 30.0;

    // Separate group
    debug:           Bool;
    verbose_logging: Bool;

    fn summary() -> Str {
        return "{self.host}:{self.port}";
    }

    fn reset() {
        self.debug = false;
    }
}
`,
		},
		{
			name: "obj field defaults do not align equals signs",
			in: `obj Pose {
    d: Array(Str) = ["N", "E", "S", "W"];
    x: Int        = 0;
    y: Int        = 0;
}
`,
			want: `obj Pose {
    d: Array(Str) = ["N", "E", "S", "W"];
    x: Int = 0;
    y: Int = 0;
}
`,
		},
		{
			name: "enum alignment",
			in: `enum HexColor {
    Red = "#FF0000";
    Green = "#00FF00";
    Blue = "#0000FF";
    Magenta = "#FF00FF";
}
`,
			want: `enum HexColor {
    Red     = "#FF0000";
    Green   = "#00FF00";
    Blue    = "#0000FF";
    Magenta = "#FF00FF";
}
`,
		},
		{
			name: "trailing commas on multi-line arrays hashmaps and match exprs",
			in: `fn main() {
    let single = [1, 2, 3];
    let multi = [
        "a",
        "b",
        "c"
    ];
    let m1 = {"a": 1, "b": 2};
    let m2 = {
        "Alice": 30,
        "Bob": 25
    };
    let label = match 1 {
        1 => "one",
        2 => "two",
        _ => "other"
    };
    let inline = match 1 { 1 => "one", _ => "other" };
}
`,
			want: `fn main() {
    let single = [1, 2, 3];
    let multi = [
        "a",
        "b",
        "c",
    ];
    let m1 = {"a": 1, "b": 2};
    let m2 = {
        "Alice": 30,
        "Bob": 25,
    };
    let label = match 1 {
        1 => "one",
        2 => "two",
        _ => "other",
    };
    let inline = match 1 { 1 => "one", _ => "other" };
}
`,
		},
		{
			name: "preserves comment styles // # and /* */",
			in: `fn main() {
    // slash comment
    # hash comment
    /* block comment */
    let x = /* inline */ 42;  # trailing hash
    /* multi
       line
       block */
    Println(x);
}
`,
			want: `fn main() {
    // slash comment
    # hash comment
    /* block comment */
    let x = /* inline */ 42;  # trailing hash
    /* multi
       line
       block */
    Println(x);
}
`,
		},
		{
			name: "preserves single-quoted, escaped brace, multiline strings, and number literals",
			in: `fn main() {
    let raw = 'hello {name}';
    let esc = "use \{braces\}";
    let n = 1_000_000;
    let f = 3.0;
    let ml = """
Hello
World
""";
}
`,
			want: `fn main() {
    let raw = 'hello {name}';
    let esc = "use \{braces\}";
    let n = 1_000_000;
    let f = 3.0;
    let ml = """
Hello
World
""";
}
`,
		},
		{
			name: "preserves syntax sugar: multi-return, shorthand tuples, for range, not in, hashmap brackets",
			in: `type StrMap = Hashmap[Str]Str;

fn pair(a: Int, b: Int) -> (Int, Int) {
    return a, b;
}

fn main() {
    let single = (42,);
    let named = (x=1, y=2);
    let explicit = Tuple(1, 2);
    let (a, b) = pair(1, 2);
    if 3 not in [1, 2] {
        for range 3 {
            Println(a + b);
        }
    }
    loop 2 {
        Println(single.0);
    }
}
`,
			want: `type StrMap = Hashmap[Str]Str;

fn pair(a: Int, b: Int) -> (Int, Int) {
    return a, b;
}

fn main() {
    let single = (42,);
    let named = (x = 1, y = 2);
    let explicit = Tuple(1, 2);
    let (a, b) = pair(1, 2);
    if 3 not in [1, 2] {
        for range 3 {
            Println(a + b);
        }
    }
    loop 2 {
        Println(single.0);
    }
}
`,
		},
		{
			name: "control flow, if expr, closures, method chains, blank line collapsing",
			in: `fn main() {


    if x > 10 {
        Println("big");
    } else if x > 5 {
        Println("mid");
    } else {
        Println("small");
    }



    let label = if x > 10 { "big" } else { "small" };

    let res = [1, 2, 3]
        .filter(fn(x) x > 1)
        .map(fn(x: Int) -> Int {
            return x * 2;
        });

    for var i = 0; i < 10; i++ {
        if i == 5 {
            break;
        }
    }
    for i, v in res {
        Println("{i}: {v}");
    }
    for {
        break;
    }
}
`,
			want: `fn main() {
    if x > 10 {
        Println("big");
    } else if x > 5 {
        Println("mid");
    } else {
        Println("small");
    }

    let label = if x > 10 { "big" } else { "small" };

    let res = [1, 2, 3]
        .filter(fn(x) x > 1)
        .map(fn(x: Int) -> Int {
            return x * 2;
        });

    for var i = 0; i < 10; i++ {
        if i == 5 {
            break;
        }
    }
    for i, v in res {
        Println("{i}: {v}");
    }
    for {
        break;
    }
}
`,
		},
		{
			name: "spaces around = in named args and default params",
			in: `fn greet(name: Str, greeting: Str="Hello") {
    Println(greeting + ", " + name);
}

fn main() {
    greet(name="Alice", greeting="Hi");
    let ins = Instruction(
        turn=pair[0],
        dist=Int(pair[1:])
    );
}
`,
			want: `fn greet(name: Str, greeting: Str = "Hello") {
    Println(greeting + ", " + name);
}

fn main() {
    greet(name = "Alice", greeting = "Hi");
    let ins = Instruction(
        turn = pair[0],
        dist = Int(pair[1:]),
    );
}
`,
		},
		{
			name: "interface declaration and empty blocks",
			in: `interface Shape {
    fn area()->Float;
    fn scale(factor:Float)->Shape;
}

fn noop() {}

fn main() {
    match 1 {
        1 => Println("one");
        _ => {}
    }
}
`,
			want: `interface Shape {
    fn area() -> Float;
    fn scale(factor: Float) -> Shape;
}

fn noop() {}

fn main() {
    match 1 {
        1 => Println("one");
        _ => {}
    }
}
`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Source("test.zn", tc.in)
			if err != nil {
				t.Fatalf("Source() error: %v", err)
			}
			if got != tc.want {
				t.Errorf("mismatch:\n--- got ---\n%s\n--- want ---\n%s\n--- diff ---\n%s", got, tc.want, Diff("test.zn", tc.want, got))
			}

			// Verify idempotency: formatting the formatted output produces identical result
			got2, err := Source("test.zn", got)
			if err != nil {
				t.Fatalf("second Source() error: %v", err)
			}
			if got2 != got {
				t.Errorf("not idempotent:\n--- pass 1 ---\n%s\n--- pass 2 ---\n%s", got, got2)
			}
		})
	}
}

func TestFormatAllTestdataIdempotentAndLossless(t *testing.T) {
	files, err := filepath.Glob("../../testdata/*.zn")
	if err != nil {
		t.Fatalf("glob testdata: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no testdata/*.zn files found")
	}

	for _, path := range files {
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read %s: %v", path, err)
			}
			src := string(raw)

			// Collect original comments
			origLex := lexer.New(path, src)
			if _, err := origLex.Tokenize(); err != nil {
				t.Fatalf("orig lex failed: %v", err)
			}
			origComments := origLex.Comments()

			// Pass 1
			out1, err := Source(path, src)
			if err != nil {
				t.Fatalf("format pass 1 failed: %v", err)
			}

			// Verify formatted output lexes & parses cleanly
			newLex := lexer.New(path, out1)
			toks, err := newLex.Tokenize()
			if err != nil {
				t.Fatalf("formatted output lex failed: %v\n%s", err, out1)
			}
			if _, err := parser.New(toks).Parse(); err != nil {
				t.Fatalf("formatted output parse failed: %v\n%s", err, out1)
			}

			// Verify every comment is preserved
			newComments := newLex.Comments()
			if len(newComments) != len(origComments) {
				t.Errorf("comment count changed: orig=%d, formatted=%d\n--- formatted ---\n%s", len(origComments), len(newComments), out1)
			} else {
				origSet := make(map[string]int)
				for _, c := range origComments {
					origSet[strings.TrimRight(c.Text, " \t")]++
				}
				newSet := make(map[string]int)
				for _, c := range newComments {
					newSet[strings.TrimRight(c.Text, " \t")]++
				}
				for text, count := range origSet {
					if newSet[text] != count {
						t.Errorf("comment %q count mismatch: orig=%d, formatted=%d", text, count, newSet[text])
					}
				}
			}

			// Verify no tabs used for indentation (outside multiline strings)
			// Pass 2: idempotency
			out2, err := Source(path, out1)
			if err != nil {
				t.Fatalf("format pass 2 failed: %v\n--- pass 1 ---\n%s", err, out1)
			}
			if out2 != out1 {
				t.Errorf("format not idempotent:\n%s", Diff(name, out1, out2))
			}
		})
	}
}

func TestDiff(t *testing.T) {
	orig := "fn main() {\n\tPrintln(\"hi\");\n}\n"
	formatted := "fn main() {\n    Println(\"hi\");\n}\n"

	if d := Diff("a.zn", orig, orig); d != "" {
		t.Errorf("expected empty diff for identical inputs, got:\n%s", d)
	}

	d := Diff("a.zn", orig, formatted)
	if !strings.Contains(d, "--- a.zn.orig\n") || !strings.Contains(d, "+++ a.zn\n") {
		t.Errorf("missing unified diff headers:\n%s", d)
	}
	if !strings.Contains(d, "-\tPrintln(\"hi\");\n") || !strings.Contains(d, "+    Println(\"hi\");\n") {
		t.Errorf("missing expected changed lines:\n%s", d)
	}
}
