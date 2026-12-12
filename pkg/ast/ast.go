package ast

import "github.com/mkaz/zenth/pkg/token"

// Node is the interface all AST nodes implement.
type Node interface {
	Pos() token.Pos
	nodeMarker()
}

// Program is the root of the AST.
type Program struct {
	Stmts []Node
}

func (p *Program) Pos() token.Pos {
	if len(p.Stmts) > 0 {
		return p.Stmts[0].Pos()
	}
	return token.Pos{}
}
func (p *Program) nodeMarker() {}

// ---------- Declarations ----------

// FnDecl represents a function declaration.
type FnDecl struct {
	TokenPos    token.Pos
	Name        string
	Params      []Param
	ReturnType  *TypeExpr // nil means no return
	Body        *Block
	OwnerObj    string // non-empty for methods defined inside an obj
	MutatesSelf bool   // set by checker: true if an obj method mutates self
}

func (f *FnDecl) Pos() token.Pos { return f.TokenPos }
func (f *FnDecl) nodeMarker()    {}

// Param represents a function parameter.
type Param struct {
	TokenPos token.Pos
	Name     string
	Type     *TypeExpr
	Default  Node // nil if no default value
}

// ObjDecl represents an obj declaration.
type ObjDecl struct {
	TokenPos  token.Pos
	LBracePos token.Pos
	EndPos    token.Pos
	Name      string
	Fields    []Field
	Methods   []*FnDecl
}

func (s *ObjDecl) Pos() token.Pos { return s.TokenPos }
func (s *ObjDecl) nodeMarker()    {}

// Field represents an obj field.
type Field struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Name     string
	Type     *TypeExpr
	Default  Node // nil if no default
}

// EnumDecl represents an enum declaration.
type EnumDecl struct {
	TokenPos  token.Pos
	LBracePos token.Pos
	EndPos    token.Pos
	Name      string
	Variants  []EnumVariant
}

func (e *EnumDecl) Pos() token.Pos { return e.TokenPos }
func (e *EnumDecl) nodeMarker()    {}

// EnumVariant represents one variant in an enum.
type EnumVariant struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Name     string
	StrValue *StringLitExpr // explicit string value; nil means use variant name
}

// InterfaceDecl represents an interface declaration.
type InterfaceDecl struct {
	TokenPos  token.Pos
	LBracePos token.Pos
	EndPos    token.Pos
	Name      string
	Methods   []MethodSig
}

func (i *InterfaceDecl) Pos() token.Pos { return i.TokenPos }
func (i *InterfaceDecl) nodeMarker()    {}

// MethodSig represents a method signature in an interface.
type MethodSig struct {
	TokenPos   token.Pos
	EndPos     token.Pos
	Name       string
	Params     []Param
	ReturnType *TypeExpr
}

// TypeAliasDecl represents: type Name = TypeExpr;
type TypeAliasDecl struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Name     string
	Type     *TypeExpr
}

func (t *TypeAliasDecl) Pos() token.Pos { return t.TokenPos }
func (t *TypeAliasDecl) nodeMarker()    {}

// ImportDecl represents an import statement.
type ImportDecl struct {
	TokenPos      token.Pos
	EndPos        token.Pos
	Path          string
	RawPath       string // original quoted string literal
	Alias         string // empty means use default name
	IsLocal       bool   // true when path starts with ./ or ../
	IsGoExternal  bool   // true when imported via import_go (external Go module)
	GoPackagePath string // resolved Go package path, set by driver (e.g., "zenth_output/utils")
}

func (i *ImportDecl) Pos() token.Pos { return i.TokenPos }
func (i *ImportDecl) nodeMarker()    {}

// ---------- Types ----------

// TypeExpr represents a type expression.
type TypeExpr struct {
	TokenPos      token.Pos
	Name          string      // "int", "str", "bool", etc. or a user type name
	Module        string      // module qualifier for qualified types (e.g., "task" in task.Task)
	Params        []*TypeExpr // for parametric types like hashmap[K]V, array(T), tuple(T1, T2)
	IsSlice       bool        // array(T)
	IsHashmap     bool        // hashmap[K]V
	IsSet         bool        // set(T)
	IsTuple       bool        // tuple(T1, T2, ...)
	IsArray       bool        // [N]T
	IsFunc        bool        // fn(T1, T2) -> R
	Shorthand     bool        // true for (T1, T2) shorthand tuple type
	BracketSyntax bool        // true for Hashmap[K]V bracket syntax
	ArrayLen      int         // for fixed arrays
	FuncReturn    *TypeExpr   // return type for function types (nil means void)
	ParamNames    []string    // for named tuple types: tuple(key: str, value: int)
}

