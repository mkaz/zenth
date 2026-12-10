package codegen

import (
	"fmt"
	"go/scanner"
	gotoken "go/token"
	"path"
	"strings"

	"github.com/mkaz/zenth/pkg/ast"
	"github.com/mkaz/zenth/pkg/token"
)

// Generator translates a Zenth AST to Go source code.
type Generator struct {
	buf                           strings.Builder
	indent                        int
	PackageName                   string            // defaults to "main"; set to module name for module codegen
	TestMode                      bool              // true when compiling for `zenth test`
	TestFunctions                 []string          // test function names to run in generated test harness main()
	topLevel                      bool              // true when generating package-level (non-function) code
	imports                       map[string]string // Go import path -> alias (or empty)
	externalGoImports             []string          // used import_go paths emitted into imports
	objs                          map[string]*ast.ObjDecl
	funcs                         map[string]*ast.FnDecl // "name" or "StructName.methodName"
	typeAliases                   map[string]*ast.TypeExpr
	needsFmt                      bool
	needsRange                    bool
	needsRangei                   bool
	needsRangeObj                 bool
	needsRangeAny                 bool
	needsRangeAll                 bool
	needsRangeFind                bool
	needsPop                      bool
	needsAdd                      bool
	needsPush                     bool
	loopCounter                   int
	needsContains                 bool
	needsContainsDeep             bool
	needsFile                     bool
	needsIntConv                  bool
	needsF64Conv                  bool
	needsSliceToInt               bool
	needsSliceToF64               bool
	needsSliceToStr               bool
	needsStrIndex                 bool
	needsStrSlice                 bool
	needsStrLines                 bool
	needsMap                      bool
	needsFilter                   bool
	needsAny                      bool
	needsAll                      bool
	needsFind                     bool
	needsSplitOnce                bool
	needsAbsInt                   bool
	needsMinInt                   bool
	needsMaxInt                   bool
	needsMinIntVariadic           bool
	needsMaxIntVariadic           bool
	needsMinF64Variadic           bool
	needsMaxF64Variadic           bool
	needsClampInt                 bool
	needsClampF64                 bool
	needsIntBase                  bool
	needsToBase                   bool
	needsMapget                   bool
	needsHashmapKeys              bool
	needsHashmapValues            bool
	needsHashmapContains          bool
	needsHashmapSortedKeys        bool
	needsHashmapSortedKeysOrdered bool
	needsSetAdd                   bool
	needsSetContains              bool
	needsStrCounts                bool
	needsSliceCounts              bool
	needsSetCounts                bool
	needsSliceMax                 bool
	needsSliceMin                 bool
	needsSliceSum                 bool
	needsSliceTotal               bool
	needsSliceMean                bool
	needsSliceMedian              bool
	needsSliceStdev               bool
	needsSliceSorted              bool
	needsSliceReduce              bool
	needsStringSorted             bool
	needsIsDigit                  bool
	needsPadLeft                  bool
	needsPadRight                 bool
	needsEnumerate                bool
	needsInsert                   bool
	needsRemove                   bool
	needsExtend                   bool
	needsRotate                   bool
	needsRepeat                   bool
	needsGet                      bool
	needsLast                     bool
	needsSignInt                  bool
	needsAssert                   bool
	needsAssertEq                 bool
	enums                         map[string]*ast.EnumDecl
	tupleStructs                  map[string][]string // struct name -> field Go types
	needsEnvDefault               bool
	needsInput                    bool
	needsFlag                     bool
	needsDateFormat               bool
	needsDateFrom                 bool
	needsDateAdd                  bool
	needsDateSub                  bool
	needsLgamma                   bool
	needsHttp                     bool
	needsHttpJsonMap              bool
	needsHttpJsonAs               bool
	needsHttpUrlEncode            bool
	needsHttpUrlDecode            bool
	needsToJson                   bool
	needsFromJsonMap              bool
	needsFromJsonAs               bool
	builtinModules                map[string]string
	flagDecls                     []flagDecl
	inPtrReceiver                 bool
	tempCounter                   int
}

type flagDecl struct {
	name       string // variable name
	goType     string // "bool", "int", "string"
	defaultVal string // Go expression for default value
}

// New creates a new code Generator.
func New() *Generator {
	return &Generator{
		imports:        make(map[string]string),
		builtinModules: make(map[string]string),
		objs:           make(map[string]*ast.ObjDecl),
		enums:          make(map[string]*ast.EnumDecl),
		funcs:          make(map[string]*ast.FnDecl),
		typeAliases:    make(map[string]*ast.TypeExpr),
		tupleStructs:   make(map[string][]string),
	}
}

// ExternalDeps returns external Go module paths required by the generated code.
func (g *Generator) ExternalDeps() []string {
	var deps []string
	deps = append(deps, g.externalGoImports...)
	if g.needsInput {
		deps = append(deps, "golang.org/x/term")
	}
	return deps
}

