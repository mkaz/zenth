package checker

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mkaz/zenth/pkg/ast"
	"github.com/mkaz/zenth/pkg/lexer"
	"github.com/mkaz/zenth/pkg/parser"
	"github.com/mkaz/zenth/pkg/token"
)

// FuncInfo stores function metadata for type checking.
type FuncInfo struct {
	Name        string
	Params      []ZType
	ParamNames  []string
	Return      ZType
	Receiver    string // empty for free functions
	NumRequired int    // number of params without defaults
	MutatesSelf bool   // true for obj methods that mutate self
}

// ObjInfo stores obj metadata.
type ObjInfo struct {
	Name     string
	Fields   map[string]ZType
	Order    []string        // field order for codegen
	Defaults map[string]bool // fields that have default values
}

// EnumInfo stores enum metadata.
type EnumInfo struct {
	Name     string
	Variants map[string]string // variant name -> string value
	Order    []string          // variant order
}

// ModuleInfo holds exported symbols from a local .zn module.
type ModuleInfo struct {
	Name  string
	Funcs map[string]*FuncInfo
	Objs  map[string]*ObjInfo
	Enums map[string]*EnumInfo
}

// Checker performs type checking and semantic analysis on a Zenth AST.
type Checker struct {
	scope           *Scope
	funcs           map[string]*FuncInfo // "name" or "Type.name"
	objs            map[string]*ObjInfo
	enums           map[string]*EnumInfo
	modules         map[string]bool
	builtinModules  map[string]string      // alias/name -> canonical builtin module name (e.g. "http")
	localModules    map[string]*ModuleInfo // local module symbol tables
	sourceDir       string                 // directory of the source file being checked
	typeAliases     map[string]*ast.TypeExpr
	errors          []string
	currentFunc     *FuncInfo // for checking return types
	inTestFunc      bool      // true while checking a top-level fn test_* body
	pendingFlagName string    // set before checking a let/var value for Flag()
}

// New creates a new Checker.
func New() *Checker {
	global := NewScope(nil)

	c := &Checker{
		scope:          global,
		funcs:          make(map[string]*FuncInfo),
		objs:           make(map[string]*ObjInfo),
		enums:          make(map[string]*EnumInfo),
		modules:        make(map[string]bool),
		builtinModules: make(map[string]string),
		localModules:   make(map[string]*ModuleInfo),
		typeAliases:    make(map[string]*ast.TypeExpr),
	}

	// Known module names for qualified calls (fmt.println, math.sqrt, etc.).
	c.modules["fmt"] = true
	c.modules["math"] = true
	c.modules["os"] = true
	c.modules["strings"] = true
	c.modules["str"] = true
	c.modules["io"] = true

	// Register built-in functions
	c.funcs["Print"] = &FuncInfo{
		Name:   "Print",
		Params: []ZType{TypeStr},
		Return: TypeVoid,
	}
	c.funcs["Println"] = &FuncInfo{
		Name:   "Println",
		Params: []ZType{TypeStr},
		Return: TypeVoid,
	}
	c.funcs["Len"] = &FuncInfo{
		Name:   "Len",
		Params: []ZType{TypeStr}, // overloaded for slices too
		Return: TypeInt,
	}
	c.funcs["Str"] = &FuncInfo{
		Name:   "Str",
		Params: []ZType{TypeInt},
		Return: TypeStr,
	}
	c.funcs["Exit"] = &FuncInfo{
		Name:        "Exit",
		Params:      []ZType{TypeInt},
		Return:      TypeVoid,
		NumRequired: 0,
	}
	c.funcs["Range"] = &FuncInfo{
		Name:   "Range",
		Params: []ZType{TypeInt, TypeInt},
		Return: TypeRange,
	}
	c.funcs["Rangei"] = &FuncInfo{
		Name:   "Rangei",
		Params: []ZType{TypeInt, TypeInt},
		Return: TypeRangei,
	}
	c.funcs["File"] = &FuncInfo{
		Name:   "File",
		Params: []ZType{TypeStr},
		Return: TypeFile,
	}
	c.funcs["Int"] = &FuncInfo{
		Name:   "Int",
		Params: []ZType{TypeInt},
		Return: TypeInt,
	}
	c.funcs["Float"] = &FuncInfo{
		Name:   "Float",
		Params: []ZType{TypeFloat},
		Return: TypeFloat,
	}
	c.funcs["Env"] = &FuncInfo{
		Name:        "Env",
		Params:      []ZType{TypeStr, TypeStr},
		Return:      TypeStr,
		NumRequired: 1,
	}
	c.funcs["Input"] = &FuncInfo{
		Name:   "Input",
		Params: []ZType{TypeStr},
		Return: TypeStr,
	}
	c.funcs["Ord"] = &FuncInfo{
		Name:   "Ord",
		Params: []ZType{TypeStr},
		Return: TypeInt,
	}
	c.funcs["Chr"] = &FuncInfo{
		Name:   "Chr",
		Params: []ZType{TypeInt},
		Return: TypeStr,
	}

	// Register built-in constants
	global.Define(&Symbol{Name: "INT_MAX", Type: TypeInt, IsConst: true})
	global.Define(&Symbol{Name: "INT_MIN", Type: TypeInt, IsConst: true})

	return c
}

func startsWithUpper(name string) bool {
	if name == "" || name == "_" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(name)
	if r == utf8.RuneError {
		return false
	}
	return unicode.IsUpper(r)
}

func (c *Checker) validateLowercaseIdentifier(pos token.Pos, kind, name string) {
	if startsWithUpper(name) {
		c.errorf(pos, "%s name must start with a lowercase letter: %s", kind, name)
	}
}

// NewWithDir creates a Checker that resolves local imports relative to sourceDir.
func NewWithDir(sourceDir string) *Checker {
	c := New()
	c.sourceDir = sourceDir
	return c
}

func (c *Checker) errorf(pos token.Pos, format string, args ...any) {
	msg := fmt.Sprintf("%s: %s", pos, fmt.Sprintf(format, args...))
	c.errors = append(c.errors, msg)
}

func (c *Checker) pushScope() {
	c.scope = NewScope(c.scope)
}

func (c *Checker) popScope() {
	c.scope = c.scope.parent
}

// Check performs type checking on a Program.
func (c *Checker) Check(prog *ast.Program) error {
	// Pre-pass: register type aliases, imports, enums, and obj shells so objs
	// and functions can reference types declared anywhere (including self via Array/Hashmap).
	for _, stmt := range prog.Stmts {
		if s, ok := stmt.(*ast.TypeAliasDecl); ok {
			c.typeAliases[s.Name] = s.Type
		}
	}
	for _, stmt := range prog.Stmts {
		switch s := stmt.(type) {
		case *ast.ImportDecl:
			c.registerImport(s)
		case *ast.EnumDecl:
			c.registerEnum(s)
		case *ast.ObjDecl:
			c.objs[s.Name] = &ObjInfo{
				Name:     s.Name,
				Fields:   make(map[string]ZType),
				Defaults: make(map[string]bool),
			}
		}
	}

	// Pass 1a: resolve obj field types and verify no direct recursive value cycles
	for _, stmt := range prog.Stmts {
		if s, ok := stmt.(*ast.ObjDecl); ok {
			c.registerObjFields(s)
		}
	}
	c.checkObjCycles(prog)

	// Pass 1b: check obj defaults and register all methods and functions
	for _, stmt := range prog.Stmts {
		switch s := stmt.(type) {
		case *ast.ObjDecl:
			c.registerObjDefaultsAndMethods(s)
		case *ast.FnDecl:
			c.registerFunc(s)
		}
	}

	// Pre-detect obj method mutations so Pass 2 can reject mutating obj method calls on 'let' bindings.
	var objDecls []*ast.ObjDecl
	for _, stmt := range prog.Stmts {
		if d, ok := stmt.(*ast.ObjDecl); ok {
			objDecls = append(objDecls, d)
		}
	}
	detectObjMethodMutations(objDecls, c.objs, c.funcs)

	// Pass 2: check all declarations
	for _, stmt := range prog.Stmts {
		c.checkNode(stmt)
	}

	// Pass 3: determine which obj methods mutate self (pointer vs value receiver)
	// and annotate calls to mutating obj methods for codegen.
	c.analyzeMethodMutations(prog)

	if len(c.errors) > 0 {
		var result strings.Builder
		result.WriteString("type errors:\n")
		for _, e := range c.errors {
			result.WriteString("  " + e + "\n")
		}
		return fmt.Errorf("%s", result.String())
	}
	return nil
}

func (c *Checker) registerObjFields(s *ast.ObjDecl) {
	info := c.objs[s.Name]
	if info == nil {
		info = &ObjInfo{
			Name:     s.Name,
			Fields:   make(map[string]ZType),
			Defaults: make(map[string]bool),
		}
		c.objs[s.Name] = info
	}
	for _, f := range s.Fields {
		t := c.resolveTypeExpr(f.Type)
		info.Fields[f.Name] = t
		info.Order = append(info.Order, f.Name)
	}
}

func (c *Checker) registerObjDefaultsAndMethods(s *ast.ObjDecl) {
	info := c.objs[s.Name]
	for _, f := range s.Fields {
		if f.Default != nil {
			t := info.Fields[f.Name]
			defType := c.checkNode(f.Default)
			if defType == TypeNil {
				if _, isObj := t.(*ObjType); isObj {
					c.errorf(f.Default.Pos(), "cannot use nil as %s (objects are value types and cannot be nil)", t)
				}
			} else if !c.isTypedEmptyLiteralAssignment(f.Default, t, defType) && !t.Equals(defType) {
				c.errorf(s.Pos(), "default value for field '%s' has type %s, expected %s", f.Name, defType, t)
			}
			info.Defaults[f.Name] = true
		}
	}

	// Register methods defined inside the obj
	for _, m := range s.Methods {
		c.registerFunc(m)
	}
}

func (c *Checker) checkObjCycles(prog *ast.Program) {
	objPos := make(map[string]token.Pos)
	for _, stmt := range prog.Stmts {
		if s, ok := stmt.(*ast.ObjDecl); ok {
			objPos[s.Name] = s.Pos()
		}
	}
	const (
		unvisited = 0
		visiting  = 1
		done      = 2
	)
	state := make(map[string]int)
	var dfs func(name string) bool
	dfs = func(name string) bool {
		if state[name] == visiting {
			return true
		}
		if state[name] == done {
			return false
		}
		state[name] = visiting
		if info, ok := c.objs[name]; ok {
			for _, fieldName := range info.Order {
				if ft, ok := info.Fields[fieldName].(*ObjType); ok && ft.Module == "" {
					if dfs(ft.Name) {
						return true
					}
				}
			}
		}
		state[name] = done
		return false
	}
	for _, stmt := range prog.Stmts {
		if s, ok := stmt.(*ast.ObjDecl); ok {
			if state[s.Name] == unvisited && dfs(s.Name) {
				c.errorf(objPos[s.Name], "invalid recursive obj type '%s' (value objects cannot directly contain themselves)", s.Name)
			}
		}
	}
}

func (c *Checker) registerObj(s *ast.ObjDecl) {
	c.registerObjFields(s)
	c.registerObjDefaultsAndMethods(s)
}

func (c *Checker) registerEnum(e *ast.EnumDecl) {
	info := &EnumInfo{
		Name:     e.Name,
		Variants: make(map[string]string),
	}
	for _, v := range e.Variants {
		val := v.Name // default: variant name is the string value
		if v.StrValue != nil {
			val = v.StrValue.Value
		}
		info.Variants[v.Name] = val
		info.Order = append(info.Order, v.Name)
	}
	c.enums[e.Name] = info
}

func (c *Checker) registerFunc(f *ast.FnDecl) {
	if f.OwnerObj == "" {
		c.validateLowercaseIdentifier(f.Pos(), "function", f.Name)
	}
	info := &FuncInfo{Name: f.Name}
	for _, p := range f.Params {
		pt := c.resolveTypeExpr(p.Type)
		info.Params = append(info.Params, pt)
		info.ParamNames = append(info.ParamNames, p.Name)
		if p.Default == nil {
			info.NumRequired++
		} else {
			// Type-check default value against declared param type
			defType := c.checkNode(p.Default)
			if defType == TypeNil {
				if _, isObj := pt.(*ObjType); isObj {
					c.errorf(p.Default.Pos(), "cannot use nil as %s (objects are value types and cannot be nil)", pt)
				}
			} else if !pt.Equals(defType) {
				c.errorf(f.Pos(), "default value for '%s' has type %s, expected %s", p.Name, defType, pt)
			}
		}
	}
	if f.ReturnType != nil {
		info.Return = c.resolveTypeExpr(f.ReturnType)
	} else {
		info.Return = TypeVoid
	}
	if f.OwnerObj != "" {
		info.Receiver = f.OwnerObj
		key := f.OwnerObj + "." + f.Name
		c.funcs[key] = info
	} else {
		c.funcs[f.Name] = info
	}
}

func (c *Checker) registerImport(imp *ast.ImportDecl) {
	if imp.IsLocal {
		c.loadLocalModule(imp)
		return
	}
	// Catch likely mistakes: paths like "src/task" or "lib/utils" that look local
	// but are missing the "./" prefix. Go external imports (import_go) use domain
	// paths like "github.com/..." so we skip those.
	if !imp.IsGoExternal && strings.Contains(imp.Path, "/") && !strings.Contains(imp.Path, ".") {
		c.errorf(imp.Pos(), "import path %q looks like a local module but is missing './' prefix (use './%s' instead)", imp.Path, imp.Path)
		return
	}
	if !imp.IsGoExternal && imp.Path == "http" {
		name := imp.Alias
		if name == "" {
			name = "http"
		}
		c.builtinModules[name] = "http"
		c.modules[name] = true
		return
	}
	if imp.Alias != "" {
		c.modules[imp.Alias] = true
		return
	}
	c.modules[path.Base(imp.Path)] = true
}

func (c *Checker) isModuleName(name string) bool {
	return c.modules[name]
}

// loadLocalModule parses a local .zn module and registers its exported symbols.
func (c *Checker) loadLocalModule(imp *ast.ImportDecl) {
	moduleName := imp.Alias
	if moduleName == "" {
		rel := strings.TrimPrefix(imp.Path, "./")
		rel = strings.TrimPrefix(rel, "../")
		moduleName = filepath.Base(rel)
	}

	znFiles, err := ResolveModuleFiles(c.sourceDir, imp.Path)
	if err != nil {
		c.errorf(imp.Pos(), "%v", err)
		return
	}

	// sub-checker for resolving types within the module
	sub := New()

	// First pass: parse all files and register obj/enum types
	type parsedFile struct {
		name string
		prog *ast.Program
	}
	var parsedFiles []parsedFile
	var modObjDecls []*ast.ObjDecl
	for _, znFile := range znFiles {
		prog, err := parseZnFile(znFile)
		if err != nil {
			c.errorf(imp.Pos(), "error loading module %s: %v", znFile, err)
			continue
		}
		parsedFiles = append(parsedFiles, parsedFile{znFile, prog})
		for _, stmt := range prog.Stmts {
			switch s := stmt.(type) {
			case *ast.ObjDecl:
				sub.objs[s.Name] = &ObjInfo{
					Name:     s.Name,
					Fields:   make(map[string]ZType),
					Defaults: make(map[string]bool),
				}
				modObjDecls = append(modObjDecls, s)
			case *ast.EnumDecl:
				sub.registerEnum(s)
			}
		}
	}
	for _, s := range modObjDecls {
		sub.registerObjFields(s)
	}
	for _, s := range modObjDecls {
		sub.registerObjDefaultsAndMethods(s)
	}
	detectObjMethodMutations(modObjDecls, sub.objs, sub.funcs)

	mi := &ModuleInfo{
		Name:  moduleName,
		Funcs: make(map[string]*FuncInfo),
		Objs:  make(map[string]*ObjInfo),
		Enums: make(map[string]*EnumInfo),
	}

	// Second pass: extract exported symbols
	for _, pf := range parsedFiles {
		for _, stmt := range pf.prog.Stmts {
			switch s := stmt.(type) {
			case *ast.FnDecl:
				if s.Name == "main" {
					c.errorf(s.Pos(), "module file %s cannot define fn main", pf.name)
					continue
				}
				if strings.HasPrefix(s.Name, "test_") {
					continue // test functions are not exported from modules
				}
				fi := &FuncInfo{Name: s.Name}
				for _, p := range s.Params {
					fi.Params = append(fi.Params, sub.resolveTypeExpr(p.Type))
					fi.ParamNames = append(fi.ParamNames, p.Name)
					if p.Default == nil {
						fi.NumRequired++
					}
				}
				fi.Return = sub.resolveTypeExpr(s.ReturnType)
				mi.Funcs[s.Name] = fi
			case *ast.ObjDecl:
				oi := &ObjInfo{
					Name:     s.Name,
					Fields:   make(map[string]ZType),
					Defaults: make(map[string]bool),
				}
				for _, f := range s.Fields {
					oi.Fields[f.Name] = sub.resolveTypeExpr(f.Type)
					oi.Order = append(oi.Order, f.Name)
					if f.Default != nil {
						oi.Defaults[f.Name] = true
					}
				}
				mi.Objs[s.Name] = oi
				for _, m := range s.Methods {
					mFi := &FuncInfo{Name: m.Name, Receiver: s.Name, MutatesSelf: m.MutatesSelf}
					for _, p := range m.Params {
						mFi.Params = append(mFi.Params, sub.resolveTypeExpr(p.Type))
						mFi.ParamNames = append(mFi.ParamNames, p.Name)
						if p.Default == nil {
							mFi.NumRequired++
						}
					}
					mFi.Return = sub.resolveTypeExpr(m.ReturnType)
					mi.Funcs[s.Name+"."+m.Name] = mFi
				}
			case *ast.EnumDecl:
				mi.Enums[s.Name] = sub.enums[s.Name]
			}
		}
	}

	c.localModules[moduleName] = mi
	c.modules[moduleName] = true

	// Register the module's obj types and their methods into the main checker
	// so that method calls on module-returned objects type-check correctly.
	for objName, oi := range mi.Objs {
		c.objs[objName] = oi
	}
	for fnKey, fi := range mi.Funcs {
		// Only register method entries (contain ".") to avoid clobbering same-name free functions
		if strings.Contains(fnKey, ".") {
			c.funcs[fnKey] = fi
		}
	}
}

// ResolveModuleFiles finds all .zn files for a local import path relative to sourceDir.
func ResolveModuleFiles(sourceDir, importPath string) ([]string, error) {
	base := importPath
	if !filepath.IsAbs(importPath) {
		if sourceDir != "" {
			base = filepath.Join(sourceDir, importPath)
		}
	}
	// Normalize path (handles ./ and ../)
	base = filepath.Clean(base)

	// Try as .zn file
	if _, err := os.Stat(base + ".zn"); err == nil {
		return []string{base + ".zn"}, nil
	}
	// Try as directory
	if info, err := os.Stat(base); err == nil && info.IsDir() {
		entries, err := os.ReadDir(base)
		if err != nil {
			return nil, fmt.Errorf("cannot read directory %s: %w", base, err)
		}
		var files []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".zn") {
				files = append(files, filepath.Join(base, e.Name()))
			}
		}
		if len(files) == 0 {
			return nil, fmt.Errorf("no .zn files in directory %s", base)
		}
		return files, nil
	}
	return nil, fmt.Errorf("module not found: %s (looked for %s.zn and %s/)", importPath, base, base)
}

// parseZnFile lexes and parses a single .zn source file.
func parseZnFile(filename string) (*ast.Program, error) {
	src, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("cannot read: %w", err)
	}
	l := lexer.New(filename, string(src))
	tokens, err := l.Tokenize()
	if err != nil {
		return nil, fmt.Errorf("lex error: %w", err)
	}
	p := parser.New(tokens)
	return p.Parse()
}

