# tools

One fast desktop window for small utilities. Go + [Gio](https://gioui.org),
GPU-rendered, no webview and no HTML.

Ships with **JSON**, **Base64** and **Diff**. The shell owns the rail, routing, theme,
keyboard focus, global search and toasts; each tool is a small module behind
`tool.Tool`.

![JSON tree view](docs/screenshot-json.png)

## Build

Go 1.24+ is required. Build on the OS you use. Each block is one command —
click the copy button on the block and paste it.

### macOS

```sh
go build -trimpath -o bin/tools .
```

### Windows (PowerShell)

```powershell
go build -trimpath -ldflags="-H windowsgui" -o bin\tools.exe .
```

`-H windowsgui` is required; without it Windows attaches a console window to the
app.

### Linux

```sh
go build -trimpath -o bin/tools .
```

## Run

```sh
go run .
```

That works on every OS. On Windows, `go run .` still shows the development
console — the built `.exe` is the double-click target.

### Using Make (optional)

`make` just wraps the same commands:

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
make shots    headless workflow + screenshots (TOOLS_SHOTS=docs/shots)
make app      package as an app with icon: dist/Tools.app or dist\Tools.exe
make install  package and install like any other app
make uninstall
make package  build the release asset (dist/Tools-macos-<arch>.zip)
```

## Install as an app

Instead of double-clicking `bin/tools`, install **Tools** so it lives with your
other apps, with its own icon (`appicon.png`). Packaging uses Gio's `gogio`,
which the commands below install on first use.

### macOS

```sh
make install
```

This builds `dist/Tools.app` and copies it to `/Applications`. Open it from
Launchpad or Spotlight, and right-click its Dock icon → *Options → Keep in Dock*.
Use `make install INSTALL_DIR=~/Applications` to install it for your user only.

### Windows (PowerShell)

```powershell
powershell -ExecutionPolicy Bypass -File scripts\install-windows.ps1
```

This builds `dist\Tools.exe` (icon embedded, no console window) and installs it
to `%LOCALAPPDATA%\Programs\Tools` with a Start menu shortcut. No admin rights
are needed. Search *Tools* in Start and pin it. Add `-Desktop` for a desktop
shortcut, or `-Uninstall` to remove it. With `make` on Windows,
`make install` runs the same script.

Installing from a checkout builds the version tagged on `HEAD`, or `dev` when
the commit has no `vX.Y.Z` tag. Dev builds never offer updates; re-run the
install command after pulling to refresh them.

## Updates

Release builds check
[GitHub Releases](https://github.com/farreljordan/tools/releases) for a newer
version 5 seconds after start and then once a day. When one is out, a toast
says so and **Settings → Updates** offers **Install and restart**. That
downloads this computer's file, checks it against the release's
`checksums.txt`, swaps it in place of the running app and restarts:

- **macOS** replaces the `Tools.app` you are running (it must be the installed
  bundle, not `bin/tools`, and its folder must be writable).
- **Windows** renames the running `Tools.exe` to `Tools.exe.old`, puts the new
  one in its place and deletes the old one on the next start.

Turn off *Check for updates automatically* in Settings to stop the background
checks; **Check now** still works. Set `TOOLS_NO_UPDATE_CHECK=1` to disable
checks entirely, or `TOOLS_UPDATE_URL` to point at a test server that answers
like GitHub's `releases/latest` API.

## Releasing

Pushing to `main` does not ship anything. A release is a version tag:

```sh
git tag v1.2.0
```

```sh
git push origin v1.2.0
```

[`.github/workflows/release.yml`](.github/workflows/release.yml) then runs the
tests, builds on macOS and Windows runners, and publishes a GitHub Release
(notes generated from the commits) with:

```text
Tools-macos-arm64.zip    Tools-macos-amd64.zip
Tools-windows-amd64.exe  Tools-windows-arm64.exe
checksums.txt
```

Installed apps pick it up on their next check. Use
[semantic versions](https://semver.org): `v1.2.1` for fixes, `v1.3.0` for
features, `v2.0.0` for breaking changes. A tag with a suffix such as
`v1.3.0-rc.1` is published as a pre-release, which apps do not update to.

To build a release asset locally: `make package VERSION=v1.2.0` (macOS) or
`scripts\install-windows.ps1 -BuildOnly -Release -Version v1.2.0` (Windows).

The builds are not code-signed. Updates installed from the app are not
flagged as downloads, so they open without warnings; the first copy someone
downloads in a browser gets the usual Gatekeeper or SmartScreen prompt
(macOS: right-click → *Open*; Windows: *More info → Run anyway*).

## JSON

### Workflow

1. **Paste.** The `+` tab opens a paste-first page. `Cmd/Ctrl+V` accepts plain
   JSON or escaped log JSON (`{\"a\":1}`, a quoted string, or shell-style
   `'{\n  "a": 1}'` wrapped in single quotes or backticks). Escapes are removed
   automatically and the tree is shown. A toast confirms what happened.
2. **Unescape / Escape.** The toolbar buttons are joined. *Unescape* removes
   another layer of quoting/escaping; if the result is still invalid it is kept
   and Raw opens at the error. *Escape* switches to a view where Raw, Copy and
   the exported text are one escaped JSON string, while the document itself
   stays JSON so Tree, Pretty and Minify keep working. Unescape or Undo turns
   the escaped view off.
3. **Edit.** Double-click a value (or press `Enter`) in the tree; `F2` renames a
   key; `N` adds a key/item below (`Shift+N` inside an object/array); `D`
   duplicates; `Del` deletes. The same actions are in the right-click menu and
   the Inspect panel. Strings are edited as text; valid JSON literals are used
   as typed. For whole-document edits use **Edit in Raw** (`Cmd/Ctrl+E`).
4. **Pretty / Minify.** Joined toolbar buttons. They work from Tree or Raw and
   replace the document bytes through a memory-mapped temp copy, so both views
   always agree.
5. **Copy.** The Copy button copies the current Raw text (or the escaped view),
   or the whole document in Tree. *Copy value* / *Copy path* are in Inspect.
6. **Save.** `Cmd/Ctrl+S` opens the Library save dialog for new documents,
   saves Library documents in place, and writes files opened from disk back to
   their original path.

Undo (`Cmd/Ctrl+Z`) steps back through Raw typing (grouped by pauses), tree
edits, and recent document changes; `Cmd/Ctrl+Shift+Z` redoes them. Every
action reports in a bottom-right toast; errors never take focus. The toast and
error text are also written to the app log.

### Replace and redact

The side panel's **Replace** tab (also *Replace / Redact…* in the `…` menu and
Actions panel) rewrites the whole document in one step. Key order, formatting
and untouched numbers are kept exactly, and the result is always valid JSON.
Choices are dropdowns; free text is only for the text itself and *Custom…*.