func (t *TypeExpr) Pos() token.Pos { return t.TokenPos }
func (t *TypeExpr) nodeMarker()    {}

// ---------- Statements ----------

// Block represents a { ... } block of statements.
type Block struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Stmts    []Node
}

func (b *Block) Pos() token.Pos { return b.TokenPos }
func (b *Block) nodeMarker()    {}

// LetStmt represents: let name [: type] = expr;
type LetStmt struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Name     string
	Type     *TypeExpr // nil if using :=
	Value    Node      // expression
	Infer    bool      // true if :=
}

func (l *LetStmt) Pos() token.Pos { return l.TokenPos }
func (l *LetStmt) nodeMarker()    {}

// VarStmt represents: var name [: type] = expr;
type VarStmt struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Name     string
	Type     *TypeExpr
	Value    Node
	Infer    bool
}

func (v *VarStmt) Pos() token.Pos { return v.TokenPos }
func (v *VarStmt) nodeMarker()    {}

// ConstStmt represents: const name [: type] = expr;
type ConstStmt struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Name     string
	Type     *TypeExpr
	Value    Node
	Infer    bool
}

func (c *ConstStmt) Pos() token.Pos { return c.TokenPos }
func (c *ConstStmt) nodeMarker()    {}

// TupleDestructStmt represents: let|var|const (a, b, ...) = expr;
type TupleDestructStmt struct {
	TokenPos    token.Pos
	EndPos      token.Pos
	Kind        token.Type // Let, Var, or Const
	Names       []string
	Value       Node
	ElemGoTypes []string // set by checker; concrete Go types for tuple elements
}

func (t *TupleDestructStmt) Pos() token.Pos { return t.TokenPos }
func (t *TupleDestructStmt) nodeMarker()    {}

// ArrayDestructStmt represents: let|var|const [a, b, c] = expr;
type ArrayDestructStmt struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Kind     token.Type // Let, Var, or Const
	Names    []string
	Value    Node
	ElemType string // set by checker; Go element type of the array
}

func (a *ArrayDestructStmt) Pos() token.Pos { return a.TokenPos }
func (a *ArrayDestructStmt) nodeMarker()    {}

// AssignStmt represents: target = expr; or target += expr; etc.
type AssignStmt struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Target   Node       // IdentExpr, IndexExpr, or FieldExpr
	Op       token.Type // Assign, PlusAssign, MinusAssign, etc.
	Value    Node
}

func (a *AssignStmt) Pos() token.Pos { return a.TokenPos }
func (a *AssignStmt) nodeMarker()    {}

// MultiAssignStmt represents: t1, t2 = v1, v2;
type MultiAssignStmt struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Targets  []Node // lvalues (IdentExpr, IndexExpr, FieldExpr)
	Values   []Node // rvalue expressions
}

func (m *MultiAssignStmt) Pos() token.Pos { return m.TokenPos }
func (m *MultiAssignStmt) nodeMarker()    {}

// ReturnStmt represents: return [expr];
type ReturnStmt struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Value    Node // nil for bare return
}

func (r *ReturnStmt) Pos() token.Pos { return r.TokenPos }
func (r *ReturnStmt) nodeMarker()    {}

// IfStmt represents: if cond { ... } [else { ... }]
type IfStmt struct {
	TokenPos  token.Pos
	Condition Node
	Body      *Block
	Else      Node // *Block or *IfStmt (else if) or nil
}

func (i *IfStmt) Pos() token.Pos { return i.TokenPos }
func (i *IfStmt) nodeMarker()    {}

// IfExpr represents an if-expression (used as a value).
// Each branch is a single expression: if cond { expr } else { expr }
type IfExpr struct {
	TokenPos      token.Pos
	ThenLBracePos token.Pos
	ThenRBracePos token.Pos
	ElseLBracePos token.Pos
	ElseRBracePos token.Pos
	EndPos        token.Pos
	Condition     Node
	Then          Node   // single expression (then-branch value)
	Else          Node   // single expression, or another *IfExpr (else-if chain)
	GoType        string // Go type string, set by checker for codegen
}