func (c *Checker) resolveTypeExpr(t *ast.TypeExpr) ZType {
	if t == nil {
		return TypeVoid
	}
	if t.IsHashmap && len(t.Params) == 2 {
		return &HashmapType{
			Key:   c.resolveTypeExpr(t.Params[0]),
			Value: c.resolveTypeExpr(t.Params[1]),
		}
	}
	if t.IsSet && len(t.Params) > 0 {
		return &SetType{Elem: c.resolveTypeExpr(t.Params[0])}
	}
	if t.IsSlice && len(t.Params) > 0 {
		return &SliceType{Elem: c.resolveTypeExpr(t.Params[0])}
	}
	if t.IsFunc {
		params := make([]ZType, 0, len(t.Params))
		for _, p := range t.Params {
			params = append(params, c.resolveTypeExpr(p))
		}
		var ret ZType = TypeVoid
		if t.FuncReturn != nil {
			ret = c.resolveTypeExpr(t.FuncReturn)
		}
		return &FuncType{Params: params, Returns: ret}
	}
	if t.IsTuple {
		elems := make([]ZType, 0, len(t.Params))
		for _, p := range t.Params {
			elems = append(elems, c.resolveTypeExpr(p))
		}
		var names []string
		if len(t.ParamNames) > 0 {
			names = t.ParamNames
		}
		return &TupleType{Elems: elems, Names: names}
	}
	// Qualified type: module.Type (e.g., task.Task or http.Response)
	if t.Module != "" {
		if bm, ok := c.builtinModules[t.Module]; ok && bm == "http" {
			switch t.Name {
			case "Response":
				return TypeHttpResponse
			case "Client":
				return TypeHttpClient
			default:
				c.errorf(t.Pos(), "module %s has no type %s (available: Response, Client)", t.Module, t.Name)
				return TypeVoid
			}
		}
		if mi, ok := c.localModules[t.Module]; ok {
			if oi, ok := mi.Objs[t.Name]; ok {
				return &ObjType{Name: oi.Name, Module: t.Module, Fields: oi.Fields}
			}
			if ei, ok := mi.Enums[t.Name]; ok {
				return &EnumType{Name: ei.Name, Variants: ei.Variants}
			}
			c.errorf(t.Pos(), "module %s has no type %s", t.Module, t.Name)
			return TypeVoid
		}
		c.errorf(t.Pos(), "unknown module: %s", t.Module)
		return TypeVoid
	}
	if bt := LookupBuiltinType(t.Name); bt != nil {
		return bt
	}
	if st, ok := c.objs[t.Name]; ok {
		return &ObjType{Name: st.Name, Fields: st.Fields}
	}
	if ei, ok := c.enums[t.Name]; ok {
		return &EnumType{Name: ei.Name, Variants: ei.Variants}
	}
	if alias, ok := c.typeAliases[t.Name]; ok {
		return c.resolveTypeExpr(alias)
	}
	if c.scope != nil && c.scope.Lookup(t.Name) != nil {
		c.errorf(t.Pos(), "unknown type: %s ('%s' is a variable; use 'type %s = ...;' to define a type alias)", t.Name, t.Name, t.Name)
		return TypeVoid
	}
	c.errorf(t.Pos(), "unknown type: %s", t.Name)
	return TypeVoid
}

func (c *Checker) checkNode(node ast.Node) ZType {
	switch n := node.(type) {
	case *ast.FnDecl:
		return c.checkFnDecl(n)
	case *ast.ObjDecl:
		// Check methods defined inside the obj
		for _, m := range n.Methods {
			c.checkFnDecl(m)
		}
		return TypeVoid
	case *ast.EnumDecl:
		return TypeVoid
	case *ast.InterfaceDecl:
		return TypeVoid // TODO: check interface
	case *ast.ImportDecl:
		return TypeVoid
	case *ast.TypeAliasDecl:
		return TypeVoid
	case *ast.Block:
		return c.checkBlock(n)
	case *ast.LetStmt:
		return c.checkLetStmt(n)
	case *ast.VarStmt:
		return c.checkVarStmt(n)
	case *ast.ConstStmt:
		return c.checkConstStmt(n)
	case *ast.TupleDestructStmt:
		return c.checkTupleDestructStmt(n)
	case *ast.ArrayDestructStmt:
		return c.checkArrayDestructStmt(n)
	case *ast.AssignStmt:
		return c.checkAssignStmt(n)
	case *ast.MultiAssignStmt:
		return c.checkMultiAssignStmt(n)
	case *ast.ReturnStmt:
		return c.checkReturnStmt(n)
	case *ast.IfStmt:
		return c.checkIfStmt(n)
	case *ast.ForStmt:
		return c.checkForStmt(n)
	case *ast.ForInStmt:
		return c.checkForInStmt(n)
	case *ast.LoopStmt:
		return c.checkLoopStmt(n)
	case *ast.MatchStmt:
		return c.checkMatchStmt(n)
	case *ast.BreakStmt, *ast.ContinueStmt:
		return TypeVoid
	case *ast.IncDecStmt:
		t := c.checkNode(n.Operand)
		c.checkAssignableTarget(n.Pos(), n.Operand)
		if !IsNumeric(t) {
			c.errorf(n.Pos(), "++/-- requires numeric type, got %s", t)
		}
		return TypeVoid
	case *ast.ExprStmt:
		return c.checkNode(n.Expr)
	case *ast.BinaryExpr:
		return c.checkBinaryExpr(n)
	case *ast.UnaryExpr:
		return c.checkUnaryExpr(n)
	case *ast.CallExpr:
		return c.checkCallExpr(n)
	case *ast.FieldExpr:
		return c.checkFieldExpr(n)
	case *ast.IndexExpr:
		return c.checkIndexExpr(n)
	case *ast.SliceExpr:
		return c.checkSliceExpr(n)
	case *ast.IdentExpr:
		return c.checkIdentExpr(n)
	case *ast.IntLitExpr:
		return TypeInt
	case *ast.FloatLitExpr:
		return TypeFloat
	case *ast.StringLitExpr:
		return TypeStr
	case *ast.BoolLitExpr:
		return TypeBool
	case *ast.NilExpr:
		return TypeNil
	case *ast.ArrayLitExpr:
		return c.checkArrayLit(n)
	case *ast.HashmapLitExpr:
		return c.checkHashmapLit(n)
	case *ast.TupleLitExpr:
		return c.checkTupleLit(n)
	case *ast.NamedArgExpr:
		return c.checkNode(n.Value)
	case *ast.IfExpr:
		return c.checkIfExpr(n)
	case *ast.MatchExpr:
		return c.checkMatchExpr(n)
	case *ast.GroupedExpr:
		return c.checkNode(n.Expr)
	case *ast.ClosureExpr:
		return c.checkClosureExpr(n, nil)
	case *ast.InterpStringExpr:
		for _, part := range n.Parts {
			if part.IsExpr {
				c.checkNode(part.Expr)
			}
		}
		return TypeStr
	default:
		c.errorf(node.Pos(), "unhandled node type in checker: %T", node)
		return TypeVoid
	}
}

func (c *Checker) checkSortedArgs(e *ast.CallExpr) {
	c.checkSortedOrderArgs(e, "sorted")
}

func (c *Checker) checkSortedOrderArgs(e *ast.CallExpr, name string) {
	if len(e.Args) > 1 {
		c.errorf(e.Pos(), "%s() takes 0 or 1 arguments, got %d", name, len(e.Args))
		return
	}
	if len(e.Args) == 0 {
		return
	}

	arg := e.Args[0]
	value := arg
	if named, ok := arg.(*ast.NamedArgExpr); ok {
		if named.Name != "order" {
			c.errorf(named.Pos(), "%s() has no parameter named '%s'", name, named.Name)
		}
		value = named.Value
	}

	c.checkNode(value)
	strLit, ok := value.(*ast.StringLitExpr)
	if !ok {
		c.errorf(value.Pos(), "%s() argument must be a string literal (\"asc\" or \"desc\")", name)
		return
	}
	lower := strings.ToLower(strLit.Value)
	if lower != "asc" && lower != "desc" {
		c.errorf(value.Pos(), "%s() argument must be \"asc\" or \"desc\", got %q", name, strLit.Value)
	}
}

func (c *Checker) checkJsonMethod(e *ast.CallExpr) ZType {
	seen := make(map[string]bool)
	for _, arg := range e.Args {
		na, ok := arg.(*ast.NamedArgExpr)
		if !ok {
			c.checkNode(arg)
			c.errorf(arg.Pos(), "json() only accepts named arguments (pretty, indent)")
			continue
		}
		if seen[na.Name] {
			c.errorf(na.Pos(), "json() duplicate option '%s'", na.Name)
			c.checkNode(na.Value)
			continue
		}
		seen[na.Name] = true
		valType := c.checkNode(na.Value)
		switch na.Name {
		case "pretty":
			if !valType.Equals(TypeBool) {
				c.errorf(na.Value.Pos(), "json() 'pretty' must be Bool, got %s", valType)
			}
		case "indent":
			if !IsInteger(valType) {
				c.errorf(na.Value.Pos(), "json() 'indent' must be Int, got %s", valType)
			}
		default:
			c.errorf(na.Pos(), "json() unknown option '%s' (available: pretty, indent)", na.Name)
		}
	}
	e.JsonMethod = true
	return TypeStr
}

func (c *Checker) checkFnDecl(f *ast.FnDecl) ZType {
	prev := c.currentFunc
	prevInTest := c.inTestFunc
	info := c.funcs[f.Name]
	if f.OwnerObj != "" {
		info = c.funcs[f.OwnerObj+"."+f.Name]
	} else if strings.HasPrefix(f.Name, "test_") {
		c.inTestFunc = true
	}
	c.currentFunc = info

	c.pushScope()

	// Bind self for methods
	if f.OwnerObj != "" {
		if st, ok := c.objs[f.OwnerObj]; ok {
			selfType := &ObjType{Name: st.Name, Fields: st.Fields}
			c.scope.Define(&Symbol{Name: "self", Type: selfType})
		}
	}

	// Bind parameters
	for i, p := range f.Params {
		c.scope.Define(&Symbol{Name: p.Name, Type: info.Params[i], IsParam: true})
	}

	c.checkNode(f.Body)
	c.popScope()
	c.currentFunc = prev
	c.inTestFunc = prevInTest
	return TypeVoid
}

func (c *Checker) checkBlock(b *ast.Block) ZType {
	c.pushScope()
	for _, stmt := range b.Stmts {
		c.checkNode(stmt)
	}
	c.popScope()
	return TypeVoid
}

func (c *Checker) checkLetStmt(s *ast.LetStmt) ZType {
	c.validateLowercaseIdentifier(s.Pos(), "variable", s.Name)
	c.pendingFlagName = s.Name
	valType := c.checkNode(s.Value)
	c.pendingFlagName = ""
	if s.Type != nil {
		declared := c.resolveTypeExpr(s.Type)
		if c.isTypedEmptyLiteralAssignment(s.Value, declared, valType) {
			valType = declared
		} else if valType == TypeNil {
			if _, isObj := declared.(*ObjType); isObj {
				c.errorf(s.Pos(), "cannot use nil as %s (objects are value types and cannot be nil)", declared)
			}
		} else if !declared.Equals(valType) {
			c.reportTypeMismatch(s.Pos(), s.Value, valType, declared)
		}
		valType = declared
	} else {
		c.checkUntypedEmptyHashmap(s.Value, valType)
	}
	sym := &Symbol{Name: s.Name, Type: valType, Mutable: false}
	if call, ok := s.Value.(*ast.CallExpr); ok && call.HashmapDefaultVal != nil {
		sym.DefaultExpr = call.HashmapDefaultVal
	}
	c.scope.Define(sym)
	return TypeVoid
}

func (c *Checker) checkVarStmt(s *ast.VarStmt) ZType {
	c.validateLowercaseIdentifier(s.Pos(), "variable", s.Name)
	c.pendingFlagName = s.Name
	valType := c.checkNode(s.Value)
	c.pendingFlagName = ""
	if s.Type != nil {
		declared := c.resolveTypeExpr(s.Type)
		if c.isTypedEmptyLiteralAssignment(s.Value, declared, valType) {
			valType = declared
		} else if valType == TypeNil {
			if _, isObj := declared.(*ObjType); isObj {
				c.errorf(s.Pos(), "cannot use nil as %s (objects are value types and cannot be nil)", declared)
			}
		} else if !declared.Equals(valType) {
			c.reportTypeMismatch(s.Pos(), s.Value, valType, declared)
		}
		valType = declared
	} else {
		c.checkUntypedEmptyHashmap(s.Value, valType)
	}
	sym := &Symbol{Name: s.Name, Type: valType, Mutable: true}
	if call, ok := s.Value.(*ast.CallExpr); ok && call.HashmapDefaultVal != nil {
		sym.DefaultExpr = call.HashmapDefaultVal
	}
	c.scope.Define(sym)
	return TypeVoid
}

func (c *Checker) checkConstStmt(s *ast.ConstStmt) ZType {
	c.validateLowercaseIdentifier(s.Pos(), "variable", s.Name)
	valType := c.checkNode(s.Value)
	if s.Type != nil {
		declared := c.resolveTypeExpr(s.Type)
		if c.isTypedEmptyLiteralAssignment(s.Value, declared, valType) {
			valType = declared
		} else if valType == TypeNil {
			if _, isObj := declared.(*ObjType); isObj {
				c.errorf(s.Pos(), "cannot use nil as %s (objects are value types and cannot be nil)", declared)
			}
		} else if !declared.Equals(valType) {
			c.reportTypeMismatch(s.Pos(), s.Value, valType, declared)
		}
		valType = declared
	} else {
		c.checkUntypedEmptyHashmap(s.Value, valType)
	}
	c.scope.Define(&Symbol{Name: s.Name, Type: valType, IsConst: true})
	return TypeVoid
}

func (c *Checker) checkTupleDestructStmt(s *ast.TupleDestructStmt) ZType {
	valueType := c.checkNode(s.Value)
	tt, ok := valueType.(*TupleType)
	if !ok {
		c.errorf(s.Pos(), "tuple destructuring requires tuple value, got %s", valueType)
		for _, name := range s.Names {
			if name == "_" {
				continue
			}
			c.validateLowercaseIdentifier(s.Pos(), "variable", name)
			sym := &Symbol{Name: name, Type: TypeVoid}
			switch s.Kind {
			case token.Var:
				sym.Mutable = true
			case token.Const:
				sym.IsConst = true
			}
			c.scope.Define(sym)
		}
		return TypeVoid
	}
	if len(tt.Elems) != len(s.Names) {
		c.errorf(s.Pos(), "tuple destructuring arity mismatch: %d names, %d values", len(s.Names), len(tt.Elems))
		return TypeVoid
	}
	s.ElemGoTypes = make([]string, len(tt.Elems))
	for i, name := range s.Names {
		s.ElemGoTypes[i] = goTypeName(tt.Elems[i])
		if name == "_" {
			continue
		}
		c.validateLowercaseIdentifier(s.Pos(), "variable", name)
		sym := &Symbol{Name: name, Type: tt.Elems[i]}
		switch s.Kind {
		case token.Var:
			sym.Mutable = true
		case token.Const:
			sym.IsConst = true
		}
		c.scope.Define(sym)
	}
	return TypeVoid
}

func (c *Checker) checkArrayDestructStmt(s *ast.ArrayDestructStmt) ZType {
	valueType := c.checkNode(s.Value)
	st, ok := valueType.(*SliceType)
	if !ok {
		c.errorf(s.Pos(), "array destructuring requires array value, got %s", valueType)
		for _, name := range s.Names {
			if name == "_" {
				continue
			}
			c.validateLowercaseIdentifier(s.Pos(), "variable", name)
			sym := &Symbol{Name: name, Type: TypeVoid}
			switch s.Kind {
			case token.Var:
				sym.Mutable = true
			case token.Const:
				sym.IsConst = true
			}
			c.scope.Define(sym)
		}
		return TypeVoid
	}
	s.ElemType = goTypeName(st.Elem)
	for _, name := range s.Names {
		if name == "_" {
			continue
		}
		c.validateLowercaseIdentifier(s.Pos(), "variable", name)
		sym := &Symbol{Name: name, Type: st.Elem}
		switch s.Kind {
		case token.Var:
			sym.Mutable = true
		case token.Const:
			sym.IsConst = true
		}
		c.scope.Define(sym)
	}
	return TypeVoid
}

// rootIdent returns the root identifier of a path expression (x, x.f, x[i], etc.).
func rootIdent(node ast.Node) *ast.IdentExpr {
	switch n := node.(type) {
	case *ast.IdentExpr:
		return n
	case *ast.FieldExpr:
		return rootIdent(n.Object)
	case *ast.IndexExpr:
		return rootIdent(n.Object)
	case *ast.GroupedExpr:
		return rootIdent(n.Expr)
	default:
		return nil
	}
}

// checkAssignableTarget enforces immutability for direct assignments, field/index writes, and ++/--.
func (c *Checker) checkAssignableTarget(pos token.Pos, target ast.Node) {
	if ident, ok := target.(*ast.IdentExpr); ok {
		sym := c.scope.Lookup(ident.Name)
		if sym != nil && !sym.Mutable {
			c.errorf(pos, "cannot assign to immutable variable '%s' (use 'var' instead of 'let')", ident.Name)
		}
		if sym != nil && sym.IsConst {
			c.errorf(pos, "cannot assign to constant '%s'", ident.Name)
		}
		return
	}
	if root := rootIdent(target); root != nil && root.Name != "self" {
		sym := c.scope.Lookup(root.Name)
		if sym != nil && !sym.Mutable && !sym.IsParam {
			if sym.IsConst {
				c.errorf(pos, "cannot mutate constant '%s'", root.Name)
			} else {
				c.errorf(pos, "cannot mutate immutable variable '%s' (use 'var' instead of 'let')", root.Name)
			}
		}
	}
}

// checkMutatingMethod enforces immutability when calling a mutating method on a receiver.
func (c *Checker) checkMutatingMethod(pos token.Pos, receiver ast.Node, method string) {
	root := rootIdent(receiver)
	if root == nil || root.Name == "self" {
		return
	}
	sym := c.scope.Lookup(root.Name)
	if sym != nil && !sym.Mutable && !sym.IsParam {
		if sym.IsConst {
			c.errorf(pos, "cannot call %s() on constant '%s'", method, root.Name)
		} else {
			c.errorf(pos, "cannot call %s() on immutable variable '%s' (use 'var' instead of 'let')", method, root.Name)
		}
	}
}

func (c *Checker) checkAssignStmt(s *ast.AssignStmt) ZType {
	targetType := c.checkNode(s.Target)
	valueType := c.checkNode(s.Value)

	if field, ok := s.Target.(*ast.FieldExpr); ok && field.TupleAccess {
		c.errorf(s.Pos(), "cannot assign to tuple element .%d", field.TupleIndex)
	}

	// Check mutability
	c.checkAssignableTarget(s.Pos(), s.Target)

	if s.Op == token.Assign {
		if c.isTypedEmptyLiteralAssignment(s.Value, targetType, valueType) {
			return TypeVoid
		}
		if valueType == TypeNil {
			if _, isObj := targetType.(*ObjType); isObj {
				c.errorf(s.Pos(), "cannot use nil as %s (objects are value types and cannot be nil)", targetType)
			}
		} else if !targetType.Equals(valueType) {
			c.reportTypeMismatch(s.Pos(), s.Value, valueType, targetType)
		}
	} else {
		// Compound assignment (+=, -=, etc.)
		if !IsNumeric(targetType) {
			// Allow string concatenation with +=
			if s.Op == token.PlusAssign && targetType.Equals(TypeStr) && valueType.Equals(TypeStr) {
				return TypeVoid
			}
			c.errorf(s.Pos(), "compound assignment requires numeric type, got %s", targetType)
		}
	}
	return TypeVoid
}

func (c *Checker) checkMultiAssignStmt(s *ast.MultiAssignStmt) ZType {
	if len(s.Targets) != len(s.Values) {
		c.errorf(s.Pos(), "multi-assign: %d targets but %d values", len(s.Targets), len(s.Values))
		return TypeVoid
	}
	for i, target := range s.Targets {
		targetType := c.checkNode(target)
		valueType := c.checkNode(s.Values[i])
		if field, ok := target.(*ast.FieldExpr); ok && field.TupleAccess {
			c.errorf(s.Pos(), "cannot assign to tuple element .%d", field.TupleIndex)
		}
		// Check mutability
		c.checkAssignableTarget(s.Pos(), target)
		if valueType == TypeNil {
			if _, isObj := targetType.(*ObjType); isObj {
				c.errorf(s.Pos(), "cannot use nil as %s (objects are value types and cannot be nil)", targetType)
			}
		} else if !targetType.Equals(valueType) {
			if c.isTypedEmptyLiteralAssignment(s.Values[i], targetType, valueType) {
				continue
			}
			c.reportTypeMismatch(s.Pos(), s.Values[i], valueType, targetType)
		}
	}
	return TypeVoid
}

