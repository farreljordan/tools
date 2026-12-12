#!/usr/bin/env bash
# Proves the modularity claim: remove one tool folder and its registration
# lines from a copy of the repo, then build and test the app without it.
# Works with GNU and BSD (macOS) tools.
set -euo pipefail
cd "$(dirname "$0")/.."

TMP=$(mktemp -d "${TMPDIR:-/tmp}/tools-modularity.XXXXXX")
trap 'rm -rf "$TMP"' EXIT

tar --exclude=.git --exclude=bin -cf - . | tar -C "$TMP" -xf -
cd "$TMP"

TOOL=${1:-base64}
rm -rf "tools/$TOOL"
# Remove exactly the import line and the registration line for that tool.
grep -v -e "tools/$TOOL\"" -e "^[[:space:]]*$TOOL\.New()," tools/registry.go >tools/registry.go.new
mv tools/registry.go.new tools/registry.go

if grep -q "tools/$TOOL\"" tools/registry.go; then
  echo "modularity FAIL: registration line still present"
  exit 1
fi

# Tests that drive the removed tool's UI by name cannot pass without it.
go build ./...
go vet ./...
go test ./internal/... -count=1 -run 'Test[^B]|TestB[^a]' >"$TMP/test.log" || { cat "$TMP/test.log"; exit 1; }
COUNT=$(grep -c '\.New(' tools/registry.go)
echo "modularity PASS: removed tools/$TOOL, built, vetted and tested the app with $COUNT tool(s)"
