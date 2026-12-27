#!/usr/bin/env bash
# Build and verify Tidefall. Requires Go 1.27+ and no C compiler for release builds.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "==> go test ./..."
go test ./...

if command -v gcc >/dev/null 2>&1; then
  echo "==> go test -race ./internal/core/..."
  go test -race ./internal/core/...
fi

echo "==> go vet ./..."
go vet ./...

mkdir -p dist

# Windows icon + DPI manifest resource. The generated .syso is committed, so
# this regeneration is only needed when the icon/manifest changes.
if [[ "${REGEN_ICON:-0}" == "1" || ! -f cmd/tidefall/rsrc_windows_amd64.syso ]]; then
  echo "==> generating Windows resource (icon + manifest)"
  (cd "${TMPDIR:-/tmp}" && go run github.com/akavel/rsrc@v0.10.2 \
    -arch amd64 \
    -ico "$ROOT/assets/tidefall.ico" \
    -manifest "$ROOT/cmd/tidefall/tidefall.exe.manifest" \
    -o "$ROOT/cmd/tidefall/rsrc_windows_amd64.syso")
fi

echo "==> building Linux binary (CGO_ENABLED=0)"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/tidefall-linux-amd64 ./cmd/tidefall

echo "==> building Windows single-file executable (CGO_ENABLED=0, icon embedded)"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist/tidefall.exe ./cmd/tidefall

echo "==> artifacts"
ls -lh dist/tidefall.exe dist/tidefall-linux-amd64
