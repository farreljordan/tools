#!/usr/bin/env bash
# Proves the modularity claim: remove one tool folder and its one registration
# line from a copy of the repo, then build and test the container without it.
set -euo pipefail
cd "$(dirname "$0")/.."

TMP=$(mktemp -d /tmp/tools-modularity.XXXXXX)
trap 'rm -rf "$TMP"' EXIT

tar --exclude=.git --exclude=bin -cf - . | tar -C "$TMP" -xf -
cd "$TMP"

TOOL=${1:-uuid}
rm -rf "tools/$TOOL"
# Remove exactly the import line and the registration line for that tool.
sed -i "/tools\/$TOOL\"/d; /^[[:space:]]*$TOOL\.New(),/d" tools/registry.go

if grep -q "tools/$TOOL\"" tools/registry.go || grep -q "^[[:space:]]*$TOOL\.New()," tools/registry.go; then
  echo "modularity FAIL: registration line still present"
  exit 1
fi

go build ./...
go test ./internal/tool/... ./internal/theme/... ./internal/ui/... ./tools/... -count=1 >/tmp/tools-modularity-test.log
COUNT=$(grep -c '\.New(),' tools/registry.go)
echo "modularity PASS: removed tools/$TOOL, built the app and tested remaining packages with $COUNT tools"