func (i *IfExpr) Pos() token.Pos { return i.TokenPos }
func (i *IfExpr) nodeMarker()    {}

// ForStmt represents: for [init]; [cond]; [post] { ... }
type ForStmt struct {
	TokenPos  token.Pos
	Init      Node // may be nil
	Condition Node // may be nil (infinite loop)
	Post      Node // may be nil
	Body      *Block
}

func (f *ForStmt) Pos() token.Pos { return f.TokenPos }
func (f *ForStmt) nodeMarker()    {}

// ForInStmt represents: for [index,] value in iterable { ... }
// Also supports: for (a, b) in iterable { ... } (tuple destructuring)
type ForInStmt struct {
	TokenPos                   token.Pos
	Index                      string // empty if no index variable
	Value                      string
	DestructNames              []string // set by parser for tuple destructuring: (a, b, c)
	DestructGoTypes            []string // set by checker: Go types of each tuple element
	Iterable                   Node
	Body                       *Block
	IterStr                    bool     // set by checker when iterating over a string
	IterHashmap                bool     // set by checker when iterating over a hashmap
	IterSet                    bool     // set by checker when iterating over a set
	IterRange                  bool     // set by checker when iterating over a range object
	IterRangeInclusive         bool     // set by checker: true for rangei, false for range
	IterSetTupleStruct         string   // set by checker: struct name for set(tuple) iteration
	IterSetTupleFieldTypes     []string // set by checker: Go types for set(tuple) conversion
	IterHashmapTupleStruct     string   // set by checker: struct name for hashmap(tuple, V) iteration
	IterHashmapTupleFieldTypes []string // set by checker: Go types for hashmap(tuple) conversion
}

func (f *ForInStmt) Pos() token.Pos { return f.TokenPos }
func (f *ForInStmt) nodeMarker()    {}

// LoopStmt represents: loop count { ... } or for range count { ... }
type LoopStmt struct {
	TokenPos   token.Pos
	IsForRange bool // true when parsed from `for range count { ... }`
	Count      Node
	Body       *Block
}

func (l *LoopStmt) Pos() token.Pos { return l.TokenPos }
func (l *LoopStmt) nodeMarker()    {}

// MatchStmt represents: match expr { arms }
type MatchStmt struct {
	TokenPos  token.Pos
	LBracePos token.Pos
	EndPos    token.Pos
	Subject   Node
	Arms      []MatchArm
}

func (m *MatchStmt) Pos() token.Pos { return m.TokenPos }
func (m *MatchStmt) nodeMarker()    {}

// MatchArm represents: pattern => stmt or { block }
type MatchArm struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Pattern  Node // expression or _ (IdentExpr with name "_")
	Body     Node // single statement or Block
}

// MatchExpr represents a match expression (used as a value).
// Each arm maps a pattern to a single expression.
type MatchExpr struct {
	TokenPos  token.Pos
	LBracePos token.Pos
	EndPos    token.Pos
	Subject   Node
	Arms      []MatchExprArm
	GoType    string // set by checker for codegen
}

func (m *MatchExpr) Pos() token.Pos { return m.TokenPos }
func (m *MatchExpr) nodeMarker()    {}

// MatchExprArm represents: pattern => expr
type MatchExprArm struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Pattern  Node // expression or _ wildcard
	Value    Node // single expression
}

// BreakStmt represents: break;
type BreakStmt struct {
	TokenPos token.Pos
	EndPos   token.Pos
}

func (b *BreakStmt) Pos() token.Pos { return b.TokenPos }
func (b *BreakStmt) nodeMarker()    {}

// ContinueStmt represents: continue;
type ContinueStmt struct {
	TokenPos token.Pos
	EndPos   token.Pos
}

func (c *ContinueStmt) Pos() token.Pos { return c.TokenPos }
func (c *ContinueStmt) nodeMarker()    {}

// ExprStmt wraps an expression used as a statement.
type ExprStmt struct {
	EndPos token.Pos
	Expr   Node
}

func (e *ExprStmt) Pos() token.Pos { return e.Expr.Pos() }
func (e *ExprStmt) nodeMarker()    {}

