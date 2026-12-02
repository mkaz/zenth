package codegen

import (
	"strings"

	"github.com/mkaz/zenth/pkg/ast"
)

func (g *Generator) genHttpModuleCall(c *ast.CallExpr) {
	switch c.HttpCall {
	case "url_encode":
		g.needsHttpUrlEncode = true
		g.write("zenth_http_url_encode(")
		g.genExpr(c.Args[0])
		g.write(")")
	case "url_decode":
		g.needsHttpUrlDecode = true
		g.write("zenth_http_url_decode(")
		g.genExpr(c.Args[0])
		g.write(")")
	case "Client":
		g.needsHttp = true
		g.write("zenth_http_new_client(")
		g.genHttpClientOptions(c.Args)
		g.write(")")
	case "request":
		g.needsHttp = true
		methodExpr, urlExpr, optArgs := splitHttpRequestArgs(c.Args, true)
		g.write("zenth_http_request(")
		g.genExpr(methodExpr)
		g.write(", ")
		g.genExpr(urlExpr)
		g.write(", ")
		g.genHttpRequestOptions(optArgs)
		g.write(")")
	default:
		// get, post, put, patch, delete, head, options
		g.needsHttp = true
		_, urlExpr, optArgs := splitHttpRequestArgs(c.Args, false)
		g.write("zenth_http_request(")
		g.write(`"` + strings.ToUpper(c.HttpCall) + `"`)
		g.write(", ")
		g.genExpr(urlExpr)
		g.write(", ")
		g.genHttpRequestOptions(optArgs)
		g.write(")")
	}
}

func (g *Generator) genHttpClientCall(c *ast.CallExpr) {
	g.needsHttp = true
	field := c.Callee.(*ast.FieldExpr)
	switch c.HttpClientCall {
	case "set_header":
		g.write("zenth_http_client_set_header(")
		g.genExpr(field.Object)
		g.write(", ")
		g.genExpr(c.Args[0])
		g.write(", ")
		g.genExpr(c.Args[1])
		g.write(")")
	case "remove_header":
		g.write("zenth_http_client_remove_header(")
		g.genExpr(field.Object)
		g.write(", ")
		g.genExpr(c.Args[0])
		g.write(")")
	case "request":
		methodExpr, urlExpr, optArgs := splitHttpRequestArgs(c.Args, true)
		g.write("zenth_http_client_request(")
		g.genExpr(field.Object)
		g.write(", ")
		g.genExpr(methodExpr)
		g.write(", ")
		g.genExpr(urlExpr)
		g.write(", ")
		g.genHttpRequestOptions(optArgs)
		g.write(")")
	default:
		// get, post, put, patch, delete, head, options
		_, urlExpr, optArgs := splitHttpRequestArgs(c.Args, false)
		g.write("zenth_http_client_request(")
		g.genExpr(field.Object)
		g.write(", ")
		g.write(`"` + strings.ToUpper(c.HttpClientCall) + `"`)
		g.write(", ")
		g.genExpr(urlExpr)
		g.write(", ")
		g.genHttpRequestOptions(optArgs)
		g.write(")")
	}
}

func (g *Generator) genHttpRespMethod(c *ast.CallExpr) {
	g.needsHttp = true
	field := c.Callee.(*ast.FieldExpr)
	switch c.HttpRespMethod {
	case "header":
		g.write("zenth_http_header(")
		g.genExpr(field.Object)
		g.write(", ")
		g.genExpr(c.Args[0])
		g.write(")")
	case "raise_for_status":
		g.write("zenth_http_raise_for_status(")
		g.genExpr(field.Object)
		g.write(")")
	case "json":
		if c.HttpJsonGoType == "" {
			g.needsHttpJsonMap = true
			g.write("zenth_http_json_map(")
			g.genExpr(field.Object)
			g.write(")")
		} else {
			g.needsHttpJsonAs = true
			g.write("zenth_http_json_as[")
			g.write(c.HttpJsonGoType)
			g.write("](")
			g.genExpr(field.Object)
			g.write(")")
		}
	}
}

