package format

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/mkaz/zenth/pkg/ast"
	"github.com/mkaz/zenth/pkg/lexer"
	"github.com/mkaz/zenth/pkg/parser"
	"github.com/mkaz/zenth/pkg/token"
)

const indentUnit = "    " // 4 spaces

// Source formats Zenth source code according to standard Zenth formatting rules.
func Source(filename, src string) (string, error) {
	lex := lexer.New(filename, src)
	tokens, err := lex.Tokenize()
	if err != nil {
		return "", err
	}
	comments := lex.Comments()

	p := parser.New(tokens)
	prog, err := p.Parse()
	if err != nil {
		return "", err
	}

	f := &formatter{
		comments: comments,
	}
	f.formatProgram(prog)
	return f.result(), nil
}

type formatter struct {
	buf        strings.Builder
	indent     int
	lineIndent int // indentation level of the current output line
	comments   []token.Comment
	ci         int // next unconsumed comment index
}

func (f *formatter) result() string {
	s := f.buf.String()
	if s == "" {
		return ""
	}
	// Strip any trailing whitespace per line (preserving multiline string contents?
	// No: multiline string literals might intentionally contain trailing spaces,
	// so we avoid stripping inside literals by ensuring the formatter itself never
	// emits trailing spaces on code lines.)
	s = strings.TrimRight(s, "\n") + "\n"
	return s
}

func (f *formatter) write(s string) {
	f.buf.WriteString(s)
}

func (f *formatter) writeIndent() {
	f.lineIndent = f.indent
	for i := 0; i < f.indent; i++ {
		f.buf.WriteString(indentUnit)
	}
}

func (f *formatter) writeIndentLevel(level int) {
	f.lineIndent = level
	for i := 0; i < level; i++ {
		f.buf.WriteString(indentUnit)
	}
}

func (f *formatter) writeSpaces(n int) {
	for i := 0; i < n; i++ {
		f.buf.WriteByte(' ')
	}
}

// ---------- Comment helpers ----------

func (f *formatter) hasMoreComments() bool {
	return f.ci < len(f.comments)
}

func (f *formatter) peekComment() token.Comment {
	return f.comments[f.ci]
}

// takeCommentsBefore returns all unconsumed comments starting strictly before line.
func (f *formatter) takeCommentsBefore(line int) []token.Comment {
	var out []token.Comment
	for f.ci < len(f.comments) && f.comments[f.ci].Pos.Line < line {
		out = append(out, f.comments[f.ci])
		f.ci++
	}
	return out
}

// takeCommentsBeforePos returns all unconsumed comments starting strictly before pos.
func (f *formatter) takeCommentsBeforePos(pos token.Pos) []token.Comment {
	var out []token.Comment
	for f.ci < len(f.comments) {
		c := f.comments[f.ci]
		if c.Pos.Line < pos.Line || (c.Pos.Line == pos.Line && c.Pos.Column < pos.Column) {
			out = append(out, c)
			f.ci++
		} else {
			break
		}
	}
	return out
}

// takeLineComments returns all unconsumed comments starting on the given line.
func (f *formatter) takeLineComments(line int) []token.Comment {
	var out []token.Comment
	for f.ci < len(f.comments) && f.comments[f.ci].Pos.Line == line {
		out = append(out, f.comments[f.ci])
		f.ci++
	}
	return out
}

// hasCommentsBeforePos reports whether any unconsumed comment starts before pos.
func (f *formatter) hasCommentsBeforePos(pos token.Pos) bool {
	if f.ci >= len(f.comments) {
		return false
	}
	c := f.comments[f.ci]
	return c.Pos.Line < pos.Line || (c.Pos.Line == pos.Line && c.Pos.Column < pos.Column)
}

// emitCommentLine writes a single comment at the current indentation level, followed by '\n'.
func (f *formatter) emitCommentLine(c token.Comment) {
	f.writeIndent()
	f.writeCommentText(c)
	f.write("\n")
}

func (f *formatter) writeCommentText(c token.Comment) {
	if !c.IsBlock {
		f.write(strings.TrimRight(c.Text, " \t"))
		return
	}
	// Preserve multi-line block comments while trimming trailing spaces on each line.
	lines := strings.Split(c.Text, "\n")
	for i, line := range lines {
		if i > 0 {
			f.write("\n")
		}
		f.write(strings.TrimRight(line, " \t"))
	}
}

// emitTrailingComments emits inline trailing comments on endLine (if any).
func (f *formatter) emitTrailingComments(endLine int) {
	cs := f.takeLineComments(endLine)
	if len(cs) == 0 {
		return
	}
	f.write("  ")
	for i, c := range cs {
		if i > 0 {
			f.write(" ")
		}
		f.writeCommentText(c)
	}
}

// emitInlineCommentsBefore emits any mid-line block comments on the same line right before pos.
func (f *formatter) emitInlineCommentsBefore(pos token.Pos) {
	for f.ci < len(f.comments) {
		c := f.comments[f.ci]
		if c.Pos.Line == pos.Line && c.Pos.Column < pos.Column && c.IsBlock {
			f.ci++
			f.writeCommentText(c)
			f.write(" ")
		} else {
			break
		}
	}
}

// splitAttachedComments splits a list of comments preceding a node at targetLine into:
// - detached: comments separated by at least one blank line from the attached group
// - attached: contiguous comments directly above targetLine (no blank line between them)
func splitAttachedComments(cs []token.Comment, targetLine int) (detached, attached []token.Comment) {
	if len(cs) == 0 {
		return nil, nil
	}
	// Walk backwards from targetLine.
	nextLine := targetLine
	splitIdx := len(cs)
	for i := len(cs) - 1; i >= 0; i-- {
		if nextLine-cs[i].EndLine <= 1 {
			splitIdx = i
			nextLine = cs[i].Pos.Line
		} else {
			break
		}
	}
	return cs[:splitIdx], cs[splitIdx:]
}

// emitCommentGroup writes standalone comments preserving at most one blank line between them.
// If prevEndLine > 0 and the first comment was separated by a blank line, a blank line is emitted first.
func (f *formatter) emitCommentGroup(cs []token.Comment, prevEndLine int) int {
	for i, c := range cs {
		if i == 0 {
			if prevEndLine > 0 && c.Pos.Line > prevEndLine+1 {
				f.write("\n")
			}
		} else if c.Pos.Line > cs[i-1].EndLine+1 {
			f.write("\n")
		}
		f.emitCommentLine(c)
	}
	if len(cs) > 0 {
		return cs[len(cs)-1].EndLine
	}
	return prevEndLine
}

// ---------- Top-level program formatting ----------

type importItem struct {
	decl     *ast.ImportDecl
	leading  []token.Comment
	trailing []token.Comment
}

func isMajorTopLevel(n ast.Node) bool {
	switch n.(type) {
	case *ast.FnDecl, *ast.ObjDecl, *ast.EnumDecl, *ast.InterfaceDecl:
		return true
	default:
		return false
	}
}

