#!/usr/bin/env bash
# G0: build the shell, run its tests, and measure a live idle window.
set -euo pipefail
cd "$(dirname "$0")/.."

mkdir -p bin
go test -tags stubtools ./... -count=1
go build -tags stubtools -o bin/tools .

if [[ "$(uname -s)" != "Linux" ]] || ! command -v Xvfb >/dev/null; then
  echo "gate0: build and tests pass; live RSS measurement needs Linux + Xvfb"
  exit 0
fi

DISPLAY_NUM=:97
Xvfb "$DISPLAY_NUM" -screen 0 1280x800x24 >/tmp/tools-gate0-xvfb.log 2>&1 &
XVFB=$!
APP=""
cleanup() {
  [[ -n "$APP" ]] && kill "$APP" 2>/dev/null || true
  kill "$XVFB" 2>/dev/null || true
}
trap cleanup EXIT

sleep 2
DISPLAY=$DISPLAY_NUM LIBGL_ALWAYS_SOFTWARE=1 TOOLS_METRICS=1 ./bin/tools >/tmp/tools-gate0.log 2>&1 &
APP=$!
sleep 12

if ! kill -0 "$APP" 2>/dev/null; then
  echo "gate0 FAIL: app exited"
  cat /tmp/tools-gate0.log
  exit 1
fi

read -r RSS ANON FILE < <(awk '
  /VmRSS:/ {rss=$2}
  /RssAnon:/ {anon=$2}
  /RssFile:/ {file=$2}
  END {print rss, anon, file}
' /proc/$APP/status)
HEAP=$(grep -o 'heap=[0-9.]*MB' /tmp/tools-gate0.log | tail -1 | cut -d= -f2 | tr -d 'MB')

echo "gate0: Go heap ${HEAP:-?}MB, private RSS $((ANON/1024))MB, total RSS $((RSS/1024))MB (shared file pages $((FILE/1024))MB)"

if [[ -z "$HEAP" ]]; then
  echo "gate0 FAIL: no metrics output"
  cat /tmp/tools-gate0.log
  exit 1
fi
awk -v h="$HEAP" 'BEGIN { exit !(h < 60) }' || { echo "gate0 FAIL: heap >= 60MB"; exit 1; }
[[ "$ANON" -lt $((60*1024)) ]] || { echo "gate0 FAIL: private RSS >= 60MB"; exit 1; }
echo "gate0 PASS"
