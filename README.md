# tools

One fast desktop window for small utilities. Go + [Gio](https://gioui.org), GPU-rendered, no webview, no HTML.

The container owns the rail, routing, keyboard focus, light/dark theme and the one global search field (`Cmd/Ctrl+K`). Tools are self-contained modules behind `tool.Tool`; adding one is a folder plus one registration line, and the shell does not change.

Ships with **JSON** and **Base64**. Five contract stubs (`Text`, `Diff`, `CSV`, `Regex`, `UUID`, `YAML`) exist only behind `-tags stubtools` for the G0 evidence, so the product rail stays clean.

![JSON tool](docs/screenshot-json.png)
![Base64 tool](docs/screenshot-base64.png)

## JSON

- Memory-mapped files, unlimited tabs, whole-file search through the shell.
- Paste from clipboard (`Ctrl/Cmd+V`), including escaped log payloads: the unescaped form is shown by default, and `E` toggles the escaped source.
- Ctrl+F searches inside the active document; hits jump and expand ancestors without re-running search.
- Tree folding at any depth, inline collapsed summaries, node detail (type, bytes, children, depth, path).
- Edit mode with undo/redo, live validation, format, minify, copy-all, save.
- `Ctrl/Cmd+S` opens the library folder picker. Folders and documents are listed,
  created and deleted in-app; the OS storage location is an implementation detail.
  The Library supports listing, picking, creating folders, deleting folders/files,
  and saving into the selected folder.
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
make build                 # bin\tools.exe (if make is installed)
# or without make:
go build -trimpath -o bin\tools.exe .
```

The Windows build uses Direct3D 11 through Gio and does not need a C compiler.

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