func (f *formatter) formatProgram(prog *ast.Program) {
	stmts := prog.Stmts
	if len(stmts) == 0 {
		// Comment-only or empty file
		if f.hasMoreComments() {
			cs := f.comments[f.ci:]
			f.ci = len(f.comments)
			f.emitCommentGroup(cs, 0)
		}
		return
	}

	var prevNode ast.Node
	prevEndLine := 0
	wroteAny := false

	i := 0
	for i < len(stmts) {
		// Group contiguous ImportDecl statements for sorting & grouping.
		if _, isImp := stmts[i].(*ast.ImportDecl); isImp {
			j := i
			for j < len(stmts) {
				if _, ok := stmts[j].(*ast.ImportDecl); !ok {
					break
				}
				j++
			}
			endLine := f.formatImportSection(stmts[i:j], wroteAny, prevNode, prevEndLine)
			prevNode = stmts[j-1]
			prevEndLine = endLine
			wroteAny = true
			i = j
			continue
		}

		stmt := stmts[i]
		startLine := nodeStartLine(stmt)
		before := f.takeCommentsBefore(startLine)
		detached, attached := splitAttachedComments(before, startLine)

		// Emit any detached comments first.
		if len(detached) > 0 {
			if wroteAny {
				// Separate from previous top-level declaration.
				if isMajorTopLevel(prevNode) {
					f.write("\n")
				} else if _, ok := prevNode.(*ast.ImportDecl); ok {
					f.write("\n")
				} else if detached[0].Pos.Line > prevEndLine+1 {
					f.write("\n")
				}
			}
			prevEndLine = f.emitCommentGroup(detached, 0)
			wroteAny = true
			// Separate detached comment from the upcoming declaration.
			f.write("\n")
		} else if wroteAny {
			// Spacing between previous top-level item and this item (including its attached doc comments).
			firstLine := startLine
			if len(attached) > 0 {
				firstLine = attached[0].Pos.Line
			}
			if _, prevWasImp := prevNode.(*ast.ImportDecl); prevWasImp {
				f.write("\n")
			} else if isMajorTopLevel(prevNode) || isMajorTopLevel(stmt) {
				f.write("\n")
			} else if firstLine > prevEndLine+1 {
				f.write("\n")
			}
		}

		for _, c := range attached {
			f.emitCommentLine(c)
		}

		f.formatTopLevelStmt(stmt)
		endLine := nodeEndLine(stmt)
		f.emitTrailingComments(endLine)
		f.write("\n")

		prevNode = stmt
		prevEndLine = endLine
		wroteAny = true
		i++
	}

	// Trailing EOF comments
	if f.hasMoreComments() {
		cs := f.comments[f.ci:]
		f.ci = len(f.comments)
		f.emitCommentGroup(cs, prevEndLine)
	}
}

// formatImportSection formats a contiguous slice of *ast.ImportDecl statements,
// sorting and grouping them into stdlib, import_go, and local imports while preserving comments.
func (f *formatter) formatImportSection(nodes []ast.Node, wroteAny bool, prevNode ast.Node, prevEndLine int) int {
	// Split into runs if there are detached comments (comments followed by a blank line)
	// between imports, so standalone section comments stay in place.
	type run struct {
		detachedBefore []token.Comment
		items          []importItem
	}

	var runs []run
	var curRun run

	for idx, n := range nodes {
		imp := n.(*ast.ImportDecl)
		before := f.takeCommentsBefore(imp.TokenPos.Line)
		detached, attached := splitAttachedComments(before, imp.TokenPos.Line)
		trailing := f.takeLineComments(imp.EndPos.Line)

		if len(detached) > 0 {
			if idx > 0 && len(curRun.items) > 0 {
				runs = append(runs, curRun)
				curRun = run{}
			}
			curRun.detachedBefore = append(curRun.detachedBefore, detached...)
		}
		curRun.items = append(curRun.items, importItem{
			decl:     imp,
			leading:  attached,
			trailing: trailing,
		})
	}
	if len(curRun.items) > 0 {
		runs = append(runs, curRun)
	}

	lastEndLine := prevEndLine
	for rIdx, r := range runs {
		if len(r.detachedBefore) > 0 {
			if wroteAny || rIdx > 0 {
				f.write("\n")
			}
			f.emitCommentGroup(r.detachedBefore, 0)
			// File header comment before imports gets 1 blank line before the imports.
			f.write("\n")
		} else if wroteAny || rIdx > 0 {
			f.write("\n")
		}

		// Partition into 3 groups: stdlib, external Go (import_go), local (./ or ../)
		var stdlib, goExt, local []importItem
		for _, it := range r.items {
			switch {
			case it.decl.IsGoExternal:
				goExt = append(goExt, it)
			case it.decl.IsLocal:
				local = append(local, it)
			default:
				stdlib = append(stdlib, it)
			}
		}

		sortImports := func(list []importItem) {
			sort.SliceStable(list, func(a, b int) bool {
				if list[a].decl.Path != list[b].decl.Path {
					return list[a].decl.Path < list[b].decl.Path
				}
				return list[a].decl.Alias < list[b].decl.Alias
			})
		}
		sortImports(stdlib)
		sortImports(goExt)
		sortImports(local)

		groups := [][]importItem{stdlib, goExt, local}
		emittedGroup := false
		for _, g := range groups {
			if len(g) == 0 {
				continue
			}
			if emittedGroup {
				f.write("\n")
			}
			for _, it := range g {
				for _, c := range it.leading {
					f.emitCommentLine(c)
				}
				f.writeIndent()
				if it.decl.IsGoExternal {
					f.write("import_go ")
				} else {
					f.write("import ")
				}
				if it.decl.RawPath != "" {
					f.write(it.decl.RawPath)
				} else {
					f.write(strconv.Quote(it.decl.Path))
				}
				if it.decl.Alias != "" {
					f.write(" as ")
					f.write(it.decl.Alias)
				}
				f.write(";")
				if len(it.trailing) > 0 {
					f.write("  ")
					for k, c := range it.trailing {
						if k > 0 {
							f.write(" ")
						}
						f.writeCommentText(c)
					}
				}
				f.write("\n")
			}
			emittedGroup = true
		}
		wroteAny = true
		lastEndLine = r.items[len(r.items)-1].decl.EndPos.Line
	}

	return lastEndLine
}

func (f *formatter) formatTopLevelStmt(node ast.Node) {
	switch n := node.(type) {
	case *ast.FnDecl:
		f.formatFnDecl(n)
	case *ast.ObjDecl:
		f.formatObjDecl(n)
	case *ast.EnumDecl:
		f.formatEnumDecl(n)
	case *ast.InterfaceDecl:
		f.formatInterfaceDecl(n)
	case *ast.TypeAliasDecl:
		f.writeIndent()
		f.write("type ")
		f.write(n.Name)
		f.write(" = ")
		f.formatTypeExpr(n.Type)
		f.write(";")
	default:
		f.formatStmt(node)
	}
}

// ---------- Declarations ----------

func (f *formatter) formatFnDecl(n *ast.FnDecl) {
	f.writeIndent()
	f.write("fn ")
	f.write(n.Name)
	f.formatParams(n.Params, n.TokenPos.Line, n.Body.TokenPos.Line)
	if n.ReturnType != nil {
		f.write(" -> ")
		f.formatTypeExpr(n.ReturnType)
	}
	f.write(" ")
	f.formatBlock(n.Body)
}

func (f *formatter) formatParams(params []ast.Param, startLine, endLine int) {
	f.write("(")
	if len(params) == 0 {
		f.write(")")
		return
	}

	multiLine := params[0].TokenPos.Line > startLine
	if !multiLine {
		for i := 1; i < len(params); i++ {
			if params[i].TokenPos.Line > params[i-1].TokenPos.Line {
				multiLine = true
				break
			}
		}
	}

	if !multiLine {
		for i, p := range params {
			if i > 0 {
				f.write(", ")
			}
			f.formatParam(p)
		}
		f.write(")")
		return
	}

	f.write("\n")
	f.indent++
	for i, p := range params {
		before := f.takeCommentsBefore(p.TokenPos.Line)
		for _, c := range before {
			f.emitCommentLine(c)
		}
		f.writeIndent()
		f.formatParam(p)
		if i < len(params)-1 {
			f.write(",")
		}
		pEndLine := p.TokenPos.Line
		if p.Default != nil {
			pEndLine = nodeEndLine(p.Default)
		}
		f.emitTrailingComments(pEndLine)
		f.write("\n")
	}
	f.indent--
	f.writeIndent()
	f.write(")")
}

