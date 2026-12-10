package checker

import "github.com/mkaz/zenth/pkg/ast"

func isStrStrHashmap(t ZType) bool {
	hm, ok := t.(*HashmapType)
	return ok && hm.Key.Equals(TypeStr) && hm.Value.Equals(TypeStr)
}

func isStrStrTuple(t ZType) bool {
	tt, ok := t.(*TupleType)
	return ok && len(tt.Elems) == 2 && tt.Elems[0].Equals(TypeStr) && tt.Elems[1].Equals(TypeStr)
}

func (c *Checker) checkHttpModuleCall(e *ast.CallExpr, modName, fnName string) ZType {
	switch fnName {
	case "get", "post", "put", "patch", "delete", "head", "options":
		c.checkHttpRequestArgs(e, modName+"."+fnName, false)
		e.HttpCall = fnName
		return TypeHttpResponse
	case "request":
		c.checkHttpRequestArgs(e, modName+".request", true)
		e.HttpCall = "request"
		return TypeHttpResponse
	case "Client":
		c.checkHttpClientConstructor(e, modName+".Client")
		e.HttpCall = "Client"
		return TypeHttpClient
	case "url_encode", "url_decode":
		if len(e.Args) != 1 {
			c.errorf(e.Pos(), "%s.%s() takes exactly 1 argument, got %d", modName, fnName, len(e.Args))
			return TypeStr
		}
		if named, ok := e.Args[0].(*ast.NamedArgExpr); ok {
			c.errorf(named.Pos(), "%s.%s() does not accept named argument '%s'", modName, fnName, named.Name)
			c.checkNode(named.Value)
			return TypeStr
		}
		argType := c.checkNode(e.Args[0])
		if !argType.Equals(TypeStr) {
			c.errorf(e.Args[0].Pos(), "%s.%s() argument must be Str, got %s", modName, fnName, argType)
		}
		e.HttpCall = fnName
		return TypeStr
	default:
		for _, arg := range e.Args {
			if named, ok := arg.(*ast.NamedArgExpr); ok {
				c.checkNode(named.Value)
			} else {
				c.checkNode(arg)
			}
		}
		c.errorf(e.Pos(), "module %s has no function '%s' (available: get, post, put, patch, delete, head, options, request, Client, url_encode, url_decode)", modName, fnName)
		return TypeVoid
	}
}