func (c *Checker) checkReturnStmt(s *ast.ReturnStmt) ZType {
	if c.currentFunc == nil {
		c.errorf(s.Pos(), "return outside of function")
		return TypeVoid
	}
	if s.Value == nil {
		if c.currentFunc.Return != TypeVoid {
			c.errorf(s.Pos(), "function expects return type %s", c.currentFunc.Return)
		}
		return TypeVoid
	}
	valType := c.checkNode(s.Value)
	if c.currentFunc.Return != TypeVoid {
		if c.isTypedEmptyLiteralAssignment(s.Value, c.currentFunc.Return, valType) {
			return TypeVoid
		}
		if valueType := valType; valueType == TypeNil {
			if _, isObj := c.currentFunc.Return.(*ObjType); isObj {
				c.errorf(s.Pos(), "cannot use nil as %s (objects are value types and cannot be nil)", c.currentFunc.Return)
			}
		} else if !c.currentFunc.Return.Equals(valType) {
			c.errorf(s.Pos(), "return type mismatch: expected %s, got %s", c.currentFunc.Return, valType)
		}
	}
	return TypeVoid
}

func (c *Checker) checkIfStmt(s *ast.IfStmt) ZType {
	condType := c.checkNode(s.Condition)
	if !condType.Equals(TypeBool) {
		c.errorf(s.Condition.Pos(), "if condition must be Bool, got %s", condType)
	}
	c.checkNode(s.Body)
	if s.Else != nil {
		c.checkNode(s.Else)
	}
	return TypeVoid
}

func (c *Checker) checkForStmt(s *ast.ForStmt) ZType {
	c.pushScope()
	if s.Init != nil {
		c.checkNode(s.Init)
	}
	if s.Condition != nil {
		condType := c.checkNode(s.Condition)
		if !condType.Equals(TypeBool) {
			c.errorf(s.Condition.Pos(), "for condition must be Bool, got %s", condType)
		}
	}
	if s.Post != nil {
		c.checkNode(s.Post)
	}
	// Check body without pushing scope again (block will push its own)
	for _, stmt := range s.Body.Stmts {
		c.checkNode(stmt)
	}
	c.popScope()
	return TypeVoid
}

func (c *Checker) checkForInStmt(s *ast.ForInStmt) ZType {
	iterType := c.checkNode(s.Iterable)

	// Helper to define a loop variable in scope, skipping "_" discard
	defineLoopVar := func(name string, typ ZType) {
		if name != "_" {
			c.validateLowercaseIdentifier(s.Pos(), "variable", name)
			c.scope.Define(&Symbol{Name: name, Type: typ})
		}
	}

	c.pushScope()

	// Tuple destructuring: for (a, b) in expr
	if len(s.DestructNames) > 0 {
		// Determine the element type
		var elemType ZType
		switch t := iterType.(type) {
		case *SliceType:
			elemType = t.Elem
		default:
			c.errorf(s.Pos(), "tuple destructuring requires an array, got %s", iterType)
			for _, stmt := range s.Body.Stmts {
				c.checkNode(stmt)
			}
			c.popScope()
			return TypeVoid
		}

		tt, ok := elemType.(*TupleType)
		if !ok {
			c.errorf(s.Pos(), "tuple destructuring requires an array of tuples, got Array(%s)", elemType)
			for _, stmt := range s.Body.Stmts {
				c.checkNode(stmt)
			}
			c.popScope()
			return TypeVoid
		}

		if len(s.DestructNames) != len(tt.Elems) {
			c.errorf(s.Pos(), "tuple destructuring: expected %d names, got %d", len(tt.Elems), len(s.DestructNames))
		}

		var goTypes []string
		for i, name := range s.DestructNames {
			if i < len(tt.Elems) {
				defineLoopVar(name, tt.Elems[i])
				goTypes = append(goTypes, goTypeName(tt.Elems[i]))
			}
		}
		s.DestructGoTypes = goTypes

		for _, stmt := range s.Body.Stmts {
			c.checkNode(stmt)
		}
		c.popScope()
		return TypeVoid
	}

	switch t := iterType.(type) {
	case *RangeType:
		s.IterRange = true
		s.IterRangeInclusive = t.Inclusive
		if s.Index != "" {
			defineLoopVar(s.Index, TypeInt)
		}
		defineLoopVar(s.Value, TypeInt)
	case *SliceType:
		if s.Index != "" {
			defineLoopVar(s.Index, TypeInt)
		}
		defineLoopVar(s.Value, t.Elem)
	case *HashmapType:
		s.IterHashmap = true
		if tt, ok := t.Key.(*TupleType); ok {
			s.IterHashmapTupleStruct = tupleStructName(tt)
			s.IterHashmapTupleFieldTypes = tupleFieldGoTypes(tt)
		}
		if s.Index != "" {
			defineLoopVar(s.Index, t.Key)
			defineLoopVar(s.Value, t.Value)
		} else {
			// for v in m iterates over keys only
			defineLoopVar(s.Value, t.Key)
		}
	case *SetType:
		s.IterSet = true
		if s.Index != "" {
			c.errorf(s.Pos(), "set iteration does not support index variable")
		}
		if tt, ok := t.Elem.(*TupleType); ok {
			s.IterSetTupleStruct = tupleStructName(tt)
			s.IterSetTupleFieldTypes = tupleFieldGoTypes(tt)
		}
		defineLoopVar(s.Value, t.Elem)
	default:
		if iterType.Equals(TypeStr) {
			s.IterStr = true
			if s.Index != "" {
				defineLoopVar(s.Index, TypeInt)
			}
			defineLoopVar(s.Value, TypeStr)
		} else {
			c.errorf(s.Pos(), "cannot iterate over %s", iterType)
		}
	}

	for _, stmt := range s.Body.Stmts {
		c.checkNode(stmt)
	}
	c.popScope()
	return TypeVoid
}

func (c *Checker) checkLoopStmt(s *ast.LoopStmt) ZType {
	countType := c.checkNode(s.Count)
	if !countType.Equals(TypeInt) {
		c.errorf(s.Count.Pos(), "for-range count must be Int, got %s", countType)
	}
	for _, stmt := range s.Body.Stmts {
		c.checkNode(stmt)
	}
	return TypeVoid
}

func (c *Checker) checkMatchStmt(s *ast.MatchStmt) ZType {
	c.checkNode(s.Subject)
	for _, arm := range s.Arms {
		c.checkNode(arm.Pattern)
		c.checkNode(arm.Body)
	}
	return TypeVoid
}

func (c *Checker) checkBinaryExpr(e *ast.BinaryExpr) ZType {
	left := c.checkNode(e.Left)
	right := c.checkNode(e.Right)

	switch e.Op {
	case token.Plus:
		// Allow string concatenation
		if left.Equals(TypeStr) && right.Equals(TypeStr) {
			return TypeStr
		}
		if IsNumeric(left) && left.Equals(right) {
			return left
		}
		if promoted := PromoteNumeric(left, right); promoted != nil {
			c.annotatePromotion(e, left, right, promoted)
			return promoted
		}
		// Slice concatenation
		if ls, ok := left.(*SliceType); ok {
			if rs, ok := right.(*SliceType); ok {
				if ls.Elem.Equals(rs.Elem) {
					e.SliceConcat = true
					return left
				}
				c.errorf(e.Pos(), "cannot concatenate %s and %s (element types differ)", left, right)
				return left
			}
		}
		c.errorf(e.Pos(), "cannot add %s and %s", left, right)
		return left

	case token.Minus, token.Star, token.Slash, token.Percent:
		if IsNumeric(left) && left.Equals(right) {
			return left
		}
		if promoted := PromoteNumeric(left, right); promoted != nil {
			c.annotatePromotion(e, left, right, promoted)
			return promoted
		}
		c.errorf(e.Pos(), "cannot use %s with %s and %s", e.Op, left, right)
		return left

	case token.Eq, token.Neq:
		if _, leftObj := left.(*ObjType); leftObj {
			if right == TypeNil {
				c.errorf(e.Pos(), "cannot compare %s with nil (objects are value types and cannot be nil)", left)
			} else if !left.Equals(right) {
				c.errorf(e.Pos(), "cannot compare %s and %s", left, right)
			} else if !isComparableType(left) {
				c.errorf(e.Pos(), "cannot compare %s with %s (obj contains non-comparable fields)", left, e.Op)
			}
			return TypeBool
		}
		if _, rightObj := right.(*ObjType); rightObj {
			if left == TypeNil {
				c.errorf(e.Pos(), "cannot compare %s with nil (objects are value types and cannot be nil)", right)
			} else if !left.Equals(right) {
				c.errorf(e.Pos(), "cannot compare %s and %s", left, right)
			}
			return TypeBool
		}
		if IsNumeric(left) && IsNumeric(right) && !left.Equals(right) {
			if promoted := PromoteNumeric(left, right); promoted != nil {
				c.annotatePromotion(e, left, right, promoted)
			}
		}
		return TypeBool

	case token.Lt, token.Gt, token.Lte, token.Gte:
		if IsNumeric(left) && left.Equals(right) {
			return TypeBool
		}
		if promoted := PromoteNumeric(left, right); promoted != nil {
			c.annotatePromotion(e, left, right, promoted)
			return TypeBool
		}
		c.errorf(e.Pos(), "cannot compare %s and %s", left, right)
		return TypeBool

	case token.In:
		switch rt := right.(type) {
		case *BuiltinType:
			if rt.Equals(TypeStr) {
				if !left.Equals(TypeStr) {
					c.errorf(e.Left.Pos(), "'in' on Str requires Str left operand, got %s", left)
				}
				e.InKind = "str"
				return TypeBool
			}
		case *RangeType:
			if !IsInteger(left) {
				c.errorf(e.Left.Pos(), "'in' on Range requires Int left operand, got %s", left)
			}
			e.InKind = "range"
			return TypeBool
		case *SliceType:
			if !isComparableType(rt.Elem) {
				if _, isObj := rt.Elem.(*ObjType); isObj {
					c.errorf(e.Pos(), "'in' cannot be used on Array(%s) (obj contains non-comparable fields)", rt.Elem)
				} else {
					c.errorf(e.Pos(), "'in' cannot be used on Array(%s) (element type is not comparable)", rt.Elem)
				}
			}
			if !rt.Elem.Equals(left) {
				c.errorf(e.Left.Pos(), "'in' left operand type %s does not match array element type %s", left, rt.Elem)
			}
			if _, isTuple := rt.Elem.(*TupleType); isTuple {
				e.InKind = "slice_deep"
			} else {
				e.InKind = "slice"
			}
			return TypeBool
		case *HashmapType:
			if !rt.Key.Equals(left) {
				c.errorf(e.Left.Pos(), "'in' left operand type %s does not match hashmap key type %s", left, rt.Key)
			}
			e.InKind = "hashmap"
			if tt, ok := rt.Key.(*TupleType); ok {
				e.InTupleStruct = tupleStructName(tt)
				e.InTupleFieldTypes = tupleFieldGoTypes(tt)
			}
			return TypeBool
		case *SetType:
			if !rt.Elem.Equals(left) {
				c.errorf(e.Left.Pos(), "'in' left operand type %s does not match set element type %s", left, rt.Elem)
			}
			e.InKind = "set"
			if tt, ok := rt.Elem.(*TupleType); ok {
				e.InTupleStruct = tupleStructName(tt)
				e.InTupleFieldTypes = tupleFieldGoTypes(tt)
			}
			return TypeBool
		}
		c.errorf(e.Pos(), "cannot use 'in' operator on %s (supported: Str, Range, Array, Hashmap, Set)", right)
		return TypeBool

	case token.And, token.Or:
		if !left.Equals(TypeBool) || !right.Equals(TypeBool) {
			c.errorf(e.Pos(), "logical operators require Bool operands, got %s and %s", left, right)
		}
		return TypeBool

	case token.BitAnd, token.BitOr:
		if !left.Equals(TypeInt) || !right.Equals(TypeInt) {
			c.errorf(e.Pos(), "bitwise operators require Int operands, got %s and %s", left, right)
		}
		return TypeInt
	}

	return TypeVoid
}

func (c *Checker) annotatePromotion(e *ast.BinaryExpr, left, right, promoted ZType) {
	if !left.Equals(promoted) {
		e.PromoteLeft = goTypeName(promoted)
	}
	if !right.Equals(promoted) {
		e.PromoteRight = goTypeName(promoted)
	}
}

func (c *Checker) checkUnaryExpr(e *ast.UnaryExpr) ZType {
	operand := c.checkNode(e.Operand)
	switch e.Op {
	case token.Not:
		if !operand.Equals(TypeBool) {
			c.errorf(e.Pos(), "! requires Bool, got %s", operand)
		}
		return TypeBool
	case token.Minus:
		if !IsNumeric(operand) {
			c.errorf(e.Pos(), "- requires numeric type, got %s", operand)
		}
		return operand
	}
	return operand
}