func (f *formatter) formatParam(p ast.Param) {
	f.write(p.Name)
	if p.Type != nil {
		f.write(": ")
		f.formatTypeExpr(p.Type)
	}
	if p.Default != nil {
		f.write(" = ")
		f.formatExpr(p.Default, false)
	}
}

type objMember struct {
	isMethod bool
	field    ast.Field
	method   *ast.FnDecl
	startPos token.Pos
	endLine  int
}

func (f *formatter) formatObjDecl(n *ast.ObjDecl) {
	f.writeIndent()
	f.write("obj ")
	f.write(n.Name)
	f.write(" {")

	var members []objMember
	for _, fld := range n.Fields {
		members = append(members, objMember{
			isMethod: false,
			field:    fld,
			startPos: fld.TokenPos,
			endLine:  fld.EndPos.Line,
		})
	}
	for _, m := range n.Methods {
		members = append(members, objMember{
			isMethod: true,
			method:   m,
			startPos: m.TokenPos,
			endLine:  m.Body.EndPos.Line,
		})
	}
	sort.SliceStable(members, func(i, j int) bool {
		if members[i].startPos.Line != members[j].startPos.Line {
			return members[i].startPos.Line < members[j].startPos.Line
		}
		return members[i].startPos.Column < members[j].startPos.Column
	})

	hasInnerComments := f.hasCommentsBeforePos(n.EndPos)
	if len(members) == 0 && !hasInnerComments {
		if n.LBracePos.Line == n.EndPos.Line {
			f.write("}")
		} else {
			f.write("\n")
			f.writeIndent()
			f.write("}")
		}
		return
	}

	f.emitTrailingComments(n.LBracePos.Line)
	f.write("\n")
	f.indent++

	prevEndLine := 0
	wroteAny := false

	i := 0
	for i < len(members) {
		if members[i].isMethod {
			m := members[i].method
			before := f.takeCommentsBefore(m.TokenPos.Line)
			detached, attached := splitAttachedComments(before, m.TokenPos.Line)

			if len(detached) > 0 {
				if wroteAny {
					f.write("\n")
				}
				f.emitCommentGroup(detached, 0)
				f.write("\n")
				wroteAny = true
			} else if wroteAny {
				// Always 1 blank line before a method inside an obj (after fields or prior method).
				f.write("\n")
			}
			for _, c := range attached {
				f.emitCommentLine(c)
			}
			f.formatFnDecl(m)
			f.emitTrailingComments(m.Body.EndPos.Line)
			f.write("\n")
			prevEndLine = m.Body.EndPos.Line
			wroteAny = true
			i++
			continue
		}

		// Collect a contiguous alignment group of fields (no blank line or standalone comment between them).
		j := i + 1
		for j < len(members) && !members[j].isMethod {
			prevField := members[j-1]
			curField := members[j]
			if curField.startPos.Line > prevField.endLine+1 {
				break
			}
			// Also break group if there is a standalone comment on a line strictly between them.
			if f.hasCommentStrictlyBetweenLines(prevField.endLine, curField.startPos.Line) {
				break
			}
			j++
		}

		// Emit comments before the first field in the group.
		firstField := members[i]
		before := f.takeCommentsBefore(firstField.startPos.Line)
		if len(before) > 0 {
			if wroteAny && (before[0].Pos.Line > prevEndLine+1 || (i > 0 && members[i-1].isMethod)) {
				f.write("\n")
			}
			lastCLine := f.emitCommentGroup(before, 0)
			if firstField.startPos.Line > lastCLine+1 {
				f.write("\n")
			}
		} else if wroteAny {
			if (i > 0 && members[i-1].isMethod) || firstField.startPos.Line > prevEndLine+1 {
				f.write("\n")
			}
		}

		f.formatAlignedFields(members[i:j])
		prevEndLine = members[j-1].endLine
		wroteAny = true
		i = j
	}

	// Trailing comments inside obj before closing }
	trailing := f.takeCommentsBeforePos(n.EndPos)
	if len(trailing) > 0 {
		f.emitCommentGroup(trailing, prevEndLine)
	}

	f.indent--
	f.writeIndent()
	f.write("}")
}

func (f *formatter) hasCommentStrictlyBetweenLines(afterLine, beforeLine int) bool {
	for k := f.ci; k < len(f.comments); k++ {
		line := f.comments[k].Pos.Line
		if line > afterLine && line < beforeLine {
			return true
		}
		if line >= beforeLine {
			break
		}
	}
	return false
}

func (f *formatter) formatAlignedFields(group []objMember) {
	type renderedField struct {
		name      string
		typeStr   string
		defStr    string
		hasDef    bool
		code      string
		comments  []token.Comment
		multiline bool
	}

	rendered := make([]renderedField, len(group))
	maxNameLen := 0

	for idx, m := range group {
		fld := m.field
		typeStr := formatTypeToString(fld.Type)
		var defStr string
		hasDef := fld.Default != nil
		multiline := false
		if hasDef {
			defStr = f.formatExprToString(fld.Default)
			multiline = strings.Contains(defStr, "\n")
		}
		if len(fld.Name) > maxNameLen {
			maxNameLen = len(fld.Name)
		}
		// Consume any trailing comments on the field's end line.
		trailing := f.takeLineComments(fld.EndPos.Line)
		rendered[idx] = renderedField{
			name:      fld.Name,
			typeStr:   typeStr,
			defStr:    defStr,
			hasDef:    hasDef,
			comments:  trailing,
			multiline: multiline,
		}
	}

	// Build each field's code string with aligned types (defaults use single-space ` = `).
	maxCodeLenForComments := 0
	commentCount := 0
	for idx := range rendered {
		rf := &rendered[idx]
		var sb strings.Builder
		sb.WriteString(rf.name)
		sb.WriteByte(':')
		sb.WriteString(strings.Repeat(" ", maxNameLen-len(rf.name)+1))
		sb.WriteString(rf.typeStr)
		if rf.hasDef {
			sb.WriteString(" = ")
			sb.WriteString(rf.defStr)
		}
		sb.WriteByte(';')
		rf.code = sb.String()
		if len(rf.comments) > 0 && !rf.multiline {
			commentCount++
			if len(rf.code) > maxCodeLenForComments {
				maxCodeLenForComments = len(rf.code)
			}
		}
	}

	for _, rf := range rendered {
		f.writeIndent()
		f.write(rf.code)
		if len(rf.comments) > 0 {
			if commentCount > 1 && !rf.multiline {
				f.writeSpaces(maxCodeLenForComments - len(rf.code) + 2)
			} else {
				f.write("  ")
			}
			for k, c := range rf.comments {
				if k > 0 {
					f.write(" ")
				}
				f.writeCommentText(c)
			}
		}
		f.write("\n")
	}
}

func (f *formatter) formatEnumDecl(n *ast.EnumDecl) {
	f.writeIndent()
	f.write("enum ")
	f.write(n.Name)
	f.write(" {")

	hasInnerComments := f.hasCommentsBeforePos(n.EndPos)
	if len(n.Variants) == 0 && !hasInnerComments {
		if n.LBracePos.Line == n.EndPos.Line {
			f.write("}")
		} else {
			f.write("\n")
			f.writeIndent()
			f.write("}")
		}
		return
	}

	f.emitTrailingComments(n.LBracePos.Line)
	f.write("\n")
	f.indent++

	prevEndLine := 0
	wroteAny := false

	i := 0
	for i < len(n.Variants) {
		j := i + 1
		for j < len(n.Variants) {
			prev := n.Variants[j-1]
			cur := n.Variants[j]
			if cur.TokenPos.Line > prev.EndPos.Line+1 {
				break
			}
			if f.hasCommentStrictlyBetweenLines(prev.EndPos.Line, cur.TokenPos.Line) {
				break
			}
			j++
		}

		first := n.Variants[i]
		before := f.takeCommentsBefore(first.TokenPos.Line)
		if len(before) > 0 {
			if wroteAny && before[0].Pos.Line > prevEndLine+1 {
				f.write("\n")
			}
			lastCLine := f.emitCommentGroup(before, 0)
			if first.TokenPos.Line > lastCLine+1 {
				f.write("\n")
			}
		} else if wroteAny && first.TokenPos.Line > prevEndLine+1 {
			f.write("\n")
		}

		f.formatAlignedEnumVariants(n.Variants[i:j])
		prevEndLine = n.Variants[j-1].EndPos.Line
		wroteAny = true
		i = j
	}

	trailing := f.takeCommentsBeforePos(n.EndPos)
	if len(trailing) > 0 {
		f.emitCommentGroup(trailing, prevEndLine)
	}

	f.indent--
	f.writeIndent()
	f.write("}")
}

