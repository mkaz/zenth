---
title: "Arrays"
weight: 8
---

Arrays are dynamically-sized sequences of elements, all of the same type.

## Creating Arrays

Use bracket syntax for array literals:

```zenth
let numbers = [1, 2, 3, 4, 5];
let names = ["Alice", "Bob", "Charlie"];
```

With an explicit type annotation:

```zenth
let scores: Array(Int) = [100, 95, 87];
```

An empty slice can use a type annotation:

```zenth
var points: Array(Point) = [];
points.add(Point(x=1, y=2));
```

Use `.repeat(n)` to create an array by repeating elements:

```zenth
var zeros = [0].repeat(10);      // [0, 0, 0, 0, 0, 0, 0, 0, 0, 0]
let dashes = ["-"].repeat(5);    // ["-", "-", "-", "-", "-"]
let pattern = [1, 2].repeat(6);  // [1, 2, 1, 2, 1, 2]
```

When the source array has multiple elements, they tile to fill the requested count.

### Multi-Dimensional Arrays

Nest `Array(...)` types to create multi-dimensional arrays (grids, matrices, tables).

From a nested array literal (type inferred):

```zenth
var matrix = [
    [1, 2, 3],
    [4, 5, 6],
];
Println(matrix[0][1]);  // 2
matrix[1][2] = 99;      // [[1, 2, 3], [4, 5, 99]]
```

Starting empty with an explicit type annotation:

```zenth
var data: Array(Array(Int)) = [];
data.add([1, 2, 3]);
data.add([4, 5, 6]);

// To append an empty inner row, give it a typed variable first:
var empty_row: Array(Int) = [];
data.add(empty_row);
```

To build a pre-sized `rows` × `cols` grid filled with a default value, add a fresh row in each loop iteration:

```zenth
let rows = 3;
let cols = 4;
var grid: Array(Array(Int)) = [];
for var r = 0; r < rows; r++ {
    grid.add([0].repeat(cols));
}
grid[1][2] = 7;
```

Avoid `[[0].repeat(cols)].repeat(rows)` for mutable grids — repeating a slice copies the slice reference, so all rows would share the same underlying memory and mutating one row would affect every row.

## Accessing Elements

Use bracket indexing (zero-based):

```zenth
let first = numbers[0];   // 1
let third = numbers[2];   // 3
```

## Length and Emptiness

Use `Len()` or `.length()` to get the number of elements, and `.is_empty()` to check whether an array contains no elements:

```zenth
let items = [10, 20, 30];
Println(Len(items));          // 3
Println(items.length());      // 3
Println(items.is_empty());    // false

let empty: Array(Int) = [];
Println(empty.is_empty());    // true

// Drain a mutable array in a loop
var queue = ["a", "b", "c"];
for !queue.is_empty() {
    Println(queue.pop(0));
}

// Check filtered results
let big = items.filter(fn(x) x > 100);
if big.is_empty() {
    Println("no matches");
}
```

## Iterating

Use `for-in` to loop over elements:

```zenth
let fruits = ["apple", "banana", "cherry"];
for fruit in fruits {
    Println(fruit);
}
```

With an index:

```zenth
for i, fruit in fruits {
    Println("{i}: {fruit}");
}
```

## Containment

Use the `in` / `not in` operators or `.contains()` to check if an array contains a value:

```zenth
let nums = [10, 20, 30];
if 20 in nums {
    Println("found 20");
}
if 99 not in nums {
    Println("99 is missing");
}
if nums.contains(20) {
    Println("also found 20");
}
```

Containment uses value equality and works for primitives, comparable `obj` types, enums, and comparable tuples:

```zenth
let dirs = [(0, 1), (1, 0), (0, -1), (-1, 0)];
if (1, 0) in dirs {
    Println("east is valid");
}
```

## Safe Indexing with `.get()`

Use `.get(index, default)` to safely access an element by index. If the index is out of bounds, the default value is returned instead of panicking:

```zenth
let parts = "a,b,c".split(",");
let first = parts.get(0, "");     // "a"
let fourth = parts.get(3, "");    // "" (out of bounds)
let neg = parts.get(-1, "none");  // "none" (negative index)

// Chainable with other methods
let val = parts.get(2, "").strip();
```

This is especially useful for parsing lines with optional fields:

```zenth
let fields = line.split(",");
let name = fields.get(0, "");
let email = fields.get(1, "");
let role = fields.get(2, "member");  // default to "member" if missing
```

Use `.last()` to read the final element directly:

```zenth
let vals = [10, 20, 30];
Println(vals.last());   // 30

let empty: Array(Int) = [];
Println(empty.last());  // 0 (zero value for element type)
```

## Modifying Arrays

Zenth provides methods to append, prepend, and remove elements from an array. The array must be assigned to a mutable `var` to use these methods.

### Index Assignment

Assign directly to an index using bracket notation. The array must be a mutable `var`:

```zenth
var nums = [10, 20, 30];
nums[1] = 99;            // [10, 99, 30]
nums[0] = nums[0] + 5;   // [15, 99, 30]
```

Index assignment on an immutable `let` binding is a compile-time error.

### Adding Elements

- `.add(value)` appends an element to the end of the array.
- `.push(value)` prepends an element to the beginning of the array.
- `.extend(other)` appends all elements from another array of the same type.

```zenth
var items = [2, 3];
items.add(4);   // [2, 3, 4]
items.push(1);  // [1, 2, 3, 4]

var nums = [1, 2];
nums.extend([3, 4, 5]);  // [1, 2, 3, 4, 5]
```

### Inserting Elements

- `.insert(index, value)` inserts an element at the specified index, shifting later elements right.

```zenth
var nums = [1, 2, 4, 5];
nums.insert(2, 3);  // [1, 2, 3, 4, 5]
```

### Removing Elements

- `.pop()` removes and returns the last element of the array.
- `.pop(index)` removes and returns the element at the specified index.
- `.remove(index)` removes the element at the specified index (discards it).

```zenth
var letters = ["a", "b", "c", "d"];
let last = letters.pop();    // "d", letters is now ["a", "b", "c"]
let first = letters.pop(0);  // "a", letters is now ["b", "c"]

var items = [10, 20, 30];
items.remove(1);  // removes 20, items is now [10, 30]
```

Use `.remove()` instead of `.pop()` when you don't need the removed value.

### Rotating Elements

- `.rotate()` rotates elements left by 1 position in place (moves the first element to the end).
- `.rotate(n)` rotates elements in place by `n` positions: positive `n` rotates left, negative `n` rotates right.

The array must be declared with `var` (calling `.rotate()` on a `let` binding is a compile-time error).

```zenth
var a = ["a", "b", "c"];
a.rotate();     // ["b", "c", "a"]  (default 1: rotate left by 1)
a.rotate(-1);   // ["a", "b", "c"]  (negative: rotate right by 1)
a.rotate(2);    // ["c", "a", "b"]  (rotate left by 2)
```

Counts larger than the array length wrap around automatically, and rotating an empty or single-element array is a no-op:

```zenth
var nums = [1, 2, 3, 4];
nums.rotate(5);   // [2, 3, 4, 1]  (same as rotate(1))
nums.rotate(-2);  // [4, 1, 2, 3]  (rotate right by 2)
nums.rotate(0);   // [4, 1, 2, 3]  (no change)
```

## Max and Min

Use `.max()` and `.min()` to find the largest and smallest elements of a numeric array:

```zenth
let nums = [3, 1, 4, 1, 5, 9, 2, 6];
Println(nums.max());       // 9
Println(nums.min());       // 1

let floats = [3.14, 2.71, 1.41];
Println(floats.max());     // 3.14
Println(floats.min());     // 1.41
```

These methods work on any numeric array (`Int`, `Float`) and panic at runtime if called on an empty array.

## Sum

Use `.sum()` to compute the sum of a numeric array:

```zenth
let nums = [1, 2, 3, 4, 5];
Println(nums.sum());       // 15

let floats = [1.5, 2.5, 3.0];
Println(floats.sum());     // 7
```

Returns zero for empty arrays.

## Sorted

Use `.sorted()` to get a new sorted copy of an array. Works on numeric and string arrays:

```zenth
let unsorted = [3, 1, 4, 1, 5, 9];
let s = unsorted.sorted();  // [1, 1, 3, 4, 5, 9]
// unsorted is unchanged

let words = ["banana", "apple", "cherry"];
let sw = words.sorted();  // ["apple", "banana", "cherry"]
```

Pass `"desc"` to sort in descending order (largest to smallest), or `"asc"` for ascending (smallest to largest, the default):

```zenth
let nums = [3, 1, 4, 1, 5];
let asc = nums.sorted("asc");    // [1, 1, 3, 4, 5]
let desc = nums.sorted("desc");  // [5, 4, 3, 1, 1]

let words = ["banana", "apple", "cherry"];
let rev = words.sorted("desc");  // ["cherry", "banana", "apple"]
```

