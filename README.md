# tools

One fast desktop window for small utilities. Go + [Gio](https://gioui.org),
GPU-rendered, no webview and no HTML.

Ships with **JSON**, **Base64**, **Diff**, **Timestamp**, **QR code**, **Ports** and
**Stack trace**.

![JSON tree view](docs/screenshot-json.png)

## Install

Every code block below is **one command**: copy a block, paste it into a
terminal, run it, then move on to the next block. Where there is a choice
(Apple silicon or Intel, x64 or ARM), run **only** the block for your
computer.

All downloads are on the
[latest release page](https://github.com/farreljordan/tools/releases/latest).

### macOS

**Download (recommended).** Download the disk image for your Mac:

- Apple silicon (M1 and later):
  [Tools-macos-arm64.dmg](https://github.com/farreljordan/tools/releases/latest/download/Tools-macos-arm64.dmg)
- Intel:
  [Tools-macos-amd64.dmg](https://github.com/farreljordan/tools/releases/latest/download/Tools-macos-amd64.dmg)

Open it and drag **Tools** onto **Applications**, then open Tools from
Launchpad or Spotlight. To keep it in the Dock, right-click its Dock icon →
*Options → Keep in Dock*.

Tools is not notarized by Apple, so the first time you open it macOS blocks
it. Go to *System Settings → Privacy & Security*, scroll down and click
**Open Anyway** (on macOS 14 and earlier you can also right-click Tools →
*Open* → *Open*). Or allow it with this command:

```sh
xattr -dr com.apple.quarantine /Applications/Tools.app
```

**Terminal.** Download the app. On Apple silicon:

```sh
curl -fL -o /tmp/Tools.zip https://github.com/farreljordan/tools/releases/latest/download/Tools-macos-arm64.zip
```

On Intel:

```sh
curl -fL -o /tmp/Tools.zip https://github.com/farreljordan/tools/releases/latest/download/Tools-macos-amd64.zip
```

Put it in Applications (apps downloaded this way open without the warning):

```sh
ditto -x -k /tmp/Tools.zip /Applications
```

**From source.** Needs Go 1.24+ and Git:

```sh
git clone https://github.com/farreljordan/tools.git
```

```sh
cd tools
```

```sh
git checkout "$(git describe --tags --abbrev=0)"
```

```sh
make install
```

The `git checkout` line picks the newest release so the app knows its version
and can update itself. If the repository has no `vX.Y.Z` tag yet it fails:
skip it, and you get a `dev` build that works but never offers updates.

`make install` builds `dist/Tools.app` and copies it to `/Applications`. To
install for your user only instead:

```sh
make install INSTALL_DIR=~/Applications
```

### Windows

**Download (recommended).** Download the setup for your PC and run it:

- Most PCs (Intel or AMD, x64):
  [Tools-Setup-windows-amd64.exe](https://github.com/farreljordan/tools/releases/latest/download/Tools-Setup-windows-amd64.exe)
- ARM PCs (Snapdragon):
  [Tools-Setup-windows-arm64.exe](https://github.com/farreljordan/tools/releases/latest/download/Tools-Setup-windows-arm64.exe)

It installs for your user only, without admin rights, adds Tools to the
Start menu (optionally the desktop), and lists it in *Settings → Apps →
Installed apps* so it uninstalls like any other app. Search *Tools* in Start
to open it; right-click it → *Pin to taskbar* to keep it there.

Tools is not code-signed, so Windows may show *"Windows protected your PC"*
when you run the setup: click **More info → Run anyway**.

**PowerShell.** Download the setup. On most PCs (x64):

```powershell
Invoke-WebRequest https://github.com/farreljordan/tools/releases/latest/download/Tools-Setup-windows-amd64.exe -OutFile "$env:TEMP\Tools-Setup.exe"
```

On ARM PCs:

```powershell
Invoke-WebRequest https://github.com/farreljordan/tools/releases/latest/download/Tools-Setup-windows-arm64.exe -OutFile "$env:TEMP\Tools-Setup.exe"
```

Run it:

```powershell
Start-Process "$env:TEMP\Tools-Setup.exe"
```

**From source.** Needs Go 1.24+ and Git:

```powershell
git clone https://github.com/farreljordan/tools.git
```

```powershell
cd tools
```

```powershell
git checkout (git describe --tags --abbrev=0)
```

```powershell
powershell -ExecutionPolicy Bypass -File scripts\install-windows.ps1
```

This installs to `%LOCALAPPDATA%\Programs\Tools` with a Start menu shortcut,
without admin rights. For a desktop shortcut too:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\install-windows.ps1 -Desktop
```

### Linux

**Download (recommended).** Download the app. On x86-64 (most PCs):

```sh
curl -fL -o /tmp/Tools.tar.gz https://github.com/farreljordan/tools/releases/latest/download/Tools-linux-amd64.tar.gz
```

On ARM64:

```sh
curl -fL -o /tmp/Tools.tar.gz https://github.com/farreljordan/tools/releases/latest/download/Tools-linux-arm64.tar.gz
```

Unpack it:

```sh
tar -xzf /tmp/Tools.tar.gz -C /tmp
```

Install it:

```sh
/tmp/Tools/install.sh
```

This installs for your user only, without root: Tools appears in your app
launcher with its icon, and `tools` runs it from a terminal (if
`~/.local/bin` is on your `PATH`).

Tools needs the graphics libraries every desktop already has. On a minimal
Debian or Ubuntu system, if it does not start:

```sh
sudo apt install libwayland-egl1 libxkbcommon-x11-0 libegl1 libgles2 libx11-xcb1 libxcursor1 libvulkan1
```

**From source.** Needs Go 1.24+, Git and Gio's development libraries. On
Debian or Ubuntu:

```sh
sudo apt install gcc pkg-config libwayland-dev libx11-dev libx11-xcb-dev libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev libffi-dev libxcursor-dev libvulkan-dev
```

```sh
git clone https://github.com/farreljordan/tools.git
```

```sh
cd tools
```

```sh
git checkout "$(git describe --tags --abbrev=0)"
```

```sh
make install
```

## Update

**In the app.** Tools checks for a new release 5 seconds after it starts and
then once a day. When one is out, an **Update to vX.Y.Z** button appears at
the bottom left of the sidebar (also in *Settings → Updates*). Click it:
Tools downloads the new version, checks it against the release's
`checksums.txt`, replaces itself and restarts.

This works on macOS, Windows and Linux for copies installed as described
above. If this copy cannot replace itself (for example it lives in a folder
you cannot write to), the button says **Download vX.Y.Z** and opens the
release page instead. A build from an untagged commit reports itself as
`dev` and never checks for updates.

**By hand.** Install the new version the same way you installed it: drag the
new `Tools.app` from the disk image onto Applications and choose *Replace*
(macOS), run the new setup (Windows), or repeat the Linux download, unpack
and install commands. Your settings and Library are kept.

**From source.** In your `tools` folder, get the new release tags:

```sh
git fetch --tags
```

Switch to the newest one:

```sh
git checkout "$(git describe --tags "$(git rev-list --tags --max-count=1)")"
```

Then run the install command for your OS again (`make install`, or the
`install-windows.ps1` command on Windows).

**Turning checks off.** Switch off *Check for updates automatically* in
Settings to stop background checks (*Check now* still works). Set the
environment variable `TOOLS_NO_UPDATE_CHECK=1` to disable checks entirely.

## Uninstall

**macOS.** Drag **Tools** from Applications to the Trash, or:

```sh
rm -rf /Applications/Tools.app
```

**Windows.** *Settings → Apps → Installed apps → Tools → Uninstall*, or:

```powershell
& "$env:LOCALAPPDATA\Programs\Tools\unins000.exe"
```

If you installed from source with the script:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\install-windows.ps1 -Uninstall
```

**Linux.**

```sh
~/.local/share/tools/install.sh --uninstall
```

## About

The shell owns the rail, routing, theme, keyboard focus, global search and
toasts; each tool is a small module behind `tool.Tool`.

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
make app        package as an app with icon (dist/Tools.app, dist\Tools.exe, dist/Tools/)
make install    package and install like any other app (see Install)
make uninstall  remove what install added
make package    build the updater's release asset for this OS
make dmg        macOS: build the drag-to-Applications disk image
make installer  Windows: build the setup .exe (needs Inno Setup 6.3+)
```

## Releasing

Pushing to `main` does not ship anything. A release is a version tag:

```sh
git tag v1.2.0
```

```sh
git push origin v1.2.0
```

[`.github/workflows/release.yml`](.github/workflows/release.yml) then runs the
tests, builds on macOS, Windows and Linux runners, and publishes a GitHub
Release (notes generated from the commits) with:

```text
Tools-macos-arm64.dmg          Tools-macos-amd64.dmg            install by hand
Tools-Setup-windows-amd64.exe  Tools-Setup-windows-arm64.exe    install by hand
Tools-linux-amd64.tar.gz       Tools-linux-arm64.tar.gz         install by hand, and updater
Tools-macos-arm64.zip          Tools-macos-amd64.zip            updater
Tools-windows-amd64.exe        Tools-windows-arm64.exe          updater
checksums.txt                                                   updater (sha256)
```

Installed apps pick it up on their next check. Use
[semantic versions](https://semver.org): `v1.2.1` for fixes, `v1.3.0` for
features, `v2.0.0` for breaking changes. A tag with a suffix such as
`v1.3.0-rc.1` is published as a pre-release, which apps do not update to.

To build the release files locally, on macOS (updater zip, then disk image):

```sh
make package VERSION=v1.2.0
```

```sh
make dmg VERSION=v1.2.0
```

On Windows (updater exe and setup; the setup needs Inno Setup 6.3+):

```powershell
powershell -ExecutionPolicy Bypass -File scripts\install-windows.ps1 -BuildOnly -Release -Installer -Version v1.2.0
```

On Linux:

```sh
make package VERSION=v1.2.0
```

Set `TOOLS_UPDATE_URL` to point the app at a test server that answers like
GitHub's `releases/latest` API.

The builds are not code-signed. Updates installed from the app are not
flagged as downloads, so they open without warnings; the first copy someone
downloads in a browser gets the usual Gatekeeper or SmartScreen prompt
(macOS: *System Settings → Privacy & Security → Open Anyway*; Windows:
*More info → Run anyway*).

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
Actions tab) rewrites the whole document in one step. Key order, formatting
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
- The side panel's **Actions** tab lists everything you can do to the document,
  with icons and shortcuts. The `…` menu holds only what the toolbar does not
  show, so it is short in a wide window and longer in a narrow one.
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
the bar closed), and switching back restores it. `Cmd/Ctrl+K` runs commands
and searches: type a few letters of any action (*pretty*, *copy path*, *go to
diff*, *settings*) and press Enter, or type any text to search all open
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

## Timestamp

Paste an epoch number, a date or a whole log line and read it in Jakarta time
and UTC, with how long ago it was. Seconds, milliseconds, microseconds and
nanoseconds are told apart by size. Java date-times (also Jackson's
`[2026,12,24,15,5]`), MongoDB `ISODate` and the creation time in an `ObjectId`
are read too. Below are the forms to paste elsewhere:
epoch seconds and milliseconds, and ISO 8601 in both zones. Click a row or press
`Cmd/Ctrl+1` to `6` to copy it. `Cmd/Ctrl+Shift+V` pastes over what is there.

With nothing typed it shows the current time; **Now** keeps it. A date that
names no zone is read as Jakarta time, or UTC if you switch it on the toolbar.
The status bar always says how the text was read.

![Timestamp](docs/screenshot-timestamp.png)

## QR code

Paste or type a link or text and point your phone's camera at the code. It is
made on this computer, nothing is uploaded. `Cmd/Ctrl+Shift+V` pastes over what
is there and `Cmd/Ctrl+S` saves the code as a PNG in Downloads. Space around the
text is left out. A code holds up to 2.9 KB of text, and the status bar warns
about a `localhost` link, which a phone cannot open.

![QR code](docs/screenshot-qr.png)

## Ports

Type a port to see whether it is free or which app has it, and stop that app.
A Java app shows as its jar or main class, a Node or Python one as its script.
An app's name works too, and so does a pasted error such as `Port 8080 was
already in use`. With nothing typed it lists every port apps wait for TCP
connections on. The list follows changes while it is open.

**Stop** (`Enter` on a typed port) always asks first; `Cmd/Ctrl+Enter` confirms.
macOS and Linux ask the app to close, and offer to force it when it has not
after five seconds. Windows ends it at once. Right before stopping, the tool
checks that the same process still has the port, and otherwise stops nothing.
Apps of other users or the system show as *No access*: the tool never asks for
admin rights.

![Ports](docs/screenshot-ports.png)

## Stack trace

Paste a Java error, or the whole log it is in, and see the root cause first,
your own lines in front and the library lines folded. `Cmd/Ctrl+V` is enough;
the log can have other lines around the errors, several errors, terminal
colours, Docker or Kubernetes prefixes, JSON entries, `\n\tat` escapes or the
newest line on top. With several errors a list on the left picks one, and the
same error is listed once with how often it happened.

- `... 23 more` is filled in from the exception around it, so the root cause has
  its whole stack.
- Click a stack line to copy `BookingService.java:142`, which an IDE's *Go to
  file* takes. **Copy short** (`Cmd/Ctrl+Shift+C`) copies the root cause and your
  lines for a chat or ticket, **Copy all** the trace as Java prints it.
- **Your packages** (`Cmd/Ctrl+P`) says which code is yours. Left empty, it is
  everything that is not a known library.
- `Cmd/Ctrl+Shift+E` shows or folds all library lines, `Cmd/Ctrl+E` the original
  text.

When there is no trace in the text, or only part of one (cut off, shortened by
the logger, lines that cannot be read), it says so and what is missing.

![Stack trace](docs/screenshot-stacktrace.png)

## Settings

Open Settings with `Cmd/Ctrl+,` or **Settings** at the bottom of the sidebar.
It is one page: general settings (theme, text size, animations, indent width,
sidebar), then each tool's own (JSON: line numbers, default view, Raw editable;
Base64: alphabet, wrapping, line numbers; Timestamp: zone), updates and diagnostics. The index
on the left jumps to a section. `↑`/`↓` move between settings, `←`/`→` or
`Space` change one.

Text size also changes with `Cmd/Ctrl +` and `Cmd/Ctrl −`. Turn **Animations**
off to make every change instant.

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
internal/ui/       control kit, frame, code area, scrollbars, icons, motion
internal/tool/     Tool / Host interfaces
internal/prefs/    versioned settings
tools/json/        JSON view, editing, transforms, Library, search
tools/base64/      Base64 tool
tools/diff/        Diff tool
tools/timestamp/   Timestamp converter
tools/qr/          QR code maker
tools/ports/       Port checker
tools/stacktrace/  Java stack trace reader
```

To add a tool, create `tools/mytool/` implementing `tool.Tool`, then add one
import and one registration line in `tools/registry.go`. Implement `tool.Commander` to put its actions in the palette.

## Testing

```sh
go test ./...
```

`make shots` drives the real shell through a headless GPU and checks the
workflow at 840×560 and 1600×1000, light and dark, 100% and 125% text.
`TOOLS_GALLERY=<dir> go test ./internal/shell -run TestGallery` renders every
page in both themes. The measurement gates are documented in [docs/GATES.md](docs/GATES.md).

## Limits

- Raw, editing and transforms are limited to 32MB; larger files stay in the
  lazy tree.
- macOS builds must be produced on macOS (Gio/Metal); Linux cannot
  cross-compile them.
- Search reads the last record of a cold 2GB file at disk speed; the streaming
  first result and jump are fast, but a persistent index is not implemented.
