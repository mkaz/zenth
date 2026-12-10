package codegen

import (
	"strings"
	"testing"

	"github.com/mkaz/zenth/pkg/checker"
	"github.com/mkaz/zenth/pkg/lexer"
	"github.com/mkaz/zenth/pkg/parser"
)

// helper: lex → parse → check → generate, fail on error
func generate(t *testing.T, src string) string {
	t.Helper()
	l := lexer.New("test.zn", src)
	tokens, err := l.Tokenize()
	if err != nil {
		t.Fatalf("lex error: %v", err)
	}
	p := parser.New(tokens)
	prog, err := p.Parse()
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	ch := checker.New()
	if err := ch.Check(prog); err != nil {
		t.Fatalf("check error: %v", err)
	}
	g := New()
	return g.Generate(prog)
}

// helper: assert that generated Go code contains a substring
func assertContains(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("expected output to contain %q, got:\n%s", want, got)
	}
}

// helper: assert that generated Go code does NOT contain a substring
func assertNotContains(t *testing.T, got, notWant string) {
	t.Helper()
	if strings.Contains(got, notWant) {
		t.Errorf("expected output to NOT contain %q, got:\n%s", notWant, got)
	}
}

// ---------- Package and Imports ----------

func TestPackageMain(t *testing.T) {
	out := generate(t, `fn main() { Println("hello"); }`)
	assertContains(t, out, "package main")
}

func TestImportFmt(t *testing.T) {
	out := generate(t, `fn main() { Println("hello"); }`)
	assertContains(t, out, `"fmt"`)
}

func TestImportModule(t *testing.T) {
	out := generate(t, `import "strings"; fn main() { let x = strings.contains("hello", "ell"); }`)
	assertContains(t, out, `"strings"`)
}

func TestImportAlias(t *testing.T) {
	out := generate(t, `import "strings" as s; fn main() { let x = s.contains("hello", "ell"); }`)
	assertContains(t, out, `"strings"`)
}

func TestMapImportPathIO(t *testing.T) {
	got := mapImportPath("io")
	if got != "io" {
		t.Fatalf("mapImportPath(\"io\") = %q, want %q", got, "io")
	}
}

// ---------- Function Declarations ----------

func TestFnMain(t *testing.T) {
	out := generate(t, `fn main() { Println("hello"); }`)
	assertContains(t, out, "func main()")
	assertContains(t, out, `fmt.Println("hello")`)
}

func TestFnWithReturn(t *testing.T) {
	out := generate(t, `fn add(a: Int, b: Int) -> Int { return a + b; } fn main() { Println(Str(add(1, 2))); }`)
	assertContains(t, out, "func add(a int, b int) int")
	assertContains(t, out, "return a + b")
}

func TestFnNoParams(t *testing.T) {
	out := generate(t, `fn greet() { Println("hi"); } fn main() { greet(); }`)
	assertContains(t, out, "func greet()")
}

func TestFnMultipleParams(t *testing.T) {
	out := generate(t, `fn calc(a: Int, b: Int, c: Int) -> Int { return a + b + c; } fn main() { Println(Str(calc(1, 2, 3))); }`)
	assertContains(t, out, "func calc(a int, b int, c int) int")
}

// ---------- Variable Declarations ----------

func TestLetDecl(t *testing.T) {
	out := generate(t, `fn main() { let x = 5; Println(Str(x)); }`)
	assertContains(t, out, "x := 5")
}

func TestLetDeclWithType(t *testing.T) {
	out := generate(t, `fn main() { let x: Int = 5; Println(Str(x)); }`)
	assertContains(t, out, "x")
	assertContains(t, out, "5")
}

func TestVarDecl(t *testing.T) {
	out := generate(t, `fn main() { var x = 5; x = 10; Println(Str(x)); }`)
	assertContains(t, out, "x := 5")
	assertContains(t, out, "x = 10")
}

func TestConstDecl(t *testing.T) {
	out := generate(t, `fn main() { const pi = 3.14; Println(Str(pi)); }`)
	assertContains(t, out, "pi := 3.14")
}

