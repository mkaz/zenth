# Zenth for Sublime Text

Syntax highlighting, indentation rules, comment toggling, and build system support for the [Zenth](https://github.com/mkaz/zenth) programming language (`.zn` files) in Sublime Text 3 (build 3092+) and Sublime Text 4.

## Included Files

- `Zenth.sublime-syntax` — Syntax definition (keywords, types, built-ins, string interpolation, triple-quoted strings, comments, operators, and symbol indexing for GoTo Symbol)
- `Comments.tmPreferences` — Line (`// `) and block (`/* ... */`) comment toggling (`Cmd+/` / `Ctrl+/`)
- `Indentation Rules.tmPreferences` — Auto-indentation for braces, brackets, and parentheses
- `Zenth.sublime-settings` — Default editor settings for `.zn` files (4-space indentation)
- `Zenth.sublime-build` — Build system (`Cmd+B` / `Ctrl+B`) with variants for `zenth run`, `zenth build`, `zenth test`, and `zenth build --emit-go`
- `syntax_test_zenth.zn` — Sublime Text syntax test suite

## Installation

### Option 1: Install as an unpacked package (recommended)

Copy or symlink `extras/sublime` as a `Zenth` folder inside Sublime Text's `Packages` directory (you can find it via **Preferences → Browse Packages…** in Sublime Text):

**macOS:**
```sh
cp -r extras/sublime ~/Library/Application\ Support/Sublime\ Text/Packages/Zenth
# or symlink for live updates:
ln -s "$(pwd)/extras/sublime" ~/Library/Application\ Support/Sublime\ Text/Packages/Zenth
```

**Linux:**
```sh
cp -r extras/sublime ~/.config/sublime-text/Packages/Zenth
```

**Windows (PowerShell):**
```powershell
Copy-Item -Recurse extras\sublime "$env:APPDATA\Sublime Text\Packages\Zenth"
```

### Option 2: Build and install a `.sublime-package` archive

A `.sublime-package` file is a ZIP archive of the package files placed in Sublime Text's `Installed Packages` directory:

```sh
(cd extras/sublime && zip -r ../Zenth.sublime-package \
  Zenth.sublime-syntax \
  Comments.tmPreferences \
  "Indentation Rules.tmPreferences" \
  Zenth.sublime-settings \
  Zenth.sublime-build)
```

Then move `extras/Zenth.sublime-package` into:
- **macOS:** `~/Library/Application Support/Sublime Text/Installed Packages/`
- **Linux:** `~/.config/sublime-text/Installed Packages/`
- **Windows:** `%APPDATA%\Sublime Text\Installed Packages\`

Restart Sublime Text (or reopen any `.zn` file) to activate the syntax.

## Build System

With a `.zn` file open, select **Tools → Build System → Zenth** (or **Automatic**):

- **`Cmd+B` / `Ctrl+B`** — Run the current file (`zenth run`)
- **`Cmd+Shift+B` / `Ctrl+Shift+B`** — Choose a variant: **Build**, **Test**, or **Emit Go**

## Running Syntax Tests

Open `syntax_test_zenth.zn` in Sublime Text (after installing the package into `Packages/Zenth`) and run **Tools → Build With… → Syntax Tests** (or press `Cmd+Shift+B` and select **Syntax Tests**).