// Generate produces Go source code from a Zenth AST.
func (g *Generator) Generate(prog *ast.Program) string {
	// First pass: collect objects, functions, and imports
	var explicitImports []*ast.ImportDecl
	for _, stmt := range prog.Stmts {
		switch s := stmt.(type) {
		case *ast.ObjDecl:
			g.objs[s.Name] = s
			for _, m := range s.Methods {
				g.funcs[s.Name+"."+m.Name] = m
			}
		case *ast.EnumDecl:
			g.enums[s.Name] = s
		case *ast.FnDecl:
			g.funcs[s.Name] = s
		case *ast.ImportDecl:
			if !s.IsLocal && !s.IsGoExternal && s.Path == "http" {
				g.addImport(s)
			} else {
				explicitImports = append(explicitImports, s)
			}
		case *ast.TypeAliasDecl:
			g.typeAliases[s.Name] = s.Type
		}
	}

	// Generate all top-level declarations into a buffer
	var body strings.Builder
	skippedAny := false
	g.topLevel = true
	for _, stmt := range prog.Stmts {
		switch s := stmt.(type) {
		case *ast.ImportDecl:
			continue // handled separately
		case *ast.FnDecl:
			if !g.TestMode && strings.HasPrefix(s.Name, "test_") {
				skippedAny = true
				continue
			}
			if g.TestMode && s.Name == "main" {
				skippedAny = true
				continue
			}
			old := g.buf
			g.buf = strings.Builder{}
			g.genNode(stmt)
			body.WriteString(g.buf.String())
			g.buf = old
		default:
			old := g.buf
			g.buf = strings.Builder{}
			g.genNode(stmt)
			body.WriteString(g.buf.String())
			g.buf = old
		}
	}
	g.topLevel = false

	// Add explicit imports. If any top-level functions (test_* in build mode or
	// main in test mode) were omitted, only keep explicit imports actually
	// referenced in the generated body so Go doesn't fail on unused imports.
	if !skippedAny {
		for _, imp := range explicitImports {
			g.addImport(imp)
		}
	} else if len(explicitImports) > 0 {
		usedSelectors := scanUsedSelectors(body.String())
		for _, imp := range explicitImports {
			for _, name := range importSelectorNames(imp) {
				if usedSelectors[name] {
					g.addImport(imp)
					break
				}
			}
		}
	}

	// Now build the final output
	g.buf.Reset()
	pkgName := g.PackageName
	if pkgName == "" {
		pkgName = "main"
	}
	g.writeln("package " + pkgName)
	g.writeln("")

	// Import fmt when used by print/println, interpolation, or helper functions
	if g.needsFmt || g.needsIntConv || g.needsIntBase || g.needsF64Conv || g.needsSliceToInt || g.needsSliceToF64 || g.needsSliceToStr || g.needsAssert || g.needsAssertEq {
		g.imports["fmt"] = ""
	}
	if g.needsFile {
		g.imports["os"] = ""
		g.imports["strings"] = ""
		g.imports["path/filepath"] = ""
	}
	if g.needsIntConv || g.needsIntBase || g.needsSliceToInt {
		g.imports["strings"] = ""
	}
	if g.needsIntConv || g.needsF64Conv || g.needsSliceToInt || g.needsSliceToF64 || g.needsIntBase || g.needsToBase {
		g.imports["strconv"] = ""
	}
	if g.needsIntConv || g.needsF64Conv || g.needsSliceToInt || g.needsSliceToF64 || g.needsSliceToStr || g.needsIntBase || g.needsToBase {
		g.imports["os"] = ""
	}
	if g.needsFlag {
		g.imports["flag"] = ""
	}
	if g.needsStrIndex {
		g.imports["unicode/utf8"] = ""
	}
	if g.needsStrLines {
		g.imports["strings"] = ""
	}
	if g.needsContainsDeep {
		g.imports["reflect"] = ""
	}
	if g.needsHttp {
		g.imports["bytes"] = ""
		g.imports["encoding/json"] = ""
		g.imports["fmt"] = ""
		g.imports["io"] = ""
		g.imports["net/http"] = ""
		g.imports["net/http/cookiejar"] = ""
		g.imports["net/url"] = ""
		g.imports["os"] = ""
		g.imports["strings"] = ""
		g.imports["time"] = ""
	}
	if g.needsHttpJsonMap {
		g.imports["encoding/json"] = ""
		g.imports["fmt"] = ""
		g.imports["os"] = ""
		g.imports["strconv"] = ""
		g.imports["strings"] = ""
	}
	if g.needsHttpJsonAs {
		g.imports["encoding/json"] = ""
		g.imports["fmt"] = ""
		g.imports["os"] = ""
	}
	if g.needsHttpUrlEncode {
		g.imports["net/url"] = ""
	}
	if g.needsHttpUrlDecode {
		g.imports["fmt"] = ""
		g.imports["net/url"] = ""
		g.imports["os"] = ""
	}
	if g.needsToJson {
		g.imports["encoding/json"] = ""
		g.imports["fmt"] = ""
		g.imports["os"] = ""
		g.imports["strings"] = ""
	}
	if g.needsFromJsonMap {
		g.imports["encoding/json"] = ""
		g.imports["fmt"] = ""
		g.imports["os"] = ""
		g.imports["strconv"] = ""
		g.imports["strings"] = ""
	}
	if g.needsFromJsonAs {
		g.imports["encoding/json"] = ""
		g.imports["fmt"] = ""
		g.imports["os"] = ""
	}

	var testFmtPkg, testOsPkg, testIoPkg string
	if g.TestMode && len(g.TestFunctions) > 0 {
		testFmtPkg = "fmt"
		if alias, exists := g.imports["fmt"]; !exists {
			g.imports["fmt"] = ""
		} else if alias != "" {
			testFmtPkg = alias
		}
		testOsPkg = "os"
		if alias, exists := g.imports["os"]; !exists {
			g.imports["os"] = ""
		} else if alias != "" {
			testOsPkg = alias
		}
		testIoPkg = "_zio"
		if alias, exists := g.imports["io"]; !exists {
			g.imports["io"] = "_zio"
		} else if alias != "" {
			testIoPkg = alias
		} else {
			testIoPkg = "io"
		}
	}

	if len(g.imports) > 0 {
		g.writeln("import (")
		g.indent++
		for path, alias := range g.imports {
			if alias != "" {
				g.writef("%s %q\n", alias, path)
			} else {
				g.writef("%q\n", path)
			}
		}
		g.indent--
		g.writeln(")")
		g.writeln("")
	}

	// Emit package-level flag variable declarations
	for _, fd := range g.flagDecls {
		switch fd.goType {
		case "bool":
			g.writef("var _zflag_%s = flag.Bool(%q, %s, \"\")\n", fd.name, fd.name, fd.defaultVal)
		case "int":
			g.writef("var _zflag_%s = flag.Int(%q, %s, \"\")\n", fd.name, fd.name, fd.defaultVal)
		case "string":
			g.writef("var _zflag_%s = flag.String(%q, %s, \"\")\n", fd.name, fd.name, fd.defaultVal)
		}
	}
	if len(g.flagDecls) > 0 {
		g.writeln("")
	}

	if g.needsRangeObj {
		g.writeln("type ZenthRange struct { Start, End, Step int; Inclusive bool }")
		g.writeln("func (r ZenthRange) Contains(x int) bool {")
		g.writeln("\tif r.Step > 0 {")
		g.writeln("\t\tif r.Inclusive { return x >= r.Start && x <= r.End }")
		g.writeln("\t\treturn x >= r.Start && x < r.End")
		g.writeln("\t} else if r.Step < 0 {")
		g.writeln("\t\tif r.Inclusive { return x <= r.Start && x >= r.End }")
		g.writeln("\t\treturn x <= r.Start && x > r.End")
		g.writeln("\t}")
		g.writeln("\treturn false")
		g.writeln("}")
		g.writeln("func (r ZenthRange) Len() int {")
		g.writeln("\tif r.Step == 0 { return 0 }")
		g.writeln("\tif r.Step > 0 {")
		g.writeln("\t\tif !r.Inclusive && r.Start >= r.End { return 0 }")
		g.writeln("\t\tif r.Inclusive && r.Start > r.End { return 0 }")
		g.writeln("\t\td := r.End - r.Start")
		g.writeln("\t\tif !r.Inclusive { return (d-1)/r.Step + 1 }")
		g.writeln("\t\treturn d/r.Step + 1")
		g.writeln("\t}")
		g.writeln("\tif !r.Inclusive && r.Start <= r.End { return 0 }")
		g.writeln("\tif r.Inclusive && r.Start < r.End { return 0 }")
		g.writeln("\td := r.Start - r.End")
		g.writeln("\tif !r.Inclusive { return (d-1)/(-r.Step) + 1 }")
		g.writeln("\treturn d/(-r.Step) + 1")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsRangeAny {
		g.writeln("func (r ZenthRange) Any(f func(int) bool) bool {")
		g.writeln("\tif r.Step == 0 { return false }")
		g.writeln("\tif r.Step > 0 {")
		g.writeln("\t\tfor x := r.Start; (r.Inclusive && x <= r.End) || (!r.Inclusive && x < r.End); x += r.Step {")
		g.writeln("\t\t\tif f(x) { return true }")
		g.writeln("\t\t}")
		g.writeln("\t} else {")
		g.writeln("\t\tfor x := r.Start; (r.Inclusive && x >= r.End) || (!r.Inclusive && x > r.End); x += r.Step {")
		g.writeln("\t\t\tif f(x) { return true }")
		g.writeln("\t\t}")
		g.writeln("\t}")
		g.writeln("\treturn false")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsRangeAll {
		g.writeln("func (r ZenthRange) All(f func(int) bool) bool {")
		g.writeln("\tif r.Step == 0 { return true }")
		g.writeln("\tif r.Step > 0 {")
		g.writeln("\t\tfor x := r.Start; (r.Inclusive && x <= r.End) || (!r.Inclusive && x < r.End); x += r.Step {")
		g.writeln("\t\t\tif !f(x) { return false }")
		g.writeln("\t\t}")
		g.writeln("\t} else {")
		g.writeln("\t\tfor x := r.Start; (r.Inclusive && x >= r.End) || (!r.Inclusive && x > r.End); x += r.Step {")
		g.writeln("\t\t\tif !f(x) { return false }")
		g.writeln("\t\t}")
		g.writeln("\t}")
		g.writeln("\treturn true")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsRangeFind {
		g.writeln("func (r ZenthRange) Find(f func(int) bool) []interface{} {")
		g.writeln("\tif r.Step == 0 { return []interface{}{0, false} }")
		g.writeln("\tif r.Step > 0 {")
		g.writeln("\t\tfor x := r.Start; (r.Inclusive && x <= r.End) || (!r.Inclusive && x < r.End); x += r.Step {")
		g.writeln("\t\t\tif f(x) { return []interface{}{x, true} }")
		g.writeln("\t\t}")
		g.writeln("\t} else {")
		g.writeln("\t\tfor x := r.Start; (r.Inclusive && x >= r.End) || (!r.Inclusive && x > r.End); x += r.Step {")
		g.writeln("\t\t\tif f(x) { return []interface{}{x, true} }")
		g.writeln("\t\t}")
		g.writeln("\t}")
		g.writeln("\treturn []interface{}{0, false}")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsPop {
		g.writeln("func zenth_pop[T any](s *[]T) T {")
		g.writeln("\tif len(*s) == 0 {")
		g.writeln("\t\tvar zero T")
		g.writeln("\t\treturn zero")
		g.writeln("\t}")
		g.writeln("\tn := len(*s) - 1")
		g.writeln("\telem := (*s)[n]")
		g.writeln("\t*s = (*s)[:n]")
		g.writeln("\treturn elem")
		g.writeln("}")
		g.writeln("")
		g.writeln("func zenth_pop_at[T any](s *[]T, i int) T {")
		g.writeln("\tif i < 0 || i >= len(*s) {")
		g.writeln("\t\tvar zero T")
		g.writeln("\t\treturn zero")
		g.writeln("\t}")
		g.writeln("\telem := (*s)[i]")
		g.writeln("\t*s = append((*s)[:i], (*s)[i+1:]...)")
		g.writeln("\treturn elem")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsAdd {
		g.writeln("func zenth_add[T any](s *[]T, elem T) {")
		g.writeln("\t*s = append(*s, elem)")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsPush {
		g.writeln("func zenth_push[T any](s *[]T, elem T) {")
		g.writeln("\t*s = append([]T{elem}, *s...)")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsContains {
		g.writeln("func zenth_contains[T comparable](s []T, elem T) bool {")
		g.writeln("\tfor _, v := range s {")
		g.writeln("\t\tif v == elem { return true }")
		g.writeln("\t}")
		g.writeln("\treturn false")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsContainsDeep {
		g.writeln("func zenth_contains_deep[T any](s []T, elem T) bool {")
		g.writeln("\tfor _, v := range s {")
		g.writeln("\t\tif reflect.DeepEqual(v, elem) { return true }")
		g.writeln("\t}")
		g.writeln("\treturn false")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsGet {
		g.writeln("func zenth_get[T any](s []T, i int, def T) T {")
		g.writeln("\tif i >= 0 && i < len(s) { return s[i] }")
		g.writeln("\treturn def")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsLast {
		g.writeln("func zenth_last[T any](s []T) T {")
		g.writeln("\tif len(s) == 0 {")
		g.writeln("\t\tvar zero T")
		g.writeln("\t\treturn zero")
		g.writeln("\t}")
		g.writeln("\treturn s[len(s)-1]")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSignInt {
		g.writeln("func zenth_sign_int(n int) int {")
		g.writeln("\tif n < 0 {")
		g.writeln("\t\treturn -1")
		g.writeln("\t}")
		g.writeln("\tif n > 0 {")
		g.writeln("\t\treturn 1")
		g.writeln("\t}")
		g.writeln("\treturn 0")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsIsDigit {
		g.writeln("func zenth_is_digit(s string) bool {")
		g.writeln("\treturn len(s) == 1 && s[0] >= '0' && s[0] <= '9'")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsPadLeft {
		g.writeln("func zenth_pad_left(s string, width int, fill string) string {")
		g.writeln("\tr := []rune(s)")
		g.writeln("\tif len(r) >= width { return s }")
		g.writeln("\tf := []rune(fill)")
		g.writeln("\tif len(f) == 0 { return s }")
		g.writeln("\tvar pad []rune")
		g.writeln("\tfor len(pad)+len(r) < width { pad = append(pad, f...) }")
		g.writeln("\tpad = pad[:width-len(r)]")
		g.writeln("\treturn string(pad) + s")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsPadRight {
		g.writeln("func zenth_pad_right(s string, width int, fill string) string {")
		g.writeln("\tr := []rune(s)")
		g.writeln("\tif len(r) >= width { return s }")
		g.writeln("\tf := []rune(fill)")
		g.writeln("\tif len(f) == 0 { return s }")
		g.writeln("\tvar pad []rune")
		g.writeln("\tfor len(r)+len(pad) < width { pad = append(pad, f...) }")
		g.writeln("\tpad = pad[:width-len(r)]")
		g.writeln("\treturn s + string(pad)")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsInsert {
		g.writeln("func zenth_insert[T any](s *[]T, i int, elem T) {")
		g.writeln("\t*s = append(*s, elem)")
		g.writeln("\tcopy((*s)[i+1:], (*s)[i:])")
		g.writeln("\t(*s)[i] = elem")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsRemove {
		g.writeln("func zenth_remove[T any](s *[]T, i int) {")
		g.writeln("\t*s = append((*s)[:i], (*s)[i+1:]...)")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsExtend {
		g.writeln("func zenth_extend[T any](s *[]T, other []T) {")
		g.writeln("\t*s = append(*s, other...)")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsRotate {
		g.writeln("func zenth_rotate[T any](s *[]T, steps int) {")
		g.writeln("\tn := len(*s)")
		g.writeln("\tif n <= 1 {")
		g.writeln("\t\treturn")
		g.writeln("\t}")
		g.writeln("\tk := ((steps % n) + n) % n")
		g.writeln("\tif k == 0 {")
		g.writeln("\t\treturn")
		g.writeln("\t}")
		g.writeln("\trev := func(a []T) {")
		g.writeln("\t\tfor i, j := 0, len(a)-1; i < j; i, j = i+1, j-1 {")
		g.writeln("\t\t\ta[i], a[j] = a[j], a[i]")
		g.writeln("\t\t}")
		g.writeln("\t}")
		g.writeln("\trev((*s)[:k])")
		g.writeln("\trev((*s)[k:])")
		g.writeln("\trev(*s)")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsRepeat {
		g.writeln("func zenth_repeat[T any](src []T, n int) []T {")
		g.writeln("\tr := make([]T, n)")
		g.writeln("\tfor i := 0; i < n; i++ {")
		g.writeln("\t\tr[i] = src[i % len(src)]")
		g.writeln("\t}")
		g.writeln("\treturn r")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsFile {
		g.writeln("type ZenthFile struct { Path string }")
		g.writeln("")
		g.writeln("func zenth_file(path string) ZenthFile { return ZenthFile{Path: path} }")
		g.writeln("")
		g.writeln("func zenth_file_exists(f ZenthFile) bool {")
		g.writeln("\t_, err := os.Stat(f.Path)")
		g.writeln("\treturn err == nil")
		g.writeln("}")
		g.writeln("")
		g.writeln("func zenth_file_read(f ZenthFile) string {")
		g.writeln("\tdata, err := os.ReadFile(f.Path)")
		g.writeln("\tif err != nil {")
		g.writeln("\t\tfmt.Fprintf(os.Stderr, \"error: %v\\n\", err)")
		g.writeln("\t\tos.Exit(1)")
		g.writeln("\t}")
		g.writeln("\treturn string(data)")
		g.writeln("}")
		g.writeln("")
		g.writeln("func zenth_file_lines(f ZenthFile) []string {")
		g.writeln("\treturn strings.Split(strings.TrimRight(zenth_file_read(f), \"\\n\"), \"\\n\")")
		g.writeln("}")
		g.writeln("")
		g.writeln("func zenth_file_name(f ZenthFile) string { return filepath.Base(f.Path) }")
		g.writeln("")
		g.writeln("func zenth_file_ext(f ZenthFile) string { return filepath.Ext(f.Path) }")
		g.writeln("")
		g.writeln("func zenth_file_sections(f ZenthFile) []string {")
		g.writeln("\tcontent := zenth_file_read(f)")
		g.writeln("\tcontent = strings.TrimRight(content, \"\\n\")")
		g.writeln("\treturn strings.Split(content, \"\\n\\n\")")
		g.writeln("}")
		g.writeln("")
		g.writeln("func zenth_file_write(f ZenthFile, content string) {")
		g.writeln("\terr := os.WriteFile(f.Path, []byte(content), 0644)")
		g.writeln("\tif err != nil {")
		g.writeln("\t\tfmt.Fprintf(os.Stderr, \"error: %v\\n\", err)")
		g.writeln("\t\tos.Exit(1)")
		g.writeln("\t}")
		g.writeln("}")
		g.writeln("")
		g.writeln("func zenth_file_append(f ZenthFile, content string) {")
		g.writeln("\tfile, err := os.OpenFile(f.Path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)")
		g.writeln("\tif err != nil {")
		g.writeln("\t\tfmt.Fprintf(os.Stderr, \"error: %v\\n\", err)")
		g.writeln("\t\tos.Exit(1)")
		g.writeln("\t}")
		g.writeln("\tdefer file.Close()")
		g.writeln("\t_, err = file.WriteString(content)")
		g.writeln("\tif err != nil {")
		g.writeln("\t\tfmt.Fprintf(os.Stderr, \"error: %v\\n\", err)")
		g.writeln("\t\tos.Exit(1)")
		g.writeln("\t}")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsIntConv {
		g.writeln("func zenth_int(v interface{}) int {")
		g.writeln("\tswitch x := v.(type) {")
		g.writeln("\tcase int:")
		g.writeln("\t\treturn x")
		g.writeln("\tcase float64:")
		g.writeln("\t\treturn int(x)")
		g.writeln("\tcase float32:")
		g.writeln("\t\treturn int(x)")
		g.writeln("\tcase bool:")
		g.writeln("\t\tif x { return 1 }")
		g.writeln("\t\treturn 0")
		g.writeln("\tcase string:")
		g.writeln("\t\tn, err := strconv.Atoi(strings.TrimSpace(x))")
		g.writeln("\t\tif err != nil {")
		g.writeln("\t\t\tfmt.Fprintf(os.Stderr, \"error: cannot convert %q to int\\n\", x)")
		g.writeln("\t\t\tos.Exit(1)")
		g.writeln("\t\t}")
		g.writeln("\t\treturn n")
		g.writeln("\tdefault:")
		g.writeln("\t\tfmt.Fprintf(os.Stderr, \"error: cannot convert %T to int\\n\", v)")
		g.writeln("\t\tos.Exit(1)")
		g.writeln("\t\treturn 0")
		g.writeln("\t}")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsIntBase {
		g.writeln("func zenth_int_base(s string, base int) int {")
		g.writeln("\tn, err := strconv.ParseInt(strings.TrimSpace(s), base, 64)")
		g.writeln("\tif err != nil {")
		g.writeln("\t\tfmt.Fprintf(os.Stderr, \"error: cannot convert %q to int with base %d\\n\", s, base)")
		g.writeln("\t\tos.Exit(1)")
		g.writeln("\t}")
		g.writeln("\treturn int(n)")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsToBase {
		g.writeln("func zenth_to_base(n int64, base int) string {")
		g.writeln("\treturn strconv.FormatInt(n, base)")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsF64Conv {
		g.writeln("func zenth_f64(v interface{}) float64 {")
		g.writeln("\tswitch x := v.(type) {")
		g.writeln("\tcase float64:")
		g.writeln("\t\treturn x")
		g.writeln("\tcase float32:")
		g.writeln("\t\treturn float64(x)")
		g.writeln("\tcase int:")
		g.writeln("\t\treturn float64(x)")
		g.writeln("\tcase string:")
		g.writeln("\t\tn, err := strconv.ParseFloat(x, 64)")
		g.writeln("\t\tif err != nil {")
		g.writeln("\t\t\tfmt.Fprintf(os.Stderr, \"error: cannot convert %q to Float\\n\", x)")
		g.writeln("\t\t\tos.Exit(1)")
		g.writeln("\t\t}")
		g.writeln("\t\treturn n")
		g.writeln("\tdefault:")
		g.writeln("\t\tfmt.Fprintf(os.Stderr, \"error: cannot convert %T to Float\\n\", v)")
		g.writeln("\t\tos.Exit(1)")
		g.writeln("\t\treturn 0")
		g.writeln("\t}")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSliceToInt {
		g.writeln("func zenth_slice_to_int(s interface{}) []int {")
		g.writeln("\tvar result []int")
		g.writeln("\tswitch xs := s.(type) {")
		g.writeln("\tcase []interface{}:")
		g.writeln("\t\tfor _, v := range xs {")
		g.writeln("\t\t\tn, err := strconv.Atoi(strings.TrimSpace(fmt.Sprint(v)))")
		g.writeln("\t\t\tif err != nil {")
		g.writeln("\t\t\t\tfmt.Fprintf(os.Stderr, \"error: cannot convert %q to int\\n\", fmt.Sprint(v))")
		g.writeln("\t\t\t\tos.Exit(1)")
		g.writeln("\t\t\t}")
		g.writeln("\t\t\tresult = append(result, n)")
		g.writeln("\t\t}")
		g.writeln("\tcase []string:")
		g.writeln("\t\tfor _, v := range xs {")
		g.writeln("\t\t\tn, err := strconv.Atoi(strings.TrimSpace(v))")
		g.writeln("\t\t\tif err != nil {")
		g.writeln("\t\t\t\tfmt.Fprintf(os.Stderr, \"error: cannot convert %q to int\\n\", v)")
		g.writeln("\t\t\t\tos.Exit(1)")
		g.writeln("\t\t\t}")
		g.writeln("\t\t\tresult = append(result, n)")
		g.writeln("\t\t}")
		g.writeln("\t}")
		g.writeln("\treturn result")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSliceToF64 {
		g.writeln("func zenth_slice_to_f64(s interface{}) []float64 {")
		g.writeln("\tvar result []float64")
		g.writeln("\tswitch xs := s.(type) {")
		g.writeln("\tcase []interface{}:")
		g.writeln("\t\tfor _, v := range xs {")
		g.writeln("\t\t\tn, err := strconv.ParseFloat(fmt.Sprint(v), 64)")
		g.writeln("\t\t\tif err != nil {")
		g.writeln("\t\t\t\tfmt.Fprintf(os.Stderr, \"error: cannot convert %q to Float\\n\", fmt.Sprint(v))")
		g.writeln("\t\t\t\tos.Exit(1)")
		g.writeln("\t\t\t}")
		g.writeln("\t\t\tresult = append(result, n)")
		g.writeln("\t\t}")
		g.writeln("\tcase []string:")
		g.writeln("\t\tfor _, v := range xs {")
		g.writeln("\t\t\tn, err := strconv.ParseFloat(v, 64)")
		g.writeln("\t\t\tif err != nil {")
		g.writeln("\t\t\t\tfmt.Fprintf(os.Stderr, \"error: cannot convert %q to Float\\n\", v)")
		g.writeln("\t\t\t\tos.Exit(1)")
		g.writeln("\t\t\t}")
		g.writeln("\t\t\tresult = append(result, n)")
		g.writeln("\t\t}")
		g.writeln("\t}")
		g.writeln("\treturn result")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSliceToStr {
		g.writeln("func zenth_slice_to_str(s interface{}) []string {")
		g.writeln("\tvar result []string")
		g.writeln("\tswitch xs := s.(type) {")
		g.writeln("\tcase []interface{}:")
		g.writeln("\t\tfor _, v := range xs {")
		g.writeln("\t\t\tresult = append(result, fmt.Sprint(v))")
		g.writeln("\t\t}")
		g.writeln("\tcase []int:")
		g.writeln("\t\tfor _, v := range xs {")
		g.writeln("\t\t\tresult = append(result, fmt.Sprint(v))")
		g.writeln("\t\t}")
		g.writeln("\tcase []float64:")
		g.writeln("\t\tfor _, v := range xs {")
		g.writeln("\t\t\tresult = append(result, fmt.Sprint(v))")
		g.writeln("\t\t}")
		g.writeln("\tdefault:")
		g.writeln("\t\tfmt.Fprintf(os.Stderr, \"error: cannot convert %T to []str\\n\", s)")
		g.writeln("\t\tos.Exit(1)")
		g.writeln("\t}")
		g.writeln("\treturn result")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsStrIndex {
		g.writeln("func zenth_str_index(s string, i int) string {")
		g.writeln("\tif i < 0 || i >= len(s) {")
		g.writeln("\t\tpanic(\"string index out of range\")")
		g.writeln("\t}")
		g.writeln("\tpos := 0")
		g.writeln("\tfor pos <= i && s[pos] < 0x80 {")
		g.writeln("\t\tpos++")
		g.writeln("\t}")
		g.writeln("\tif pos > i {")
		g.writeln("\t\treturn s[i : i+1]")
		g.writeln("\t}")
		g.writeln("\tidx := pos")
		g.writeln("\tfor pos < len(s) {")
		g.writeln("\t\tif s[pos] < 0x80 {")
		g.writeln("\t\t\tif idx == i {")
		g.writeln("\t\t\t\treturn s[pos : pos+1]")
		g.writeln("\t\t\t}")
		g.writeln("\t\t\tpos++")
		g.writeln("\t\t} else {")
		g.writeln("\t\t\tr, size := utf8.DecodeRuneInString(s[pos:])")
		g.writeln("\t\t\tif idx == i {")
		g.writeln("\t\t\t\tif r == utf8.RuneError && size == 1 {")
		g.writeln("\t\t\t\t\treturn string(r)")
		g.writeln("\t\t\t\t}")
		g.writeln("\t\t\t\treturn s[pos : pos+size]")
		g.writeln("\t\t\t}")
		g.writeln("\t\t\tpos += size")
		g.writeln("\t\t}")
		g.writeln("\t\tidx++")
		g.writeln("\t}")
		g.writeln("\tpanic(\"string index out of range\")")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsStrLines {
		g.writeln("func zenth_str_lines(s string) []string {")
		g.writeln("\tif s == \"\" {")
		g.writeln("\t\treturn []string{}")
		g.writeln("\t}")
		g.writeln("\tif strings.HasSuffix(s, \"\\r\\n\") {")
		g.writeln("\t\ts = s[:len(s)-2]")
		g.writeln("\t} else if strings.HasSuffix(s, \"\\n\") {")
		g.writeln("\t\ts = s[:len(s)-1]")
		g.writeln("\t}")
		g.writeln("\tlines := strings.Split(s, \"\\n\")")
		g.writeln("\tfor i, line := range lines {")
		g.writeln("\t\tlines[i] = strings.TrimSuffix(line, \"\\r\")")
		g.writeln("\t}")
		g.writeln("\treturn lines")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsStrSlice {
		g.writeln("func zenth_str_slice(s string, lo, hi int) string {")
		g.writeln("\tr := []rune(s)")
		g.writeln("\tif hi < 0 { hi = len(r) }")
		g.writeln("\treturn string(r[lo:hi])")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsEnumerate {
		g.writeln("func zenth_enumerate[T any](s []T) [][]interface{} {")
		g.writeln("\tr := make([][]interface{}, len(s))")
		g.writeln("\tfor i, v := range s { r[i] = []interface{}{i, v} }")
		g.writeln("\treturn r")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsMap {
		g.writeln("func zenth_map[T any, U any](s []T, f func(T) U) []U {")
		g.writeln("\tr := make([]U, len(s))")
		g.writeln("\tfor i, v := range s { r[i] = f(v) }")
		g.writeln("\treturn r")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsFilter {
		g.writeln("func zenth_filter[T any](s []T, f func(T) bool) []T {")
		g.writeln("\tvar r []T")
		g.writeln("\tfor _, v := range s { if f(v) { r = append(r, v) } }")
		g.writeln("\treturn r")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsAny {
		g.writeln("func zenth_any[T any](s []T, f func(T) bool) bool {")
		g.writeln("\tfor _, v := range s { if f(v) { return true } }")
		g.writeln("\treturn false")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsAll {
		g.writeln("func zenth_all[T any](s []T, f func(T) bool) bool {")
		g.writeln("\tfor _, v := range s { if !f(v) { return false } }")
		g.writeln("\treturn true")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsFind {
		g.writeln("func zenth_find[T any](s []T, f func(T) bool) []interface{} {")
		g.writeln("\tfor _, v := range s { if f(v) { return []interface{}{v, true} } }")
		g.writeln("\tvar zero T")
		g.writeln("\treturn []interface{}{zero, false}")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSplitOnce {
		g.writeln("func zenth_split_once(s, sep string) []interface{} {")
		g.writeln("\tparts := strings.SplitN(s, sep, 2)")
		g.writeln("\tif len(parts) == 1 {")
		g.writeln("\t\treturn []interface{}{parts[0], \"\"}")
		g.writeln("\t}")
		g.writeln("\treturn []interface{}{parts[0], parts[1]}")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsAbsInt {
		g.writeln("func zenth_abs_int(v int) int {")
		g.writeln("\tif v < 0 { return -v }")
		g.writeln("\treturn v")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsMinInt {
		g.writeln("func zenth_min_int(a, b int) int {")
		g.writeln("\tif a < b { return a }")
		g.writeln("\treturn b")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsMaxInt {
		g.writeln("func zenth_max_int(a, b int) int {")
		g.writeln("\tif a > b { return a }")
		g.writeln("\treturn b")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsMinIntVariadic {
		g.writeln("func zenth_min_int_variadic(vals ...int) int {")
		g.writeln("\tm := vals[0]")
		g.writeln("\tfor _, v := range vals[1:] { if v < m { m = v } }")
		g.writeln("\treturn m")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsMaxIntVariadic {
		g.writeln("func zenth_max_int_variadic(vals ...int) int {")
		g.writeln("\tm := vals[0]")
		g.writeln("\tfor _, v := range vals[1:] { if v > m { m = v } }")
		g.writeln("\treturn m")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsMinF64Variadic {
		g.writeln("func zenth_min_f64_variadic(vals ...float64) float64 {")
		g.writeln("\tm := vals[0]")
		g.writeln("\tfor _, v := range vals[1:] { if v < m { m = v } }")
		g.writeln("\treturn m")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsMaxF64Variadic {
		g.writeln("func zenth_max_f64_variadic(vals ...float64) float64 {")
		g.writeln("\tm := vals[0]")
		g.writeln("\tfor _, v := range vals[1:] { if v > m { m = v } }")
		g.writeln("\treturn m")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsClampInt {
		g.writeln("func zenth_clamp_int(x, lo, hi int) int {")
		g.writeln("\tif x < lo { return lo }")
		g.writeln("\tif x > hi { return hi }")
		g.writeln("\treturn x")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsClampF64 {
		g.writeln("func zenth_clamp_f64(x, lo, hi float64) float64 {")
		g.writeln("\treturn math.Max(lo, math.Min(x, hi))")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsLgamma {
		g.writeln("func zenth_lgamma(x float64) float64 {")
		g.writeln("\tv, _ := math.Lgamma(x)")
		g.writeln("\treturn v")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsMapget {
		g.writeln("func zenth_mapget[K comparable, V any](m map[K]V, key K, def V) V {")
		g.writeln("\tif v, ok := m[key]; ok { return v }")
		g.writeln("\treturn def")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsHashmapKeys {
		g.writeln("func zenth_hashmap_keys[K comparable, V any](m map[K]V) []K {")
		g.writeln("\tkeys := make([]K, 0, len(m))")
		g.writeln("\tfor k := range m { keys = append(keys, k) }")
		g.writeln("\treturn keys")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsHashmapValues {
		g.writeln("func zenth_hashmap_values[K comparable, V any](m map[K]V) []V {")
		g.writeln("\tvals := make([]V, 0, len(m))")
		g.writeln("\tfor _, v := range m { vals = append(vals, v) }")
		g.writeln("\treturn vals")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsHashmapContains {
		g.writeln("func zenth_hashmap_contains[K comparable, V any](m map[K]V, key K) bool {")
		g.writeln("\t_, ok := m[key]")
		g.writeln("\treturn ok")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsHashmapSortedKeysOrdered {
		g.writeln("func zenth_hashmap_sorted_keys_ordered[K interface{ ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64 | ~string }, V interface{ ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64 | ~string }](m map[K]V, desc bool) []K {")
		g.writeln("\tkeys := make([]K, 0, len(m))")
		g.writeln("\tfor k := range m { keys = append(keys, k) }")
		g.writeln("\tsort.Slice(keys, func(i, j int) bool {")
		g.writeln("\t\tif m[keys[i]] != m[keys[j]] {")
		g.writeln("\t\t\tif desc { return m[keys[i]] > m[keys[j]] }")
		g.writeln("\t\t\treturn m[keys[i]] < m[keys[j]]")
		g.writeln("\t\t}")
		g.writeln("\t\treturn keys[i] < keys[j]")
		g.writeln("\t})")
		g.writeln("\treturn keys")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsHashmapSortedKeys {
		g.writeln("func zenth_hashmap_sorted_keys[K comparable, V interface{ ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64 | ~string }](m map[K]V, desc bool) []K {")
		g.writeln("\tkeys := make([]K, 0, len(m))")
		g.writeln("\tfor k := range m { keys = append(keys, k) }")
		g.writeln("\tsort.Slice(keys, func(i, j int) bool {")
		g.writeln("\t\tif m[keys[i]] != m[keys[j]] {")
		g.writeln("\t\t\tif desc { return m[keys[i]] > m[keys[j]] }")
		g.writeln("\t\t\treturn m[keys[i]] < m[keys[j]]")
		g.writeln("\t\t}")
		g.writeln("\t\treturn fmt.Sprint(keys[i]) < fmt.Sprint(keys[j])")
		g.writeln("\t})")
		g.writeln("\treturn keys")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSetAdd {
		g.writeln("func zenth_set_add[T comparable](s map[T]struct{}, elem T) bool {")
		g.writeln("\tprev := len(s)")
		g.writeln("\ts[elem] = struct{}{}")
		g.writeln("\treturn len(s) > prev")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSetContains {
		g.writeln("func zenth_set_contains[T comparable](s map[T]struct{}, elem T) bool {")
		g.writeln("\t_, ok := s[elem]")
		g.writeln("\treturn ok")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsStrCounts {
		g.writeln("func zenth_str_counts(s string) map[string]int {")
		g.writeln("\tm := make(map[string]int)")
		g.writeln("\tfor _, r := range s { m[string(r)]++ }")
		g.writeln("\treturn m")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSliceCounts {
		g.writeln("func zenth_slice_counts[T comparable](s []T) map[T]int {")
		g.writeln("\tm := make(map[T]int)")
		g.writeln("\tfor _, v := range s { m[v]++ }")
		g.writeln("\treturn m")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSetCounts {
		g.writeln("func zenth_set_counts[T comparable](s map[T]struct{}) map[T]int {")
		g.writeln("\tm := make(map[T]int, len(s))")
		g.writeln("\tfor k := range s { m[k] = 1 }")
		g.writeln("\treturn m")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSliceMax {
		g.writeln("func zenth_slice_max[T interface{ ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64 }](s []T) T {")
		g.writeln("\tif len(s) == 0 { panic(\"max() called on empty array\") }")
		g.writeln("\tm := s[0]")
		g.writeln("\tfor _, v := range s[1:] { if v > m { m = v } }")
		g.writeln("\treturn m")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSliceMin {
		g.writeln("func zenth_slice_min[T interface{ ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64 }](s []T) T {")
		g.writeln("\tif len(s) == 0 { panic(\"min() called on empty array\") }")
		g.writeln("\tm := s[0]")
		g.writeln("\tfor _, v := range s[1:] { if v < m { m = v } }")
		g.writeln("\treturn m")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSliceSum {
		g.writeln("func zenth_slice_sum[T interface{ ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64 }](s []T) T {")
		g.writeln("\tvar total T")
		g.writeln("\tfor _, v := range s { total += v }")
		g.writeln("\treturn total")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSliceTotal {
		g.writeln("func zenth_slice_total[T interface{ ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64 }](s []T) T {")
		g.writeln("\tvar acc T")
		g.writeln("\tfor _, v := range s { acc += v }")
		g.writeln("\treturn acc")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSliceMean {
		g.writeln("func zenth_slice_mean[T interface{ ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64 }](s []T) float64 {")
		g.writeln("\tif len(s) == 0 { panic(\"mean() called on empty array\") }")
		g.writeln("\tvar sum float64")
		g.writeln("\tfor _, v := range s { sum += float64(v) }")
		g.writeln("\treturn sum / float64(len(s))")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSliceMedian {
		g.writeln("func zenth_slice_median[T interface{ ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64 }](s []T) float64 {")
		g.writeln("\tif len(s) == 0 { panic(\"median() called on empty array\") }")
		g.writeln("\tcp := make([]T, len(s))")
		g.writeln("\tcopy(cp, s)")
		g.writeln("\tsort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })")
		g.writeln("\tn := len(cp)")
		g.writeln("\tif n%2 == 0 { return (float64(cp[n/2-1]) + float64(cp[n/2])) / 2.0 }")
		g.writeln("\treturn float64(cp[n/2])")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSliceStdev {
		g.writeln("func zenth_slice_stdev[T interface{ ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64 }](s []T) float64 {")
		g.writeln("\tif len(s) == 0 { panic(\"stdev() called on empty array\") }")
		g.writeln("\tvar sum float64")
		g.writeln("\tfor _, v := range s { sum += float64(v) }")
		g.writeln("\tmean := sum / float64(len(s))")
		g.writeln("\tvar variance float64")
		g.writeln("\tfor _, v := range s { d := float64(v) - mean; variance += d * d }")
		g.writeln("\treturn math.Sqrt(variance / float64(len(s)))")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsAssert {
		g.writeln("func zenth_assert(cond bool, file string, line int, msg string) {")
		g.writeln("\tif !cond {")
		g.writeln("\t\tif msg != \"\" {")
		g.writeln("\t\t\tpanic(fmt.Sprintf(\"assert failed at %s:%d: %s\", file, line, msg))")
		g.writeln("\t\t}")
		g.writeln("\t\tpanic(fmt.Sprintf(\"assert failed at %s:%d\", file, line))")
		g.writeln("\t}")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsAssertEq {
		g.writeln("func zenth_assert_eq[T comparable](got, expected T, file string, line int, msg string) {")
		g.writeln("\tif got != expected {")
		g.writeln("\t\tif msg != \"\" {")
		g.writeln("\t\t\tpanic(fmt.Sprintf(\"assert_eq failed at %s:%d: %s\\n  expected: %v\\n       got: %v\", file, line, msg, expected, got))")
		g.writeln("\t\t}")
		g.writeln("\t\tpanic(fmt.Sprintf(\"assert_eq failed at %s:%d\\n  expected: %v\\n       got: %v\", file, line, expected, got))")
		g.writeln("\t}")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsInput {
		g.writeln("func zenth_input(initial string) string {")
		g.writeln("\tfd := int(os.Stdin.Fd())")
		g.writeln("\toldState, err := term.MakeRaw(fd)")
		g.writeln("\tif err != nil {")
		g.writeln("\t\tfmt.Print(initial)")
		g.writeln("\t\treturn initial")
		g.writeln("\t}")
		g.writeln("\tdefer term.Restore(fd, oldState)")
		g.writeln("\tbuf := []rune(initial)")
		g.writeln("\tcursor := len(buf)")
		g.writeln("\t// Print initial content")
		g.writeln("\tfmt.Print(string(buf))")
		g.writeln("\tvar b [1]byte")
		g.writeln("\tfor {")
		g.writeln("\t\tos.Stdin.Read(b[:])")
		g.writeln("\t\tswitch {")
		g.writeln("\t\tcase b[0] == 13 || b[0] == 10: // Enter")
		g.writeln("\t\t\tfmt.Print(\"\\r\\n\")")
		g.writeln("\t\t\treturn string(buf)")
		g.writeln("\t\tcase b[0] == 3: // Ctrl-C")
		g.writeln("\t\t\tfmt.Print(\"\\r\\n\")")
		g.writeln("\t\t\tos.Exit(1)")
		g.writeln("\t\tcase b[0] == 127 || b[0] == 8: // Backspace")
		g.writeln("\t\t\tif cursor > 0 {")
		g.writeln("\t\t\t\tbuf = append(buf[:cursor-1], buf[cursor:]...)")
		g.writeln("\t\t\t\tcursor--")
		g.writeln("\t\t\t}")
		g.writeln("\t\tcase b[0] == 1: // Ctrl-A (Home)")
		g.writeln("\t\t\tcursor = 0")
		g.writeln("\t\tcase b[0] == 5: // Ctrl-E (End)")
		g.writeln("\t\t\tcursor = len(buf)")
		g.writeln("\t\tcase b[0] == 21: // Ctrl-U (clear line)")
		g.writeln("\t\t\tbuf = buf[:0]")
		g.writeln("\t\t\tcursor = 0")
		g.writeln("\t\tcase b[0] == 27: // Escape sequence")
		g.writeln("\t\t\tvar seq [2]byte")
		g.writeln("\t\t\tos.Stdin.Read(seq[:1])")
		g.writeln("\t\t\tif seq[0] == '[' {")
		g.writeln("\t\t\t\tos.Stdin.Read(seq[1:])")
		g.writeln("\t\t\t\tswitch seq[1] {")
		g.writeln("\t\t\t\tcase 'D': // Left")
		g.writeln("\t\t\t\t\tif cursor > 0 { cursor-- }")
		g.writeln("\t\t\t\tcase 'C': // Right")
		g.writeln("\t\t\t\t\tif cursor < len(buf) { cursor++ }")
		g.writeln("\t\t\t\tcase 'H': // Home")
		g.writeln("\t\t\t\t\tcursor = 0")
		g.writeln("\t\t\t\tcase 'F': // End")
		g.writeln("\t\t\t\t\tcursor = len(buf)")
		g.writeln("\t\t\t\tcase '3': // Delete")
		g.writeln("\t\t\t\t\tos.Stdin.Read(seq[:1]) // consume '~'")
		g.writeln("\t\t\t\t\tif cursor < len(buf) {")
		g.writeln("\t\t\t\t\t\tbuf = append(buf[:cursor], buf[cursor+1:]...)")
		g.writeln("\t\t\t\t\t}")
		g.writeln("\t\t\t\t}")
		g.writeln("\t\t\t}")
		g.writeln("\t\tdefault:")
		g.writeln("\t\t\tif b[0] >= 32 && b[0] < 127 {")
		g.writeln("\t\t\t\tbuf = append(buf[:cursor], append([]rune{rune(b[0])}, buf[cursor:]...)...)")
		g.writeln("\t\t\t\tcursor++")
		g.writeln("\t\t\t}")
		g.writeln("\t\t}")
		g.writeln("\t\t// Redraw line")
		g.writeln("\t\tfmt.Print(\"\\r\\033[K\" + string(buf))")
		g.writeln("\t\tif cursor < len(buf) {")
		g.writeln("\t\t\tfmt.Printf(\"\\033[%dD\", len(buf)-cursor)")
		g.writeln("\t\t}")
		g.writeln("\t}")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsEnvDefault {
		g.writeln("func zenth_env_default(key, def string) string {")
		g.writeln("\tif v := os.Getenv(key); v != \"\" {")
		g.writeln("\t\treturn v")
		g.writeln("\t}")
		g.writeln("\treturn def")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsDateFormat {
		g.writeln("func zenth_date_format(d time.Time, fmt string) string {")
		g.writeln("\treplacer := map[string]string{")
		g.writeln("\t\t\"%Y\": \"2006\", \"%m\": \"01\", \"%d\": \"02\",")
		g.writeln("\t\t\"%H\": \"15\", \"%M\": \"04\", \"%S\": \"05\",")
		g.writeln("\t\t\"%y\": \"06\", \"%B\": \"January\", \"%b\": \"Jan\",")
		g.writeln("\t\t\"%A\": \"Monday\", \"%a\": \"Mon\",")
		g.writeln("\t}")
		g.writeln("\tgoFmt := fmt")
		g.writeln("\tfor py, go_ := range replacer { goFmt = strings.ReplaceAll(goFmt, py, go_) }")
		g.writeln("\treturn d.Format(goFmt)")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsDateFrom {
		g.writeln("func zenth_date_from(dateStr, fmt string) time.Time {")
		g.writeln("\treplacer := map[string]string{")
		g.writeln("\t\t\"%Y\": \"2006\", \"%m\": \"01\", \"%d\": \"02\",")
		g.writeln("\t\t\"%H\": \"15\", \"%M\": \"04\", \"%S\": \"05\",")
		g.writeln("\t\t\"%y\": \"06\", \"%B\": \"January\", \"%b\": \"Jan\",")
		g.writeln("\t\t\"%A\": \"Monday\", \"%a\": \"Mon\",")
		g.writeln("\t}")
		g.writeln("\tgoFmt := fmt")
		g.writeln("\tfor py, go_ := range replacer { goFmt = strings.ReplaceAll(goFmt, py, go_) }")
		g.writeln("\tt, err := time.Parse(goFmt, dateStr)")
		g.writeln("\tif err != nil { panic(\"Date.from: \" + err.Error()) }")
		g.writeln("\treturn t")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsDateAdd {
		g.writeln("func zenth_date_add(d time.Time, val int, unit string) time.Time {")
		g.writeln("\tswitch unit {")
		g.writeln("\tcase \"days\": return d.AddDate(0, 0, val)")
		g.writeln("\tcase \"months\": return d.AddDate(0, val, 0)")
		g.writeln("\tcase \"years\": return d.AddDate(val, 0, 0)")
		g.writeln("\tdefault: panic(\"Date.add: unknown unit '\" + unit + \"' (use days, months, years)\")")
		g.writeln("\t}")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsDateSub {
		g.writeln("func zenth_date_sub(d time.Time, val int, unit string) time.Time {")
		g.writeln("\tswitch unit {")
		g.writeln("\tcase \"days\": return d.AddDate(0, 0, -val)")
		g.writeln("\tcase \"months\": return d.AddDate(0, -val, 0)")
		g.writeln("\tcase \"years\": return d.AddDate(-val, 0, 0)")
		g.writeln("\tdefault: panic(\"Date.sub: unknown unit '\" + unit + \"' (use days, months, years)\")")
		g.writeln("\t}")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSliceSorted {
		g.writeln("func zenth_slice_sorted[T interface{ ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64 | ~string }](s []T, desc bool) []T {")
		g.writeln("\tc := make([]T, len(s))")
		g.writeln("\tcopy(c, s)")
		g.writeln("\tif desc {")
		g.writeln("\t\tsort.Slice(c, func(i, j int) bool { return c[i] > c[j] })")
		g.writeln("\t} else {")
		g.writeln("\t\tsort.Slice(c, func(i, j int) bool { return c[i] < c[j] })")
		g.writeln("\t}")
		g.writeln("\treturn c")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsStringSorted {
		g.writeln("func zenth_string_sorted(s string, desc bool) string {")
		g.writeln("\tr := []rune(s)")
		g.writeln("\tif desc {")
		g.writeln("\t\tsort.Slice(r, func(i, j int) bool { return r[i] > r[j] })")
		g.writeln("\t} else {")
		g.writeln("\t\tsort.Slice(r, func(i, j int) bool { return r[i] < r[j] })")
		g.writeln("\t}")
		g.writeln("\treturn string(r)")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsSliceReduce {
		g.writeln("func zenth_slice_reduce[T any](s []T, f func(T, T) T, hasInit bool, init T) T {")
		g.writeln("\tif !hasInit {")
		g.writeln("\t\tif len(s) == 0 { panic(\"reduce() called on empty array with no initial value\") }")
		g.writeln("\t\tacc := s[0]")
		g.writeln("\t\tfor _, v := range s[1:] { acc = f(acc, v) }")
		g.writeln("\t\treturn acc")
		g.writeln("\t}")
		g.writeln("\tacc := init")
		g.writeln("\tfor _, v := range s { acc = f(acc, v) }")
		g.writeln("\treturn acc")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsToJson {
		g.writeln("func zenth_to_json(v any, pretty bool, indent int) string {")
		g.writeln("\tvar (")
		g.writeln("\t\tb   []byte")
		g.writeln("\t\terr error")
		g.writeln("\t)")
		g.writeln("\tif pretty {")
		g.writeln("\t\tif indent < 0 {")
		g.writeln("\t\t\tindent = 0")
		g.writeln("\t\t}")
		g.writeln("\t\tb, err = json.MarshalIndent(v, \"\", strings.Repeat(\" \", indent))")
		g.writeln("\t} else {")
		g.writeln("\t\tb, err = json.Marshal(v)")
		g.writeln("\t}")
		g.writeln("\tif err != nil {")
		g.writeln("\t\tfmt.Fprintf(os.Stderr, \"json() error: %v\\n\", err)")
		g.writeln("\t\tos.Exit(1)")
		g.writeln("\t}")
		g.writeln("\treturn string(b)")
		g.writeln("}")
		g.writeln("")
	}
	if g.needsFromJsonMap {
		g.writeln(`func zenth_from_json_map(s string) map[string]string {
	var raw map[string]interface{}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	if err := dec.Decode(&raw); err != nil {
		fmt.Fprintf(os.Stderr, "json() decode error: %v\n", err)
		os.Exit(1)
	}
	res := make(map[string]string, len(raw))
	for k, v := range raw {
		switch val := v.(type) {
		case nil:
			res[k] = ""
		case string:
			res[k] = val
		case json.Number:
			res[k] = val.String()
		case float64:
			res[k] = strconv.FormatFloat(val, 'f', -1, 64)
		case bool:
			res[k] = strconv.FormatBool(val)
		default:
			b, err := json.Marshal(val)
			if err != nil {
				res[k] = fmt.Sprintf("%v", val)
			} else {
				res[k] = string(b)
			}
		}
	}
	return res
}
`)
	}
	if g.needsFromJsonAs {
		g.writeln(`func zenth_from_json_as[T any](s string) T {
	var v T
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		fmt.Fprintf(os.Stderr, "json() decode error: %v\n", err)
		os.Exit(1)
	}
	return v
}
`)
	}

	// Emit tuple struct definitions and conversion helpers for set(tuple(...))
	for name, fieldTypes := range g.tupleStructs {
		// Struct definition
		g.writef("type %s struct {\n", name)
		for i, ft := range fieldTypes {
			g.writef("\tF%d %s\n", i, ft)
		}
		g.writeln("}")
		g.writeln("")

		// Tuple-to-struct conversion
		g.writef("func zenth_to_%s(t []interface{}) %s {\n", name, name)
		g.writef("\treturn %s{", name)
		for i, ft := range fieldTypes {
			if i > 0 {
				g.write(", ")
			}
			g.writef("t[%d].(%s)", i, ft)
		}
		g.writeln("}")
		g.writeln("}")
		g.writeln("")

		// Struct-to-tuple conversion
		g.writef("func zenth_from_%s(s %s) []interface{} {\n", name, name)
		g.write("\treturn []interface{}{")
		for i := range fieldTypes {
			if i > 0 {
				g.write(", ")
			}
			g.writef("s.F%d", i)
		}
		g.writeln("}")
		g.writeln("}")
		g.writeln("")
	}

	g.emitHttpHelpers()

	g.buf.WriteString(body.String())

	if g.TestMode && len(g.TestFunctions) > 0 {
		g.writeTestMain(testFmtPkg, testOsPkg, testIoPkg)
	}

	return g.buf.String()
}

func (g *Generator) writeTestMain(fmtPkg, osPkg, ioPkg string) {
	g.writeln("")
	g.writeln("func main() {")
	g.writeln("\t_zpassed := 0")
	g.writeln("\t_zfailed := 0")
	g.writef("\t_zorigStdout := %s.Stdout\n", osPkg)
	g.writef("\t_zorigStderr := %s.Stderr\n", osPkg)
	g.writeln("\t_ztests := []struct {")
	g.writeln("\t\tname string")
	g.writeln("\t\tfn   func()")
	g.writeln("\t}{")
	for _, name := range g.TestFunctions {
		g.writef("\t\t{%q, %s},\n", name, name)
	}
	g.writeln("\t}")
	g.writeln("\tfor _, _ztc := range _ztests {")
	g.writef("\t\t_zr, _zw, _zerr := %s.Pipe()\n", osPkg)
	g.writeln("\t\tvar _zoutCh chan string")
	g.writeln("\t\tif _zerr == nil {")
	g.writef("\t\t\t%s.Stdout = _zw\n", osPkg)
	g.writef("\t\t\t%s.Stderr = _zw\n", osPkg)
	g.writeln("\t\t\t_zoutCh = make(chan string, 1)")
	g.writeln("\t\t\tgo func() {")
	g.writef("\t\t\t\t_zb, _ := %s.ReadAll(_zr)\n", ioPkg)
	g.writeln("\t\t\t\t_zoutCh <- string(_zb)")
	g.writeln("\t\t\t}()")
	g.writeln("\t\t}")
	g.writeln("\t\tvar _zfail any")
	g.writeln("\t\tfunc() {")
	g.writeln("\t\t\tdefer func() {")
	g.writeln("\t\t\t\tif _zrec := recover(); _zrec != nil {")
	g.writeln("\t\t\t\t\t_zfail = _zrec")
	g.writeln("\t\t\t\t}")
	g.writeln("\t\t\t}()")
	g.writeln("\t\t\t_ztc.fn()")
	g.writeln("\t\t}()")
	g.writeln("\t\tvar _zcaptured string")
	g.writeln("\t\tif _zerr == nil {")
	g.writef("\t\t\t%s.Stdout = _zorigStdout\n", osPkg)
	g.writef("\t\t\t%s.Stderr = _zorigStderr\n", osPkg)
	g.writeln("\t\t\t_zw.Close()")
	g.writeln("\t\t\t_zcaptured = <-_zoutCh")
	g.writeln("\t\t\t_zr.Close()")
	g.writeln("\t\t}")
	g.writeln("\t\tif _zcaptured != \"\" {")
	g.writef("\t\t\t%s.Fprintf(_zorigStdout, \"OUTPUT %%s %%q\\n\", _ztc.name, _zcaptured)\n", fmtPkg)
	g.writeln("\t\t}")
	g.writeln("\t\tif _zfail != nil {")
	g.writef("\t\t\t%s.Fprintf(_zorigStdout, \"FAIL %%s %%q\\n\", _ztc.name, %s.Sprint(_zfail))\n", fmtPkg, fmtPkg)
	g.writeln("\t\t\t_zfailed++")
	g.writeln("\t\t} else {")
	g.writef("\t\t\t%s.Fprintf(_zorigStdout, \"PASS %%s\\n\", _ztc.name)\n", fmtPkg)
	g.writeln("\t\t\t_zpassed++")
	g.writeln("\t\t}")
	g.writeln("\t}")
	g.writef("\t%s.Fprintf(_zorigStdout, \"%%d passed, %%d failed\\n\", _zpassed, _zfailed)\n", fmtPkg)
	g.writef("\tif _zfailed > 0 { %s.Exit(1) }\n", osPkg)
	g.writeln("}")
}

// scanUsedSelectors tokenizes Go source and returns all identifiers immediately
// followed by a '.' token (e.g. package qualifiers like "math" in "math.Sqrt").
func scanUsedSelectors(src string) map[string]bool {
	used := make(map[string]bool)
	fset := gotoken.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	var s scanner.Scanner
	s.Init(file, []byte(src), nil, 0)

	var prevTok gotoken.Token
	var prevLit string
	for {
		_, tok, lit := s.Scan()
		if tok == gotoken.EOF {
			break
		}
		if tok == gotoken.PERIOD && prevTok == gotoken.IDENT {
			used[prevLit] = true
		}
		prevTok = tok
		prevLit = lit
	}
	return used
}

// importSelectorNames returns the candidate Go package qualifier names for an ImportDecl.
func importSelectorNames(imp *ast.ImportDecl) []string {
	if imp.Alias != "" {
		return []string{imp.Alias}
	}
	var goPath string
	switch {
	case imp.IsLocal:
		goPath = imp.GoPackagePath
	case imp.IsGoExternal:
		goPath = imp.Path
	default:
		goPath = mapImportPath(imp.Path)
	}
	base := path.Base(goPath)
	names := []string{base}
	// Go modules with major version suffixes (e.g. "example.com/foo/v2")
	// typically declare package "foo" rather than "v2".
	if imp.IsGoExternal && len(base) >= 2 && base[0] == 'v' {
		allDigits := true
		for i := 1; i < len(base); i++ {
			if base[i] < '0' || base[i] > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			parent := path.Base(path.Dir(goPath))
			if parent != "." && parent != "/" {
				names = append(names, parent)
			}
		}
	}
	return names
}

func (g *Generator) addImport(imp *ast.ImportDecl) {
	if imp.IsLocal {
		// GoPackagePath is set by the driver (e.g., "zenth_output/utils")
		g.imports[imp.GoPackagePath] = imp.Alias
		return
	}
	if imp.IsGoExternal {
		// External Go module — use path verbatim
		g.imports[imp.Path] = imp.Alias
		g.externalGoImports = append(g.externalGoImports, imp.Path)
		return
	}
	if imp.Path == "http" {
		name := imp.Alias
		if name == "" {
			name = "http"
		}
		g.builtinModules[name] = "http"
		return
	}
	goPath := mapImportPath(imp.Path)
	g.imports[goPath] = imp.Alias
}

func mapImportPath(zenthPath string) string {
	switch zenthPath {
	case "fmt":
		return "fmt"
	case "math":
		return "math"
	case "os":
		return "os"
	case "strings", "str":
		return "strings"
	case "io":
		return "io"
	default:
		return zenthPath
	}
}

func sortedDescArg(args []ast.Node, defaultDesc bool) bool {
	if len(args) == 0 {
		return defaultDesc
	}
	value := args[0]
	if named, ok := value.(*ast.NamedArgExpr); ok {
		value = named.Value
	}
	strLit, ok := value.(*ast.StringLitExpr)
	if !ok {
		return defaultDesc
	}
	return strings.ToLower(strLit.Value) == "desc"
}

func (g *Generator) write(s string) {
	g.buf.WriteString(s)
}

func (g *Generator) writeln(s string) {
	g.writeIndent()
	g.buf.WriteString(s)
	g.buf.WriteString("\n")
}

func (g *Generator) writef(format string, args ...any) {
	g.writeIndent()
	fmt.Fprintf(&g.buf, format, args...)
}

func (g *Generator) writeIndent() {
	for i := 0; i < g.indent; i++ {
		g.buf.WriteString("\t")
	}
}

func (g *Generator) genNode(node ast.Node) {
	switch n := node.(type) {
	case *ast.FnDecl:
		g.genFnDecl(n)
	case *ast.ObjDecl:
		g.genObjDecl(n)
	case *ast.EnumDecl:
		g.genEnumDecl(n)
	case *ast.InterfaceDecl:
		g.genInterfaceDecl(n)
	case *ast.TypeAliasDecl:
		g.writef("type %s = %s\n\n", n.Name, g.genType(n.Type))
	case *ast.Block:
		g.genBlock(n)
	case *ast.LetStmt:
		g.genLetStmt(n)
	case *ast.VarStmt:
		g.genVarStmt(n)
	case *ast.ConstStmt:
		g.genConstStmt(n)
	case *ast.TupleDestructStmt:
		g.genTupleDestructStmt(n)
	case *ast.ArrayDestructStmt:
		g.genArrayDestructStmt(n)
	case *ast.AssignStmt:
		g.genAssignStmt(n)
	case *ast.MultiAssignStmt:
		g.genMultiAssignStmt(n)
	case *ast.ReturnStmt:
		g.genReturnStmt(n)
	case *ast.IfStmt:
		g.genIfStmt(n)
	case *ast.ForStmt:
		g.genForStmt(n)
	case *ast.ForInStmt:
		g.genForInStmt(n)
	case *ast.LoopStmt:
		g.genLoopStmt(n)
	case *ast.MatchStmt:
		g.genMatchStmt(n)
	case *ast.BreakStmt:
		g.writeln("break")
	case *ast.ContinueStmt:
		g.writeln("continue")
	case *ast.IncDecStmt:
		g.genIncDecStmt(n)
	case *ast.ExprStmt:
		g.writeIndent()
		g.genExpr(n.Expr)
		g.write("\n")
	default:
		g.writef("// unhandled: %T\n", node)
	}
}

func (g *Generator) genFnDecl(f *ast.FnDecl) {
	g.writeIndent()
	g.write("func ")
	if f.OwnerObj != "" {
		if f.MutatesSelf {
			g.write("(self *")
		} else {
			g.write("(self ")
		}
		g.write(f.OwnerObj)
		g.write(") ")
		g.write(exportName(f.Name))
	} else if g.PackageName != "" && g.PackageName != "main" {
		// Module packages need exported (capitalized) function names so they're
		// accessible from other Go packages.
		g.write(exportName(f.Name))
	} else {
		g.write(f.Name)
	}
	g.write("(")
	for i, p := range f.Params {
		if i > 0 {
			g.write(", ")
		}
		g.write(p.Name)
		g.write(" ")
		g.write(g.genType(p.Type))
	}
	g.write(")")
	if f.ReturnType != nil {
		g.write(" ")
		g.write(g.genType(f.ReturnType))
	}
	g.write(" {\n")
	g.indent++
	// Clear topLevel so declarations inside function bodies use local syntax
	savedTopLevel := g.topLevel
	g.topLevel = false
	defer func() { g.topLevel = savedTopLevel }()
	savedPtrRecv := g.inPtrReceiver
	g.inPtrReceiver = f.OwnerObj != "" && f.MutatesSelf
	defer func() { g.inPtrReceiver = savedPtrRecv }()
	if f.Name == "main" && f.OwnerObj == "" {
		// Generate body into temp buffer so we know if flag() was used
		oldBuf := g.buf
		g.buf = strings.Builder{}
		if f.Body != nil {
			for _, stmt := range f.Body.Stmts {
				g.genNode(stmt)
			}
		}
		bodyStr := g.buf.String()
		g.buf = oldBuf
		if g.needsFlag {
			g.writeln("flag.Parse()")
		}
		g.buf.WriteString(bodyStr)
	} else {
		if f.Body != nil {
			for _, stmt := range f.Body.Stmts {
				g.genNode(stmt)
			}
		}
	}
	g.indent--
	g.writeln("}")
	g.writeln("")
}

func (g *Generator) genObjDecl(s *ast.ObjDecl) {
	g.writef("type %s struct {\n", s.Name)
	g.indent++
	for _, f := range s.Fields {
		g.writef("%s %s `json:\"%s\"`\n", exportName(f.Name), g.genType(f.Type), f.Name)
	}
	g.indent--
	g.writeln("}")
	g.writeln("")

	if !objHasStringMethod(s) {
		g.genDefaultObjStringMethod(s)
	}

	// Generate methods
	for _, m := range s.Methods {
		g.genFnDecl(m)
	}
}

func (g *Generator) genEnumDecl(e *ast.EnumDecl) {
	// type Color string
	g.writef("type %s string\n\n", e.Name)

	// const block
	g.writeln("const (")
	g.indent++
	for _, v := range e.Variants {
		val := v.Name // default: variant name
		if v.StrValue != nil {
			val = v.StrValue.Value
		}
		g.writef("%s_%s %s = %q\n", e.Name, v.Name, e.Name, val)
	}
	g.indent--
	g.writeln(")")
	g.writeln("")

	// String() method for printing
	g.writef("func (e %s) String() string {\n", e.Name)
	g.indent++
	g.writeln("return string(e)")
	g.indent--
	g.writeln("}")
	g.writeln("")
}

func (g *Generator) genDefaultObjStringMethod(s *ast.ObjDecl) {
	g.writef("func (self %s) String() string {\n", s.Name)
	g.indent++

	if len(s.Fields) == 0 {
		g.writeIndent()
		g.writef("return %q\n", s.Name+"()")
		g.indent--
		g.writeln("}")
		g.writeln("")
		return
	}

	var format strings.Builder
	format.WriteString(s.Name + "(")
	for i, f := range s.Fields {
		if i > 0 {
			format.WriteString(", ")
		}
		format.WriteString(f.Name + "=" + objFieldFormatVerb(f.Type))
	}
	format.WriteString(")")

	g.needsFmt = true
	g.writeIndent()
	g.writef("return fmt.Sprintf(%q", format.String())
	for _, f := range s.Fields {
		g.write(", ")
		g.write("self." + exportName(f.Name))
	}
	g.write(")\n")
	g.indent--
	g.writeln("}")
	g.writeln("")
}

func objHasStringMethod(s *ast.ObjDecl) bool {
	for _, m := range s.Methods {
		if strings.EqualFold(m.Name, "string") {
			return true
		}
	}
	return false
}

func objFieldFormatVerb(t *ast.TypeExpr) string {
	if t != nil && !t.IsSlice && t.Name == "Str" {
		return "%q"
	}
	return "%v"
}

func (g *Generator) genInterfaceDecl(iface *ast.InterfaceDecl) {
	g.writef("type %s interface {\n", iface.Name)
	g.indent++
	for _, m := range iface.Methods {
		g.writeIndent()
		g.write(exportName(m.Name))
		g.write("(")
		for i, p := range m.Params {
			if i > 0 {
				g.write(", ")
			}
			g.write(p.Name)
			g.write(" ")
			g.write(g.genType(p.Type))
		}
		g.write(")")
		if m.ReturnType != nil {
			g.write(" ")
			g.write(g.genType(m.ReturnType))
		}
		g.write("\n")
	}
	g.indent--
	g.writeln("}")
	g.writeln("")
}

func (g *Generator) genBlock(b *ast.Block) {
	for _, stmt := range b.Stmts {
		g.genNode(stmt)
	}
}

func (g *Generator) genLetStmt(s *ast.LetStmt) {
	g.writeIndent()
	if g.topLevel {
		// Package-level: must use var declaration syntax
		if s.Type != nil {
			g.write("var " + s.Name + " " + g.genType(s.Type) + " = ")
		} else {
			g.write("var " + s.Name + " = ")
		}
		g.genExpr(s.Value)
		g.write("\n")
		return
	}
	if s.Infer || s.Type == nil {
		g.write(s.Name + " := ")
	} else {
		g.write("var " + s.Name + " " + g.genType(s.Type) + " = ")
	}
	g.genExpr(s.Value)
	g.write("\n")
	// Suppress Go's "declared and not used" by referencing with _
	g.writef("_ = %s\n", s.Name)
}

func (g *Generator) genVarStmt(s *ast.VarStmt) {
	g.writeIndent()
	if g.topLevel {
		// Package-level: must use var declaration syntax
		if s.Type != nil {
			g.write("var " + s.Name + " " + g.genType(s.Type) + " = ")
		} else {
			g.write("var " + s.Name + " = ")
		}
		g.genExpr(s.Value)
		g.write("\n")
		return
	}
	if s.Infer || s.Type == nil {
		g.write(s.Name + " := ")
	} else {
		g.write("var " + s.Name + " " + g.genType(s.Type) + " = ")
	}
	g.genExpr(s.Value)
	g.write("\n")
}

func (g *Generator) genConstStmt(s *ast.ConstStmt) {
	g.writeIndent()
	if g.topLevel {
		// Package-level: use Go const declaration
		g.write("const " + s.Name + " = ")
		g.genExpr(s.Value)
		g.write("\n")
		return
	}
	// Go const requires compile-time constant expressions
	// Use var for safety since Zenth const may reference runtime values
	g.write(s.Name + " := ")
	g.genExpr(s.Value)
	g.write("\n")
	g.writef("_ = %s\n", s.Name)
}

func (g *Generator) genTupleDestructStmt(s *ast.TupleDestructStmt) {
	tmp := fmt.Sprintf("__ztuple%d", g.tempCounter)
	g.tempCounter++
	g.writeIndent()
	g.write(tmp + " := ")
	g.genExpr(s.Value)
	g.write("\n")
	for i, name := range s.Names {
		if name == "_" {
			continue
		}
		g.writeIndent()
		if s.Kind == token.Var {
			g.write("var " + name + " = ")
		} else {
			g.write(name + " := ")
		}
		g.write(fmt.Sprintf("%s[%d]", tmp, i))
		if i < len(s.ElemGoTypes) && s.ElemGoTypes[i] != "" && s.ElemGoTypes[i] != "interface{}" {
			g.write(".(" + s.ElemGoTypes[i] + ")")
		}
		g.write("\n")
		if s.Kind != token.Var {
			g.writef("_ = %s\n", name)
		}
	}
}

func (g *Generator) genArrayDestructStmt(s *ast.ArrayDestructStmt) {
	tmp := fmt.Sprintf("__zarr%d", g.tempCounter)
	g.tempCounter++
	g.writeIndent()
	g.write(tmp + " := ")
	g.genExpr(s.Value)
	g.write("\n")
	for i, name := range s.Names {
		if name == "_" {
			continue
		}
		g.writeIndent()
		if s.Kind == token.Var {
			g.write("var " + name + " = ")
		} else {
			g.write(name + " := ")
		}
		g.writef("%s[%d]", tmp, i)
		g.write("\n")
		if s.Kind != token.Var {
			g.writef("_ = %s\n", name)
		}
	}
}

func (g *Generator) genAssignStmt(s *ast.AssignStmt) {
	// Mutating a field on a value obj stored in a hashmap (e.g. m[k].x = 5 or m[k].pos.x += 1)
	// requires read-modify-write because Go map values are not addressable.
	if idx, fields := findHashmapIndexRoot(s.Target); idx != nil && len(fields) > 0 {
		tc := g.tempCounter
		g.tempCounter++
		g.writeIndent()
		g.write("{ ")
		g.writef("__zhm%d := ", tc)
		g.genExpr(idx.Object)
		g.write("; ")
		g.writef("__zkey%d := ", tc)
		g.genHashmapKeyExpr(idx)
		g.write("; ")
		if idx.HashmapDefaultVal != nil {
			g.needsMapget = true
			g.writef("__zval%d := zenth_mapget(__zhm%d, __zkey%d, ", tc, tc, tc)
			g.genExpr(idx.HashmapDefaultVal)
			g.write("); ")
		} else {
			g.writef("__zval%d := __zhm%d[__zkey%d]; ", tc, tc, tc)
		}
		g.writef("__zval%d", tc)
		for _, f := range fields {
			g.write("." + f)
		}
		switch s.Op {
		case token.Assign:
			g.write(" = ")
		case token.PlusAssign:
			g.write(" += ")
		case token.MinusAssign:
			g.write(" -= ")
		case token.StarAssign:
			g.write(" *= ")
		case token.SlashAssign:
			g.write(" /= ")
		}
		g.genExpr(s.Value)
		g.writef("; __zhm%d[__zkey%d] = __zval%d }\n", tc, tc, tc)
		return
	}
	// For compound ops on hashmap index with default, emit init-if-missing first
	if s.Op != token.Assign {
		if idx, ok := s.Target.(*ast.IndexExpr); ok && idx.HashmapDefaultVal != nil {
			g.writeIndent()
			g.write("if _, ok := ")
			g.genExpr(idx.Object)
			g.write("[")
			g.genHashmapKeyExpr(idx)
			g.write("]; !ok { ")
			g.genExpr(idx.Object)
			g.write("[")
			g.genHashmapKeyExpr(idx)
			g.write("] = ")
			g.genExpr(idx.HashmapDefaultVal)
			g.write(" }\n")
		}
	}
	g.writeIndent()
	// For assignments to hashmap index (both plain and compound), use raw m[key] not mapget
	if idx, ok := s.Target.(*ast.IndexExpr); ok && idx.HashmapDefaultVal != nil {
		g.genRawIndexExpr(idx)
	} else {
		g.genExpr(s.Target)
	}
	switch s.Op {
	case token.Assign:
		g.write(" = ")
	case token.PlusAssign:
		g.write(" += ")
	case token.MinusAssign:
		g.write(" -= ")
	case token.StarAssign:
		g.write(" *= ")
	case token.SlashAssign:
		g.write(" /= ")
	}
	g.genExpr(s.Value)
	g.write("\n")
}

// genHashmapKeyExpr generates the key expression for hashmap indexing,
// handling tuple keys (struct conversion).
func (g *Generator) genHashmapKeyExpr(idx *ast.IndexExpr) {
	if idx.HashmapTupleStruct != "" {
		g.tupleStructs[idx.HashmapTupleStruct] = idx.HashmapTupleFieldTypes
		g.writef("zenth_to_%s(", idx.HashmapTupleStruct)
		g.genExpr(idx.Index)
		g.write(")")
	} else {
		g.genExpr(idx.Index)
	}
}

// genRawIndexExpr generates m[key] without mapget wrapper
func (g *Generator) genRawIndexExpr(idx *ast.IndexExpr) {
	g.genExpr(idx.Object)
	g.write("[")
	g.genHashmapKeyExpr(idx)
	g.write("]")
}

func (g *Generator) genMultiAssignStmt(s *ast.MultiAssignStmt) {
	g.writeIndent()
	for i, target := range s.Targets {
		if i > 0 {
			g.write(", ")
		}
		g.genExpr(target)
	}
	g.write(" = ")
	for i, value := range s.Values {
		if i > 0 {
			g.write(", ")
		}
		g.genExpr(value)
	}
	g.write("\n")
}

func (g *Generator) genReturnStmt(s *ast.ReturnStmt) {
	g.writeIndent()
	g.write("return")
	if s.Value != nil {
		g.write(" ")
		g.genExpr(s.Value)
	}
	g.write("\n")
}

func (g *Generator) genIfStmt(s *ast.IfStmt) {
	g.writeIndent()
	g.write("if ")
	g.genExpr(s.Condition)
	g.write(" {\n")
	g.indent++
	for _, stmt := range s.Body.Stmts {
		g.genNode(stmt)
	}
	g.indent--
	if s.Else != nil {
		switch e := s.Else.(type) {
		case *ast.IfStmt:
			g.writeIndent()
			g.write("} else ")
			// Remove indent since genIfStmt will add its own
			old := g.indent
			g.indent = 0
			g.write("if ")
			g.genExpr(e.Condition)
			g.write(" {\n")
			g.indent = old + 1
			for _, stmt := range e.Body.Stmts {
				g.genNode(stmt)
			}
			g.indent = old
			if e.Else != nil {
				g.genElseChain(e.Else)
			} else {
				g.writeln("}")
			}
		case *ast.Block:
			g.writeln("} else {")
			g.indent++
			for _, stmt := range e.Stmts {
				g.genNode(stmt)
			}
			g.indent--
			g.writeln("}")
		}
	} else {
		g.writeln("}")
	}
}

func (g *Generator) genElseChain(node ast.Node) {
	switch e := node.(type) {
	case *ast.IfStmt:
		g.writeIndent()
		g.write("} else if ")
		g.genExpr(e.Condition)
		g.write(" {\n")
		g.indent++
		for _, stmt := range e.Body.Stmts {
			g.genNode(stmt)
		}
		g.indent--
		if e.Else != nil {
			g.genElseChain(e.Else)
		} else {
			g.writeln("}")
		}
	case *ast.Block:
		g.writeln("} else {")
		g.indent++
		for _, stmt := range e.Stmts {
			g.genNode(stmt)
		}
		g.indent--
		g.writeln("}")
	}
}

func (g *Generator) genForStmt(s *ast.ForStmt) {
	g.writeIndent()
	if s.Init == nil && s.Condition == nil && s.Post == nil {
		// Infinite loop
		g.write("for {\n")
	} else if s.Init == nil && s.Post == nil {
		// While-style
		g.write("for ")
		g.genExpr(s.Condition)
		g.write(" {\n")
	} else {
		// C-style
		g.write("for ")
		if s.Init != nil {
			g.genForClause(s.Init)
		}
		g.write("; ")
		if s.Condition != nil {
			g.genExpr(s.Condition)
		}
		g.write("; ")
		if s.Post != nil {
			g.genForClause(s.Post)
		}
		g.write(" {\n")
	}
	g.indent++
	for _, stmt := range s.Body.Stmts {
		g.genNode(stmt)
	}
	g.indent--
	g.writeln("}")
}

func (g *Generator) genForClause(node ast.Node) {
	switch n := node.(type) {
	case *ast.VarStmt:
		g.write(n.Name + " := ")
		g.genExpr(n.Value)
	case *ast.LetStmt:
		g.write(n.Name + " := ")
		g.genExpr(n.Value)
	case *ast.AssignStmt:
		g.genExpr(n.Target)
		switch n.Op {
		case token.Assign:
			g.write(" = ")
		case token.PlusAssign:
			g.write(" += ")
		}
		g.genExpr(n.Value)
	case *ast.MultiAssignStmt:
		for i, target := range n.Targets {
			if i > 0 {
				g.write(", ")
			}
			g.genExpr(target)
		}
		g.write(" = ")
		for i, value := range n.Values {
			if i > 0 {
				g.write(", ")
			}
			g.genExpr(value)
		}
	case *ast.IncDecStmt:
		g.genExpr(n.Operand)
		if n.Op == token.PlusPlus {
			g.write("++")
		} else {
			g.write("--")
		}
	case *ast.ExprStmt:
		g.genExpr(n.Expr)
	}
}

func (g *Generator) genForInStmt(s *ast.ForInStmt) {
	g.writeIndent()
	// Tuple destructuring: for (a, b) in expr
	if len(s.DestructNames) > 0 {
		tmpVar := fmt.Sprintf("_ztd%d_", g.tempCounter)
		g.tempCounter++
		g.write("for _, ")
		g.write(tmpVar)
		g.write(" := range ")
		g.genExpr(s.Iterable)
		g.write(" {\n")
		g.indent++
		for i, name := range s.DestructNames {
			if name == "_" {
				continue
			}
			g.writeIndent()
			goType := s.DestructGoTypes[i]
			if goType == "interface{}" {
				g.writef("%s := %s[%d]\n", name, tmpVar, i)
			} else {
				g.writef("%s := %s[%d].(%s)\n", name, tmpVar, i, goType)
			}
		}
		// Suppress unused variable errors
		for _, name := range s.DestructNames {
			if name == "_" {
				continue
			}
			g.writeIndent()
			g.writef("_ = %s\n", name)
		}
		for _, stmt := range s.Body.Stmts {
			g.genNode(stmt)
		}
		g.indent--
		g.writeln("}")
		return
	}
	if s.IterStr {
		// Go's range over string yields (index, rune); wrap value in string().
		g.write("for ")
		if s.Value == "_" && (s.Index == "" || s.Index == "_") {
			g.write("range ")
			g.genExpr(s.Iterable)
			g.write(" {\n")
			g.indent++
		} else {
			if s.Index != "" {
				g.write(s.Index)
			} else {
				g.write("_")
			}
			g.write(", _rune := range ")
			g.genExpr(s.Iterable)
			g.write(" {\n")
			g.indent++
			if s.Value != "_" {
				g.writef("%s := string(_rune)\n", s.Value)
			}
		}
	} else if s.IterHashmap {
		// Go's range over map yields (key, value)
		indexIsDiscard := s.Index == "_"
		valueIsDiscard := s.Value == "_"
		// Handle both-discard case first for all key types
		if s.Index != "" && indexIsDiscard && valueIsDiscard {
			g.write("for range ")
			g.genExpr(s.Iterable)
			g.write(" {\n")
			g.indent++
			goto hashmapDone
		}
		g.write("for ")
		if s.IterHashmapTupleStruct != "" {
			// Tuple keys are stored as struct values in Go maps;
			// iterate with a temp name and convert back to []interface{} below.
			g.tupleStructs[s.IterHashmapTupleStruct] = s.IterHashmapTupleFieldTypes
			if s.Index != "" && indexIsDiscard {
				// Key is discarded, just use _, value directly
				g.write("_, ")
				g.write(s.Value)
			} else if s.Index != "" {
				g.write("_tupkey_, ")
				g.write(s.Value)
			} else {
				g.write("_tupkey_")
			}
		} else if s.Index != "" {
			if valueIsDiscard {
				// for k, _ in m => for k := range m
				g.write(s.Index)
			} else {
				// for k, v in m => for k, v := range m
				g.write(s.Index)
				g.write(", ")
				g.write(s.Value)
			}
		} else {
			// for k in m => for k := range m (keys only)
			g.write(s.Value)
		}
		g.write(" := range ")
		g.genExpr(s.Iterable)
		g.write(" {\n")
		g.indent++
		if s.IterHashmapTupleStruct != "" {
			// Convert struct key back to []interface{} for Zenth usage
			keyVar := s.Value
			if s.Index != "" {
				keyVar = s.Index
			}
			if keyVar != "_" {
				g.writeIndent()
				g.writef("%s := zenth_from_%s(_tupkey_)\n", keyVar, s.IterHashmapTupleStruct)
			}
		}
	hashmapDone:
	} else if s.IterSet {
		// Go's range over map[T]struct{} yields (key, _)
		if s.Value == "_" {
			g.write("for range ")
			g.genExpr(s.Iterable)
			g.write(" {\n")
			g.indent++
		} else if s.IterSetTupleStruct != "" {
			// For set(tuple(...)), range yields struct keys; convert back to []interface{}
			g.tupleStructs[s.IterSetTupleStruct] = s.IterSetTupleFieldTypes
			g.write("for _stup_ := range ")
			g.genExpr(s.Iterable)
			g.write(" {\n")
			g.indent++
			g.writeIndent()
			g.writef("%s := zenth_from_%s(_stup_)\n", s.Value, s.IterSetTupleStruct)
		} else {
			g.write("for ")
			g.write(s.Value)
			g.write(" := range ")
			g.genExpr(s.Iterable)
			g.write(" {\n")
			g.indent++
		}
	} else if s.IterRange {
		tc := g.tempCounter
		g.tempCounter++
		rvar := fmt.Sprintf("_zr%d_", tc)
		vvar := fmt.Sprintf("_zrv%d_", tc)
		cvar := fmt.Sprintf("_zrc%d_", tc)
		// writeIndent was already called; write the range temp-var assignment on that line
		g.write(rvar + " := ")
		g.genExpr(s.Iterable)
		g.write("\n")
		if s.Index != "" && s.Index != "_" {
			g.writef("%s := 0\n", cvar)
		}
		g.writeIndent()
		g.write("for ")
		var cond string
		if s.IterRangeInclusive {
			cond = fmt.Sprintf("(%s.Step > 0 && %s <= %s.End) || (%s.Step < 0 && %s >= %s.End)",
				rvar, vvar, rvar, rvar, vvar, rvar)
		} else {
			cond = fmt.Sprintf("(%s.Step > 0 && %s < %s.End) || (%s.Step < 0 && %s > %s.End)",
				rvar, vvar, rvar, rvar, vvar, rvar)
		}
		g.write(fmt.Sprintf("%s := %s.Start; %s; %s += %s.Step {\n", vvar, rvar, cond, vvar, rvar))
		g.indent++
		if s.Value != "_" {
			g.writeIndent()
			g.write(fmt.Sprintf("%s := %s\n", s.Value, vvar))
		}
		if s.Index != "" && s.Index != "_" {
			g.writeIndent()
			g.write(fmt.Sprintf("%s := %s\n", s.Index, cvar))
			g.writeIndent()
			g.write(fmt.Sprintf("%s++\n", cvar))
		}
	} else {
		indexIsDiscard := s.Index == "" || s.Index == "_"
		valueIsDiscard := s.Value == "_"
		g.write("for ")
		if indexIsDiscard && valueIsDiscard {
			// Both discarded: for range expr
			g.write("range ")
			g.genExpr(s.Iterable)
		} else if valueIsDiscard {
			// Only index needed: for i := range expr
			g.write(s.Index)
			g.write(" := range ")
			g.genExpr(s.Iterable)
		} else {
			if s.Index != "" {
				g.write(s.Index)
			} else {
				g.write("_")
			}
			g.write(", ")
			g.write(s.Value)
			g.write(" := range ")
			g.genExpr(s.Iterable)
		}
		g.write(" {\n")
		g.indent++
	}
	for _, stmt := range s.Body.Stmts {
		g.genNode(stmt)
	}
	g.indent--
	g.writeln("}")
}

func (g *Generator) genLoopStmt(s *ast.LoopStmt) {
	v := fmt.Sprintf("_loop%d_", g.loopCounter)
	g.loopCounter++
	g.writeIndent()
	g.writef("for %s := 0; %s < ", v, v)
	g.genExpr(s.Count)
	g.writef("; %s++ {\n", v)
	g.indent++
	for _, stmt := range s.Body.Stmts {
		g.genNode(stmt)
	}
	g.indent--
	g.writeln("}")
}

func (g *Generator) genMatchStmt(s *ast.MatchStmt) {
	g.writeIndent()
	g.write("switch ")
	g.genExpr(s.Subject)
	g.write(" {\n")
	for _, arm := range s.Arms {
		g.writeIndent()
		// Check for wildcard _
		if ident, ok := arm.Pattern.(*ast.IdentExpr); ok && ident.Name == "_" {
			g.write("default:\n")
		} else {
			g.write("case ")
			g.genExpr(arm.Pattern)
			g.write(":\n")
		}
		g.indent++
		switch body := arm.Body.(type) {
		case *ast.Block:
			for _, stmt := range body.Stmts {
				g.genNode(stmt)
			}
		default:
			g.genNode(body)
		}
		g.indent--
	}
	g.writeln("}")
}

func (g *Generator) genIncDecStmt(s *ast.IncDecStmt) {
	// Mutating a field on a value obj stored in a hashmap (e.g. m[k].x++)
	if idx, fields := findHashmapIndexRoot(s.Operand); idx != nil && len(fields) > 0 {
		tc := g.tempCounter
		g.tempCounter++
		g.writeIndent()
		g.write("{ ")
		g.writef("__zhm%d := ", tc)
		g.genExpr(idx.Object)
		g.write("; ")
		g.writef("__zkey%d := ", tc)
		g.genHashmapKeyExpr(idx)
		g.write("; ")
		if idx.HashmapDefaultVal != nil {
			g.needsMapget = true
			g.writef("__zval%d := zenth_mapget(__zhm%d, __zkey%d, ", tc, tc, tc)
			g.genExpr(idx.HashmapDefaultVal)
			g.write("); ")
		} else {
			g.writef("__zval%d := __zhm%d[__zkey%d]; ", tc, tc, tc)
		}
		g.writef("__zval%d", tc)
		for _, f := range fields {
			g.write("." + f)
		}
		if s.Op == token.PlusPlus {
			g.write("++")
		} else {
			g.write("--")
		}
		g.writef("; __zhm%d[__zkey%d] = __zval%d }\n", tc, tc, tc)
		return
	}
	// For ++/-- on hashmap index with default, emit init-if-missing first
	if idx, ok := s.Operand.(*ast.IndexExpr); ok && idx.HashmapDefaultVal != nil {
		g.writeIndent()
		g.write("if _, ok := ")
		g.genExpr(idx.Object)
		g.write("[")
		g.genHashmapKeyExpr(idx)
		g.write("]; !ok { ")
		g.genExpr(idx.Object)
		g.write("[")
		g.genHashmapKeyExpr(idx)
		g.write("] = ")
		g.genExpr(idx.HashmapDefaultVal)
		g.write(" }\n")
	}
	g.writeIndent()
	if idx, ok := s.Operand.(*ast.IndexExpr); ok && idx.HashmapDefaultVal != nil {
		g.genRawIndexExpr(idx)
	} else {
		g.genExpr(s.Operand)
	}
	if s.Op == token.PlusPlus {
		g.write("++")
	} else {
		g.write("--")
	}
	g.write("\n")
}

// ---------- Expression generation ----------

func (g *Generator) genInExpr(n *ast.BinaryExpr) {
	switch n.InKind {
	case "str":
		g.imports["strings"] = ""
		g.write("strings.Contains(")
		g.genExpr(n.Right)
		g.write(", ")
		g.genExpr(n.Left)
		g.write(")")
	case "range":
		g.needsRangeObj = true
		g.write("(")
		g.genExpr(n.Right)
		g.write(").Contains(")
		g.genExpr(n.Left)
		g.write(")")
	case "slice":
		g.needsContains = true
		g.write("zenth_contains(")
		g.genExpr(n.Right)
		g.write(", ")
		g.genExpr(n.Left)
		g.write(")")
	case "slice_deep":
		g.needsContainsDeep = true
		g.imports["reflect"] = ""
		g.write("zenth_contains_deep(")
		g.genExpr(n.Right)
		g.write(", ")
		g.genExpr(n.Left)
		g.write(")")
	case "hashmap":
		if n.InTupleStruct != "" {
			g.tupleStructs[n.InTupleStruct] = n.InTupleFieldTypes
		}
		g.needsHashmapContains = true
		g.write("zenth_hashmap_contains(")
		g.genExpr(n.Right)
		g.write(", ")
		if n.InTupleStruct != "" {
			g.write(fmt.Sprintf("zenth_to_%s(", n.InTupleStruct))
			g.genExpr(n.Left)
			g.write(")")
		} else {
			g.genExpr(n.Left)
		}
		g.write(")")
	case "set":
		if n.InTupleStruct != "" {
			g.tupleStructs[n.InTupleStruct] = n.InTupleFieldTypes
		}
		g.needsSetContains = true
		g.write("zenth_set_contains(")
		g.genExpr(n.Right)
		g.write(", ")
		if n.InTupleStruct != "" {
			g.write(fmt.Sprintf("zenth_to_%s(", n.InTupleStruct))
			g.genExpr(n.Left)
			g.write(")")
		} else {
			g.genExpr(n.Left)
		}
		g.write(")")
	}
}

func (g *Generator) genExpr(node ast.Node) {
	switch n := node.(type) {
	case *ast.BinaryExpr:
		if n.Op == token.In {
			g.genInExpr(n)
			break
		}
		if n.SliceConcat {
			g.write("append(")
			g.genExpr(n.Left)
			g.write(", ")
			g.genExpr(n.Right)
			g.write("...)")
			break
		}
		if n.PromoteLeft != "" {
			g.write(n.PromoteLeft + "(")
			g.genExpr(n.Left)
			g.write(")")
		} else {
			g.genExpr(n.Left)
		}
		g.write(" " + goOp(n.Op) + " ")
		if n.PromoteRight != "" {
			g.write(n.PromoteRight + "(")
			g.genExpr(n.Right)
			g.write(")")
		} else {
			g.genExpr(n.Right)
		}
	case *ast.UnaryExpr:
		g.write(goOp(n.Op))
		g.genExpr(n.Operand)
	case *ast.CallExpr:
		g.genCallExpr(n)
	case *ast.IndexExpr:
		if n.StrIndex {
			g.needsStrIndex = true
			g.write("zenth_str_index(")
			g.genExpr(n.Object)
			g.write(", ")
			g.genExpr(n.Index)
			g.write(")")
		} else if n.HashmapDefaultVal != nil {
			g.needsMapget = true
			g.write("zenth_mapget(")
			g.genExpr(n.Object)
			g.write(", ")
			g.genHashmapKeyExpr(n)
			g.write(", ")
			g.genExpr(n.HashmapDefaultVal)
			g.write(")")
		} else {
			g.genRawIndexExpr(n)
		}
	case *ast.SliceExpr:
		if n.StrSlice {
			g.needsStrSlice = true
			g.write("zenth_str_slice(")
			g.genExpr(n.Object)
			g.write(", ")
			if n.Low != nil {
				g.genExpr(n.Low)
			} else {
				g.write("0")
			}
			g.write(", ")
			if n.High != nil {
				g.genExpr(n.High)
			} else {
				g.write("-1")
			}
			g.write(")")
		} else {
			g.genExpr(n.Object)
			g.write("[")
			if n.Low != nil {
				g.genExpr(n.Low)
			}
			g.write(":")
			if n.High != nil {
				g.genExpr(n.High)
			}
			g.write("]")
		}
	case *ast.FieldExpr:
		if n.TupleAccess {
			g.write("(")
			g.genExpr(n.Object)
			g.write("[")
			g.write(fmt.Sprintf("%d", n.TupleIndex))
			g.write("]")
			if n.TupleElemGoType != "" && n.TupleElemGoType != "interface{}" {
				g.write(".(")
				g.write(n.TupleElemGoType)
				g.write(")")
			}
			g.write(")")
		} else if ident, ok := n.Object.(*ast.IdentExpr); ok && g.enums[ident.Name] != nil {
			g.write(ident.Name + "_" + n.Field)
		} else {
			if ident, ok := n.Object.(*ast.IdentExpr); ok && ident.Name == "self" && g.inPtrReceiver {
				g.write("self")
			} else {
				g.genExpr(n.Object)
			}
			g.write(".")
			g.write(goFieldName(n.Field, n.Object))
		}
	case *ast.IdentExpr:
		switch n.Name {
		case "INT_MAX":
			g.imports["math"] = ""
			g.write("math.MaxInt64")
		case "INT_MIN":
			g.imports["math"] = ""
			g.write("math.MinInt64")
		case "self":
			if g.inPtrReceiver {
				g.write("(*self)")
			} else {
				g.write("self")
			}
		default:
			g.write(n.Name)
		}
	case *ast.IntLitExpr:
		g.write(fmt.Sprintf("%d", n.Value))
	case *ast.FloatLitExpr:
		s := fmt.Sprintf("%g", n.Value)
		if !strings.Contains(s, ".") && !strings.Contains(s, "e") {
			s += ".0"
		}
		g.write(s)
	case *ast.StringLitExpr:
		g.write(fmt.Sprintf("%q", n.Value))
	case *ast.BoolLitExpr:
		if n.Value {
			g.write("true")
		} else {
			g.write("false")
		}
	case *ast.NilExpr:
		g.write("nil")
	case *ast.ArrayLitExpr:
		g.genArrayLit(n)
	case *ast.HashmapLitExpr:
		g.genHashmapLit(n)
	case *ast.TupleLitExpr:
		g.write("[]interface{}{")
		for i, elem := range n.Elements {
			if i > 0 {
				g.write(", ")
			}
			g.genExpr(elem)
		}
		g.write("}")
	case *ast.GroupedExpr:
		g.write("(")
		g.genExpr(n.Expr)
		g.write(")")
	case *ast.NamedArgExpr:
		g.genExpr(n.Value)
	case *ast.IfExpr:
		g.genIfExpr(n)
	case *ast.MatchExpr:
		g.genMatchExpr(n)
	case *ast.ClosureExpr:
		g.genClosureExpr(n)
	case *ast.InterpStringExpr:
		g.genInterpString(n)
	default:
		g.write(fmt.Sprintf("/* unhandled expr: %T */", node))
	}
}

func (g *Generator) genCallExpr(c *ast.CallExpr) {
	// Args.flag() — same codegen as old Flag()
	if c.FlagName != "" {
		g.genFlagCall(c)
		return
	}
	// HTTP module, Client, and Response calls
	if c.HttpCall != "" {
		g.genHttpModuleCall(c)
		return
	}
	if c.HttpClientCall != "" {
		g.genHttpClientCall(c)
		return
	}
	if c.HttpRespMethod != "" {
		g.genHttpRespMethod(c)
		return
	}
	if c.JsonMethod {
		g.genJsonMethod(c)
		return
	}

	// Args.args() — remaining positional arguments
	if c.ArgsCall {
		g.imports["flag"] = ""
		g.needsFlag = true
		g.write("flag.Args()")
		return
	}

	// Date.today() / Date.from() static calls
	if c.DateCall != "" {
		g.imports["time"] = ""
		switch c.DateCall {
		case "today":
			g.write("func() time.Time { y, m, d := time.Now().Date(); return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }()")
			return
		case "from":
			g.needsDateFrom = true
			g.imports["strings"] = ""
			g.write("zenth_date_from(")
			g.genExpr(c.Args[0])
			if len(c.Args) == 2 {
				g.write(", ")
				g.genExpr(c.Args[1])
			} else {
				g.write(`, "%Y-%m-%d"`)
			}
			g.write(")")
			return
		}
	}

	// Date method calls: d.format(), d.add(), d.sub()
	if c.DateMethod != "" {
		g.imports["time"] = ""
		field := c.Callee.(*ast.FieldExpr)
		switch c.DateMethod {
		case "format":
			g.needsDateFormat = true
			g.imports["strings"] = ""
			g.write("zenth_date_format(")
			g.genExpr(field.Object)
			g.write(", ")
			g.genExpr(c.Args[0])
			g.write(")")
			return
		case "add":
			g.needsDateAdd = true
			g.write("zenth_date_add(")
			g.genExpr(field.Object)
			g.write(", int(")
			g.genExpr(c.Args[0])
			g.write(")")
			if len(c.Args) == 2 {
				g.write(", ")
				g.genExpr(c.Args[1])
			} else {
				g.write(`, "days"`)
			}
			g.write(")")
			return
		case "sub":
			g.needsDateSub = true
			g.write("zenth_date_sub(")
			g.genExpr(field.Object)
			g.write(", int(")
			g.genExpr(c.Args[0])
			g.write(")")
			if len(c.Args) == 2 {
				g.write(", ")
				g.genExpr(c.Args[1])
			} else {
				g.write(`, "days"`)
			}
			g.write(")")
			return
		}
	}

	// Translate built-in functions
	if ident, ok := c.Callee.(*ast.IdentExpr); ok {
		switch ident.Name {
		case "Print":
			g.needsFmt = true
			if len(c.Args) == 2 {
				g.write("if ")
				g.genExpr(c.Args[1])
				g.write(" { fmt.Print(")
				g.genExpr(c.Args[0])
				g.write(") }")
			} else {
				g.write("fmt.Print(")
				g.genArgList(c.Args)
				g.write(")")
			}
			return
		case "Println":
			g.needsFmt = true
			if len(c.Args) == 2 {
				g.write("if ")
				g.genExpr(c.Args[1])
				g.write(" { fmt.Println(")
				g.genExpr(c.Args[0])
				g.write(") }")
			} else {
				g.write("fmt.Println(")
				g.genArgList(c.Args)
				g.write(")")
			}
			return
		case "Exit":
			g.imports["os"] = ""
			if len(c.Args) == 0 {
				g.write("os.Exit(0)")
			} else {
				g.write("os.Exit(")
				g.genArgList(c.Args)
				g.write(")")
			}
			return
		case "Assert":
			g.needsAssert = true
			pos := c.Pos()
			g.write("zenth_assert(")
			g.genExpr(c.Args[0])
			g.write(fmt.Sprintf(", %q, %d, ", pos.File, pos.Line))
			if len(c.Args) == 2 {
				g.genExpr(c.Args[1])
			} else {
				g.write(`""`)
			}
			g.write(")")
			return
		case "AssertEq":
			g.needsAssertEq = true
			pos := c.Pos()
			g.write("zenth_assert_eq(")
			g.genExpr(c.Args[0])
			g.write(", ")
			g.genExpr(c.Args[1])
			g.write(fmt.Sprintf(", %q, %d, ", pos.File, pos.Line))
			if len(c.Args) == 3 {
				g.genExpr(c.Args[2])
			} else {
				g.write(`""`)
			}
			g.write(")")
			return
		case "Zip":
			if c.ZipCall {
				tc := g.tempCounter
				g.tempCounter++
				n := len(c.Args)
				// Generate: func() [][]interface{} {
				//   _n_ := min(len(a0), len(a1), ...)
				//   _r_ := make([][]interface{}, _n_)
				//   for _i_ := 0; _i_ < _n_; _i_++ { _r_[_i_] = []interface{}{a0[_i_], a1[_i_], ...} }
				//   return _r_
				// }()
				g.write("func() [][]interface{} { ")
				// Assign each arg to a temp to avoid re-evaluating
				for i, arg := range c.Args {
					g.writef("_za%d_%d_ := ", tc, i)
					g.genExpr(arg)
					g.write("; ")
				}
				g.writef("_zn%d_ := len(_za%d_0_)", tc, tc)
				for i := 1; i < n; i++ {
					g.writef("; if len(_za%d_%d_) < _zn%d_ { _zn%d_ = len(_za%d_%d_) }", tc, i, tc, tc, tc, i)
				}
				g.writef("; _zr%d_ := make([][]interface{}, _zn%d_); ", tc, tc)
				g.writef("for _zi%d_ := 0; _zi%d_ < _zn%d_; _zi%d_++ { ", tc, tc, tc, tc)
				g.writef("_zr%d_[_zi%d_] = []interface{}{", tc, tc)
				for i := range c.Args {
					if i > 0 {
						g.write(", ")
					}
					g.writef("_za%d_%d_[_zi%d_]", tc, i, tc)
				}
				g.writef("} }; return _zr%d_ }()", tc)
				return
			}
		case "Len":
			if c.LenArgIsRange {
				g.write("(")
				g.genArgList(c.Args)
				g.write(").Len()")
			} else {
				g.write("len(")
				g.genArgList(c.Args)
				g.write(")")
			}
			return
		case "Str":
			if c.SliceConvFunc == "Str" {
				g.needsSliceToStr = true
				g.write("zenth_slice_to_str(")
			} else {
				g.needsFmt = true
				g.write("fmt.Sprint(")
			}
			g.genArgList(c.Args)
			g.write(")")
			return
		case "Range":
			g.needsRangeObj = true
			g.write("ZenthRange{Start: ")
			if len(c.Args) == 1 {
				g.write("0, End: ")
				g.genExpr(c.Args[0])
				g.write(", Step: 1")
			} else {
				g.genExpr(c.Args[0])
				g.write(", End: ")
				g.genExpr(c.Args[1])
				g.write(", Step: ")
				if len(c.Args) == 3 {
					g.genExpr(c.Args[2])
				} else {
					g.write("1")
				}
			}
			g.write(", Inclusive: false}")
			return
		case "Rangei":
			g.needsRangeObj = true
			g.write("ZenthRange{Start: ")
			g.genExpr(c.Args[0])
			g.write(", End: ")
			g.genExpr(c.Args[1])
			g.write(", Step: ")
			if len(c.Args) == 3 {
				g.genExpr(c.Args[2])
			} else {
				g.write("1")
			}
			g.write(", Inclusive: true}")
			return
		case "File":
			g.needsFile = true
			g.write("zenth_file(")
			g.genArgList(c.Args)
			g.write(")")
			return
		case "Int":
			if c.IntBaseCall {
				g.needsIntBase = true
				g.write("zenth_int_base(")
				g.genArgList(c.Args)
				g.write(")")
			} else if c.SliceConvFunc == "Int" {
				g.needsSliceToInt = true
				g.write("zenth_slice_to_int(")
				g.genArgList(c.Args)
				g.write(")")
			} else {
				g.needsIntConv = true
				g.write("zenth_int(")
				g.genArgList(c.Args)
				g.write(")")
			}
			return
		case "Float":
			if c.SliceConvFunc == "Float" {
				g.needsSliceToF64 = true
				g.write("zenth_slice_to_f64(")
			} else {
				g.needsF64Conv = true
				g.write("zenth_f64(")
			}
			g.genArgList(c.Args)
			g.write(")")
			return
		case "Abs":
			switch c.NumericMethod {
			case "abs_int":
				g.needsAbsInt = true
				g.write("zenth_abs_int(")
				g.genArgList(c.Args)
				g.write(")")
			case "abs_f64":
				g.imports["math"] = ""
				g.write("math.Abs(")
				g.genArgList(c.Args)
				g.write(")")
			default:
				g.write("/* invalid abs() */")
			}
			return
		case "Min":
			switch c.NumericMethod {
			case "min_int":
				g.needsMinInt = true
				g.write("zenth_min_int(")
				g.genArgList(c.Args)
				g.write(")")
			case "min_int_variadic":
				g.needsMinIntVariadic = true
				g.write("zenth_min_int_variadic(")
				g.genArgList(c.Args)
				g.write(")")
			case "min_f64":
				g.imports["math"] = ""
				g.write("math.Min(")
				g.genArgList(c.Args)
				g.write(")")
			case "min_f64_variadic":
				g.needsMinF64Variadic = true
				g.write("zenth_min_f64_variadic(")
				g.genArgList(c.Args)
				g.write(")")
			default:
				g.write("/* invalid min() */")
			}
			return
		case "Max":
			switch c.NumericMethod {
			case "max_int":
				g.needsMaxInt = true
				g.write("zenth_max_int(")
				g.genArgList(c.Args)
				g.write(")")
			case "max_int_variadic":
				g.needsMaxIntVariadic = true
				g.write("zenth_max_int_variadic(")
				g.genArgList(c.Args)
				g.write(")")
			case "max_f64":
				g.imports["math"] = ""
				g.write("math.Max(")
				g.genArgList(c.Args)
				g.write(")")
			case "max_f64_variadic":
				g.needsMaxF64Variadic = true
				g.write("zenth_max_f64_variadic(")
				g.genArgList(c.Args)
				g.write(")")
			default:
				g.write("/* invalid max() */")
			}
			return
		case "Clamp":
			switch c.NumericMethod {
			case "clamp_int":
				g.needsClampInt = true
				g.write("zenth_clamp_int(")
				g.genArgList(c.Args)
				g.write(")")
			case "clamp_f64":
				g.imports["math"] = ""
				g.needsClampF64 = true
				g.write("zenth_clamp_f64(")
				g.genArgList(c.Args)
				g.write(")")
			default:
				g.write("/* invalid clamp() */")
			}
			return
		case "Round":
			g.imports["math"] = ""
			g.write("math.Round(float64(")
			g.genExpr(c.Args[0])
			g.write("))")
			return
		case "Floor":
			g.imports["math"] = ""
			g.write("math.Floor(float64(")
			g.genExpr(c.Args[0])
			g.write("))")
			return
		case "Ceil":
			g.imports["math"] = ""
			g.write("math.Ceil(float64(")
			g.genExpr(c.Args[0])
			g.write("))")
			return
		case "Pow":
			g.imports["math"] = ""
			g.write("math.Pow(float64(")
			g.genExpr(c.Args[0])
			g.write("), float64(")
			g.genExpr(c.Args[1])
			g.write("))")
			return
		case "Sqrt":
			g.imports["math"] = ""
			g.write("math.Sqrt(float64(")
			g.genExpr(c.Args[0])
			g.write("))")
			return
		case "Sin", "Cos", "Tan", "Asin", "Acos", "Atan",
			"Sinh", "Cosh", "Tanh", "Asinh", "Acosh", "Atanh",
			"Log", "Log2", "Log10", "Log1p",
			"Exp", "Exp2", "Expm1",
			"Cbrt", "Trunc",
			"Erf", "Erfc", "Gamma":
			g.imports["math"] = ""
			g.write("math.")
			g.write(ident.Name)
			g.write("(float64(")
			g.genExpr(c.Args[0])
			g.write("))")
			return
		case "Lgamma":
			g.imports["math"] = ""
			g.needsLgamma = true
			g.write("zenth_lgamma(float64(")
			g.genExpr(c.Args[0])
			g.write("))")
			return
		case "IsNaN", "Signbit":
			g.imports["math"] = ""
			g.write("math.")
			g.write(ident.Name)
			g.write("(")
			g.genExpr(c.Args[0])
			g.write(")")
			return
		case "Atan2", "Hypot", "Mod", "Dim", "Remainder", "Copysign":
			g.imports["math"] = ""
			g.write("math.")
			g.write(ident.Name)
			g.write("(float64(")
			g.genExpr(c.Args[0])
			g.write("), float64(")
			g.genExpr(c.Args[1])
			g.write("))")
			return
		case "NaN":
			g.imports["math"] = ""
			g.write("math.NaN()")
			return
		case "Inf":
			g.imports["math"] = ""
			g.write("math.Inf(int(")
			g.genExpr(c.Args[0])
			g.write("))")
			return
		case "IsInf":
			g.imports["math"] = ""
			g.write("math.IsInf(")
			g.genExpr(c.Args[0])
			g.write(", int(")
			g.genExpr(c.Args[1])
			g.write("))")
			return
		case "Pow10":
			g.imports["math"] = ""
			g.write("math.Pow10(int(")
			g.genExpr(c.Args[0])
			g.write("))")
			return
		case "Hashmap":
			if c.HashmapCtor {
				g.genHashmapCtor(c)
			} else {
				g.write("/* invalid hashmap() */")
			}
			return
		case "Set":
			if c.SetCtor {
				g.genSetCtor(c)
			} else {
				g.write("/* invalid set() */")
			}
			return
		case "Env":
			g.imports["os"] = ""
			if len(c.Args) == 2 {
				// Env("NAME", "default") — use default if empty
				g.needsEnvDefault = true
				g.write("zenth_env_default(")
				g.genExpr(c.Args[0])
				g.write(", ")
				g.genExpr(c.Args[1])
				g.write(")")
			} else {
				g.write("os.Getenv(")
				g.genArgList(c.Args)
				g.write(")")
			}
			return
		case "Input":
			g.needsInput = true
			g.imports["os"] = ""
			g.imports["fmt"] = ""
			g.imports["golang.org/x/term"] = ""
			g.write("zenth_input(")
			g.genArgList(c.Args)
			g.write(")")
			return
		case "Ord":
			g.write("int([]rune(")
			g.genExpr(c.Args[0])
			g.write(")[0])")
			return
		case "Chr":
			g.write("string(rune(")
			g.genExpr(c.Args[0])
			g.write("))")
			return
		}
	}

	// Handle type alias constructors (e.g. Grid(), Visited(), Scores(), Coord(1, 2), Pt(x=1, y=2))
	if c.HashmapCtor {
		g.genHashmapCtor(c)
		return
	}
	if c.SetCtor {
		g.genSetCtor(c)
		return
	}
	if c.ArrayCtor {
		g.write(c.ArrayGoType + "{}")
		return
	}
	if c.TupleCtor {
		g.write("[]interface{}{")
		for i, arg := range c.TupleCtorArgs {
			if i > 0 {
				g.write(", ")
			}
			g.genExpr(arg)
		}
		g.write("}")
		return
	}
	if c.ResolvedObj != "" {
		if c.LocalObjModule != "" {
			g.write(c.LocalObjModule + "." + exportName(c.ResolvedObj) + "{")
			first := true
			for _, arg := range c.Args {
				if named, ok := arg.(*ast.NamedArgExpr); ok {
					if !first {
						g.write(", ")
					}
					g.write(exportName(named.Name) + ": ")
					g.genExpr(named.Value)
					first = false
				}
			}
			g.write("}")
			return
		}
		if decl, ok := g.objs[c.ResolvedObj]; ok {
			g.genObjConstructor(decl, c.Args)
			return
		}
	}

	// Handle obj constructor calls
	if ident, ok := c.Callee.(*ast.IdentExpr); ok {
		if decl, ok := g.objs[ident.Name]; ok {
			g.genObjConstructor(decl, c.Args)
			return
		}
	}

	// Handle built-in hashmap methods
	if c.HashmapMethod != "" {
		if field, ok := c.Callee.(*ast.FieldExpr); ok {
			// Register tuple struct if needed
			if c.HashmapTupleStruct != "" {
				g.tupleStructs[c.HashmapTupleStruct] = c.HashmapTupleFieldTypes
			}
			switch c.HashmapMethod {
			case "keys":
				if c.HashmapTupleStruct != "" {
					// For tuple-keyed hashmaps, convert struct keys back to tuples
					tc := g.tempCounter
					g.tempCounter++
					g.writef("func() [][]interface{} { var _r%d_ [][]interface{}; for _k%d_ := range ", tc, tc)
					g.genExpr(field.Object)
					g.writef(" { _r%d_ = append(_r%d_, zenth_from_%s(_k%d_)) }; return _r%d_ }()", tc, tc, c.HashmapTupleStruct, tc, tc)
				} else {
					g.needsHashmapKeys = true
					g.write("zenth_hashmap_keys(")
					g.genExpr(field.Object)
					g.write(")")
				}
				return
			case "values":
				g.needsHashmapValues = true
				g.write("zenth_hashmap_values(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "contains":
				g.needsHashmapContains = true
				g.write("zenth_hashmap_contains(")
				g.genExpr(field.Object)
				g.write(", ")
				if c.HashmapTupleStruct != "" {
					g.write(fmt.Sprintf("zenth_to_%s(", c.HashmapTupleStruct))
					g.genExpr(c.Args[0])
					g.write(")")
				} else {
					g.genExpr(c.Args[0])
				}
				g.write(")")
				return
			case "delete":
				g.write("delete(")
				g.genExpr(field.Object)
				g.write(", ")
				if c.HashmapTupleStruct != "" {
					g.writef("zenth_to_%s(", c.HashmapTupleStruct)
					g.genExpr(c.Args[0])
					g.write(")")
				} else {
					g.genExpr(c.Args[0])
				}
				g.write(")")
				return
			case "length":
				g.write("len(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "is_empty":
				g.write("(len(")
				g.genExpr(field.Object)
				g.write(") == 0)")
				return
			case "sorted_keys":
				desc := sortedDescArg(c.Args, true)
				g.imports["sort"] = ""
				if c.HashmapTupleStruct != "" {
					g.needsHashmapSortedKeys = true
					g.needsFmt = true
					tc := g.tempCounter
					g.tempCounter++
					g.write(fmt.Sprintf("func() [][]interface{} { var _r%d_ [][]interface{}; for _, _k%d_ := range zenth_hashmap_sorted_keys(", tc, tc))
					g.genExpr(field.Object)
					g.write(fmt.Sprintf(", %t) { _r%d_ = append(_r%d_, zenth_from_%s(_k%d_)) }; return _r%d_ }()", desc, tc, tc, c.HashmapTupleStruct, tc, tc))
				} else if c.HashmapKeyOrdered {
					g.needsHashmapSortedKeysOrdered = true
					g.write("zenth_hashmap_sorted_keys_ordered(")
					g.genExpr(field.Object)
					if desc {
						g.write(", true)")
					} else {
						g.write(", false)")
					}
				} else {
					g.needsHashmapSortedKeys = true
					g.needsFmt = true
					g.write("zenth_hashmap_sorted_keys(")
					g.genExpr(field.Object)
					if desc {
						g.write(", true)")
					} else {
						g.write(", false)")
					}
				}
				return
			}
		}
	}

	// Handle built-in set methods
	if c.SetMethod != "" {
		if field, ok := c.Callee.(*ast.FieldExpr); ok {
			// Register tuple struct if needed
			if c.SetTupleStruct != "" {
				g.tupleStructs[c.SetTupleStruct] = c.SetTupleFieldTypes
			}
			switch c.SetMethod {
			case "add":
				g.needsSetAdd = true
				g.write("zenth_set_add(")
				g.genExpr(field.Object)
				g.write(", ")
				if c.SetTupleStruct != "" {
					g.write(fmt.Sprintf("zenth_to_%s(", c.SetTupleStruct))
					g.genExpr(c.Args[0])
					g.write(")")
				} else {
					g.genExpr(c.Args[0])
				}
				g.write(")")
				return
			case "contains":
				g.needsSetContains = true
				g.write("zenth_set_contains(")
				g.genExpr(field.Object)
				g.write(", ")
				if c.SetTupleStruct != "" {
					g.write(fmt.Sprintf("zenth_to_%s(", c.SetTupleStruct))
					g.genExpr(c.Args[0])
					g.write(")")
				} else {
					g.genExpr(c.Args[0])
				}
				g.write(")")
				return
			case "remove":
				g.write("delete(")
				g.genExpr(field.Object)
				g.write(", ")
				if c.SetTupleStruct != "" {
					g.writef("zenth_to_%s(", c.SetTupleStruct)
					g.genExpr(c.Args[0])
					g.write(")")
				} else {
					g.genExpr(c.Args[0])
				}
				g.write(")")
				return
			case "length":
				g.write("len(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "counts":
				g.needsSetCounts = true
				g.write("zenth_set_counts(")
				g.genExpr(field.Object)
				g.write(")")
				return
			}
		}
	}

	// Handle built-in range methods
	if c.RangeMethod {
		if field, ok := c.Callee.(*ast.FieldExpr); ok {
			switch field.Field {
			case "contains":
				g.needsRangeObj = true
				g.write("(")
				g.genExpr(field.Object)
				g.write(").Contains(")
				if len(c.Args) == 1 {
					g.genExpr(c.Args[0])
				}
				g.write(")")
				return
			case "any":
				g.needsRangeObj = true
				g.needsRangeAny = true
				g.write("(")
				g.genExpr(field.Object)
				g.write(").Any(")
				if len(c.Args) == 1 {
					g.genExpr(c.Args[0])
				}
				g.write(")")
				return
			case "all":
				g.needsRangeObj = true
				g.needsRangeAll = true
				g.write("(")
				g.genExpr(field.Object)
				g.write(").All(")
				if len(c.Args) == 1 {
					g.genExpr(c.Args[0])
				}
				g.write(")")
				return
			case "find":
				g.needsRangeObj = true
				g.needsRangeFind = true
				g.write("(")
				g.genExpr(field.Object)
				g.write(").Find(")
				if len(c.Args) == 1 {
					g.genExpr(c.Args[0])
				}
				g.write(")")
				return
			}
		}
	}

	// Handle built-in slice methods
	if c.SliceMethod {
		if field, ok := c.Callee.(*ast.FieldExpr); ok {
			switch field.Field {
			case "pop":
				g.needsPop = true
				if len(c.Args) == 0 {
					g.write("zenth_pop(&")
					g.genExpr(field.Object)
					g.write(")")
				} else {
					g.write("zenth_pop_at(&")
					g.genExpr(field.Object)
					g.write(", ")
					g.genExpr(c.Args[0])
					g.write(")")
				}
				return
			case "add":
				g.needsAdd = true
				if idx, ok := field.Object.(*ast.IndexExpr); ok && idx.HashmapIndex {
					tc := g.tempCounter
					g.tempCounter++
					g.write("func() { ")
					g.writef("__zhm%d := ", tc)
					g.genExpr(idx.Object)
					g.write("; ")
					g.writef("__zkey%d := ", tc)
					g.genHashmapKeyExpr(idx)
					g.write("; ")
					g.writef("__zval%d := __zhm%d[__zkey%d]; ", tc, tc, tc)
					g.writef("zenth_add(&__zval%d, ", tc)
					g.genExpr(c.Args[0])
					g.writef("); __zhm%d[__zkey%d] = __zval%d }()", tc, tc, tc)
				} else {
					g.write("zenth_add(&")
					g.genExpr(field.Object)
					g.write(", ")
					g.genExpr(c.Args[0])
					g.write(")")
				}
				return
			case "push":
				g.needsPush = true
				if idx, ok := field.Object.(*ast.IndexExpr); ok && idx.HashmapIndex {
					tc := g.tempCounter
					g.tempCounter++
					g.write("func() { ")
					g.writef("__zhm%d := ", tc)
					g.genExpr(idx.Object)
					g.write("; ")
					g.writef("__zkey%d := ", tc)
					g.genHashmapKeyExpr(idx)
					g.write("; ")
					g.writef("__zval%d := __zhm%d[__zkey%d]; ", tc, tc, tc)
					g.writef("zenth_push(&__zval%d, ", tc)
					g.genExpr(c.Args[0])
					g.writef("); __zhm%d[__zkey%d] = __zval%d }()", tc, tc, tc)
				} else {
					g.write("zenth_push(&")
					g.genExpr(field.Object)
					g.write(", ")
					g.genExpr(c.Args[0])
					g.write(")")
				}
				return
			case "length":
				g.write("len(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "is_empty":
				g.write("(len(")
				g.genExpr(field.Object)
				g.write(") == 0)")
				return
			case "last":
				g.needsLast = true
				g.write("zenth_last(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "get":
				g.needsGet = true
				g.write("zenth_get(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(", ")
				g.genExpr(c.Args[1])
				g.write(")")
				return
			case "contains":
				// Slice .contains(elem)
				if c.SliceContainsDeep {
					g.needsContainsDeep = true
					g.imports["reflect"] = ""
					g.write("zenth_contains_deep(")
				} else {
					g.needsContains = true
					g.write("zenth_contains(")
				}
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "exists":
				// File .exists()
				g.needsFile = true
				g.write("zenth_file_exists(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "read":
				g.needsFile = true
				g.write("zenth_file_read(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "lines":
				g.needsFile = true
				g.write("zenth_file_lines(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "name":
				g.needsFile = true
				g.write("zenth_file_name(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "ext":
				g.needsFile = true
				g.write("zenth_file_ext(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "sections":
				g.needsFile = true
				g.write("zenth_file_sections(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "write":
				g.needsFile = true
				g.write("zenth_file_write(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "append":
				g.needsFile = true
				g.write("zenth_file_append(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "enumerate":
				g.needsEnumerate = true
				g.write("zenth_enumerate(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "map":
				g.needsMap = true
				g.write("zenth_map(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "filter":
				g.needsFilter = true
				g.write("zenth_filter(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "any":
				g.needsAny = true
				g.write("zenth_any(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "all":
				g.needsAll = true
				g.write("zenth_all(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "find":
				g.needsFind = true
				g.write("zenth_find(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "to_int":
				if c.SliceConvTarget == "" {
					if len(c.Args) == 1 {
						// Scalar with base: str.to_int(16)
						g.needsIntBase = true
						g.write("zenth_int_base(")
						g.genExpr(field.Object)
						g.write(", ")
						g.genExpr(c.Args[0])
						g.write(")")
					} else {
						// Scalar: str.to_int()
						g.needsIntConv = true
						g.write("zenth_int(")
						g.genExpr(field.Object)
						g.write(")")
					}
				} else {
					// Slice: []str.to_int()
					g.needsSliceToInt = true
					g.write("zenth_slice_to_int(")
					g.genExpr(field.Object)
					g.write(")")
				}
				return
			case "to_float":
				if c.SliceConvTarget == "" {
					// Scalar: str.to_float()
					g.needsF64Conv = true
					g.write("zenth_f64(")
				} else {
					// Slice: []str.to_float()
					g.needsSliceToF64 = true
					g.write("zenth_slice_to_f64(")
				}
				g.genExpr(field.Object)
				g.write(")")
				return
			case "to_str":
				g.needsSliceToStr = true
				g.write("zenth_slice_to_str(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "max":
				g.needsSliceMax = true
				g.write("zenth_slice_max(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "min":
				g.needsSliceMin = true
				g.write("zenth_slice_min(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "sum":
				g.needsSliceSum = true
				g.write("zenth_slice_sum(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "total":
				g.needsSliceTotal = true
				g.write("zenth_slice_total(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "mean":
				g.needsSliceMean = true
				g.write("zenth_slice_mean(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "median":
				g.needsSliceMedian = true
				g.imports["sort"] = ""
				g.write("zenth_slice_median(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "stdev":
				g.needsSliceStdev = true
				g.imports["math"] = ""
				g.write("zenth_slice_stdev(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "sorted":
				g.needsSliceSorted = true
				g.imports["sort"] = ""
				desc := sortedDescArg(c.Args, false)
				g.write("zenth_slice_sorted(")
				g.genExpr(field.Object)
				if desc {
					g.write(", true)")
				} else {
					g.write(", false)")
				}
				return
			case "reduce":
				g.needsSliceReduce = true
				g.write("zenth_slice_reduce(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(", ")
				if len(c.Args) == 2 {
					g.write("true, ")
					g.genExpr(c.Args[1])
				} else {
					// No initial value — pass zero value with hasInit=false
					g.write("false, *new(")
					// Determine the Go element type from the closure return type
					if closure, ok := c.Args[0].(*ast.ClosureExpr); ok && closure.GoReturn != "" {
						g.write(closure.GoReturn)
					} else if c.ReduceReturnGoType != "" {
						g.write(c.ReduceReturnGoType)
					} else {
						g.write("int") // fallback
					}
					g.write(")")
				}
				g.write(")")
				return
			case "insert":
				g.needsInsert = true
				if idx, ok := field.Object.(*ast.IndexExpr); ok && idx.HashmapIndex {
					tc := g.tempCounter
					g.tempCounter++
					g.write("func() { ")
					g.writef("__zhm%d := ", tc)
					g.genExpr(idx.Object)
					g.write("; ")
					g.writef("__zkey%d := ", tc)
					g.genHashmapKeyExpr(idx)
					g.write("; ")
					g.writef("__zval%d := __zhm%d[__zkey%d]; ", tc, tc, tc)
					g.writef("zenth_insert(&__zval%d, ", tc)
					g.genExpr(c.Args[0])
					g.write(", ")
					g.genExpr(c.Args[1])
					g.writef("); __zhm%d[__zkey%d] = __zval%d }()", tc, tc, tc)
				} else {
					g.write("zenth_insert(&")
					g.genExpr(field.Object)
					g.write(", ")
					g.genExpr(c.Args[0])
					g.write(", ")
					g.genExpr(c.Args[1])
					g.write(")")
				}
				return
			case "remove":
				g.needsRemove = true
				if idx, ok := field.Object.(*ast.IndexExpr); ok && idx.HashmapIndex {
					tc := g.tempCounter
					g.tempCounter++
					g.write("func() { ")
					g.writef("__zhm%d := ", tc)
					g.genExpr(idx.Object)
					g.write("; ")
					g.writef("__zkey%d := ", tc)
					g.genHashmapKeyExpr(idx)
					g.write("; ")
					g.writef("__zval%d := __zhm%d[__zkey%d]; ", tc, tc, tc)
					g.writef("zenth_remove(&__zval%d, ", tc)
					g.genExpr(c.Args[0])
					g.writef("); __zhm%d[__zkey%d] = __zval%d }()", tc, tc, tc)
				} else {
					g.write("zenth_remove(&")
					g.genExpr(field.Object)
					g.write(", ")
					g.genExpr(c.Args[0])
					g.write(")")
				}
				return
			case "repeat":
				g.needsRepeat = true
				g.write("zenth_repeat(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "extend":
				g.needsExtend = true
				if idx, ok := field.Object.(*ast.IndexExpr); ok && idx.HashmapIndex {
					tc := g.tempCounter
					g.tempCounter++
					g.write("func() { ")
					g.writef("__zhm%d := ", tc)
					g.genExpr(idx.Object)
					g.write("; ")
					g.writef("__zkey%d := ", tc)
					g.genHashmapKeyExpr(idx)
					g.write("; ")
					g.writef("__zval%d := __zhm%d[__zkey%d]; ", tc, tc, tc)
					g.writef("zenth_extend(&__zval%d, ", tc)
					g.genExpr(c.Args[0])
					g.writef("); __zhm%d[__zkey%d] = __zval%d }()", tc, tc, tc)
				} else {
					g.write("zenth_extend(&")
					g.genExpr(field.Object)
					g.write(", ")
					g.genExpr(c.Args[0])
					g.write(")")
				}
				return
			case "rotate":
				g.needsRotate = true
				if idx, ok := field.Object.(*ast.IndexExpr); ok && idx.HashmapIndex {
					tc := g.tempCounter
					g.tempCounter++
					g.write("func() { ")
					g.writef("__zhm%d := ", tc)
					g.genExpr(idx.Object)
					g.write("; ")
					g.writef("__zkey%d := ", tc)
					g.genHashmapKeyExpr(idx)
					g.write("; ")
					g.writef("__zval%d := __zhm%d[__zkey%d]; ", tc, tc, tc)
					g.writef("zenth_rotate(&__zval%d, ", tc)
					if len(c.Args) == 0 {
						g.write("1")
					} else {
						g.genExpr(c.Args[0])
					}
					g.writef("); __zhm%d[__zkey%d] = __zval%d }()", tc, tc, tc)
				} else {
					g.write("zenth_rotate(&")
					g.genExpr(field.Object)
					g.write(", ")
					if len(c.Args) == 0 {
						g.write("1")
					} else {
						g.genExpr(c.Args[0])
					}
					g.write(")")
				}
				return
			case "join":
				g.imports["strings"] = ""
				g.write("strings.Join(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "counts":
				if c.HashmapTupleStruct != "" {
					g.tupleStructs[c.HashmapTupleStruct] = c.HashmapTupleFieldTypes
					tc := g.tempCounter
					g.tempCounter++
					g.writef("func() map[%s]int { _m%d := make(map[%s]int); for _, _item%d := range ", c.HashmapTupleStruct, tc, c.HashmapTupleStruct, tc)
					g.genExpr(field.Object)
					g.writef(" { _m%d[zenth_to_%s(_item%d)]++ }; return _m%d }()", tc, c.HashmapTupleStruct, tc, tc)
				} else {
					g.needsSliceCounts = true
					g.write("zenth_slice_counts(")
					g.genExpr(field.Object)
					g.write(")")
				}
				return
			}
		}
	}

	// Handle built-in string methods
	if c.StringMethod != "" {
		if field, ok := c.Callee.(*ast.FieldExpr); ok {
			switch c.StringMethod {
			case "split":
				g.imports["strings"] = ""
				if len(c.Args) == 0 {
					g.write("strings.Fields(")
					g.genExpr(field.Object)
					g.write(")")
				} else {
					g.write("strings.Split(")
					g.genExpr(field.Object)
					g.write(", ")
					g.genExpr(c.Args[0])
					g.write(")")
				}
				return
			case "split_once":
				g.imports["strings"] = ""
				g.needsSplitOnce = true
				g.write("zenth_split_once(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "upper":
				g.imports["strings"] = ""
				g.write("strings.ToUpper(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "lower":
				g.imports["strings"] = ""
				g.write("strings.ToLower(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "starts_with":
				g.imports["strings"] = ""
				g.write("strings.HasPrefix(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "ends_with":
				g.imports["strings"] = ""
				g.write("strings.HasSuffix(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "strip":
				g.imports["strings"] = ""
				if len(c.Args) == 0 {
					g.write("strings.TrimSpace(")
					g.genExpr(field.Object)
					g.write(")")
				} else {
					g.write("strings.Trim(")
					g.genExpr(field.Object)
					g.write(", ")
					g.genExpr(c.Args[0])
					g.write(")")
				}
				return
			case "find":
				g.imports["strings"] = ""
				g.write("strings.Index(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "count":
				g.imports["strings"] = ""
				g.write("strings.Count(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "counts":
				g.needsStrCounts = true
				g.write("zenth_str_counts(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "replace":
				g.imports["strings"] = ""
				if len(c.Args) == 2 {
					g.write("strings.ReplaceAll(")
					g.genExpr(field.Object)
					g.write(", ")
					g.genExpr(c.Args[0])
					g.write(", ")
					g.genExpr(c.Args[1])
					g.write(")")
				} else {
					g.write("strings.Replace(")
					g.genExpr(field.Object)
					g.write(", ")
					g.genExpr(c.Args[0])
					g.write(", ")
					g.genExpr(c.Args[1])
					g.write(", ")
					g.genExpr(c.Args[2])
					g.write(")")
				}
				return
			case "length":
				g.write("len(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "is_empty":
				g.write("(len(")
				g.genExpr(field.Object)
				g.write(") == 0)")
				return
			case "lines":
				g.needsStrLines = true
				g.imports["strings"] = ""
				g.write("zenth_str_lines(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "chars":
				g.imports["strings"] = ""
				g.write("strings.Split(")
				g.genExpr(field.Object)
				g.write(`, "")`)
				return
			case "contains":
				g.imports["strings"] = ""
				g.write("strings.Contains(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "strip_prefix":
				g.imports["strings"] = ""
				g.write("strings.TrimPrefix(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "strip_suffix":
				g.imports["strings"] = ""
				g.write("strings.TrimSuffix(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "repeat":
				g.imports["strings"] = ""
				g.write("strings.Repeat(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "sorted":
				g.needsStringSorted = true
				g.imports["sort"] = ""
				desc := sortedDescArg(c.Args, false)
				g.write("zenth_string_sorted(")
				g.genExpr(field.Object)
				if desc {
					g.write(", true)")
				} else {
					g.write(", false)")
				}
				return
			case "to_base":
				g.needsToBase = true
				g.write("zenth_to_base(int64(")
				g.genExpr(field.Object)
				g.write("), ")
				g.genExpr(c.Args[0])
				g.write(")")
				return
			case "sign":
				g.needsSignInt = true
				g.write("zenth_sign_int(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "is_digit":
				g.needsIsDigit = true
				g.write("zenth_is_digit(")
				g.genExpr(field.Object)
				g.write(")")
				return
			case "pad_left":
				g.needsPadLeft = true
				g.write("zenth_pad_left(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				if len(c.Args) == 2 {
					g.write(", ")
					g.genExpr(c.Args[1])
				} else {
					g.write(`, " "`)
				}
				g.write(")")
				return
			case "pad_right":
				g.needsPadRight = true
				g.write("zenth_pad_right(")
				g.genExpr(field.Object)
				g.write(", ")
				g.genExpr(c.Args[0])
				if len(c.Args) == 2 {
					g.write(", ")
					g.genExpr(c.Args[1])
				} else {
					g.write(`, " "`)
				}
				g.write(")")
				return
			case "json":
				if c.StrJsonGoType == "" {
					g.needsFromJsonMap = true
					g.write("zenth_from_json_map(")
					g.genExpr(field.Object)
					g.write(")")
				} else {
					g.needsFromJsonAs = true
					if strings.Contains(c.StrJsonGoType, "time.Time") {
						g.imports["time"] = ""
					}
					g.write("zenth_from_json_as[")
					g.write(c.StrJsonGoType)
					g.write("](")
					g.genExpr(field.Object)
					g.write(")")
				}
				return
			}
		}
	}

	// Cross-module obj constructor: utils.Point(x=1.0, y=2.0) -> utils.Point{X: 1.0, Y: 2.0}
	if c.LocalObjModule != "" {
		if field, ok := c.Callee.(*ast.FieldExpr); ok {
			g.genExpr(field.Object)
			g.write("." + exportName(field.Field) + "{")
			first := true
			for _, arg := range c.Args {
				if named, ok := arg.(*ast.NamedArgExpr); ok {
					if !first {
						g.write(", ")
					}
					g.write(exportName(named.Name) + ": ")
					g.genExpr(named.Value)
					first = false
				}
			}
			g.write("}")
			return
		}
	}

	// Translate module function calls (fmt.println -> fmt.Println)
	if field, ok := c.Callee.(*ast.FieldExpr); ok {
		if ident, ok := field.Object.(*ast.IdentExpr); ok {
			mapped := mapModuleCall(ident.Name, field.Field)
			if mapped != "" {
				g.write(mapped)
				g.write("(")
				g.genArgList(c.Args)
				g.write(")")
				return
			}
		}
	}

	args := c.Args
	if decl := g.resolveCallDecl(c); decl != nil {
		args = g.arrangeCallArgs(c.Args, decl)
	}

	// In module packages, internal function calls need capitalized names
	// to match the exported function declarations.
	if g.PackageName != "" && g.PackageName != "main" {
		if ident, ok := c.Callee.(*ast.IdentExpr); ok {
			g.write(exportName(ident.Name))
			g.write("(")
			g.genArgList(args)
			g.write(")")
			return
		}
	}

	// Handle mutating obj methods called on map-indexed or non-addressable receivers
	if c.MutatesObjMethod {
		if field, ok := c.Callee.(*ast.FieldExpr); ok {
			if idx, fields := findHashmapIndexRoot(field.Object); idx != nil {
				tc := g.tempCounter
				g.tempCounter++
				g.write("func()")
				if c.MutatesObjRetGoType != "" {
					g.write(" " + c.MutatesObjRetGoType)
				}
				g.write(" { ")
				g.writef("__zhm%d := ", tc)
				g.genExpr(idx.Object)
				g.write("; ")
				g.writef("__zkey%d := ", tc)
				g.genHashmapKeyExpr(idx)
				g.write("; ")
				if idx.HashmapDefaultVal != nil {
					g.needsMapget = true
					g.writef("__zval%d := zenth_mapget(__zhm%d, __zkey%d, ", tc, tc, tc)
					g.genExpr(idx.HashmapDefaultVal)
					g.write("); ")
				} else {
					g.writef("__zval%d := __zhm%d[__zkey%d]; ", tc, tc, tc)
				}
				if c.MutatesObjRetGoType != "" {
					g.writef("__zres%d := ", tc)
				}
				g.writef("__zval%d", tc)
				for _, f := range fields {
					g.write("." + f)
				}
				g.write("." + exportName(field.Field) + "(")
				g.genArgList(args)
				g.write("); ")
				g.writef("__zhm%d[__zkey%d] = __zval%d", tc, tc, tc)
				if c.MutatesObjRetGoType != "" {
					g.writef("; return __zres%d", tc)
				}
				g.write(" }()")
				return
			}
			if !isGoAddressable(field.Object) {
				tc := g.tempCounter
				g.tempCounter++
				g.write("func()")
				if c.MutatesObjRetGoType != "" {
					g.write(" " + c.MutatesObjRetGoType)
				}
				g.write(" { ")
				g.writef("__zrecv%d := ", tc)
				g.genExpr(field.Object)
				g.write("; ")
				if c.MutatesObjRetGoType != "" {
					g.write("return ")
				}
				g.writef("__zrecv%d.%s(", tc, exportName(field.Field))
				g.genArgList(args)
				g.write(") }()")
				return
			}
		}
	}

	g.genExpr(c.Callee)
	g.write("(")
	g.genArgList(args)
	g.write(")")
}

func (g *Generator) genFlagCall(c *ast.CallExpr) {
	// Capture the default value as a Go expression
	var defaultBuf strings.Builder
	oldBuf := g.buf
	g.buf = defaultBuf
	// Find the default named arg
	for _, arg := range c.Args {
		if named, ok := arg.(*ast.NamedArgExpr); ok && named.Name == "default" {
			g.genExpr(named.Value)
			break
		}
	}
	defaultExpr := g.buf.String()
	g.buf = oldBuf

	g.needsFlag = true
	g.flagDecls = append(g.flagDecls, flagDecl{
		name:       c.FlagName,
		goType:     c.FlagGoType,
		defaultVal: defaultExpr,
	})

	// Emit the dereference expression inline
	g.write("*_zflag_" + c.FlagName)
}

func (g *Generator) resolveCallDecl(c *ast.CallExpr) *ast.FnDecl {
	if c.ResolvedFunc != "" {
		if decl, ok := g.funcs[c.ResolvedFunc]; ok {
			return decl
		}
	}
	if ident, ok := c.Callee.(*ast.IdentExpr); ok {
		if decl, ok := g.funcs[ident.Name]; ok {
			return decl
		}
	}
	return nil
}

func (g *Generator) arrangeCallArgs(args []ast.Node, decl *ast.FnDecl) []ast.Node {
	ordered := make([]ast.Node, len(decl.Params))
	nextPositional := 0
	for _, arg := range args {
		if named, ok := arg.(*ast.NamedArgExpr); ok {
			for i, p := range decl.Params {
				if p.Name == named.Name {
					ordered[i] = named.Value
					break
				}
			}
			continue
		}
		if nextPositional < len(ordered) {
			ordered[nextPositional] = arg
		}
		nextPositional++
	}
	// Fill missing optional parameters with defaults.
	for i, p := range decl.Params {
		if ordered[i] == nil {
			ordered[i] = p.Default
		}
	}
	// Keep only the leading arguments that are present.
	result := make([]ast.Node, 0, len(ordered))
	for _, arg := range ordered {
		if arg == nil {
			break
		}
		result = append(result, arg)
	}
	return result
}

func (g *Generator) genArgList(args []ast.Node) {
	for i, arg := range args {
		if i > 0 {
			g.write(", ")
		}
		g.genExpr(arg)
	}
}

func (g *Generator) genHashmapCtor(c *ast.CallExpr) {
	if c.HashmapTupleStruct != "" {
		g.tupleStructs[c.HashmapTupleStruct] = c.HashmapTupleFieldTypes
	}
	g.write("make(map[")
	g.write(c.HashmapKeyGoType)
	g.write("]")
	g.write(c.HashmapValGoType)
	g.write(")")
}

func (g *Generator) genSetCtor(c *ast.CallExpr) {
	if c.SetTupleStruct != "" {
		g.tupleStructs[c.SetTupleStruct] = c.SetTupleFieldTypes
	}
	if c.SetFromArray {
		tc := g.tempCounter
		g.tempCounter++
		g.write(fmt.Sprintf("func() map[%s]struct{} { ", c.SetElemGoType))
		g.write(fmt.Sprintf("_set%d := make(map[%s]struct{}); ", tc, c.SetElemGoType))
		g.write(fmt.Sprintf("for _, _item%d := range ", tc))
		g.genExpr(c.Args[0])
		g.write(" { ")
		g.write(fmt.Sprintf("_set%d[", tc))
		if c.SetTupleStruct != "" {
			g.write(fmt.Sprintf("zenth_to_%s(_item%d)", c.SetTupleStruct, tc))
		} else {
			g.write(fmt.Sprintf("_item%d", tc))
		}
		g.write("] = struct{}{} }; ")
		g.write(fmt.Sprintf("return _set%d }()", tc))
		return
	}
	if c.SetFromElems {
		tc := g.tempCounter
		g.tempCounter++
		g.write(fmt.Sprintf("func() map[%s]struct{} { ", c.SetElemGoType))
		g.write(fmt.Sprintf("_set%d := make(map[%s]struct{}, %d); ", tc, c.SetElemGoType, len(c.Args)))
		for _, arg := range c.Args {
			g.write(fmt.Sprintf("_set%d[", tc))
			if c.SetTupleStruct != "" {
				g.write(fmt.Sprintf("zenth_to_%s(", c.SetTupleStruct))
				g.genExpr(arg)
				g.write(")")
			} else {
				g.genExpr(arg)
			}
			g.write("] = struct{}{}; ")
		}
		g.write(fmt.Sprintf("return _set%d }()", tc))
		return
	}
	g.write("make(map[")
	g.write(c.SetElemGoType)
	g.write("]struct{})")
}

func (g *Generator) genHashmapLit(h *ast.HashmapLitExpr) {
	if h.TupleStruct != "" {
		g.tupleStructs[h.TupleStruct] = h.TupleFieldTypes
	}
	if h.KeyGoType != "" && h.ValGoType != "" {
		g.write("map[" + h.KeyGoType + "]" + h.ValGoType + "{")
	} else {
		g.write("map[interface{}]interface{}{")
	}
	for i, entry := range h.Entries {
		if i > 0 {
			g.write(", ")
		}
		if h.TupleStruct != "" {
			g.write("zenth_to_" + h.TupleStruct + "(")
			g.genExpr(entry.Key)
			g.write(")")
		} else {
			g.genExpr(entry.Key)
		}
		g.write(": ")
		g.genExpr(entry.Value)
	}
	g.write("}")
}

func (g *Generator) genArrayLit(a *ast.ArrayLitExpr) {
	if a.GoType != "" {
		g.write(a.GoType + "{")
	} else {
		g.write("[]interface{}{")
	}
	for i, elem := range a.Elements {
		if i > 0 {
			g.write(", ")
		}
		g.genExpr(elem)
	}
	g.write("}")
}

func (g *Generator) genObjConstructor(decl *ast.ObjDecl, args []ast.Node) {
	// Build map of provided named args
	provided := make(map[string]ast.Node)
	for _, arg := range args {
		if named, ok := arg.(*ast.NamedArgExpr); ok {
			provided[named.Name] = named.Value
		}
	}

	g.write(decl.Name + "{")
	first := true
	for _, f := range decl.Fields {
		val, ok := provided[f.Name]
		if !ok {
			val = f.Default
		}
		if val == nil {
			continue
		}
		if !first {
			g.write(", ")
		}
		first = false
		g.write(exportName(f.Name) + ": ")
		g.genExpr(val)
	}
	g.write("}")
}

func (g *Generator) genClosureExpr(c *ast.ClosureExpr) {
	g.write("func(")
	g.write(c.GoParams)
	g.write(")")
	isVoid := c.GoReturn == "" || c.GoReturn == "interface{}" || c.GoReturn == "void"
	if !isVoid {
		g.write(" " + c.GoReturn)
	}
	// Tuple destructuring: multi-param closure on tuple array
	if len(c.TupleDestructGoTypes) > 0 {
		g.write(" {\n")
		g.indent++
		for i, p := range c.Params {
			if p.Name == "_" {
				continue
			}
			g.writeIndent()
			g.writef("%s := zenth_td[%d].(%s)\n", p.Name, i, c.TupleDestructGoTypes[i])
		}
		// Suppress unused variable errors
		for _, p := range c.Params {
			if p.Name == "_" {
				continue
			}
			g.writeIndent()
			g.writef("_ = %s\n", p.Name)
		}
		if _, isBlock := c.Body.(*ast.Block); isBlock {
			block := c.Body.(*ast.Block)
			for _, stmt := range block.Stmts {
				g.genNode(stmt)
			}
		} else if isVoid {
			g.writeIndent()
			g.genExpr(c.Body)
			g.writeln("")
		} else {
			g.writeIndent()
			g.write("return ")
			g.genExpr(c.Body)
			g.writeln("")
		}
		g.indent--
		g.writeIndent()
		g.write("}")
		return
	}
	if _, isBlock := c.Body.(*ast.Block); isBlock {
		g.write(" {\n")
		g.indent++
		block := c.Body.(*ast.Block)
		for _, stmt := range block.Stmts {
			g.genNode(stmt)
		}
		g.indent--
		g.writeIndent()
		g.write("}")
	} else if isVoid {
		g.write(" { ")
		g.genExpr(c.Body)
		g.write(" }")
	} else {
		g.write(" { return ")
		g.genExpr(c.Body)
		g.write(" }")
	}
}

func (g *Generator) genInterpString(s *ast.InterpStringExpr) {
	// Build fmt.Sprintf("...%v...", arg1, arg2, ...)
	var format strings.Builder
	var args []ast.Node
	for _, part := range s.Parts {
		if part.IsExpr {
			format.WriteString("%v")
			args = append(args, part.Expr)
		} else {
			// Escape % as %% and quote special chars for Go string literal
			for _, ch := range part.Lit {
				if ch == '%' {
					format.WriteString("%%")
				} else {
					format.WriteRune(ch)
				}
			}
		}
	}
	g.needsFmt = true
	g.write("fmt.Sprintf(")
	g.write(fmt.Sprintf("%q", format.String()))
	for _, arg := range args {
		g.write(", ")
		g.genExpr(arg)
	}
	g.write(")")
}

func (g *Generator) genIfExpr(e *ast.IfExpr) {
	goType := e.GoType
	if goType == "" {
		goType = "interface{}"
	}
	g.write("func() " + goType + " { ")
	g.genIfExprBody(e)
	g.write(" }()")
}

func (g *Generator) genIfExprBody(e *ast.IfExpr) {
	g.write("if ")
	g.genExpr(e.Condition)
	g.write(" { return ")
	g.genExpr(e.Then)
	g.write(" }")
	// else branch
	if inner, ok := e.Else.(*ast.IfExpr); ok {
		g.write(" else ")
		g.genIfExprBody(inner)
	} else {
		g.write(" else { return ")
		g.genExpr(e.Else)
		g.write(" }")
	}
}

func (g *Generator) genMatchExpr(e *ast.MatchExpr) {
	goType := e.GoType
	if goType == "" {
		goType = "interface{}"
	}
	g.write("func() " + goType + " {\n")
	g.write("switch ")
	g.genExpr(e.Subject)
	g.write(" {\n")
	for _, arm := range e.Arms {
		if ident, ok := arm.Pattern.(*ast.IdentExpr); ok && ident.Name == "_" {
			g.write("default:\n")
		} else {
			g.write("case ")
			g.genExpr(arm.Pattern)
			g.write(":\n")
		}
		g.write("return ")
		g.genExpr(arm.Value)
		g.write("\n")
	}
	g.write("}\n")
	g.write("return *new(" + goType + ")\n")
	g.write("}()")
}

// ---------- Helpers ----------

func goOp(op token.Type) string {
	switch op {
	case token.Plus:
		return "+"
	case token.Minus:
		return "-"
	case token.Star:
		return "*"
	case token.Slash:
		return "/"
	case token.Percent:
		return "%"
	case token.Eq:
		return "=="
	case token.Neq:
		return "!="
	case token.Lt:
		return "<"
	case token.Gt:
		return ">"
	case token.Lte:
		return "<="
	case token.Gte:
		return ">="
	case token.And:
		return "&&"
	case token.Or:
		return "||"
	case token.Not:
		return "!"
	case token.BitAnd:
		return "&"
	case token.BitOr:
		return "|"
	default:
		return "?"
	}
}

func (g *Generator) resolveTypeAlias(t *ast.TypeExpr) *ast.TypeExpr {
	seen := make(map[string]bool)
	for t != nil && !t.IsSlice && !t.IsHashmap && !t.IsTuple && !t.IsArray && !t.IsFunc && !t.IsSet && len(t.Params) == 0 && t.Module == "" {
		if seen[t.Name] {
			break
		}
		alias, ok := g.typeAliases[t.Name]
		if !ok {
			break
		}
		seen[t.Name] = true
		t = alias
	}
	return t
}

func (g *Generator) genType(t *ast.TypeExpr) string {
	resolved := g.resolveTypeAlias(t)
	if resolved != nil && !resolved.IsSlice && !resolved.IsHashmap && !resolved.IsTuple && !resolved.IsArray && !resolved.IsFunc && !resolved.IsSet && len(resolved.Params) == 0 && resolved.Module == "" {
		if _, ok := g.enums[resolved.Name]; ok {
			return resolved.Name
		}
	}
	return g.genTypeExprResolved(resolved)
}

func (g *Generator) genTypeExprResolved(t *ast.TypeExpr) string {
	if t == nil {
		return ""
	}
	t = g.resolveTypeAlias(t)
	if t.IsFunc {
		params := make([]string, len(t.Params))
		for i, p := range t.Params {
			params[i] = g.genType(p)
		}
		ret := ""
		if t.FuncReturn != nil {
			ret = " " + g.genType(t.FuncReturn)
		}
		return "func(" + strings.Join(params, ", ") + ")" + ret
	}
	if t.IsHashmap && len(t.Params) == 2 {
		keyExpr := g.resolveTypeAlias(t.Params[0])
		if keyExpr.IsTuple && len(keyExpr.Params) > 0 {
			parts := make([]string, len(keyExpr.Params))
			for i, p := range keyExpr.Params {
				parts[i] = g.genType(p)
			}
			structName := "ZenthTuple_" + strings.Join(parts, "_")
			g.tupleStructs[structName] = parts
			return "map[" + structName + "]" + g.genType(t.Params[1])
		}
		keyType := g.genType(keyExpr)
		return "map[" + keyType + "]" + g.genType(t.Params[1])
	}
	if t.IsSet && len(t.Params) > 0 {
		param := g.resolveTypeAlias(t.Params[0])
		if param.IsTuple && len(param.Params) > 0 {
			// set(tuple(T1, T2, ...)) uses a struct key type
			parts := make([]string, len(param.Params))
			for i, p := range param.Params {
				parts[i] = g.genType(p)
			}
			structName := "ZenthTuple_" + strings.Join(parts, "_")
			g.tupleStructs[structName] = parts
			return "map[" + structName + "]struct{}"
		}
		return "map[" + g.genType(param) + "]struct{}"
	}
	if t.IsTuple {
		return "[]interface{}"
	}
	if t.IsSlice && len(t.Params) > 0 {
		return "[]" + g.genType(t.Params[0])
	}
	return g.mapTypeNameQualified(t)
}

func mapTypeName(name string) string {
	switch name {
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
	default:
		// User-defined obj types are value structs
		return name
	}
}

func (g *Generator) mapTypeNameQualified(t *ast.TypeExpr) string {
	if t.Module != "" {
		if bm, ok := g.builtinModules[t.Module]; ok && bm == "http" {
			g.needsHttp = true
			switch t.Name {
			case "Response":
				return "*ZenthHttpResponse"
			case "Client":
				return "*ZenthHttpClient"
			}
		}
		return t.Module + "." + exportName(t.Name)
	}
	return mapTypeName(t.Name)
}

// findHashmapIndexRoot checks if node is a hashmap IndexExpr or a FieldExpr chain
// rooted at a hashmap IndexExpr (e.g. m[k], m[k].x, m[k].pos.x).
// Returns the root IndexExpr and the exported Go field names along the chain.
func findHashmapIndexRoot(node ast.Node) (*ast.IndexExpr, []string) {
	switch n := node.(type) {
	case *ast.GroupedExpr:
		return findHashmapIndexRoot(n.Expr)
	case *ast.IndexExpr:
		if n.HashmapIndex {
			return n, nil
		}
		return nil, nil
	case *ast.FieldExpr:
		if n.TupleAccess {
			return nil, nil
		}
		idx, fields := findHashmapIndexRoot(n.Object)
		if idx != nil {
			return idx, append(fields, exportName(n.Field))
		}
		return nil, nil
	default:
		return nil, nil
	}
}

// isGoAddressable reports whether node compiles to an addressable Go expression
// (so a pointer-receiver method can be called on it directly).
func isGoAddressable(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.GroupedExpr:
		return isGoAddressable(n.Expr)
	case *ast.IdentExpr:
		return true
	case *ast.IndexExpr:
		return !n.HashmapIndex && !n.StrIndex
	case *ast.FieldExpr:
		return !n.TupleAccess && isGoAddressable(n.Object)
	default:
		return false
	}
}

func exportName(name string) string {
	if len(name) == 0 {
		return name
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

func goFieldName(field string, _ ast.Node) string {
	// All field/method access on objects gets capitalized for Go export
	return exportName(field)
}

func mapModuleCall(module, fn string) string {
	switch module {
	case "fmt":
		switch fn {
		case "println":
			return "fmt.Println"
		case "print":
			return "fmt.Print"
		case "printf":
			return "fmt.Printf"
		case "sprintf", "format":
			return "fmt.Sprintf"
		}
	case "math":
		switch fn {
		case "sqrt":
			return "math.Sqrt"
		case "abs":
			return "math.Abs"
		case "pow":
			return "math.Pow"
		case "min":
			return "math.Min"
		case "max":
			return "math.Max"
		case "pi":
			return "math.Pi"
		}
	case "os":
		switch fn {
		case "exit":
			return "os.Exit"
		case "args":
			return "os.Args"
		}
	case "strings", "str":
		switch fn {
		case "split":
			return "strings.Split"
		case "join":
			return "strings.Join"
		case "contains":
			return "strings.Contains"
		case "replace":
			return "strings.ReplaceAll"
		case "trim":
			return "strings.TrimSpace"
		}
	}
	return ""
}

func (g *Generator) genJsonMethod(c *ast.CallExpr) {
	field := c.Callee.(*ast.FieldExpr)
	g.needsToJson = true

	var prettyArg ast.Node
	var indentArg ast.Node
	for _, arg := range c.Args {
		if na, ok := arg.(*ast.NamedArgExpr); ok {
			switch na.Name {
			case "pretty":
				prettyArg = na.Value
			case "indent":
				indentArg = na.Value
			}
		}
	}

	g.write("zenth_to_json(")
	g.genExpr(field.Object)
	g.write(", ")
	if prettyArg != nil {
		g.genExpr(prettyArg)
	} else if indentArg != nil {
		g.write("true")
	} else {
		g.write("false")
	}
	g.write(", ")
	if indentArg != nil {
		g.genExpr(indentArg)
	} else {
		g.write("2")
	}
	g.write(")")
}