// ---------- Object Declarations ----------

func TestObjDecl(t *testing.T) {
	src := `
		obj Point {
			x: Float;
			y: Float;
		}
		fn main() {
			let p = Point(x=1.0, y=2.0);
			Println(Str(p.x));
		}
	`
	out := generate(t, src)
	assertContains(t, out, "type Point struct")
	assertContains(t, out, "X float64")
	assertContains(t, out, "Y float64")
}

func TestObjMethod(t *testing.T) {
	src := `
		obj Rect {
			w: Float;
			h: Float;

			fn area() -> Float {
				return self.w * self.h;
			}
		}
		fn main() {
			let r = Rect(w=3.0, h=4.0);
			Println(Str(r.area()));
		}
	`
	out := generate(t, src)
	assertContains(t, out, "func (self Rect) Area() float64")
	assertContains(t, out, "self.W * self.H")
}

func TestObjMutatingMethod(t *testing.T) {
	src := `
		obj Counter {
			n: Int;

			fn get() -> Int {
				return self.n;
			}

			fn inc() {
				self.n += 1;
			}

			fn inc_and_copy() -> Counter {
				self.inc();
				return self;
			}
		}
		fn main() {
			var c = Counter(n=0);
			let snap = c.inc_and_copy();
			Println(Str(snap.get()));
		}
	`
	out := generate(t, src)
	assertContains(t, out, "func (self Counter) Get() int")
	assertContains(t, out, "func (self *Counter) Inc()")
	assertContains(t, out, "func (self *Counter) Inc_and_copy() Counter")
	assertContains(t, out, "return (*self)")
}

// ---------- Enum Declarations ----------

func TestEnumDecl(t *testing.T) {
	src := `
		enum Color {
			Red;
			Green;
			Blue;
		}
		fn main() {
			let c = Color.Red;
			Println(Str(c));
		}
	`
	out := generate(t, src)
	assertContains(t, out, "type Color string")
	assertContains(t, out, `Color_Red Color = "Red"`)
	assertContains(t, out, `Color_Green Color = "Green"`)
	assertContains(t, out, `Color_Blue Color = "Blue"`)
}

// ---------- Control Flow ----------

func TestIfStmt(t *testing.T) {
	src := `fn main() { let x = 5; if x > 0 { Println("pos"); } else { Println("neg"); } }`
	out := generate(t, src)
	assertContains(t, out, "if x > 0")
	assertContains(t, out, "} else {")
}

func TestIfElseIfStmt(t *testing.T) {
	src := `fn main() { let x = 5; if x > 10 { Println("big"); } else if x > 3 { Println("med"); } else { Println("sm"); } }`
	out := generate(t, src)
	assertContains(t, out, "if x > 10")
	assertContains(t, out, "} else if x > 3")
	assertContains(t, out, "} else {")
}

func TestForCStyle(t *testing.T) {
	src := `fn main() { for var i = 0; i < 5; i++ { Println(Str(i)); } }`
	out := generate(t, src)
	assertContains(t, out, "for i := 0; i < 5; i++")
}

func TestForWhileStyle(t *testing.T) {
	src := `fn main() { var running = true; for running { running = false; } }`
	out := generate(t, src)
	assertContains(t, out, "for running")
}

func TestForInfinite(t *testing.T) {
	src := `fn main() { for { break; } }`
	out := generate(t, src)
	assertContains(t, out, "for {")
	assertContains(t, out, "break")
}

func TestForIn(t *testing.T) {
	src := `fn main() { let items = [1, 2, 3]; for item in items { Println(Str(item)); } }`
	out := generate(t, src)
	assertContains(t, out, "for _, item := range items")
}

func TestForInWithIndex(t *testing.T) {
	src := `fn main() { let items = [1, 2, 3]; for i, item in items { Println(Str(i)); } }`
	out := generate(t, src)
	assertContains(t, out, "for i, item := range items")
}