func (f *formatter) formatAlignedEnumVariants(group []ast.EnumVariant) {
	type renderedVariant struct {
		code     string
		comments []token.Comment
	}

	maxNameLenWithVal := 0
	for _, v := range group {
		if v.StrValue != nil && len(v.Name) > maxNameLenWithVal {
			maxNameLenWithVal = len(v.Name)
		}
	}

	rendered := make([]renderedVariant, len(group))
	maxCodeLenForComments := 0
	commentCount := 0

	for idx, v := range group {
		var sb strings.Builder
		sb.WriteString(v.Name)
		if v.StrValue != nil {
			sb.WriteString(strings.Repeat(" ", maxNameLenWithVal-len(v.Name)+1))
			sb.WriteString("= ")
			sb.WriteString(formatStringLit(v.StrValue))
		}
		sb.WriteByte(';')
		code := sb.String()
		trailing := f.takeLineComments(v.EndPos.Line)
		if len(trailing) > 0 {
			commentCount++
			if len(code) > maxCodeLenForComments {
				maxCodeLenForComments = len(code)
			}
		}
		rendered[idx] = renderedVariant{code: code, comments: trailing}
	}

	for _, rv := range rendered {
		f.writeIndent()
		f.write(rv.code)
		if len(rv.comments) > 0 {
			if commentCount > 1 {
				f.writeSpaces(maxCodeLenForComments - len(rv.code) + 2)
			} else {
				f.write("  ")
			}
			for k, c := range rv.comments {
				if k > 0 {
					f.write(" ")
				}
				f.writeCommentText(c)
			}
		}
		f.write("\n")
	}
}

func (f *formatter) formatInterfaceDecl(n *ast.InterfaceDecl) {
	f.writeIndent()
	f.write("interface ")
	f.write(n.Name)
	f.write(" {")

	hasInnerComments := f.hasCommentsBeforePos(n.EndPos)
	if len(n.Methods) == 0 && !hasInnerComments {
		if n.LBracePos.Line == n.EndPos.Line {
			f.write("}")
		} else {
			f.write("\n")
			f.writeIndent()
			f.write("}")
		}
		return
	}

	f.emitTrailingComments(n.LBracePos.Line)
	f.write("\n")
	f.indent++

	prevEndLine := 0
	for idx, m := range n.Methods {
		before := f.takeCommentsBefore(m.TokenPos.Line)
		if len(before) > 0 {
			if idx > 0 && before[0].Pos.Line > prevEndLine+1 {
				f.write("\n")
			}
			lastCLine := f.emitCommentGroup(before, 0)
			if m.TokenPos.Line > lastCLine+1 {
				f.write("\n")
			}
		} else if idx > 0 && m.TokenPos.Line > prevEndLine+1 {
			f.write("\n")
		}

		f.writeIndent()
		f.write("fn ")
		f.write(m.Name)
		f.formatParams(m.Params, m.TokenPos.Line, m.EndPos.Line)
		if m.ReturnType != nil {
			f.write(" -> ")
			f.formatTypeExpr(m.ReturnType)
		}
		f.write(";")
		f.emitTrailingComments(m.EndPos.Line)
		f.write("\n")
		prevEndLine = m.EndPos.Line
	}

	trailing := f.takeCommentsBeforePos(n.EndPos)
	if len(trailing) > 0 {
		f.emitCommentGroup(trailing, prevEndLine)
	}

	f.indent--
	f.writeIndent()
	f.write("}")
}

// ---------- Types ----------

func formatTypeToString(t *ast.TypeExpr) string {
	sub := &formatter{}
	sub.formatTypeExpr(t)
	return sub.buf.String()
}

func (f *formatter) formatTypeExpr(t *ast.TypeExpr) {
	if t == nil {
		return
	}
	switch {
	case t.IsSlice:
		f.write("Array(")
		if len(t.Params) > 0 {
			f.formatTypeExpr(t.Params[0])
		}
		f.write(")")
	case t.IsSet:
		f.write("Set(")
		if len(t.Params) > 0 {
			f.formatTypeExpr(t.Params[0])
		}
		f.write(")")
	case t.IsHashmap:
		if t.BracketSyntax {
			f.write("Hashmap[")
			if len(t.Params) > 0 {
				f.formatTypeExpr(t.Params[0])
			}
			f.write("]")
			if len(t.Params) > 1 {
				f.formatTypeExpr(t.Params[1])
			}
		} else {
			f.write("Hashmap(")
			if len(t.Params) > 0 {
				f.formatTypeExpr(t.Params[0])
			}
			f.write(", ")
			if len(t.Params) > 1 {
				f.formatTypeExpr(t.Params[1])
			}
			f.write(")")
		}
	case t.IsTuple:
		if !t.Shorthand {
			f.write("Tuple")
		}
		f.write("(")
		for i, p := range t.Params {
			if i > 0 {
				f.write(", ")
			}
			if i < len(t.ParamNames) && t.ParamNames[i] != "" {
				f.write(t.ParamNames[i])
				f.write(": ")
			}
			f.formatTypeExpr(p)
		}
		f.write(")")
	case t.IsFunc:
		f.write("Fn(")
		for i, p := range t.Params {
			if i > 0 {
				f.write(", ")
			}
			f.formatTypeExpr(p)
		}
		f.write(")")
		if t.FuncReturn != nil {
			f.write(" -> ")
			f.formatTypeExpr(t.FuncReturn)
		}
	case t.IsArray:
		f.write("[")
		f.write(strconv.Itoa(t.ArrayLen))
		f.write("]")
		if len(t.Params) > 0 {
			f.formatTypeExpr(t.Params[0])
		}
	default:
		if t.Module != "" {
			f.write(t.Module)
			f.write(".")
		}
		f.write(t.Name)
	}
}

// ---------- Blocks and Statements ----------

func (f *formatter) formatBlock(b *ast.Block) {
	f.write("{")
	hasInnerComments := f.hasCommentsBeforePos(b.EndPos)
	if len(b.Stmts) == 0 && !hasInnerComments {
		if b.TokenPos.Line == b.EndPos.Line {
			f.write("}")
		} else {
			f.write("\n")
			f.writeIndent()
			f.write("}")
		}
		return
	}

	f.emitTrailingComments(b.TokenPos.Line)
	f.write("\n")
	f.indent++

	prevEndLine := 0
	for idx, stmt := range b.Stmts {
		startLine := nodeStartLine(stmt)
		before := f.takeCommentsBefore(startLine)
		if len(before) > 0 {
			if idx > 0 && before[0].Pos.Line > prevEndLine+1 {
				f.write("\n")
			}
			lastCLine := f.emitCommentGroup(before, 0)
			if startLine > lastCLine+1 {
				f.write("\n")
			}
		} else if idx > 0 && startLine > prevEndLine+1 {
			f.write("\n")
		}

		f.formatStmt(stmt)
		endLine := nodeEndLine(stmt)
		f.emitTrailingComments(endLine)
		f.write("\n")
		prevEndLine = endLine
	}

	trailing := f.takeCommentsBeforePos(b.EndPos)
	if len(trailing) > 0 {
		f.emitCommentGroup(trailing, prevEndLine)
	}

	f.indent--
	f.writeIndent()
	f.write("}")
}

