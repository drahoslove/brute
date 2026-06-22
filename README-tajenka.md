# Tajenka web solver

In-browser auto-solver for Alík "tajenka" crosswords. Paste the page source, and a
pool of WebAssembly workers brute-forces each row from its murmur3 hash, using the
`data-pomoc` shared letters and the tajenka column to shrink the search. Built on
the [`brute`](./README.md) cracker.

## Use locally

```bash
go run serve.go              # serves . on http://localhost:8080
# open http://localhost:8080/tajenka.html
```

Then: **Načíst kód** (parse) → **PROLOMIT V PROHLÍŽEČI** (solve). The `📋` button on
each solved row copies the word; on Alík click the row's first cell and paste.

(Plain `file://` won't work — Web Workers and `.wasm` need http.)

## Build the wasm

Only needed if you change the Go code:

```bash
./build-wasm.sh              # rebuilds brute.wasm + copies wasm_exec.js
```

## Put it online

Upload these **7 files** (same folder, relative paths — a subdirectory is fine):

```
tajenka.html
brute-solver.js
auto-solver.js
brute-worker.js
wasm_exec.js
brute.wasm
tajenka-example.html        # optional: only the "ukázka" (load example) button needs it
```

Any static host works (GitHub Pages, Netlify, Cloudflare Pages, …). Notes:

- Serve over **HTTPS** — the per-row copy buttons use the clipboard API.
- `.wasm` should be sent as `application/wasm`; the worker falls back gracefully if not.
- No COOP/COEP headers needed (cancellation uses `worker.terminate()`, not SharedArrayBuffer).
- `brute.wasm` is ~3.9 MB (~1 MB gzipped) downloaded once — make sure the host gzips it.

Not needed online: the `*.go` files, `serve.go`, `build-wasm.sh`, `brute.exe`, the wordlist.
