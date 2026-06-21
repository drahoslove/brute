package main

// Shared search core, used by both the CLI (brute.go, //go:build !js) and the
// WebAssembly entry point (wasm_main.go, //go:build js). It must stay free of
// anything CLI- or browser-specific.

import (
	"regexp"

	"github.com/spaolacci/murmur3"
)

// var CHARS = []rune("oenatvsilkrdpmuzjycbhfg")             // -xwq
var CHARS = []rune("oenatvsilkrdpímuázjyěcbéhřýžčšůfgúňxťóďwqχ") // -xťóďwq

// VOWELS is the vowel subset of CHARS, used to restrict positions marked as
// samohláska in the crossword (per-position alphabets).
var VOWELS = []rune("aáeéěiíoóuúůyý")

var DECANON_MAP = map[rune]string{
	'a': "aá",
	'á': "aá",
	'b': "b",
	'c': "cčχ",
	'č': "cčχ",
	'χ': "cčχ",
	'd': "dď",
	'ď': "dď",
	'e': "eéě",
	'é': "eéě",
	'ě': "eéě",
	'f': "f",
	'g': "g",
	'h': "h",
	'i': "iíyý",
	'í': "iíyý",
	'y': "iíyý",
	'ý': "iíyý",
	'j': "j",
	'k': "k",
	'l': "l",
	'm': "m",
	'n': "nň",
	'ň': "nň",
	'o': "oó",
	'ó': "oó",
	'p': "p",
	'r': "rř",
	'ř': "rř",
	's': "sš",
	'š': "sš",
	't': "tť",
	'ť': "tť",
	'u': "uůú",
	'ů': "uůú",
	'ú': "uůú",
	'v': "vw",
	'w': "vw",
	'x': "x",
	'z': "zž",
	'ž': "zž",
}

func decanon(word []rune, hint []int) []rune {
	decanWord := make([]rune, len(word))
	copy(decanWord, word)
	for i, r := range decanWord {
		alts, exists := DECANON_MAP[r]
		ralts := []rune(alts)
		if exists {
			decanWord[i] = ralts[hint[i]%len(ralts)]
		}
	}
	return decanWord
}

var isSyllabes *regexp.Regexp
var tooMuchVowels *regexp.Regexp
var tooMuchConsonants *regexp.Regexp

func init() {
	isSyllabes = regexp.MustCompile(
		`^(((ch|[xwghkrdtnbflmpsvzžščřcjďťň]){0,3})[aáeéěiíyýoóuúůvlr][xwghkrdtnbflmpsvzžščřcjďťň]{0,3} ?)+$`,
	)
	tooMuchConsonants = regexp.MustCompile(`[xwghkdtnbfmpszžščřcjďťň]{5}`)
	tooMuchVowels = regexp.MustCompile(`[aáeéěiíyýoóuúů]{4}`)
}

func escape(text []rune, t []byte) []byte { // WARNING only works on subset of unicode
	j := 0
	hex := "0123456789abcdef"
	for _, c := range text {
		if c == ' ' { // encode rune to utf8 coding and escape as encodeURI
			t[j] = '%'
			t[j+1] = hex[byte(c)>>4]
			t[j+2] = hex[byte(c)&15]
			j += 3
		} else if c > 0x7F { // 110xxxxx 10xxxxxx
			b2 := byte(0b10_000000 | (0b00_111111 & c))
			b1 := byte(0b110_00000 | (0b000_11111 & (c >> 6)))
			t[j] = '%'
			t[j+1] = hex[b1>>4]
			t[j+2] = hex[b1&15]
			j += 3
			t[j] = '%'
			t[j+1] = hex[b2>>4]
			t[j+2] = hex[b2&15]
			j += 3
		} else {
			t[j] = byte(c)
			j++
		}
	}
	return t[:j]
}

func isPossibleWord(word []rune) bool {
	w := []byte(string(word))
	return len(word) <= 4 || isSyllabes.Match(w) &&
		!tooMuchConsonants.Match(w) &&
		!tooMuchVowels.Match(w)
}

// SearchOpts configures one enumeration range (typically one worker's slice of
// the whole space). Partitioning across workers is done by the caller simply by
// passing a smaller Alphabets[somePosition].
type SearchOpts struct {
	Templ       []rune   // length wordLen; a nonzero rune = a fixed letter (known, or a space)
	Alphabets   [][]rune // length wordLen; for each free position (Templ[pos]==0) its candidate runes
	Hash        uint32   // target murmur32 hash
	DecanonHint []int    // per-character decanonicalisation hint (nil = no confirmation possible)
	OnProgress  func(counter int, word []rune)
	OnFound     func(word []rune, note string) // called for each reported match ("✔"/"?"/"×")
	ShouldStop  func() bool                    // polled on the modPrint cadence; true = abort
}