func TestMatchStmt(t *testing.T) {
	src := `fn main() { let x = 1; match x { 1 => Println("one"); 2 => Println("two"); _ => Println("other"); } }`
	out := generate(t, src)
	assertContains(t, out, "switch x")
	assertContains(t, out, "case 1:")
	assertContains(t, out, "case 2:")
	assertContains(t, out, "default:")
}

func TestLoopStmt(t *testing.T) {
	src := `fn main() { loop 3 { Println("hi"); } }`
	out := generate(t, src)
	assertContains(t, out, "< 3")
}

// ---------- Expressions ----------

func TestBinaryExpr(t *testing.T) {
	src := `fn main() { let x = 2 + 3; Println(Str(x)); }`
	out := generate(t, src)
	assertContains(t, out, "2 + 3")
}

func TestBinaryMul(t *testing.T) {
	src := `fn main() { let x = 4 * 5; Println(Str(x)); }`
	out := generate(t, src)
	assertContains(t, out, "4 * 5")
}

func TestSetFromArrayCodegen(t *testing.T) {
	src := `fn main() { let words = ["a", "b", "a"]; let uniq = Set(words); Println(Str(Len(uniq))); }`
	out := generate(t, src)
	assertContains(t, out, "func() map[string]struct{}")
	assertContains(t, out, "for _, _item")
	assertContains(t, out, "= struct{}{}")
}

func TestUnaryNeg(t *testing.T) {
	src := `fn main() { let x = -5; Println(Str(x)); }`
	out := generate(t, src)
	assertContains(t, out, "-5")
}

func TestBooleanLogic(t *testing.T) {
	src := `fn main() { let a = true; let b = false; let c = a && b; let d = a || b; Println(Str(c)); Println(Str(d)); }`
	out := generate(t, src)
	assertContains(t, out, "a && b")
	assertContains(t, out, "a || b")
}

func TestStringConcat(t *testing.T) {
	src := `fn main() { let x = "hello" + " " + "world"; Println(x); }`
	out := generate(t, src)
	assertContains(t, out, `"hello" + " " + "world"`)
}

func TestComparisonOps(t *testing.T) {
	src := `fn main() { let a = 1 < 2; let b = 3 >= 2; let c = 1 == 1; let d = 1 != 2; Println(Str(a)); Println(Str(b)); Println(Str(c)); Println(Str(d)); }`
	out := generate(t, src)
	assertContains(t, out, "1 < 2")
	assertContains(t, out, "3 >= 2")
	assertContains(t, out, "1 == 1")
	assertContains(t, out, "1 != 2")
}

// ---------- Built-in Functions ----------

func TestPrintln(t *testing.T) {
	out := generate(t, `fn main() { Println("hello"); }`)
	assertContains(t, out, `fmt.Println("hello")`)
}

func TestPrint(t *testing.T) {
	out := generate(t, `fn main() { Print("hello"); }`)
	assertContains(t, out, `fmt.Print("hello")`)
}

func TestLen(t *testing.T) {
	src := `fn main() { let xs = [1, 2, 3]; let n = Len(xs); Println(Str(n)); }`
	out := generate(t, src)
	assertContains(t, out, "len(xs)")
}

func TestStrConversion(t *testing.T) {
	src := `fn main() { let x = 42; Println(Str(x)); }`
	out := generate(t, src)
	assertContains(t, out, "fmt.Sprint(x)")
}

// ---------- Array Literal ----------

func TestArrayLiteral(t *testing.T) {
	src := `fn main() { let xs = [1, 2, 3]; Println(Str(Len(xs))); }`
	out := generate(t, src)
	assertContains(t, out, "[]int{1, 2, 3}")
}

func TestEmptyArrayWithType(t *testing.T) {
	src := `fn main() { let xs: Array(Int) = []; Println(Str(Len(xs))); }`
	out := generate(t, src)
	assertContains(t, out, "[]int{}")
}

// ---------- String Interpolation ----------

func TestInterpString(t *testing.T) {
	src := `fn main() { let name = "world"; Println("hello {name}"); }`
	out := generate(t, src)
	assertContains(t, out, "fmt.Sprintf")
	assertContains(t, out, "name")
}

// ---------- Return Statement ----------