func (c *Checker) checkHttpRequestArgs(e *ast.CallExpr, label string, hasMethodArg bool) {
	var posArgs []ast.Node
	var namedArgs []*ast.NamedArgExpr
	seenNamed := false
	for _, arg := range e.Args {
		if na, ok := arg.(*ast.NamedArgExpr); ok {
			seenNamed = true
			namedArgs = append(namedArgs, na)
		} else {
			if seenNamed {
				c.errorf(arg.Pos(), "%s() positional argument cannot follow named argument", label)
			}
			posArgs = append(posArgs, arg)
		}
	}

	maxPos := 1
	if hasMethodArg {
		maxPos = 2
	}
	if len(posArgs) > maxPos {
		c.errorf(e.Pos(), "%s() takes at most %d positional argument(s), got %d", label, maxPos, len(posArgs))
	}

	hasMethod := false
	hasURL := false
	if hasMethodArg {
		if len(posArgs) >= 1 {
			hasMethod = true
			mt := c.checkNode(posArgs[0])
			if !mt.Equals(TypeStr) {
				c.errorf(posArgs[0].Pos(), "%s() method must be Str, got %s", label, mt)
			}
		}
		if len(posArgs) >= 2 {
			hasURL = true
			ut := c.checkNode(posArgs[1])
			if !ut.Equals(TypeStr) {
				c.errorf(posArgs[1].Pos(), "%s() url must be Str, got %s", label, ut)
			}
		}
	} else {
		if len(posArgs) >= 1 {
			hasURL = true
			ut := c.checkNode(posArgs[0])
			if !ut.Equals(TypeStr) {
				c.errorf(posArgs[0].Pos(), "%s() url must be Str, got %s", label, ut)
			}
		}
	}
	for i := maxPos; i < len(posArgs); i++ {
		c.checkNode(posArgs[i])
	}

	seen := make(map[string]bool)
	payloadKind := ""
	authKind := ""

	for _, na := range namedArgs {
		if seen[na.Name] {
			c.errorf(na.Pos(), "%s() duplicate argument '%s'", label, na.Name)
			c.checkNode(na.Value)
			continue
		}
		seen[na.Name] = true
		valType := c.checkNode(na.Value)

		switch na.Name {
		case "method":
			if !hasMethodArg {
				c.errorf(na.Pos(), "%s() unknown option 'method' (use http.request() for custom methods)", label)
				continue
			}
			if hasMethod {
				c.errorf(na.Pos(), "%s() got multiple values for argument 'method'", label)
			}
			hasMethod = true
			if !valType.Equals(TypeStr) {
				c.errorf(na.Value.Pos(), "%s() method must be Str, got %s", label, valType)
			}
		case "url":
			if hasURL {
				c.errorf(na.Pos(), "%s() got multiple values for argument 'url'", label)
			}
			hasURL = true
			if !valType.Equals(TypeStr) {
				c.errorf(na.Value.Pos(), "%s() url must be Str, got %s", label, valType)
			}
		case "headers":
			if !isStrStrHashmap(valType) {
				c.errorf(na.Value.Pos(), "%s() headers must be Hashmap(Str, Str), got %s", label, valType)
			}
		case "params":
			if !isStrStrHashmap(valType) {
				c.errorf(na.Value.Pos(), "%s() params must be Hashmap(Str, Str), got %s", label, valType)
			}
		case "body":
			if payloadKind != "" {
				c.errorf(na.Pos(), "%s() cannot specify both '%s' and 'body'", label, payloadKind)
			}
			payloadKind = "body"
			if !valType.Equals(TypeStr) {
				c.errorf(na.Value.Pos(), "%s() body must be Str, got %s", label, valType)
			}
		case "data":
			if payloadKind != "" {
				c.errorf(na.Pos(), "%s() cannot specify both '%s' and 'data'", label, payloadKind)
			}
			payloadKind = "data"
			if !valType.Equals(TypeStr) && !isStrStrHashmap(valType) {
				c.errorf(na.Value.Pos(), "%s() data must be Str or Hashmap(Str, Str), got %s", label, valType)
			}
		case "json":
			if payloadKind != "" {
				c.errorf(na.Pos(), "%s() cannot specify both '%s' and 'json'", label, payloadKind)
			}
			payloadKind = "json"
			if valType.Equals(TypeVoid) {
				c.errorf(na.Value.Pos(), "%s() json payload cannot be void", label)
			}
		case "timeout":
			if !IsNumeric(valType) {
				c.errorf(na.Value.Pos(), "%s() timeout must be Int or Float (seconds), got %s", label, valType)
			}
		case "auth":
			if authKind != "" {
				c.errorf(na.Pos(), "%s() cannot specify both '%s' and 'auth'", label, authKind)
			}
			authKind = "auth"
			if !isStrStrTuple(valType) {
				c.errorf(na.Value.Pos(), "%s() auth must be Tuple(Str, Str), got %s", label, valType)
			}
		case "bearer":
			if authKind != "" {
				c.errorf(na.Pos(), "%s() cannot specify both '%s' and 'bearer'", label, authKind)
			}
			authKind = "bearer"
			if !valType.Equals(TypeStr) {
				c.errorf(na.Value.Pos(), "%s() bearer must be Str, got %s", label, valType)
			}
		case "follow_redirects":
			if !valType.Equals(TypeBool) {
				c.errorf(na.Value.Pos(), "%s() follow_redirects must be Bool, got %s", label, valType)
			}
		default:
			c.errorf(na.Pos(), "%s() unknown option '%s' (available: headers, params, body, data, json, timeout, auth, bearer, follow_redirects)", label, na.Name)
		}
	}

	if hasMethodArg && !hasMethod {
		c.errorf(e.Pos(), "%s() requires a method argument", label)
	}
	if !hasURL {
		c.errorf(e.Pos(), "%s() requires a url argument", label)
	}
}