func splitHttpRequestArgs(args []ast.Node, hasMethodArg bool) (methodExpr, urlExpr ast.Node, optArgs []*ast.NamedArgExpr) {
	var posArgs []ast.Node
	for _, arg := range args {
		if na, ok := arg.(*ast.NamedArgExpr); ok {
			if hasMethodArg && na.Name == "method" {
				methodExpr = na.Value
			} else if na.Name == "url" {
				urlExpr = na.Value
			} else {
				optArgs = append(optArgs, na)
			}
		} else {
			posArgs = append(posArgs, arg)
		}
	}
	if hasMethodArg {
		if methodExpr == nil && len(posArgs) >= 1 {
			methodExpr = posArgs[0]
		}
		if urlExpr == nil && len(posArgs) >= 2 {
			urlExpr = posArgs[1]
		}
	} else {
		if urlExpr == nil && len(posArgs) >= 1 {
			urlExpr = posArgs[0]
		}
	}
	return methodExpr, urlExpr, optArgs
}

func (g *Generator) genHttpRequestOptions(optArgs []*ast.NamedArgExpr) {
	g.write("ZenthHttpOptions{")
	for i, na := range optArgs {
		if i > 0 {
			g.write(", ")
		}
		switch na.Name {
		case "headers":
			g.write("Headers: ")
			g.genExpr(na.Value)
		case "params":
			g.write("Params: ")
			g.genExpr(na.Value)
		case "body":
			g.write("HasBody: true, Body: ")
			g.genExpr(na.Value)
		case "data":
			g.write("HasData: true, Data: ")
			g.genExpr(na.Value)
		case "json":
			g.write("HasJson: true, JsonVal: ")
			g.genExpr(na.Value)
		case "timeout":
			g.write("HasTimeout: true, Timeout: float64(")
			g.genExpr(na.Value)
			g.write(")")
		case "auth":
			g.write("Auth: ")
			g.genExpr(na.Value)
		case "bearer":
			g.write("Bearer: ")
			g.genExpr(na.Value)
		case "follow_redirects":
			g.write("HasFollowRedirects: true, FollowRedirects: ")
			g.genExpr(na.Value)
		}
	}
	g.write("}")
}

func (g *Generator) genHttpClientOptions(args []ast.Node) {
	g.write("ZenthHttpClientOptions{")
	first := true
	for _, arg := range args {
		na, ok := arg.(*ast.NamedArgExpr)
		if !ok {
			continue
		}
		if !first {
			g.write(", ")
		}
		first = false
		switch na.Name {
		case "base_url":
			g.write("BaseURL: ")
			g.genExpr(na.Value)
		case "headers":
			g.write("Headers: ")
			g.genExpr(na.Value)
		case "timeout":
			g.write("HasTimeout: true, Timeout: float64(")
			g.genExpr(na.Value)
			g.write(")")
		case "auth":
			g.write("Auth: ")
			g.genExpr(na.Value)
		case "bearer":
			g.write("Bearer: ")
			g.genExpr(na.Value)
		case "follow_redirects":
			g.write("HasFollowRedirects: true, FollowRedirects: ")
			g.genExpr(na.Value)
		}
	}
	g.write("}")
}