func TestReturnValue(t *testing.T) {
	src := `fn double(x: Int) -> Int { return x * 2; } fn main() { Println(Str(double(5))); }`
	out := generate(t, src)
	assertContains(t, out, "return x * 2")
}

func TestReturnBare(t *testing.T) {
	src := `fn noop() { return; } fn main() { noop(); }`
	out := generate(t, src)
	assertContains(t, out, "return")
}

// ---------- Assignment ----------

func TestAssignment(t *testing.T) {
	src := `fn main() { var x = 0; x = 42; Println(Str(x)); }`
	out := generate(t, src)
	assertContains(t, out, "x = 42")
}

func TestCompoundAssign(t *testing.T) {
	src := `fn main() { var x = 10; x += 5; x -= 2; x *= 3; x /= 2; Println(Str(x)); }`
	out := generate(t, src)
	assertContains(t, out, "x += 5")
	assertContains(t, out, "x -= 2")
	assertContains(t, out, "x *= 3")
	assertContains(t, out, "x /= 2")
}

func TestIncDec(t *testing.T) {
	src := `fn main() { var x = 0; x++; x--; Println(Str(x)); }`
	out := generate(t, src)
	assertContains(t, out, "x++")
	assertContains(t, out, "x--")
}

// ---------- Break and Continue ----------

func TestBreakContinue(t *testing.T) {
	src := `fn main() { for var i = 0; i < 10; i++ { if i == 5 { break; } if i == 3 { continue; } Println(Str(i)); } }`
	out := generate(t, src)
	assertContains(t, out, "break")
	assertContains(t, out, "continue")
}

// ---------- Object Constructor ----------

func TestObjConstructor(t *testing.T) {
	src := `
		obj Point {
			x: Float;
			y: Float;
		}
		fn main() {
			let p = Point(x=1.0, y=2.0);
			Println(Str(p.x));
		}
	`
	out := generate(t, src)
	assertContains(t, out, "Point{")
	assertNotContains(t, out, "&Point{")
	assertContains(t, out, "X: 1.0")
	assertContains(t, out, "Y: 2.0")
}

// ---------- Field Access ----------

func TestFieldAccess(t *testing.T) {
	src := `
		obj Point {
			x: Float;
			y: Float;
		}
		fn main() {
			let p = Point(x=1.0, y=2.0);
			Println(Str(p.x));
		}
	`
	out := generate(t, src)
	assertContains(t, out, "p.X")
}

// ---------- Index Access ----------

func TestIndexAccess(t *testing.T) {
	src := `fn main() { let xs = [10, 20, 30]; let v = xs[1]; Println(Str(v)); }`
	out := generate(t, src)
	assertContains(t, out, "xs[1]")
}

// ---------- Slice Expression ----------

func TestSliceExpr(t *testing.T) {
	src := `fn main() { let xs = [1, 2, 3, 4, 5]; let ys = xs[1:3]; Println(Str(Len(ys))); }`
	out := generate(t, src)
	assertContains(t, out, "xs[1:3]")
}

// ---------- Bool Literals ----------

func TestBoolLiterals(t *testing.T) {
	src := `fn main() { let a = true; let b = false; Println(Str(a)); Println(Str(b)); }`
	out := generate(t, src)
	assertContains(t, out, "true")
	assertContains(t, out, "false")
}

// ---------- Obj String Method ----------

func TestObjAutoString(t *testing.T) {
	src := `
		obj Point {
			x: Float;
			y: Float;
		}
		fn main() {
			let p = Point(x=1.0, y=2.0);
			Println(Str(p));
		}
	`
	out := generate(t, src)
	// Auto-generated String() method uses a value receiver
	assertContains(t, out, "func (self Point) String() string")
}

// ---------- Interface Declarations ----------

func TestInterfaceDecl(t *testing.T) {
	src := `
		interface Greeter {
			fn greet() -> Str;
		}
		fn main() { Println("hi"); }
	`
	out := generate(t, src)
	assertContains(t, out, "type Greeter interface")
	assertContains(t, out, "Greet() string")
}

// ---------- Type Alias ----------