The original array is not modified. Strings are sorted lexicographically.

## Reduce

Use `.reduce()` to combine all elements into a single value using a closure that takes an accumulator and element:

```zenth
let nums = [1, 2, 3, 4, 5];

// Sum all elements
let total = nums.reduce(fn(a, b) a + b);
Println(total);  // 15

// Product with initial value
let product = nums.reduce(fn(a, b) a * b, 1);
Println(product);  // 120

// Find max using reduce
let biggest = nums.reduce(fn(a, b) if a > b { a } else { b });
Println(biggest);  // 5
```

Without an initial value, the first element is used as the starting accumulator and reduction begins from the second element. Calling `reduce()` on an empty array without an initial value panics at runtime.

With an initial value, reduction starts from that value and processes all elements:

```zenth
let nums = [1, 2, 3];
let sum_from_100 = nums.reduce(fn(a, b) a + b, 100);
Println(sum_from_100);  // 106
```

Works on any array type — numeric, string, etc. The closure must take two parameters of the element type and return the same type.

## Join

Use `.join(separator)` to concatenate all elements of a string array into a single string, with the given separator between each element:

```zenth
let words = ["hello", "world"];
Println(words.join(" "));      // "hello world"

let csv = ["a", "b", "c"];
Println(csv.join(","));        // "a,b,c"

// Empty separator concatenates directly
let letters = ["x", "y", "z"];
Println(letters.join(""));     // "xyz"

// Multi-character separator
let parts = ["2026", "03", "15"];
Println(parts.join("-"));      // "2026-03-15"
```

Only works on `Array(Str)`. Calling `.join()` on a non-string array is a compile-time error.

## Counts

Use `.counts()` to count occurrences of each element in an array, returning a `Hashmap(T, Int)`:

```zenth
let words = ["apple", "banana", "apple", "cherry", "apple"];
let freq = words.counts();
Println(freq["apple"]);       // 3
Println(freq["banana"]);      // 1
Println(freq.sorted_keys());  // ["apple", "banana", "cherry"]

let nums = [1, 2, 2, 3, 3, 3];
let num_counts = nums.counts();
Println(num_counts[3]);       // 3
```

`.counts()` works with any comparable element type (built-in primitives, enums, tuples of comparable types, and objects using value-based equality):

```zenth
let pts = [Tuple(1, 2), Tuple(1, 2), Tuple(3, 4)];
let tc = pts.counts();
Println(tc[Tuple(1, 2)]);     // 2
```

Calling `.counts()` on an array of non-comparable elements (such as `Array(Array(Int))`) or an untyped empty array (`[]`) is a compile-time error.

## Enumerate

Use `.enumerate()` to pair each element with its index, returning an `Array(Tuple(Int, T))`:

```zenth
let fruits = ["apple", "banana", "cherry"];
let indexed = fruits.enumerate();
for pair in indexed {
    Println("{pair.0}: {pair.1}");
}
// 0: apple
// 1: banana
// 2: cherry
```

This is especially useful with `.filter()` and `.map()` when you need access to the original index during functional-style chaining. Closures with multiple parameters automatically destructure the tuple:

```zenth
let items = ["foo", "bar", "baz", "qux"];

// Filter with index access
let evens = items.enumerate().filter(fn(i, v) i % 2 == 0);
for pair in evens {
    Println("{pair.0}: {pair.1}");
}
// 0: foo
// 2: baz

// Map with index access
let labeled = items.enumerate().map(fn(i, s) "{i}: {s}");
// ["0: foo", "1: bar", "2: baz", "3: qux"]

// Full pipeline: enumerate + filter + map
let tasks = ["done", "active", "done", "active"];
let active_ids = tasks.enumerate()
    .filter(fn(i, t) t == "active")
    .map(fn(i, t) i + 1);
// [2, 4]  (1-based line numbers of active tasks)
```

When a closure passed to `.filter()` or `.map()` has the same number of parameters as the tuple elements, each parameter receives the corresponding tuple element (index, value). You can also use a single parameter and access `.0` / `.1` on the tuple.

## Transforming Arrays

Use `.map()` to transform each element and `.filter()` to select elements:

```zenth
let numbers = [1, 2, 3, 4, 5];

// Double each element
let doubled = numbers.map(fn(x) x * 2);
// [2, 4, 6, 8, 10]

// Keep only even numbers
let evens = numbers.filter(fn(x) x % 2 == 0);
// [2, 4]

// Chaining
let result = numbers.filter(fn(x) x > 2).map(fn(x) x * 10);
// [30, 40, 50]
```

