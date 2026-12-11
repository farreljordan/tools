#!/usr/bin/env bash
# G2: first search result, jump with no re-scan, plus the full-scan timing.
set -euo pipefail
cd "$(dirname "$0")/.."
TOOLS_GATE=1 go test ./tools/json -run '^TestGate2' -v -count=1 -timeout 30m