func (c *Checker) checkHttpClientConstructor(e *ast.CallExpr, label string) {
	seen := make(map[string]bool)
	authKind := ""

	for _, arg := range e.Args {
		na, ok := arg.(*ast.NamedArgExpr)
		if !ok {
			c.errorf(arg.Pos(), "%s() only accepts named arguments (base_url, headers, timeout, auth, bearer, follow_redirects)", label)
			c.checkNode(arg)
			continue
		}
		if seen[na.Name] {
			c.errorf(na.Pos(), "%s() duplicate argument '%s'", label, na.Name)
			c.checkNode(na.Value)
			continue
		}
		seen[na.Name] = true
		valType := c.checkNode(na.Value)

		switch na.Name {
		case "base_url":
			if !valType.Equals(TypeStr) {
				c.errorf(na.Value.Pos(), "%s() base_url must be Str, got %s", label, valType)
			}
		case "headers":
			if !isStrStrHashmap(valType) {
				c.errorf(na.Value.Pos(), "%s() headers must be Hashmap(Str, Str), got %s", label, valType)
			}
		case "timeout":
			if !IsNumeric(valType) {
				c.errorf(na.Value.Pos(), "%s() timeout must be Int or Float (seconds), got %s", label, valType)
			}
		case "auth":
			if authKind != "" {
				c.errorf(na.Pos(), "%s() cannot specify both '%s' and 'auth'", label, authKind)
			}
			authKind = "auth"
			if !isStrStrTuple(valType) {
				c.errorf(na.Value.Pos(), "%s() auth must be Tuple(Str, Str), got %s", label, valType)
			}
		case "bearer":
			if authKind != "" {
				c.errorf(na.Pos(), "%s() cannot specify both '%s' and 'bearer'", label, authKind)
			}
			authKind = "bearer"
			if !valType.Equals(TypeStr) {
				c.errorf(na.Value.Pos(), "%s() bearer must be Str, got %s", label, valType)
			}
		case "follow_redirects":
			if !valType.Equals(TypeBool) {
				c.errorf(na.Value.Pos(), "%s() follow_redirects must be Bool, got %s", label, valType)
			}
		default:
			c.errorf(na.Pos(), "%s() unknown option '%s' (available: base_url, headers, timeout, auth, bearer, follow_redirects)", label, na.Name)
		}
	}
}

func (c *Checker) checkHttpClientMethod(e *ast.CallExpr, method string) ZType {
	switch method {
	case "get", "post", "put", "patch", "delete", "head", "options":
		c.checkHttpRequestArgs(e, "http.Client."+method, false)
		e.HttpClientCall = method
		return TypeHttpResponse
	case "request":
		c.checkHttpRequestArgs(e, "http.Client.request", true)
		e.HttpClientCall = "request"
		return TypeHttpResponse
	case "set_header":
		if field, ok := e.Callee.(*ast.FieldExpr); ok {
			c.checkMutatingMethod(e.Pos(), field.Object, method)
		}
		if len(e.Args) != 2 {
			c.errorf(e.Pos(), "set_header() takes exactly 2 arguments (name, value), got %d", len(e.Args))
			return TypeVoid
		}
		for i, arg := range e.Args {
			if named, ok := arg.(*ast.NamedArgExpr); ok {
				c.errorf(named.Pos(), "set_header() does not accept named argument '%s'", named.Name)
				c.checkNode(named.Value)
				continue
			}
			at := c.checkNode(arg)
			if !at.Equals(TypeStr) {
				c.errorf(arg.Pos(), "set_header() argument %d must be Str, got %s", i+1, at)
			}
		}
		e.HttpClientCall = "set_header"
		return TypeVoid
	case "remove_header":
		if field, ok := e.Callee.(*ast.FieldExpr); ok {
			c.checkMutatingMethod(e.Pos(), field.Object, method)
		}
		if len(e.Args) != 1 {
			c.errorf(e.Pos(), "remove_header() takes exactly 1 argument (name), got %d", len(e.Args))
			return TypeVoid
		}
		if named, ok := e.Args[0].(*ast.NamedArgExpr); ok {
			c.errorf(named.Pos(), "remove_header() does not accept named argument '%s'", named.Name)
			c.checkNode(named.Value)
			return TypeVoid
		}
		at := c.checkNode(e.Args[0])
		if !at.Equals(TypeStr) {
			c.errorf(e.Args[0].Pos(), "remove_header() argument must be Str, got %s", at)
		}
		e.HttpClientCall = "remove_header"
		return TypeVoid
	default:
		for _, arg := range e.Args {
			if named, ok := arg.(*ast.NamedArgExpr); ok {
				c.checkNode(named.Value)
			} else {
				c.checkNode(arg)
			}
		}
		c.errorf(e.Pos(), "http.Client has no method '%s' (available: get, post, put, patch, delete, head, options, request, set_header, remove_header)", method)
		return TypeVoid
	}
}