// IncDecStmt represents i++ or i--
type IncDecStmt struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Operand  Node
	Op       token.Type // PlusPlus or MinusMinus
}

func (i *IncDecStmt) Pos() token.Pos { return i.TokenPos }
func (i *IncDecStmt) nodeMarker()    {}

// ---------- Expressions ----------

// BinaryExpr represents: left op right
type BinaryExpr struct {
	TokenPos          token.Pos
	Left              Node
	Op                token.Type
	Right             Node
	PromoteLeft       string   // Go type to cast left operand to (set by checker)
	PromoteRight      string   // Go type to cast right operand to (set by checker)
	SliceConcat       bool     // true when + means slice concatenation (set by checker)
	InKind            string   // set by checker for 'in': "str", "range", "slice", "slice_deep", "hashmap", "set"
	InTupleStruct     string   // set by checker: tuple struct name for hashmap/set 'in' with tuple key/elem
	InTupleFieldTypes []string // set by checker: Go types of tuple fields for hashmap/set 'in'
}

func (b *BinaryExpr) Pos() token.Pos { return b.TokenPos }
func (b *BinaryExpr) nodeMarker()    {}

// UnaryExpr represents: op operand
type UnaryExpr struct {
	TokenPos token.Pos
	Op       token.Type
	Operand  Node
	IsNotIn  bool // true when desugared from `a not in b`
}

func (u *UnaryExpr) Pos() token.Pos { return u.TokenPos }
func (u *UnaryExpr) nodeMarker()    {}

// GroupedExpr represents: (expr) — preserves explicit parenthesization for codegen.
type GroupedExpr struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Expr     Node
}

func (g *GroupedExpr) Pos() token.Pos { return g.TokenPos }
func (g *GroupedExpr) nodeMarker()    {}

// CallExpr represents: callee(args)
type CallExpr struct {
	TokenPos               token.Pos
	EndPos                 token.Pos
	Callee                 Node
	Args                   []Node
	SliceMethod            bool     // set by checker for built-in slice methods
	SliceContainsDeep      bool     // set by checker when slice .contains() needs reflect.DeepEqual (e.g. tuple elements)
	SliceConvTarget        string   // set by checker for to_int/to_float/to_str ("int", "float64", "string")
	SliceConvFunc          string   // set by checker when int()/Float()/str() is called on a slice
	IntBaseCall            bool     // set by checker when int(str, base) is called with 2 args
	StringMethod           string   // set by checker for built-in string methods (e.g. "split")
	NumericMethod          string   // set by checker for built-in numeric functions (e.g. "abs_int")
	HashmapCtor            bool     // set by checker for hashmap(K, V) constructor
	HashmapKeyGoType       string   // concrete Go key type for hashmap constructor
	HashmapValGoType       string   // concrete Go value type for hashmap constructor
	HashmapDefaultVal      Node     // set by checker: default value expression for hashmap
	HashmapTupleStruct     string   // set by checker: struct name for hashmap(tuple(...), V) operations
	HashmapTupleFieldTypes []string // set by checker: Go types of tuple fields for hashmap(tuple) conversion
	HashmapMethod          string   // set by checker: "keys", "values", "contains", "sorted_keys", "delete", "length", or "is_empty" for hashmap methods
	HashmapKeyOrdered      bool     // set by checker: true when hashmap key type is numeric or string (for tie-breaking)
	SetCtor                bool     // set by checker for set(T) constructor
	SetFromArray           bool     // set by checker for Set(arrayExpr) conversion
	SetFromElems           bool     // set by checker for Set(e1, e2, ...) initialization
	SetElemGoType          string   // concrete Go element type for set constructor
	SetMethod              string   // set by checker: "add", "contains", "remove", "length", or "counts" for set methods
	SetTupleStruct         string   // set by checker: struct name for set(tuple(...)) operations
	SetTupleFieldTypes     []string // set by checker: Go types of tuple fields for set(tuple) conversion
	ArrayCtor              bool     // set by checker for type alias to Array constructor (e.g. Ints())
	ArrayGoType            string   // concrete Go slice type for ArrayCtor
	TupleCtor              bool     // set by checker for type alias to Tuple constructor (e.g. Coord(1, 2))
	TupleCtorArgs          []Node   // ordered argument expressions for TupleCtor
	ResolvedObj            string   // set by checker: target obj name when calling a type alias to an obj
	ResolvedFunc           string   // set by checker: function key ("name" or "Type.method")
	LocalObjModule         string   // set by checker: non-empty for cross-module obj constructor calls
	FlagName               string   // set by checker: variable name for flag() calls
	FlagGoType             string   // set by checker: "bool", "int", "string" for flag() calls
	RangeMethod            bool     // set by checker for built-in range methods (e.g. "contains")
	LenArgIsRange          bool     // set by checker when len() is called on a range object
	ZipCall                bool     // set by checker for zip() calls
	ZipElemGoTypes         []string // set by checker: Go types of each input array's elements
	ReduceReturnGoType     string   // set by checker: Go return type for reduce() when arg is not a closure
	ArgsCall               bool     // set by checker: true for Args.args() calls
	DateCall               string   // set by checker: "today" or "from" for Date.today()/Date.from()
	DateMethod             string   // set by checker: "format", "add", "sub" for Date methods
	HttpCall               string   // set by checker: http module function ("get", "post", ..., "request", "Client", "url_encode", "url_decode")
	HttpClientCall         string   // set by checker: http.Client method ("get", ..., "request", "set_header", "remove_header")
	HttpRespMethod         string   // set by checker: http.Response method ("header", "json", "raise_for_status")
	HttpJsonGoType         string   // set by checker: Go target type for resp.json(T)
	JsonMethod             bool     // set by checker: built-in .json() serialization on obj, Array, Hashmap
	StrJsonGoType          string   // set by checker: Go target type for str.json(T) (empty for str.json() -> Hashmap(Str, Str))
	MutatesObjMethod       bool     // set by checker: true when calling a mutating obj method
	MutatesObjRetGoType    string   // set by checker: Go return type for mutating obj method (empty if void)
}

