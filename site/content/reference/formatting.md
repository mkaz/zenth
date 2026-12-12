---
title: "Formatting"
weight: 18
---

Zenth includes a built-in code formatter, `zenth fmt`, inspired by `go fmt` and Python's PEP 8 conventions. It enforces a single canonical style across all `.zn` files so teams never have to argue about whitespace, alignment, or import ordering.

## Usage

Format a single file in-place:

```sh
zenth fmt main.zn
```

Format all `.zn` files in a directory recursively (skipping hidden directories such as `.git`):

```sh
zenth fmt src/
```

Format all `.zn` files under the current directory (default when no paths are given):

```sh
zenth fmt
```

When formatting in-place, `zenth fmt` prints the path of each file it modifies and leaves already-formatted files untouched.

### Flags

| Flag | Description |
| --- | --- |
| `--check` | Check whether files are formatted without modifying them. Prints unformatted file paths and exits with a non-zero status if any file differs (useful in CI). |
| `--diff` | Print a unified diff of formatting changes without modifying files. Can be combined with `--check` to show diffs and exit non-zero. |
| `--stdout` | Print the formatted source to standard output instead of overwriting files. |

### Formatting from Standard Input

Pass `-` to read Zenth source from stdin and print the formatted result to stdout (useful for editor integrations such as Vim's `formatprg`):

```sh
cat main.zn | zenth fmt -
```

### CI Example

Verify all `.zn` files in a repository are formatted:

```sh
zenth fmt --check --diff .
```

## Formatting Rules

### Indentation and Whitespace

- **4 spaces** per indentation level — tabs are never used.
- **No trailing whitespace** on code lines, and a single trailing newline at end of file.
- **Single space** around binary operators (`+`, `-`, `*`, `/`, `==`, `!=`, `&&`, `||`, `in`, `not in`), assignment operators (`=`, `+=`, `-=`, `*=`, `/=`), arrows (`->`, `=>`), and before opening braces (`{`).
- **No space** after unary operators (`!ok`, `-x`), before postfix `++`/`--` (`i++`), before commas or semicolons, or inside parentheses/brackets (`foo(a, b)`, `[1, 2, 3]`).
- **Single space after colons** in type annotations (`x: Int`) and hashmap literals (`{"a": 1}`), and **no spaces** around `:` in slice expressions (`s[1:3]`).
- **Single space** around `=` everywhere: assignments (`x = 1`), default parameters (`b: Int = 0`), `obj` field defaults (`port: Int = 8080;`), named arguments (`Point(x = 1, y = 2)`), and named tuples (`(key = "x", value = 42)`).

Before:

```zenth
fn add(a:Int,b:Int=0)->Int{
	return a+b;
}
fn main(){
	let res=add(a=1,b=2);
	Println(res);
}
```

After:

```zenth
fn add(a: Int, b: Int = 0) -> Int {
    return a + b;
}

fn main() {
    let res = add(a = 1, b = 2);
    Println(res);
}
```

### Imports Sorting and Grouping

Contiguous `import` and `import_go` statements are automatically sorted alphabetically and separated into three groups by blank lines:

1. Standard library imports (`import "fmt";`, `import "os";`)
2. External Go module imports (`import_go "github.com/...";`)
3. Local module imports (`import "./...";`, `import "../...";`)

Comments attached directly above or at the end of an import line move with that import. File header comments separated by a blank line remain at the top of the file.

Before:

```zenth
// Main application

import "./utils";
import_go "github.com/pkg/errors" as errs;
import "os";
import "fmt";
import "./alpha" as a;
```

After:

```zenth
// Main application

import "fmt";
import "os";

import_go "github.com/pkg/errors" as errs;

import "./alpha" as a;
import "./utils";
```

### Blank Lines

- **One blank line** separates top-level `fn`, `obj`, `enum`, and `interface` declarations (as well as separating the import block from the first declaration).
- Consecutive top-level `const`, `let`, `var`, and `type` declarations can stay grouped together (preserving 0 or 1 blank line between them).
- Multiple consecutive blank lines anywhere in a file are collapsed to a **single blank line**.
- Methods inside an `obj` are separated from fields and from each other by a **single blank line**.

### Alignment in `obj` and `enum` Blocks

Like `gofmt` struct alignment, contiguous groups of field types in `obj` blocks and valued variants in `enum` blocks are column-aligned (blank lines or standalone comments start a new alignment group). Default value `=` signs in `obj` blocks use a single space on each side (` = `) so changing one field's type never touches unrelated lines:

Before:

```zenth
obj Config {
    host: Str = "localhost"; // server host
    port: Int = 8080; // server port
    timeout_ms: Float = 30.0;

    debug: Bool;
    verbose_logging: Bool;
}

enum HexColor {
    Red = "#FF0000";
    Green = "#00FF00";
    Blue = "#0000FF";
    Magenta = "#FF00FF";
}
```

After:

```zenth
obj Config {
    host:       Str = "localhost";  // server host
    port:       Int = 8080;         // server port
    timeout_ms: Float = 30.0;

    debug:           Bool;
    verbose_logging: Bool;
}

enum HexColor {
    Red     = "#FF0000";
    Green   = "#00FF00";
    Blue    = "#0000FF";
    Magenta = "#FF00FF";
}
```

### Multi-line Layout and Trailing Commas

`zenth fmt` preserves your choice of single-line vs. multi-line layout (no automatic line-length wrapping). For multi-line arrays, hashmaps, match expressions, function calls, and tuples, `zenth fmt` adds **trailing commas** on the last item:

Before:

```zenth
fn main() {
    let inline = [1, 2, 3];
    let items = [
        "alpha",
        "beta",
        "gamma"
    ];
    let scores = {
        "Alice": 95,
        "Bob": 80
    };
    let label = match 1 {
        1 => "one",
        _ => "other"
    };
}
```

After:

```zenth
fn main() {
    let inline = [1, 2, 3];
    let items = [
        "alpha",
        "beta",
        "gamma",
    ];
    let scores = {
        "Alice": 95,
        "Bob": 80,
    };
    let label = match 1 {
        1 => "one",
        _ => "other",
    };
}
```

### Comments and Literals

- All comment styles (`//`, `#`, and `/* ... */`) are preserved verbatim.
- Inline trailing comments are separated from code by **two spaces** (PEP 8 style).
- String literals (`"..."`, single-quoted raw `'...'`, triple-quoted `"""..."""`, and escaped braces `\{`) and numeric literals (`3.0`, `1_000_000`) are preserved as written.
