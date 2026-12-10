---
title: "Variables"
weight: 1
---

Zenth has three ways to declare variables: `let`, `var`, and `const`. All declarations use `=` for assignment -- there is no `:=` operator.

## Immutable Variables with `let`

`let` declares an immutable binding. Once assigned, its value cannot change:

```zenth
let name = "Zenth";
let year = 2026;
let pi = 3.14159;
let active = true;
```

Attempting to reassign or mutate a `let` variable is a compile-time error. Immutability is enforced across direct reassignment, `++`/`--`, field and index writes, and mutating methods on arrays, hashmaps, sets, objects, and `http.Client`:

```zenth
let x = 5;
x = 10;              // error: cannot assign to immutable variable 'x'
x++;                 // error: cannot assign to immutable variable 'x'

let nums: Array(Int) = [];
nums.add(1);         // error: cannot call add() on immutable variable 'nums'
nums[0] = 2;         // error: cannot mutate immutable variable 'nums'

let visited = Set((0, 0));
visited.add((1, 0)); // error: cannot call add() on immutable variable 'visited'

let scores = {"Alice": 10};
scores["Bob"] = 20;  // error: cannot mutate immutable variable 'scores'
scores.delete("Alice"); // error: cannot call delete() on immutable variable 'scores'

let ship = Ship(x=0, y=0, facing="N");
ship.x = 5;          // error: cannot mutate immutable variable 'ship'
ship.move(1, 0);     // error: cannot call move() on immutable variable 'ship'
```

Read-only operations (`in`, `.contains()`, `.length()`, `.sorted()`, `.map()`, `.filter()`, and read-only object methods) work on `let` bindings.

## Mutable Variables with `var`

`var` declares a mutable binding that can be reassigned and mutated in place:

```zenth
var counter = 0;
counter = counter + 1;
counter += 1;
Println(counter);  // 2

var nums: Array(Int) = [];
nums.add(1);
nums.add(2);
nums[0] = 10;

var visited = Set((0, 0));
visited.add((1, 0));
```

## Constants with `const`

`const` declares a named constant:

```zenth
const pi = 3.14159;
const max_size = 1024;
```

### Built-in Constants

Zenth provides built-in integer limit constants:

| Constant  | Value                | Description |
|-----------|----------------------|-------------|
| `INT_MAX` | 9223372036854775807  | Maximum `Int` value (2^63-1) |
| `INT_MIN` | -9223372036854775808 | Minimum `Int` value (-2^63) |

```zenth
let infinity = INT_MAX;  // cleaner than magic numbers
```

## Type Inference

Types are inferred from the assigned value by default:

```zenth
let x = 42;        // Int
let y = 3.14;      // Float
let s = "hello";   // Str
let b = true;      // Bool
```

## Explicit Type Annotations

You can annotate the type explicitly with `: Type`:

```zenth
let x: Int = 5;
var name: Str = "Zenth";
let ratio: Float = 0.75;
```

Type annotations are required on function parameters and return types, but optional on local variables.

## Compound Assignment

Mutable variables support compound assignment operators:

```zenth
var n = 10;
n += 5;   // n is now 15
n -= 3;   // n is now 12
n *= 2;   // n is now 24
n /= 4;   // n is now 6
```

## Multiple Assignment

You can assign to multiple variables in a single statement. This is often used to swap values without needing a temporary variable:

```zenth
var x = 1;
var y = 2;
x, y = y, x;  // x becomes 2, y becomes 1
```

## Tuple Destructuring

You can destructure tuples directly in `let`, `var`, and `const` declarations:

```zenth
let (cmd, raw) = "forward 10".split_once(" ");
let value = Int(raw);
```

Destructuring arity must match the tuple size:

```zenth
let (a, b) = Tuple(1, 2);      // ok
let (x, y, z) = Tuple(1, 2);   // error
```

## Increment and Decrement

```zenth
var i = 0;
i++;  // i is now 1
i--;  // i is now 0
```

## Summary

| Keyword | Mutable | Use case |
|---------|---------|----------|
| `let`   | No      | Most variables -- prefer immutable by default |
| `var`   | Yes     | Counters, accumulators, anything that changes |
| `const` | No      | Named constants |

## Naming Rules

User-defined variables must start with a lowercase letter:

```zenth
let count = 1;       // ok
var total = 0;       // ok
const max_size = 10; // ok

let Count = 1;       // error
var Total = 0;       // error
const MaxSize = 10;  // error
```

Identifiers like `from` are not globally reserved keywords and can be used freely as variable, parameter, and field names:

```zenth
fn distance(from: Int, to: Int) -> Int {
    return to - from;
}
```
