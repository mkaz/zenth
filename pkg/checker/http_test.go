package checker

import (
	"strings"
	"testing"

	"github.com/mkaz/zenth/pkg/lexer"
	"github.com/mkaz/zenth/pkg/parser"
)

func checkHttpSrc(src string) error {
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
	ch := New()
	return ch.Check(prog)
}

func TestHttpCheckerValid(t *testing.T) {
	src := `
import "http";

obj User {
	id: Int;
	name: Str;
}

fn summarize(resp: http.Response) -> Str {
	return "{resp.status} {resp.status_text} ok={resp.ok} url={resp.url} err={resp.error}";
}

fn use_client(c: http.Client) -> http.Response {
	return c.get("/ping");
}

fn main() {
	var h = Hashmap(Str, Str);
	h["Accept"] = "application/json";

	var q = Hashmap(Str, Str);
	q["page"] = "1";

	let r1 = http.get("https://example.com", headers=h, params=q, timeout=5);
	let r2 = http.post("https://example.com/users", json=User(id=1, name="Alice"), bearer="tok", timeout=2.5);
	let r3 = http.put("https://example.com/users/1", body="raw", auth=Tuple("u", "p"));
	let r4 = http.patch("https://example.com/users/1", data=q, follow_redirects=false);
	let r5 = http.delete("https://example.com/users/1");
	let r6 = http.head("https://example.com/health");
	let r7 = http.options("https://example.com");
	let r8 = http.request("POST", "https://example.com", data="plain");
	let r9 = http.request(method="GET", url="https://example.com");

	Println(summarize(r1));
	Println(r1.text);
	Println(r1.body);
	Println(Len(r1.bytes));
	Println(r1.header("content-type"));
	Println(r1.headers["Content-Type"]);
	r1.raise_for_status();

	let m = r2.json();
	Println(m["name"]);
	let u = r2.json(User);
	Println(u.name);
	let users = r2.json(Array(User));
	Println(Len(users));
	let counts = r2.json(Hashmap(Str, Int));
	Println(counts["a"]);

	var client = http.Client(base_url="https://example.com", headers=h, timeout=10, bearer="tok", follow_redirects=true);
	client.set_header("X-Test", "1");
	client.remove_header("X-Test");
	Println(client.base_url);
	Println(Len(client.headers));
	let rc = use_client(client);
	Println(rc.status);

	let enc = http.url_encode("hello world");
	let dec = http.url_decode(enc);
	Println(dec);

	let resps: Array(http.Response) = [r3, r4, r5, r6, r7, r8, r9];
	Println(Len(resps));
}
`
	if err := checkHttpSrc(src); err != nil {
		t.Fatalf("expected valid http program, got error: %v", err)
	}
}

func TestHttpCheckerAlias(t *testing.T) {
	src := `
import "http" as req;

fn inspect(r: req.Response) -> Int {
	return r.status;
}

fn main() {
	let c: req.Client = req.Client(base_url="https://example.com");
	let r = c.get("/items");
	let r2 = req.get("https://example.com");
	Println(inspect(r));
	Println(inspect(r2));
}
`
	if err := checkHttpSrc(src); err != nil {
		t.Fatalf("expected valid aliased http program, got error: %v", err)
	}
}

func TestHttpCheckerErrors(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		wantErr string
	}{
		{
			name:    "without import",
			src:     `fn main() { let r = http.get("https://example.com"); }`,
			wantErr: "undefined identifier: http",
		},
		{
			name:    "unknown function",
			src:     `import "http"; fn main() { let r = http.fetch("https://example.com"); }`,
			wantErr: "has no function 'fetch'",
		},
		{
			name:    "missing url",
			src:     `import "http"; fn main() { let r = http.get(); }`,
			wantErr: "requires a url argument",
		},
		{
			name:    "bad url type",
			src:     `import "http"; fn main() { let r = http.get(123); }`,
			wantErr: "url must be Str",
		},
		{
			name:    "request missing url",
			src:     `import "http"; fn main() { let r = http.request("GET"); }`,
			wantErr: "requires a url argument",
		},
		{
			name:    "bad headers type",
			src:     `import "http"; fn main() { let r = http.get("https://example.com", headers="bad"); }`,
			wantErr: "headers must be Hashmap(Str, Str)",
		},
		{
			name:    "bad params type",
			src:     `import "http"; fn main() { var p = Hashmap(Str, Int); let r = http.get("https://example.com", params=p); }`,
			wantErr: "params must be Hashmap(Str, Str)",
		},
		{
			name:    "bad body type",
			src:     `import "http"; fn main() { let r = http.post("https://example.com", body=42); }`,
			wantErr: "body must be Str",
		},
		{
			name:    "bad data type",
			src:     `import "http"; fn main() { let r = http.post("https://example.com", data=42); }`,
			wantErr: "data must be Str or Hashmap(Str, Str)",
		},
		{
			name:    "conflicting body and json",
			src:     `import "http"; fn main() { let r = http.post("https://example.com", body="a", json="b"); }`,
			wantErr: "cannot specify both 'body' and 'json'",
		},
		{
			name:    "conflicting data and json",
			src:     `import "http"; fn main() { let r = http.post("https://example.com", data="a", json="b"); }`,
			wantErr: "cannot specify both 'data' and 'json'",
		},
		{
			name:    "conflicting auth and bearer",
			src:     `import "http"; fn main() { let r = http.get("https://example.com", auth=Tuple("u", "p"), bearer="t"); }`,
			wantErr: "cannot specify both 'auth' and 'bearer'",
		},
		{
			name:    "bad auth type",
			src:     `import "http"; fn main() { let r = http.get("https://example.com", auth=Tuple("u", 1)); }`,
			wantErr: "auth must be Tuple(Str, Str)",
		},
		{
			name:    "bad timeout type",
			src:     `import "http"; fn main() { let r = http.get("https://example.com", timeout="5s"); }`,
			wantErr: "timeout must be Int or Float",
		},
		{
			name:    "bad follow_redirects type",
			src:     `import "http"; fn main() { let r = http.get("https://example.com", follow_redirects=1); }`,
			wantErr: "follow_redirects must be Bool",
		},
		{
			name:    "unknown option",
			src:     `import "http"; fn main() { let r = http.get("https://example.com", bogus=1); }`,
			wantErr: "unknown option 'bogus'",
		},
		{
			name:    "duplicate option",
			src:     `import "http"; fn main() { let r = http.get("https://example.com", timeout=1, timeout=2); }`,
			wantErr: "duplicate argument 'timeout'",
		},
		{
			name:    "client positional arg",
			src:     `import "http"; fn main() { let c = http.Client("https://example.com"); }`,
			wantErr: "only accepts named arguments",
		},
		{
			name:    "response unknown field",
			src:     `import "http"; fn main() { let r = http.get("https://example.com"); Println(r.code); }`,
			wantErr: "http.Response has no field 'code'",
		},
		{
			name:    "response unknown method",
			src:     `import "http"; fn main() { let r = http.get("https://example.com"); r.close(); }`,
			wantErr: "http.Response has no method 'close'",
		},
		{
			name:    "client unknown method",
			src:     `import "http"; fn main() { let c = http.Client(); c.close(); }`,
			wantErr: "http.Client has no method 'close'",
		},
		{
			name:    "bad json target arg",
			src:     `import "http"; fn main() { let r = http.get("https://example.com"); let x = r.json(123); }`,
			wantErr: "type arguments must be type names",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := checkHttpSrc(tc.src)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("expected error containing %q, got: %v", tc.wantErr, err)
			}
		})
	}
}