func (g *Generator) emitHttpHelpers() {
	if g.needsHttp {
		g.writeln(`type ZenthHttpResponse struct {
	Status      int
	Status_text string
	Ok          bool
	Text        string
	Body        string
	Bytes       []byte
	Headers     map[string]string
	Url         string
	Error       string
	rawHeaders  http.Header
}

func (r *ZenthHttpResponse) String() string {
	if r.Error != "" {
		return fmt.Sprintf("<Response [error: %s]>", r.Error)
	}
	return fmt.Sprintf("<Response [%d]>", r.Status)
}

type ZenthHttpOptions struct {
	Headers            map[string]string
	Params             map[string]string
	HasBody            bool
	Body               string
	HasData            bool
	Data               interface{}
	HasJson            bool
	JsonVal            interface{}
	HasTimeout         bool
	Timeout            float64
	Auth               []interface{}
	Bearer             string
	HasFollowRedirects bool
	FollowRedirects    bool
}

type ZenthHttpClientOptions struct {
	BaseURL            string
	Headers            map[string]string
	HasTimeout         bool
	Timeout            float64
	Auth               []interface{}
	Bearer             string
	HasFollowRedirects bool
	FollowRedirects    bool
}

type ZenthHttpClient struct {
	Base_url        string
	Headers         map[string]string
	timeout         time.Duration
	auth            []interface{}
	bearer          string
	followRedirects bool
	client          *http.Client
}

func zenth_http_new_client(opts ZenthHttpClientOptions) *ZenthHttpClient {
	jar, _ := cookiejar.New(nil)
	timeout := 30 * time.Second
	if opts.HasTimeout {
		if opts.Timeout <= 0 {
			timeout = 0
		} else {
			timeout = time.Duration(opts.Timeout * float64(time.Second))
		}
	}
	follow := true
	if opts.HasFollowRedirects {
		follow = opts.FollowRedirects
	}
	hdrs := make(map[string]string, len(opts.Headers))
	for k, v := range opts.Headers {
		hdrs[k] = v
	}
	return &ZenthHttpClient{
		Base_url:        opts.BaseURL,
		Headers:         hdrs,
		timeout:         timeout,
		auth:            opts.Auth,
		bearer:          opts.Bearer,
		followRedirects: follow,
		client: &http.Client{
			Jar: jar,
		},
	}
}

func zenth_http_client_set_header(c *ZenthHttpClient, name string, value string) {
	if c.Headers == nil {
		c.Headers = map[string]string{}
	}
	for k := range c.Headers {
		if strings.EqualFold(k, name) {
			delete(c.Headers, k)
		}
	}
	c.Headers[name] = value
}

func zenth_http_client_remove_header(c *ZenthHttpClient, name string) {
	for k := range c.Headers {
		if strings.EqualFold(k, name) {
			delete(c.Headers, k)
		}
	}
}

func zenth_http_request(method string, rawURL string, opts ZenthHttpOptions) *ZenthHttpResponse {
	return zenth_http_do(nil, method, rawURL, opts)
}

func zenth_http_client_request(c *ZenthHttpClient, method string, rawURL string, opts ZenthHttpOptions) *ZenthHttpResponse {
	return zenth_http_do(c, method, rawURL, opts)
}

func zenth_http_do(c *ZenthHttpClient, method string, rawURL string, opts ZenthHttpOptions) *ZenthHttpResponse {
	fullURL := rawURL
	if c != nil && c.Base_url != "" {
		lower := strings.ToLower(rawURL)
		if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
			if rawURL == "" {
				fullURL = c.Base_url
			} else if strings.HasPrefix(rawURL, "?") {
				fullURL = c.Base_url + rawURL
			} else {
				fullURL = strings.TrimRight(c.Base_url, "/") + "/" + strings.TrimLeft(rawURL, "/")
			}
		}
	}

	if len(opts.Params) > 0 {
		u, err := url.Parse(fullURL)
		if err != nil {
			return &ZenthHttpResponse{Error: err.Error(), Url: fullURL, Headers: map[string]string{}}
		}
		q := u.Query()
		for k, v := range opts.Params {
			q.Set(k, v)
		}
		u.RawQuery = q.Encode()
		fullURL = u.String()
	}

	var bodyReader io.Reader
	defaultContentType := ""
	if opts.HasBody {
		bodyReader = strings.NewReader(opts.Body)
	} else if opts.HasData {
		switch d := opts.Data.(type) {
		case string:
			bodyReader = strings.NewReader(d)
		case map[string]string:
			form := url.Values{}
			for k, v := range d {
				form.Set(k, v)
			}
			bodyReader = strings.NewReader(form.Encode())
			defaultContentType = "application/x-www-form-urlencoded"
		}
	} else if opts.HasJson {
		switch j := opts.JsonVal.(type) {
		case string:
			bodyReader = strings.NewReader(j)
		default:
			b, err := json.Marshal(j)
			if err != nil {
				return &ZenthHttpResponse{Error: err.Error(), Url: fullURL, Headers: map[string]string{}}
			}
			bodyReader = bytes.NewReader(b)
		}
		defaultContentType = "application/json"
	}

	req, err := http.NewRequest(strings.ToUpper(method), fullURL, bodyReader)
	if err != nil {
		return &ZenthHttpResponse{Error: err.Error(), Url: fullURL, Headers: map[string]string{}}
	}

	if defaultContentType != "" {
		req.Header.Set("Content-Type", defaultContentType)
	}
	if c != nil {
		if len(c.auth) == 2 {
			req.SetBasicAuth(c.auth[0].(string), c.auth[1].(string))
		} else if c.bearer != "" {
			req.Header.Set("Authorization", "Bearer "+c.bearer)
		}
		for k, v := range c.Headers {
			if strings.EqualFold(k, "Host") {
				req.Host = v
			} else {
				req.Header.Set(k, v)
			}
		}
	}
	if len(opts.Auth) == 2 {
		req.SetBasicAuth(opts.Auth[0].(string), opts.Auth[1].(string))
	} else if opts.Bearer != "" {
		req.Header.Set("Authorization", "Bearer "+opts.Bearer)
	}
	for k, v := range opts.Headers {
		if strings.EqualFold(k, "Host") {
			req.Host = v
		} else {
			req.Header.Set(k, v)
		}
	}

	var reqClient http.Client
	timeout := 30 * time.Second
	follow := true
	if c != nil {
		reqClient = *c.client
		timeout = c.timeout
		follow = c.followRedirects
	}
	if opts.HasTimeout {
		if opts.Timeout <= 0 {
			timeout = 0
		} else {
			timeout = time.Duration(opts.Timeout * float64(time.Second))
		}
	}
	if opts.HasFollowRedirects {
		follow = opts.FollowRedirects
	}
	reqClient.Timeout = timeout
	if !follow {
		reqClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		}
	} else {
		reqClient.CheckRedirect = nil
	}

	resp, err := reqClient.Do(req)
	if err != nil {
		return &ZenthHttpResponse{Error: err.Error(), Url: fullURL, Headers: map[string]string{}}
	}
	defer resp.Body.Close()

	hdrs := make(map[string]string, len(resp.Header))
	for k, vals := range resp.Header {
		hdrs[k] = strings.Join(vals, ", ")
	}
	finalURL := fullURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return &ZenthHttpResponse{
			Status:      resp.StatusCode,
			Status_text: resp.Status,
			Headers:     hdrs,
			Url:         finalURL,
			Error:       err.Error(),
			rawHeaders:  resp.Header,
		}
	}

	text := string(data)
	return &ZenthHttpResponse{
		Status:      resp.StatusCode,
		Status_text: resp.Status,
		Ok:          resp.StatusCode >= 200 && resp.StatusCode < 300,
		Text:        text,
		Body:        text,
		Bytes:       data,
		Headers:     hdrs,
		Url:         finalURL,
		rawHeaders:  resp.Header,
	}
}

func zenth_http_header(r *ZenthHttpResponse, name string) string {
	if r.rawHeaders == nil {
		return ""
	}
	vals := r.rawHeaders.Values(name)
	if len(vals) == 0 {
		return ""
	}
	return strings.Join(vals, ", ")
}

func zenth_http_raise_for_status(r *ZenthHttpResponse) {
	if r.Error != "" {
		fmt.Fprintf(os.Stderr, "error: HTTP request failed for %s: %s\n", r.Url, r.Error)
		os.Exit(1)
	}
	if r.Status >= 400 {
		fmt.Fprintf(os.Stderr, "error: HTTP %s for %s\n", r.Status_text, r.Url)
		os.Exit(1)
	}
}
`)
	}

	if g.needsHttpJsonMap {
		g.writeln(`func zenth_http_json_map(r *ZenthHttpResponse) map[string]string {
	if r.Error != "" {
		fmt.Fprintf(os.Stderr, "error: cannot decode JSON from failed request: %s\n", r.Error)
		os.Exit(1)
	}
	var raw map[string]interface{}
	dec := json.NewDecoder(strings.NewReader(r.Body))
	dec.UseNumber()
	if err := dec.Decode(&raw); err != nil {
		fmt.Fprintf(os.Stderr, "error: invalid JSON object response: %v\n", err)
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

	if g.needsHttpJsonAs {
		g.writeln(`func zenth_http_json_as[T any](r *ZenthHttpResponse) T {
	if r.Error != "" {
		fmt.Fprintf(os.Stderr, "error: cannot decode JSON from failed request: %s\n", r.Error)
		os.Exit(1)
	}
	var v T
	if err := json.Unmarshal([]byte(r.Body), &v); err != nil {
		fmt.Fprintf(os.Stderr, "error: cannot decode JSON response: %v\n", err)
		os.Exit(1)
	}
	return v
}
`)
	}

	if g.needsHttpUrlEncode {
		g.writeln(`func zenth_http_url_encode(s string) string {
	return url.QueryEscape(s)
}
`)
	}

	if g.needsHttpUrlDecode {
		g.writeln(`func zenth_http_url_decode(s string) string {
	res, err := url.QueryUnescape(s)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: invalid URL encoding %q: %v\n", s, err)
		os.Exit(1)
	}
	return res
}
`)
	}
}