func (f *formatter) formatStmt(node ast.Node) {
	f.writeIndent()
	f.formatStmtBody(node, true)
}

func (f *formatter) formatStmtBody(node ast.Node, withSemi bool) {
	switch n := node.(type) {
	case *ast.LetStmt:
		f.write("let ")
		f.write(n.Name)
		if n.Type != nil {
			f.write(": ")
			f.formatTypeExpr(n.Type)
		}
		f.write(" = ")
		f.formatExpr(n.Value, false)
		if withSemi {
			f.write(";")
		}
	case *ast.VarStmt:
		f.write("var ")
		f.write(n.Name)
		if n.Type != nil {
			f.write(": ")
			f.formatTypeExpr(n.Type)
		}
		f.write(" = ")
		f.formatExpr(n.Value, false)
		if withSemi {
			f.write(";")
		}
	case *ast.ConstStmt:
		f.write("const ")
		f.write(n.Name)
		if n.Type != nil {
			f.write(": ")
			f.formatTypeExpr(n.Type)
		}
		f.write(" = ")
		f.formatExpr(n.Value, false)
		if withSemi {
			f.write(";")
		}
	case *ast.TupleDestructStmt:
		f.write(n.Kind.String())
		f.write(" (")
		f.write(strings.Join(n.Names, ", "))
		f.write(") = ")
		f.formatExpr(n.Value, false)
		if withSemi {
			f.write(";")
		}
	case *ast.ArrayDestructStmt:
		f.write(n.Kind.String())
		f.write(" [")
		f.write(strings.Join(n.Names, ", "))
		f.write("] = ")
		f.formatExpr(n.Value, false)
		if withSemi {
			f.write(";")
		}
	case *ast.AssignStmt:
		f.formatExpr(n.Target, false)
		f.write(" ")
		f.write(n.Op.String())
		f.write(" ")
		f.formatExpr(n.Value, false)
		if withSemi {
			f.write(";")
		}
	case *ast.MultiAssignStmt:
		for i, t := range n.Targets {
			if i > 0 {
				f.write(", ")
			}
			f.formatExpr(t, false)
		}
		f.write(" = ")
		for i, v := range n.Values {
			if i > 0 {
				f.write(", ")
			}
			f.formatExpr(v, false)
		}
		if withSemi {
			f.write(";")
		}
	case *ast.ReturnStmt:
		f.write("return")
		if n.Value != nil {
			f.write(" ")
			f.formatExpr(n.Value, false)
		}
		if withSemi {
			f.write(";")
		}
	case *ast.BreakStmt:
		f.write("break")
		if withSemi {
			f.write(";")
		}
	case *ast.ContinueStmt:
		f.write("continue")
		if withSemi {
			f.write(";")
		}
	case *ast.IncDecStmt:
		f.formatExpr(n.Operand, false)
		f.write(n.Op.String())
		if withSemi {
			f.write(";")
		}
	case *ast.ExprStmt:
		f.formatExpr(n.Expr, false)
		if withSemi {
			f.write(";")
		}
	case *ast.IfStmt:
		f.formatIfStmt(n)
	case *ast.ForStmt:
		f.formatForStmt(n)
	case *ast.ForInStmt:
		f.formatForInStmt(n)
	case *ast.LoopStmt:
		f.formatLoopStmt(n)
	case *ast.MatchStmt:
		f.formatMatchStmt(n)
	case *ast.Block:
		f.formatBlock(n)
	default:
		panic(fmt.Sprintf("format: unsupported statement node %T", node))
	}
}

func (f *formatter) formatIfStmt(n *ast.IfStmt) {
	f.write("if ")
	f.formatExpr(n.Condition, false)
	f.write(" ")
	f.formatBlock(n.Body)
	if n.Else != nil {
		f.write(" else ")
		switch el := n.Else.(type) {
		case *ast.IfStmt:
			f.formatIfStmt(el)
		case *ast.Block:
			f.formatBlock(el)
		}
	}
}

func (f *formatter) formatForStmt(n *ast.ForStmt) {
	f.write("for")
	if n.Init == nil && n.Condition == nil && n.Post == nil {
		f.write(" ")
		f.formatBlock(n.Body)
		return
	}
	if n.Init == nil && n.Post == nil {
		f.write(" ")
		f.formatExpr(n.Condition, false)
		f.write(" ")
		f.formatBlock(n.Body)
		return
	}
	// C-style for loop: for init; cond; post { ... }
	f.write(" ")
	if n.Init != nil {
		f.formatStmtBody(n.Init, false)
	}
	f.write(";")
	if n.Condition != nil {
		f.write(" ")
		f.formatExpr(n.Condition, false)
	}
	f.write(";")
	if n.Post != nil {
		f.write(" ")
		f.formatStmtBody(n.Post, false)
	}
	f.write(" ")
	f.formatBlock(n.Body)
}

func (f *formatter) formatForInStmt(n *ast.ForInStmt) {
	f.write("for ")
	if len(n.DestructNames) > 0 {
		f.write("(")
		f.write(strings.Join(n.DestructNames, ", "))
		f.write(")")
	} else if n.Index != "" {
		f.write(n.Index)
		f.write(", ")
		f.write(n.Value)
	} else {
		f.write(n.Value)
	}
	f.write(" in ")
	f.formatExpr(n.Iterable, false)
	f.write(" ")
	f.formatBlock(n.Body)
}

func (f *formatter) formatLoopStmt(n *ast.LoopStmt) {
	if n.IsForRange {
		f.write("for range ")
	} else {
		f.write("loop ")
	}
	f.formatExpr(n.Count, false)
	f.write(" ")
	f.formatBlock(n.Body)
}

func (f *formatter) formatMatchStmt(n *ast.MatchStmt) {
	f.write("match ")
	f.formatExpr(n.Subject, false)
	f.write(" {")

	hasInnerComments := f.hasCommentsBeforePos(n.EndPos)
	if len(n.Arms) == 0 && !hasInnerComments {
		if n.LBracePos.Line == n.EndPos.Line {
			f.write("}")
		} else {
			f.write("\n")
			f.writeIndent()
			f.write("}")
		}
		return
	}

	f.emitTrailingComments(n.LBracePos.Line)
	f.write("\n")
	f.indent++

	prevEndLine := 0
	for idx, arm := range n.Arms {
		startLine := arm.TokenPos.Line
		before := f.takeCommentsBefore(startLine)
		if len(before) > 0 {
			if idx > 0 && before[0].Pos.Line > prevEndLine+1 {
				f.write("\n")
			}
			lastCLine := f.emitCommentGroup(before, 0)
			if startLine > lastCLine+1 {
				f.write("\n")
			}
		} else if idx > 0 && startLine > prevEndLine+1 {
			f.write("\n")
		}

		f.writeIndent()
		f.formatExpr(arm.Pattern, false)
		f.write(" => ")
		if blk, ok := arm.Body.(*ast.Block); ok {
			f.formatBlock(blk)
		} else {
			f.formatStmtBody(arm.Body, true)
		}
		endLine := arm.EndPos.Line
		if endLine == 0 {
			endLine = nodeEndLine(arm.Body)
		}
		f.emitTrailingComments(endLine)
		f.write("\n")
		prevEndLine = endLine
	}

	trailing := f.takeCommentsBeforePos(n.EndPos)
	if len(trailing) > 0 {
		f.emitCommentGroup(trailing, prevEndLine)
	}

	f.indent--
	f.writeIndent()
	f.write("}")
}

// ---------- Expressions ----------