func (c *Checker) checkHttpResponseMethod(e *ast.CallExpr, method string) ZType {
	switch method {
	case "header":
		if len(e.Args) != 1 {
			c.errorf(e.Pos(), "header() takes exactly 1 argument (name), got %d", len(e.Args))
			return TypeStr
		}
		if named, ok := e.Args[0].(*ast.NamedArgExpr); ok {
			c.errorf(named.Pos(), "header() does not accept named argument '%s'", named.Name)
			c.checkNode(named.Value)
			return TypeStr
		}
		at := c.checkNode(e.Args[0])
		if !at.Equals(TypeStr) {
			c.errorf(e.Args[0].Pos(), "header() argument must be Str, got %s", at)
		}
		e.HttpRespMethod = "header"
		return TypeStr
	case "json":
		if len(e.Args) == 0 {
			e.HttpRespMethod = "json"
			return &HashmapType{Key: TypeStr, Value: TypeStr}
		}
		if len(e.Args) == 1 {
			targetType := c.resolveTypeRefArg(e.Args[0])
			if targetType == nil {
				return TypeVoid
			}
			e.HttpRespMethod = "json"
			e.HttpJsonGoType = goTypeName(targetType)
			return targetType
		}
		c.errorf(e.Pos(), "json() takes 0 or 1 arguments, got %d", len(e.Args))
		return TypeVoid
	case "raise_for_status":
		if len(e.Args) != 0 {
			c.errorf(e.Pos(), "raise_for_status() takes no arguments, got %d", len(e.Args))
		}
		e.HttpRespMethod = "raise_for_status"
		return TypeVoid
	default:
		for _, arg := range e.Args {
			if named, ok := arg.(*ast.NamedArgExpr); ok {
				c.checkNode(named.Value)
			} else {
				c.checkNode(arg)
			}
		}
		c.errorf(e.Pos(), "http.Response has no method '%s' (available: header, json, raise_for_status)", method)
		return TypeVoid
	}
}

func (c *Checker) checkHttpResponseField(e *ast.FieldExpr) ZType {
	switch e.Field {
	case "status":
		return TypeInt
	case "status_text":
		return TypeStr
	case "ok":
		return TypeBool
	case "text", "body":
		return TypeStr
	case "bytes":
		return &SliceType{Elem: TypeByte}
	case "headers":
		return &HashmapType{Key: TypeStr, Value: TypeStr}
	case "url":
		return TypeStr
	case "error":
		return TypeStr
	default:
		c.errorf(e.Pos(), "http.Response has no field '%s' (available: status, status_text, ok, text, body, bytes, headers, url, error)", e.Field)
		return TypeVoid
	}
}

func (c *Checker) checkHttpClientField(e *ast.FieldExpr) ZType {
	switch e.Field {
	case "base_url":
		return TypeStr
	case "headers":
		return &HashmapType{Key: TypeStr, Value: TypeStr}
	default:
		c.errorf(e.Pos(), "http.Client has no field '%s' (available: base_url, headers)", e.Field)
		return TypeVoid
	}
}
