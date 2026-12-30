package sharing

import (
	"cmp"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/dupe"
	"github.com/may-journal/fitness-runner/go/pkg/repocheck"
)

// Match is another check that resembles one, and how much, from 0 to 1.
type Match struct {
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

// Likely reports whether the match is probably the same rule. A lower score
// comes from common words alone, so only `fitness share --json` gives it.
func (m Match) Likely() bool {
	return m.Score >= sameRule
}

const (
	// closeWords is the least share of words two checks' summaries have in
	// common for one to count as close to the other.
	closeWords = 0.1
	// sameRule is the least share of words in common that makes two checks
	// probably one rule.
	sameRule = 0.5
	// maxClosest is the most close checks a report names.
	maxClosest = 2
	// copiedCode is the least share of the smaller check's code found in the
	// other for one to count as a copy.
	copiedCode = 0.4
	// runLength is how many tokens in a row two checks must share, so a common
	// word alone says nothing.
	runLength = 8
	// fewestRuns is the least runs a check holds before its code is compared.
	fewestRuns = 20
)

// Closest is the shared checks whose summary, by name in shared, reads most
// like that of the check name, best first.
func Closest(name, summary string, shared map[string]string) []Match {
	words := dupe.Of(name, summary)
	var found []Match
	for other, says := range shared {
		if score := dupe.Score(words, dupe.Of(other, says)); score >= closeWords {
			found = append(found, Match{other, score})
		}
	}
	sortMatches(found)
	return found[:min(len(found), maxClosest)]
}

// sortMatches orders found best first, then by name.
func sortMatches(found []Match) {
	slices.SortFunc(found, func(a, b Match) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), strings.Compare(a.Name, b.Name))
	})
}

// Copies is the checks among others whose code holds much of c's, or the
// reverse, best first. A rule kept under another name is found this way.
func Copies(c repocheck.Check, others map[string]repocheck.Check) []Match {
	own := runs(codeOf(c))
	var found []Match
	for name, other := range others {
		if score := overlap(own, runs(codeOf(other))); score >= copiedCode {
			found = append(found, Match{name, score})
		}
	}
	sortMatches(found)
	return found
}

// codeOf is the text of c's program, or of its Go sources without tests.
func codeOf(c repocheck.Check) string {
	files := []string{c.Path}
	if c.Source != "" {
		files, _ = filepath.Glob(filepath.Join(c.Source, "*.go"))
	}
	var text strings.Builder
	for _, file := range files {
		if raw, err := os.ReadFile(file); err == nil && !strings.HasSuffix(file, "_test.go") {
			text.Write(raw)
		}
	}
	return text.String()
}

// tokenRe is one word, number or mark of any language's code.
var tokenRe = regexp.MustCompile(`\w+|[^\w\s]`)

// runs is the set of each runLength tokens in a row of text.
func runs(text string) map[string]bool {
	tokens := tokenRe.FindAllString(text, -1)
	found := map[string]bool{}
	for i := 0; i+runLength <= len(tokens); i++ {
		found[strings.Join(tokens[i:i+runLength], " ")] = true
	}
	return found
}

// overlap is the share of the smaller set that the other holds, or 0 when
// one is too small to say.
func overlap(a, b map[string]bool) float64 {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(a) < fewestRuns {
		return 0
	}
	both := 0
	for run := range a {
		if b[run] {
			both++
		}
	}
	return float64(both) / float64(len(a))
}
