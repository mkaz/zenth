---
title: "Types"
weight: 2
---

Zenth is strongly typed with type inference for local variables. Function signatures always require explicit types.

## Integer Types

Zenth has a single integer type: `Int` (64-bit signed).

```zenth
let x = 42;          // Int (inferred)
let big: Int = 999;
```

Integer literals can use underscores for readability:

```zenth
let million = 1_000_000;
```

### Built-in Integer Constants

Zenth provides built-in constants for the integer range limits:

| Constant  | Value                | Description |
|-----------|----------------------|-------------|
| `INT_MAX` | 9223372036854775807  | Maximum `Int` value (2^63-1) |
| `INT_MIN` | -9223372036854775808 | Minimum `Int` value (-2^63) |

These are true constants and cannot be reassigned:

```zenth
let big = INT_MAX;
let small = INT_MIN;

// Use in expressions
if score < INT_MAX {
    Println("not at the limit yet");
}
```

### Base Conversion

Use `.to_base(base)` to convert an integer to a string in a given base (2-36):

```zenth
let hex = 255.to_base(16);   // "ff"
let bin = 10.to_base(2);     // "1010"
let oct = 63.to_base(8);     // "77"
```

## Floating-Point Types

| Type  | Size | Description |
|-------|------|-------------|
| `Float` | 64-bit | Floating-point type (default for float literals) |

```zenth
let pi = 3.14159;         // Float (inferred)
let ratio: Float = 0.75;
```

Zenth has a single floating-point type: `Float`. Legacy names like `f32` and `f64` are not valid.

```zenth
let a: Float = 1.5;
let b = Float("2.25");
let parts = ["3.5", "4.5"];
let nums = parts.to_float();
```

## Boolean

```zenth
let active = true;
let done = false;
```

Booleans are used in `if` conditions and logical expressions.

## String

The `Str` type holds text:

```zenth
let greeting = "Hello, World!";
```

See [Strings]({{< relref "strings" >}}) for interpolation and raw string details.

## Byte

The `Byte` type represents a single byte:

```zenth
let b: Byte = 65;
```

Indexing into a string returns a one-character `Str`.

## Date

The `Date` type represents a calendar date. Create dates with `Date.today()` or `Date.from()`:

```zenth
let today = Date.today();
let epoch = Date.from("1970-01-01");
let custom = Date.from("01/13/2007", "%m/%d/%Y");
```

Date methods:
- `.format(fmt)` — format as string (`%Y-%m-%d`, `%B %d, %Y`, etc.)
- `.add(val)` / `.add(val, unit)` — add days, months, or years (returns new Date)
- `.sub(val)` / `.sub(val, unit)` — subtract days, months, or years (returns new Date)

See [Dates]({{< relref "dates" >}}) for full documentation.

## Nil

`nil` represents the absence of a value for reference types (hashmaps, arrays). It must be used with an explicit type annotation:

```zenth
var m: Hashmap(Str, Int) = nil;
var items: Array(Int) = nil;
```

Primitive types (`Int`, `Str`, `Bool`, `Float`) and `obj` types (which are value types) cannot be `nil`.

## Composite Types

### Range Objects

`Range(n)`, `Range(start, end)`, and `Rangei(start, end)` return a **range object** — a lightweight value type that is iterable and supports O(1) containment checks. Calling `Range(n)` with a single argument is equivalent to `Range(0, n)`.

```zenth
let r0 = Range(10);       // shorthand for Range(0, 10): [0, 9]
let r  = Range(1, 10);    // exclusive: [1, 9]
let ri = Rangei(0, 10);   // inclusive: [0, 10]
let rs = Range(0, 20, 3); // with step: [0, 3, 6, 9, 12, 15, 18]
```

**Methods:**

| Method | Returns | Description |
|--------|---------|-------------|
| `.contains(x)` | `Bool` | O(1) bounds check: is `x` within the range? |
| `.any(pred)` | `Bool` | Returns `true` if `pred(x)` is `true` for any value in the range (short-circuits) |
| `.all(pred)` | `Bool` | Returns `true` if `pred(x)` is `true` for every value in the range (short-circuits; `true` for empty ranges) |
| `.find(pred)` | `Tuple(Int, Bool)` | Returns `(val, true)` for the first value where `pred(x)` is `true`, or `(0, false)` if none match |

**Built-ins that work on range objects:**

| Built-in | Description |
|----------|-------------|
| `Len(r)` | Number of elements in the Range (O(1)) |

**Iteration:**

Range objects are iterable in `for-in` loops:

```zenth
for i in Range(5) {
    Println(i);   // 0 1 2 3 4
}

for i in Range(2, 5) {
    Println(i);   // 2 3 4
}

for i, v in Rangei(10, 13) {
    Println("{i}: {v}");
}
// 0: 10
// 1: 11
// 2: 12
// 3: 13
```

**Containment checks:**

```zenth
let r = Range(1, 10);
Println(r.contains(5));   // true
Println(r.contains(10));  // false (exclusive end)

let ri = Rangei(1, 10);
Println(ri.contains(10)); // true (inclusive end)
```

