package checker

import (
	"strings"
	"testing"

	"github.com/mkaz/zenth/pkg/lexer"
	"github.com/mkaz/zenth/pkg/parser"
)

// check is a helper that lexes, parses, and type-checks a Zenth source string.
func check(src string) error {
	l := lexer.New("test.zn", src)
	tokens, err := l.Tokenize()
	if err != nil {
		return err
	}
	p := parser.New(tokens)
	prog, err := p.Parse()
	if err != nil {
		return err
	}
	c := New()
	return c.Check(prog)
}

// ---------------------------------------------------------------------------
// 1. TestScope — test scope.go directly
// ---------------------------------------------------------------------------

func TestScopeDefineAndLookup(t *testing.T) {
	s := NewScope(nil)
	sym := &Symbol{Name: "x", Type: TypeInt}
	if ok := s.Define(sym); !ok {
		t.Fatal("Define should return true for first definition")
	}
	got := s.Lookup("x")
	if got == nil {
		t.Fatal("Lookup should find defined symbol")
	}
	if got.Name != "x" || !got.Type.Equals(TypeInt) {
		t.Fatalf("Lookup returned wrong symbol: %+v", got)
	}
}

func TestScopeLookupUndefined(t *testing.T) {
	s := NewScope(nil)
	if got := s.Lookup("missing"); got != nil {
		t.Fatalf("Lookup should return nil for undefined name, got %+v", got)
	}
}

func TestScopeDuplicateDefine(t *testing.T) {
	s := NewScope(nil)
	s.Define(&Symbol{Name: "x", Type: TypeInt})
	if ok := s.Define(&Symbol{Name: "x", Type: TypeStr}); ok {
		t.Fatal("Define should return false for duplicate in same scope")
	}
}

func TestScopeNestedLookup(t *testing.T) {
	parent := NewScope(nil)
	parent.Define(&Symbol{Name: "x", Type: TypeInt})

	child := NewScope(parent)
	got := child.Lookup("x")
	if got == nil {
		t.Fatal("child scope should find parent symbol")
	}
	if !got.Type.Equals(TypeInt) {
		t.Fatalf("expected int, got %s", got.Type)
	}
}

func TestScopeShadowing(t *testing.T) {
	parent := NewScope(nil)
	parent.Define(&Symbol{Name: "x", Type: TypeInt})

	child := NewScope(parent)
	child.Define(&Symbol{Name: "x", Type: TypeStr})

	got := child.Lookup("x")
	if got == nil {
		t.Fatal("child scope should find shadowed symbol")
	}
	if !got.Type.Equals(TypeStr) {
		t.Fatalf("expected str (shadowed), got %s", got.Type)
	}

	// Parent should still see int
	parentGot := parent.Lookup("x")
	if !parentGot.Type.Equals(TypeInt) {
		t.Fatalf("parent should still have int, got %s", parentGot.Type)
	}
}

// ---------------------------------------------------------------------------
// 2. TestTypes — test types.go
// ---------------------------------------------------------------------------

func TestBuiltinTypeString(t *testing.T) {
	tests := []struct {
		typ  ZType
		want string
	}{
		{TypeInt, "Int"},
		{TypeFloat, "Float"},
		{TypeBool, "Bool"},
		{TypeStr, "Str"},
		{TypeByte, "Byte"},
		{TypeVoid, "void"},
		{TypeError, "error"},
		{TypeNil, "nil"},
		{TypeFile, "File"},
	}
	for _, tt := range tests {
		if got := tt.typ.String(); got != tt.want {
			t.Errorf("String() = %q, want %q", got, tt.want)
		}
	}
}

func TestObjTypeString(t *testing.T) {
	o := &ObjType{Name: "Point", Fields: map[string]ZType{"x": TypeFloat}}
	if got := o.String(); got != "Point" {
		t.Errorf("ObjType.String() = %q, want %q", got, "Point")
	}
}

func TestSliceTypeString(t *testing.T) {
	s := &SliceType{Elem: TypeInt}
	if got := s.String(); got != "[]Int" {
		t.Errorf("SliceType.String() = %q, want %q", got, "[]Int")
	}
}

func TestHashmapTypeString(t *testing.T) {
	h := &HashmapType{Key: TypeStr, Value: TypeInt}
	if got := h.String(); got != "hashmap[Str]Int" {
		t.Errorf("HashmapType.String() = %q, want %q", got, "hashmap[Str]Int")
	}
}

func TestSetTypeString(t *testing.T) {
	s := &SetType{Elem: TypeStr}
	if got := s.String(); got != "set(Str)" {
		t.Errorf("SetType.String() = %q, want %q", got, "set(Str)")
	}
}

