//go:build js

package main

// WebAssembly entry point. Exposes a single function on the global scope:
//
//	bruteSearch(jobJSON, onProgress, onFound) -> { found: bool, error?: string }
//
// where jobJSON describes one search range. It runs synchronously (it is meant
// to be called inside a dedicated Web Worker), invoking the JS callbacks for
// progress and matches.

import (
	"encoding/json"
	"syscall/js"
)

type cellJSON struct {
	Fixed    string   `json:"fixed"`    // a fixed letter (known cell or a space); "" if the cell is free
	Alphabet []string `json:"alphabet"` // candidate letters for a free cell
}

type jobJSON struct {
	Hash        uint32     `json:"hash"`
	Cells       []cellJSON `json:"cells"`
	DecanonHint []int      `json:"decanonHint"`
}

func firstRune(s string) rune {
	for _, r := range s {
		return r
	}
	return 0
}

func bruteSearch(this js.Value, args []js.Value) interface{} {
	var job jobJSON
	if err := json.Unmarshal([]byte(args[0].String()), &job); err != nil {
		return map[string]interface{}{"error": err.Error()}
	}
	onProgress := args[1]
	onFound := args[2]

	wordLen := len(job.Cells)
	templ := make([]rune, wordLen)
	alphabets := make([][]rune, wordLen)
	for i, c := range job.Cells {
		if c.Fixed != "" {
			templ[i] = firstRune(c.Fixed)
		} else {
			a := make([]rune, len(c.Alphabet))
			for k, s := range c.Alphabet {
				a[k] = firstRune(s)
			}
			alphabets[i] = a
		}
	}

	var hint []int
	if len(job.DecanonHint) == wordLen {
		hint = job.DecanonHint
	}

	found := searchRange(SearchOpts{
		Templ:       templ,
		Alphabets:   alphabets,
		Hash:        job.Hash,
		DecanonHint: hint,
		OnProgress: func(counter int, word []rune) {
			if onProgress.Truthy() {
				onProgress.Invoke(counter, string(word))
			}
		},
		OnFound: func(word []rune, note string) {
			if onFound.Truthy() {
				onFound.Invoke(string(word), note)
			}
		},
	})

	return map[string]interface{}{"found": found}
}

func main() {
	js.Global().Set("bruteSearch", js.FuncOf(bruteSearch))
	select {} // keep the instance alive so the export stays callable
}
