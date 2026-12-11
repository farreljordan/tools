#!/usr/bin/env bash
# G3: five open documents add no per-file heap beyond the mapping.
set -euo pipefail
cd "$(dirname "$0")/.."
TOOLS_GATE=1 go test ./tools/json -run '^TestGate3' -v -count=1 -timeout 20m
