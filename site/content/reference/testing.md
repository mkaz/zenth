---
title: "Testing"
weight: 16
---

Zenth has a built-in test runner that discovers and runs test functions. You can write tests either in dedicated `*_test.zn` files (typically in a `tests/` directory) or inline inside any normal `.zn` file alongside your program code and `fn main()`.

## Writing Tests

### Dedicated Test Files

Create a file ending with `_test.zn` in a `tests/` directory and define test functions that start with `test_`:

```zenth
// tests/math_test.zn

fn test_addition() {
    AssertEq(2 + 3, 5);
}

fn test_negative_numbers() {
    AssertEq(-3 + 3, 0);
    Assert(-1 < 0);
}
```

Dedicated test files do not need a `fn main()` -- the test runner generates one automatically.

### Inline Tests in Normal Files

You can also place `fn test_*()` functions directly in a regular `.zn` file alongside `fn main()` and your application functions:

```zenth
// calc.zn

fn add(a: Int, b: Int) -> Int {
    return a + b;
}

fn factorial(n: Int) -> Int {
    if n <= 1 {
        return 1;
    }
    return n * factorial(n - 1);
}

fn main() {
    Println("5! = " + Str(factorial(5)));
}

fn test_add() {
    AssertEq(add(2, 3), 5);
    AssertEq(add(-1, 1), 0);
}

fn test_factorial() {
    AssertEq(factorial(0), 1);
    AssertEq(factorial(5), 120);
}
```

Run the inline tests directly against the file:

```sh
zenth test calc.zn
```

How inline tests behave in each mode:

- **`zenth test calc.zn`**: Runs every top-level `fn test_*()` function and skips `fn main()`. Top-level functions, types, objects, enums, and variables in the file are all available to the tests.
- **`zenth build calc.zn` / `zenth run calc.zn`**: Type-checks all `fn test_*()` functions (so broken tests are caught on every build), then omits them from the generated Go code and compiled binary. Non-test code cannot call `test_*` functions directly.
- **Local modules**: Library `.zn` files imported via `import "./mod"` can also include inline `fn test_*()` functions. Those test functions are omitted from the compiled module package and can be run directly with `zenth test mod.zn`.

## Assertions

Two assertion functions are available in all Zenth programs, not just test files:

### Assert(condition[, message])

Panics if `condition` is `false`, reporting the file, line number, and optional `Str` message:

```zenth
Assert(Len("hello") == 5);
Assert(x > 0, "x must be positive");
Assert(items.exists("key"), "missing expected key");
```

On failure (without message):
```
assert failed at tests/math_test.zn:4
```

On failure (with message):
```
assert failed at tests/math_test.zn:5: x must be positive
```

### AssertEq(got, expected[, message])

Panics if `got != expected`, reporting the file, line, optional `Str` message, and both values:

```zenth
AssertEq(add(2, 3), 5);
AssertEq(name.upper(), "ALICE", "name should be uppercased");
AssertEq(Len(items), 3, "expected 3 items");
```

On failure (without message):
```
assert_eq failed at tests/math_test.zn:8
  expected: 5
       got: 4
```

On failure (with message):
```
assert_eq failed at tests/math_test.zn:9: name should be uppercased
  expected: ALICE
       got: alice
```

`AssertEq` uses the `==` operator, so `got` and `expected` must be the same comparable type. The optional message must be a `Str` (string literals or dynamic string expressions both work).

## Running Tests

Run all tests in the default `tests/` directory:

```sh
zenth test
```

Run tests in a specific directory (discovers all `*_test.zn` files as well as any regular `.zn` files containing `fn test_*` functions, silently skipping `.zn` files with no test functions):

```sh
zenth test path/to/dir/
```

Run a single test file or any normal `.zn` file containing `test_*` functions:

```sh
zenth test tests/math_test.zn
zenth test calc.zn
```

Show `Print` / `Println` output from all tests (including passing tests) with `-v` or `--verbose`:

```sh
zenth test -v
zenth test -v tests/math_test.zn
zenth test --verbose calc.zn
```

If you run `zenth test` directly on a single `.zn` file that contains no `test_*` functions, it reports an error and exits with status `1`.

## Debugging Tests and Capturing Output

Each test captures any output written with `Print` or `Println` (including output from imported modules):

- **Default (`zenth test`)**: Output from **passing** tests is hidden to keep test runs clean. Output from **failing** tests is always displayed right above the assertion failure message.
- **Verbose (`zenth test -v` / `zenth test --verbose`)**: Output from **all** tests (both passing and failing) is displayed under each test result.