**Note:** `.contains()` is a bounds check, not a sequence membership test. For `Range(0, 10, 3)` (sequence `[0, 3, 6, 9]`), `.contains(5)` returns `true` because 5 is within the bounds `[0, 10)`.

**Predicate methods (`.any()`, `.all()`, `.find()`):**

Range objects support `.any()`, `.all()`, and `.find()` directly without allocating an array, iterating lazily over the actual range sequence and short-circuiting on the first match or mismatch:

```zenth
Println(Range(1, 10).any(fn(x) x * x == 49));     // true
Println(Range(0, 10, 2).all(fn(x) x % 2 == 0));   // true
Println(Rangei(1, 5).any(fn(x) x == 5));          // true (inclusive)

let (val, found) = Range(1, 100).find(fn(x) x * x > 50);
if found {
    Println("First square > 50: {val}");          // First square > 50: 8
}

// Negative step
let (n, ok) = Range(10, 0, -2).find(fn(x) x < 5); // n == 4, ok == true
```

### Arrays

Dynamic arrays use `Array(Type)` syntax:

```zenth
let numbers: Array(Int) = [1, 2, 3, 4, 5];
```

See [Arrays]({{< relref "arrays" >}}) for more details.

### Hashmaps

Hashmaps are key/value collections. Create a hashmap with `Hashmap(KeyType, ValueType)`, a `{key: value}` literal, or an empty `{}` literal with a type annotation:

```zenth
obj Point {
    x: Int;
    y: Int;
}

var grid = Hashmap(Point, Str);
let pt = Point(x=1, y=2);
grid[pt] = "#";

let ages = {"Alice": 30, "Bob": 25};
var empty: Hashmap(Str, Int) = {};
```

For object keys, hashmap lookup is value-based: another `Point(x=1, y=2)` resolves the same entry. See [Hashmaps]({{< relref "hashmaps" >}}) for full documentation.

### Sets

Sets are unordered collections of unique values. Create an empty set with `Set(Type)`:

```zenth
var visited = Set(Str);
visited.add("start");
visited.add("middle");
visited.contains("start");   // true (or: "start" in visited)
visited.remove("middle");
Println(Len(visited));       // 1
```

Sets support `Int`, `Str`, `Bool`, and other comparable types as elements.

You can also initialize a set directly with starting elements (`Set(e1, e2, ...)`) or from an array (`Set(arrayExpr)`), with automatic element type inference and deduplication:

```zenth
let letters = ["a", "b", "a"];
let unique = Set(letters);       // Set(Str) -> Len == 2
var visited = Set((0, 0));       // Set((Int, Int)) seeded with (0, 0)
var track = Set([(0, 0)]);       // Set((Int, Int)) from array literal
let nums = Set(1, 2, 3, 2);      // Set(Int) -> Len == 3
```

#### Sets of Tuples

Sets can hold tuples, enabling composite keys without string round-tripping:

```zenth
var dots = Set(Tuple(Int, Int));
dots.add(Tuple(6, 10));
dots.add(Tuple(0, 14));
dots.add(Tuple(6, 10));  // duplicate, ignored
Println(Len(dots));       // 2

if (6, 10) in dots {
    Println("found");
}

for dot in dots {
    Println("{dot.0},{dot.1}");
}
```

Tuple elements must be comparable types (scalars, strings, booleans). Tuples containing arrays or maps cannot be used as set elements.

### Tuples

Tuples are fixed-size ordered values that can hold mixed types. Create them with `(a, b)` literal syntax or `Tuple(a, b)` — both positional and named forms are supported:

```zenth
let t = ("a", 1);          // or Tuple("a", 1)
Println(t.0);              // positional access

let person = (name="Alice", age=30);  // or Tuple(name="Alice", age=30)
Println(person.name);      // named access
```

See [Tuples]({{< relref "tuples" >}}) for shorthand tuple types, single-element tuples, destructuring, and usage in functions.

### Objects

User-defined value types with named fields:

```zenth
obj Point {
    x: Float;
    y: Float;
}

let p = Point(x=1.0, y=2.0);
```

Objects are copied by value and compare by field values across `==`, `in`, `Array.contains()`, `Set`, and `Hashmap`. See [Objects]({{< relref "objects" >}}) for value semantics, methods, and `self`.

### Function Types

Function types describe the signature of a function value. Use them in parameter lists, variable declarations, and type aliases:

```zenth
Fn(Int) -> Int           // takes Int, returns Int
Fn(Str, Int) -> Bool     // takes Str and Int, returns Bool
Fn(Int)                  // takes Int, returns nothing
```

See [Functions]({{< relref "functions#function-types" >}}) for examples of higher-order functions and passing functions as values.

### Type Aliases

Type aliases use the `type` keyword to give a reusable name to any type expression:

```zenth
type Points = Array(Point);
type Coord = Tuple(Int, Int);
type NamedPoint = Tuple(x: Int, y: Int);
type Grid = Hashmap(Coord, Str);
type AdjList = Hashmap(Str, Array(Str));
type Visited = Set(Coord);
type Predicate = Fn(Int) -> Bool;
```