func (c *Checker) checkCallExpr(e *ast.CallExpr) ZType {
	// Handle method calls: obj.method(args)
	if field, ok := e.Callee.(*ast.FieldExpr); ok {
		// Args built-in: Args.flag(), Args.args()
		if ident, ok := field.Object.(*ast.IdentExpr); ok && ident.Name == "Args" {
			switch field.Field {
			case "flag":
				return c.checkFlagCall(e)
			case "args":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "Args.args() takes no arguments, got %d", len(e.Args))
				}
				e.ArgsCall = true
				return &SliceType{Elem: TypeStr}
			default:
				c.errorf(e.Pos(), "Args has no method '%s' (available: flag, args)", field.Field)
				return TypeVoid
			}
		}

		// Date built-in: Date.today(), Date.from()
		if ident, ok := field.Object.(*ast.IdentExpr); ok && ident.Name == "Date" {
			switch field.Field {
			case "today":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "Date.today() takes no arguments, got %d", len(e.Args))
				}
				e.DateCall = "today"
				return TypeDate
			case "from":
				if len(e.Args) < 1 || len(e.Args) > 2 {
					c.errorf(e.Pos(), "Date.from() takes 1 or 2 arguments (date_string, format), got %d", len(e.Args))
				}
				for _, arg := range e.Args {
					argType := c.checkNode(arg)
					if !argType.Equals(TypeStr) {
						c.errorf(arg.Pos(), "Date.from() arguments must be Str, got %s", argType)
					}
				}
				e.DateCall = "from"
				return TypeDate
			default:
				c.errorf(e.Pos(), "Date has no method '%s' (available: today, from)", field.Field)
				return TypeVoid
			}
		}

		// Module function call (fmt.println, math.sqrt, http.get, etc.)
		if ident, ok := field.Object.(*ast.IdentExpr); ok && c.isModuleName(ident.Name) {
			// Built-in Zenth module (e.g., http)
			if bm, ok := c.builtinModules[ident.Name]; ok && bm == "http" {
				return c.checkHttpModuleCall(e, ident.Name, field.Field)
			}
			// Local module — type-check properly
			if mi, ok := c.localModules[ident.Name]; ok {
				return c.checkLocalModuleCall(e, mi, ident.Name, field.Field)
			}
			// Stdlib module — check args but skip signature validation
			for _, arg := range e.Args {
				if named, ok := arg.(*ast.NamedArgExpr); ok {
					c.errorf(named.Pos(), "named arguments are not supported for module call %s.%s", ident.Name, field.Field)
					c.checkNode(named.Value)
					continue
				}
				c.checkNode(arg)
			}
			return TypeVoid
		}

		objType := c.checkNode(field.Object)
		if objType.Equals(TypeVoid) {
			for _, arg := range e.Args {
				c.checkNode(arg)
			}
			return TypeVoid
		}
		methodKey := ""
		if st, ok := objType.(*ObjType); ok {
			methodKey = st.Name + "." + field.Field
		}
		if info, ok := c.funcs[methodKey]; ok {
			if info.MutatesSelf {
				c.checkMutatingMethod(e.Pos(), field.Object, field.Field)
			}
			e.ResolvedFunc = methodKey
			c.checkArgs(e, info)
			return info.Return
		}
		// Built-in .json() method on objects (user-defined json() method takes precedence)
		if _, ok := objType.(*ObjType); ok && field.Field == "json" {
			return c.checkJsonMethod(e)
		}
		// Check for built-in slice methods
		if sliceType, ok := objType.(*SliceType); ok {
			switch field.Field {
			case "pop":
				c.checkMutatingMethod(e.Pos(), field.Object, "pop")
				if len(e.Args) > 1 {
					c.errorf(e.Pos(), "pop() takes 0 or 1 arguments, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !IsInteger(argType) {
						c.errorf(e.Args[0].Pos(), "pop() index must be Int, got %s", argType)
					}
				}
				e.SliceMethod = true
				return sliceType.Elem
			case "add":
				c.checkMutatingMethod(e.Pos(), field.Object, "add")
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "add() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !sliceType.Elem.Equals(argType) {
						c.errorf(e.Args[0].Pos(), "add() argument type %s does not match slice element type %s", argType, sliceType.Elem)
					}
				}
				e.SliceMethod = true
				return TypeVoid
			case "push":
				c.checkMutatingMethod(e.Pos(), field.Object, "push")
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "push() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !sliceType.Elem.Equals(argType) {
						c.errorf(e.Args[0].Pos(), "push() argument type %s does not match slice element type %s", argType, sliceType.Elem)
					}
				}
				e.SliceMethod = true
				return TypeVoid
			case "length":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "length() takes no arguments, got %d", len(e.Args))
				}
				e.SliceMethod = true
				return TypeInt
			case "is_empty":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "is_empty() takes no arguments, got %d", len(e.Args))
				}
				e.SliceMethod = true
				return TypeBool
			case "last":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "last() takes no arguments, got %d", len(e.Args))
				}
				e.SliceMethod = true
				return sliceType.Elem
			case "contains":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "contains() takes exactly 1 argument, got %d", len(e.Args))
				}
				if !isComparableType(sliceType.Elem) {
					if _, isObj := sliceType.Elem.(*ObjType); isObj {
						c.errorf(e.Pos(), "contains() cannot be used on Array(%s) (obj contains non-comparable fields)", sliceType.Elem)
					} else {
						c.errorf(e.Pos(), "contains() cannot be used on Array(%s) (element type is not comparable)", sliceType.Elem)
					}
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !sliceType.Elem.Equals(argType) {
						c.errorf(e.Args[0].Pos(), "contains() argument type %s does not match slice element type %s", argType, sliceType.Elem)
					}
				}
				if _, isTuple := sliceType.Elem.(*TupleType); isTuple {
					e.SliceContainsDeep = true
				}
				e.SliceMethod = true
				return TypeBool
			case "exists":
				for _, arg := range e.Args {
					c.checkNode(arg)
				}
				c.errorf(e.Pos(), "type %s has no method 'exists' (use .contains() or 'in')", objType)
				return TypeBool
			case "get":
				if len(e.Args) != 2 {
					c.errorf(e.Pos(), "get() takes exactly 2 arguments (index, default), got %d", len(e.Args))
					return sliceType.Elem
				}
				idxType := c.checkNode(e.Args[0])
				if !IsInteger(idxType) {
					c.errorf(e.Args[0].Pos(), "get() index must be Int, got %s", idxType)
				}
				defType := c.checkNode(e.Args[1])
				if !sliceType.Elem.Equals(defType) {
					c.errorf(e.Args[1].Pos(), "get() default type %s does not match element type %s", defType, sliceType.Elem)
				}
				e.SliceMethod = true
				return sliceType.Elem
			case "enumerate":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "enumerate() takes no arguments, got %d", len(e.Args))
				}
				e.SliceMethod = true
				return &SliceType{Elem: &TupleType{Elems: []ZType{TypeInt, sliceType.Elem}}}
			case "map":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "map() takes exactly 1 argument, got %d", len(e.Args))
					return &SliceType{Elem: TypeVoid}
				}
				if closure, ok := e.Args[0].(*ast.ClosureExpr); ok {
					// Multi-param closure on tuple array: destructure
					if tt, ok := sliceType.Elem.(*TupleType); ok && len(closure.Params) == len(tt.Elems) && len(closure.Params) > 1 {
						closureType := c.checkClosureExprTuple(closure, tt)
						ft, ok := closureType.(*FuncType)
						if !ok {
							return &SliceType{Elem: TypeVoid}
						}
						e.SliceMethod = true
						return &SliceType{Elem: ft.Returns}
					}
					closureType := c.checkClosureExpr(closure, sliceType.Elem)
					ft, ok := closureType.(*FuncType)
					if !ok {
						return &SliceType{Elem: TypeVoid}
					}
					e.SliceMethod = true
					return &SliceType{Elem: ft.Returns}
				}
				// Accept any expression that resolves to a compatible FuncType
				argType := c.checkNode(e.Args[0])
				if ft, ok := argType.(*FuncType); ok {
					if len(ft.Params) != 1 {
						c.errorf(e.Args[0].Pos(), "map() function must take exactly 1 parameter, got %d", len(ft.Params))
					} else if !ft.Params[0].Equals(sliceType.Elem) {
						c.errorf(e.Args[0].Pos(), "map() function parameter type %s does not match element type %s", ft.Params[0], sliceType.Elem)
					}
					e.SliceMethod = true
					return &SliceType{Elem: ft.Returns}
				}
				c.errorf(e.Args[0].Pos(), "map() argument must be a closure or function")
				return &SliceType{Elem: TypeVoid}
			case "filter":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "filter() takes exactly 1 argument, got %d", len(e.Args))
					return sliceType
				}
				if closure, ok := e.Args[0].(*ast.ClosureExpr); ok {
					// Multi-param closure on tuple array: destructure
					if tt, ok := sliceType.Elem.(*TupleType); ok && len(closure.Params) == len(tt.Elems) && len(closure.Params) > 1 {
						closureType := c.checkClosureExprTuple(closure, tt)
						if ft, ok := closureType.(*FuncType); ok {
							if !ft.Returns.Equals(TypeBool) {
								c.errorf(e.Args[0].Pos(), "filter() closure must return Bool, got %s", ft.Returns)
							}
						}
						e.SliceMethod = true
						return sliceType
					}
					closureType := c.checkClosureExpr(closure, sliceType.Elem)
					if ft, ok := closureType.(*FuncType); ok {
						if !ft.Returns.Equals(TypeBool) {
							c.errorf(e.Args[0].Pos(), "filter() closure must return Bool, got %s", ft.Returns)
						}
					}
					e.SliceMethod = true
					return sliceType
				}
				// Accept any expression that resolves to a compatible FuncType
				argType := c.checkNode(e.Args[0])
				if ft, ok := argType.(*FuncType); ok {
					if len(ft.Params) != 1 {
						c.errorf(e.Args[0].Pos(), "filter() function must take exactly 1 parameter, got %d", len(ft.Params))
					} else if !ft.Params[0].Equals(sliceType.Elem) {
						c.errorf(e.Args[0].Pos(), "filter() function parameter type %s does not match element type %s", ft.Params[0], sliceType.Elem)
					}
					if !ft.Returns.Equals(TypeBool) {
						c.errorf(e.Args[0].Pos(), "filter() function must return Bool, got %s", ft.Returns)
					}
					e.SliceMethod = true
					return sliceType
				}
				c.errorf(e.Args[0].Pos(), "filter() argument must be a closure or function")
				return sliceType
			case "any":
				c.checkPredicateArg(e, "any", sliceType.Elem)
				e.SliceMethod = true
				return TypeBool
			case "all":
				c.checkPredicateArg(e, "all", sliceType.Elem)
				e.SliceMethod = true
				return TypeBool
			case "find":
				c.checkPredicateArg(e, "find", sliceType.Elem)
				e.SliceMethod = true
				return &TupleType{Elems: []ZType{sliceType.Elem, TypeBool}}
			case "to_int":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "to_int() takes no arguments, got %d", len(e.Args))
				}
				if !sliceType.Elem.Equals(TypeStr) {
					c.errorf(e.Pos(), "to_int() requires []Str, got %s", objType)
				}
				e.SliceMethod = true
				e.SliceConvTarget = "int"
				return &SliceType{Elem: TypeInt}
			case "to_float":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "to_float() takes no arguments, got %d", len(e.Args))
				}
				if !sliceType.Elem.Equals(TypeStr) {
					c.errorf(e.Pos(), "to_float() requires []Str, got %s", objType)
				}
				e.SliceMethod = true
				e.SliceConvTarget = "float64"
				return &SliceType{Elem: TypeFloat}
			case "to_str":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "to_str() takes no arguments, got %d", len(e.Args))
				}
				if !sliceType.Elem.Equals(TypeInt) && !sliceType.Elem.Equals(TypeFloat) {
					c.errorf(e.Pos(), "to_str() requires []Int or []Float, got %s", objType)
				}
				e.SliceMethod = true
				e.SliceConvTarget = "string"
				return &SliceType{Elem: TypeStr}
			case "max":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "max() takes no arguments, got %d", len(e.Args))
				}
				if !IsNumeric(sliceType.Elem) {
					c.errorf(e.Pos(), "max() requires a numeric array, got %s", objType)
				}
				e.SliceMethod = true
				return sliceType.Elem
			case "min":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "min() takes no arguments, got %d", len(e.Args))
				}
				if !IsNumeric(sliceType.Elem) {
					c.errorf(e.Pos(), "min() requires a numeric array, got %s", objType)
				}
				e.SliceMethod = true
				return sliceType.Elem
			case "sum":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "sum() takes no arguments, got %d", len(e.Args))
				}
				if !IsNumeric(sliceType.Elem) {
					c.errorf(e.Pos(), "sum() requires a numeric array, got %s", objType)
				}
				e.SliceMethod = true
				return sliceType.Elem
			case "total":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "total() takes no arguments, got %d", len(e.Args))
				}
				if !IsNumeric(sliceType.Elem) {
					c.errorf(e.Pos(), "total() requires a numeric array, got %s", objType)
				}
				e.SliceMethod = true
				return sliceType.Elem
			case "mean":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "mean() takes no arguments, got %d", len(e.Args))
				}
				if !IsNumeric(sliceType.Elem) {
					c.errorf(e.Pos(), "mean() requires a numeric array, got %s", objType)
				}
				e.SliceMethod = true
				return TypeFloat
			case "median":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "median() takes no arguments, got %d", len(e.Args))
				}
				if !IsNumeric(sliceType.Elem) {
					c.errorf(e.Pos(), "median() requires a numeric array, got %s", objType)
				}
				e.SliceMethod = true
				return TypeFloat
			case "stdev":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "stdev() takes no arguments, got %d", len(e.Args))
				}
				if !IsNumeric(sliceType.Elem) {
					c.errorf(e.Pos(), "stdev() requires a numeric array, got %s", objType)
				}
				e.SliceMethod = true
				return TypeFloat
			case "sorted":
				c.checkSortedArgs(e)
				if !IsNumeric(sliceType.Elem) && !sliceType.Elem.Equals(TypeStr) {
					c.errorf(e.Pos(), "sorted() requires a numeric or string array, got %s", objType)
				}
				e.SliceMethod = true
				return sliceType
			case "reduce":
				if len(e.Args) < 1 || len(e.Args) > 2 {
					c.errorf(e.Pos(), "reduce() takes 1 or 2 arguments (closure [, initial]), got %d", len(e.Args))
					return TypeVoid
				}
				if closure, ok := e.Args[0].(*ast.ClosureExpr); ok {
					if len(closure.Params) != 2 {
						c.errorf(e.Args[0].Pos(), "reduce() closure must take exactly 2 parameters, got %d", len(closure.Params))
						return TypeVoid
					}
					closureType := c.checkClosureExpr(closure, sliceType.Elem)
					ft, ok := closureType.(*FuncType)
					if !ok {
						return TypeVoid
					}
					if !ft.Returns.Equals(sliceType.Elem) {
						c.errorf(e.Args[0].Pos(), "reduce() closure must return %s, got %s", sliceType.Elem, ft.Returns)
					}
				} else {
					argType := c.checkNode(e.Args[0])
					if ft, ok := argType.(*FuncType); ok {
						if len(ft.Params) != 2 {
							c.errorf(e.Args[0].Pos(), "reduce() function must take exactly 2 parameters, got %d", len(ft.Params))
						}
						if !ft.Returns.Equals(sliceType.Elem) {
							c.errorf(e.Args[0].Pos(), "reduce() function must return %s, got %s", sliceType.Elem, ft.Returns)
						}
						e.ReduceReturnGoType = goTypeName(ft.Returns)
					} else {
						c.errorf(e.Args[0].Pos(), "reduce() first argument must be a closure or function")
						return TypeVoid
					}
				}
				if len(e.Args) == 2 {
					initType := c.checkNode(e.Args[1])
					if !initType.Equals(sliceType.Elem) {
						c.errorf(e.Args[1].Pos(), "reduce() initial value type %s does not match element type %s", initType, sliceType.Elem)
					}
				}
				e.SliceMethod = true
				return sliceType.Elem
			case "insert":
				c.checkMutatingMethod(e.Pos(), field.Object, "insert")
				if len(e.Args) != 2 {
					c.errorf(e.Pos(), "insert() takes exactly 2 arguments (index, elem), got %d", len(e.Args))
				}
				if len(e.Args) >= 1 {
					argType := c.checkNode(e.Args[0])
					if !IsInteger(argType) {
						c.errorf(e.Args[0].Pos(), "insert() index must be Int, got %s", argType)
					}
				}
				if len(e.Args) == 2 {
					argType := c.checkNode(e.Args[1])
					if !sliceType.Elem.Equals(argType) {
						c.errorf(e.Args[1].Pos(), "insert() element type %s does not match slice element type %s", argType, sliceType.Elem)
					}
				}
				e.SliceMethod = true
				return TypeVoid
			case "remove":
				c.checkMutatingMethod(e.Pos(), field.Object, "remove")
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "remove() takes exactly 1 argument (index), got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !IsInteger(argType) {
						c.errorf(e.Args[0].Pos(), "remove() index must be Int, got %s", argType)
					}
				}
				e.SliceMethod = true
				return TypeVoid
			case "repeat":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "repeat() takes exactly 1 argument (count), got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !IsInteger(argType) {
						c.errorf(e.Args[0].Pos(), "repeat() argument must be Int, got %s", argType)
					}
				}
				e.SliceMethod = true
				return sliceType
			case "extend":
				c.checkMutatingMethod(e.Pos(), field.Object, "extend")
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "extend() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if otherSlice, ok := argType.(*SliceType); !ok || !sliceType.Elem.Equals(otherSlice.Elem) {
						c.errorf(e.Args[0].Pos(), "extend() argument type %s does not match slice type %s", argType, objType)
					}
				}
				e.SliceMethod = true
				return TypeVoid
			case "rotate":
				c.checkMutatingMethod(e.Pos(), field.Object, "rotate")
				if len(e.Args) > 1 {
					c.errorf(e.Pos(), "rotate() takes 0 or 1 arguments, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !IsInteger(argType) {
						c.errorf(e.Args[0].Pos(), "rotate() argument must be Int, got %s", argType)
					}
				}
				e.SliceMethod = true
				return TypeVoid
			case "join":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "join() takes exactly 1 argument (separator), got %d", len(e.Args))
				}
				if !sliceType.Elem.Equals(TypeStr) {
					c.errorf(e.Pos(), "join() requires Array(Str), got %s", objType)
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[0].Pos(), "join() separator must be Str, got %s", argType)
					}
				}
				e.SliceMethod = true
				return TypeStr
			case "counts":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "counts() takes no arguments, got %d", len(e.Args))
				}
				if sliceType.Elem.Equals(TypeVoid) {
					c.errorf(e.Pos(), "counts() cannot be called on untyped empty array")
					return &HashmapType{Key: TypeVoid, Value: TypeInt}
				}
				if !isHashmapKeyType(sliceType.Elem) {
					c.errorf(e.Pos(), "counts() requires an array with comparable element type, got %s", objType)
					return &HashmapType{Key: sliceType.Elem, Value: TypeInt}
				}
				if tt, ok := sliceType.Elem.(*TupleType); ok {
					e.HashmapTupleStruct = tupleStructName(tt)
					e.HashmapTupleFieldTypes = tupleFieldGoTypes(tt)
				}
				e.SliceMethod = true
				return &HashmapType{Key: sliceType.Elem, Value: TypeInt}
			case "json":
				return c.checkJsonMethod(e)
			}
		}
		// Check for built-in file methods
		if objType.Equals(TypeFile) {
			switch field.Field {
			case "exists":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "exists() takes no arguments, got %d", len(e.Args))
				}
				e.SliceMethod = true
				return TypeBool
			case "read":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "read() takes no arguments, got %d", len(e.Args))
				}
				e.SliceMethod = true
				return TypeStr
			case "lines":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "lines() takes no arguments, got %d", len(e.Args))
				}
				e.SliceMethod = true
				return &SliceType{Elem: TypeStr}
			case "name":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "name() takes no arguments, got %d", len(e.Args))
				}
				e.SliceMethod = true
				return TypeStr
			case "ext":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "ext() takes no arguments, got %d", len(e.Args))
				}
				e.SliceMethod = true
				return TypeStr
			case "sections":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "sections() takes no arguments, got %d", len(e.Args))
				}
				e.SliceMethod = true
				return &SliceType{Elem: TypeStr}
			case "write":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "write() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[0].Pos(), "write() argument must be Str, got %s", argType)
					}
				}
				e.SliceMethod = true
				return TypeVoid
			case "append":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "append() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[0].Pos(), "append() argument must be Str, got %s", argType)
					}
				}
				e.SliceMethod = true
				return TypeVoid
			}
		}
		// Check for built-in date methods
		if objType.Equals(TypeDate) {
			switch field.Field {
			case "format":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "format() takes exactly 1 argument (format string), got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[0].Pos(), "format() argument must be Str, got %s", argType)
					}
				}
				e.DateMethod = "format"
				return TypeStr
			case "add", "sub":
				if len(e.Args) < 1 || len(e.Args) > 2 {
					c.errorf(e.Pos(), "%s() takes 1 or 2 arguments (value, unit), got %d", field.Field, len(e.Args))
				}
				if len(e.Args) >= 1 {
					argType := c.checkNode(e.Args[0])
					if !IsInteger(argType) {
						c.errorf(e.Args[0].Pos(), "%s() value must be Int, got %s", field.Field, argType)
					}
				}
				if len(e.Args) == 2 {
					argType := c.checkNode(e.Args[1])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[1].Pos(), "%s() unit must be Str, got %s", field.Field, argType)
					}
				}
				e.DateMethod = field.Field
				return TypeDate
			default:
				c.errorf(e.Pos(), "Date has no method '%s' (available: format, add, sub)", field.Field)
				return TypeVoid
			}
		}
		// Check for built-in http.Response and http.Client methods
		if objType.Equals(TypeHttpResponse) {
			return c.checkHttpResponseMethod(e, field.Field)
		}
		if objType.Equals(TypeHttpClient) {
			return c.checkHttpClientMethod(e, field.Field)
		}
		// Check for built-in range methods
		if _, ok := objType.(*RangeType); ok {
			switch field.Field {
			case "contains":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "contains() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !IsInteger(argType) {
						c.errorf(e.Args[0].Pos(), "contains() argument must be Int, got %s", argType)
					}
				}
				e.RangeMethod = true
				return TypeBool
			case "any":
				c.checkPredicateArg(e, "any", TypeInt)
				e.RangeMethod = true
				return TypeBool
			case "all":
				c.checkPredicateArg(e, "all", TypeInt)
				e.RangeMethod = true
				return TypeBool
			case "find":
				c.checkPredicateArg(e, "find", TypeInt)
				e.RangeMethod = true
				return &TupleType{Elems: []ZType{TypeInt, TypeBool}}
			default:
				c.errorf(e.Pos(), "range has no method %q", field.Field)
				for _, arg := range e.Args {
					c.checkNode(arg)
				}
				return TypeVoid
			}
		}
		// Check for built-in string methods
		if objType.Equals(TypeStr) {
			switch field.Field {
			case "to_int":
				if len(e.Args) > 1 {
					c.errorf(e.Pos(), "to_int() takes 0 or 1 arguments, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !IsInteger(argType) {
						c.errorf(e.Args[0].Pos(), "to_int() base must be Int, got %s", argType)
					}
				}
				e.SliceMethod = true
				return TypeInt
			case "to_float":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "to_float() takes no arguments, got %d", len(e.Args))
				}
				e.SliceMethod = true
				return TypeFloat
			}
		}

		// Check for built-in string methods
		if objType.Equals(TypeStr) {
			switch field.Field {
			case "split":
				if len(e.Args) > 1 {
					c.errorf(e.Pos(), "split() takes 0 or 1 arguments, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[0].Pos(), "split() separator must be Str, got %s", argType)
					}
				}
				e.StringMethod = "split"
				return &SliceType{Elem: TypeStr}
			case "split_once":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "split_once() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[0].Pos(), "split_once() separator must be Str, got %s", argType)
					}
				}
				e.StringMethod = "split_once"
				return &TupleType{Elems: []ZType{TypeStr, TypeStr}}
			case "upper":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "upper() takes no arguments, got %d", len(e.Args))
				}
				e.StringMethod = "upper"
				return TypeStr
			case "lower":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "lower() takes no arguments, got %d", len(e.Args))
				}
				e.StringMethod = "lower"
				return TypeStr
			case "starts_with":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "starts_with() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[0].Pos(), "starts_with() argument must be Str, got %s", argType)
					}
				}
				e.StringMethod = "starts_with"
				return TypeBool
			case "ends_with":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "ends_with() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[0].Pos(), "ends_with() argument must be Str, got %s", argType)
					}
				}
				e.StringMethod = "ends_with"
				return TypeBool
			case "strip":
				if len(e.Args) > 1 {
					c.errorf(e.Pos(), "strip() takes 0 or 1 arguments, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[0].Pos(), "strip() argument must be Str, got %s", argType)
					}
				}
				e.StringMethod = "strip"
				return TypeStr
			case "find":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "find() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[0].Pos(), "find() argument must be Str, got %s", argType)
					}
				}
				e.StringMethod = "find"
				return TypeInt
			case "count":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "count() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[0].Pos(), "count() argument must be Str, got %s", argType)
					}
				}
				e.StringMethod = "count"
				return TypeInt
			case "replace":
				if len(e.Args) < 2 || len(e.Args) > 3 {
					c.errorf(e.Pos(), "replace() takes 2 or 3 arguments, got %d", len(e.Args))
				}
				if len(e.Args) >= 1 {
					argType := c.checkNode(e.Args[0])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[0].Pos(), "replace() argument 1 must be Str, got %s", argType)
					}
				}
				if len(e.Args) >= 2 {
					argType := c.checkNode(e.Args[1])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[1].Pos(), "replace() argument 2 must be Str, got %s", argType)
					}
				}
				if len(e.Args) == 3 {
					argType := c.checkNode(e.Args[2])
					if !IsInteger(argType) {
						c.errorf(e.Args[2].Pos(), "replace() argument 3 must be Int, got %s", argType)
					}
				}
				e.StringMethod = "replace"
				return TypeStr
			case "length":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "length() takes no arguments, got %d", len(e.Args))
				}
				e.StringMethod = "length"
				return TypeInt
			case "is_empty":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "is_empty() takes no arguments, got %d", len(e.Args))
				}
				e.StringMethod = "is_empty"
				return TypeBool
			case "lines":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "lines() takes no arguments, got %d", len(e.Args))
				}
				e.StringMethod = "lines"
				return &SliceType{Elem: TypeStr}
			case "chars":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "chars() takes no arguments, got %d", len(e.Args))
				}
				e.StringMethod = "chars"
				return &SliceType{Elem: TypeStr}
			case "contains":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "contains() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[0].Pos(), "contains() argument must be Str, got %s", argType)
					}
				}
				e.StringMethod = "contains"
				return TypeBool
			case "strip_prefix":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "strip_prefix() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[0].Pos(), "strip_prefix() argument must be Str, got %s", argType)
					}
				}
				e.StringMethod = "strip_prefix"
				return TypeStr
			case "strip_suffix":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "strip_suffix() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[0].Pos(), "strip_suffix() argument must be Str, got %s", argType)
					}
				}
				e.StringMethod = "strip_suffix"
				return TypeStr
			case "repeat":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "repeat() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !IsInteger(argType) {
						c.errorf(e.Args[0].Pos(), "repeat() argument must be Int, got %s", argType)
					}
				}
				e.StringMethod = "repeat"
				return TypeStr
			case "is_digit":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "is_digit() takes no arguments, got %d", len(e.Args))
				}
				e.StringMethod = "is_digit"
				return TypeBool
			case "pad_left", "pad_right":
				if len(e.Args) < 1 || len(e.Args) > 2 {
					c.errorf(e.Pos(), "%s() takes 1 or 2 arguments (width, fill), got %d", field.Field, len(e.Args))
				}
				if len(e.Args) >= 1 {
					argType := c.checkNode(e.Args[0])
					if !IsInteger(argType) {
						c.errorf(e.Args[0].Pos(), "%s() width must be Int, got %s", field.Field, argType)
					}
				}
				if len(e.Args) == 2 {
					argType := c.checkNode(e.Args[1])
					if !argType.Equals(TypeStr) {
						c.errorf(e.Args[1].Pos(), "%s() fill must be Str, got %s", field.Field, argType)
					}
				}
				e.StringMethod = field.Field
				return TypeStr
			case "sorted":
				c.checkSortedArgs(e)
				e.StringMethod = "sorted"
				return TypeStr
			case "counts":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "counts() takes no arguments, got %d", len(e.Args))
				}
				e.StringMethod = "counts"
				return &HashmapType{Key: TypeStr, Value: TypeInt}
			case "json":
				if len(e.Args) == 0 {
					e.StringMethod = "json"
					return &HashmapType{Key: TypeStr, Value: TypeStr}
				}
				if len(e.Args) == 1 {
					if named, ok := e.Args[0].(*ast.NamedArgExpr); ok {
						c.errorf(named.Pos(), "json() on Str does not accept named argument '%s' (pass a target type, e.g. s.json(User), or no arguments for Hashmap(Str, Str))", named.Name)
						c.checkNode(named.Value)
						return TypeVoid
					}
					targetType := c.resolveTypeRefArg(e.Args[0])
					if targetType == nil {
						return TypeVoid
					}
					if hmType, ok := targetType.(*HashmapType); ok {
						_, isEnumKey := hmType.Key.(*EnumType)
						if !hmType.Key.Equals(TypeStr) && !IsInteger(hmType.Key) && !hmType.Key.Equals(TypeByte) && !isEnumKey {
							c.errorf(e.Args[0].Pos(), "json() requires a Hashmap with Str, Int, or Enum keys, got %s", targetType)
						}
					}
					e.StringMethod = "json"
					e.StrJsonGoType = goTypeName(targetType)
					return targetType
				}
				c.errorf(e.Pos(), "json() takes 0 or 1 arguments, got %d", len(e.Args))
				return TypeVoid
			}
		}

		if IsInteger(objType) {
			switch field.Field {
			case "to_base":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "to_base() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !IsInteger(argType) {
						c.errorf(e.Args[0].Pos(), "to_base() argument must be Int, got %s", argType)
					}
				}
				e.StringMethod = "to_base"
				return TypeStr
			case "sign":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "sign() takes no arguments, got %d", len(e.Args))
				}
				e.StringMethod = "sign"
				return TypeInt
			}
		}

		// Check for built-in hashmap methods
		if hmType, ok := objType.(*HashmapType); ok {
			// Propagate tuple key info for codegen
			if tt, ok := hmType.Key.(*TupleType); ok {
				e.HashmapTupleStruct = tupleStructName(tt)
				e.HashmapTupleFieldTypes = tupleFieldGoTypes(tt)
			}
			switch field.Field {
			case "keys":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "keys() takes no arguments, got %d", len(e.Args))
				}
				e.HashmapMethod = "keys"
				return &SliceType{Elem: hmType.Key}
			case "values":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "values() takes no arguments, got %d", len(e.Args))
				}
				e.HashmapMethod = "values"
				return &SliceType{Elem: hmType.Value}
			case "contains":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "contains() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !hmType.Key.Equals(argType) {
						c.errorf(e.Args[0].Pos(), "contains() argument type %s does not match hashmap key type %s", argType, hmType.Key)
					}
				}
				e.HashmapMethod = "contains"
				return TypeBool
			case "exists":
				for _, arg := range e.Args {
					c.checkNode(arg)
				}
				c.errorf(e.Pos(), "type %s has no method 'exists' (use .contains() or 'in')", objType)
				return TypeBool
			case "delete":
				c.checkMutatingMethod(e.Pos(), field.Object, "delete")
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "delete() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !hmType.Key.Equals(argType) {
						c.errorf(e.Args[0].Pos(), "delete() argument type %s does not match hashmap key type %s", argType, hmType.Key)
					}
				}
				e.HashmapMethod = "delete"
				return TypeVoid
			case "length":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "length() takes no arguments, got %d", len(e.Args))
				}
				e.HashmapMethod = "length"
				return TypeInt
			case "is_empty":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "is_empty() takes no arguments, got %d", len(e.Args))
				}
				e.HashmapMethod = "is_empty"
				return TypeBool
			case "sorted_keys":
				c.checkSortedOrderArgs(e, "sorted_keys")
				if !IsNumeric(hmType.Value) && !hmType.Value.Equals(TypeStr) {
					c.errorf(e.Pos(), "sorted_keys() requires a hashmap with numeric or string values, got %s", objType)
				}
				e.HashmapMethod = "sorted_keys"
				e.HashmapKeyOrdered = IsNumeric(hmType.Key) || hmType.Key.Equals(TypeStr)
				return &SliceType{Elem: hmType.Key}
			case "json":
				_, isEnumKey := hmType.Key.(*EnumType)
				if !hmType.Key.Equals(TypeStr) && !IsInteger(hmType.Key) && !hmType.Key.Equals(TypeByte) && !isEnumKey {
					c.errorf(e.Pos(), "json() requires a Hashmap with Str, Int, or Enum keys, got %s", objType)
				}
				return c.checkJsonMethod(e)
			}
		}

		// Check for built-in set methods
		if setType, ok := objType.(*SetType); ok {
			// Helper to annotate tuple struct info on the call expression
			annotateTupleStruct := func() {
				if tt, ok := setType.Elem.(*TupleType); ok {
					e.SetTupleStruct = tupleStructName(tt)
					e.SetTupleFieldTypes = tupleFieldGoTypes(tt)
				}
			}
			switch field.Field {
			case "add":
				c.checkMutatingMethod(e.Pos(), field.Object, "add")
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "add() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !setType.Elem.Equals(argType) {
						c.errorf(e.Args[0].Pos(), "add() argument type %s does not match set element type %s", argType, setType.Elem)
					}
				}
				e.SetMethod = "add"
				annotateTupleStruct()
				return TypeVoid
			case "contains":
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "contains() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !setType.Elem.Equals(argType) {
						c.errorf(e.Args[0].Pos(), "contains() argument type %s does not match set element type %s", argType, setType.Elem)
					}
				}
				e.SetMethod = "contains"
				annotateTupleStruct()
				return TypeBool
			case "exists":
				for _, arg := range e.Args {
					c.checkNode(arg)
				}
				c.errorf(e.Pos(), "type %s has no method 'exists' (use .contains() or 'in')", objType)
				return TypeBool
			case "remove":
				c.checkMutatingMethod(e.Pos(), field.Object, "remove")
				if len(e.Args) != 1 {
					c.errorf(e.Pos(), "remove() takes exactly 1 argument, got %d", len(e.Args))
				}
				if len(e.Args) == 1 {
					argType := c.checkNode(e.Args[0])
					if !setType.Elem.Equals(argType) {
						c.errorf(e.Args[0].Pos(), "remove() argument type %s does not match set element type %s", argType, setType.Elem)
					}
				}
				e.SetMethod = "remove"
				annotateTupleStruct()
				return TypeVoid
			case "length":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "length() takes no arguments, got %d", len(e.Args))
				}
				e.SetMethod = "length"
				return TypeInt
			case "counts":
				if len(e.Args) != 0 {
					c.errorf(e.Pos(), "counts() takes no arguments, got %d", len(e.Args))
				}
				e.SetMethod = "counts"
				annotateTupleStruct()
				return &HashmapType{Key: setType.Elem, Value: TypeInt}
			}
		}

		// Unknown method call on a typed value should be a semantic error.
		for _, arg := range e.Args {
			c.checkNode(arg)
		}
		c.errorf(e.Pos(), "type %s has no method '%s'", objType, field.Field)
		return TypeVoid
	}

	// Handle free function calls
	if ident, ok := e.Callee.(*ast.IdentExpr); ok {
		if isNumericBuiltin(ident.Name) {
			return c.checkNumericBuiltinCall(e, ident.Name)
		}
		if ident.Name == "Zip" {
			return c.checkZipCall(e)
		}
		if ident.Name == "Hashmap" {
			return c.checkHashmapConstructor(e)
		}
		if ident.Name == "Set" {
			return c.checkSetConstructor(e)
		}
		if ident.Name == "Assert" {
			return c.checkAssertCall(e)
		}
		if ident.Name == "AssertEq" {
			return c.checkAssertEqCall(e)
		}
		// Check if this is an obj constructor call
		if _, ok := c.objs[ident.Name]; ok {
			return c.checkObjConstructor(e, ident.Name)
		}
		// Check if this is a type alias constructor call (e.g. Grid(), Coord(1, 2), Visited())
		if aliasExpr, ok := c.typeAliases[ident.Name]; ok {
			return c.checkTypeAliasConstructor(e, ident.Name, aliasExpr)
		}
		if info, ok := c.funcs[ident.Name]; ok {
			if info.Receiver == "" && strings.HasPrefix(ident.Name, "test_") && !c.inTestFunc {
				c.errorf(e.Pos(), "cannot call test function %q from non-test code", ident.Name)
			}
			e.ResolvedFunc = ident.Name
			c.checkArgs(e, info)
			// Int(str, base) — two-argument form
			if info.Name == "Int" && len(e.Args) == 2 {
				argType := c.checkNode(e.Args[0])
				baseType := c.checkNode(e.Args[1])
				if !argType.Equals(TypeStr) {
					c.errorf(e.Args[0].Pos(), "Int() with base requires first argument to be Str, got %s", argType)
				}
				if !IsInteger(baseType) {
					c.errorf(e.Args[1].Pos(), "Int() base must be Int, got %s", baseType)
				}
				e.IntBaseCall = true
				return TypeInt
			}
			// Conversion builtins on slices: Int([]str) -> []int, etc.
			if (info.Name == "Int" || info.Name == "Float" || info.Name == "Str") && len(e.Args) == 1 {
				argType := c.checkNode(e.Args[0])
				if st, ok := argType.(*SliceType); ok {
					switch info.Name {
					case "Int":
						if st.Elem.Equals(TypeStr) {
							e.SliceConvFunc = "Int"
							return &SliceType{Elem: TypeInt}
						}
					case "Float":
						if st.Elem.Equals(TypeStr) {
							e.SliceConvFunc = "Float"
							return &SliceType{Elem: TypeFloat}
						}
					case "Str":
						e.SliceConvFunc = "Str"
						return &SliceType{Elem: TypeStr}
					}
				}
			}
			return info.Return
		}
		// Check if identifier is a variable holding a function value
		sym := c.scope.Lookup(ident.Name)
		if sym != nil {
			if ft, ok := sym.Type.(*FuncType); ok {
				if len(e.Args) != len(ft.Params) {
					c.errorf(e.Pos(), "%s() takes %d arguments, got %d", ident.Name, len(ft.Params), len(e.Args))
				}
				for i, arg := range e.Args {
					var argType ZType
					if i < len(ft.Params) {
						argType = c.checkArgWithFuncType(arg, ft.Params[i])
					} else {
						argType = c.checkNode(arg)
					}
					if i < len(ft.Params) && !ft.Params[i].Equals(argType) && !c.isTypedEmptyLiteralAssignment(arg, ft.Params[i], argType) {
						c.errorf(arg.Pos(), "argument %d: expected %s, got %s", i+1, ft.Params[i], argType)
					}
				}
				return ft.Returns
			}
		}
		c.errorf(e.Pos(), "undefined function: %s", ident.Name)
		return TypeVoid
	}

	// Type check args even if we can't resolve
	for _, arg := range e.Args {
		c.checkNode(arg)
	}
	return TypeVoid
}

