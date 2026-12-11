#!/usr/bin/env bash
# G1: 2GB mmap, RSS budget, node expansion under 1ms.
set -euo pipefail
cd "$(dirname "$0")/.."
TOOLS_GATE=1 go test ./tools/json -run '^TestGate1' -v -count=1 -timeout 20m