func (f *formatter) formatExprToString(node ast.Node) string {
	// Used for obj field defaults; shares comment cursor so inline comments inside
	// default expressions are consumed properly.
	savedBuf := f.buf.String()
	f.buf.Reset()
	f.formatExpr(node, false)
	out := f.buf.String()
	f.buf.Reset()
	f.buf.WriteString(savedBuf)
	return out
}

func (f *formatter) formatExpr(node ast.Node, inCont bool) {
	if node == nil {
		return
	}
	f.emitInlineCommentsBefore(node.Pos())

	switch n := node.(type) {
	case *ast.IdentExpr:
		f.write(n.Name)

	case *ast.IntLitExpr:
		if n.Raw != "" {
			f.write(n.Raw)
		} else {
			f.write(strconv.FormatInt(n.Value, 10))
		}

	case *ast.FloatLitExpr:
		if n.Raw != "" {
			f.write(n.Raw)
		} else {
			s := strconv.FormatFloat(n.Value, 'f', -1, 64)
			if !strings.Contains(s, ".") {
				s += ".0"
			}
			f.write(s)
		}

	case *ast.StringLitExpr:
		f.write(formatStringLit(n))

	case *ast.InterpStringExpr:
		if n.Raw != "" {
			f.write(n.Raw)
		} else {
			f.write("\"")
			for _, part := range n.Parts {
				if part.IsExpr {
					f.write("{")
					f.formatExpr(part.Expr, false)
					f.write("}")
				} else {
					f.write(part.Lit)
				}
			}
			f.write("\"")
		}

	case *ast.BoolLitExpr:
		if n.Value {
			f.write("true")
		} else {
			f.write("false")
		}

	case *ast.NilExpr:
		f.write("nil")

	case *ast.UnaryExpr:
		if n.IsNotIn {
			if bin, ok := n.Operand.(*ast.BinaryExpr); ok {
				f.formatBinaryParts(bin.Left, "not in", n.TokenPos, bin.Right, inCont)
				return
			}
		}
		f.write(n.Op.String())
		f.formatExpr(n.Operand, inCont)

	case *ast.BinaryExpr:
		f.formatBinaryParts(n.Left, n.Op.String(), n.TokenPos, n.Right, inCont)

	case *ast.GroupedExpr:
		f.write("(")
		f.formatExpr(n.Expr, false)
		f.write(")")

	case *ast.NamedArgExpr:
		f.write(n.Name)
		f.write(" = ")
		f.formatExpr(n.Value, false)

	case *ast.IndexExpr:
		f.formatExpr(n.Object, inCont)
		f.write("[")
		f.formatExpr(n.Index, false)
		f.write("]")

	case *ast.SliceExpr:
		f.formatExpr(n.Object, inCont)
		f.write("[")
		if n.Low != nil {
			f.formatExpr(n.Low, false)
		}
		f.write(":")
		if n.High != nil {
			f.formatExpr(n.High, false)
		}
		f.write("]")

	case *ast.FieldExpr:
		f.formatExpr(n.Object, inCont)
		objEndLine := nodeEndLine(n.Object)
		if n.TokenPos.Line > objEndLine && objEndLine > 0 {
			f.emitTrailingComments(objEndLine)
			f.write("\n")
			contIndent := f.indent
			if !inCont {
				contIndent++
			}
			before := f.takeCommentsBefore(n.TokenPos.Line)
			if len(before) > 0 {
				saved := f.indent
				f.indent = contIndent
				f.emitCommentGroup(before, 0)
				f.indent = saved
			}
			f.writeIndentLevel(contIndent)
			f.write(".")
			f.write(n.Field)
		} else {
			f.write(".")
			f.write(n.Field)
		}

	case *ast.CallExpr:
		f.formatCallExpr(n, inCont)

	case *ast.ArrayLitExpr:
		f.formatArrayLit(n)

	case *ast.HashmapLitExpr:
		f.formatHashmapLit(n)

	case *ast.TupleLitExpr:
		f.formatTupleLit(n)

	case *ast.IfExpr:
		f.formatIfExpr(n)

	case *ast.MatchExpr:
		f.formatMatchExpr(n)

	case *ast.ClosureExpr:
		f.formatClosureExpr(n)

	default:
		panic(fmt.Sprintf("format: unsupported expression node %T", node))
	}
}

func (f *formatter) formatBinaryParts(left ast.Node, opStr string, opPos token.Pos, right ast.Node, inCont bool) {
	f.formatExpr(left, inCont)
	leftEndLine := nodeEndLine(left)
	rightStartLine := nodeStartLine(right)

	contIndent := f.indent
	if !inCont {
		contIndent++
	}

	if opPos.Line > leftEndLine && leftEndLine > 0 {
		// Newline before operator
		f.emitTrailingComments(leftEndLine)
		f.write("\n")
		before := f.takeCommentsBefore(opPos.Line)
		if len(before) > 0 {
			saved := f.indent
			f.indent = contIndent
			f.emitCommentGroup(before, 0)
			f.indent = saved
		}
		f.writeIndentLevel(contIndent)
		f.write(opStr)
		f.write(" ")
		saved := f.indent
		f.indent = contIndent
		f.formatExpr(right, true)
		f.indent = saved
		return
	}

	if rightStartLine > opPos.Line && opPos.Line > 0 {
		// Newline after operator
		f.write(" ")
		f.write(opStr)
		f.emitTrailingComments(opPos.Line)
		f.write("\n")
		before := f.takeCommentsBefore(rightStartLine)
		if len(before) > 0 {
			saved := f.indent
			f.indent = contIndent
			f.emitCommentGroup(before, 0)
			f.indent = saved
		}
		f.writeIndentLevel(contIndent)
		saved := f.indent
		f.indent = contIndent
		f.formatExpr(right, true)
		f.indent = saved
		return
	}

	f.write(" ")
	f.write(opStr)
	f.write(" ")
	f.formatExpr(right, inCont)
}

func (f *formatter) formatCallExpr(n *ast.CallExpr, inCont bool) {
	f.formatExpr(n.Callee, inCont)
	savedIndent := f.indent
	if f.lineIndent > f.indent {
		f.indent = f.lineIndent
	}
	defer func() { f.indent = savedIndent }()
	f.write("(")

	hasInnerComments := f.hasCommentsBeforePos(n.EndPos)
	if len(n.Args) == 0 && !hasInnerComments {
		f.write(")")
		return
	}

	multiLine := hasInnerComments
	if !multiLine && len(n.Args) > 0 {
		if nodeStartLine(n.Args[0]) > n.TokenPos.Line {
			multiLine = true
		} else {
			for i := 1; i < len(n.Args); i++ {
				if nodeStartLine(n.Args[i]) > nodeEndLine(n.Args[i-1]) {
					multiLine = true
					break
				}
			}
		}
	}

	if !multiLine {
		for i, arg := range n.Args {
			if i > 0 {
				f.write(", ")
			}
			f.formatExpr(arg, false)
		}
		f.write(")")
		return
	}

	f.emitTrailingComments(n.TokenPos.Line)
	f.write("\n")
	f.indent++

	prevEndLine := 0
	for i, arg := range n.Args {
		startLine := nodeStartLine(arg)
		before := f.takeCommentsBefore(startLine)
		if len(before) > 0 {
			if i > 0 && before[0].Pos.Line > prevEndLine+1 {
				f.write("\n")
			}
			lastCLine := f.emitCommentGroup(before, 0)
			if startLine > lastCLine+1 {
				f.write("\n")
			}
		} else if i > 0 && startLine > prevEndLine+1 {
			f.write("\n")
		}

		f.writeIndent()
		f.formatExpr(arg, false)
		f.write(",")
		endLine := nodeEndLine(arg)
		f.emitTrailingComments(endLine)
		f.write("\n")
		prevEndLine = endLine
	}

	trailing := f.takeCommentsBeforePos(n.EndPos)
	if len(trailing) > 0 {
		f.emitCommentGroup(trailing, prevEndLine)
	}

	f.indent--
	f.writeIndent()
	f.write(")")
}