// checkLocalModuleCall type-checks a call to a function or obj constructor in a local module.
func (c *Checker) checkLocalModuleCall(e *ast.CallExpr, mi *ModuleInfo, moduleName, name string) ZType {
	// Obj constructor: utils.Point(x=1.0, y=2.0)
	if oi, ok := mi.Objs[name]; ok {
		e.LocalObjModule = moduleName
		for _, arg := range e.Args {
			c.checkNode(arg)
		}
		return &ObjType{Name: name, Module: moduleName, Fields: oi.Fields}
	}
	// Function call: utils.add(1, 2)
	if fi, ok := mi.Funcs[name]; ok {
		c.checkArgs(e, fi)
		return c.qualifyModuleType(fi.Return, moduleName)
	}
	c.errorf(e.Pos(), "module '%s' has no function or type '%s'", moduleName, name)
	for _, arg := range e.Args {
		c.checkNode(arg)
	}
	return TypeVoid
}

// qualifyModuleType adds module qualification to ObjTypes returned from module functions.
// This ensures that types like Item returned from items.make_item() carry the module name
// so codegen can produce qualified Go types like *items.Item.
func (c *Checker) qualifyModuleType(t ZType, moduleName string) ZType {
	switch ty := t.(type) {
	case *ObjType:
		if ty.Module == "" {
			return &ObjType{Name: ty.Name, Module: moduleName, Fields: ty.Fields}
		}
	case *SliceType:
		qualified := c.qualifyModuleType(ty.Elem, moduleName)
		if qualified != ty.Elem {
			return &SliceType{Elem: qualified}
		}
	}
	return t
}

func isNumericBuiltin(name string) bool {
	switch name {
	case "Abs", "Min", "Max", "Clamp", "Round", "Floor", "Ceil", "Pow", "Sqrt",
		"Sin", "Cos", "Tan", "Asin", "Acos", "Atan",
		"Sinh", "Cosh", "Tanh", "Asinh", "Acosh", "Atanh",
		"Log", "Log2", "Log10", "Log1p",
		"Exp", "Exp2", "Expm1",
		"Cbrt", "Trunc",
		"Erf", "Erfc", "Gamma", "Lgamma",
		"IsNaN", "Signbit",
		"Atan2", "Hypot", "Mod", "Dim", "Remainder", "Copysign",
		"NaN", "Pow10", "Inf", "IsInf":
		return true
	default:
		return false
	}
}

func (c *Checker) getPositionalArgsForBuiltin(e *ast.CallExpr, name string) []ast.Node {
	args := make([]ast.Node, 0, len(e.Args))
	for _, arg := range e.Args {
		if named, ok := arg.(*ast.NamedArgExpr); ok {
			c.errorf(named.Pos(), "named arguments are not supported for %s()", name)
			args = append(args, named.Value)
			continue
		}
		args = append(args, arg)
	}
	return args
}

func isBasicNumberType(t ZType) bool {
	return t.Equals(TypeInt) || t.Equals(TypeFloat)
}

func (c *Checker) checkNumericBuiltinCall(e *ast.CallExpr, name string) ZType {
	args := c.getPositionalArgsForBuiltin(e, name)
	switch name {
	case "Abs":
		if len(args) != 1 {
			c.errorf(e.Pos(), "Abs() takes exactly 1 argument, got %d", len(args))
			for _, arg := range args {
				c.checkNode(arg)
			}
			return TypeVoid
		}
		t := c.checkNode(args[0])
		if t.Equals(TypeInt) {
			e.NumericMethod = "abs_int"
			return TypeInt
		}
		if t.Equals(TypeFloat) {
			e.NumericMethod = "abs_f64"
			return TypeFloat
		}
		c.errorf(args[0].Pos(), "Abs() argument must be Int or Float, got %s", t)
		return TypeVoid
	case "Min", "Max":
		if len(args) < 2 {
			c.errorf(e.Pos(), "%s() requires at least 2 arguments, got %d", name, len(args))
			for _, arg := range args {
				c.checkNode(arg)
			}
			return TypeVoid
		}
		allInt := true
		allF64 := true
		for _, arg := range args {
			t := c.checkNode(arg)
			if !t.Equals(TypeInt) {
				allInt = false
			}
			if !t.Equals(TypeFloat) {
				allF64 = false
			}
		}
		if allInt {
			if len(args) == 2 {
				e.NumericMethod = strings.ToLower(name) + "_int"
			} else {
				e.NumericMethod = strings.ToLower(name) + "_int_variadic"
			}
			return TypeInt
		}
		if allF64 {
			if len(args) == 2 {
				e.NumericMethod = strings.ToLower(name) + "_f64"
			} else {
				e.NumericMethod = strings.ToLower(name) + "_f64_variadic"
			}
			return TypeFloat
		}
		c.errorf(e.Pos(), "%s() arguments must all be Int or all be Float", name)
		return TypeVoid
	case "Clamp":
		if len(args) != 3 {
			c.errorf(e.Pos(), "Clamp() takes exactly 3 arguments, got %d", len(args))
			for _, arg := range args {
				c.checkNode(arg)
			}
			return TypeVoid
		}
		t1 := c.checkNode(args[0])
		t2 := c.checkNode(args[1])
		t3 := c.checkNode(args[2])
		if t1.Equals(TypeInt) && t2.Equals(TypeInt) && t3.Equals(TypeInt) {
			e.NumericMethod = "clamp_int"
			return TypeInt
		}
		if t1.Equals(TypeFloat) && t2.Equals(TypeFloat) && t3.Equals(TypeFloat) {
			e.NumericMethod = "clamp_f64"
			return TypeFloat
		}
		c.errorf(e.Pos(), "Clamp() arguments must all be Int or all be Float, got %s, %s, %s", t1, t2, t3)
		return TypeVoid
	case "Round", "Floor", "Ceil", "Sqrt":
		if len(args) != 1 {
			c.errorf(e.Pos(), "%s() takes exactly 1 argument, got %d", name, len(args))
			for _, arg := range args {
				c.checkNode(arg)
			}
			return TypeVoid
		}
		t := c.checkNode(args[0])
		if !isBasicNumberType(t) {
			c.errorf(args[0].Pos(), "%s() argument must be Int or Float, got %s", name, t)
			return TypeVoid
		}
		e.NumericMethod = strings.ToLower(name)
		return TypeFloat
	case "Pow":
		if len(args) != 2 {
			c.errorf(e.Pos(), "Pow() takes exactly 2 arguments, got %d", len(args))
			for _, arg := range args {
				c.checkNode(arg)
			}
			return TypeVoid
		}
		t1 := c.checkNode(args[0])
		t2 := c.checkNode(args[1])
		if !isBasicNumberType(t1) {
			c.errorf(args[0].Pos(), "Pow() argument 1 must be Int or Float, got %s", t1)
		}
		if !isBasicNumberType(t2) {
			c.errorf(args[1].Pos(), "Pow() argument 2 must be Int or Float, got %s", t2)
		}
		e.NumericMethod = "pow"
		return TypeFloat
	case "Sin", "Cos", "Tan", "Asin", "Acos", "Atan",
		"Sinh", "Cosh", "Tanh", "Asinh", "Acosh", "Atanh",
		"Log", "Log2", "Log10", "Log1p",
		"Exp", "Exp2", "Expm1",
		"Cbrt", "Trunc",
		"Erf", "Erfc", "Gamma", "Lgamma":
		if len(args) != 1 {
			c.errorf(e.Pos(), "%s() takes exactly 1 argument, got %d", name, len(args))
			for _, arg := range args {
				c.checkNode(arg)
			}
			return TypeVoid
		}
		t := c.checkNode(args[0])
		if !isBasicNumberType(t) {
			c.errorf(args[0].Pos(), "%s() argument must be Int or Float, got %s", name, t)
			return TypeVoid
		}
		e.NumericMethod = strings.ToLower(name)
		return TypeFloat
	case "IsNaN", "Signbit":
		if len(args) != 1 {
			c.errorf(e.Pos(), "%s() takes exactly 1 argument, got %d", name, len(args))
			for _, arg := range args {
				c.checkNode(arg)
			}
			return TypeVoid
		}
		t := c.checkNode(args[0])
		if !t.Equals(TypeFloat) {
			c.errorf(args[0].Pos(), "%s() argument must be Float, got %s", name, t)
			return TypeVoid
		}
		e.NumericMethod = strings.ToLower(name)
		return TypeBool
	case "Atan2", "Hypot", "Mod", "Dim", "Remainder", "Copysign":
		if len(args) != 2 {
			c.errorf(e.Pos(), "%s() takes exactly 2 arguments, got %d", name, len(args))
			for _, arg := range args {
				c.checkNode(arg)
			}
			return TypeVoid
		}
		t1 := c.checkNode(args[0])
		t2 := c.checkNode(args[1])
		if !isBasicNumberType(t1) {
			c.errorf(args[0].Pos(), "%s() argument 1 must be Int or Float, got %s", name, t1)
		}
		if !isBasicNumberType(t2) {
			c.errorf(args[1].Pos(), "%s() argument 2 must be Int or Float, got %s", name, t2)
		}
		e.NumericMethod = strings.ToLower(name)
		return TypeFloat
	case "NaN":
		if len(args) != 0 {
			c.errorf(e.Pos(), "NaN() takes no arguments, got %d", len(args))
			for _, arg := range args {
				c.checkNode(arg)
			}
		}
		e.NumericMethod = "nan"
		return TypeFloat
	case "Inf":
		if len(args) != 1 {
			c.errorf(e.Pos(), "Inf() takes exactly 1 argument (sign), got %d", len(args))
			for _, arg := range args {
				c.checkNode(arg)
			}
			return TypeVoid
		}
		t := c.checkNode(args[0])
		if !t.Equals(TypeInt) {
			c.errorf(args[0].Pos(), "Inf() argument must be Int (sign: 1 or -1), got %s", t)
			return TypeVoid
		}
		e.NumericMethod = "inf"
		return TypeFloat
	case "IsInf":
		if len(args) != 2 {
			c.errorf(e.Pos(), "IsInf() takes exactly 2 arguments, got %d", len(args))
			for _, arg := range args {
				c.checkNode(arg)
			}
			return TypeVoid
		}
		t1 := c.checkNode(args[0])
		t2 := c.checkNode(args[1])
		if !t1.Equals(TypeFloat) {
			c.errorf(args[0].Pos(), "IsInf() argument 1 must be Float, got %s", t1)
		}
		if !t2.Equals(TypeInt) {
			c.errorf(args[1].Pos(), "IsInf() argument 2 must be Int (sign: 1, -1, or 0), got %s", t2)
		}
		e.NumericMethod = "isinf"
		return TypeBool
	case "Pow10":
		if len(args) != 1 {
			c.errorf(e.Pos(), "Pow10() takes exactly 1 argument, got %d", len(args))
			for _, arg := range args {
				c.checkNode(arg)
			}
			return TypeVoid
		}
		t := c.checkNode(args[0])
		if !t.Equals(TypeInt) {
			c.errorf(args[0].Pos(), "Pow10() argument must be Int, got %s", t)
			return TypeVoid
		}
		e.NumericMethod = "pow10"
		return TypeFloat
	default:
		for _, arg := range args {
			c.checkNode(arg)
		}
		return TypeVoid
	}
}