func TestTypeAlias(t *testing.T) {
	src := `
		type ID = Int;
		fn main() {
			let x: ID = 42;
			Println(Str(x));
		}
	`
	out := generate(t, src)
	// Type alias should resolve during codegen; the variable should use the underlying type
	assertContains(t, out, "42")
}

// ---------- Multiple Functions ----------

func TestMultipleFunctions(t *testing.T) {
	src := `
		fn square(x: Int) -> Int { return x * x; }
		fn main() { Println(Str(square(4))); }
	`
	out := generate(t, src)
	assertContains(t, out, "func square(x int) int")
	assertContains(t, out, "func main()")
}

// ---------- Nested Control Flow ----------

func TestNestedIfInFor(t *testing.T) {
	src := `
		fn main() {
			for var i = 0; i < 10; i++ {
				if i > 5 {
					Println("big");
				} else {
					Println("small");
				}
			}
		}
	`
	out := generate(t, src)
	assertContains(t, out, "for i := 0; i < 10; i++")
	assertContains(t, out, "if i > 5")
}

// ---------- Default Parameter Values ----------

func TestDefaultParams(t *testing.T) {
	src := `
		fn greet(name: Str = "world") -> Str {
			return "hello " + name;
		}
		fn main() {
			Println(greet());
		}
	`
	out := generate(t, src)
	assertContains(t, out, "func greet(name string) string")
}

// ---------- Empty Main ----------

func TestEmptyMain(t *testing.T) {
	out := generate(t, `fn main() {}`)
	assertContains(t, out, "func main()")
	assertContains(t, out, "package main")
}

// ---------- Modulo Operator ----------

func TestModuloOp(t *testing.T) {
	src := `fn main() { let x = 10 % 3; Println(Str(x)); }`
	out := generate(t, src)
	assertContains(t, out, "10 % 3")
}

// ---------- Enum with Explicit Values ----------

func TestEnumExplicitValues(t *testing.T) {
	src := `
		enum Status {
			Active = "active";
			Inactive = "inactive";
		}
		fn main() {
			let s = Status.Active;
			Println(Str(s));
		}
	`
	out := generate(t, src)
	assertContains(t, out, `Status_Active Status = "active"`)
	assertContains(t, out, `Status_Inactive Status = "inactive"`)
}

// ---------- Obj with Default Fields ----------

func TestObjDefaultField(t *testing.T) {
	src := `
		obj Config {
			debug: Bool = false;
			name: Str = "default";
		}
		fn main() {
			let c = Config();
			Println(Str(c.debug));
		}
	`
	out := generate(t, src)
	assertContains(t, out, "type Config struct")
}

// ---------- Unused Variable Suppression ----------

func TestLetUnusedSuppression(t *testing.T) {
	// let bindings generate _ = name to suppress Go unused-variable errors
	src := `fn main() { let x = 5; Println(Str(x)); }`
	out := generate(t, src)
	assertContains(t, out, "_ = x")
}

// ---------- Enum String Method ----------

func TestEnumStringMethod(t *testing.T) {
	src := `
		enum Dir { Up; Down; }
		fn main() {
			let d = Dir.Up;
			Println(Str(d));
		}
	`
	out := generate(t, src)
	assertContains(t, out, "func (e Dir) String() string")
	assertContains(t, out, "return string(e)")
}

// ---------- Str.lines(), Str.chars(), .is_empty(), zenth_str_index ----------

func TestStrLinesCodegen(t *testing.T) {
	src := `fn main() { let ls = "a\nb".lines(); Println(Str(ls.length())); }`
	out := generate(t, src)
	assertContains(t, out, `"strings"`)
	assertContains(t, out, `zenth_str_lines("a\nb")`)
	assertContains(t, out, "func zenth_str_lines(s string) []string")
}

func TestStrCharsCodegen(t *testing.T) {
	src := `fn main() { let cs = "hi".chars(); Println(Str(cs.length())); }`
	out := generate(t, src)
	assertContains(t, out, `"strings"`)
	assertContains(t, out, `strings.Split("hi", "")`)
}

