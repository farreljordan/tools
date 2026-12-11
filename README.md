# tools

One small, fast desktop window that hosts the utilities I keep reaching for.
The container is the product; each tool is a module behind one interface.

**Stack:** Go + [Gio](https://gioui.org) — GPU-rendered, no webview, no HTML.
**Targets:** macOS and Windows, built on each OS (no cross-compile promise).
**First tool:** JSON viewer for multiple memory-mapped files.

![The shell with five registered stub tools](docs/screenshot-dark.png)

## Why it is shaped this way

- **The shell owns navigation and search.** There is one rail, one router, one
  theme, one keyboard focus model and one search field (`Cmd/Ctrl+K`). Tools
  hand search results to the shell; a tool cannot draw its own search UI.
- **Tools are independent modules.** Each lives in `tools/<name>/`, implements
  `tool.Tool` (name, icon, search provider, root view) and is registered in
  `tools/registry.go`. Deleting the folder and its one line leaves a working
  app. The shell never imports a concrete tool.
- **Large data is not copied.** The JSON tool memory-maps files and parses
  lazily by byte offsets. It never uses `encoding/json` on a file and never
  materialises the whole tree.
- **Idle means idle.** There are no timers, animations or polling loops while
  the app is quiet. Dead heap is released after a few seconds of inactivity.

## Layout

```
main.go                    entry point; wires registry into shell
internal/tool/             Tool, Searcher, Hit, Registry — no UI, no shell
internal/theme/            the only colours, spacing and type scale
internal/ui/               shared drawing/text helpers (not shell state)
internal/shell/            window, rail, routing, focus, the one search field
tools/registry.go          one line per registered tool
tools/<name>/              one self-contained tool module per folder
```

Stage 1 is the shell plus five stub tools. Stage 2 is `tools/json`, the first
real tool.

## Run

```sh
go run .
```

Platform build prerequisites are Gio's: on macOS install Xcode command-line
tools; on Windows a C compiler is not needed for the default Direct3D backend.
Linux development needs the usual X11/EGL/Wayland headers (see Gio docs).

```sh
go build -o bin/tools .
go test ./...
```

## Add a tool

1. Create `tools/mytool/mytool.go` with a type that implements `tool.Tool`.
2. Add it to the `[]tool.Tool` in `tools/registry.go` (one import, one line).
3. Done. Nothing in `internal/shell`, the rail, the router or the search field
   changes.

Delete those two things and the app still builds. `scripts/check-modularity.sh`
proves this on every run.

Search: return a `tool.Searcher` from `Search()`. The shell runs it off the UI
goroutine, cancels it when the query changes, puts hits in the results list and
calls `Hit.Action` on the UI goroutine when Enter is pressed.

## Dependencies (and why)

| Module | Reason |
| --- | --- |
| `gioui.org` | The fixed GPU UI stack. |
| `golang.org/x/exp/shiny/materialdesign/icons` | Accessible icon data for the search/theme buttons; already in Gio's module graph. |

Everything else in `go.mod` is transitive from Gio. No JSON library, no
cross-platform mmap library: the JSON tool uses the OS mmap calls directly.

## Gates

Measured, not assumed. See [docs/GATES.md](docs/GATES.md) for commands and raw
numbers.

| Gate | Status |
| --- | --- |
| G0 shell, 5 stubs, idle budget | passing on this machine (app heap 9.8MB, private RSS 57.8MB) |
| G1 2GB JSON via mmap, expand <1ms | Stage 2 |
| G2 search 2GB, first hit <200ms | Stage 2 |
| G3 five files open, no per-file heap | Stage 2 |