func (c *Checker) checkArgs(e *ast.CallExpr, info *FuncInfo) {
	// Flexible arg count for variadic builtins (print, println, etc.)
	if info.Name == "Print" || info.Name == "Println" {
		if len(e.Args) < 1 || len(e.Args) > 2 {
			c.errorf(e.Pos(), "%s() expects 1 or 2 arguments, got %d", info.Name, len(e.Args))
			for _, arg := range e.Args {
				if named, ok := arg.(*ast.NamedArgExpr); ok {
					c.errorf(named.Pos(), "named arguments are not supported for %s()", info.Name)
					c.checkNode(named.Value)
					continue
				}
				c.checkNode(arg)
			}
			return
		}
		if named, ok := e.Args[0].(*ast.NamedArgExpr); ok {
			c.errorf(named.Pos(), "named arguments are not supported for %s()", info.Name)
			c.checkNode(named.Value)
		} else {
			c.checkNode(e.Args[0])
		}
		if len(e.Args) == 2 {
			if named, ok := e.Args[1].(*ast.NamedArgExpr); ok {
				c.errorf(named.Pos(), "named arguments are not supported for %s()", info.Name)
				argType := c.checkNode(named.Value)
				if !argType.Equals(TypeBool) {
					c.errorf(named.Pos(), "second argument to %s must be Bool, got %s", info.Name, argType)
				}
			} else {
				argType := c.checkNode(e.Args[1])
				if !argType.Equals(TypeBool) {
					c.errorf(e.Args[1].Pos(), "second argument to %s must be Bool, got %s", info.Name, argType)
				}
			}
		}
		return
	}
	// Conversion builtins accept any single arg (Int() also accepts 2 for base)
	if info.Name == "Int" || info.Name == "Float" || info.Name == "Str" {
		namedValues := make([]ast.Node, 0, len(e.Args))
		for _, arg := range e.Args {
			if named, ok := arg.(*ast.NamedArgExpr); ok {
				c.errorf(named.Pos(), "named arguments are not supported for %s()", info.Name)
				namedValues = append(namedValues, named.Value)
				continue
			}
		}
		if info.Name == "Int" && len(e.Args) == 2 {
			// Int(str, base) form
			for _, v := range namedValues {
				c.checkNode(v)
			}
			return
		}
		if len(e.Args) != 1 {
			c.errorf(e.Pos(), "%s() expects exactly 1 argument, got %d", info.Name, len(e.Args))
			for _, arg := range e.Args {
				if named, ok := arg.(*ast.NamedArgExpr); ok {
					c.checkNode(named.Value)
					continue
				}
				c.checkNode(arg)
			}
		}
		return
	}
	if info.Name == "Len" {
		for _, arg := range e.Args {
			if named, ok := arg.(*ast.NamedArgExpr); ok {
				c.errorf(named.Pos(), "named arguments are not supported for Len()")
				c.checkNode(named.Value)
				continue
			}
		}
		if len(e.Args) != 1 {
			c.errorf(e.Pos(), "Len() expects exactly 1 argument, got %d", len(e.Args))
			return
		}
		argType := c.checkNode(e.Args[0])
		if _, ok := argType.(*RangeType); ok {
			e.LenArgIsRange = true
		} else if _, ok := argType.(*SliceType); !ok && !argType.Equals(TypeStr) {
			if _, ok := argType.(*HashmapType); !ok {
				if _, ok := argType.(*SetType); !ok {
					c.errorf(e.Args[0].Pos(), "argument 1 to Len has type %s, expected Str, slice, hashmap, set, or range", argType)
				}
			}
		}
		return
	}
	// Range accepts 1, 2, or 3 int args; Rangei accepts 2 or 3 int args
	if info.Name == "Range" || info.Name == "Rangei" {
		for i, arg := range e.Args {
			if named, ok := arg.(*ast.NamedArgExpr); ok {
				c.errorf(named.Pos(), "named arguments are not supported for %s()", info.Name)
				c.checkNode(named.Value)
				continue
			}
			argType := c.checkNode(arg)
			if !IsInteger(argType) {
				c.errorf(arg.Pos(), "argument %d to %s must be Int, got %s", i+1, info.Name, argType)
			}
		}
		if info.Name == "Range" {
			if len(e.Args) < 1 || len(e.Args) > 3 {
				c.errorf(e.Pos(), "%s expects 1, 2, or 3 arguments, got %d", info.Name, len(e.Args))
			}
		} else if len(e.Args) < 2 || len(e.Args) > 3 {
			c.errorf(e.Pos(), "%s expects 2 or 3 arguments, got %d", info.Name, len(e.Args))
		}
		return
	}

	resolved := make([]ast.Node, len(info.Params))
	assigned := make([]bool, len(info.Params))
	positionalIndex := 0
	seenNamed := false

	for _, arg := range e.Args {
		if named, ok := arg.(*ast.NamedArgExpr); ok {
			seenNamed = true
			idx := -1
			for i, name := range info.ParamNames {
				if name == named.Name {
					idx = i
					break
				}
			}
			if idx < 0 {
				c.errorf(named.Pos(), "%s() has no parameter named '%s'", info.Name, named.Name)
				c.checkNode(named.Value)
				continue
			}
			if assigned[idx] {
				c.errorf(named.Pos(), "duplicate argument for parameter '%s' in %s()", named.Name, info.Name)
				c.checkNode(named.Value)
				continue
			}
			valType := c.checkArgWithFuncType(named.Value, info.Params[idx])
			if valType == TypeNil {
				if _, isObj := info.Params[idx].(*ObjType); isObj {
					c.errorf(named.Pos(), "cannot use nil as %s (objects are value types and cannot be nil)", info.Params[idx])
				}
			} else if !info.Params[idx].Equals(valType) && !c.isTypedEmptyLiteralAssignment(named.Value, info.Params[idx], valType) {
				c.errorf(named.Pos(), "argument '%s' to %s has type %s, expected %s", named.Name, info.Name, valType, info.Params[idx])
			}
			resolved[idx] = named.Value
			assigned[idx] = true
			continue
		}

		if seenNamed {
			c.errorf(arg.Pos(), "positional argument cannot follow named arguments in %s()", info.Name)
		}
		if positionalIndex >= len(info.Params) {
			c.checkNode(arg)
			positionalIndex++
			continue
		}
		valType := c.checkArgWithFuncType(arg, info.Params[positionalIndex])
		if valType == TypeNil {
			if _, isObj := info.Params[positionalIndex].(*ObjType); isObj {
				c.errorf(arg.Pos(), "cannot use nil as %s (objects are value types and cannot be nil)", info.Params[positionalIndex])
			}
		} else if !info.Params[positionalIndex].Equals(valType) && !c.isTypedEmptyLiteralAssignment(arg, info.Params[positionalIndex], valType) {
			c.errorf(arg.Pos(), "argument %d to %s has type %s, expected %s", positionalIndex+1, info.Name, valType, info.Params[positionalIndex])
		}
		resolved[positionalIndex] = arg
		assigned[positionalIndex] = true
		positionalIndex++
	}

	providedCount := 0
	for _, ok := range assigned {
		if ok {
			providedCount++
		}
	}
	if providedCount < info.NumRequired || providedCount > len(info.Params) {
		if info.NumRequired == len(info.Params) {
			c.errorf(e.Pos(), "%s expects %d arguments, got %d", info.Name, len(info.Params), providedCount)
		} else {
			c.errorf(e.Pos(), "%s expects %d to %d arguments, got %d", info.Name, info.NumRequired, len(info.Params), providedCount)
		}
		return
	}
	for i := 0; i < info.NumRequired; i++ {
		if !assigned[i] {
			c.errorf(e.Pos(), "%s missing required argument '%s'", info.Name, info.ParamNames[i])
		}
	}
}

func (c *Checker) checkFieldExpr(e *ast.FieldExpr) ZType {
	// Check for enum variant access: EnumName.Variant
	if ident, ok := e.Object.(*ast.IdentExpr); ok {
		if ei, ok := c.enums[ident.Name]; ok {
			if _, ok := ei.Variants[e.Field]; ok {
				return &EnumType{Name: ei.Name, Variants: ei.Variants}
			}
			c.errorf(e.Pos(), "enum %s has no variant '%s'", ei.Name, e.Field)
			return TypeVoid
		}
	}
	if ident, ok := e.Object.(*ast.IdentExpr); ok && c.isModuleName(ident.Name) {
		return TypeVoid
	}
	objType := c.checkNode(e.Object)
	if objType.Equals(TypeVoid) {
		return TypeVoid
	}
	if st, ok := objType.(*ObjType); ok {
		if ft, ok := st.Fields[e.Field]; ok {
			return ft
		}
		c.errorf(e.Pos(), "obj %s has no field '%s'", st.Name, e.Field)
		return TypeVoid
	}
	if objType.Equals(TypeHttpResponse) {
		return c.checkHttpResponseField(e)
	}
	if objType.Equals(TypeHttpClient) {
		return c.checkHttpClientField(e)
	}
	if tt, ok := objType.(*TupleType); ok {
		// Try numeric index first (works for both named and positional)
		idx, err := strconv.Atoi(e.Field)
		if err == nil {
			if idx < 0 || idx >= len(tt.Elems) {
				c.errorf(e.Pos(), "tuple index %d out of range (len=%d)", idx, len(tt.Elems))
				return TypeVoid
			}
			e.TupleAccess = true
			e.TupleIndex = idx
			e.TupleElemGoType = goTypeName(tt.Elems[idx])
			return tt.Elems[idx]
		}
		// Try named field access
		if tt.Names != nil {
			for i, name := range tt.Names {
				if name == e.Field {
					e.TupleAccess = true
					e.TupleIndex = i
					e.TupleElemGoType = goTypeName(tt.Elems[i])
					return tt.Elems[i]
				}
			}
			c.errorf(e.Pos(), "named tuple has no field '%s'", e.Field)
			return TypeVoid
		}
		c.errorf(e.Pos(), "tuple field must be numeric index, got '%s'", e.Field)
		return TypeVoid
	}
	c.errorf(e.Pos(), "cannot access field '%s' on %s", e.Field, objType)
	return TypeVoid
}

func (c *Checker) checkIndexExpr(e *ast.IndexExpr) ZType {
	objType := c.checkNode(e.Object)
	idxType := c.checkNode(e.Index)

	switch t := objType.(type) {
	case *SliceType:
		if !IsInteger(idxType) {
			c.errorf(e.Pos(), "index must be Int, got %s", idxType)
		}
		return t.Elem
	case *HashmapType:
		e.HashmapIndex = true
		if !t.Key.Equals(idxType) {
			c.errorf(e.Pos(), "hashmap key type mismatch: expected %s, got %s", t.Key, idxType)
		}
		if tt, ok := t.Key.(*TupleType); ok {
			structName := tupleStructName(tt)
			e.HashmapTupleStruct = structName
			e.HashmapTupleFieldTypes = tupleFieldGoTypes(tt)
		}
		// Propagate default value from symbol to IndexExpr
		if ident, ok := e.Object.(*ast.IdentExpr); ok {
			if sym := c.scope.Lookup(ident.Name); sym != nil && sym.DefaultExpr != nil {
				e.HashmapDefaultVal = sym.DefaultExpr
			}
		}
		return t.Value
	default:
		if objType.Equals(TypeStr) {
			if !IsInteger(idxType) {
				c.errorf(e.Pos(), "index must be Int, got %s", idxType)
			}
			e.StrIndex = true
			return TypeStr
		}
		c.errorf(e.Pos(), "cannot index %s", objType)
		return TypeVoid
	}
}

func (c *Checker) checkSliceExpr(e *ast.SliceExpr) ZType {
	objType := c.checkNode(e.Object)
	if e.Low != nil {
		lowType := c.checkNode(e.Low)
		if !IsInteger(lowType) {
			c.errorf(e.Pos(), "slice index must be Int, got %s", lowType)
		}
	}
	if e.High != nil {
		highType := c.checkNode(e.High)
		if !IsInteger(highType) {
			c.errorf(e.Pos(), "slice index must be Int, got %s", highType)
		}
	}
	if objType.Equals(TypeStr) {
		e.StrSlice = true
		return TypeStr
	}
	if _, ok := objType.(*SliceType); ok {
		return objType
	}
	c.errorf(e.Pos(), "cannot slice %s", objType)
	return TypeVoid
}

func (c *Checker) checkIdentExpr(e *ast.IdentExpr) ZType {
	if e.Name == "_" {
		return TypeVoid
	}
	sym := c.scope.Lookup(e.Name)
	if sym != nil {
		return sym.Type
	}
	// Function name used as a value (not a call) — return its FuncType
	if info, ok := c.funcs[e.Name]; ok {
		// Only allow user-defined functions (not built-ins or methods) as values
		if info.Receiver == "" {
			if strings.HasPrefix(e.Name, "test_") && !c.inTestFunc {
				c.errorf(e.Pos(), "cannot reference test function %q from non-test code", e.Name)
			}
			params := make([]ZType, len(info.Params))
			copy(params, info.Params)
			return &FuncType{Params: params, Returns: info.Return}
		}
	}
	// Could be a struct name used as a type constructor
	if _, ok := c.objs[e.Name]; ok {
		return TypeVoid // struct names aren't values
	}
	// Could be an enum name (used for EnumName.Variant access)
	if _, ok := c.enums[e.Name]; ok {
		return TypeVoid // enum names aren't values by themselves
	}
	if c.isModuleName(e.Name) {
		return TypeVoid
	}
	c.errorf(e.Pos(), "undefined identifier: %s", e.Name)
	return TypeVoid
}

func (c *Checker) checkArrayLit(e *ast.ArrayLitExpr) ZType {
	if len(e.Elements) == 0 {
		return &SliceType{Elem: TypeVoid}
	}
	firstType := c.checkNode(e.Elements[0])
	for i := 1; i < len(e.Elements); i++ {
		elemType := c.checkNode(e.Elements[i])
		if !firstType.Equals(elemType) {
			c.errorf(e.Elements[i].Pos(), "array element type mismatch: expected %s, got %s", firstType, elemType)
		}
	}
	sliceType := &SliceType{Elem: firstType}
	e.GoType = goTypeName(sliceType)
	return sliceType
}

func (c *Checker) checkTupleLit(e *ast.TupleLitExpr) ZType {
	elems := make([]ZType, 0, len(e.Elements))
	for _, elem := range e.Elements {
		elems = append(elems, c.checkNode(elem))
	}
	if e.Names != nil {
		// Check for duplicate field names
		seen := make(map[string]bool)
		for _, name := range e.Names {
			if seen[name] {
				c.errorf(e.Pos(), "duplicate field name '%s' in named tuple", name)
			}
			seen[name] = true
		}
		return &TupleType{Elems: elems, Names: e.Names}
	}
	return &TupleType{Elems: elems}
}

func (c *Checker) checkZipCall(e *ast.CallExpr) ZType {
	if len(e.Args) < 2 {
		c.errorf(e.Pos(), "Zip() requires at least 2 arguments, got %d", len(e.Args))
		return &SliceType{Elem: TypeVoid}
	}
	var elemTypes []ZType
	var goTypes []string
	for _, arg := range e.Args {
		argType := c.checkNode(arg)
		st, ok := argType.(*SliceType)
		if !ok {
			c.errorf(arg.Pos(), "Zip() arguments must be arrays, got %s", argType)
			return &SliceType{Elem: TypeVoid}
		}
		elemTypes = append(elemTypes, st.Elem)
		goTypes = append(goTypes, goTypeName(st.Elem))
	}
	e.ZipCall = true
	e.ZipElemGoTypes = goTypes
	e.ResolvedFunc = "Zip"
	return &SliceType{Elem: &TupleType{Elems: elemTypes}}
}

func (c *Checker) checkHashmapLit(e *ast.HashmapLitExpr) ZType {
	if len(e.Entries) == 0 {
		return &HashmapType{Key: TypeVoid, Value: TypeVoid}
	}
	keyType := c.checkNode(e.Entries[0].Key)
	valType := c.checkNode(e.Entries[0].Value)
	if !isHashmapKeyType(keyType) && !keyType.Equals(TypeVoid) {
		c.errorf(e.Entries[0].Key.Pos(), "invalid hashmap key type: %s", keyType)
	}
	for i := 1; i < len(e.Entries); i++ {
		kt := c.checkNode(e.Entries[i].Key)
		if !keyType.Equals(kt) {
			c.errorf(e.Entries[i].Key.Pos(), "hashmap key type mismatch: expected %s, got %s", keyType, kt)
		}
		vt := c.checkNode(e.Entries[i].Value)
		if !valType.Equals(vt) {
			if c.isTypedEmptyLiteralAssignment(e.Entries[i].Value, valType, vt) {
				continue
			}
			// If earlier entries were untyped empty literals and this entry has a concrete type, adopt it
			if c.isTypedEmptyLiteralAssignment(e.Entries[0].Value, vt, valType) {
				for j := 1; j < i; j++ {
					c.isTypedEmptyLiteralAssignment(e.Entries[j].Value, vt, valType)
				}
				valType = vt
				continue
			}
			c.errorf(e.Entries[i].Value.Pos(), "hashmap value type mismatch: expected %s, got %s", valType, vt)
		}
	}
	c.annotateHashmapLit(e, keyType, valType)
	return &HashmapType{Key: keyType, Value: valType}
}