func TestIsEmptyStrAndArrayCodegen(t *testing.T) {
	src := `
		fn main() {
			let s = "";
			let a: Array(Int) = [];
			Println(Str(s.is_empty()));
			Println(Str(a.is_empty()));
		}
	`
	out := generate(t, src)
	assertContains(t, out, "(len(s) == 0)")
	assertContains(t, out, "(len(a) == 0)")
}

func TestStrIndexNoRuneSliceAlloc(t *testing.T) {
	src := `fn main() { let s = "hello"; Println(s[1]); }`
	out := generate(t, src)
	assertContains(t, out, `"unicode/utf8"`)
	assertContains(t, out, "func zenth_str_index(s string, i int) string")
	assertContains(t, out, "utf8.DecodeRuneInString")
	assertNotContains(t, out, "[]rune(s)")
}

func TestRangeSingleArg(t *testing.T) {
	src := `fn main() { let r = Range(5); Println(Str(Len(r))); }`
	out := generate(t, src)
	assertContains(t, out, "ZenthRange{Start: 0, End: 5, Step: 1, Inclusive: false}")
}

func TestArrayAndRangeAnyAllFindCodegen(t *testing.T) {
	t.Run("array any only emits zenth_any", func(t *testing.T) {
		src := `fn main() { let _ = [1, 2, 3].any(fn(x) x > 2); }`
		out := generate(t, src)
		assertContains(t, out, "func zenth_any[T any]")
		assertNotContains(t, out, "func zenth_all[T any]")
		assertNotContains(t, out, "func zenth_find[T any]")
	})

	t.Run("array all only emits zenth_all", func(t *testing.T) {
		src := `fn main() { let _ = [1, 2, 3].all(fn(x) x > 0); }`
		out := generate(t, src)
		assertContains(t, out, "func zenth_all[T any]")
		assertNotContains(t, out, "func zenth_any[T any]")
		assertNotContains(t, out, "func zenth_find[T any]")
	})

	t.Run("array find only emits zenth_find", func(t *testing.T) {
		src := `fn main() { let (v, ok) = [1, 2, 3].find(fn(x) x > 1); Println(Str(v) + Str(ok)); }`
		out := generate(t, src)
		assertContains(t, out, "func zenth_find[T any]")
		assertNotContains(t, out, "func zenth_any[T any]")
		assertNotContains(t, out, "func zenth_all[T any]")
	})

	t.Run("range methods emit only used ZenthRange methods", func(t *testing.T) {
		src := `fn main() { let _ = Range(1, 10).any(fn(x) x == 5); let (v, ok) = Rangei(1, 5).find(fn(x) x == 5); Println(Str(v) + Str(ok)); }`
		out := generate(t, src)
		assertContains(t, out, "func (r ZenthRange) Any(f func(int) bool) bool")
		assertContains(t, out, "func (r ZenthRange) Find(f func(int) bool) []interface{}")
		assertNotContains(t, out, "func (r ZenthRange) All(f func(int) bool) bool")
	})
}

func generateTestMode(t *testing.T, src string, testNames []string) string {
	t.Helper()
	l := lexer.New("test.zn", src)
	tokens, err := l.Tokenize()
	if err != nil {
		t.Fatalf("lex error: %v", err)
	}
	p := parser.New(tokens)
	prog, err := p.Parse()
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	ch := checker.New()
	if err := ch.Check(prog); err != nil {
		t.Fatalf("check error: %v", err)
	}
	gen := New()
	gen.TestMode = true
	gen.TestFunctions = testNames
	return gen.Generate(prog)
}