Use the alias anywhere you would normally write the underlying type, or call the alias directly as a constructor for composite types (`Hashmap`, `Set`, `Array`, `Tuple`, `obj`):

```zenth
type Ints = Array(Int);
type Coord = Tuple(Int, Int);
type NamedPoint = Tuple(x: Int, y: Int);
type Grid = Hashmap(Coord, Str);

fn sum(nums: Ints) -> Int {
    var total = 0;
    for n in nums {
        total += n;
    }
    return total;
}

let values: Ints = [10, 20, 30];
let origin = NamedPoint(x=0, y=0);

// Initialize a Hashmap alias with Grid(), Grid(default=...), or {}
var grid = Grid();
grid[Coord(0, 0)] = "#";

var board = Grid(default=".");
var empty: Grid = {};

Println(sum(values));
Println("{origin.x}, {origin.y}");
Println("{grid[Coord(0, 0)]}, {board[Coord(9, 9)]}");
```

Aliases do not create a new runtime type; they are shorthand for an existing type. The aliased type must still be a valid type expression.

### Enums

Enums define a type with a fixed set of named variants:

```zenth
enum Direction {
    North;
    South;
    East;
    West;
}

let d = Direction.North;
```

See [Enums]({{< relref "enums" >}}) for explicit values, comparison, and match usage.

## Type Conversions

Use the `Str()` built-in to convert any value to a string:

```zenth
let n = 42;
let s = Str(n);    // "42"
Println(Str(3.14)); // "3.14"
```

Use `Int()` to convert strings or floats to integers. Leading and trailing whitespace (spaces, tabs, newlines) is trimmed automatically when parsing strings, including in `Int(Array(Str))` and `.to_int()`. With two arguments, the second specifies the base:

```zenth
let a = Int("42");         // 42
let trimmed = Int(" 42\n"); // 42 (surrounding whitespace is trimmed)
let b = Int(3.14);         // 3
let bin = Int("1010", 2);  // 10 (binary)
let hex = Int(" ff\n", 16); // 255 (hexadecimal)
let oct = Int("77", 8);    // 63 (octal)
```

This is equivalent to `"ff".to_int(16)` but reads more naturally as a conversion function. Strings containing only whitespace or internal spaces (like `"  "` or `"1 2"`) still fail at runtime.

## Operators

### Arithmetic

| Operator | Description |
|----------|-------------|
| `+` | Addition (also string concatenation) |
| `-` | Subtraction |
| `*` | Multiplication |
| `/` | Division |
| `%` | Modulo |

### Comparison

| Operator | Description |
|----------|-------------|
| `==` | Equal |
| `!=` | Not equal |
| `<`  | Less than |
| `>`  | Greater than |
| `<=` | Less than or equal |
| `>=` | Greater than or equal |

### Membership (`in` / `not in`)

| Operator | Description |
|----------|-------------|
| `x in col` | `true` if `x` is contained in `col` |
| `x not in col` | `true` if `x` is not contained in `col` (equivalent to `!(x in col)`) |

The `in` and `not in` operators work uniformly across `Str`, `Range`, `Array`, `Hashmap`, and `Set` — the same five types that provide `.contains()`:

```zenth
// Str: substring check
if "world" in "hello world" {
    Println("substring found");
}

// Range / Rangei: O(1) bounds check
let bounds = Rangei(0, 100);
if x in bounds && y not in Range(0, 10) {
    Println("in bounds");
}

// Array: element check (value equality, including objects and tuples)
let nums = [10, 20, 30];
if 20 in nums && 99 not in nums {
    Println("found 20");
}

// Hashmap: key membership check
var scores = Hashmap(Str, Int);
scores["Alice"] = 95;
if "Alice" in scores && "Bob" not in scores {
    Println("Alice is scored");
}

// Set: element membership check
var visited = Set((Int, Int));
visited.add((0, 0));
if (0, 0) in visited {
    Println("already visited");
}
```

`in` and `not in` have the same precedence as comparison operators (`<`, `>`, `<=`, `>=`): higher than `==`, `!=`, `&&`, and `||`, and lower than arithmetic operators (`+`, `-`, `*`, `/`), so `a + b in nums && c not in visited` parses naturally without extra parentheses.

### Logical

| Operator | Description |
|----------|-------------|
| `&&` | Logical AND |
| `\|\|` | Logical OR |
| `!`  | Logical NOT |

### Bitwise

| Operator | Description |
|----------|-------------|
| `&` | Bitwise AND |
| `\|` | Bitwise OR |

Bitwise operators require `Int` operands on both sides. They are useful for flag manipulation, masking, and low-level integer operations.

```zenth
let a = 0b1100;   // 12
let b = 0b1010;   // 10

let and_result = a & b;   // 0b1000 = 8
let or_result  = a | b;   // 0b1110 = 14

Println(Str(and_result));  // 8
Println(Str(or_result));   // 14
```

Arithmetic operators require matching numeric types on both sides. The `+` operator also works for string concatenation when both sides are `Str`.