- **Keys** are picked from **Choose keys from this document**, a list of the
  document's key names (match anywhere) and exact places such as
  `$.items[*].price` (`[*]` = every array item). Anything else can be typed in
  *or type a key*. Each chosen key shows whether it matches anywhere or one
  place, with × to remove it. Each mode keeps its own list.
- **Text** replaces text inside string values (optionally key names too), in
  the whole document or only under chosen keys. Numbers, `true/false` and
  `null` are never touched.
- **Value** replaces the value of the chosen keys — the first match or all.
  *New value* is a dropdown (Text, Number, true, false, null, JSON) and the
  line under it shows exactly what will be written.
- **Redact** works on every value or on the chosen keys. *Each type becomes*
  has one dropdown per original type: Text (`""`, `"[REDACTED]"`, `"***"`,
  custom text, keep), Number (`0`, `-1`, `null`, custom number, keep),
  true/false, null, and — by keys — Object and Array (*Redact inside* keeps
  keys and array length, or `{}` / `[]` / `null`). Redacting all values keeps
  every key and the nesting, so the shape is still readable.

**Apply** (`Enter`) changes the document and can be undone. **Copy result**
copies the rewritten JSON and leaves the document as it is — handy for
handing a scrubbed copy to someone else or to an AI.

### Views and layout

- **Tree | Raw | Diff** are separate views. The side panel stays visible in each.
- **Diff** shows a git-review style unified diff of the document against its
  saved/pasted state. Toggle *JSON* (pretty-printed) or *Escaped* — the exact
  string Copy produces — so you can trust every edit before copying it back.
- Raw has its own **Edit / Read-only** state, so viewing never implies editing.
- Fixed-height tab strip, toolbar, status bar and Raw strip: nothing jumps when
  a document becomes invalid. The compact invalid-JSON card and Raw strip offer
  *Fix in Raw* / *Go to error*.
- Lower-priority toolbar actions move into the `…` menu and Actions panel when
  the window is narrow.
- Scrollbars on Tree, Raw, the side panel, Library, menus and search results.
  The sidebar and side panel edges are resize grips.
