# <img src="extras/branding/zenth-enso-trans.png" alt="Zenth logo" width="48" /> Zenth

A programming language built to match my personal tastes.

Zenth takes the parts I like from Python and Go and mashes them up into something hopefully consistent and simple. I like Python's readability and ease of use, and Go's compilation to a binary and toolset. For example, Zenth uses curly braces and semicolons instead of whitespace to define structure, requires types to be used (using inference where it can), and simplifies object creation and usage.

Zenth language transpiles to Go and then compiled to a native binary using Go's toolchain, so it has the performance, garbage collection, and cross-compilation benefits of Go.

**Note:** This is a personal project. It's fun to hack on and pleasant to write small programs in, but probably shouldn't be used for anything too serious.

## What it looks like

```zenth
fn main() {
    let name = "World";
    Println("Hello, {name}!");

    let numbers = [1, 2, 3, 4, 5];
    for i, n in numbers {
        Println("{i}: {n}");
    }
}
```

## A slightly bigger example

```zenth
obj Circle {
    radius: Float;

    fn area() -> Float {
        return 3.14159 * self.radius * self.radius;
    }
}

fn fizzbuzz(n: Int) -> Str {
    return if n % 15 == 0 { "FizzBuzz" }
      else if n % 3 == 0  { "Fizz" }
      else if n % 5 == 0  { "Buzz" }
      else                 { Str(n) };
}

fn main() {
    let c = Circle(radius=5.0);
    Println("Area: {c.area()}");

    for i in Range(1, 21) {
        Println(fizzbuzz(i));
    }
}
```

## Quick start

You need [Go](https://go.dev/dl/) 1.26+ and optionally [just](https://github.com/casey/just).

```sh
git clone https://github.com/mkaz/zenth.git
cd zenth
just build
```

Write a program:

```zenth
fn main() {
    Println("Hello from Zenth!");
}
```

Run it:

```sh
zenth run hello.zn
```

Or compile to a binary:

```sh
zenth build hello.zn
./hello
```

## Documentation

Full documentation is available at **[mkaz.github.io/zenth](https://mkaz.github.io/zenth/)** — including tutorials, how-to guides, language reference, and design explanation. The reference markdown files live in [`site/content/reference/`](site/content/reference/) (symlinked at [`docs/`](docs/)).

## Editor support

### Vim 

Vim/Neovim syntax highlighting is included in `extras/vim/`. To install, copy or symlink it into your Vim config:

```sh
cp -r extras/vim/* ~/.vim/
# or for Neovim
cp -r extras/vim/* ~/.config/nvim/
```

### Cot Editor

Import the `extras/cot/Zenth.yml` from Settings -> Format.

### Gram & Zed

A Tree-sitter syntax highlighting extension for [Gram](https://gram-editor.com/) and [Zed](https://zed.dev/) is included in `extras/gram/`.

- **Gram:** Open Extensions → **Install Local** (or run `gram: install extension from folder`) and select `extras/gram/`.
- **Zed:** Open the Command Palette → **`zed: install dev extension`** and select `extras/gram/`.

See [`extras/gram/README.md`](extras/gram/README.md) for local development details.

### Sublime Text

A Sublime Text syntax definition package is included in `extras/sublime/`. Copy or symlink it into your Sublime Text `Packages` directory (for example on macOS):

```sh
cp -r extras/sublime ~/Library/Application\ Support/Sublime\ Text/Packages/Zenth
```

See [`extras/sublime/README.md`](extras/sublime/README.md) for Linux/Windows paths, `.sublime-package` packaging, and build system details.

### Visual Studio Code

A VS Code language extension (syntax highlighting, language configuration, snippets, and compiler problem matcher) is included in `extras/vscode/`. Copy or symlink it into your VS Code extensions directory:

```sh
cp -r extras/vscode ~/.vscode/extensions/mkaz.zenth-0.1.0
```

See [`extras/vscode/README.md`](extras/vscode/README.md) for Windows paths, `.vsix` packaging, and `tasks.json` integration.

### LLMs

A skill is available at `extras/skill` to provide guidance to your LLM on how to
write Zenth programs. Copy the `skill` directory to your providers skills
folder, renaming to `zenth`. For Claude Code:

```sh
cp -r extras/skill ~/.claude/skills/zenth
```


## License

MIT
