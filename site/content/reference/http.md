---
title: "HTTP Requests"
weight: 17
---

The `http` module makes it easy to call HTTP and HTTPS URLs with an ergonomic, Python `requests`-inspired API. It supports all standard HTTP methods, JSON serialization and typed decoding, query parameters, form payloads, custom headers, authentication, timeouts, redirects, and reusable stateful clients with cookies.

## Importing

```zenth
import "http";
```

You can also use an alias:

```zenth
import "http" as req;
```

## Quick Start

```zenth
import "http";

fn main() {
    let resp = http.get("https://httpbin.org/get");
    resp.raise_for_status();
    Println("Status: {resp.status}");
    Println(resp.text);
}
```

## HTTP Methods

The `http` module provides functions for every common HTTP method, plus a general `http.request()` function for dynamic or custom methods:

| Function | Description |
|----------|-------------|
| `http.get(url, ...)` | Send an HTTP `GET` request |
| `http.post(url, ...)` | Send an HTTP `POST` request |
| `http.put(url, ...)` | Send an HTTP `PUT` request |
| `http.patch(url, ...)` | Send an HTTP `PATCH` request |
| `http.delete(url, ...)` | Send an HTTP `DELETE` request |
| `http.head(url, ...)` | Send an HTTP `HEAD` request |
| `http.options(url, ...)` | Send an HTTP `OPTIONS` request |
| `http.request(method, url, ...)` | Send a request with any HTTP method string |

```zenth
import "http";

fn main() {
    let r1 = http.get("https://api.example.com/items");
    let r2 = http.post("https://api.example.com/items", json='{"name":"widget"}');
    let r3 = http.put("https://api.example.com/items/1", body="updated");
    let r4 = http.patch("https://api.example.com/items/1", json='{"active":true}');
    let r5 = http.delete("https://api.example.com/items/1");
    let r6 = http.head("https://api.example.com/health");
    let r7 = http.options("https://api.example.com/items");
    let r8 = http.request("PURGE", "https://cdn.example.com/cache");
}
```

## Request Options

All request functions accept optional named arguments in any order:

| Option | Type | Description |
|--------|------|-------------|
| `headers` | `Hashmap(Str, Str)` | Custom HTTP request headers |
| `params` | `Hashmap(Str, Str)` | URL query parameters (URL-encoded and merged with any existing query string) |
| `body` | `Str` | Raw request body string |
| `data` | `Str` or `Hashmap(Str, Str)` | Raw string body, or form-encoded payload (`application/x-www-form-urlencoded`) |
| `json` | `Str`, `obj`, `Hashmap`, `Array`, etc. | JSON payload (automatically serialized and sets `Content-Type: application/json`) |
| `timeout` | `Int` or `Float` | Request timeout in seconds (default: `30`; `0` disables timeout) |
| `auth` | `Tuple(Str, Str)` | HTTP Basic Auth credentials `Tuple(username, password)` |
| `bearer` | `Str` | Sets `Authorization: Bearer <token>` header |
| `follow_redirects` | `Bool` | Whether to follow 3xx redirects (default: `true`) |

> Only one of `body`, `data`, or `json` may be passed per request, and only one of `auth` or `bearer` may be passed per request. These conflicts are caught at compile time.

### Query Parameters

```zenth
var params = Hashmap(Str, Str);
params["q"] = "zenth language";
params["page"] = "2";

let resp = http.get("https://api.example.com/search", params=params);
// Calls: https://api.example.com/search?page=2&q=zenth+language
```

### Custom Headers

```zenth
var headers = Hashmap(Str, Str);
headers["Accept"] = "application/json";
headers["X-API-Key"] = Env("API_KEY");

let resp = http.get("https://api.example.com/data", headers=headers);
```

### JSON Payloads

Pass a Zenth `obj`, `Hashmap`, `Array`, or a raw JSON `Str` to `json=`. Object fields automatically serialize using their exact Zenth field names, and `Content-Type: application/json` is set automatically unless overridden in `headers`:

```zenth
obj CreateUser {
    name: Str;
    email: Str;
    age: Int;
}

fn main() {
    let payload = CreateUser(name="Alice", email="alice@example.com", age=30);
    let resp = http.post("https://api.example.com/users", json=payload);
    Println(resp.status);

    // Or send a raw JSON string using single quotes
    let resp2 = http.post("https://api.example.com/events", json='{"type":"signup"}');
    Println(resp2.status);
}
```

### Form Data & Raw Bodies

Pass a `Hashmap(Str, Str)` to `data=` to send `application/x-www-form-urlencoded` form data, or pass a string to `body=` or `data=` for a raw payload:

```zenth
// Form-encoded POST
var form = Hashmap(Str, Str);
form["username"] = "alice";
form["password"] = "secret";
let r1 = http.post("https://example.com/login", data=form);

// Raw string body with custom Content-Type
var h = Hashmap(Str, Str);
h["Content-Type"] = "text/plain";
let r2 = http.post("https://example.com/notes", body="Hello, world!", headers=h);
```

### Authentication

```zenth
// HTTP Basic Auth
let r1 = http.get("https://api.example.com/private", auth=Tuple("alice", "s3cr3t"));

// Bearer Token Auth
let r2 = http.get("https://api.example.com/me", bearer=Env("API_TOKEN"));
```

### Timeouts and Redirects

```zenth
// 5-second timeout (supports Int or Float seconds)
let r1 = http.get("https://api.example.com/slow", timeout=5);
let r2 = http.get("https://api.example.com/fast", timeout=0.5);

// Inspect a 3xx redirect instead of following it
let r3 = http.get("https://example.com/old-page", follow_redirects=false);
Println("Redirect status: {r3.status}");
Println("Location: {r3.header(\"location\")}");
```

## Working with Responses (`http.Response`)

Every HTTP call returns an `http.Response` value. Network, DNS, and timeout errors do not crash your program — instead they are captured in `resp.error` with `resp.ok == false` and `resp.status == 0`.

### Response Fields

| Field | Type | Description |
|-------|------|-------------|
| `resp.status` | `Int` | HTTP status code (e.g. `200`, `404`), or `0` on transport error |
| `resp.status_text` | `Str` | HTTP status line text (e.g. `"200 OK"`, `"404 Not Found"`) |
| `resp.ok` | `Bool` | `true` when `resp.error == ""` and `200 <= resp.status < 300` |
| `resp.text` | `Str` | Response body as a UTF-8 string |
| `resp.body` | `Str` | Alias for `resp.text` |
| `resp.bytes` | `Array(Byte)` | Raw response body bytes |
| `resp.headers` | `Hashmap(Str, Str)` | Response headers map |
| `resp.url` | `Str` | Final URL after any redirects |
| `resp.error` | `Str` | Transport error message, or `""` if an HTTP response was received |

Printing a response directly displays its status (e.g. `<Response [200]>`).

### Response Methods

#### `resp.header(name)`

Performs a case-insensitive response header lookup, returning `""` if the header is not present:

```zenth
let ct = resp.header("content-type");
let etag = resp.header("ETag");
```

#### `resp.json()` and `resp.json(Type)`

Decode a JSON response body in two ways:

1. **Typed decoding (`resp.json(Type)`)** — unmarshal JSON directly into a Zenth `obj`, `Array(...)`, `Hashmap(...)`, or primitive type:

```zenth
import "http";

obj Todo {
    id: Int;
    title: Str;
    completed: Bool;
}

fn main() {
    let resp = http.get("https://jsonplaceholder.typicode.com/todos/1");
    resp.raise_for_status();

    let todo = resp.json(Todo);
    Println("{todo.id}: {todo.title} (completed={todo.completed})");

    // Decode a JSON array of objects
    let list_resp = http.get("https://jsonplaceholder.typicode.com/todos");
    let todos = list_resp.json(Array(Todo));
    Println("Fetched {Len(todos)} todos");
}
```

