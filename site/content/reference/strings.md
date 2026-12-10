---
title: "Strings"
weight: 4
---

Zenth has two kinds of string literals: double-quoted strings with interpolation, and single-quoted raw strings.

## Double-Quoted Strings

Double-quoted strings (`"..."`) support interpolation with `{expression}`:

```zenth
let name = "World";
Println("Hello, {name}!");  // Hello, World!
```

Any expression can go inside the braces -- variables, arithmetic, method calls:

```zenth
let a = 3;
let b = 4;
Println("{a} + {b} = {a + b}");  // 3 + 4 = 7
```

Values are automatically converted to strings, so you don't need to call `Str()` inside interpolation:

```zenth
let count = 42;
Println("There are {count} items");  // There are 42 items
```

### Method Calls in Interpolation

You can call methods and access fields inside `{}`:

```zenth
obj Rectangle {
    width: Float;
    height: Float;

    fn area() -> Float {
        return self.width * self.height;
    }
}

let r = Rectangle(width=5.0, height=10.0);
Println("Area: {r.area()}");  // Area: 50
```

### Plain Strings

If a double-quoted string has no `{`, it behaves as a plain string with no special processing:

```zenth
Println("No interpolation here");
```

### Escape Sequences

| Escape | Character |
|--------|-----------|
| `\n` | Newline |
| `\t` | Tab |
| `\\` | Backslash |
| `\"` | Double quote |
| `\{` | Literal `{` (prevents interpolation) |
| `\}` | Literal `}` |
| `\0` | Null byte |

To include a literal brace in a double-quoted string, escape it:

```zenth
Println("Use \{braces\} literally");  // Use {braces} literally
```

## Single-Quoted Strings (Raw Strings)

Single-quoted strings (`'...'`) never interpolate. Braces are treated as plain characters:

```zenth
Println('Hello {name}');  // Hello {name}
```

This is useful for strings that contain braces as literal text, such as templates, format strings, or code snippets.

Single-quoted strings support the same escape sequences as double-quoted strings, except `\'` instead of `\"`:

| Escape | Character |
|--------|-----------|
| `\n` | Newline |
| `\t` | Tab |
| `\\` | Backslash |
| `\'` | Single quote |
| `\0` | Null byte |

## Multi-line Strings

Use triple double-quotes (`"""..."""`) for multi-line string literals. The content between the opening and closing `"""` is preserved as-is, including newlines and indentation:

```zenth
let text = """
Hello
World
""";
Println(text);  // prints "Hello\nWorld"
```

The first newline after the opening `"""` and the last newline before the closing `"""` are stripped, so the content is exactly what appears between them.

Multi-line strings support interpolation, just like regular double-quoted strings:

```zenth
let name = "Zenth";
let msg = """
Welcome to {name}!
Enjoy coding.
""";
```

They also support escape sequences (`\n`, `\t`, `\\`, `\"`, `\{`, `\}`, `\0`).

Multi-line strings are useful for help text, templates, and any string that spans multiple lines:

```zenth
Print("""
tasks — a pipe-delimited todo manager

Usage:
  tasks                    list active tasks
  tasks add 'title'        add a new task
  tasks done <id>          mark a task as done
""");
```

## String Concatenation

Strings can be concatenated with `+`:

```zenth
let first = "Hello";
let last = "World";
let full = first + ", " + last;
```

With interpolation, concatenation is rarely needed:

```zenth
let full = "{first}, {last}";
```

## String Conversion

Use `Str()` to convert other types to strings:

```zenth
let n = 42;
let s = Str(n);    // "42"
let f = Str(3.14); // "3.14"
```

Inside interpolated strings, conversion is automatic -- `Str()` is only needed when you need a string value outside of interpolation.

### Parsing to Integers (`.to_int()`)

Use `.to_int()` to parse a string as a base-10 integer, or `.to_int(base)` to parse in a given base (2-36). Leading and trailing whitespace (such as spaces, tabs, or trailing newlines from file reads) is trimmed automatically:

```zenth
let d = " 42\n".to_int();    // 42
let n = "ff".to_int(16);     // 255
let b = " 1010\t".to_int(2); // 10
let o = "77".to_int(8);      // 63
```

Calling `.to_int()` on an `Array(Str)` trims surrounding whitespace on each element as well:

```zenth
let nums = [" 1", "2\n", "\t3"].to_int();  // [1, 2, 3]
```

