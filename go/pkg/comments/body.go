package comments

import (
	"strings"
	"unicode"

	"github.com/may-journal/fitness-runner/go/pkg/mdx"
)

// measureBodies sets each placed block's body totals from the file's code view: its comment blocks, their words and its code tokens.
// A nil view is built from the file, only when some block sits in a body.
func (s source) measureBodies(blocks []Block, view []byte) {
	totals := commentTotals(blocks)
	if len(totals) == 0 {
		return
	}
	rows := lines(s.viewOr(view))
	for _, t := range totals {
		t.Tokens = rowTokens(rows[t.From:min(t.To-1, len(rows))])
	}
	for i := range blocks {
		if t, ok := totals[blocks[i].Body.From]; ok {
			blocks[i].Body = *t
		}
	}
}

// viewOr is view, or the file's code view when view is nil.
func (s source) viewOr(view []byte) []byte {
	if view == nil {
		return s.codeView()
	}
	return view
}

// commentTotals counts the comment blocks and words of each body among blocks, by its opening line.
func commentTotals(blocks []Block) map[int]*Body {
	totals := map[int]*Body{}
	for _, b := range blocks {
		if b.Body.From == 0 {
			continue
		}
		if totals[b.Body.From] == nil {
			totals[b.Body.From] = &Body{From: b.Body.From, To: b.Body.To}
		}
		totals[b.Body.From].Blocks++
		totals[b.Body.From].Words += proseWords(b.Text)
	}
	return totals
}

// proseWords counts the words of a comment outside the code its Markdown fences, so a drawn diagram or example adds none.
func proseWords(text string) int {
	return mdx.WordCount(strings.Join(mdx.BlankFenced(strings.Split(Markdown(text), "\n")), "\n"))
}

// rowTokens counts the tokens of rows, since no token spans a line break.
func rowTokens(rows []string) int {
	n := 0
	for _, row := range rows {
		n += tokens(row)
	}
	return n
}

// tokens counts the tokens of code: each run of letters, digits and underscores, and each other visible character.
func tokens(row string) int {
	n, inWord := 0, false
	for _, r := range row {
		word := wordRune(r)
		if startsToken(r, word, inWord) {
			n++
		}
		inWord = word
	}
	return n
}

// startsToken reports whether r opens a token: the first rune of a word, or any other visible character.
func startsToken(r rune, word, inWord bool) bool {
	if word {
		return !inWord
	}
	return !unicode.IsSpace(r)
}

// wordRune reports a letter, digit or underscore, which a name or number is made of.
func wordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// markLeads marks the first block of each function body among blocks, which the run judges.
func markLeads(blocks []Block) {
	type key struct {
		path string
		from int
	}
	seen := map[key]bool{}
	for i := range blocks {
		k := key{blocks[i].Path, blocks[i].Body.From}
		if k.from > 0 && !seen[k] {
			seen[k], blocks[i].Body.Lead = true, true
		}
	}
}
