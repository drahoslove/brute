//go:build !js

package main

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"runtime/pprof"
)

const CURSUP = "\033[A"

type Progress struct {
	word    []rune
	counter int
}

var timeStart = time.Time{}

const HASH_BASE = 36

var WORKERS = 4

var HASH uint32 // hash to be compared against

func init() {
	WORKERS = runtime.NumCPU()/2 - 1
	if WORKERS < 2 {
		WORKERS = 2
	}

	if w := os.Getenv("WORKERS"); w != "" {
		if ww, err := strconv.ParseUint(w, 10, 32); err == nil {
			WORKERS = int(ww)
		}
	}
}

// partition splits vals into n contiguous (near-equal) slices. Because every
// value of the split position has an identically sized subtree, this keeps the
// workers balanced; slices may be empty when n > len(vals).
func partition(vals []rune, n int) [][]rune {
	out := make([][]rune, n)
	for i := range out {
		lo := i * len(vals) / n
		hi := (i + 1) * len(vals) / n
		out[i] = vals[lo:hi]
	}
	return out
}

func main() {
	enableVirtualTerminal() // make ANSI cursor codes work on the Windows console

	if len(os.Args) != 3 && len(os.Args) != 4 {
		fmt.Println("invalid number of arguments")
		return
	}

	var wordLen = 5
	var templ = []rune{}

	hashString := os.Args[1]

	h, err := strconv.ParseUint(hashString, HASH_BASE, 32)
	if err != nil {
		fmt.Println("invalid murmur hashs - must be base %i", HASH_BASE)
		return
	}
	HASH = uint32(h)
	knownChars := 0

	// set templ and wordlen from second arg
	{
		l, err := strconv.ParseUint(os.Args[2], 10, 32)
		if err != nil { // template as arg
			wordLen = len([]rune(os.Args[2]))
			templ = make([]rune, wordLen)
			for i, c := range []rune(os.Args[2]) { // copy template and count known chars
				if c != '-' {
					templ[i] = c
					knownChars++
				}
			}
		} else { // size as arg
			wordLen = int(l)
			templ = make([]rune, wordLen)
		}
	}

	var decanonHint []int = nil
	if len(os.Args) > 3 { // decanon hint
		decanonHint = make([]int, len(os.Args[3]))
		for i, c := range os.Args[3] {
			l, _ := strconv.ParseUint(string(c), HASH_BASE, 32)
			decanonHint[i] = int(l)
		}
	}

	fmt.Printf("chars/wordlen: %v/%v \n\n\n", wordLen-knownChars, wordLen)

	if wordLen-knownChars > 10 {
		fmt.Printf("Too long - I give up")
		return
	}

	timeStart = time.Now()

	// free positions get the full alphabet; the CLI does not use the per-position
	// vowel restriction (that is driven by the web auto-solver)
	free := []int{}
	alphabets := make([][]rune, wordLen)
	for pos := range templ {
		if templ[pos] == 0 {
			free = append(free, pos)
			alphabets[pos] = CHARS
		}
	}
	max := 1
	for range free {
		max *= len(CHARS)
	}

	file, _ := os.Create("./cpu.pprof")
	pprof.StartCPUProfile(file)
	defer pprof.StopCPUProfile()
	defer file.Close()

	// partition the first free position's alphabet across the workers
	nw := WORKERS
	splitPos := -1
	var slices [][]rune
	if len(free) > 0 {
		splitPos = free[0]
		slices = partition(CHARS, WORKERS)
	} else {
		nw = 1
		slices = [][]rune{nil}
	}

	progresses := make([]chan Progress, nw)
	for i := range progresses {
		progresses[i] = make(chan Progress)
	}
	allDone := make(chan bool)

	go func() { // output printer
		ticker := time.NewTicker(time.Second / 30)
		words := make([]string, nw)
		counts := make([]int, nw)

		done := false // used to stop the printer

		defer ticker.Stop()
		for {
			select {
			case <-allDone:
				done = true // set to stop in next ticker
			case <-ticker.C:
				counter := 0
				for i := 0; i < nw; i++ {
					if prog, ok := <-progresses[i]; ok {
						word := string(prog.word)
						if utf8.RuneCountInString(word) == wordLen { // guard against partial reads
							words[i] = word
						}
						counts[i] = prog.counter
					}
					counter += counts[i]
				}
				unit := ""
				speed := float64(counter) / (time.Since(timeStart).Seconds())
				if speed > 1000 {
					speed /= 1000
					unit = "k"
					if speed > 1000 {
						speed /= 1000
						unit = "M"
					}
				}

				str := fmt.Sprintf(
					"%s%s> %s \n%s\t %s\t (%s)\n",
					CURSUP, CURSUP,
					string(strings.Join(words, " ")),                         // current combination
					fmt.Sprintf("%.3f%%", 100*float64(counter)/float64(max)), // percentages done
					eta(float64(counter)/float64(max)),                       // remaining time
					fmt.Sprintf("%.1f%s/s", speed, unit),
				)
				fmt.Printf("% -8s", str) // padding
				if done {                // finish
					allDone <- true
					return
				}
			}
		}
	}()

	var stopFlag int32
	shouldStop := func() bool { return atomic.LoadInt32(&stopFlag) != 0 }
	cliFound := func(w []rune, note string) {
		fmt.Printf("%s%sWord found: %s %s %s\n\n\n",
			CURSUP, CURSUP, strings.Replace(string(w), "χ", "ch", 1), note,
			spaces((wordLen+1)*(WORKERS-1)-11),
		)
	}

	var wg sync.WaitGroup
	for i := 0; i < nw; i++ {
		wg.Add(1)
		go func(i int, slice []rune) {
			defer wg.Done()
			defer close(progresses[i])
			if len(free) > 0 && len(slice) == 0 {
				return // nothing assigned to this worker
			}
			a := make([][]rune, wordLen)
			copy(a, alphabets)
			if splitPos >= 0 {
				a[splitPos] = slice
			}
			found := searchRange(SearchOpts{
				Templ:       templ,
				Alphabets:   a,
				Hash:        HASH,
				DecanonHint: decanonHint,
				OnProgress: func(c int, w []rune) {
					select {
					case progresses[i] <- Progress{append([]rune(nil), w...), c}:
					default:
						// nothing
					}
				},
				OnFound:    cliFound,
				ShouldStop: shouldStop,
			})
			if found {
				atomic.StoreInt32(&stopFlag, 1) // tell the others to stop
			}
		}(i, slices[i])
	}

	wg.Wait()
	allDone <- true // notify printer to finish
	<-allDone       // wait for printer to actually finish
	fmt.Printf("Finished in %s", runTime())
}

func eta(progress float64) string {
	sofar := time.Since(timeStart)
	d := time.Duration(float64(sofar)/progress - float64(sofar))
	return fmt.Sprintf("%vh %vm %vs",
		int(d.Seconds()/3600),
		int(d.Seconds()/60)%60,
		int(d.Seconds())%60,
	)
}

func runTime() string {
	d := time.Since(timeStart)
	return d.String()
}

func spaces(n int) string {
	if n < 0 {
		return ""
	}
	return strings.Repeat(" ", n)
}