## String Length and Emptiness

Use `Len()` or `.length()` to get the length of a string, and `.is_empty()` to check whether a string has length zero:

```zenth
let s = "hello";
Println(Len(s));           // 5
Println(s.length());       // 5
Println(s.is_empty());     // false
Println("".is_empty());    // true

// Common pattern with .strip()
let blank = "   \t  ";
if blank.strip().is_empty() {
    Println("blank line");
}
```

## Containment

Use the `in` / `not in` operators or `.contains()` to check if a string contains a substring:

```zenth
let s = "hello world";
if "world" in s {
    Println("found it");
}
if "xyz" not in s {
    Println("not there");
}
if s.contains("world") {
    Println("also found it");
}
```

## Case Conversion

Use `.upper()` and `.lower()` for case conversion:

```zenth
Println("hello".upper()); // HELLO
Println("HeLLo".lower()); // hello
```

## Prefix and Suffix

Use `.starts_with()` and `.ends_with()` to check for prefixes and suffixes:

```zenth
let name = "zenth";
Println(name.starts_with("zen"));      // true
Println(name.ends_with("th"));         // true
```

Use `.strip_prefix()` and `.strip_suffix()` to remove a prefix or suffix from a string. If the string does not have the given prefix/suffix, it is returned unchanged:

```zenth
let line = "fold along x=5";
let spec = line.strip_prefix("fold along "); // "x=5"

let file = "photo.png";
let name = file.strip_suffix(".png"); // "photo"

// No match — returns unchanged
let same = "hello".strip_prefix("xyz"); // "hello"
```

## Trimming

Use `.strip()` to trim whitespace, or pass characters to trim from both ends:

```zenth
Println("--" + "  hi  ".strip() + "--");   // --hi--
Println("--" + "..hi..".strip(".") + "--"); // --hi--
```

## Find, Count, Replace

Use `.find()` and `.count()` for substring search and counting:

```zenth
Println("banana".find("na"));       // 2
Println("banana".count("na"));      // 2
```

Use `.counts()` to count occurrences of every character in a string, returning a `Hashmap(Str, Int)`:

```zenth
let freq = "aaabbc".counts();
Println(freq["a"]);           // 3
Println(freq["b"]);           // 2
Println(freq["c"]);           // 1
Println(freq.sorted_keys());  // ["a", "b", "c"]
```

Characters are counted by Unicode rune, and calling `.counts()` on an empty string returns an empty `Hashmap(Str, Int)`.

Use `.replace(old, new)` to replace all matches, or `.replace(old, new, n)` to limit replacements:

```zenth
Println("a-b-a".replace("a", "x"));    // x-b-x
Println("a-b-a".replace("a", "x", 1)); // x-b-a
```

Use `.sorted()` to return a new string with its characters sorted. By default it sorts ascending; pass `"desc"` or `order="desc"` to reverse the order:

```zenth
let s = "dbca";
Println(s.sorted());              // abcd
Println(s.sorted("desc"));        // dcba
Println(s.sorted(order="desc"));  // dcba
```

## Splitting Strings

Use the `.split()` method to divide a string into an array of substrings (`Array(Str)`).
By default, `.split()` splits on whitespace. You can also pass a delimiter string:

```zenth
let words = "this is zenth".split();
Println(words[0]); // "this"

let parts = "a-b-c".split("-");
Println(parts[1]); // "b"
```

Use `.split_once(sep)` when you only need two pieces. It returns a tuple `(left, right)`:

```zenth
let (cmd, value) = "forward 10".split_once(" ");
Println(cmd);   // "forward"
Println(value); // "10"
```

### Lines

Use `.lines()` to split a string into an `Array(Str)` of lines. It handles both `\n` and `\r\n` line endings, drops a single trailing newline, and returns an empty array for an empty string:

```zenth
let text = "alpha\nbeta\ngamma\n";
let lines = text.lines();
Println(lines.length());  // 3
Println(lines[0]);        // "alpha"

// Works naturally with multi-line strings
let block = """
10
20
30
""";
let total = block.lines().to_int().sum();
Println(total);  // 60

// Empty string produces an empty array
Println("".lines().is_empty());  // true
```

### Characters

Use `.chars()` to split a string into an `Array(Str)` of single Unicode characters:

```zenth
let letters = "hello".chars();
Println(letters.length());    // 5
Println(letters.join("-"));   // "h-e-l-l-o"

// Unicode-aware (operates on runes, not raw bytes)
let uni = "hé🚀".chars();
Println(uni.length());        // 3
Println(uni[1]);              // "é"
Println(uni[2]);              // "🚀"

// Chain with array methods like filter and map
let digits = "a1b2c3".chars().filter(fn(c) c.is_digit()).join("");
Println(digits);              // "123"

// Empty string produces an empty array
Println("".chars().is_empty());  // true
```

## Character Classification

Use `.is_digit()` to check if a single-character string is a decimal digit (`0`--`9`):

```zenth
Println("5".is_digit());   // true
Println("0".is_digit());   // true
Println("a".is_digit());   // false
Println("[".is_digit());   // false
```

This is useful when iterating over a string character by character:

```zenth
var digits = 0;
for ch in "abc123" {
    if ch.is_digit() {
        digits += 1;
    }
}
Println(digits);  // 3
```

## Padding

Use `.pad_left(width)` and `.pad_right(width)` to pad a string to a minimum width. By default, padding uses spaces. Pass a second argument to specify a custom fill string:

```zenth
// Space-padded (default)
Println("hello".pad_right(10));      // "hello     "
Println("hello".pad_left(10));       // "     hello"

// Custom fill character
Println("42".pad_left(5, "0"));      // "00042"
Println("hi".pad_right(6, "."));     // "hi...."

// No padding if already wide enough
Println("toolong".pad_right(3));     // "toolong"
```

This is especially useful for tabular CLI output:

```zenth
let items = ["apples", "bread", "milk"];
let prices = ["1.50", "2.99", "3.25"];
for i, item in items {
    Println(item.pad_right(10) + prices[i].pad_left(6));
}
// apples      1.50
// bread       2.99
// milk        3.25
```

## Repeating

Use `.repeat(n)` to repeat a string `n` times:

```zenth
let dots = ".".repeat(5);   // "....."
let row = "ab".repeat(3);   // "ababab"
let empty = "x".repeat(0);  // ""
```

This is useful for building grid rows, padding, or repeated patterns.

## Indexing

Indexing a string returns a one-character `Str`:

```zenth
let s = "hello";
let first = s[0];  // "h"
```

## Slicing

Use slicing syntax to extract a substring:

```zenth
let s = "hello";
let tail = s[1:];    // "ello"
let head = s[:3];    // "hel"
let mid = s[1:4];    // "ell"
```

String slicing is Unicode-aware (operates on runes, not bytes).

## Parsing JSON

Use `.json(Type)` on a `Str` to parse a JSON string directly into a typed Zenth `obj`, `Array(...)`, `Hashmap(...)`, or primitive value:

```zenth
obj User {
    name: Str;
    pass: Str;
}

fn main() {
    let raw = '{"name":"Alice","pass":"secret"}';
    let user = raw.json(User);
    Println(user.name); // Alice
    Println(user.pass); // secret
}
```

Nested objects, arrays, hashmaps, enums, and primitive types all decode automatically:

```zenth
obj Item {
    title: Str;
    qty: Int;
}

fn main() {
    // Decode a JSON array of objects
    let list_raw = '[{"title":"Book","qty":2},{"title":"Pen","qty":5}]';
    let items = list_raw.json(Array(Item));
    Println(items[0].title); // Book

    // Decode into a typed Hashmap (Str, Int, or Enum keys)
    let scores = '{"alice":10,"bob":25}'.json(Hashmap(Str, Int));
    Println(scores["bob"]); // 25

    // Decode JSON primitives
    let n = "42".json(Int);       // 42
    let f = "3.5".json(Float);    // 3.5
    let ok = "true".json(Bool);   // true
}
```

Call `.json()` with no arguments to decode a JSON object string into a `Hashmap(Str, Str)` without declaring an `obj` first:

```zenth
let raw = '{"name":"Alice","age":30,"active":true}';
let data = raw.json();
Println(data["name"]);   // Alice
Println(data["age"]);    // 30
Println(data["active"]); // true
```

Notes:
- Use single-quoted raw strings (`'{"name":"Alice"}'`) when writing JSON literals so `{...}` isn't treated as string interpolation.
- Extra keys in the JSON input are ignored; fields missing from the JSON receive their type's zero value (`""`, `0`, `0.0`, `false`).
- Invalid JSON prints an error to `stderr` and exits with a non-zero status code.
