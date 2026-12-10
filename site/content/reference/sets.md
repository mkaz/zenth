---
title: "Sets"
weight: 11
---

Sets are unordered collections of unique values.

## Creating Sets

Create an empty set by passing a type to `Set(Type)`:

```zenth
var visited = Set(Str);
visited.add("start");
visited.add("middle");
```

You can also initialize a set directly with starting elements — either as one or more arguments (`Set(elem, ...)`) or from an array (`Set(array)`). The element type is inferred automatically and duplicates are ignored:

```zenth
// Initialize with starting elements
var nums = Set(1, 2, 3, 2);      // Set(Int) containing 1, 2, 3
var visited = Set((0, 0));       // Set((Int, Int)) seeded with origin
var starts = Set((0, 0), (1, 0));

// Initialize from an array literal or variable
var track = Set([(0, 0)]);       // Set((Int, Int)) seeded with origin
let letters = ["a", "b", "a"];
let unique = Set(letters);       // Set(Str) containing "a", "b"
Println(Len(unique));            // 2
```

Type aliases for sets also accept starting elements or an array:

```zenth
type Visited = Set((Int, Int));

var a = Visited();                 // empty
var b = Visited((0, 0));           // seeded with (0, 0)
var c = Visited((0, 0), (1, 0));   // seeded with two coords
var d = Visited([(0, 0)]);         // seeded from array
```

## Core Operations

Use `.add(value)` to insert an item, `value in set` / `value not in set` (or `.contains(value)`) to test membership, and `.remove(value)` to delete an item.

`.add(value)` returns a `Bool`: `true` if `value` was newly inserted, and `false` if it was already present in the set. You can ignore the return value when you only want to insert, or inspect it to combine membership testing and insertion into a single lookup:

```zenth
var nums = Set(Int);
Println(nums.add(1));        // true (newly added)
Println(nums.add(2));        // true
Println(nums.add(2));        // false (already present)

// Return value can also be ignored
nums.add(3);

Println(1 in nums);          // true
Println(9 not in nums);      // true
Println(nums.contains(1));   // true
nums.remove(1);
Println(Len(nums));          // 2
```

Checking and inserting in a single step is especially handy when tracking visited states:

```zenth
var visited = Set((0, 0));
var x = 0;
var y = 0;

for (dx, dy) in [(1, 0), (0, 1), (-1, 0), (0, -1)] {
    x += dx;
    y += dy;
    if !visited.add((x, y)) {
        Println("revisited ({x}, {y})");
        break;
    }
}
```

Sets also expose `.length()` when you prefer method syntax, and `.counts()` to convert a set into a `Hashmap(T, Int)` with count `1` for each element:

```zenth
Println(nums.length());
let freq = nums.counts();
```

## Iteration

Iterate over a set with `for-in`:

```zenth
var colors = Set(Str);
colors.add("red");
colors.add("green");

for color in colors {
    Println(color);
}
```

Set iteration order is not guaranteed.

## Comparable Element Types

Set elements must be comparable types. Built-in scalar types, comparable `obj` types, enums, and comparable tuples all work with value-based membership:

```zenth
obj Coord {
    x: Int;
    y: Int;
}

var visited = Set(Coord);
visited.add(Coord(x=6, y=10));
visited.add(Coord(x=6, y=10));  // duplicate, ignored
Println(Coord(x=6, y=10) in visited);         // true
Println(visited.contains(Coord(x=6, y=10)));  // true

var dots = Set((Int, Int));
dots.add((6, 10));
dots.add((0, 14));
dots.add((6, 10));  // duplicate, ignored

if (6, 10) in dots {
    Println("found");
}
```

Types containing arrays, hashmaps, sets, or other non-comparable values cannot be used as set elements.
