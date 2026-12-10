---
title: "Hashmaps"
weight: 10
---

Hashmaps are unordered collections of key-value pairs.

## Creating Hashmaps

You can create a hashmap using the `Hashmap(KeyType, ValueType)` constructor, a hashmap literal, or a type alias constructor:

```zenth
// Constructor with explicit key and value types
var scores = Hashmap(Str, Int);

// Hashmap literal with initial entries (types inferred)
var ages = {"Alice": 30, "Bob": 25};

// Empty hashmap literal with an explicit type annotation
var lookup: Hashmap(Str, Int) = {};

// Zero-argument Hashmap() when the variable has a Hashmap type annotation
var cache: Hashmap(Str, Str) = Hashmap();
```

An empty `{}` literal (or zero-argument `Hashmap()`) requires a known target `Hashmap` type — such as a variable type annotation, function parameter, return type, or object field default:

```zenth
fn empty_counts() -> Hashmap(Str, Int) {
    return {};
}

var counts: Hashmap(Str, Int) = {};
counts["apples"] = 3;
counts = {};  // reset to empty
```

### Initializing Hashmaps with Type Aliases

When you define a type alias with `type`, you can initialize an empty hashmap by calling the alias directly as a constructor, or by using `{}` with a type annotation:

```zenth
type Coord = Tuple(Int, Int);
type Grid = Hashmap(Coord, Str);

fn main() {
    // Call the type alias as a constructor (recommended)
    var grid = Grid();
    grid[Coord(0, 0)] = "#";

    // Pass default= directly to a Hashmap type alias constructor
    var board = Grid(default=".");
    Println(board[Coord(5, 5)]);  // "."

    // Empty literal {} or populated literal with type annotation
    var cells: Grid = {};
    var preset: Grid = {Coord(0, 0): "S", Coord(1, 2): "E"};
}
```

## Assigning and Accessing

Use bracket syntax `[key]` to assign and access values:

```zenth
scores["Alice"] = 100;
scores["Bob"] = 95;

let aliceScore = scores["Alice"];
Println(aliceScore);
```

## Hashmap Length and Emptiness

Use `.length()` (or `Len()`) to get the number of key-value pairs in the hashmap, and `.is_empty()` to check whether it has no entries:

```zenth
var scores = Hashmap(Str, Int);
Println(scores.is_empty());  // true
Println(scores.length());    // 0

scores["Alice"] = 100;
scores["Bob"] = 95;
Println(scores.is_empty());  // false
Println(scores.length());    // 2
Println(Len(scores));        // 2
```

## Default Values

You can provide a default value for missing keys using the `default` named argument:

```zenth
var counts = Hashmap(Str,Int, default=0);
counts["apples"] += 1;
counts["apples"] += 2;
Println(counts["apples"]);       // prints "3"
Println(counts["missing"]);      // prints "0"
```

When you access a missing key, the default is returned instead of Go's zero value. Compound assignments (`+=`, `-=`, `++`, etc.) on missing keys initialize from the default first.

Defaults work with any value type:

```zenth
var names = Hashmap(Str,Str, default="");
Println(names["missing"]);   // ""
```

For array or hashmap defaults, you can pass `[]` or `{}` directly:

```zenth
var groups = Hashmap(Str, Array(Int), default=[]);
```

## Iterating

Use `for` to iterate over a hashmap:

```zenth
var m = Hashmap(Str,Int);
m["a"] = 1;
m["b"] = 2;

// iterate over key-value pairs
for k, v in m {
    Println(k + "=" + Str(v));
}

// iterate over keys only
for k in m {
    Println(k);
}
```

### contains() and `in`

Use `key in map` / `key not in map` or `.contains(key)` to check whether a key is present in the hashmap:

```zenth
var scores = Hashmap(Str, Int);
scores["Alice"] = 95;

if "Alice" in scores {
    Println("found Alice");
}
if "Bob" not in scores {
    Println("Bob not found");
}

// Equivalent method form
if scores.contains("Alice") {
    Println("Alice exists");
}
```

### delete()

Use `.delete(key)` to remove a key-value pair from the hashmap. Deleting a key that is not present is a safe no-op:

```zenth
var scores = Hashmap(Str, Int);
scores["Alice"] = 95;
scores["Bob"] = 80;

scores.delete("Bob");
Println(scores.contains("Bob"));  // false
Println(scores.length());         // 1

// Deleting a missing key does nothing
scores.delete("Charlie");
Println(scores.length());       // 1
```

`.delete(key)` works with any hashmap key type, including objects (value-based) and tuples:

```zenth
var grid = Hashmap(Tuple(Int, Int), Str);
grid[Tuple(0, 0)] = "origin";
grid.delete(Tuple(0, 0));
Println(grid.is_empty());  // true
```

Combined with `.is_empty()`, you can drain a hashmap in a loop:

```zenth
var counts = Hashmap(Str, Int);
counts["r"] = 2;
counts["g"] = 1;

for !counts.is_empty() {
    let key = counts.keys()[0];
    counts[key] -= 1;
    if counts[key] == 0 {
        counts.delete(key);
    }
}
```

### length() and is_empty()

Use `.length()` to return the number of entries as an `Int`, and `.is_empty()` to return `true` when the hashmap contains no entries:

```zenth
var m = Hashmap(Str, Int);
Println(m.length());    // 0
Println(m.is_empty());  // true

m["a"] = 1;
Println(m.length());    // 1
Println(m.is_empty());  // false
```

### keys() and values()

Use `.keys()` and `.values()` to get arrays of keys or values:

```zenth
let keys = m.keys();
let vals = m.values();

for v in vals {
    Println(v);
}
```

Because hashmaps are unordered, sort keys when you need deterministic iteration:

```zenth
for k in m.keys().sorted() {
    Println(k);
}
```

### sorted_keys()

Use `.sorted_keys()` to get an array of the hashmap's keys sorted by their associated values. Works on hashmaps with numeric (`Int`, `Float`) or string (`Str`) values.

By default, keys are sorted in **descending** order (highest value first). Pass `"asc"` / `"ASC"` or `order="ASC"` for ascending order, or `"desc"` / `"DESC"` / `order="DESC"` for descending order (case-insensitive):

```zenth
var counts = Hashmap(Str, Int, default=0);
counts["banana"] += 2;
counts["apple"] += 5;
counts["cherry"] += 1;

// Default: descending (highest value first)
let top = counts.sorted_keys();
for k in top {
    Println("{k}: {counts[k]}");
}
// apple: 5
// banana: 2
// cherry: 1

// Ascending (lowest value first)
let asc = counts.sorted_keys(order="ASC");
// ["cherry", "banana", "apple"]

// Positional argument also works
let asc2 = counts.sorted_keys("asc");
let desc = counts.sorted_keys("DESC");
```

When two keys have the same value, ties are broken deterministically in ascending key order:

```zenth
var scores = Hashmap(Str, Int);
scores["date"] = 2;
scores["banana"] = 2;
scores["apple"] = 5;

let ranked = scores.sorted_keys();
// ["apple", "banana", "date"]
```

`.sorted_keys()` works with any valid hashmap key type (strings, numbers, tuples, or objects) as long as the values are numeric or strings:

```zenth
var weights = Hashmap(Int, Float);
weights[10] = 2.5;
weights[2] = 9.1;
weights[5] = 4.0;
let by_weight = weights.sorted_keys(order="ASC");  // [10, 5, 2]
```

## Hashmaps with Array Values

Nested generic types like `Hashmap(Str, Array(Str))` are supported:

```zenth
var recipes = Hashmap(Str, Array(Str));
recipes["cake"] = ["flour", "eggs"];
recipes["cake"].add("sugar");

for item in recipes["cake"] {
    Println(item);
}
```

Mutating array values through indexing works directly (`.add`, `.push`, `.insert`, `.remove`, `.extend`).

## Object Keys

You can use user-defined objects as hashmap keys. Hashmap lookup is value-based, so two instances with the same field values resolve to the same entry:

```zenth
obj Point {
    x: Int;
    y: Int;
}

var grid = Hashmap(Point,Str);
let pt1 = Point(x=1, y=2);
let pt2 = Point(x=1, y=2);

grid[pt1] = "#";
Println(grid[pt2]); // Prints "#"
```

## Tuple Keys

Tuples can also be used as hashmap keys, which is useful for multi-dimensional lookups or composite keys:

```zenth
var grid = Hashmap(Tuple(Int,Int),Str);
grid[Tuple(0, 0)] = "origin";
grid[Tuple(1, 2)] = "point";

Println(grid[Tuple(0, 0)]);  // "origin"
Println(grid[Tuple(1, 2)]);  // "point"

// Check membership
if (0, 0) in grid {
    Println("found origin");
}
if grid.contains((0, 0)) {
    Println("also found origin");
}

// Iterate
for key in grid {
    Println(Str(key.0) + "," + Str(key.1));
}
```

All tuple element types must be comparable (built-in types like `Int`, `Str`, `Float`, `Bool`). Tuples containing arrays or other non-comparable types cannot be used as keys.

## JSON Serialization

Hashmaps with `Str`, `Int`, or `Enum` keys can be serialized to a JSON string with `.json()`. Keys are emitted in sorted order. Pass `pretty=true` (default 2-space indent) and optionally `indent=N` for formatted output:

```zenth
var scores = Hashmap(Str, Int);
scores["alice"] = 10;
scores["bob"] = 20;

Println(scores.json());
// {"alice":10,"bob":20}

Println(scores.json(pretty=true));
// {
//   "alice": 10,
//   "bob": 20
// }

Println(scores.json(pretty=true, indent=4));
// {
//     "alice": 10,
//     "bob": 20
// }
```