func (f *formatter) formatArrayLit(n *ast.ArrayLitExpr) {
	f.write("[")
	hasInnerComments := f.hasCommentsBeforePos(n.EndPos)
	if len(n.Elements) == 0 && !hasInnerComments {
		f.write("]")
		return
	}

	multiLine := n.TokenPos.Line < n.EndPos.Line || hasInnerComments
	if !multiLine {
		for i, el := range n.Elements {
			if i > 0 {
				f.write(", ")
			}
			f.formatExpr(el, false)
		}
		f.write("]")
		return
	}

	f.emitTrailingComments(n.TokenPos.Line)
	f.write("\n")
	f.indent++

	prevEndLine := 0
	for i := 0; i < len(n.Elements); {
		el := n.Elements[i]
		startLine := nodeStartLine(el)
		before := f.takeCommentsBefore(startLine)
		if len(before) > 0 {
			if i > 0 && before[0].Pos.Line > prevEndLine+1 {
				f.write("\n")
			}
			lastCLine := f.emitCommentGroup(before, 0)
			if startLine > lastCLine+1 {
				f.write("\n")
			}
		} else if i > 0 && startLine > prevEndLine+1 {
			f.write("\n")
		}

		// Group elements that originally shared the same line (e.g. matrix rows).
		f.writeIndent()
		f.formatExpr(el, false)
		rowEndLine := nodeEndLine(el)
		j := i + 1
		for j < len(n.Elements) && nodeStartLine(n.Elements[j]) == rowEndLine {
			f.write(", ")
			f.formatExpr(n.Elements[j], false)
			rowEndLine = nodeEndLine(n.Elements[j])
			j++
		}
		f.write(",")
		f.emitTrailingComments(rowEndLine)
		f.write("\n")
		prevEndLine = rowEndLine
		i = j
	}

	trailing := f.takeCommentsBeforePos(n.EndPos)
	if len(trailing) > 0 {
		f.emitCommentGroup(trailing, prevEndLine)
	}

	f.indent--
	f.writeIndent()
	f.write("]")
}

func (f *formatter) formatHashmapLit(n *ast.HashmapLitExpr) {
	f.write("{")
	hasInnerComments := f.hasCommentsBeforePos(n.EndPos)
	if len(n.Entries) == 0 && !hasInnerComments {
		f.write("}")
		return
	}

	multiLine := n.TokenPos.Line < n.EndPos.Line || hasInnerComments
	if !multiLine {
		for i, entry := range n.Entries {
			if i > 0 {
				f.write(", ")
			}
			f.formatExpr(entry.Key, false)
			f.write(": ")
			f.formatExpr(entry.Value, false)
		}
		f.write("}")
		return
	}

	f.emitTrailingComments(n.TokenPos.Line)
	f.write("\n")
	f.indent++

	prevEndLine := 0
	for i, entry := range n.Entries {
		startLine := entry.TokenPos.Line
		if startLine == 0 {
			startLine = nodeStartLine(entry.Key)
		}
		before := f.takeCommentsBefore(startLine)
		if len(before) > 0 {
			if i > 0 && before[0].Pos.Line > prevEndLine+1 {
				f.write("\n")
			}
			lastCLine := f.emitCommentGroup(before, 0)
			if startLine > lastCLine+1 {
				f.write("\n")
			}
		} else if i > 0 && startLine > prevEndLine+1 {
			f.write("\n")
		}

		f.writeIndent()
		f.formatExpr(entry.Key, false)
		f.write(": ")
		f.formatExpr(entry.Value, false)
		f.write(",")
		endLine := entry.EndPos.Line
		if endLine == 0 {
			endLine = nodeEndLine(entry.Value)
		}
		f.emitTrailingComments(endLine)
		f.write("\n")
		prevEndLine = endLine
	}

	trailing := f.takeCommentsBeforePos(n.EndPos)
	if len(trailing) > 0 {
		f.emitCommentGroup(trailing, prevEndLine)
	}

	f.indent--
	f.writeIndent()
	f.write("}")
}

func (f *formatter) formatTupleLit(n *ast.TupleLitExpr) {
	if n.MultiReturn {
		for i, el := range n.Elements {
			if i > 0 {
				f.write(", ")
			}
			f.formatExpr(el, false)
		}
		return
	}

	if !n.Shorthand {
		f.write("Tuple")
	}
	f.write("(")

	lpLine := n.LParenPos.Line
	if lpLine == 0 {
		lpLine = n.TokenPos.Line
	}
	hasInnerComments := n.EndPos.Line > 0 && f.hasCommentsBeforePos(n.EndPos)
	multiLine := hasInnerComments
	if !multiLine && len(n.Elements) > 0 {
		if nodeStartLine(n.Elements[0]) > lpLine {
			multiLine = true
		} else {
			for i := 1; i < len(n.Elements); i++ {
				if nodeStartLine(n.Elements[i]) > nodeEndLine(n.Elements[i-1]) {
					multiLine = true
					break
				}
			}
		}
	}

	if !multiLine {
		for i, el := range n.Elements {
			if i > 0 {
				f.write(", ")
			}
			if i < len(n.Names) && n.Names[i] != "" {
				f.write(n.Names[i])
				f.write(" = ")
			}
			f.formatExpr(el, false)
		}
		// 1-element positional shorthand tuple requires trailing comma: (a,)
		if n.Shorthand && len(n.Elements) == 1 && len(n.Names) == 0 {
			f.write(",")
		}
		f.write(")")
		return
	}

	f.emitTrailingComments(lpLine)
	f.write("\n")
	f.indent++

	prevEndLine := 0
	for i, el := range n.Elements {
		startLine := nodeStartLine(el)
		before := f.takeCommentsBefore(startLine)
		if len(before) > 0 {
			if i > 0 && before[0].Pos.Line > prevEndLine+1 {
				f.write("\n")
			}
			lastCLine := f.emitCommentGroup(before, 0)
			if startLine > lastCLine+1 {
				f.write("\n")
			}
		} else if i > 0 && startLine > prevEndLine+1 {
			f.write("\n")
		}

		f.writeIndent()
		if i < len(n.Names) && n.Names[i] != "" {
			f.write(n.Names[i])
			f.write(" = ")
		}
		f.formatExpr(el, false)
		f.write(",")
		endLine := nodeEndLine(el)
		f.emitTrailingComments(endLine)
		f.write("\n")
		prevEndLine = endLine
	}

	if n.EndPos.Line > 0 {
		trailing := f.takeCommentsBeforePos(n.EndPos)
		if len(trailing) > 0 {
			f.emitCommentGroup(trailing, prevEndLine)
		}
	}

	f.indent--
	f.writeIndent()
	f.write(")")
}

func (f *formatter) formatIfExpr(n *ast.IfExpr) {
	f.write("if ")
	f.formatExpr(n.Condition, false)
	f.write(" ")
	f.formatIfExprBranch(n.Then, n.ThenLBracePos, n.ThenRBracePos)
	f.write(" else ")
	if elseIf, ok := n.Else.(*ast.IfExpr); ok {
		f.formatIfExpr(elseIf)
	} else {
		f.formatIfExprBranch(n.Else, n.ElseLBracePos, n.ElseRBracePos)
	}
}

