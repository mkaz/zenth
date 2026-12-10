package driver

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func buildAndRunZenth(t *testing.T, src string, args ...string) (string, string, error) {
	t.Helper()
	tmpDir := t.TempDir()
	znPath := filepath.Join(tmpDir, "main.zn")
	binPath := filepath.Join(tmpDir, "app")
	if err := os.WriteFile(znPath, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Build(Options{Input: znPath, Output: binPath}); err != nil {
		t.Fatalf("build failed: %v", err)
	}
	cmd := exec.Command(binPath, args...)
	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	return outBuf.String(), errBuf.String(), err
}

func TestHttpEndToEnd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/echo":
			bodyBytes, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Custom-Resp", "zenth-ok")
			user, pass, hasBasic := r.BasicAuth()
			resp := map[string]interface{}{
				"method":       r.Method,
				"query":        r.URL.RawQuery,
				"body":         string(bodyBytes),
				"content_type": r.Header.Get("Content-Type"),
				"auth":         r.Header.Get("Authorization"),
				"x_test":       r.Header.Get("X-Test"),
				"basic_user":   user,
				"basic_pass":   pass,
				"has_basic":    hasBasic,
			}
			_ = json.NewEncoder(w).Encode(resp)

		case "/users":
			w.Header().Set("Content-Type", "application/json")
			if r.Method == http.MethodPost {
				bodyBytes, _ := io.ReadAll(r.Body)
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write(bodyBytes)
				return
			}
			_, _ = w.Write([]byte(`[{"user_id":1,"name":"Alice","active":true},{"user_id":2,"name":"Bob","active":false}]`))

		case "/redirect":
			http.Redirect(w, r, "/final", http.StatusFound)

		case "/final":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("arrived"))

		case "/set-cookie":
			http.SetCookie(w, &http.Cookie{Name: "session_id", Value: "abc123", Path: "/"})
			_, _ = w.Write([]byte("cookie-set"))

		case "/check-cookie":
			c, err := r.Cookie("session_id")
			if err != nil {
				_, _ = w.Write([]byte("no-cookie"))
				return
			}
			_, _ = w.Write([]byte("cookie=" + c.Value))

		case "/slow":
			time.Sleep(300 * time.Millisecond)
			_, _ = w.Write([]byte("slow-done"))

		case "/fail":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom"))

		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("not found"))
		}
	}))
	defer srv.Close()

	src := fmt.Sprintf(`
import "http";

obj User {
	user_id: Int;
	name: Str;
	active: Bool;
}

obj EchoResp {
	method: Str;
	query: Str;
	body: Str;
	content_type: Str;
	auth: Str;
	x_test: Str;
	basic_user: Str;
	basic_pass: Str;
	has_basic: Bool;
}

fn describe(r: http.Response) -> Str {
	return "{Str(r)} status={r.status} ok={r.ok}";
}

fn main() {
	let base = %q;

	// 1. GET with params (preserving existing query param) and custom headers
	var p = Hashmap(Str, Str);
	p["q"] = "hello world";
	p["page"] = "2";
	var h = Hashmap(Str, Str);
	h["X-Test"] = "from-get";
	let r1 = http.get("{base}/echo?keep=1", params=p, headers=h);
	r1.raise_for_status();
	let e1 = r1.json(EchoResp);
	Println("get_desc=" + describe(r1));
	Println("get_method=" + e1.method);
	Println("get_query=" + e1.query);
	Println("get_header=" + e1.x_test);
	Println("resp_header=" + r1.header("x-custom-resp"));
	Println("bytes_nonzero=" + Str(Len(r1.bytes) > 0));

	// 2. Untyped json() map
	let raw_map = r1.json();
	Println("json_map_method=" + raw_map["method"]);
	Println("json_map_basic=" + raw_map["has_basic"]);

	// 3. POST with obj json payload + typed response decoding
	let new_user = User(user_id=42, name="Zara", active=true);
	let r2 = http.post("{base}/users", json=new_user);
	Println("post_status=" + Str(r2.status));
	Println("post_ok=" + Str(r2.ok));
	let created = r2.json(User);
	Println("created={created.user_id}:{created.name}:{created.active}");

	// 4. GET Array(User)
	let r_list = http.get("{base}/users");
	let users = r_list.json(Array(User));
	Println("users_len=" + Str(Len(users)));
	Println("user0={users[0].user_id}:{users[0].name}:{users[0].active}");
	Println("user1={users[1].user_id}:{users[1].name}:{users[1].active}");

	// 5. POST with raw JSON string
	let r_rawjson = http.post("{base}/echo", json='{"k":"v"}');
	let e_rawjson = r_rawjson.json(EchoResp);
	Println("rawjson_ct=" + e_rawjson.content_type);
	Println("rawjson_body=" + e_rawjson.body);

	// 6. POST with form data (Hashmap)
	var form = Hashmap(Str, Str);
	form["user"] = "alice";
	form["role"] = "admin";
	let r_form = http.post("{base}/echo", data=form);
	let e_form = r_form.json(EchoResp);
	Println("form_ct=" + e_form.content_type);
	Println("form_body=" + e_form.body);

	// 7. PUT with raw body, PATCH, DELETE, HEAD, OPTIONS, custom request()
	let r_put = http.put("{base}/echo", body="hello-put");
	Println("put=" + r_put.json(EchoResp).method + ":" + r_put.json(EchoResp).body);

	let r_patch = http.patch("{base}/echo", data="hello-patch");
	Println("patch=" + r_patch.json(EchoResp).method + ":" + r_patch.json(EchoResp).body);

	let r_del = http.delete("{base}/echo");
	Println("delete=" + r_del.json(EchoResp).method);

	let r_head = http.head("{base}/echo");
	Println("head=" + Str(r_head.status) + ":" + Str(Len(r_head.body)));

	let r_opt = http.options("{base}/echo");
	Println("options=" + r_opt.json(EchoResp).method);

	let r_req = http.request("put", "{base}/echo", body="via-request");
	Println("request=" + r_req.json(EchoResp).method + ":" + r_req.json(EchoResp).body);

	// 8. Basic Auth and Bearer token
	let r_basic = http.get("{base}/echo", auth=Tuple("alice", "s3cr3t"));
	let e_basic = r_basic.json(EchoResp);
	Println("basic={e_basic.basic_user}:{e_basic.basic_pass}:{e_basic.has_basic}");

	let r_bearer = http.get("{base}/echo", bearer="my-jwt-token");
	Println("bearer=" + r_bearer.json(EchoResp).auth);

	// 9. Redirects (follow vs no-follow)
	let r_follow = http.get("{base}/redirect");
	Println("follow={r_follow.status}:{r_follow.text}:{r_follow.url.ends_with(\"/final\")}");

	let r_nofollow = http.get("{base}/redirect", follow_redirects=false);
	Println("nofollow={r_nofollow.status}:{r_nofollow.ok}:{r_nofollow.header(\"location\")}");

	// 10. Timeout error handling (non-fatal)
	let r_timeout = http.get("{base}/slow", timeout=0.05);
	Println("timeout_ok={r_timeout.ok}:status={r_timeout.status}:has_err={r_timeout.error != \"\"}");

	// 11. 404 non-ok handling
	let r_404 = http.get("{base}/missing");
	Println("notfound={r_404.status}:{r_404.ok}:{r_404.error == \"\"}");

	// 12. http.Client with base_url, default headers, set_header/remove_header, bearer, cookies
	var default_h = Hashmap(Str, Str);
	default_h["X-Test"] = "client-default";
	var api = http.Client(base_url=base, headers=default_h, bearer="client-token");

	let rc1 = api.get("/echo");
	let ec1 = rc1.json(EchoResp);
	Println("client1={ec1.x_test}|{ec1.auth}");

	// Per-request header overrides client default
	var override_h = Hashmap(Str, Str);
	override_h["X-Test"] = "per-request";
	let rc2 = api.get("/echo", headers=override_h);
	Println("client2=" + rc2.json(EchoResp).x_test);

	// Dynamic set_header and remove_header
	api.set_header("X-Test", "updated");
	Println("client3=" + api.get("/echo").json(EchoResp).x_test);
	api.remove_header("X-Test");
	Println("client4=" + api.get("/echo").json(EchoResp).x_test + "<end>");

	// Cookie persistence across requests on the same Client
	let c1 = api.get("/set-cookie");
	let c2 = api.get("/check-cookie");
	Println("cookies={c1.text}|{c2.text}");

	// 13. url_encode / url_decode
	let enc = http.url_encode("hello world & more=1");
	let dec = http.url_decode(enc);
	Println("urlencode={enc}|{dec}");
}
`, srv.URL)

	stdout, stderr, err := buildAndRunZenth(t, src)
	if err != nil {
		t.Fatalf("program failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
	}

	expected := []string{
		"get_desc=<Response [200]> status=200 ok=true",
		"get_method=GET",
		"get_query=keep=1&page=2&q=hello+world",
		"get_header=from-get",
		"resp_header=zenth-ok",
		"bytes_nonzero=true",
		"json_map_method=GET",
		"json_map_basic=false",
		"post_status=201",
		"post_ok=true",
		"created=42:Zara:true",
		"users_len=2",
		"user0=1:Alice:true",
		"user1=2:Bob:false",
		"rawjson_ct=application/json",
		`rawjson_body={"k":"v"}`,
		"form_ct=application/x-www-form-urlencoded",
		"form_body=role=admin&user=alice",
		"put=PUT:hello-put",
		"patch=PATCH:hello-patch",
		"delete=DELETE",
		"head=200:0",
		"options=OPTIONS",
		"request=PUT:via-request",
		"basic=alice:s3cr3t:true",
		"bearer=Bearer my-jwt-token",
		"follow=200:arrived:true",
		"nofollow=302:false:/final",
		"timeout_ok=false:status=0:has_err=true",
		"notfound=404:false:true",
		"client1=client-default|Bearer client-token",
		"client2=per-request",
		"client3=updated",
		"client4=<end>",
		"cookies=cookie-set|cookie=abc123",
		"urlencode=hello+world+%26+more%3D1|hello world & more=1",
	}

	for _, want := range expected {
		if !strings.Contains(stdout, want) {
			t.Errorf("expected output to contain %q, got:\n%s", want, stdout)
		}
	}
}

func TestHttpRaiseForStatusFailsOnErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("server exploded"))
	}))
	defer srv.Close()

	src := fmt.Sprintf(`
import "http" as req;

fn main() {
	let r = req.get(%q);
	r.raise_for_status();
	Println("should not reach here");
}
`, srv.URL)

	stdout, stderr, err := buildAndRunZenth(t, src)
	if err == nil {
		t.Fatalf("expected non-zero exit from raise_for_status(), got nil (stdout=%q)", stdout)
	}
	if strings.Contains(stdout, "should not reach here") {
		t.Errorf("program continued after raise_for_status()")
	}
	if !strings.Contains(stderr, "HTTP 500") {
		t.Errorf("expected stderr to mention HTTP 500, got: %q", stderr)
	}
}
