# tools

One fast desktop window for small utilities. Go + [Gio](https://gioui.org), GPU-rendered, no webview, no HTML.

The container owns the rail, routing, keyboard focus, light/dark theme and the one global search field (`Cmd/Ctrl+K`). Tools are self-contained modules behind `tool.Tool`; adding one is a folder plus one registration line, and the shell does not change.

Ships with **JSON** and **Base64**. Five contract stubs (`Text`, `Diff`, `CSV`, `Regex`, `UUID`, `YAML`) exist only behind `-tags stubtools` for the G0 evidence, so the product rail stays clean.

![JSON tree view](docs/screenshot-json.png)
![JSON Raw view](docs/screenshot-raw.png)
![In-app library](docs/screenshot-library.png)
![Base64 tool](docs/screenshot-base64.png)

## JSON

- No file-path prompt for new work: the `+` menu starts with **Paste from
  clipboard**, then New blank, Saved files, and Open from disk as the fallback.
- Paste plain JSON or escaped log JSON. Escapes are detected and unescaped
  automatically; the original escaped text is kept and can be switched back in
  Raw (`E`).
- **Tree** and **Raw** are separate views. Raw has its own **Edit / Read-only**
  toggle, so viewing and editing are not the same switch. Beautify and Minify
  work from either view.
- Persisted defaults: choose **Tree/Raw** and **Read-only/Editable** in the
  right-side File panel; new documents start that way.
- Escape flow: `Copy as escaped string` turns the JSON into one escaped string
  ready for a log; `Unescape to new tab` detects escaped text and opens the
  unescaped JSON. `Copy` in Raw copies exactly what is on screen.
- Saved documents live in the in-app Library, rooted at **Root** (no Inbox).
  `Ctrl/Cmd+S` opens the folder picker; folders and files can be listed, picked,
  created and deleted entirely in the app UI. The OS storage location is an
  implementation detail.
- `Ctrl/Cmd+F` searches the active document; `Ctrl/Cmd+K` searches all open
  documents *and* every JSON file saved in the Library, then jumps to the match.
- Tree folding at any depth, inline collapsed summaries, node detail (type, bytes, children, depth, path).
- Invalid JSON shows line/column and a highlighted offending byte.
- 2GB mmap path with bounded child indexing; search jumps use a focus path instead of indexing all preceding siblings.

## Base64

- Encode/decode, URL-safe, line wrap, data URI.
- PNG/JPEG/GIF input and decoded-image preview.
- Paste, swap, clear, copy.

## UI

The shell and both tools use one control kit (`internal/ui/kit.go`): 28dp buttons,
keycap badges, segmented controls, toggle rows, action rows, prompt bars and centered
layout regions. JSON has a right-side `Inspect / Actions / File` panel; Base64 has
`Options / Actions`. Both fit the 840×560 minimum window and have light/dark themes.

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
```

### JSON shortcuts

```text
Ctrl/Cmd+V        paste (plain or escaped JSON)
Ctrl/Cmd+N        new blank document
Ctrl/Cmd+O        open from disk (fallback)
Ctrl/Cmd+S        save to the in-app Library
Ctrl/Cmd+F        find in the active document
Ctrl/Cmd+K        search all open documents and saved Library files
L                 Library
T / R             Tree / Raw view
Ctrl/Cmd+E        make Raw editable (or read-only)
E                 switch escaped source / JSON in Raw (read-only)
```

`E` in the Tree view toggles escaped/unescaped values; in Raw read-only it
switches between the original escaped source and the JSON payload. While
editing, `Ctrl/Cmd+E` toggles editable/read-only.

### Text size

Use the `Aa` button in the sidebar footer, or:

- `Ctrl/Cmd +` / `Ctrl/Cmd =` — larger
- `Ctrl/Cmd -` — smaller
- `Ctrl/Cmd 0` — reset to 100%

Values from 90% to 125% are persisted in the app settings. The layout is
verified at 840×560 and at 1600×1000.

## Add/remove a tool

1. Create `tools/mytool/` implementing `tool.Tool`.
2. Add one import + one line in `tools/registry.go`.
3. Nothing in the shell, rail, router or search changes.

`scripts/check-modularity.sh` deletes a tool folder and its registration line in a copy and rebuilds.

## State and migrations

Preferences (theme, rail width/collapse, tool order/visibility, pane width) live in
`<config>/tools/settings.json` with an explicit `version`, atomic replace and a single
`migrate` function. Documents live as plain files so later schema/tool changes cannot
corrupt them.

## Gates

See [docs/GATES.md](docs/GATES.md). G0/G1/G3 pass. G2 streaming first result and jump pass;
the full cold scan to a record at the very end of 2GB is disk-bound (~20–33s) and needs a
persistent index before that specific case can meet 200ms.

Dependencies: `gioui.org` (fixed stack), `golang.org/x/exp/shiny` (icon data already in
Gio's graph), `golang.org/x/sys` (mmap/madvise). No JSON library, no SQLite: JSON stays
mmap + offsets, metadata stays tiny files.
