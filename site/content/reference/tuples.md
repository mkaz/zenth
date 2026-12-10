---
title: "Tuples"
weight: 9
---

Tuples are fixed-size ordered values that can hold mixed types. They come in two forms: positional and named.

## Positional Tuples

Use `(a, b)` literal syntax (or `Tuple(a, b)`) to create a tuple with values accessed by numeric index:

```zenth
let t = ("hello", 42);
Println(t.0);       // "hello"
Println(t.1);       // "42"

// Equivalent verbose form:
let t2 = Tuple("hello", 42);
```

A trailing comma is allowed, and a single-element tuple requires a trailing comma to distinguish it from a parenthesized expression:

```zenth
let single = (42,);    // 1-element tuple
let grouped = (1 + 2); // grouped Int expression, not a tuple
```

With a type annotation (using either `(T1, T2)` or `Tuple(T1, T2)`):

```zenth
let pair: (Str, Int) = ("age", 30);
let pair2: Tuple(Str, Int) = Tuple("age", 30);
```

Tuple literals work naturally in `match` expressions, `if` expressions, closures, arrays, sets, and hashmaps:

```zenth
let (dx, dy) = match dir {
    "N" => (0, 1),
    "E" => (1, 0),
    "S" => (0, -1),
    _   => (-1, 0),
};

let dirs = [(0, 1), (1, 0), (0, -1), (-1, 0)];
let squares = [1, 2, 3].map(fn(n) (n, n * n));
```

Nested tuples support chained numeric indexing:

```zenth
let nested = ((1, 2), (3, 4));
Println(nested.0.0);  // 1
Println(nested.1.1);  // 4
```

## Named Tuples

Named tuples add field names so you can access elements by name. Use `=` for values and `:` for types—both `(x=1, y=2)` and `Tuple(x=1, y=2)` work:

```zenth
let person = (name="Alice", age=30);
Println(person.name);       // "Alice"
Println(person.age);        // "30"

// Equivalent verbose form:
let person2 = Tuple(name="Alice", age=30);
```

Numeric index access still works on named tuples:

```zenth
Println(person.0);          // "Alice"
Println(person.1);          // "30"
```

With a type annotation:

```zenth
let t: (key: Str, value: Int) = (key="x", value=42);
let t2: Tuple(key: Str, value: Int) = Tuple(key="x", value=42);
```

A single-field named tuple literal in parentheses requires a trailing comma (`(x=1,)`) so typos like `(x = 1)` are caught as syntax errors.

A tuple must be all-named or all-positional. Mixing is a compile error:

```zenth
let bad = (name="foo", 42);  // error: cannot mix named and positional
```

Named and positional tuples are distinct types — you cannot assign one to the other:

```zenth
let t: (name: Str, age: Int) = ("Alice", 30);  // error: type mismatch
```

## Function Parameters and Return Types

Tuples work in function signatures like any other type. For multi-return functions, use the `(T1, T2)` shorthand return type:

```zenth
fn min_max(nums: Array(Int)) -> (Int,Int) {
    var lo = nums[0];
    var hi = nums[0];
    for n in nums {
        if n < lo { lo = n; }
        if n > hi { hi = n; }
    }
    return lo, hi;
}

fn main() {
    let (lo, hi) = min_max([3, 1, 4, 1, 5, 9]);
    Println("{lo} {hi}");  // "1 9"
}
```

The `(T1, T2)` return type is shorthand for `Tuple(T1, T2)`. The `return a, b;` syntax is shorthand for `return Tuple(a, b);`.

Named tuples also work in signatures:

```zenth
fn make_person(name: Str, age: Int) -> Tuple(name: Str, age: Int) {
    return Tuple(name=name, age=age);
}

fn greet(person: Tuple(name: Str, age: Int)) {
    Println(person.name + " is " + Str(person.age));
}

fn main() {
    let p = make_person("Alice", 30);
    greet(p);
}
```

## Destructuring

Tuple destructuring binds each element to a variable by position:

```zenth
let t = Tuple("hello", 42);
let (greeting, number) = t;
Println(greeting);       // "hello"
Println(number);         // "42"
```

This works with named tuples too — the names don't affect destructuring order:

```zenth
let person = Tuple(name="Alice", age=30);
let (n, a) = person;
Println(n);              // "Alice"
```

### Destructuring in For-In Loops

Tuple destructuring also works in `for-in` loop headers. When iterating over an array of tuples, use `(a, b)` to bind each element directly:

```zenth
let names = ["Alice", "Bob"];
let scores = [95, 87];

for (name, score) in Zip(names, scores) {
    Println("{name}: {score}");
}
// Alice: 95
// Bob: 87
```

This works with `.enumerate()` and any array of tuples:

```zenth
let items = ["apple", "banana", "cherry"];
for (i, item) in items.enumerate() {
    Println("{i}: {item}");
}

let pairs = [Tuple(1, "x"), Tuple(2, "y")];
for (num, letter) in pairs {
    Println("{num}={letter}");
}
```

Use `_` to discard positions you don't need:

```zenth
for (_, val) in pairs {
    Println(val);
}
```

## Tuples as Hashmap and Set Keys

Tuples with comparable element types (built-in types like `Int`, `Str`, `Float`, `Bool`, enums, or comparable objects) can be used as hashmap keys and set elements. Both `(Int, Int)` and `Tuple(Int, Int)` work in type positions and constructor calls:

```zenth
var grid = Hashmap((Int, Int), Str);
grid[(0, 0)] = "origin";
grid[(1, 2)] = "point";
Println(grid[(0, 0)]);  // "origin"

var visited = Set((0, 0));       // or Set([(0, 0)]), or empty Set((Int, Int))
visited.add((3, 4));
Println((3, 4) in visited);          // true
Println(visited.contains((3, 4)));   // true
```

See the [Hashmaps](hashmaps.md) and [Sets](sets.md) docs for more details.

## Arrays of Tuples

Tuples nest naturally inside arrays and support `in` / `not in` and `.contains()`:

```zenth
var pairs: Array((Str, Str)) = [];
pairs.add(("left", "right"));
Println(pairs[0].0 + ":" + pairs[0].1);
Println(("left", "right") in pairs);  // true
```

With named tuples:

```zenth
var people: Array((name: Str, score: Int)) = [];
people.add((name="Bob", score=95));
people.add((name="Carol", score=88));

for p in people {
    Println(p.name + ": " + Str(p.score));
}
```