func (c *Checker) annotateHashmapLit(lit *ast.HashmapLitExpr, keyType, valType ZType) {
	if tt, ok := keyType.(*TupleType); ok {
		structName := tupleStructName(tt)
		lit.KeyGoType = structName
		lit.TupleStruct = structName
		lit.TupleFieldTypes = tupleFieldGoTypes(tt)
	} else {
		lit.KeyGoType = goTypeName(keyType)
	}
	lit.ValGoType = goTypeName(valType)
}

func (c *Checker) annotateHashmapCtor(e *ast.CallExpr, keyType, valType ZType) {
	e.HashmapCtor = true
	if tt, ok := keyType.(*TupleType); ok {
		structName := tupleStructName(tt)
		e.HashmapKeyGoType = structName
		e.HashmapTupleStruct = structName
		e.HashmapTupleFieldTypes = tupleFieldGoTypes(tt)
	} else {
		e.HashmapKeyGoType = goTypeName(keyType)
	}
	e.HashmapValGoType = goTypeName(valType)
}

func (c *Checker) checkHashmapConstructor(e *ast.CallExpr) ZType {
	// Separate positional args from named args (default=expr)
	var posArgs []ast.Node
	var defaultExpr ast.Node
	for _, arg := range e.Args {
		if na, ok := arg.(*ast.NamedArgExpr); ok {
			if na.Name == "default" {
				defaultExpr = na.Value
			} else {
				c.errorf(na.Pos(), "Hashmap() unknown named argument '%s'", na.Name)
			}
		} else {
			posArgs = append(posArgs, arg)
		}
	}

	// Zero positional args: Hashmap() or Hashmap(default=val) — infer key/value types from target type
	if len(posArgs) == 0 {
		if defaultExpr != nil {
			e.HashmapDefaultVal = defaultExpr
		}
		return &HashmapType{Key: TypeVoid, Value: TypeVoid}
	}

	if len(posArgs) != 2 {
		c.errorf(e.Pos(), "Hashmap() expects exactly 2 type arguments, got %d", len(posArgs))
		return &HashmapType{Key: TypeVoid, Value: TypeVoid}
	}

	keyType := c.resolveTypeRefArg(posArgs[0])
	valType := c.resolveTypeRefArg(posArgs[1])

	if keyType == nil {
		keyType = TypeVoid
	}
	if valType == nil {
		valType = TypeVoid
	}
	if !isHashmapKeyType(keyType) && !keyType.Equals(TypeVoid) {
		c.errorf(posArgs[0].Pos(), "invalid hashmap key type: %s", keyType)
	}

	// Validate default expression type
	if defaultExpr != nil {
		defType := c.checkNode(defaultExpr)
		if !c.isTypedEmptyLiteralAssignment(defaultExpr, valType, defType) && !valType.Equals(defType) && !valType.Equals(TypeVoid) {
			c.errorf(defaultExpr.Pos(), "hashmap default type mismatch: expected %s, got %s", valType, defType)
		}
		e.HashmapDefaultVal = defaultExpr
	}

	c.annotateHashmapCtor(e, keyType, valType)
	return &HashmapType{Key: keyType, Value: valType}
}

func (c *Checker) checkTypeAliasConstructor(e *ast.CallExpr, aliasName string, aliasExpr *ast.TypeExpr) ZType {
	target := c.resolveTypeExpr(aliasExpr)
	switch t := target.(type) {
	case *HashmapType:
		var posArgs []ast.Node
		var defaultExpr ast.Node
		for _, arg := range e.Args {
			if na, ok := arg.(*ast.NamedArgExpr); ok {
				if na.Name == "default" {
					defaultExpr = na.Value
				} else {
					c.errorf(na.Pos(), "%s() unknown named argument '%s'", aliasName, na.Name)
				}
			} else {
				posArgs = append(posArgs, arg)
			}
		}
		if len(posArgs) > 0 {
			c.errorf(e.Pos(), "%s() expects no positional arguments, got %d", aliasName, len(posArgs))
		}
		if !isHashmapKeyType(t.Key) && !t.Key.Equals(TypeVoid) {
			c.errorf(e.Pos(), "invalid hashmap key type: %s", t.Key)
		}
		if defaultExpr != nil {
			defType := c.checkNode(defaultExpr)
			if !c.isTypedEmptyLiteralAssignment(defaultExpr, t.Value, defType) && !t.Value.Equals(defType) && !t.Value.Equals(TypeVoid) {
				c.errorf(defaultExpr.Pos(), "hashmap default type mismatch: expected %s, got %s", t.Value, defType)
			}
			e.HashmapDefaultVal = defaultExpr
		}
		c.annotateHashmapCtor(e, t.Key, t.Value)
		return t

	case *SetType:
		if len(e.Args) == 0 {
			return c.annotateSetCall(e, t.Elem)
		}
		if len(e.Args) == 1 {
			if named, ok := e.Args[0].(*ast.NamedArgExpr); ok {
				c.errorf(named.Pos(), "%s() does not accept named argument '%s'", aliasName, named.Name)
				c.checkNode(named.Value)
				return t
			}
			argType := c.checkNode(e.Args[0])
			if c.isTypedEmptyLiteralAssignment(e.Args[0], &SliceType{Elem: t.Elem}, argType) {
				e.SetFromArray = true
				return c.annotateSetCall(e, t.Elem)
			}
			if sliceType, ok := argType.(*SliceType); ok && sliceType.Elem.Equals(t.Elem) {
				e.SetFromArray = true
				return c.annotateSetCall(e, t.Elem)
			}
			if t.Elem.Equals(argType) {
				e.SetFromElems = true
				return c.annotateSetCall(e, t.Elem)
			}
			c.errorf(e.Args[0].Pos(), "%s() expects %s or Array(%s), got %s", aliasName, t.Elem, t.Elem, argType)
			return t
		}
		for _, arg := range e.Args {
			if named, ok := arg.(*ast.NamedArgExpr); ok {
				c.errorf(named.Pos(), "%s() does not accept named argument '%s'", aliasName, named.Name)
				c.checkNode(named.Value)
				continue
			}
			argType := c.checkNode(arg)
			if !t.Elem.Equals(argType) {
				c.errorf(arg.Pos(), "%s() element type mismatch: expected %s, got %s", aliasName, t.Elem, argType)
			}
		}
		e.SetFromElems = true
		return c.annotateSetCall(e, t.Elem)

	case *SliceType:
		if len(e.Args) != 0 {
			c.errorf(e.Pos(), "%s() expects no arguments, got %d", aliasName, len(e.Args))
		}
		e.ArrayCtor = true
		e.ArrayGoType = goTypeName(t)
		return t

	case *ObjType:
		e.ResolvedObj = t.Name
		if t.Module != "" {
			e.LocalObjModule = t.Module
			for _, arg := range e.Args {
				c.checkNode(arg)
			}
			return t
		}
		return c.checkObjConstructor(e, t.Name)

	case *TupleType:
		if len(t.Names) > 0 {
			// Named tuple constructor: Point(x=1, y=2)
			ordered := make([]ast.Node, len(t.Names))
			seen := make(map[string]bool)
			for _, arg := range e.Args {
				named, ok := arg.(*ast.NamedArgExpr)
				if !ok {
					c.errorf(arg.Pos(), "%s() requires named arguments (field=value)", aliasName)
					continue
				}
				if seen[named.Name] {
					c.errorf(named.Pos(), "duplicate field '%s' in %s()", named.Name, aliasName)
					continue
				}
				idx := -1
				for i, n := range t.Names {
					if n == named.Name {
						idx = i
						break
					}
				}
				if idx < 0 {
					c.errorf(named.Pos(), "%s has no field '%s'", aliasName, named.Name)
					c.checkNode(named.Value)
					continue
				}
				seen[named.Name] = true
				actual := c.checkNode(named.Value)
				expected := t.Elems[idx]
				if !expected.Equals(actual) && !c.isTypedEmptyLiteralAssignment(named.Value, expected, actual) {
					c.errorf(named.Pos(), "field '%s': expected %s, got %s", named.Name, expected, actual)
				}
				ordered[idx] = named.Value
			}
			for _, fieldName := range t.Names {
				if !seen[fieldName] {
					c.errorf(e.Pos(), "%s() missing required field '%s'", aliasName, fieldName)
				}
			}
			e.TupleCtor = true
			e.TupleCtorArgs = ordered
			return t
		}
		// Positional tuple constructor: Coord(1, 2)
		if len(e.Args) != len(t.Elems) {
			c.errorf(e.Pos(), "%s() expects %d arguments, got %d", aliasName, len(t.Elems), len(e.Args))
		}
		ordered := make([]ast.Node, 0, len(e.Args))
		for i, arg := range e.Args {
			if named, ok := arg.(*ast.NamedArgExpr); ok {
				c.errorf(named.Pos(), "%s() expects positional arguments, got named argument '%s'", aliasName, named.Name)
				c.checkNode(named.Value)
				continue
			}
			actual := c.checkNode(arg)
			if i < len(t.Elems) {
				expected := t.Elems[i]
				if !expected.Equals(actual) && !c.isTypedEmptyLiteralAssignment(arg, expected, actual) {
					c.errorf(arg.Pos(), "argument %d to %s() has type %s, expected %s", i+1, aliasName, actual, expected)
				}
			}
			ordered = append(ordered, arg)
		}
		e.TupleCtor = true
		e.TupleCtorArgs = ordered
		return t

	default:
		c.errorf(e.Pos(), "type alias '%s' (%s) cannot be called as a constructor", aliasName, target)
		return target
	}
}

func (c *Checker) checkSetConstructor(e *ast.CallExpr) ZType {
	if len(e.Args) == 0 {
		c.errorf(e.Pos(), "Set() expects at least 1 argument (a type, an array, or starting elements)")
		return &SetType{Elem: TypeVoid}
	}

	// Single-argument type reference: Set(Int), Set((Int, Int)), Set(Coord)
	if len(e.Args) == 1 && c.isTypeRefArg(e.Args[0]) {
		elemType := c.resolveTypeRefArg(e.Args[0])
		if elemType == nil {
			elemType = TypeVoid
		}
		return c.annotateSetCall(e, elemType)
	}

	// Reject named arguments or type references in multi-arg Set(...)
	for _, arg := range e.Args {
		if named, ok := arg.(*ast.NamedArgExpr); ok {
			c.errorf(named.Pos(), "Set() does not accept named argument '%s'", named.Name)
			c.checkNode(named.Value)
			return &SetType{Elem: TypeVoid}
		}
		if len(e.Args) > 1 && c.isTypeRefArg(arg) {
			c.errorf(arg.Pos(), "Set() cannot mix type arguments with elements (use Set(T) for an empty set, or Set(v1, v2, ...) for initial elements)")
			return &SetType{Elem: TypeVoid}
		}
	}

	// Single-argument value: either Set(arrayExpr) or Set(singleElem)
	firstType := c.checkNode(e.Args[0])
	if len(e.Args) == 1 {
		if sliceType, ok := firstType.(*SliceType); ok {
			if sliceType.Elem.Equals(TypeVoid) {
				c.errorf(e.Args[0].Pos(), "cannot infer element type for empty Set([]) (use Set(T) instead)")
				return &SetType{Elem: TypeVoid}
			}
			if !isComparableType(sliceType.Elem) {
				c.errorf(e.Args[0].Pos(), "Set() array conversion requires comparable element type, got %s", sliceType.Elem)
			}
			e.SetFromArray = true
			return c.annotateSetCall(e, sliceType.Elem)
		}
		if _, isTuple := firstType.(*TupleType); !isTuple && !isComparableType(firstType) && !firstType.Equals(TypeVoid) {
			c.errorf(e.Args[0].Pos(), "Set() requires comparable element type, got %s", firstType)
		}
		e.SetFromElems = true
		return c.annotateSetCall(e, firstType)
	}

	// Multi-argument starting elements: Set(e1, e2, ...)
	if _, isTuple := firstType.(*TupleType); !isTuple && !isComparableType(firstType) && !firstType.Equals(TypeVoid) {
		c.errorf(e.Args[0].Pos(), "Set() requires comparable element type, got %s", firstType)
	}
	for i := 1; i < len(e.Args); i++ {
		argType := c.checkNode(e.Args[i])
		if !firstType.Equals(argType) && !firstType.Equals(TypeVoid) && !argType.Equals(TypeVoid) {
			c.errorf(e.Args[i].Pos(), "Set() element type mismatch: expected %s, got %s", firstType, argType)
		}
	}
	e.SetFromElems = true
	return c.annotateSetCall(e, firstType)
}

func (c *Checker) annotateSetCall(e *ast.CallExpr, elemType ZType) ZType {
	e.SetCtor = true
	// Handle set(tuple(...)) with struct representation
	if tt, ok := elemType.(*TupleType); ok {
		if !isComparableType(tt) {
			c.errorf(e.Pos(), "Set(Tuple(...)) requires all tuple elements to be comparable types")
			e.SetElemGoType = "interface{}"
			return &SetType{Elem: elemType}
		}
		structName := tupleStructName(tt)
		e.SetElemGoType = structName
		e.SetTupleStruct = structName
		e.SetTupleFieldTypes = tupleFieldGoTypes(tt)
		return &SetType{Elem: elemType}
	}

	if !e.SetFromArray && !e.SetFromElems && !isComparableType(elemType) && !elemType.Equals(TypeVoid) {
		c.errorf(e.Pos(), "set element type must be comparable, got %s", elemType)
	}

	e.SetElemGoType = goTypeName(elemType)
	return &SetType{Elem: elemType}
}