2. **Quick untyped map (`resp.json()`)** — decode a JSON object into a `Hashmap(Str, Str)` without declaring an `obj`:

```zenth
let resp = http.get("https://api.example.com/status");
let data = resp.json();
Println("Version: " + data["version"]);
Println("Healthy: " + data["healthy"]);
```

#### `resp.raise_for_status()`

Exits the program with an error message on stderr if `resp.error != ""` or `resp.status >= 400`:

```zenth
let resp = http.get("https://api.example.com/data");
resp.raise_for_status();
Println(resp.text);
```

### Handling Errors Explicitly

```zenth
let resp = http.get("https://api.example.com/health", timeout=3);
if !resp.ok {
    if resp.error != "" {
        Println("Request failed: {resp.error}");
    } else {
        Println("Server returned {resp.status_text}");
    }
    Exit(1);
}
Println("Healthy: {resp.text}");
```

## Reusable Clients (`http.Client`)

Like Python's `requests.Session`, `http.Client` lets you share a `base_url`, default headers, authentication, timeout, connection pool, and automatic cookie jar across multiple requests.

### Creating a Client

All options to `http.Client(...)` are optional named arguments:

| Option | Type | Description |
|--------|------|-------------|
| `base_url` | `Str` | Base URL prepended to relative paths like `"/users"` |
| `headers` | `Hashmap(Str, Str)` | Default headers sent on every request |
| `timeout` | `Int` or `Float` | Default request timeout in seconds (default: `30`) |
| `auth` | `Tuple(Str, Str)` | Default Basic Auth credentials |
| `bearer` | `Str` | Default Bearer token |
| `follow_redirects` | `Bool` | Default redirect behavior (default: `true`) |

### Client Methods & Fields

- `client.get(url, ...)`, `client.post(url, ...)`, `client.put(url, ...)`, `client.patch(url, ...)`, `client.delete(url, ...)`, `client.head(url, ...)`, `client.options(url, ...)`, `client.request(method, url, ...)` — accept the same options as module-level functions; per-request options override client defaults
- `client.set_header(name, value)` — add or update a default header (requires `var` client)
- `client.remove_header(name)` — remove a default header, case-insensitive (requires `var` client)
- `client.base_url` (`Str`) — the configured base URL
- `client.headers` (`Hashmap(Str, Str)`) — the client's default headers

```zenth
import "http";

obj Repo {
    full_name: Str;
    stargazers_count: Int;
}

fn main() {
    var headers = Hashmap(Str, Str);
    headers["Accept"] = "application/vnd.github+json";
    headers["User-Agent"] = "zenth-app";

    let gh = http.Client(
        base_url="https://api.github.com",
        headers=headers,
        bearer=Env("GITHUB_TOKEN"),
        timeout=10,
    );

    let resp = gh.get("/repos/mkaz/zenth");
    resp.raise_for_status();
    let repo = resp.json(Repo);
    Println("{repo.full_name}: {repo.stargazers_count} stars");
}
```

Cookies set by the server via `Set-Cookie` are automatically stored and sent on subsequent requests made with the same `http.Client`.

## Passing `http.Response` and `http.Client` to Functions

Use `http.Response` and `http.Client` (or `alias.Response` / `alias.Client` with an aliased import) in function signatures and generic types:

```zenth
import "http";

fn log_response(resp: http.Response) {
    Println("{resp.url} -> {resp.status} ({Len(resp.bytes)} bytes)");
}

fn fetch_json(client: http.Client, path: Str) -> http.Response {
    return client.get(path, timeout=5);
}
```

## URL Encoding Helpers

```zenth
import "http";

fn main() {
    let encoded = http.url_encode("hello world & more=1");
    Println(encoded);                   // "hello+world+%26+more%3D1"
    Println(http.url_decode(encoded));  // "hello world & more=1"
}
```
