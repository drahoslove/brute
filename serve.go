//go:build ignore

// Tiny static file server for the tajenka web UI.
// Run with:  go run serve.go   (then open http://localhost:8080/tajenka.html)
// Web Workers and WebAssembly won't load from file://, so this is required.
package main

import (
	"flag"
	"log"
	"net/http"
	"strings"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "address to listen on")
	flag.Parse()

	fs := http.FileServer(http.Dir("."))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".wasm") {
			w.Header().Set("Content-Type", "application/wasm") // needed for instantiateStreaming
		}
		w.Header().Set("Cache-Control", "no-cache")
		fs.ServeHTTP(w, r)
	})

	log.Printf("serving . on http://%s  (open /tajenka.html)", *addr)
	log.Fatal(http.ListenAndServe(*addr, handler))
}
