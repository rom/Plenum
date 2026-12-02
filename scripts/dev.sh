#!/bin/sh
# Development: Go server (config/dev.yaml) on :8080 + Vite dev server with hot
# reload on :5173 (proxying /api to the Go server). Works on Linux and macOS.
# Open http://localhost:5173 — the admin password is printed on first start.
set -eu
cd "$(dirname "$0")/.."
mkdir -p data
export PLENUM_PUBLIC_URL="${PLENUM_PUBLIC_URL:-http://localhost:5173}"
[ -d web/node_modules ] || (cd web && npm install)
go run ./cmd/plenum serve -dev -config config/dev.yaml &
GO_PID=$!
trap 'kill $GO_PID 2>/dev/null || true' EXIT INT TERM
(cd web && npm run dev -- --host 127.0.0.1)
