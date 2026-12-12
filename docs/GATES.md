# Measured gates

Host: Linux, 2 vCPU, 3.6GB RAM, software OpenGL via Xvfb. Commands are reproducible with
`scripts/gate*.sh`.

## G0 — shell under 60MB idle

```sh
scripts/gate0.sh   # builds, tests and runs the live window
```

```
Go heap      9.8MB
private RSS 53MB      (under 60MB)
total RSS   138MB     (82MB shared Mesa/LLVM software-renderer pages)
layout      avg 72µs, worst 1.01ms over 200 frames
```

The app registers JSON and Base64. `scripts/check-modularity.sh` deletes the Base64
folder and its registration lines in a copy, then builds and tests the rest.

## G1 — 2GB mmap, RSS, expand

```sh
scripts/gate1.sh
```

```
open            94µs
root expansion  23ms first cold chunk
node expansion  avg 611ns, worst 5.3µs
RSS             12.1MB
Go heap         0.2MB
```

Passes: RSS <100MB, ordinary node expansion <1ms. Indexing is chunked; a giant container is
never walked just to find its closing bracket.

## G2 — search 2GB, jump without re-scan

```sh
scripts/gate2.sh
```

```
first result (match in the scan prefix)  28µs
jump to hit                              7–21ms
full scan to last record                 20–33s (disk/cache dependent)
```

The streaming first result and the jump pass their budgets. A match that exists only in the
last record of a cold 2GB file is bounded by reading the file (~230MB/s here); meeting 200ms
for that case requires a persistent index and is not claimed. The test reports it rather
than hiding it.

## G3 — five files open

```sh
scripts/gate3.sh
```

```
heap 0.21MB -> 0.21MB for 5 open 2GB mappings (0.000MB/file)
RSS  9.5MB
```

The mmap itself is virtual; per-file heap state is a few pointers/tab metadata.

## UI workflow and screenshots

```sh
make shots     # TOOLS_SHOTS=docs/shots go test ./internal/shell -run TestScreenshots -v
```

Renders the real shell with `gpu/headless` and drives it through Gio's input
router (clicks by accessibility label, key/text events, fake clipboard), so it
runs without Xvfb on macOS (Metal), Linux (EGL) and Windows (D3D11). Each of
840×560 and 1600×1000, light and dark, 100% and 125% text runs and asserts:
paste escaped JSON → tree → edit a value → Raw → edit with a mistake (inline
error, nothing shifts) → pretty → minify → escape → copy (clipboard checked)
→ unescape → save to the Library → close → reopen from the Library → search.

Measured on an Apple M1 (macOS, Metal), Go 1.26:

```
workflow + 75 screenshots   ~20s for all six variants
shell layout (CPU)          avg 65µs, worst 1.2ms over 200 frames
app heap after layout       6.0MB
```

The mmap, lazy indexing and search code paths are unchanged; Raw editing and
in-place transforms stay limited to 32MB documents.