```zenth
// tests/debug_test.zn

fn double(n: Int) -> Int {
    return n * 2;
}

fn test_double_ok() {
    let result = double(4);
    Println("double(4) = {result}");
    AssertEq(result, 8);
}

fn test_double_fail() {
    let result = double(4);
    Println("computed result = {result}");
    AssertEq(result, 10);
}
```

Running `zenth test tests/debug_test.zn` shows output only for the failing test:

```
tests/debug_test.zn
  test_double_ok ... PASS
  test_double_fail ... FAIL
    computed result = 8
    assert_eq failed at tests/debug_test.zn:16
      expected: 10
           got: 8

1 passed, 1 failed
```

Running `zenth test -v tests/debug_test.zn` shows output for every test:

```
tests/debug_test.zn
  test_double_ok ... PASS
    double(4) = 8
  test_double_fail ... FAIL
    computed result = 8
    assert_eq failed at tests/debug_test.zn:16
      expected: 10
           got: 8

1 passed, 1 failed
```

## Output Format

The test runner prints results in plain text:

```
tests/math_test.zn
  test_addition ... PASS
  test_negative_numbers ... PASS
tests/strings_test.zn
  test_upper ... PASS
  test_split ... FAIL
    assert_eq failed at tests/strings_test.zn:12
      expected: 3
           got: 2

3 passed, 1 failed
```

The exit code is `0` if all tests pass, `1` if any test fails.

## Testing with Module Imports

Test files can import local modules just like regular programs. Use `../` to navigate from the `tests/` directory to your source modules:

```
project/
  src/
    task.zn          ← module with Task obj and parse_task fn
  tests/
    task_test.zn     ← imports ../src/task
```

```zenth
// src/task.zn
obj Task {
    name: Str;
    state: Str;
}

fn parse_task(line: Str) -> Task {
    return Task(name=line, state="todo");
}
```

```zenth
// tests/task_test.zn
import "../src/task";

fn test_parse_task() {
    let t = task.parse_task("buy milk");
    AssertEq(t.name, "buy milk");
    AssertEq(t.state, "todo");
}

fn test_construct_task() {
    let t = task.Task(name="clean", state="done");
    AssertEq(t.name, "clean");
    AssertEq(t.state, "done");
}
```

Module imports in test files support all the same features as in regular programs: function calls, object constructors with named arguments, method calls, and qualified type annotations like `Array(task.Task)`.

**Important:** Import paths must start with `./` or `../` to be recognized as local modules. Writing `import "src/task"` without the prefix will produce an error.

## Conventions

- Test files: dedicated `*_test.zn` files (default directory `tests/`), or inline `fn test_*()` functions in any `.zn` file
- Test functions: top-level `fn test_*()` with no parameters (declaring parameters on a `fn test_*` function is an error when running `zenth test`)
- One `tests/` directory at the project root is the default location when running `zenth test` with no arguments
- During `zenth build` and `zenth run`, `fn test_*` functions are type-checked and then omitted from the generated binary
- Use `Assert` for boolean conditions, `AssertEq` for value comparison
- Helper functions (without the `test_` prefix) can be defined in test files and called from test functions

## Example: Testing an Object

```zenth
// tests/rectangle_test.zn

obj Rectangle {
    width: Float;
    height: Float;

    fn area() -> Float {
        return self.width * self.height;
    }
}

fn test_area() {
    let r = Rectangle(width=3.0, height=4.0);
    AssertEq(r.area(), 12.0);
}

fn test_zero_area() {
    let r = Rectangle(width=0.0, height=100.0);
    AssertEq(r.area(), 0.0);
}
```

## Example: Testing with Collections

```zenth
// tests/collections_test.zn

fn test_array_operations() {
    let nums = [3, 1, 4, 1, 5];
    AssertEq(nums.max(), 5);
    AssertEq(nums.min(), 1);
    AssertEq(nums.sum(), 14);

    let sorted = nums.sorted();
    AssertEq(sorted[0], 1);
    AssertEq(sorted[4], 5);
}

fn test_hashmap_lookup() {
    var scores = Hashmap(Str,Int);
    scores["alice"] = 95;
    scores["bob"] = 80;

    Assert(scores.exists("alice"));
    AssertEq(scores["alice"], 95);
    AssertEq(Len(scores), 2);
}
```
