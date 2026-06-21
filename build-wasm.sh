#!/usr/bin/env bash
# Build the WebAssembly cracker + copy the Go runtime glue next to it.
set -euo pipefail
cd "$(dirname "$0")"

GOOS=js GOARCH=wasm go build -o brute.wasm .
echo "built brute.wasm ($(wc -c < brute.wasm) bytes)"

GR="$(go env GOROOT)"
for p in "$GR/lib/wasm/wasm_exec.js" "$GR/misc/wasm/wasm_exec.js"; do
  if [ -f "$p" ]; then cp "$p" ./wasm_exec.js && echo "copied wasm_exec.js"; break; fi
done
