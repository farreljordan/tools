# tools

One fast desktop window for small utilities. Go + [Gio](https://gioui.org), GPU-rendered, no webview, no HTML.

The container owns the rail, routing, keyboard focus, light/dark theme and the one global search field (`Cmd/Ctrl+K`). Tools are self-contained modules behind `tool.Tool`; adding one is a folder plus one registration line, and the shell does not change.

Ships with **JSON** and **Base64**.

![JSON tree view](docs/screenshot-json.png)

## JSON

The primary workflow is one click per step, and every step shows a toast in
the bottom-right corner (it fades on its own and never takes focus):

1. **Paste** — the `+` button opens a paste-first *New tab* page. *Paste from
   clipboard* (`Cmd/Ctrl+V`) accepts plain JSON or escaped log JSON
   (`{\"a\":1}`, a quoted string, or shell-style `'{\n  "a": 1}'` wrapped in
   single quotes or backticks). Escapes are detected and unescaped, and the
   tree is shown.
2. **Unescape / Escape** — joined toolbar buttons. *Unescape* decodes escaped
   text (again, for double-escaped payloads). If the result
   is not valid JSON yet, the quotes and escapes are still removed and the
   status says where the error is (*Fix in Raw*). *Escape* turns
   the document into one JSON string literal (Raw shows it), ready to
   copy. No transform switches between Tree and Raw: you stay in the view
   you were in. Escape is a view: the document stays JSON, so Tree, Pretty and
   Minify keep working and the output stays escaped (the button reads
   *Escaped*); *Unescape* or *Undo* turns it off, and *Edit* edits the JSON.
3. **Edit in Tree or Raw** — edit right in the tree: double-click or
   `Enter` edits a value, `F2` renames a key, `N` adds a key/item below
   (`Shift+N` inside an object/array), `D` duplicates, `Del` deletes; the same
   actions are in the right-click menu and the Inspect panel's *Structure*
   section. Each edit is one undoable step. Rules that keep the JSON valid:
   anything that parses as JSON is used as typed (`42`, `true`, `null`,
   `"text"`, `{}`, `[]`), other input is saved as text, and input that starts
   like JSON (`{ [ "`) but does not parse is refused with the reason; keys
   cannot repeat a sibling's; the root cannot be deleted. Pretty documents
   keep their indentation. Whole objects/arrays can also be edited as text in
   Raw (`Cmd/Ctrl+E`). Raw edits are applied when you switch back to
   Tree, transform or save. Invalid text is kept too: the document is marked
   invalid (status bar and Raw strip), can still be saved and searched, and
   Pretty/Minify/Escape wait until it is fixed.

   ![Editing in the tree](docs/screenshot-tree-context.png)
4. **Pretty / Minify** — joined toolbar buttons; work from Tree or Raw.
5. **Copy** — the primary button copies exactly what Raw shows, or the whole
   document in Tree. *Copy value* / *Copy path* are in the Inspect panel.
6. **Save** — `Cmd/Ctrl+S`. New documents open the Library dialog (name +
   folder); Library documents are saved in place; files opened from disk are
   written back to that file. Saving a document that is not valid JSON yet
   works and says so in the toast.

Every transform replaces the document bytes (via a memory-mapped temp copy),
so Tree and Raw always agree. **Undo** (`Cmd/Ctrl+Z`, `Cmd/Ctrl+Shift+Z` to
redo) first undoes typing in Raw (grouped by pauses), then steps back through
the last 20 document versions.

![Paste-first New tab](docs/screenshot-start.png)
![Escaped result in Raw, with toasts](docs/screenshot-escape.png)

### Layout

- **Tab strip**: document tabs (an orange dot marks unsaved changes), `+` for
  a New tab, and *Library* and the panel toggle (a window-with-side-pane icon,
  filled while the panel is shown) on the right.
- **Toolbar**: `Tree | Raw`, *Edit*, `[Unescape | Escape]`, `[Pretty | Minify]`,
  then icon buttons for *Expand all*, *Collapse all* and *Undo*; on the right
  the *Find* icon, *Save*, **Copy**, and the grouped `…` menu. Conventional
  actions use icons (Material Design glyphs); icon-only buttons show their
  name and shortcut in a tooltip after a short hover. When the window is narrow, lower-priority controls move out of the
  toolbar; they stay in the Actions panel and the `…` menu.
- **Side panel** (same in Tree and Raw; hide or show it with *Panel* or
  `Cmd/Ctrl+\`): *Inspect* (selected node, inline value editor),
  *Actions* (View / Transform / Copy / File groups) and *File* (where the
  document is stored, defaults for new documents).
- **Status bar**: a fixed-height status chip (`Valid JSON`, `Invalid · line 3,
  col 7`, `Unsaved`), the selected path, size and storage. Clicking an error
  chip jumps to the error. Raw has its own one-line strip with *Go to error*;
  nothing above the editor moves when the JSON becomes invalid.
- **Scrollbars** on every scrolling area (Tree, Raw, side panel, Library,
  menus, search results); they hide when everything fits and can be dragged.
- **Resizing**: the sidebar's and the side panel's edges show a small grip,
  switch to a resize cursor and light up on hover; drag to resize (both are
  remembered).
- **Right-click**: on a tree row — *Copy value*, *Copy key*, *Copy path*,
  *Expand/Collapse*, *Edit in Raw*; in Raw — *Copy* (or *Copy all*), *Cut*,
  *Paste*, *Select all*, *Edit text*.

![Inline error in Raw](docs/screenshot-raw.png)
![Grouped actions](docs/screenshot-actions.png)
![Tree value edit](docs/screenshot-tree-edit.png)

### Library

Saved documents live in the in-app Library (*Default* plus folders; *Default* is the top level and was called *Root* before). The Library
dialog shows folders with file counts, file names, sizes and friendly dates,
empty-folder and empty-Library states, *New folder*, two-step *Delete*, and
*Open* (double-click or Enter). Saving asks for a name and a folder; an
existing name asks before replacing. The New tab page lists recent Library
files. The OS storage location is an implementation detail; deleting is only
offered for Library documents, never for files opened from disk.

![Library](docs/screenshot-library.png)
![Save dialog](docs/screenshot-save.png)

### Search

`Cmd/Ctrl+F` finds in the active document; `Cmd/Ctrl+K` searches all open
documents *and* every JSON file in the Library, then jumps to the match.
Documents that are not valid JSON yet are searched as plain text (results
show the line) and open in Raw with the match selected.
Opening a hit from Tree expands the path to it and keeps the other branches
as they were (only containers too large to index cheaply fall back to a
focused view); opening a hit from Raw stays in Raw and selects the match.
Only the matched text is marked: Tree highlights the word inside keys and
values (every visible match while Find is open), and Raw selects exactly the
matched characters in the match colour, even while the find field has focus.
In Raw, Find counts and steps through matches in the text on screen. The
find bar shows which match is on screen (`2 / 15`) once you step with Enter
or the arrows.

**Expand all / Collapse all** sit in the toolbar (and the More menu and
Actions panel). Expand all opens containers breadth-first within a time and
row budget (50k rows, 150ms), so it opens wide documents fully and stays
instant on huge files (5ms on the 2GB gate file); anything past the budget
keeps its *load more* row.

![Global search](docs/screenshot-search.png)

### Large files

2GB mmap path with bounded child indexing; search jumps use a focus path
instead of indexing all preceding siblings. Raw, editing and transforms are
limited to 32MB; larger files stay in the lazy Tree.

## Base64

Same frame as the JSON tool: toolbar (`[Encode | Decode]`, swap, *Open
image*, clear; **Copy** and the panel toggle on the right), Input and Output
panes with scrollbars (and optional line numbers), a resizable side panel
(*Options*: alphabet, wrap at 76, data URI, image preview; *Actions*), a status
bar and toasts.

- Encode/decode; decoding accepts every alphabet, padded or not, and data URIs.
- PNG/JPEG/GIF input and decoded-image preview.
- `Cmd/Ctrl+E` encode, `+D` decode, `+Shift+C` copy, `+Shift+X` swap, `+I` image.

![Base64 tool](docs/screenshot-base64.png)

## UI

The shell and both tools use one control kit (`internal/ui`): shared frame
pieces (`frame.go`: priority toolbar, side-panel header, status bar, pane
strip), `CodeArea` (text with scrollbar and line numbers), `Splitter`, scrolling
`List`, icons and tooltips, and the controls in `kit.go`: 30dp and
26dp control heights, crisp inset borders, primary/secondary/ghost/danger
buttons, equal-width segmented controls, joined button groups, action grids,
status chips and toasts. Toasts are owned by the shell (`tool.Host.Notify`),
so every tool gets the same feedback. Labels use `Cmd+` on macOS and `Ctrl+`
elsewhere (the bundled Go fonts have no ⌘ glyph). The layout is checked at
840×560 and 1600×1000, light and dark, at 100% and 125% text.

| 840×560 light | 840×560 at 125% | 840×560 dark |
| --- | --- | --- |
| ![](docs/screenshot-min.png) | ![](docs/screenshot-min-125.png) | ![](docs/screenshot-min-dark.png) |

## Run and build

Go 1.24+ is required. Run the build target on the OS you use; cross-compiling is
not promised.

### macOS (Apple Silicon or Intel)

```sh
xcode-select --install     # Gio uses Metal/Objective-C on macOS
go run .                   # development
make build                 # bin/tools
```

### Windows

Install Go, then from PowerShell or Git Bash:

```powershell
go run .
make build                 # bin\tools.exe, no console window
# or without make:
go build -trimpath -ldflags="-H windowsgui" -o bin\tools.exe .
```

The `-H windowsgui` linker flag is required: without it Windows opens a
console window behind the app. The Windows build uses Direct3D 11 through
Gio and does not need a C compiler. During `go run .` development you still
see the console Go attaches; the built `.exe` is the seamless double-click
target.

### Linux development

Gio needs the X11/EGL/Wayland development headers. Then:

```sh
go run .
make test
```

### Make targets

```text
make run      go run .
make build    build bin/tools on the current OS
make test     go test ./...
make fmt      gofmt -w .
make vet      go vet ./...
make clean    remove bin/
make windows  native Windows build (fails on other hosts)
make macos    native macOS build (fails on other hosts)
make gates    Linux/Xvfb measurement scripts
make shots    render the end-to-end workflow screenshots (needs a GPU)
```

### Screenshots and the workflow test

`make shots` (or `TOOLS_SHOTS=docs/shots go test ./internal/shell -run
TestScreenshots -v`) drives the real shell headlessly through Gio's input
router: clicks by accessibility label, key and text events and a fake
clipboard. It renders with `gpu/headless` (Metal on macOS, EGL on Linux,
D3D11 on Windows) at 840×560 and 1600×1000, light and dark, 100% and 125%,
and asserts the workflow: paste escaped JSON → tree → edit a value → Raw →
edit with a mistake → pretty → minify → escape → copy → unescape → save →
reopen from the Library → search. It needs no X server; without
`TOOLS_SHOTS` the test is skipped.

`TOOLS_CONFIG_DIR` overrides where settings, the Library and the paste cache
live. The test suite sets it, so tests never touch your real Library (on macOS
and Windows `os.UserConfigDir` ignores `XDG_CONFIG_HOME`).

### JSON shortcuts

Every command uses `Cmd` (macOS) or `Ctrl` (Windows/Linux), so typing in Raw
never triggers an action. Single letters only work in the Tree, where nothing
can be typed into the document.

```text
Cmd/Ctrl+T          New tab (paste-first page)
Cmd/Ctrl+V          paste plain or escaped JSON as a new document
Cmd/Ctrl+N          new blank document
Cmd/Ctrl+O          open a file from disk (fallback)
Cmd/Ctrl+L          Library
Cmd/Ctrl+S          save (Library dialog for new documents)
Cmd/Ctrl+Shift+S    save as… into the Library
Cmd/Ctrl+W          close tab
Cmd/Ctrl+1 / 2      Tree / Raw
Cmd/Ctrl+E          edit in Raw (on/off)
Cmd/Ctrl+Shift+U    unescape
Cmd/Ctrl+Shift+E    escape into a JSON string
Cmd/Ctrl+Shift+P    pretty
Cmd/Ctrl+Shift+M    minify
Cmd/Ctrl+Shift+C    copy document
Cmd/Ctrl+Z          undo (typing in Raw first, then transforms)
Cmd/Ctrl+Shift+Z    redo typing in Raw
Cmd/Ctrl+F          find in the document
Cmd/Ctrl+K          search all open documents and the Library
Cmd/Ctrl+\          show / hide the side panel
Cmd/Ctrl+Shift+N    show / hide line numbers
Cmd/Ctrl+,          Settings
Tree only:          arrows, Space fold, Enter edit value, F2 rename key,
                    N add below, Shift+N add inside, D duplicate, Del delete,
                    [ ] switch tabs, C copy value
```

### Text size

Use the `− 100% +` stepper in the sidebar footer (click the percentage to
reset), or:

- `Ctrl/Cmd +` / `Ctrl/Cmd =` — larger
- `Ctrl/Cmd -` — smaller
- `Ctrl/Cmd 0` — reset to 100%

Values from 80% to 125%, in 5% steps, are persisted in the app settings. The layout is
verified at 840×560 and at 1600×1000.

![1600×1000 at 125%](docs/screenshot-large-125.png)

## Settings

`Cmd/Ctrl+,` or the gear in the sidebar footer opens Settings. The shell owns
the page: a *General* section (theme, text size, sidebar) and then one section
per tool. A tool takes part by implementing `tool.Configurable`, returning a
list of `tool.Setting` (label, hint, toggle or choice, and a setter); the shell
draws every section with the same controls. JSON: line numbers, the view new
documents open in, whether Raw starts editable. Base64: default alphabet,
wrapping, line numbers.

![Settings](docs/screenshot-settings.png)

**Line numbers** (on by default): Raw numbers text lines (wrapped lines get no
number), Tree numbers its rows.

## Add/remove a tool

1. Create `tools/mytool/` implementing `tool.Tool` (and `tool.Configurable`
   if it has settings). Build the screen from `internal/ui` so it matches.
2. Add one import + one line in `tools/registry.go`.
3. Nothing in the shell, rail, router or search changes.

`scripts/check-modularity.sh` deletes a tool folder (Base64 by default) and its registration lines in a copy, then builds and tests what is left.

## State and migrations

Preferences (theme, rail width/collapse, tool order/visibility, pane width) live in
`<config>/tools/settings.json` (or `$TOOLS_CONFIG_DIR/settings.json`) with an explicit `version`, atomic replace and a single
`migrate` function. Documents live as plain files so later schema/tool changes cannot
corrupt them.

## Gates

See [docs/GATES.md](docs/GATES.md). G0/G1/G3 pass. G2 streaming first result and jump pass;
the full cold scan to a record at the very end of 2GB is disk-bound (~20–33s) and needs a
persistent index before that specific case can meet 200ms.

Dependencies: `gioui.org` (fixed stack), `golang.org/x/exp/shiny` (icon data already in
Gio's graph), `golang.org/x/sys` (mmap/madvise). No JSON library, no SQLite: JSON stays
mmap + offsets, metadata stays tiny files.
