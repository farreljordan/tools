# Measured gates

All numbers below come from this repository on the development host
(Linux, 2 vCPU, 3.6GB RAM, software OpenGL via Xvfb). Commands are reproducible;
the scripts are in `scripts/`.

The host has no GPU. Total OS RSS therefore includes Mesa's software-GL library
and JIT (about 83MB of shared file-backed pages). The app's own idle memory is
reported separately as Go heap and private anonymous RSS.

## G0 — shell, five stub tools, under 60MB idle

```sh
go test ./... -v
scripts/gate0.sh
```

Result (2026-12-11):

```
=== RUN   TestShellRendersEveryRegisteredTool
--- PASS
=== RUN   TestInteractionBudget
    layout: avg=72µs worst=1.01ms over 200 frames
    app heap after layout: 4.8MB (sys 45.8MB)
--- PASS
=== RUN   TestSearchPaletteRenders
--- PASS
```

Running window, measured after idle trimming (8s):

```
VmRSS   143300 kB
RssAnon  57824 kB   <- app-private, under 60MB
RssFile  82676 kB   <- shared Mesa/LLVM software renderer, not app data
Go heap    9.8MB
```

The window shows five registered stubs (`Text`, `Diff`, `Base64`, `Regex`,
`UUID`), all reachable with `Tab`, arrow keys and `Enter`; `Cmd/Ctrl+K` opens
the shell search palette; `Cmd/Ctrl+Shift+L` switches light/dark.

Modularity gate:

```sh
scripts/check-modularity.sh
# removes tools/uuid and its one registration line, then builds and tests
```

## G1–G3

Stage 2. Numbers will be filled in here by `scripts/gate1.sh`, `gate2.sh` and
`gate3.sh` once `tools/json` lands. The gates are not considered met until the
scripts print a pass.
