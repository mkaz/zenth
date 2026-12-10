package checker

import (
	"github.com/mkaz/zenth/pkg/ast"
)

// analyzeMethodMutations determines which obj methods mutate self (directly or
// transitively) and annotates calls to mutating obj methods for codegen.
func (c *Checker) analyzeMethodMutations(prog *ast.Program) {
	var objDecls []*ast.ObjDecl
	for _, stmt := range prog.Stmts {
		if d, ok := stmt.(*ast.ObjDecl); ok {
			objDecls = append(objDecls, d)
		}
	}

	detectObjMethodMutations(objDecls, c.objs, c.funcs)

	// Annotate all calls to mutating obj methods across the program so codegen
	// can handle non-addressable or map-indexed receivers cleanly.
	walkAST(prog, func(node ast.Node) {
		call, ok := node.(*ast.CallExpr)
		if !ok || call.ResolvedFunc == "" {
			return
		}
		if fi, ok := c.funcs[call.ResolvedFunc]; ok && fi.Receiver != "" && fi.MutatesSelf {
			call.MutatesObjMethod = true
			if fi.Return != nil && !fi.Return.Equals(TypeVoid) {
				call.MutatesObjRetGoType = goTypeName(fi.Return)
			}
		}
	})
}

// detectObjMethodMutations runs a fixed-point analysis over obj method bodies
// to mark methods that mutate self (directly or via calls to other mutating methods).
func detectObjMethodMutations(objDecls []*ast.ObjDecl, objsInfo map[string]*ObjInfo, funcs map[string]*FuncInfo) {
	if len(objDecls) == 0 {
		return
	}

	changed := true
	for changed {
		changed = false
		for _, decl := range objDecls {
			for _, m := range decl.Methods {
				if m.MutatesSelf {
					continue
				}
				if methodBodyMutatesSelf(decl.Name, m.Body, objsInfo, funcs) {
					m.MutatesSelf = true
					if fi, ok := funcs[decl.Name+"."+m.Name]; ok {
						fi.MutatesSelf = true
					}
					changed = true
				}
			}
		}
	}
}

func methodBodyMutatesSelf(ownerObj string, body *ast.Block, objsInfo map[string]*ObjInfo, funcs map[string]*FuncInfo) bool {
	if body == nil {
		return false
	}
	mutates := false
	walkAST(body, func(node ast.Node) {
		if mutates {
			return
		}
		switch n := node.(type) {
		case *ast.AssignStmt:
			if rootIsSelfField(n.Target) {
				mutates = true
			}
		case *ast.MultiAssignStmt:
			for _, t := range n.Targets {
				if rootIsSelfField(t) {
					mutates = true
					return
				}
			}
		case *ast.IncDecStmt:
			if rootIsSelfField(n.Operand) {
				mutates = true
			}
		case *ast.CallExpr:
			field, ok := n.Callee.(*ast.FieldExpr)
			if !ok {
				return
			}
			// Method call directly on self: self.otherMethod(...)
			if isSelfIdent(field.Object) {
				key := n.ResolvedFunc
				if key == "" {
					key = ownerObj + "." + field.Field
				}
				if fi, ok := funcs[key]; ok && fi.MutatesSelf {
					mutates = true
				}
				return
			}
			// Method call on a field/sub-expression rooted at self: self.items.add(...), self.pos.move(...)
			if !rootIsSelfField(field.Object) {
				return
			}
			if n.SliceMethod {
				if isMutatingSliceMethod(field.Field) {
					mutates = true
				}
				return
			}
			if n.HashmapMethod != "" {
				if n.HashmapMethod == "delete" {
					mutates = true
				}
				return
			}
			if n.SetMethod != "" {
				if n.SetMethod == "add" || n.SetMethod == "remove" {
					mutates = true
				}
				return
			}
			if n.ResolvedFunc != "" {
				if fi, ok := funcs[n.ResolvedFunc]; ok && fi.MutatesSelf {
					mutates = true
				}
				return
			}
			// Fallback when Pass 2 has not run (e.g. local module header analysis)
			recvType := resolveSelfFieldChainType(ownerObj, field.Object, objsInfo)
			switch rt := recvType.(type) {
			case *SliceType:
				if isMutatingSliceMethod(field.Field) {
					mutates = true
				}
			case *HashmapType:
				if field.Field == "delete" {
					mutates = true
				}
			case *SetType:
				if field.Field == "add" || field.Field == "remove" {
					mutates = true
				}
			case *ObjType:
				if fi, ok := funcs[rt.Name+"."+field.Field]; ok && fi.MutatesSelf {
					mutates = true
				}
			}
		}
	})
	return mutates
}

func isMutatingSliceMethod(name string) bool {
	switch name {
	case "add", "push", "pop", "insert", "remove", "extend", "rotate":
		return true
	default:
		return false
	}
}

func isSelfIdent(node ast.Node) bool {
	if g, ok := node.(*ast.GroupedExpr); ok {
		return isSelfIdent(g.Expr)
	}
	ident, ok := node.(*ast.IdentExpr)
	return ok && ident.Name == "self"
}

// rootIsSelfField returns true when node accesses a field (or index into a field)
// rooted at `self` (e.g., `self.x`, `self.pos.x`, `self.items[0]`).
func rootIsSelfField(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.FieldExpr:
		if isSelfIdent(n.Object) {
			return true
		}
		return rootIsSelfField(n.Object)
	case *ast.IndexExpr:
		return rootIsSelfField(n.Object)
	case *ast.GroupedExpr:
		return rootIsSelfField(n.Expr)
	default:
		return false
	}
}