func (c *Checker) isTypeRefArg(arg ast.Node) bool {
	switch n := arg.(type) {
	case *ast.IdentExpr:
		if LookupBuiltinType(n.Name) != nil {
			return true
		}
		if _, ok := c.objs[n.Name]; ok {
			return true
		}
		if _, ok := c.enums[n.Name]; ok {
			return true
		}
		if _, ok := c.typeAliases[n.Name]; ok {
			return true
		}
		return false
	case *ast.FieldExpr:
		ident, ok := n.Object.(*ast.IdentExpr)
		if !ok {
			return false
		}
		if bm, ok := c.builtinModules[ident.Name]; ok && bm == "http" {
			return n.Field == "Response" || n.Field == "Client"
		}
		mi, ok := c.localModules[ident.Name]
		if !ok {
			return false
		}
		if _, ok := mi.Objs[n.Field]; ok {
			return true
		}
		if _, ok := mi.Enums[n.Field]; ok {
			return true
		}
		return false
	case *ast.CallExpr:
		callee, ok := n.Callee.(*ast.IdentExpr)
		if !ok {
			return false
		}
		switch callee.Name {
		case "Array", "Hashmap", "Tuple", "Set":
			if len(n.Args) == 0 {
				return false
			}
			for _, a := range n.Args {
				if !c.isTypeRefArg(a) {
					return false
				}
			}
			return true
		default:
			return false
		}
	case *ast.TupleLitExpr:
		if len(n.Elements) == 0 || n.Names != nil {
			return false
		}
		for _, elem := range n.Elements {
			if !c.isTypeRefArg(elem) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func (c *Checker) resolveTypeRefArg(arg ast.Node) ZType {
	// Simple identifier: str, int, Point, etc.
	if ident, ok := arg.(*ast.IdentExpr); ok {
		if bt := LookupBuiltinType(ident.Name); bt != nil {
			return bt
		}
		if st, ok := c.objs[ident.Name]; ok {
			return &ObjType{Name: st.Name, Fields: st.Fields}
		}
		if ei, ok := c.enums[ident.Name]; ok {
			return &EnumType{Name: ei.Name, Variants: ei.Variants}
		}
		if alias, ok := c.typeAliases[ident.Name]; ok {
			return c.resolveTypeExpr(alias)
		}
		c.errorf(arg.Pos(), "unknown type: %s", ident.Name)
		return nil
	}
	// Qualified type: mod.Type (e.g., http.Response or mymod.User)
	if field, ok := arg.(*ast.FieldExpr); ok {
		if ident, ok := field.Object.(*ast.IdentExpr); ok {
			if bm, ok := c.builtinModules[ident.Name]; ok && bm == "http" {
				switch field.Field {
				case "Response":
					return TypeHttpResponse
				case "Client":
					return TypeHttpClient
				default:
					c.errorf(arg.Pos(), "module %s has no type %s (available: Response, Client)", ident.Name, field.Field)
					return nil
				}
			}
			if mi, ok := c.localModules[ident.Name]; ok {
				if oi, ok := mi.Objs[field.Field]; ok {
					return &ObjType{Name: oi.Name, Module: ident.Name, Fields: oi.Fields}
				}
				if ei, ok := mi.Enums[field.Field]; ok {
					return &EnumType{Name: ei.Name, Variants: ei.Variants}
				}
				c.errorf(arg.Pos(), "module %s has no type %s", ident.Name, field.Field)
				return nil
			}
		}
	}
	// Nested generic: array(T), hashmap(K, V), etc. parsed as CallExpr
	if call, ok := arg.(*ast.CallExpr); ok {
		if callee, ok := call.Callee.(*ast.IdentExpr); ok {
			switch callee.Name {
			case "Array":
				if len(call.Args) != 1 {
					c.errorf(arg.Pos(), "Array() type expects exactly 1 argument, got %d", len(call.Args))
					return nil
				}
				elem := c.resolveTypeRefArg(call.Args[0])
				if elem == nil {
					return nil
				}
				return &SliceType{Elem: elem}
			case "Hashmap":
				// Filter out named args (like default=)
				var posArgs []ast.Node
				for _, a := range call.Args {
					if _, ok := a.(*ast.NamedArgExpr); !ok {
						posArgs = append(posArgs, a)
					}
				}
				if len(posArgs) != 2 {
					c.errorf(arg.Pos(), "Hashmap() type expects exactly 2 type arguments, got %d", len(posArgs))
					return nil
				}
				keyType := c.resolveTypeRefArg(posArgs[0])
				valType := c.resolveTypeRefArg(posArgs[1])
				if keyType == nil || valType == nil {
					return nil
				}
				return &HashmapType{Key: keyType, Value: valType}
			case "Tuple":
				elems := make([]ZType, 0, len(call.Args))
				for _, a := range call.Args {
					et := c.resolveTypeRefArg(a)
					if et == nil {
						return nil
					}
					elems = append(elems, et)
				}
				return &TupleType{Elems: elems}
			case "Set":
				if len(call.Args) != 1 {
					c.errorf(arg.Pos(), "Set() type expects exactly 1 argument, got %d", len(call.Args))
					return nil
				}
				elem := c.resolveTypeRefArg(call.Args[0])
				if elem == nil {
					return nil
				}
				return &SetType{Elem: elem}
			}
		}
	}
	// TupleLitExpr: tuple(T1, T2) parsed as a tuple literal in expression context
	if tup, ok := arg.(*ast.TupleLitExpr); ok {
		elems := make([]ZType, 0, len(tup.Elements))
		for _, elem := range tup.Elements {
			et := c.resolveTypeRefArg(elem)
			if et == nil {
				return nil
			}
			elems = append(elems, et)
		}
		return &TupleType{Elems: elems, Names: nil}
	}
	c.errorf(arg.Pos(), "type arguments must be type names, got %T", arg)
	return nil
}

func isHashmapKeyType(t ZType) bool {
	switch ty := t.(type) {
	case *BuiltinType, *EnumType:
		return true
	case *ObjType, *TupleType:
		return isComparableType(ty)
	default:
		return false
	}
}

func (c *Checker) isTypedEmptyLiteralAssignment(value ast.Node, targetType ZType, valueType ZType) bool {
	// Empty array literal [] assigned to Array(T)
	if lit, ok := value.(*ast.ArrayLitExpr); ok && len(lit.Elements) == 0 {
		targetSlice, ok := targetType.(*SliceType)
		if !ok {
			return false
		}
		valueSlice, ok := valueType.(*SliceType)
		if !ok {
			return false
		}
		if !valueSlice.Elem.Equals(TypeVoid) || targetSlice.Elem.Equals(TypeVoid) {
			return false
		}
		lit.GoType = goTypeName(targetType)
		return true
	}

	// Empty hashmap literal {} assigned to Hashmap(K, V)
	if lit, ok := value.(*ast.HashmapLitExpr); ok {
		targetHM, ok := targetType.(*HashmapType)
		if !ok || targetHM.Key.Equals(TypeVoid) || targetHM.Value.Equals(TypeVoid) {
			return false
		}
		valueHM, ok := valueType.(*HashmapType)
		if !ok {
			return false
		}
		if len(lit.Entries) == 0 {
			if !valueHM.Key.Equals(TypeVoid) || !valueHM.Value.Equals(TypeVoid) {
				return false
			}
			c.annotateHashmapLit(lit, targetHM.Key, targetHM.Value)
			return true
		}
		// Non-empty hashmap literal whose entry values are untyped empty literals (e.g. {"a": []})
		if targetHM.Key.Equals(valueHM.Key) {
			allMatch := true
			for _, entry := range lit.Entries {
				if !c.isTypedEmptyLiteralAssignment(entry.Value, targetHM.Value, valueHM.Value) {
					allMatch = false
					break
				}
			}
			if allMatch {
				c.annotateHashmapLit(lit, targetHM.Key, targetHM.Value)
				return true
			}
		}
		return false
	}

	// Zero-type-arg Hashmap() or Hashmap(default=val) assigned to Hashmap(K, V)
	if call, ok := value.(*ast.CallExpr); ok && !call.HashmapCtor {
		if ident, ok := call.Callee.(*ast.IdentExpr); ok && ident.Name == "Hashmap" {
			targetHM, ok := targetType.(*HashmapType)
			if !ok || targetHM.Key.Equals(TypeVoid) || targetHM.Value.Equals(TypeVoid) {
				return false
			}
			valueHM, ok := valueType.(*HashmapType)
			if !ok || !valueHM.Key.Equals(TypeVoid) || !valueHM.Value.Equals(TypeVoid) {
				return false
			}
			if !isHashmapKeyType(targetHM.Key) {
				c.errorf(call.Pos(), "invalid hashmap key type: %s", targetHM.Key)
			}
			if call.HashmapDefaultVal != nil {
				defType := c.checkNode(call.HashmapDefaultVal)
				if !c.isTypedEmptyLiteralAssignment(call.HashmapDefaultVal, targetHM.Value, defType) && !targetHM.Value.Equals(defType) {
					c.errorf(call.HashmapDefaultVal.Pos(), "hashmap default type mismatch: expected %s, got %s", targetHM.Value, defType)
				}
			}
			c.annotateHashmapCtor(call, targetHM.Key, targetHM.Value)
			return true
		}
	}

	return false
}

func (c *Checker) checkUntypedEmptyHashmap(value ast.Node, valType ZType) {
	hm, ok := valType.(*HashmapType)
	if !ok || !hm.Key.Equals(TypeVoid) || !hm.Value.Equals(TypeVoid) {
		return
	}
	if _, isLit := value.(*ast.HashmapLitExpr); isLit {
		c.errorf(value.Pos(), "cannot infer type for empty hashmap literal {}; add a type annotation (e.g. var m: Hashmap(Str, Int) = {};)")
		return
	}
	if call, isCall := value.(*ast.CallExpr); isCall && !call.HashmapCtor {
		if ident, ok := call.Callee.(*ast.IdentExpr); ok && ident.Name == "Hashmap" {
			c.errorf(value.Pos(), "Hashmap() expects 2 type arguments or an explicit Hashmap type annotation")
		}
	}
}

func (c *Checker) reportTypeMismatch(pos token.Pos, value ast.Node, actual, expected ZType) {
	if lit, ok := value.(*ast.ArrayLitExpr); ok && len(lit.Elements) == 0 {
		if _, ok := expected.(*HashmapType); ok {
			c.errorf(pos, "type mismatch: cannot assign %s to %s (use {} for an empty hashmap)", actual, expected)
			return
		}
	}
	c.errorf(pos, "type mismatch: cannot assign %s to %s", actual, expected)
}

func (c *Checker) checkObjConstructor(e *ast.CallExpr, name string) ZType {
	info := c.objs[name]

	// All args must be named
	seen := make(map[string]bool)
	for _, arg := range e.Args {
		named, ok := arg.(*ast.NamedArgExpr)
		if !ok {
			c.errorf(arg.Pos(), "%s constructor requires named arguments (field=value)", name)
			continue
		}
		if seen[named.Name] {
			c.errorf(named.Pos(), "duplicate field '%s' in %s constructor", named.Name, name)
			continue
		}
		seen[named.Name] = true
		expected, ok := info.Fields[named.Name]
		if !ok {
			c.errorf(named.Pos(), "obj %s has no field '%s'", name, named.Name)
			continue
		}
		actual := c.checkNode(named.Value)
		if !expected.Equals(actual) {
			if !c.isTypedEmptyLiteralAssignment(named.Value, expected, actual) {
				c.errorf(named.Pos(), "field '%s': expected %s, got %s", named.Name, expected, actual)
			}
		}
	}

	// Check that all fields without defaults are provided
	for _, fieldName := range info.Order {
		if !seen[fieldName] && !info.Defaults[fieldName] {
			c.errorf(e.Pos(), "%s constructor missing required field '%s'", name, fieldName)
		}
	}

	return &ObjType{Name: info.Name, Fields: info.Fields}
}

// checkArgWithFuncType type-checks an argument, providing inference context
// when the argument is a closure and the expected parameter type is a FuncType.
func (c *Checker) checkArgWithFuncType(arg ast.Node, expectedType ZType) ZType {
	if closure, ok := arg.(*ast.ClosureExpr); ok {
		if ft, ok := expectedType.(*FuncType); ok && len(ft.Params) > 0 {
			// Use the first param type from the FuncType for closure inference
			return c.checkClosureExpr(closure, ft.Params[0])
		}
	}
	return c.checkNode(arg)
}

func (c *Checker) checkFlagCall(e *ast.CallExpr) ZType {
	if c.pendingFlagName == "" {
		c.errorf(e.Pos(), "Args.flag() must be assigned to a variable (let x = Args.flag(default=...))")
		return TypeVoid
	}

	// Find the "default" named arg
	var defaultNode ast.Node
	for _, arg := range e.Args {
		if named, ok := arg.(*ast.NamedArgExpr); ok {
			if named.Name == "default" {
				defaultNode = named.Value
			} else {
				c.errorf(named.Pos(), "Args.flag() has no parameter named '%s'", named.Name)
			}
		} else {
			c.errorf(arg.Pos(), "Args.flag() requires named argument: default=<value>")
		}
	}
	if defaultNode == nil {
		c.errorf(e.Pos(), "Args.flag() requires a 'default' argument")
		return TypeVoid
	}

	valType := c.checkNode(defaultNode)
	var goType string
	switch {
	case valType.Equals(TypeBool):
		goType = "bool"
	case valType.Equals(TypeInt):
		goType = "int"
	case valType.Equals(TypeStr):
		goType = "string"
	default:
		c.errorf(e.Pos(), "Args.flag() default must be Bool, Int, or Str, got %s", valType)
		return TypeVoid
	}

	e.FlagName = c.pendingFlagName
	e.FlagGoType = goType
	return valType
}

func (c *Checker) checkClosureExpr(e *ast.ClosureExpr, expectedParamType ZType) ZType {
	c.pushScope()
	defer c.popScope()

	var paramTypes []ZType
	var goParams []string

	for _, p := range e.Params {
		var pType ZType
		if p.Type != nil {
			pType = c.resolveTypeExpr(p.Type)
		} else if expectedParamType != nil {
			pType = expectedParamType
		} else {
			c.errorf(e.Pos(), "closure parameter '%s' requires a type annotation (no context to infer from)", p.Name)
			pType = TypeVoid
		}
		paramTypes = append(paramTypes, pType)
		c.scope.Define(&Symbol{Name: p.Name, Type: pType, IsParam: true})
		goParams = append(goParams, p.Name+" "+goTypeName(pType))
	}

	var retType ZType
	if _, isBlock := e.Body.(*ast.Block); isBlock {
		// Block body: use return type annotation or infer void
		if e.ReturnType != nil {
			retType = c.resolveTypeExpr(e.ReturnType)
		} else {
			retType = TypeVoid
		}
		// Set up a temporary FuncInfo so return statements can be checked
		prev := c.currentFunc
		c.currentFunc = &FuncInfo{Name: "<closure>", Return: retType}
		c.checkNode(e.Body)
		c.currentFunc = prev
	} else {
		// Single expression: implicit return
		retType = c.checkNode(e.Body)
		if e.ReturnType != nil {
			declared := c.resolveTypeExpr(e.ReturnType)
			if !declared.Equals(retType) {
				c.errorf(e.Pos(), "closure return type mismatch: declared %s, body returns %s", declared, retType)
			}
			retType = declared
		}
	}

	e.GoParams = strings.Join(goParams, ", ")
	e.GoReturn = goTypeName(retType)

	return &FuncType{Params: paramTypes, Returns: retType}
}

// checkClosureExprTuple type-checks a multi-param closure where each param
// corresponds to a tuple element. Sets TupleDestructGoTypes for codegen.
func (c *Checker) checkClosureExprTuple(e *ast.ClosureExpr, tt *TupleType) ZType {
	c.pushScope()
	defer c.popScope()

	var paramTypes []ZType
	var goTypes []string

	for i, p := range e.Params {
		pType := tt.Elems[i]
		if p.Type != nil {
			declared := c.resolveTypeExpr(p.Type)
			if !declared.Equals(pType) {
				c.errorf(e.Pos(), "parameter '%s' type %s does not match tuple element type %s", p.Name, declared, pType)
			}
			pType = declared
		}
		paramTypes = append(paramTypes, pType)
		c.scope.Define(&Symbol{Name: p.Name, Type: pType, IsParam: true})
		goTypes = append(goTypes, goTypeName(pType))
	}

	var retType ZType
	if _, isBlock := e.Body.(*ast.Block); isBlock {
		if e.ReturnType != nil {
			retType = c.resolveTypeExpr(e.ReturnType)
		} else {
			retType = TypeVoid
		}
		prev := c.currentFunc
		c.currentFunc = &FuncInfo{Name: "<closure>", Return: retType}
		c.checkNode(e.Body)
		c.currentFunc = prev
	} else {
		retType = c.checkNode(e.Body)
		if e.ReturnType != nil {
			declared := c.resolveTypeExpr(e.ReturnType)
			if !declared.Equals(retType) {
				c.errorf(e.Pos(), "closure return type mismatch: declared %s, body returns %s", declared, retType)
			}
			retType = declared
		}
	}

	e.GoParams = "zenth_td []interface{}"
	e.GoReturn = goTypeName(retType)
	e.TupleDestructGoTypes = goTypes

	return &FuncType{Params: paramTypes, Returns: retType}
}

// checkPredicateArg validates the single predicate argument for .any(), .all(), and .find()
// on Array and Range. Accepts a closure (with optional tuple destructuring for tuple elements)
// or a function value taking one element and returning Bool.
func (c *Checker) checkPredicateArg(e *ast.CallExpr, methodName string, elemType ZType) {
	if len(e.Args) != 1 {
		c.errorf(e.Pos(), "%s() takes exactly 1 argument, got %d", methodName, len(e.Args))
		for _, arg := range e.Args {
			c.checkNode(arg)
		}
		return
	}
	if closure, ok := e.Args[0].(*ast.ClosureExpr); ok {
		// Multi-param closure on tuple array: destructure
		if tt, ok := elemType.(*TupleType); ok && len(closure.Params) == len(tt.Elems) && len(closure.Params) > 1 {
			closureType := c.checkClosureExprTuple(closure, tt)
			if ft, ok := closureType.(*FuncType); ok {
				if !ft.Returns.Equals(TypeBool) {
					c.errorf(e.Args[0].Pos(), "%s() closure must return Bool, got %s", methodName, ft.Returns)
				}
			}
			return
		}
		if len(closure.Params) != 1 {
			c.errorf(e.Args[0].Pos(), "%s() closure must take exactly 1 parameter, got %d", methodName, len(closure.Params))
			return
		}
		closureType := c.checkClosureExpr(closure, elemType)
		if ft, ok := closureType.(*FuncType); ok {
			if !ft.Params[0].Equals(elemType) {
				c.errorf(e.Args[0].Pos(), "%s() closure parameter type %s does not match element type %s", methodName, ft.Params[0], elemType)
			}
			if !ft.Returns.Equals(TypeBool) {
				c.errorf(e.Args[0].Pos(), "%s() closure must return Bool, got %s", methodName, ft.Returns)
			}
		}
		return
	}
	// Accept any expression that resolves to a compatible FuncType
	argType := c.checkNode(e.Args[0])
	if ft, ok := argType.(*FuncType); ok {
		if len(ft.Params) != 1 {
			c.errorf(e.Args[0].Pos(), "%s() function must take exactly 1 parameter, got %d", methodName, len(ft.Params))
		} else if !ft.Params[0].Equals(elemType) {
			c.errorf(e.Args[0].Pos(), "%s() function parameter type %s does not match element type %s", methodName, ft.Params[0], elemType)
		}
		if !ft.Returns.Equals(TypeBool) {
			c.errorf(e.Args[0].Pos(), "%s() function must return Bool, got %s", methodName, ft.Returns)
		}
		return
	}
	c.errorf(e.Args[0].Pos(), "%s() argument must be a closure or function", methodName)
}

func (c *Checker) checkIfExpr(e *ast.IfExpr) ZType {
	condType := c.checkNode(e.Condition)
	if !condType.Equals(TypeBool) {
		c.errorf(e.Condition.Pos(), "if-expression condition must be Bool, got %s", condType)
	}
	thenType := c.checkNode(e.Then)
	elseType := c.checkNode(e.Else)

	// For else-if chains, the elseType comes from the nested IfExpr
	if !thenType.Equals(elseType) {
		if c.isTypedEmptyLiteralAssignment(e.Else, thenType, elseType) {
			elseType = thenType
		} else if c.isTypedEmptyLiteralAssignment(e.Then, elseType, thenType) {
			thenType = elseType
		} else {
			c.errorf(e.Pos(), "if-expression branches must have same type: then is %s, else is %s", thenType, elseType)
		}
	}

	e.GoType = goTypeName(thenType)
	return thenType
}

func (c *Checker) checkMatchExpr(e *ast.MatchExpr) ZType {
	c.checkNode(e.Subject)
	if len(e.Arms) == 0 {
		c.errorf(e.Pos(), "match expression must have at least one arm")
		return TypeVoid
	}
	var firstType ZType
	for i, arm := range e.Arms {
		c.checkNode(arm.Pattern)
		armType := c.checkNode(arm.Value)
		if i == 0 {
			firstType = armType
		} else if !armType.Equals(firstType) {
			if c.isTypedEmptyLiteralAssignment(arm.Value, firstType, armType) {
				continue
			}
			if c.isTypedEmptyLiteralAssignment(e.Arms[0].Value, armType, firstType) {
				for j := 1; j < i; j++ {
					c.isTypedEmptyLiteralAssignment(e.Arms[j].Value, armType, firstType)
				}
				firstType = armType
				continue
			}
			c.errorf(arm.Value.Pos(), "match expression arms must have same type: first arm is %s, this arm is %s", firstType, armType)
		}
	}
	e.GoType = goTypeName(firstType)
	return firstType
}

func (c *Checker) checkAssertCall(e *ast.CallExpr) ZType {
	args := c.getPositionalArgsForBuiltin(e, "Assert")
	if len(args) < 1 || len(args) > 2 {
		c.errorf(e.Pos(), "Assert() takes 1 or 2 arguments, got %d", len(args))
		return TypeVoid
	}
	argType := c.checkNode(args[0])
	if !argType.Equals(TypeBool) {
		c.errorf(args[0].Pos(), "Assert() argument must be Bool, got %s", argType)
	}
	if len(args) == 2 {
		msgType := c.checkNode(args[1])
		if !msgType.Equals(TypeStr) {
			c.errorf(args[1].Pos(), "Assert() message must be Str, got %s", msgType)
		}
	}
	e.ResolvedFunc = "Assert"
	return TypeVoid
}

func (c *Checker) checkAssertEqCall(e *ast.CallExpr) ZType {
	args := c.getPositionalArgsForBuiltin(e, "AssertEq")
	if len(args) < 2 || len(args) > 3 {
		c.errorf(e.Pos(), "AssertEq() takes 2 or 3 arguments, got %d", len(args))
		return TypeVoid
	}
	gotType := c.checkNode(args[0])
	expectedType := c.checkNode(args[1])
	if !gotType.Equals(expectedType) {
		c.errorf(args[1].Pos(), "AssertEq() arguments must be the same type, got %s and %s", gotType, expectedType)
	} else if _, isObj := gotType.(*ObjType); isObj && !isComparableType(gotType) {
		c.errorf(e.Pos(), "AssertEq() cannot compare %s (obj contains non-comparable fields)", gotType)
	}
	if len(args) == 3 {
		msgType := c.checkNode(args[2])
		if !msgType.Equals(TypeStr) {
			c.errorf(args[2].Pos(), "AssertEq() message must be Str, got %s", msgType)
		}
	}
	e.ResolvedFunc = "AssertEq"
	return TypeVoid
}

// isComparableType checks if a Zenth type maps to a comparable Go type (usable as map key / ==).
func isComparableType(t ZType) bool {
	return isComparableTypeVisited(t, make(map[string]bool))
}

func isComparableTypeVisited(t ZType, visited map[string]bool) bool {
	switch ty := t.(type) {
	case *BuiltinType, *EnumType:
		return true // all builtin and enum types are comparable in Go
	case *ObjType:
		key := ty.Module + "." + ty.Name
		if visited[key] {
			return true
		}
		visited[key] = true
		for _, ft := range ty.Fields {
			if !isComparableTypeVisited(ft, visited) {
				return false
			}
		}
		return true
	case *TupleType:
		// Tuples become []interface{} normally (not comparable), but if all
		// elements are comparable we can generate a struct instead.
		for _, elem := range ty.Elems {
			if !isComparableTypeVisited(elem, visited) {
				return false
			}
		}
		return true
	default:
		return false // slices, maps, sets, functions, etc. are not comparable
	}
}

// tupleStructName generates a Go struct name for a comparable tuple used as set/map key.
func tupleStructName(tt *TupleType) string {
	parts := make([]string, len(tt.Elems))
	for i, elem := range tt.Elems {
		parts[i] = strings.ReplaceAll(goTypeName(elem), ".", "_")
	}
	return "ZenthTuple_" + strings.Join(parts, "_")
}

// tupleFieldGoTypes returns the Go type names for each tuple element.
func tupleFieldGoTypes(tt *TupleType) []string {
	types := make([]string, len(tt.Elems))
	for i, elem := range tt.Elems {
		types[i] = goTypeName(elem)
	}
	return types
}

func goTypeName(t ZType) string {
	switch ty := t.(type) {
	case *BuiltinType:
		switch ty.Name {
		case "Int":
			return "int"
		case "Float":
			return "float64"
		case "Bool":
			return "bool"
		case "Str":
			return "string"
		case "Byte":
			return "byte"
		case "Date":
			return "time.Time"
		case "http.Response":
			return "*ZenthHttpResponse"
		case "http.Client":
			return "*ZenthHttpClient"
		default:
			return ty.Name
		}
	case *SliceType:
		return "[]" + goTypeName(ty.Elem)
	case *HashmapType:
		keyName := goTypeName(ty.Key)
		// Tuple keys use comparable struct types
		if tt, ok := ty.Key.(*TupleType); ok {
			keyName = tupleStructName(tt)
		}
		return "map[" + keyName + "]" + goTypeName(ty.Value)
	case *SetType:
		if tt, ok := ty.Elem.(*TupleType); ok {
			return "map[" + tupleStructName(tt) + "]struct{}"
		}
		return "map[" + goTypeName(ty.Elem) + "]struct{}"
	case *TupleType:
		return "[]interface{}"
	case *ObjType:
		if ty.Module != "" {
			return ty.Module + "." + strings.ToUpper(ty.Name[:1]) + ty.Name[1:]
		}
		return ty.Name
	case *EnumType:
		return ty.Name
	case *FuncType:
		params := make([]string, len(ty.Params))
		for i, p := range ty.Params {
			params[i] = goTypeName(p)
		}
		ret := goTypeName(ty.Returns)
		if ret == "" || ret == "void" {
			return "func(" + strings.Join(params, ", ") + ")"
		}
		return "func(" + strings.Join(params, ", ") + ") " + ret
	default:
		return "interface{}"
	}
}