func TestTupleTypeString(t *testing.T) {
	tests := []struct {
		name string
		typ  *TupleType
		want string
	}{
		{"empty", &TupleType{}, "tuple[]"},
		{"positional", &TupleType{Elems: []ZType{TypeInt, TypeStr}}, "tuple[Int, Str]"},
		{"named", &TupleType{Elems: []ZType{TypeInt, TypeStr}, Names: []string{"a", "b"}}, "tuple[a: Int, b: Str]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.typ.String(); got != tt.want {
				t.Errorf("TupleType.String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEnumTypeString(t *testing.T) {
	e := &EnumType{Name: "Color", Variants: map[string]string{"Red": "Red"}}
	if got := e.String(); got != "Color" {
		t.Errorf("EnumType.String() = %q, want %q", got, "Color")
	}
}

func TestFuncTypeString(t *testing.T) {
	f := &FuncType{Params: []ZType{TypeInt}, Returns: TypeStr}
	if got := f.String(); got != "Fn(...) -> Str" {
		t.Errorf("FuncType.String() = %q, want %q", got, "Fn(...) -> Str")
	}
}

// Equals tests

func TestBuiltinTypeEquals(t *testing.T) {
	if !TypeInt.Equals(TypeInt) {
		t.Error("int should equal int")
	}
	if TypeInt.Equals(TypeStr) {
		t.Error("int should not equal str")
	}
	if TypeInt.Equals(&ObjType{Name: "int"}) {
		t.Error("BuiltinType should not equal ObjType even with same name")
	}
}

func TestObjTypeEquals(t *testing.T) {
	a := &ObjType{Name: "Point"}
	b := &ObjType{Name: "Point"}
	c := &ObjType{Name: "Rect"}
	if !a.Equals(b) {
		t.Error("same-name ObjType should be equal")
	}
	if a.Equals(c) {
		t.Error("different-name ObjType should not be equal")
	}
	if a.Equals(TypeInt) {
		t.Error("ObjType should not equal BuiltinType")
	}
}

func TestSliceTypeEquals(t *testing.T) {
	a := &SliceType{Elem: TypeInt}
	b := &SliceType{Elem: TypeInt}
	c := &SliceType{Elem: TypeStr}
	if !a.Equals(b) {
		t.Error("[]int should equal []int")
	}
	if a.Equals(c) {
		t.Error("[]int should not equal []str")
	}
	if a.Equals(TypeInt) {
		t.Error("SliceType should not equal BuiltinType")
	}
}

func TestHashmapTypeEquals(t *testing.T) {
	a := &HashmapType{Key: TypeStr, Value: TypeInt}
	b := &HashmapType{Key: TypeStr, Value: TypeInt}
	c := &HashmapType{Key: TypeStr, Value: TypeStr}
	d := &HashmapType{Key: TypeInt, Value: TypeInt}
	if !a.Equals(b) {
		t.Error("same hashmap types should be equal")
	}
	if a.Equals(c) {
		t.Error("different value types should not be equal")
	}
	if a.Equals(d) {
		t.Error("different key types should not be equal")
	}
	if a.Equals(TypeInt) {
		t.Error("HashmapType should not equal BuiltinType")
	}
}

func TestSetTypeEquals(t *testing.T) {
	a := &SetType{Elem: TypeStr}
	b := &SetType{Elem: TypeStr}
	c := &SetType{Elem: TypeInt}
	if !a.Equals(b) {
		t.Error("set(str) should equal set(str)")
	}
	if a.Equals(c) {
		t.Error("set(str) should not equal set(int)")
	}
	if a.Equals(TypeStr) {
		t.Error("SetType should not equal BuiltinType")
	}
}

func TestTupleTypeEquals(t *testing.T) {
	positional := &TupleType{Elems: []ZType{TypeInt, TypeStr}}
	positional2 := &TupleType{Elems: []ZType{TypeInt, TypeStr}}
	named := &TupleType{Elems: []ZType{TypeInt, TypeStr}, Names: []string{"a", "b"}}
	namedDiffNames := &TupleType{Elems: []ZType{TypeInt, TypeStr}, Names: []string{"x", "y"}}
	diffElems := &TupleType{Elems: []ZType{TypeStr, TypeStr}}
	diffLen := &TupleType{Elems: []ZType{TypeInt}}

	if !positional.Equals(positional2) {
		t.Error("identical positional tuples should be equal")
	}
	if positional.Equals(named) {
		t.Error("positional vs named should not be equal")
	}
	if named.Equals(namedDiffNames) {
		t.Error("different names should not be equal")
	}
	if positional.Equals(diffElems) {
		t.Error("different element types should not be equal")
	}
	if positional.Equals(diffLen) {
		t.Error("different lengths should not be equal")
	}
	if positional.Equals(TypeInt) {
		t.Error("TupleType should not equal BuiltinType")
	}
}

func TestEnumTypeEquals(t *testing.T) {
	a := &EnumType{Name: "Color"}
	b := &EnumType{Name: "Color"}
	c := &EnumType{Name: "Size"}
	if !a.Equals(b) {
		t.Error("same-name EnumType should be equal")
	}
	if a.Equals(c) {
		t.Error("different-name EnumType should not be equal")
	}
	if a.Equals(TypeInt) {
		t.Error("EnumType should not equal BuiltinType")
	}
}

func TestFuncTypeEquals(t *testing.T) {
	a := &FuncType{Params: []ZType{TypeInt}, Returns: TypeStr}
	b := &FuncType{Params: []ZType{TypeInt}, Returns: TypeStr}
	diffParams := &FuncType{Params: []ZType{TypeStr}, Returns: TypeStr}
	diffParamCount := &FuncType{Params: []ZType{TypeInt, TypeInt}, Returns: TypeStr}
	diffReturn := &FuncType{Params: []ZType{TypeInt}, Returns: TypeInt}

	if !a.Equals(b) {
		t.Error("identical FuncTypes should be equal")
	}
	if a.Equals(diffParams) {
		t.Error("different param types should not be equal")
	}
	if a.Equals(diffParamCount) {
		t.Error("different param counts should not be equal")
	}
	if a.Equals(diffReturn) {
		t.Error("different return types should not be equal")
	}
	if a.Equals(TypeInt) {
		t.Error("FuncType should not equal BuiltinType")
	}
}

// LookupBuiltinType

func TestLookupBuiltinType(t *testing.T) {
	known := map[string]ZType{
		"Int":   TypeInt,
		"Float": TypeFloat,
		"Bool":  TypeBool,
		"Str":   TypeStr,
		"Byte":  TypeByte,
		"error": TypeError,
	}
	for name, want := range known {
		got := LookupBuiltinType(name)
		if got != want {
			t.Errorf("LookupBuiltinType(%q) = %v, want %v", name, got, want)
		}
	}
	if got := LookupBuiltinType("nonexistent"); got != nil {
		t.Errorf("LookupBuiltinType(\"nonexistent\") = %v, want nil", got)
	}
}

func TestSetFromArrayCheck(t *testing.T) {
	src := `
		fn main() {
			let words = ["a", "b", "a"];
			let uniq = Set(words);
			Assert(uniq.contains("a"));
		}
	`
	if err := check(src); err != nil {
		t.Fatalf("check failed: %v", err)
	}
}

func TestSetInitCheck(t *testing.T) {
	valid := []struct {
		name string
		src  string
	}{
		{"single int var", `fn main() { let n = 1; let s = Set(n); Assert(1 in s); }`},
		{"multiple ints", `fn main() { let s = Set(1, 2, 3, 2); Assert(2 in s); }`},
		{"single tuple literal", `fn main() { var v = Set((0, 0)); v.add((1, 0)); Assert((0, 0) in v); }`},
		{"array literal of tuples", `fn main() { var v = Set([(0, 0)]); v.add((1, 0)); Assert((0, 0) in v); }`},
		{"multiple tuples", `fn main() { let v = Set((0, 0), (1, 0)); Assert((1, 0) in v); }`},
		{"Tuple() constructor elem", `fn main() { let v = Set(Tuple(0, 0)); Assert((0, 0) in v); }`},
		{"obj elements", `obj Pt { x: Int; y: Int; } fn main() { let s = Set(Pt(x=0, y=0), Pt(x=1, y=2)); Assert(Pt(x=0, y=0) in s); }`},
		{"set type alias with elements", `type Visited = Set((Int, Int)); fn main() { let v1 = Visited((0, 0)); let v2 = Visited((0, 0), (1, 1)); Assert((0, 0) in v1 && (1, 1) in v2); }`},
	}
	for _, tc := range valid {
		t.Run(tc.name, func(t *testing.T) {
			if err := check(tc.src); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	invalid := []struct {
		name    string
		src     string
		wantErr string
	}{
		{"zero args", `fn main() { let _ = Set(); }`, "Set() expects at least 1 argument"},
		{"empty array literal", `fn main() { let _ = Set([]); }`, "cannot infer element type for empty Set([])"},
		{"mismatched element types", `fn main() { let _ = Set(1, "two"); }`, "Set() element type mismatch"},
		{"mixed type ref and element", `fn main() { let _ = Set(Int, 1); }`, "Set() cannot mix type arguments with elements"},
		{"named arg", `fn main() { let _ = Set(x=1); }`, "Set() does not accept named argument"},
		{"non-comparable obj elem", `obj Bag { items: Array(Int); } fn main() { let _ = Set(Bag(items=[1])); }`, "Set() requires comparable element type"},
		{"non-comparable tuple elem", `fn main() { let _ = Set((0, [1, 2])); }`, "requires all tuple elements to be comparable"},
		{"non-comparable array args", `fn main() { let _ = Set([1], [2]); }`, "Set() requires comparable element type"},
		{"alias wrong element type", `type Visited = Set((Int, Int)); fn main() { let _ = Visited("bad"); }`, "Visited() expects"},
		{"alias multi-arg mismatch", `type Visited = Set((Int, Int)); fn main() { let _ = Visited((0, 0), "bad"); }`, "Visited() element type mismatch"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			err := check(tc.src)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("expected error containing %q, got: %v", tc.wantErr, err)
			}
		})
	}
}

// IsNumeric, IsInteger, IsFloat

func TestIsNumeric(t *testing.T) {
	numeric := []ZType{TypeInt, TypeFloat}
	for _, typ := range numeric {
		if !IsNumeric(typ) {
			t.Errorf("IsNumeric(%s) should be true", typ)
		}
	}
	nonNumeric := []ZType{TypeBool, TypeStr, TypeByte, TypeVoid, &ObjType{Name: "Foo"}}
	for _, typ := range nonNumeric {
		if IsNumeric(typ) {
			t.Errorf("IsNumeric(%s) should be false", typ)
		}
	}
}

func TestIsInteger(t *testing.T) {
	ints := []ZType{TypeInt}
	for _, typ := range ints {
		if !IsInteger(typ) {
			t.Errorf("IsInteger(%s) should be true", typ)
		}
	}
	nonInts := []ZType{TypeFloat, TypeBool, TypeStr}
	for _, typ := range nonInts {
		if IsInteger(typ) {
			t.Errorf("IsInteger(%s) should be false", typ)
		}
	}
}

func TestIsFloat(t *testing.T) {
	if !IsFloat(TypeFloat) {
		t.Error("IsFloat(Float) should be true")
	}
	nonFloats := []ZType{TypeInt, TypeBool, TypeStr, &ObjType{Name: "Foo"}}
	for _, typ := range nonFloats {
		if IsFloat(typ) {
			t.Errorf("IsFloat(%s) should be false", typ)
		}
	}
}

// PromoteNumeric

func TestPromoteNumeric(t *testing.T) {
	tests := []struct {
		name string
		a, b ZType
		want ZType
	}{
		{"same int", TypeInt, TypeInt, TypeInt},
		{"same Float", TypeFloat, TypeFloat, TypeFloat},
		{"Float+int -> Float", TypeFloat, TypeInt, TypeFloat},
		{"int+Float -> Float", TypeInt, TypeFloat, TypeFloat},
		{"Float+Float -> Float", TypeFloat, TypeFloat, TypeFloat},
		{"non-numeric -> nil", TypeStr, TypeInt, nil},
		{"both non-numeric -> nil", TypeStr, TypeBool, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := PromoteNumeric(tt.a, tt.b)
			if tt.want == nil {
				if got != nil {
					t.Errorf("PromoteNumeric(%s, %s) = %s, want nil", tt.a, tt.b, got)
				}
			} else {
				if got == nil || !got.Equals(tt.want) {
					t.Errorf("PromoteNumeric(%s, %s) = %v, want %s", tt.a, tt.b, got, tt.want)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 3. TestCheckerSuccess — programs that should pass type checking
// ---------------------------------------------------------------------------

func TestCheckerSuccess(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{
			"let declaration",
			`let x = 5;`,
		},
		{
			"let with type annotation",
			`let x: Int = 5;`,
		},
		{
			"var declaration",
			`var x = 10;`,
		},
		{
			"var with type annotation",
			`var x: Int = 10;`,
		},
		{
			"const declaration",
			`const pi = 3;`,
		},
		{
			"var reassignment",
			`fn main() { var x = 1; x = 2; }`,
		},
		{
			"function with typed params and return",
			`fn add(a: Int, b: Int) -> Int { return a + b; }`,
		},
		{
			"function void return",
			`fn greet(name: Str) { Println(name); }`,
		},
		{
			"if/else with bool condition",
			`fn main() { let x = true; if x { Println("yes"); } else { Println("no"); } }`,
		},
		{
			"C-style for loop",
			`fn main() { for var i = 0; i < 10; i++ { Println(Str(i)); } }`,
		},
		{
			"for-in over array",
			`fn main() { let items = [1, 2, 3]; for item in items { Println(Str(item)); } }`,
		},
		{
			"for-in with index",
			`fn main() { let items = [1, 2, 3]; for i, item in items { Println(Str(i)); } }`,
		},
		{
			"infinite for loop with break",
			`fn main() { for var i = 0; true; i++ { break; } }`,
		},
		{
			"match statement",
			`fn main() { let x = 1; match x { 1 => Println("one"); 2 => Println("two"); _ => Println("other"); } }`,
		},
		{
			"obj with fields and method",
			"obj Rect {\n  width: Float;\n  height: Float;\n  fn area() -> Float {\n    return self.width * self.height;\n  }\n}\nfn main() {\n  let r = Rect(width=3.0, height=4.0);\n  Println(Str(r.area()));\n}\n",
		},
		{
			"uppercase method name allowed",
			"obj Rect {\n  width: Float;\n  height: Float;\n  fn Area() -> Float {\n    return self.width * self.height;\n  }\n}\nfn main() {\n  let r = Rect(width=3.0, height=4.0);\n  Println(Str(r.Area()));\n}\n",
		},
		{
			"enum declaration and variant access",
			`enum Color { Red; Green; Blue; } fn main() { let c = Color.Red; }`,
		},
		{
			"enum comparison",
			`enum Color { Red; Green; Blue; } fn main() { let c = Color.Red; let same = c == Color.Green; }`,
		},
		{
			"array literal and indexing",
			`fn main() { let arr = [1, 2, 3]; let first = arr[0]; }`,
		},
		{
			"string operations",
			`let s = "hello" + " " + "world";`,
		},
		{
			"binary expressions with numeric types",
			`let a = 1 + 2; let b = 3 * 4; let c = 10 - 5; let d = 8 / 2;`,
		},
		{
			"type promotion int + Float",
			`let a = 1 + 2.0;`,
		},
		{
			"comparison operators",
			`fn main() { let a = 1 < 2; let b = 3 >= 3; let c = 4 == 4; let d = 5 != 6; }`,
		},
		{
			"logical operators",
			`fn main() { let a = true && false; let b = true || false; }`,
		},
		{
			"unary operators",
			`fn main() { let a = !true; let b = -5; }`,
		},
		{
			"nested scopes in function",
			`fn foo() { let x = 1; let y = 2; let z = x + y; }`,
		},
		{
			"function calling function",
			`fn double(n: Int) -> Int { return n * 2; } fn quad(n: Int) -> Int { return double(double(n)); }`,
		},
		{
			"built-in len",
			`fn main() { let s = "hello"; let n = Len(s); }`,
		},
		{
			"built-in str conversion",
			`fn main() { let n = 42; let s = Str(n); }`,
		},
		{
			"string for-in",
			`fn main() { for ch in "hello" { Println(ch); } }`,
		},
		{
			"import statement",
			`import "fmt";`,
		},
		{
			"import with alias",
			`import "math" as m;`,
		},
		{
			"INT_MAX and INT_MIN constants",
			`let a = INT_MAX; let b = INT_MIN;`,
		},
		{
			"var compound assignment",
			`fn main() { var x = 10; x += 5; }`,
		},
		{
			"string compound assignment",
			`fn main() { var s = "hello"; s += " world"; }`,
		},
		{
			"discard with underscore",
			`let _ = 5;`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := check(tt.src); err != nil {
				t.Errorf("expected no error, got: %v", err)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 4. TestCheckerErrors — programs that should fail type checking
// ---------------------------------------------------------------------------

func TestCheckerErrors(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		wantErr string
	}{
		{
			"undefined identifier",
			`let x = y;`,
			"undefined identifier: y",
		},
		{
			"uppercase top-level function name",
			`fn Main() {}`,
			"function name must start with a lowercase letter",
		},
		{
			"uppercase variable name",
			`let Value = 1;`,
			"variable name must start with a lowercase letter",
		},
		{
			"assign to immutable let",
			`fn main() { let x = 1; x = 2; }`,
			"cannot assign to immutable variable",
		},
		{
			"assign to constant",
			`fn main() { const x = 1; x = 2; }`,
			"cannot assign to immutable variable",
		},
		{
			"type mismatch in let annotation",
			`let x: Int = "hello";`,
			"type mismatch",
		},
		{
			"type mismatch in var annotation",
			`var x: Int = "hello";`,
			"type mismatch",
		},
		{
			"return type mismatch",
			`fn foo() -> Int { return "hello"; }`,
			"return type mismatch",
		},
		{
			"unknown type in annotation",
			`let x: foobar = 1;`,
			"unknown type: foobar",
		},
		{
			"binary op type mismatch: str + int",
			`let x = "hello" + 5;`,
			"cannot add",
		},
		{
			"if condition not bool",
			`fn main() { if 42 { Println("oops"); } }`,
			"if condition must be Bool",
		},
		{
			"for condition not bool",
			`fn main() { for var i = 0; 42; i++ { break; } }`,
			"for condition must be Bool",
		},
		{
			"logical op non-bool",
			`let x = 1 && 2;`,
			"logical operators require Bool operands",
		},
		{
			"unary ! on non-bool",
			`let x = !5;`,
			"! requires Bool",
		},
		{
			"unary - on non-numeric",
			`let x = -"hello";`,
			"- requires numeric type",
		},
		{
			"comparison type mismatch",
			`let x = "hello" < "world";`,
			"cannot compare",
		},
		{
			"function wrong arg count",
			`fn foo(a: Int, b: Int) -> Int { return a + b; } let x = foo(1);`,
			"expects 2 arguments, got 1",
		},
		{
			"function arg type mismatch",
			`fn foo(a: Int) -> Int { return a; } let x = foo("bad");`,
			"has type Str, expected Int",
		},
		{
			"len diagnostic uses builtin casing",
			`fn main() { Len(42); }`,
			"argument 1 to Len has type Int",
		},
		{
			"zip diagnostic uses builtin casing",
			`fn main() { let z = Zip([1]); }`,
			"Zip() requires at least 2 arguments",
		},
		{
			"hashmap diagnostic uses builtin casing",
			`fn main() { let m = Hashmap(Int); }`,
			"Hashmap() expects exactly 2 type arguments",
		},
		{
			"set diagnostic uses builtin casing",
			`fn main() { let s = Set(); }`,
			"Set() expects at least 1 argument",
		},
		{
			"enum bad variant",
			`enum Color { Red; Green; Blue; } let c = Color.Yellow;`,
			"has no variant 'Yellow'",
		},
		{
			"assign type mismatch to var",
			`fn main() { var x = 1; x = "hello"; }`,
			"type mismatch",
		},
		{
			"compound assign on non-numeric",
			`fn main() { var x = "hello"; x -= "world"; }`,
			"compound assignment requires numeric type",
		},
		{
			"array element type mismatch",
			`let arr = [1, "two", 3];`,
			"array element type mismatch",
		},
		{
			"inc/dec on non-numeric",
			`fn main() { var s = "hello"; s++; }`,
			"++/-- requires numeric type",
		},
		{
			"cannot iterate non-iterable",
			`fn main() { let x = 5; for item in x { Println(Str(item)); } }`,
			"cannot iterate over",
		},
		{
			"function missing return value",
			`fn foo() -> Int { return; }`,
			"function expects return type",
		},
		{
			"subtract on strings",
			`let x = "hello" - "world";`,
			"cannot use",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := check(tt.src)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("expected error containing %q, got: %v", tt.wantErr, err)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 5. TestNewChecker — verify built-in functions and constants are registered
// ---------------------------------------------------------------------------

func TestNewCheckerBuiltinConstants(t *testing.T) {
	c := New()
	intMax := c.scope.Lookup("INT_MAX")
	if intMax == nil {
		t.Fatal("INT_MAX should be defined in global scope")
	}
	if !intMax.Type.Equals(TypeInt) {
		t.Errorf("INT_MAX should be int, got %s", intMax.Type)
	}
	if !intMax.IsConst {
		t.Error("INT_MAX should be marked as const")
	}

	intMin := c.scope.Lookup("INT_MIN")
	if intMin == nil {
		t.Fatal("INT_MIN should be defined in global scope")
	}
	if !intMin.Type.Equals(TypeInt) {
		t.Errorf("INT_MIN should be int, got %s", intMin.Type)
	}
	if !intMin.IsConst {
		t.Error("INT_MIN should be marked as const")
	}
}

func TestNewCheckerBuiltinFunctions(t *testing.T) {
	c := New()
	builtins := []struct {
		name       string
		wantReturn ZType
	}{
		{"Print", TypeVoid},
		{"Println", TypeVoid},
		{"Len", TypeInt},
		{"Str", TypeStr},
		{"Exit", TypeVoid},
		{"Range", TypeRange},
		{"Rangei", TypeRangei},
		{"File", TypeFile},
		{"Int", TypeInt},
		{"Float", TypeFloat},
		{"Ord", TypeInt},
		{"Chr", TypeStr},
	}
	for _, tt := range builtins {
		t.Run(tt.name, func(t *testing.T) {
			info, ok := c.funcs[tt.name]
			if !ok {
				t.Fatalf("built-in function %q not registered", tt.name)
			}
			if !info.Return.Equals(tt.wantReturn) {
				t.Errorf("built-in %q return type = %s, want %s", tt.name, info.Return, tt.wantReturn)
			}
		})
	}
}

func TestNewCheckerKnownModules(t *testing.T) {
	c := New()
	modules := []string{"fmt", "math", "os", "strings", "str", "io"}
	for _, mod := range modules {
		if !c.modules[mod] {
			t.Errorf("module %q should be registered", mod)
		}
	}
}

func TestConversionBuiltinNoDuplicateArgErrors(t *testing.T) {
	src := `
import "strings";

fn main() {
    let parts = strings.split("a,b", ",");
    Println(Str(Len(parts)));
}`
	err := check(src)
	if err == nil {
		t.Fatal("expected type error, got nil")
	}
	msg := err.Error()
	want := "argument 1 to Len has type void"
	if !strings.Contains(msg, want) {
		t.Fatalf("expected error containing %q, got: %v", want, err)
	}
	if got := strings.Count(msg, want); got != 1 {
		t.Fatalf("expected error to appear once, got %d occurrences\n%s", got, msg)
	}
}

func TestArrayAndRangeAnyAllFind(t *testing.T) {
	valid := []struct {
		name string
		src  string
	}{
		{"array any closure", `fn main() { let ok: Bool = [1, 2, 3].any(fn(x) x > 2); }`},
		{"array all closure", `fn main() { let ok: Bool = [1, 2, 3].all(fn(x) x > 0); }`},
		{"array find destructure", `fn main() { let (v, ok) = [1, 2, 3].find(fn(x) x > 1); let _: Int = v; let _: Bool = ok; }`},
		{"array find tuple field", `fn main() { let res = ["a", "b"].find(fn(s) s == "b"); let _: Str = res.0; let _: Bool = res.1; }`},
		{"array enumerate find", `fn main() { let (pair, ok) = ["a", "b"].enumerate().find(fn(i, s) i == 1 && s == "b"); let _: Int = pair.0; let _: Str = pair.1; let _: Bool = ok; }`},
		{"range any", `fn main() { let ok: Bool = Range(10).any(fn(x) x == 5); }`},
		{"rangei all", `fn main() { let ok: Bool = Rangei(1, 5).all(fn(x) x > 0); }`},
		{"range find", `fn main() { let (v, ok) = Range(1, 10).find(fn(x) x * x > 20); let _: Int = v; let _: Bool = ok; }`},
		{"function value predicate", `fn pos(x: Int) -> Bool { return x > 0; } fn main() { let a = [1, 2].all(pos); let b = Range(1, 5).any(pos); let (v, ok) = Range(1, 5).find(pos); }`},
	}
	for _, tc := range valid {
		t.Run(tc.name, func(t *testing.T) {
			if err := check(tc.src); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	invalid := []struct {
		name    string
		src     string
		wantErr string
	}{
		{"array any non-bool closure", `fn main() { let _ = [1, 2].any(fn(x) x + 1); }`, "any() closure must return Bool, got Int"},
		{"array all non-bool closure", `fn main() { let _ = [1, 2].all(fn(x) "yes"); }`, "all() closure must return Bool, got Str"},
		{"array find wrong closure param count", `fn main() { let _ = [1, 2].find(fn(a, b) a == b); }`, "find() closure must take exactly 1 parameter, got 2"},
		{"array any wrong closure param type", `fn main() { let _ = [1, 2].any(fn(s: Str) s == "a"); }`, "any() closure parameter type Str does not match element type Int"},
		{"array all wrong func param type", `fn is_a(s: Str) -> Bool { return s == "a"; } fn main() { let _ = [1, 2].all(is_a); }`, "all() function parameter type Str does not match element type Int"},
		{"array find wrong func return type", `fn dbl(x: Int) -> Int { return x * 2; } fn main() { let _ = [1, 2].find(dbl); }`, "find() function must return Bool, got Int"},
		{"range any non-func arg", `fn main() { let _ = Range(5).any(123); }`, "any() argument must be a closure or function"},
		{"range all wrong arity", `fn main() { let _ = Range(5).all(); }`, "all() takes exactly 1 argument, got 0"},
		{"range find non-bool closure", `fn main() { let _ = Range(5).find(fn(x) x); }`, "find() closure must return Bool, got Int"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			err := check(tc.src)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("expected error containing %q, got: %v", tc.wantErr, err)
			}
		})
	}
}

func TestInlineTestFunctions(t *testing.T) {
	valid := []struct {
		name string
		src  string
	}{
		{
			"normal file with main and test_*",
			`fn add(a: Int, b: Int) -> Int { return a + b; }
			 fn main() { Println(Str(add(1, 2))); }
			 fn test_add() { AssertEq(add(2, 3), 5); }`,
		},
		{
			"test_* calling another test_*",
			`fn main() {}
			 fn test_one() { Assert(true); }
			 fn test_two() { test_one(); }`,
		},
		{
			"closure inside test_* calling test_*",
			`fn main() {}
			 fn test_inner() { Assert(true); }
			 fn test_outer() { let f = fn() { test_inner(); }; f(); }`,
		},
		{
			"obj method starting with test_ is callable from main",
			`obj Probe {
				val: Int;
				fn test_ok() -> Bool { return self.val > 0; }
			 }
			 fn main() {
				let p = Probe(val=1);
				Println(Str(p.test_ok()));
			 }`,
		},
	}
	for _, tc := range valid {
		t.Run(tc.name, func(t *testing.T) {
			if err := check(tc.src); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	invalid := []struct {
		name    string
		src     string
		wantErr string
	}{
		{
			"type error inside test_* is still checked",
			`fn main() {}
			 fn test_bad() { let x: Int = "oops"; }`,
			"cannot assign Str to Int",
		},
		{
			"calling test_* from main",
			`fn main() { test_foo(); }
			 fn test_foo() { Assert(true); }`,
			`cannot call test function "test_foo" from non-test code`,
		},
		{
			"calling test_* from helper function",
			`fn helper() { test_foo(); }
			 fn main() { helper(); }
			 fn test_foo() { Assert(true); }`,
			`cannot call test function "test_foo" from non-test code`,
		},
		{
			"referencing test_* as function value from main",
			`fn main() { let f = test_foo; f(); }
			 fn test_foo() { Assert(true); }`,
			`cannot reference test function "test_foo" from non-test code`,
		},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			err := check(tc.src)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("expected error containing %q, got: %v", tc.wantErr, err)
			}
		})
	}
}

func TestAssertOptionalMessage(t *testing.T) {
	valid := []struct {
		name string
		src  string
	}{
		{"Assert without message", `fn main() { Assert(true); }`},
		{"Assert with message", `fn main() { Assert(1 < 2, "one is less than two"); }`},
		{"Assert with dynamic message", `fn main() { let n = 3; Assert(n > 0, "n=" + Str(n)); }`},
		{"AssertEq without message", `fn main() { AssertEq(2 + 2, 4); }`},
		{"AssertEq with message", `fn main() { AssertEq(2 + 2, 4, "basic addition"); }`},
	}
	for _, tc := range valid {
		t.Run(tc.name, func(t *testing.T) {
			if err := check(tc.src); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	invalid := []struct {
		name    string
		src     string
		wantErr string
	}{
		{"Assert no args", `fn main() { Assert(); }`, "Assert() takes 1 or 2 arguments, got 0"},
		{"Assert too many args", `fn main() { Assert(true, "a", "b"); }`, "Assert() takes 1 or 2 arguments, got 3"},
		{"Assert non-string message", `fn main() { Assert(true, 42); }`, "Assert() message must be Str, got Int"},
		{"AssertEq too few args", `fn main() { AssertEq(1); }`, "AssertEq() takes 2 or 3 arguments, got 1"},
		{"AssertEq too many args", `fn main() { AssertEq(1, 1, "a", "b"); }`, "AssertEq() takes 2 or 3 arguments, got 4"},
		{"AssertEq non-string message", `fn main() { AssertEq(1, 1, 99); }`, "AssertEq() message must be Str, got Int"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			err := check(tc.src)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("expected error containing %q, got: %v", tc.wantErr, err)
			}
		})
	}
}

func TestHashmapLiteralsAndTypeAliasConstructors(t *testing.T) {
	valid := []struct {
		name string
		src  string
	}{
		{"alias hashmap ctor", `type Grid = Hashmap(Tuple(Int, Int), Str); fn main() { var g = Grid(); g[Tuple(0, 0)] = "#"; }`},
		{"alias hashmap ctor with default", `type Grid = Hashmap(Tuple(Int, Int), Str); fn main() { var g = Grid(default="."); let v = g[Tuple(0, 0)]; }`},
		{"alias empty map literal", `type Grid = Hashmap(Tuple(Int, Int), Str); fn main() { var g: Grid = {}; g[Tuple(1, 2)] = "x"; }`},
		{"alias zero-arg Hashmap()", `type Grid = Hashmap(Tuple(Int, Int), Str); fn main() { var g: Grid = Hashmap(); g[Tuple(1, 2)] = "x"; }`},
		{"alias zero-arg Hashmap(default)", `type Grid = Hashmap(Tuple(Int, Int), Str); fn main() { var g: Grid = Hashmap(default="."); }`},
		{"non-empty hashmap literal", `fn main() { let m = {"a": 1, "b": 2}; let n = m["a"]; }`},
		{"tuple alias ctor", `type Coord = Tuple(Int, Int); type Grid = Hashmap(Coord, Str); fn main() { var g = Grid(); g[Coord(1, 2)] = "ok"; }`},
		{"named tuple alias ctor", `type Pt = Tuple(x: Int, y: Int); fn main() { let p = Pt(x=1, y=2); let a = p.x; }`},
		{"set alias ctor", `type Visited = Set(Tuple(Int, Int)); fn main() { var v = Visited(); v.add(Tuple(0, 0)); }`},
		{"array alias ctor", `type Nums = Array(Int); fn main() { var xs = Nums(); xs.add(1); }`},
		{"empty map literal in return and arg", `type Grid = Hashmap(Tuple(Int, Int), Str); fn mk() -> Grid { return {}; } fn sz(g: Grid) -> Int { return Len(g); } fn main() { let _ = sz({}); let _ = mk(); }`},
		{"nested empty array in map literal", `fn main() { let m: Hashmap(Str, Array(Int)) = {"a": []}; }`},
		{"default empty array in Hashmap", `fn main() { var m = Hashmap(Str, Array(Int), default=[]); }`},
	}
	for _, tc := range valid {
		t.Run(tc.name, func(t *testing.T) {
			if err := check(tc.src); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	invalid := []struct {
		name    string
		src     string
		wantErr string
	}{
		{"untyped empty map literal", `fn main() { let m = {}; }`, "cannot infer type for empty hashmap literal"},
		{"untyped zero-arg Hashmap()", `fn main() { let m = Hashmap(); }`, "Hashmap() expects 2 type arguments"},
		{"empty array assigned to hashmap", `type Grid = Hashmap(Tuple(Int, Int), Str); fn main() { let g: Grid = []; }`, "use {} for an empty hashmap"},
		{"let instead of type for alias", `let Grid = Hashmap(Tuple(Int, Int), Str); fn main() { let g: Grid = {}; }`, "use 'type Grid = ...;' to define a type alias"},
		{"hashmap alias extra pos arg", `type Grid = Hashmap(Str, Int); fn main() { let g = Grid(1); }`, "Grid() expects no positional arguments, got 1"},
		{"hashmap alias bad default type", `type Grid = Hashmap(Str, Int); fn main() { let g = Grid(default="no"); }`, "hashmap default type mismatch"},
		{"hashmap lit key mismatch", `fn main() { let m = {"a": 1, 2: 3}; }`, "hashmap key type mismatch"},
		{"hashmap lit val mismatch", `fn main() { let m = {"a": 1, "b": "two"}; }`, "hashmap value type mismatch"},
		{"hashmap lit invalid key", `fn main() { let m = {[1]: "a"}; }`, "invalid hashmap key type"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			err := check(tc.src)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("expected error containing %q, got: %v", tc.wantErr, err)
			}
		})
	}
}

func TestObjValueSemanticsChecker(t *testing.T) {
	valid := []struct {
		name string
		src  string
	}{
		{"comparable obj eq", `obj Pt { x: Int; y: Int; } fn main() { let a = Pt(x=1, y=2); let b = Pt(x=1, y=2); let _ = a == b; let _ = a != b; }`},
		{"nested comparable obj eq", `obj Pt { x: Int; y: Int; } obj Line { a: Pt; b: Pt; } fn main() { let l = Line(a=Pt(x=0, y=0), b=Pt(x=1, y=1)); let _ = l == l; }`},
		{"obj set and array contains", `obj Pt { x: Int; y: Int; } fn main() { var s = Set(Pt); s.add(Pt(x=1, y=2)); let _ = s.contains(Pt(x=1, y=2)); let arr = [Pt(x=1, y=2)]; let _ = arr.contains(Pt(x=1, y=2)); }`},
		{"indirect recursive obj via Array", `obj Node { val: Int; children: Array(Node); } fn main() { let n = Node(val=1, children=[]); Println(Str(n.val)); }`},
		{"forward referenced obj field", `obj Outer { inner: Inner; } obj Inner { x: Int; } fn main() { let o = Outer(inner=Inner(x=5)); Println(Str(o.inner.x)); }`},
		{"obj AssertEq", `obj Pt { x: Int; y: Int; } fn main() { AssertEq(Pt(x=1, y=2), Pt(x=1, y=2)); }`},
	}
	for _, tc := range valid {
		t.Run(tc.name, func(t *testing.T) {
			if err := check(tc.src); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	invalid := []struct {
		name    string
		src     string
		wantErr string
	}{
		{"nil var obj", `obj Pt { x: Int; } fn main() { var p: Pt = nil; }`, "cannot use nil as Pt"},
		{"nil assign obj", `obj Pt { x: Int; } fn main() { var p = Pt(x=1); p = nil; }`, "cannot use nil as Pt"},
		{"nil return obj", `obj Pt { x: Int; } fn mk() -> Pt { return nil; } fn main() { let _ = mk(); }`, "cannot use nil as Pt"},
		{"nil arg obj", `obj Pt { x: Int; } fn take(p: Pt) {} fn main() { take(nil); }`, "cannot use nil as Pt"},
		{"nil eq obj", `obj Pt { x: Int; } fn main() { let p = Pt(x=1); let _ = p == nil; }`, "cannot compare Pt with nil"},
		{"direct recursive obj", `obj Node { val: Int; next: Node; } fn main() {}`, "invalid recursive obj type 'Node'"},
		{"mutually recursive obj", `obj A { b: B; } obj B { a: A; } fn main() {}`, "invalid recursive obj type"},
		{"non-comparable obj eq", `obj Bag { items: Array(Int); } fn main() { let a = Bag(items=[1]); let b = Bag(items=[1]); let _ = a == b; }`, "non-comparable fields"},
		{"non-comparable obj contains", `obj Bag { items: Array(Int); } fn main() { let arr = [Bag(items=[1])]; let _ = arr.contains(Bag(items=[1])); }`, "non-comparable fields"},
		{"non-comparable obj in", `obj Bag { items: Array(Int); } fn main() { let arr = [Bag(items=[1])]; let _ = Bag(items=[1]) in arr; }`, "non-comparable fields"},
		{"non-comparable obj AssertEq", `obj Bag { items: Array(Int); } fn main() { AssertEq(Bag(items=[1]), Bag(items=[1])); }`, "non-comparable fields"},
		{"non-comparable obj Hashmap key", `obj Bag { items: Array(Int); } fn main() { var m = Hashmap(Bag, Int); }`, "invalid hashmap key type"},
		{"non-comparable obj Set elem", `obj Bag { items: Array(Int); } fn main() { var s = Set(Bag); }`, "set element type must be comparable"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			err := check(tc.src)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("expected error containing %q, got: %v", tc.wantErr, err)
			}
		})
	}
}

func TestInOperatorAndContainsChecker(t *testing.T) {
	valid := []struct {
		name string
		src  string
	}{
		{"str in", `fn main() { let _ = "a" in "abc"; let _ = "z" not in "abc"; let _ = "abc".contains("a"); }`},
		{"range in", `fn main() { let r = Range(0, 10); let _ = 5 in r; let _ = 10 not in r; let _ = r.contains(5); }`},
		{"array in", `fn main() { let a = [1, 2, 3]; let _ = 2 in a; let _ = 4 not in a; let _ = a.contains(2); }`},
		{"array tuple in", `fn main() { let a = [(0, 1), (1, 0)]; let _ = (0, 1) in a; let _ = (2, 2) not in a; let _ = a.contains((0, 1)); }`},
		{"hashmap in", `fn main() { var m = Hashmap(Str, Int); m["a"] = 1; let _ = "a" in m; let _ = "b" not in m; let _ = m.contains("a"); }`},
		{"hashmap tuple in", `fn main() { var m = Hashmap((Int, Int), Str); m[(1, 2)] = "x"; let _ = (1, 2) in m; let _ = (0, 0) not in m; let _ = m.contains((1, 2)); }`},
		{"set in", `fn main() { var s = Set(Int); s.add(1); let _ = 1 in s; let _ = 2 not in s; let _ = s.contains(1); }`},
		{"set tuple in", `fn main() { var s = Set((Int, Int)); s.add((1, 2)); let _ = (1, 2) in s; let _ = (3, 4) not in s; let _ = s.contains((1, 2)); }`},
		{"file exists still works", `fn main() { let f = File("test.txt"); let _ = f.exists(); }`},
	}
	for _, tc := range valid {
		t.Run(tc.name, func(t *testing.T) {
			if err := check(tc.src); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	invalid := []struct {
		name    string
		src     string
		wantErr string
	}{
		{"array exists removed", `fn main() { let a = [1, 2]; let _ = a.exists(1); }`, "has no method 'exists'"},
		{"hashmap exists removed", `fn main() { var m = Hashmap(Str, Int); let _ = m.exists("a"); }`, "has no method 'exists'"},
		{"set exists removed", `fn main() { var s = Set(Int); let _ = s.exists(1); }`, "has no method 'exists'"},
		{"in on Int", `fn main() { let _ = 1 in 42; }`, "cannot use 'in' operator on Int"},
		{"in on Bool", `fn main() { let _ = true in false; }`, "cannot use 'in' operator on Bool"},
		{"in Str mismatch", `fn main() { let _ = 1 in "abc"; }`, "'in' on Str requires Str left operand"},
		{"in Range mismatch", `fn main() { let _ = "a" in Range(0, 5); }`, "'in' on Range requires Int left operand"},
		{"in Array mismatch", `fn main() { let _ = "a" in [1, 2]; }`, "does not match array element type"},
		{"in Hashmap mismatch", `fn main() { var m = Hashmap(Str, Int); let _ = 1 in m; }`, "does not match hashmap key type"},
		{"in Set mismatch", `fn main() { var s = Set(Str); let _ = 1 in s; }`, "does not match set element type"},
		{"in non-comparable nested array", `fn main() { let a = [[1, 2]]; let _ = [1, 2] in a; }`, "element type is not comparable"},
		{"contains non-comparable nested array", `fn main() { let a = [[1, 2]]; let _ = a.contains([1, 2]); }`, "element type is not comparable"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			err := check(tc.src)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("expected error containing %q, got: %v", tc.wantErr, err)
			}
		})
	}
}

func TestLetImmutabilityChecker(t *testing.T) {
	valid := []struct {
		name string
		src  string
	}{
		{"var array mutating methods", `fn main() { var a = [1, 2]; a.add(3); a.push(4); let _ = a.pop(); a.insert(0, 9); a.remove(0); a.extend([5]); a.rotate(1); a[0] = 10; a[0]++; }`},
		{"var hashmap and set mutations", `fn main() { var m = {"a": 1}; m["b"] = 2; m["a"]++; m.delete("a"); var s = Set(1); s.add(2); s.remove(1); }`},
		{"var obj field write and mutating method", `obj Counter { n: Int; fn inc() { self.n++; } fn val() -> Int { return self.n; } } fn main() { var c = Counter(n=0); c.n = 1; c.n++; c.inc(); let _ = c.val(); }`},
		{"let obj read-only method", `obj Rect { w: Int; h: Int; fn area() -> Int { return self.w * self.h; } } fn main() { let r = Rect(w=3, h=4); let _ = r.area(); }`},
		{"let array read-only methods", `fn main() { let a = [3, 1, 2]; let _ = a.sorted(); let _ = a.contains(2); let _ = a.length(); let _ = a.map(fn(x) x * 2); }`},
		{"self mutation inside obj method", `obj Bag { items: Array(Int); n: Int; fn add_item(v: Int) { self.items.add(v); self.n++; } } fn main() { var b = Bag(items=[], n=0); b.add_item(1); }`},
		{"mutating function parameters", `obj Pt { x: Int; } fn helper(s: Set(Int), m: Hashmap(Str, Int), p: Pt) { s.add(1); m["k"] = 2; p.x = 3; } fn main() { var s = Set(Int); var m = Hashmap(Str, Int); let p = Pt(x=0); helper(s, m, p); }`},
	}
	for _, tc := range valid {
		t.Run(tc.name, func(t *testing.T) {
			if err := check(tc.src); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	invalid := []struct {
		name    string
		src     string
		wantErr string
	}{
		{"let array add", `fn main() { let a: Array(Int) = []; a.add(1); }`, "cannot call add() on immutable variable 'a'"},
		{"let array push", `fn main() { let a = [1]; a.push(2); }`, "cannot call push() on immutable variable 'a'"},
		{"let array pop", `fn main() { let a = [1]; let _ = a.pop(); }`, "cannot call pop() on immutable variable 'a'"},
		{"let array insert", `fn main() { let a = [1]; a.insert(0, 2); }`, "cannot call insert() on immutable variable 'a'"},
		{"let array remove", `fn main() { let a = [1]; a.remove(0); }`, "cannot call remove() on immutable variable 'a'"},
		{"let array extend", `fn main() { let a = [1]; a.extend([2]); }`, "cannot call extend() on immutable variable 'a'"},
		{"let array rotate", `fn main() { let a = [1, 2]; a.rotate(1); }`, "cannot call rotate() on immutable variable 'a'"},
		{"let array index write", `fn main() { let a = [1, 2]; a[0] = 9; }`, "cannot mutate immutable variable 'a'"},
		{"let array index inc", `fn main() { let a = [1, 2]; a[0]++; }`, "cannot mutate immutable variable 'a'"},
		{"let hashmap write", `fn main() { let m = {"a": 1}; m["b"] = 2; }`, "cannot mutate immutable variable 'm'"},
		{"let hashmap delete", `fn main() { let m = {"a": 1}; m.delete("a"); }`, "cannot call delete() on immutable variable 'm'"},
		{"let hashmap nested array add", `fn main() { let m = {"a": [1]}; m["a"].add(2); }`, "cannot call add() on immutable variable 'm'"},
		{"let set add", `fn main() { let s = Set(1); s.add(2); }`, "cannot call add() on immutable variable 's'"},
		{"let set remove", `fn main() { let s = Set(1); s.remove(1); }`, "cannot call remove() on immutable variable 's'"},
		{"let obj field write", `obj Pt { x: Int; } fn main() { let p = Pt(x=1); p.x = 5; }`, "cannot mutate immutable variable 'p'"},
		{"let obj field inc", `obj Pt { x: Int; } fn main() { let p = Pt(x=1); p.x++; }`, "cannot mutate immutable variable 'p'"},
		{"let obj multi-assign field write", `obj Pt { x: Int; y: Int; } fn main() { let p = Pt(x=1, y=2); p.x, p.y = 3, 4; }`, "cannot mutate immutable variable 'p'"},
		{"let obj nested field write", `obj Inner { x: Int; } obj Outer { inner: Inner; } fn main() { let o = Outer(inner=Inner(x=1)); o.inner.x = 2; }`, "cannot mutate immutable variable 'o'"},
		{"let obj nested array add", `obj Bag { items: Array(Int); } fn main() { let b = Bag(items=[1]); b.items.add(2); }`, "cannot call add() on immutable variable 'b'"},
		{"let obj mutating method", `obj Counter { n: Int; fn inc() { self.n++; } } fn main() { let c = Counter(n=0); c.inc(); }`, "cannot call inc() on immutable variable 'c'"},
		{"let obj transitive mutating method", `obj Counter { n: Int; fn inc() { self.n++; } fn bump() { self.inc(); } } fn main() { let c = Counter(n=0); c.bump(); }`, "cannot call bump() on immutable variable 'c'"},
		{"let primitive inc", `fn main() { let x = 1; x++; }`, "cannot assign to immutable variable 'x'"},
		{"const primitive inc", `fn main() { const x = 1; x++; }`, "cannot assign to constant 'x'"},
		{"let tuple destruct inc", `fn main() { let (a, b) = (1, 2); a++; }`, "cannot assign to immutable variable 'a'"},
		{"for-in loop var field write", `obj Pt { x: Int; } fn main() { let pts = [Pt(x=1)]; for p in pts { p.x = 2; } }`, "cannot mutate immutable variable 'p'"},
		{"closure mutates captured let array", `fn main() { let acc: Array(Int) = []; let _ = [1].map(fn(x) { acc.add(x); return x; }); }`, "cannot call add() on immutable variable 'acc'"},
		{"let http.Client set_header", `import "http"; fn main() { let c = http.Client(); c.set_header("X-A", "1"); }`, "cannot call set_header() on immutable variable 'c'"},
		{"let http.Client remove_header", `import "http"; fn main() { let c = http.Client(); c.remove_header("X-A"); }`, "cannot call remove_header() on immutable variable 'c'"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			err := check(tc.src)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("expected error containing %q, got: %v", tc.wantErr, err)
			}
		})
	}
}

func TestSetAddReturnsBool(t *testing.T) {
	valid := []struct {
		name string
		src  string
	}{
		{"assign to Bool", `fn main() { var s = Set(Int); let added: Bool = s.add(1); let _ = added; }`},
		{"if negated tuple add", `fn main() { var v = Set((0, 0)); if !v.add((0, 0)) { Println("dup"); } }`},
		{"discard return value", `fn main() { var s = Set(Str); s.add("a"); }`},
	}
	for _, tc := range valid {
		t.Run(tc.name, func(t *testing.T) {
			if err := check(tc.src); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	invalid := []struct {
		name    string
		src     string
		wantErr string
	}{
		{"wrong return type annotation", `fn main() { var s = Set(Int); let n: Int = s.add(1); }`, "type mismatch"},
		{"immutable set in if condition", `fn main() { let s = Set(Int); if !s.add(1) { Println("dup"); } }`, "cannot call add() on immutable variable 's'"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			err := check(tc.src)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("expected error containing %q, got: %v", tc.wantErr, err)
			}
		})
	}
}