const modPrint = 1 << 16

// searchRange enumerates the cartesian product of Alphabets over the free
// positions (Templ[pos]==0), hashes each candidate, and reports matches via
// OnFound. It returns true as soon as a decanon-confirmed ("✔") match is found,
// stopping early; otherwise it runs the whole range and returns false.
func searchRange(o SearchOpts) (found bool) {
	templ := o.Templ
	wordLen := len(templ)
	word := make([]rune, wordLen)
	counter := 0

	free := make([]int, 0, wordLen) // positions that still vary
	for pos, c := range templ {
		if c == 0 {
			if len(o.Alphabets[pos]) == 0 {
				return false // empty slice for this range (e.g. more workers than candidates)
			}
			free = append(free, pos)
			word[pos] = o.Alphabets[pos][0]
		} else {
			word[pos] = c
		}
	}

	buf := make([]byte, 3*2*wordLen)  // candidate, escaped
	dbuf := make([]byte, 3*2*wordLen) // decanon candidate, escaped (separate from buf)

	report := func() bool { // returns true on a confirmed (decanon) match
		note := ""
		confirmed := false
		if o.DecanonHint != nil {
			if murmur3.Sum32WithSeed(escape(decanon(word, o.DecanonHint), dbuf), 0) == o.Hash {
				note, confirmed = "✔", true
			}
		} else if isPossibleWord(word) {
			note = "?"
		} else {
			note = "×"
		}
		if note != "" && o.OnFound != nil {
			o.OnFound(word, note)
		}
		return confirmed
	}

	// fully constrained: a single candidate, nothing to vary
	if len(free) == 0 {
		counter++
		if murmur3.Sum32WithSeed(escape(word, buf), 0) == o.Hash {
			if report() {
				return true
			}
		}
		if o.OnProgress != nil {
			o.OnProgress(counter, word)
		}
		return false
	}

	// precompute escaped bytes per candidate, per free position, and the radices
	escSeq := make([][][]byte, wordLen) // escSeq[pos][index] -> escaped bytes
	radix := make([]int, wordLen)
	max := 1
	{
		var tmp [12]byte
		for _, pos := range free {
			alpha := o.Alphabets[pos]
			radix[pos] = len(alpha)
			max *= len(alpha)
			seq := make([][]byte, len(alpha))
			for i, c := range alpha {
				seq[i] = append([]byte(nil), escape([]rune{c}, tmp[:])...)
			}
			escSeq[pos] = seq
		}
	}

	indexes := make([]int, wordLen) // current index into each free position's alphabet

	// The last free position is the fastest-changing digit, so the escaped
	// prefix before it and the constant tail after it stay put between carries.
	m := len(free)
	lastFree := free[m-1]
	tailBuf := make([]byte, 3*2*wordLen)
	tail := escape(word[lastFree+1:], tailBuf)
	prefixLen := len(escape(word[:lastFree], buf))

	for i := 0; i < max; i++ {
		if i%modPrint == 0 {
			if o.ShouldStop != nil && o.ShouldStop() {
				return false
			}
			if o.OnProgress != nil {
				o.OnProgress(counter, word)
			}
		}

		// assemble candidate: prefix | changed char | tail
		n := prefixLen + copy(buf[prefixLen:], escSeq[lastFree][indexes[lastFree]])
		n += copy(buf[n:], tail)

		counter++
		if murmur3.Sum32WithSeed(buf[:n], 0) == o.Hash {
			if report() {
				return true
			}
		}

		// increment the mixed-radix odometer over free positions, lastFree first
		indexes[lastFree]++
		if indexes[lastFree] < radix[lastFree] {
			word[lastFree] = o.Alphabets[lastFree][indexes[lastFree]]
		} else { // carry into higher digits and rebuild the prefix
			indexes[lastFree] = 0
			word[lastFree] = o.Alphabets[lastFree][0]
			for k := m - 2; k >= 0; k-- {
				p := free[k]
				indexes[p]++
				if indexes[p] < radix[p] {
					word[p] = o.Alphabets[p][indexes[p]]
					break
				}
				indexes[p] = 0
				word[p] = o.Alphabets[p][0]
			}
			prefixLen = len(escape(word[:lastFree], buf))
		}
	}

	if o.OnProgress != nil {
		o.OnProgress(counter, word)
	}
	return false
}
