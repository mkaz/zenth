package codegen

import "testing"

func TestHttpGetCodegen(t *testing.T) {
	src := `
import "http";

fn main() {
	let resp = http.get("https://example.com", timeout=5);
	Println(resp.status);
	Println(resp.text);
}
`
	out := generate(t, src)
	assertContains(t, out, `"net/http"`)
	assertNotContains(t, out, "\t\"http\"\n")
	assertContains(t, out, `type ZenthHttpResponse struct`)
	assertContains(t, out, `zenth_http_request("GET", "https://example.com", ZenthHttpOptions{HasTimeout: true, Timeout: float64(5)})`)
	assertContains(t, out, `resp.Status`)
	assertContains(t, out, `resp.Text`)
}

func TestHttpJsonTypedCodegen(t *testing.T) {
	src := `
import "http";

obj Item {
	item_id: Int;
	title: Str;
}

fn main() {
	let resp = http.post("https://example.com/items", json=Item(item_id=1, title="test"));
	let item = resp.json(Item);
	let raw = resp.json();
	Println(item.title);
	Println(raw["title"]);
}
`
	out := generate(t, src)
	assertContains(t, out, "Item_id int `json:\"item_id\"`")
	assertContains(t, out, "Title string `json:\"title\"`")
	assertContains(t, out, `zenth_http_json_as[*Item](resp)`)
	assertContains(t, out, `zenth_http_json_map(resp)`)
}

func TestHttpClientAndAliasCodegen(t *testing.T) {
	src := `
import "http" as req;

fn fetch(c: req.Client) -> req.Response {
	return c.get("/users");
}

fn main() {
	let c = req.Client(base_url="https://api.example.com", bearer="secret");
	c.set_header("X-App", "zenth");
	let r = fetch(c);
	r.raise_for_status();
	Println(r.header("content-type"));
}
`
	out := generate(t, src)
	assertContains(t, out, `func fetch(c *ZenthHttpClient) *ZenthHttpResponse`)
	assertContains(t, out, `zenth_http_new_client(ZenthHttpClientOptions{BaseURL: "https://api.example.com", Bearer: "secret"})`)
	assertContains(t, out, `zenth_http_client_set_header(c, "X-App", "zenth")`)
	assertContains(t, out, `zenth_http_client_request(c, "GET", "/users", ZenthHttpOptions{})`)
	assertContains(t, out, `zenth_http_raise_for_status(r)`)
	assertContains(t, out, `zenth_http_header(r, "content-type")`)
}

func TestHttpUrlEncodeDecodeCodegen(t *testing.T) {
	src := `
import "http";

fn main() {
	let e = http.url_encode("a b&c");
	let d = http.url_decode(e);
	Println(d);
}
`
	out := generate(t, src)
	assertContains(t, out, `"net/url"`)
	assertNotContains(t, out, `"net/http"`)
	assertContains(t, out, `zenth_http_url_encode("a b&c")`)
	assertContains(t, out, `zenth_http_url_decode(e)`)
}
