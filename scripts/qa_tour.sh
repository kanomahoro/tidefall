#!/usr/bin/env bash
# Automated screenshot / interaction smoke tour. Drives real Ebitengine scenes
# (including synthetic mouse clicks) and exits after writing PNGs.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
OUT="${1:-$ROOT/dist/qa}"
CFG="$(mktemp -d "${TMPDIR:-/tmp}/tidefall-qa-cfg.XXXXXX")"
mkdir -p "$OUT"
echo "==> QA tour output: $OUT"
TIDEFALL_QA_TOUR="$OUT" go run ./cmd/tidefall -config-dir "$CFG" -seed 24680 -daily-date 20261227
ls -1 "$OUT"
