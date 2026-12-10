#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

echo "[1/2] Building unified multi-theme frontend (web/dist)..."
npm --prefix web install --no-audit --no-fund
npm --prefix web run build

echo "[2/2] Building Go binary..."
CGO_ENABLED=0 go build -ldflags="-s -w" -o beacontower .
echo "Done: $ROOT/beacontower"
