#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
scripts/gate0.sh
scripts/gate1.sh
scripts/gate2.sh
scripts/gate3.sh