- Right-click: tree rows offer *Copy value/key/path*, *Expand/Collapse* and
  *Edit in Raw*; Raw offers *Copy*, *Cut*, *Paste*, *Select all* and *Edit text*.

![Minimum 840×560](docs/screenshot-min.png)

### Library

Saved documents live in the in-app Library. **Default** is the top level; it
was called **Root** before. Folders show file counts, files show size and a
friendly date, and empty folders/Libraries have their own state. The dialog
supports **New folder**, two-step **Delete**, double-click/Enter to open, and a
save dialog with name + folder and a replace confirmation. Folders can nest:
**New folder** (or `N`) creates the folder inside the selected folder (or the
folder of the selected file), at the top level when Default is selected.
Subfolders show indented under their parent, and a folder's count includes
everything inside it. Deleting a folder deletes its subfolders too. Rename/Delete only
touch Library documents, never files opened from disk.

![Library](docs/screenshot-library.png)

### Search

`Cmd/Ctrl+F` finds in the active document. Each tab keeps its own find bar:
switching tabs shows that tab's search (a tab that never searched starts with
the bar closed), and switching back restores it. `Cmd/Ctrl+K` searches all open
documents and every JSON file in the Library. Search jumps expand the path in
Tree and select the match in Raw, even if the document is invalid (plain-text
fallback). Only the matched text is highlighted. The find bar shows the current
match position (`2 / 15`) once you step through results. **Expand all** /
**Collapse all** are in the toolbar, More menu and Actions panel; Expand all
works within a time/row budget and reports when it stops early.

![Search and highlight](docs/screenshot-search.png)

## Base64

Encode/decode text, URL-safe alphabet, optional 76-column wrapping and data-URI
output. PNG/JPEG/GIF can be opened from the image bar (system picker) and the
decoded image preview is shown in the input pane.

![Base64](docs/screenshot-base64.png)

## Diff

Compare two texts side by side: type or paste into **A** and **B** and a
unified, git-review style diff (red `−` removed, green `+` added) updates live.
Changed lines are highlighted per character, so a single-line string shows
exactly which characters changed. *Swap*, *Clear*, *Line numbers*, and *Copy
diff* are on the toolbar.

## Settings and text size

Open Settings with `Cmd+,` or the gear in the rail footer. It contains theme,
text size, sidebar options and per-tool settings (JSON: line numbers, default
view, Raw editable; Base64: alphabet, wrapping, line numbers). Text size is
also available from the rail footer stepper: 80%, 90%, 100%, 110%, 125%.

![Settings](docs/screenshot-settings.png)

### Logs

The app writes to `<config>/tools/logs/tools.log` (or
`TOOLS_CONFIG_DIR/logs/tools.log`). Settings → Diagnostics shows the exact path
with *Copy path*, *Copy diagnostics* (OS, Go version, theme, text size, PxPerDp,
log path) and *Open folder*, so a broken run can be sent to an agent
without hunting through the OS. Panics, UI errors and tool notifications are
recorded there.

For pointer/DPI issues (especially Windows display scaling), run once with
`TOOLS_INPUT_DEBUG=1`. Splitter drags, scrollbar drags and Raw/Tree highlight
updates then write lines such as
`input where=splitter.drag x=… pxPerDp=… splitter="Resize panel"` and
`highlight view=raw query=… selection=…` to the log. Reproduce at 100%, 125%
and 150%, then send the log: it shows the exact pointer scale the app received.

## Layout of the code

```text
internal/shell/    rail, routing, theme, search, toasts, Settings, screenshots
internal/ui/       control kit, frame, code area, scrollbars, splitter, icons
internal/tool/     Tool / Host interfaces
internal/prefs/    versioned settings
tools/json/        JSON view, editing, transforms, Library, search
tools/base64/      Base64 tool
```

To add a tool, create `tools/mytool/` implementing `tool.Tool`, then add one
import and one registration line in `tools/registry.go`.

## Testing

```sh
go test ./...
```

`make shots` drives the real shell through a headless GPU and checks the
workflow at 840×560 and 1600×1000, light and dark, 100% and 125% text. The
measurement gates are documented in [docs/GATES.md](docs/GATES.md).

## Limits

- Raw, editing and transforms are limited to 32MB; larger files stay in the
  lazy tree.
- macOS builds must be produced on macOS (Gio/Metal); Linux cannot
  cross-compile them.
- Search reads the last record of a cold 2GB file at disk speed; the streaming
  first result and jump are fast, but a persistent index is not implemented.