Closures with a block body use explicit `return`:

```zenth
let processed = numbers.map(fn(x: Int) -> Int {
    let y = x + 10;
    return y;
});
```

## Searching and Testing (`.any()`, `.all()`, `.find()`)

Use `.any()`, `.all()`, and `.find()` with a predicate closure or function (`Fn(T) -> Bool`) to test elements or locate the first match. All three short-circuit as soon as the result is known.

### `.any(predicate)`

Returns `true` if at least one element satisfies the predicate, or `false` otherwise (returns `false` on an empty array):

```zenth
let nums = [1, 3, 5, 6, 7];
Println(nums.any(fn(x) x % 2 == 0));   // true
Println(nums.any(fn(x) x > 10));       // false

let empty: Array(Int) = [];
Println(empty.any(fn(x) x > 0));       // false
```

### `.all(predicate)`

Returns `true` if every element satisfies the predicate, or `false` as soon as one element does not (returns `true` on an empty array):

```zenth
let evens = [2, 4, 6, 8];
Println(evens.all(fn(x) x % 2 == 0));  // true
Println(evens.all(fn(x) x < 5));       // false

let empty: Array(Int) = [];
Println(empty.all(fn(x) x > 0));       // true
```

### `.find(predicate)`

Returns a `Tuple(T, Bool)` containing the first matching element and `true`, or `(zero_value, false)` if no element matches. Destructure the result with `let (val, found) = ...`:

```zenth
let nums = [1, 3, 5, 6, 7];
let (first_big, found) = nums.find(fn(x) x > 4);
if found {
    Println("Found: {first_big}");     // Found: 5
}

let (missing, ok) = nums.find(fn(x) x > 100);
Println("{missing}, {ok}");            // 0, false
```

Works with objects, strings, named functions, and pipelines:

```zenth
obj User {
    name: Str;
    age: Int;
}

fn is_even(x: Int) -> Bool {
    return x % 2 == 0;
}

let users = [User(name="Alice", age=25), User(name="Bob", age=35)];
let (adult, ok) = users.find(fn(u) u.age >= 30);
if ok {
    Println(adult.name);               // Bob
}

// Named function as predicate
let has_even = [1, 3, 4].any(is_even); // true

// Functional pipelines
let has_big_square = [1, 2, 3, 4, 5].map(fn(x) x * x).any(fn(x) x > 20);  // true
let (pair, found) = ["apple", "banana", "cherry"]
    .enumerate()
    .find(fn(i, w) i > 0 && w.starts_with("c"));
// pair.0 == 2, pair.1 == "cherry", found == true
```

## Destructuring

Use array destructuring to bind array elements directly to variables. The syntax mirrors slice literals: `let [a, b, c] = expr`:

```zenth
let nums = [10, 20, 30];
let [a, b, c] = nums;
Println(a);  // 10
Println(b);  // 20
Println(c);  // 30
```

Works with `let`, `var`, and `const`:

```zenth
var [x, y] = [1, 2];
x = 99;      // ok: x is mutable
```

Use `_` to discard positions you don't need:

```zenth
let [first, _, third] = [1, 2, 3];
Println(first);  // 1
Println(third);  // 3
```

Especially useful with method chains:

```zenth
let line = "12x4x8";
let [l, w, h] = line.split("x").to_int().sorted();
Println(l);  // 4
Println(w);  // 8
Println(h);  // 12
```

The number of binding names must not exceed the array length at runtime; a runtime panic occurs if the array is too short.

## JSON Serialization

Convert any array to a JSON string with `.json()`. Pass `pretty=true` (default 2-space indent) and optionally `indent=N` for formatted output:

```zenth
let nums = [1, 2, 3];
Println(nums.json());                 // [1,2,3]
Println(nums.json(pretty=true));
// [
//   1,
//   2,
//   3
// ]

obj Dog {
    name: Str;
    breed: Str;
}

let dogs = [Dog(name="Stark", breed="Husky")];
Println(dogs.json(pretty=true, indent=4));
// [
//     {
//         "name": "Stark",
//         "breed": "Husky"
//     }
// ]
```

## Example

```zenth
fn sum(numbers: Array(Int)) -> Int {
    var total = 0;
    for n in numbers {
        total += n;
    }
    return total;
}

fn main() {
    let data = [1, 2, 3, 4, 5];
    Println("Sum: {sum(data)}");
}
```