func resolveSelfFieldChainType(ownerObj string, node ast.Node, objsInfo map[string]*ObjInfo) ZType {
	switch n := node.(type) {
	case *ast.GroupedExpr:
		return resolveSelfFieldChainType(ownerObj, n.Expr, objsInfo)
	case *ast.IdentExpr:
		if n.Name == "self" {
			if info, ok := objsInfo[ownerObj]; ok {
				return &ObjType{Name: info.Name, Fields: info.Fields}
			}
		}
		return nil
	case *ast.FieldExpr:
		parent := resolveSelfFieldChainType(ownerObj, n.Object, objsInfo)
		if ot, ok := parent.(*ObjType); ok {
			return ot.Fields[n.Field]
		}
		return nil
	case *ast.IndexExpr:
		parent := resolveSelfFieldChainType(ownerObj, n.Object, objsInfo)
		switch pt := parent.(type) {
		case *SliceType:
			return pt.Elem
		case *HashmapType:
			return pt.Value
		}
		return nil
	default:
		return nil
	}
}

func walkAST(node ast.Node, visit func(ast.Node)) {
	if node == nil {
		return
	}
	visit(node)
	switch n := node.(type) {
	case *ast.Program:
		for _, s := range n.Stmts {
			walkAST(s, visit)
		}
	case *ast.FnDecl:
		for _, p := range n.Params {
			walkAST(p.Default, visit)
		}
		walkAST(n.Body, visit)
	case *ast.ObjDecl:
		for _, f := range n.Fields {
			walkAST(f.Default, visit)
		}
		for _, m := range n.Methods {
			walkAST(m, visit)
		}
	case *ast.Block:
		for _, s := range n.Stmts {
			walkAST(s, visit)
		}
	case *ast.LetStmt:
		walkAST(n.Value, visit)
	case *ast.VarStmt:
		walkAST(n.Value, visit)
	case *ast.ConstStmt:
		walkAST(n.Value, visit)
	case *ast.TupleDestructStmt:
		walkAST(n.Value, visit)
	case *ast.ArrayDestructStmt:
		walkAST(n.Value, visit)
	case *ast.AssignStmt:
		walkAST(n.Target, visit)
		walkAST(n.Value, visit)
	case *ast.MultiAssignStmt:
		for _, t := range n.Targets {
			walkAST(t, visit)
		}
		for _, v := range n.Values {
			walkAST(v, visit)
		}
	case *ast.ReturnStmt:
		walkAST(n.Value, visit)
	case *ast.IfStmt:
		walkAST(n.Condition, visit)
		walkAST(n.Body, visit)
		walkAST(n.Else, visit)
	case *ast.IfExpr:
		walkAST(n.Condition, visit)
		walkAST(n.Then, visit)
		walkAST(n.Else, visit)
	case *ast.ForStmt:
		walkAST(n.Init, visit)
		walkAST(n.Condition, visit)
		walkAST(n.Post, visit)
		walkAST(n.Body, visit)
	case *ast.ForInStmt:
		walkAST(n.Iterable, visit)
		walkAST(n.Body, visit)
	case *ast.LoopStmt:
		walkAST(n.Count, visit)
		walkAST(n.Body, visit)
	case *ast.MatchStmt:
		walkAST(n.Subject, visit)
		for _, arm := range n.Arms {
			walkAST(arm.Pattern, visit)
			walkAST(arm.Body, visit)
		}
	case *ast.MatchExpr:
		walkAST(n.Subject, visit)
		for _, arm := range n.Arms {
			walkAST(arm.Pattern, visit)
			walkAST(arm.Value, visit)
		}
	case *ast.ExprStmt:
		walkAST(n.Expr, visit)
	case *ast.IncDecStmt:
		walkAST(n.Operand, visit)
	case *ast.BinaryExpr:
		walkAST(n.Left, visit)
		walkAST(n.Right, visit)
	case *ast.UnaryExpr:
		walkAST(n.Operand, visit)
	case *ast.GroupedExpr:
		walkAST(n.Expr, visit)
	case *ast.CallExpr:
		walkAST(n.Callee, visit)
		for _, a := range n.Args {
			walkAST(a, visit)
		}
	case *ast.IndexExpr:
		walkAST(n.Object, visit)
		walkAST(n.Index, visit)
	case *ast.SliceExpr:
		walkAST(n.Object, visit)
		walkAST(n.Low, visit)
		walkAST(n.High, visit)
	case *ast.FieldExpr:
		walkAST(n.Object, visit)
	case *ast.TupleLitExpr:
		for _, e := range n.Elements {
			walkAST(e, visit)
		}
	case *ast.ArrayLitExpr:
		for _, e := range n.Elements {
			walkAST(e, visit)
		}
	case *ast.HashmapLitExpr:
		for _, e := range n.Entries {
			walkAST(e.Key, visit)
			walkAST(e.Value, visit)
		}
	case *ast.NamedArgExpr:
		walkAST(n.Value, visit)
	case *ast.InterpStringExpr:
		for _, p := range n.Parts {
			if p.IsExpr {
				walkAST(p.Expr, visit)
			}
		}
	case *ast.ClosureExpr:
		walkAST(n.Body, visit)
	}
}