func TestInlineTestFunctionsCodegen(t *testing.T) {
	t.Run("normal build omits test_* functions and test-only imports and helpers", func(t *testing.T) {
		src := `
			import "math";
			fn add(a: Int, b: Int) -> Int { return a + b; }
			fn main() { Println(Str(add(1, 2))); }
			fn test_add() {
				AssertEq(add(2, 3), 5);
				let _ = math.sqrt(4.0);
			}
		`
		out := generate(t, src)
		assertContains(t, out, "func add(")
		assertContains(t, out, "func main()")
		assertNotContains(t, out, "func test_add")
		assertNotContains(t, out, "zenth_assert_eq")
		assertNotContains(t, out, `"math"`)
	})

	t.Run("normal build keeps imports still used outside test_*", func(t *testing.T) {
		src := `
			import "math";
			fn main() { let _ = math.sqrt(9.0); }
			fn test_sqrt() { let _ = math.sqrt(4.0); Assert(true); }
		`
		out := generate(t, src)
		assertContains(t, out, `"math"`)
		assertNotContains(t, out, "func test_sqrt")
	})

	t.Run("normal build keeps obj methods starting with test_", func(t *testing.T) {
		src := `
			obj Checker {
				ok: Bool;
				fn test_valid() -> Bool { return self.ok; }
			}
			fn main() {
				let c = Checker(ok=true);
				Println(Str(c.test_valid()));
			}
		`
		out := generate(t, src)
		assertContains(t, out, "Test_valid()")
	})

	t.Run("test mode omits user main and emits test harness", func(t *testing.T) {
		src := `
			import "math";
			fn add(a: Int, b: Int) -> Int { return a + b; }
			fn main() {
				let port = Args.flag(default=8080);
				let _ = math.sqrt(float(port));
				Println("user main should not run");
			}
			fn test_add() { AssertEq(add(2, 3), 5); }
		`
		// Use Float(port) for valid Zenth
		src = strings.ReplaceAll(src, "float(port)", "Float(port)")
		out := generateTestMode(t, src, []string{"test_add"})
		assertContains(t, out, "func add(")
		assertContains(t, out, "func test_add()")
		assertContains(t, out, "func main()")
		assertContains(t, out, "test_add()")
		assertNotContains(t, out, "user main should not run")
		assertNotContains(t, out, "flag.Parse()")
		assertNotContains(t, out, "_zflag_port")
		assertNotContains(t, out, `"math"`)
	})

	t.Run("test mode works with no other imports", func(t *testing.T) {
		src := `
			fn main() {}
			fn test_noop() { let x = 1 + 1; let _ = x; }
		`
		out := generateTestMode(t, src, []string{"test_noop"})
		assertContains(t, out, `"fmt"`)
		assertContains(t, out, `"os"`)
		assertContains(t, out, "func main()")
		assertContains(t, out, "test_noop()")
	})

	t.Run("test mode respects aliased fmt import", func(t *testing.T) {
		src := `
			import "fmt" as f;
			fn main() {}
			fn test_aliased() { f.println("hi"); }
		`
		out := generateTestMode(t, src, []string{"test_aliased"})
		assertContains(t, out, `f "fmt"`)
		assertContains(t, out, `{"test_aliased", test_aliased}`)
		assertContains(t, out, `f.Fprintf(_zorigStdout, "PASS %s\n", _ztc.name)`)
	})
}

func TestAssertMessageCodegen(t *testing.T) {
	src := `
		fn main() {
			Assert(true);
			Assert(1 < 2, "order check");
			AssertEq(3, 3);
			AssertEq(3, 3, "equality check");
		}
	`
	out := generate(t, src)
	assertContains(t, out, `zenth_assert(true, "test.zn", 3, "")`)
	assertContains(t, out, `zenth_assert(1 < 2, "test.zn", 4, "order check")`)
	assertContains(t, out, `zenth_assert_eq(3, 3, "test.zn", 5, "")`)
	assertContains(t, out, `zenth_assert_eq(3, 3, "test.zn", 6, "equality check")`)
}

func TestHashmapAliasTupleKeyAndLiteralsCodegen(t *testing.T) {
	src := `
		type Grid = Hashmap(Tuple(Int, Int), Str);
		fn main() {
			var g1 = Grid();
			var g2: Grid = {};
			let g3: Grid = {Tuple(0, 0): "#"};
			Println(Str(Len(g1)) + Str(Len(g2)) + Str(Len(g3)));
		}
	`
	out := generate(t, src)
	assertContains(t, out, "type ZenthTuple_int_int struct")
	assertContains(t, out, "type Grid = map[ZenthTuple_int_int]string")
	assertContains(t, out, "g1 := make(map[ZenthTuple_int_int]string)")
	assertContains(t, out, "var g2 map[ZenthTuple_int_int]string = map[ZenthTuple_int_int]string{}")
	assertContains(t, out, `map[ZenthTuple_int_int]string{zenth_to_ZenthTuple_int_int([]interface{}{0, 0}): "#"}`)
	assertNotContains(t, out, "map[[]interface{}]")
}

