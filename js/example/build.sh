#!/bin/sh
# Builds the example and copies wasm_exec.js from the installed Go.
set -e
cd "$(dirname "$0")"
GOOS=js GOARCH=wasm go build -o main.wasm .
GOROOT=$(go env GOROOT)
cp "$GOROOT/lib/wasm/wasm_exec.js" . 2>/dev/null || cp "$GOROOT/misc/wasm/wasm_exec.js" .
echo "Built. Serve the js folder, for example: (cd .. && python3 -m http.server 8080), then open http://localhost:8080/example/"