func (f *formatter) formatIfExprBranch(expr ast.Node, lbrace, rbrace token.Pos) {
	multiLine := lbrace.Line < rbrace.Line || f.hasCommentsBeforePos(rbrace)
	if !multiLine {
		f.write("{ ")
		f.formatExpr(expr, false)
		f.write(" }")
		return
	}
	f.write("{")
	f.emitTrailingComments(lbrace.Line)
	f.write("\n")
	f.indent++
	startLine := nodeStartLine(expr)
	before := f.takeCommentsBefore(startLine)
	if len(before) > 0 {
		f.emitCommentGroup(before, 0)
	}
	f.writeIndent()
	f.formatExpr(expr, false)
	endLine := nodeEndLine(expr)
	f.emitTrailingComments(endLine)
	f.write("\n")
	trailing := f.takeCommentsBeforePos(rbrace)
	if len(trailing) > 0 {
		f.emitCommentGroup(trailing, endLine)
	}
	f.indent--
	f.writeIndent()
	f.write("}")
}

func (f *formatter) formatMatchExpr(n *ast.MatchExpr) {
	f.write("match ")
	f.formatExpr(n.Subject, false)
	f.write(" {")

	hasInnerComments := f.hasCommentsBeforePos(n.EndPos)
	if len(n.Arms) == 0 && !hasInnerComments {
		f.write("}")
		return
	}

	multiLine := n.LBracePos.Line < n.EndPos.Line || hasInnerComments
	if !multiLine {
		f.write(" ")
		for i, arm := range n.Arms {
			if i > 0 {
				f.write(", ")
			}
			f.formatExpr(arm.Pattern, false)
			f.write(" => ")
			f.formatExpr(arm.Value, false)
		}
		f.write(" }")
		return
	}

	f.emitTrailingComments(n.LBracePos.Line)
	f.write("\n")
	f.indent++

	prevEndLine := 0
	for i, arm := range n.Arms {
		startLine := arm.TokenPos.Line
		if startLine == 0 {
			startLine = nodeStartLine(arm.Pattern)
		}
		before := f.takeCommentsBefore(startLine)
		if len(before) > 0 {
			if i > 0 && before[0].Pos.Line > prevEndLine+1 {
				f.write("\n")
			}
			lastCLine := f.emitCommentGroup(before, 0)
			if startLine > lastCLine+1 {
				f.write("\n")
			}
		} else if i > 0 && startLine > prevEndLine+1 {
			f.write("\n")
		}

		f.writeIndent()
		f.formatExpr(arm.Pattern, false)
		f.write(" => ")
		f.formatExpr(arm.Value, false)
		f.write(",")
		endLine := arm.EndPos.Line
		if endLine == 0 {
			endLine = nodeEndLine(arm.Value)
		}
		f.emitTrailingComments(endLine)
		f.write("\n")
		prevEndLine = endLine
	}

	trailing := f.takeCommentsBeforePos(n.EndPos)
	if len(trailing) > 0 {
		f.emitCommentGroup(trailing, prevEndLine)
	}

	f.indent--
	f.writeIndent()
	f.write("}")
}

func (f *formatter) formatClosureExpr(n *ast.ClosureExpr) {
	f.write("fn(")
	for i, p := range n.Params {
		if i > 0 {
			f.write(", ")
		}
		f.formatParam(p)
	}
	f.write(")")
	if n.ReturnType != nil {
		f.write(" -> ")
		f.formatTypeExpr(n.ReturnType)
	}
	f.write(" ")
	if blk, ok := n.Body.(*ast.Block); ok {
		f.formatBlock(blk)
	} else {
		f.formatExpr(n.Body, false)
	}
}

func formatStringLit(s *ast.StringLitExpr) string {
	if s.Raw != "" {
		return s.Raw
	}
	return strconv.Quote(s.Value)
}

// ---------- AST line span helpers ----------

func nodeStartLine(node ast.Node) int {
	if node == nil {
		return 0
	}
	switch n := node.(type) {
	case *ast.AssignStmt:
		return nodeStartLine(n.Target)
	case *ast.MultiAssignStmt:
		if len(n.Targets) > 0 {
			return nodeStartLine(n.Targets[0])
		}
		return n.TokenPos.Line
	case *ast.IncDecStmt:
		return nodeStartLine(n.Operand)
	case *ast.ExprStmt:
		return nodeStartLine(n.Expr)
	case *ast.BinaryExpr:
		return nodeStartLine(n.Left)
	case *ast.UnaryExpr:
		if n.IsNotIn {
			return nodeStartLine(n.Operand)
		}
		return n.TokenPos.Line
	case *ast.CallExpr:
		return nodeStartLine(n.Callee)
	case *ast.IndexExpr:
		return nodeStartLine(n.Object)
	case *ast.SliceExpr:
		return nodeStartLine(n.Object)
	case *ast.FieldExpr:
		return nodeStartLine(n.Object)
	default:
		return node.Pos().Line
	}
}

func nodeEndLine(node ast.Node) int {
	if node == nil {
		return 0
	}
	switch n := node.(type) {
	case *ast.Block:
		return n.EndPos.Line
	case *ast.FnDecl:
		return n.Body.EndPos.Line
	case *ast.ObjDecl:
		return n.EndPos.Line
	case *ast.EnumDecl:
		return n.EndPos.Line
	case *ast.InterfaceDecl:
		return n.EndPos.Line
	case *ast.TypeAliasDecl:
		return n.EndPos.Line
	case *ast.ImportDecl:
		return n.EndPos.Line
	case *ast.LetStmt:
		return n.EndPos.Line
	case *ast.VarStmt:
		return n.EndPos.Line
	case *ast.ConstStmt:
		return n.EndPos.Line
	case *ast.TupleDestructStmt:
		return n.EndPos.Line
	case *ast.ArrayDestructStmt:
		return n.EndPos.Line
	case *ast.AssignStmt:
		return n.EndPos.Line
	case *ast.MultiAssignStmt:
		return n.EndPos.Line
	case *ast.ReturnStmt:
		return n.EndPos.Line
	case *ast.BreakStmt:
		return n.EndPos.Line
	case *ast.ContinueStmt:
		return n.EndPos.Line
	case *ast.ExprStmt:
		return n.EndPos.Line
	case *ast.IncDecStmt:
		return n.EndPos.Line
	case *ast.IfStmt:
		if n.Else != nil {
			return nodeEndLine(n.Else)
		}
		return n.Body.EndPos.Line
	case *ast.IfExpr:
		return n.EndPos.Line
	case *ast.ForStmt:
		return n.Body.EndPos.Line
	case *ast.ForInStmt:
		return n.Body.EndPos.Line
	case *ast.LoopStmt:
		return n.Body.EndPos.Line
	case *ast.MatchStmt:
		return n.EndPos.Line
	case *ast.MatchExpr:
		return n.EndPos.Line
	case *ast.BinaryExpr:
		return nodeEndLine(n.Right)
	case *ast.UnaryExpr:
		return nodeEndLine(n.Operand)
	case *ast.GroupedExpr:
		return n.EndPos.Line
	case *ast.CallExpr:
		return n.EndPos.Line
	case *ast.IndexExpr:
		return n.EndPos.Line
	case *ast.SliceExpr:
		return n.EndPos.Line
	case *ast.FieldExpr:
		return n.EndPos.Line
	case *ast.TupleLitExpr:
		if n.EndPos.Line > 0 {
			return n.EndPos.Line
		}
		if len(n.Elements) > 0 {
			return nodeEndLine(n.Elements[len(n.Elements)-1])
		}
		return n.TokenPos.Line
	case *ast.StringLitExpr:
		if n.EndLine > 0 {
			return n.EndLine
		}
		return n.TokenPos.Line
	case *ast.InterpStringExpr:
		if n.EndLine > 0 {
			return n.EndLine
		}
		return n.TokenPos.Line
	case *ast.ArrayLitExpr:
		return n.EndPos.Line
	case *ast.HashmapLitExpr:
		return n.EndPos.Line
	case *ast.NamedArgExpr:
		return nodeEndLine(n.Value)
	case *ast.ClosureExpr:
		return nodeEndLine(n.Body)
	default:
		return node.Pos().Line
	}
}