func TestInOperatorAndContainsCodegen(t *testing.T) {
	src := `
		fn main() {
			let s = "hello";
			let r = Range(0, 10);
			let a = [1, 2, 3];
			let t = [(0, 1), (1, 0)];
			var m = Hashmap(Str, Int);
			var set = Set((Int, Int));
			let _ = "he" in s;
			let _ = "xy" not in s;
			let _ = 5 in r;
			let _ = 2 in a;
			let _ = (0, 1) in t;
			let _ = "k" in m;
			let _ = (1, 2) not in set;
			let _ = a.contains(2);
			let _ = t.contains((0, 1));
			let _ = m.contains("k");
			let _ = set.contains((1, 2));
		}
	`
	out := generate(t, src)
	assertContains(t, out, `strings.Contains(s, "he")`)
	assertContains(t, out, `!strings.Contains(s, "xy")`)
	assertContains(t, out, `(r).Contains(5)`)
	assertContains(t, out, `zenth_contains(a, 2)`)
	assertContains(t, out, `zenth_contains_deep(t, []interface{}{0, 1})`)
	assertContains(t, out, `zenth_hashmap_contains(m, "k")`)
	assertContains(t, out, `!zenth_set_contains(set, zenth_to_ZenthTuple_int_int([]interface{}{1, 2}))`)
}

func TestSetInitElemsCodegen(t *testing.T) {
	src := `
		fn main() {
			var v1 = Set([(0, 0)]);
			var v2 = Set((0, 0));
			var v3 = Set(1, 2, 1);
			Println(Str(Len(v1)) + Str(Len(v2)) + Str(Len(v3)));
		}
	`
	out := generate(t, src)
	assertContains(t, out, "type ZenthTuple_int_int struct")
	assertContains(t, out, "zenth_to_ZenthTuple_int_int([]interface{}{0, 0})")
	assertContains(t, out, "make(map[int]struct{}, 3)")
}

func TestIntTrimWhitespaceCodegen(t *testing.T) {
	t.Run("Int scalar", func(t *testing.T) {
		out := generate(t, `fn main() { let n = Int("3\n"); let _ = n; }`)
		assertContains(t, out, `"strings"`)
		assertContains(t, out, `strconv.Atoi(strings.TrimSpace(x))`)
	})
	t.Run("Int with base", func(t *testing.T) {
		out := generate(t, `fn main() { let n = Int(" ff\n", 16); let _ = n; }`)
		assertContains(t, out, `"strings"`)
		assertContains(t, out, `"fmt"`)
		assertContains(t, out, `strconv.ParseInt(strings.TrimSpace(s), base, 64)`)
	})
	t.Run("slice to_int", func(t *testing.T) {
		out := generate(t, `fn main() { let ns = [" 1 ", "2\n"].to_int(); let _ = ns; }`)
		assertContains(t, out, `"strings"`)
		assertContains(t, out, `strconv.Atoi(strings.TrimSpace(v))`)
	})
}

func TestSetAddBoolCodegen(t *testing.T) {
	src := `
		fn main() {
			var visited = Set((0, 0));
			if !visited.add((1, 2)) {
				Println("dup");
			}
			var nums = Set(Int);
			nums.add(5);
		}
	`
	out := generate(t, src)
	assertContains(t, out, "func zenth_set_add[T comparable](s map[T]struct{}, elem T) bool")
	assertContains(t, out, "!zenth_set_add(visited, zenth_to_ZenthTuple_int_int([]interface{}{1, 2}))")
	assertContains(t, out, "zenth_set_add(nums, 5)")
}