func (c *CallExpr) Pos() token.Pos { return c.TokenPos }
func (c *CallExpr) nodeMarker()    {}

// IndexExpr represents: object[index]
type IndexExpr struct {
	TokenPos               token.Pos
	EndPos                 token.Pos
	Object                 Node
	Index                  Node
	StrIndex               bool     // set by checker when indexing a string
	HashmapIndex           bool     // set by checker when indexing a hashmap
	HashmapTupleStruct     string   // set by checker: struct name for hashmap(tuple(...), V) indexing
	HashmapTupleFieldTypes []string // set by checker: Go types for hashmap(tuple) conversion
	HashmapDefaultVal      Node     // set by checker: default value for missing keys
}

func (i *IndexExpr) Pos() token.Pos { return i.TokenPos }
func (i *IndexExpr) nodeMarker()    {}

// SliceExpr represents: object[low:high]
type SliceExpr struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Object   Node
	Low      Node // nil if omitted ([:high])
	High     Node // nil if omitted ([low:])
	StrSlice bool // set by checker when slicing a string
}

func (s *SliceExpr) Pos() token.Pos { return s.TokenPos }
func (s *SliceExpr) nodeMarker()    {}

// FieldExpr represents: object.field
type FieldExpr struct {
	TokenPos        token.Pos
	EndPos          token.Pos
	Object          Node
	Field           string
	TupleAccess     bool   // set by checker when accessing tuple elements with .N
	TupleIndex      int    // tuple element index for .N access
	TupleElemGoType string // concrete Go type for tuple element assertions
}

func (f *FieldExpr) Pos() token.Pos { return f.TokenPos }
func (f *FieldExpr) nodeMarker()    {}

// TupleLitExpr represents: tuple(expr, expr, ...) or tuple(name=expr, name=expr, ...)
type TupleLitExpr struct {
	TokenPos    token.Pos
	LParenPos   token.Pos
	EndPos      token.Pos
	Elements    []Node
	Names       []string // nil for positional, same length as Elements when named
	Shorthand   bool     // true for (a, b), false for Tuple(a, b)
	MultiReturn bool     // true when desugared from `return a, b;`
}

func (t *TupleLitExpr) Pos() token.Pos { return t.TokenPos }
func (t *TupleLitExpr) nodeMarker()    {}

// IdentExpr represents a variable reference.
type IdentExpr struct {
	TokenPos token.Pos
	Name     string
}

