# Zenth for Visual Studio Code

Syntax highlighting, language configuration, code snippets, and compiler problem matcher for the [Zenth](https://github.com/mkaz/zenth) programming language (`.zn` files) in Visual Studio Code.

## Features

- **Syntax Highlighting** (`syntaxes/zenth.tmLanguage.json`)
  - Keywords, control flow, imports (`import`, `import_go`, `as`), storage modifiers (`let`, `var`, `const`)
  - Declarations (`fn`, `obj`, `enum`, `interface`, `type`)
  - Built-in types (`Int`, `Float`, `Bool`, `Str`, `Byte`, `Date`, `File`, `Array`, `Tuple`, `Hashmap`, `Set`, `Fn`)
  - Built-in functions, math functions, `Args` module, and constants (`true`, `false`, `nil`, `INT_MAX`, `INT_MIN`, `self`)
  - Double-quoted strings, single-quoted raw strings, triple-quoted multi-line strings, escape sequences, and `{expression}` string interpolation
  - Line (`//`, `#`) and block (`/* ... */`) comments
  - Numeric literals with underscores (`1_000_000`, `3.14_15`), operators, enum variants, function/method calls, and tuple indices (`.0`, `.1`)
- **Language Configuration** (`language-configuration.json`)
  - Line (`//`) and block (`/* ... */`) comment toggling
  - Auto-closing and surrounding brackets/quotes, bracket pair colorization
  - Smart indentation rules and code folding (`// #region` / `// #endregion`)
- **Code Snippets** (`snippets/zenth.json`)
  - `main`, `fn`, `fnv`, `test`, `obj`, `enum`, `type`, `if`, `ife`, `ifex`, `fori`, `forin`, `foridx`, `forr`, `match`, `matche`, `pr`/`println`, `imp`, `impgo`, `hm`, `hmd`, `set`, `flag`, `file`, `assert`, `asserteq`
- **Problem Matcher** (`$zenth`)
  - Parses Zenth compiler error diagnostics (`file.zn:line:col: message`) in VS Code tasks

## Installation

### Option 1: Install locally (copy or symlink)

Copy or symlink `extras/vscode` into your VS Code extensions directory and reload VS Code:

**macOS / Linux:**
```sh
cp -r extras/vscode ~/.vscode/extensions/mkaz.zenth-0.1.0
# or symlink for live updates:
ln -s "$(pwd)/extras/vscode" ~/.vscode/extensions/mkaz.zenth-0.1.0
```

**Windows (PowerShell):**
```powershell
Copy-Item -Recurse extras\vscode "$env:USERPROFILE\.vscode\extensions\mkaz.zenth-0.1.0"
```

Then restart VS Code (or run **Developer: Reload Window** from the Command Palette).

### Option 2: Package and install as a `.vsix`

Using [`@vscode/vsce`](https://github.com/microsoft/vscode-vsce):

```sh
cd extras/vscode
npx @vscode/vsce package
code --install-extension zenth-0.1.0.vsix
```

## Build & Test Tasks

Add a `.vscode/tasks.json` file to your Zenth project to run, build, or test `.zn` files with clickable compiler diagnostics using the `$zenth` problem matcher:

```json
{
  "version": "2.0.0",
  "tasks": [
    {
      "label": "Zenth: Run File",
      "type": "shell",
      "command": "zenth",
      "args": ["run", "${file}"],
      "group": {
        "kind": "build",
        "isDefault": true
      },
      "problemMatcher": "$zenth"
    },
    {
      "label": "Zenth: Build File",
      "type": "shell",
      "command": "zenth",
      "args": ["build", "${file}"],
      "group": "build",
      "problemMatcher": "$zenth"
    },
    {
      "label": "Zenth: Run Tests",
      "type": "shell",
      "command": "zenth",
      "args": ["test"],
      "group": "test",
      "problemMatcher": "$zenth"
    }
  ]
}
```
