#!/usr/bin/env bash
set -euo pipefail

BIN="$(mktemp -d)/vecknit"
trap 'rm -rf "$(dirname "$BIN")"' EXIT

go build -o "$BIN" ./cmd/vecknit

echo "=== 1. Version ==="
"$BIN" version

echo "=== 2. Offline Vector Health & Drift Demo ==="
"$BIN" demo

echo "=== 3. Clean Orthogonal Vectors CI Gate ==="
WORK="$(dirname "$BIN")/clean.jsonl"
cat > "$WORK" <<'EOF'
{"id":"c1","vector":[1,0,0,0]}
{"id":"c2","vector":[0,1,0,0]}
{"id":"c3","vector":[0,0,1,0]}
{"id":"c4","vector":[0,0,0,1]}
EOF
"$BIN" audit "$WORK" --fail-on-high --format md | grep -q "PASS"

echo "VECKNIT_SMOKE_PASS"