func (i *IdentExpr) Pos() token.Pos { return i.TokenPos }
func (i *IdentExpr) nodeMarker()    {}

// IntLitExpr represents an integer literal.
type IntLitExpr struct {
	TokenPos token.Pos
	Value    int64
	Raw      string // original source literal (e.g., "1_000_000")
}

func (i *IntLitExpr) Pos() token.Pos { return i.TokenPos }
func (i *IntLitExpr) nodeMarker()    {}

// FloatLitExpr represents a float literal.
type FloatLitExpr struct {
	TokenPos token.Pos
	Value    float64
	Raw      string // original source literal (e.g., "3.0")
}

func (f *FloatLitExpr) Pos() token.Pos { return f.TokenPos }
func (f *FloatLitExpr) nodeMarker()    {}

// StringLitExpr represents a string literal.
type StringLitExpr struct {
	TokenPos token.Pos
	EndLine  int // ending line (differs from TokenPos.Line for multiline strings)
	Value    string
	Raw      string // original source literal including quotes
}

func (s *StringLitExpr) Pos() token.Pos { return s.TokenPos }
func (s *StringLitExpr) nodeMarker()    {}

// BoolLitExpr represents a boolean literal.
type BoolLitExpr struct {
	TokenPos token.Pos
	Value    bool
}

func (b *BoolLitExpr) Pos() token.Pos { return b.TokenPos }
func (b *BoolLitExpr) nodeMarker()    {}

// NilExpr represents the nil literal.
type NilExpr struct {
	TokenPos token.Pos
}

func (n *NilExpr) Pos() token.Pos { return n.TokenPos }
func (n *NilExpr) nodeMarker()    {}

// ArrayLitExpr represents: [expr, expr, ...]
type ArrayLitExpr struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Elements []Node
	GoType   string // optional concrete Go slice type for empty literals (set by checker)
}

func (a *ArrayLitExpr) Pos() token.Pos { return a.TokenPos }
func (a *ArrayLitExpr) nodeMarker()    {}

// HashmapEntry represents one key: value pair in a hashmap literal.
type HashmapEntry struct {
	TokenPos token.Pos
	EndPos   token.Pos
	Key      Node
	Value    Node
}

// HashmapLitExpr represents: {} or {key: value, ...}
type HashmapLitExpr struct {
	TokenPos        token.Pos
	EndPos          token.Pos
	Entries         []HashmapEntry
	KeyGoType       string   // concrete Go key type (set by checker)
	ValGoType       string   // concrete Go value type (set by checker)
	TupleStruct     string   // set by checker when key type is a tuple
	TupleFieldTypes []string // set by checker: Go types of tuple fields for tuple keys
}

func (h *HashmapLitExpr) Pos() token.Pos { return h.TokenPos }
func (h *HashmapLitExpr) nodeMarker()    {}

// NamedArgExpr represents a named argument: name=value
type NamedArgExpr struct {
	TokenPos token.Pos
	Name     string
	Value    Node
}

func (n *NamedArgExpr) Pos() token.Pos { return n.TokenPos }
func (n *NamedArgExpr) nodeMarker()    {}

// InterpStringExpr represents a string with interpolated expressions: "hello {name}"
type InterpStringExpr struct {
	TokenPos token.Pos
	EndLine  int    // ending line (differs from TokenPos.Line for multiline strings)
	Raw      string // original source literal including quotes
	Parts    []InterpPart
}

func (s *InterpStringExpr) Pos() token.Pos { return s.TokenPos }
func (s *InterpStringExpr) nodeMarker()    {}

// ClosureExpr represents an anonymous function: fn(params) [-> type] expr|block
type ClosureExpr struct {
	TokenPos             token.Pos
	Params               []Param
	ReturnType           *TypeExpr // nil = infer
	Body                 Node      // single expr or *Block
	GoParams             string    // set by checker: "x int"
	GoReturn             string    // set by checker: "int"
	TupleDestructGoTypes []string  // set by checker for multi-param closures on tuple arrays
}

func (c *ClosureExpr) Pos() token.Pos { return c.TokenPos }
func (c *ClosureExpr) nodeMarker()    {}

// InterpPart is one segment of an interpolated string.
type InterpPart struct {
	IsExpr bool
	Lit    string // text content (when IsExpr is false)
	Expr   Node   // parsed expression (when IsExpr is true)
}
