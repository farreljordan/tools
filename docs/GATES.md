# Measured gates

Host: Linux, 2 vCPU, 3.6GB RAM, software OpenGL via Xvfb. Commands are reproducible with
`scripts/gate*.sh`.

## G0 — shell, five stub tools, under 60MB idle

```sh
scripts/gate0.sh   # builds with -tags stubtools and runs the live window
```

```
Go heap      9.8MB
private RSS 53MB      (under 60MB)
total RSS   138MB     (82MB shared Mesa/LLVM software-renderer pages)
layout      avg 72µs, worst 1.01ms over 200 frames
```

The tagged build registers JSON + Base64 + the five contract stubs. The default build
registers only the two real tools. `scripts/check-modularity.sh` deletes a stub and rebuilds.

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
