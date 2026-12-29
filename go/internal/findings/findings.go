// Package findings draws a check's findings over each flagged file, before
// and after its --fix.
//
// The after view comes from a real --fix on a copy of the repo's files. A diff
// marks each line the fix deletes red and each it edits amber. A changed line
// no finding covers joins the finding above it, and a file the fix leaves
// alone shows only its before view.
//
// CI draws a page for each failed check in the reports artifact. It joins them
// into one page on the pull request's Artifacts tab, named for the job and tied
// to the commit judged. A run with none to draw publishes its checks' results
// there instead. Where GitHub refuses the findings, the first five pages get
// Actions artifacts, which one comment links and a later run edits in place.
package findings

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// Source is one flagged file: its text as the run read it, and as the
// check's --fix left it on a copy.
type Source struct {
	// Path is the file, relative to the repo root, as the findings name it.
	Path string
	// Before is the file as the run read it.
	Before string
	// After is the file after --fix, when Fixed.
	After string
	// Fixed says the check's --fix changed the file, so After holds its
	// result. A check with no --fix leaves it false and the page shows
	// Before only.
	Fixed bool
}

// Flagged lists each file the findings name, in order of first mention.
func Flagged(found []checkkit.Finding) []string {
	var files []string
	for _, f := range found {
		if f.File != "" && !slices.Contains(files, f.File) {
			files = append(files, f.File)
		}
	}
	return files
}

// note is one finding as the page shows it.
type note struct {
	// ID numbers the finding on the page, from 1, and picks its tint.
	ID int
	checkkit.Finding
}

// Tint is which of the page's finding tints the note's lines take, so
// findings next to each other read apart.
func (n note) Tint() int { return (n.ID-1)%4 + 1 }

// line is one numbered line of a file, and how --fix changed it.
type line struct {
	N    int
	Text string
	// Mark is deleted, edited or empty for a line --fix kept.
	Mark string
}

// block is a run of before lines that one finding owns, or that no finding
// owns when Note is nil.
type block struct {
	Note  *note
	Lines []line
	// First says this is the first block of its finding, which shows the
	// rule and fix; a later one points back to it.
	First bool
}

// Label names the block's lines, such as "Line 32" or "Lines 9 to 20".
func (b block) Label() string {
	first, last := b.Lines[0].N, b.Lines[len(b.Lines)-1].N
	if first == last {
		return fmt.Sprintf("Line %d", first)
	}
	return fmt.Sprintf("Lines %d to %d", first, last)
}

// file is one flagged file as the page draws it.
type file struct {
	Path string
	// Whole holds the findings on the whole file, or on a line past its end.
	Whole  []note
	Before []block
	// After is the file after --fix, or nil when the check has no fix.
	After            []line
	Fixed            bool
	Deleted, Changed int
}

// page is what the template draws.
type page struct {
	Check string
	// Loose holds the findings that name no file.
	Loose    []note
	Files    []file
	Findings int
}

// build lays out the page for check from its findings and flagged files.
func build(check string, found []checkkit.Finding, sources []Source) page {
	p := page{Check: check, Findings: len(found)}
	notes := make([]note, len(found))
	for i, f := range found {
		notes[i] = note{ID: i + 1, Finding: f}
		if f.File == "" {
			p.Loose = append(p.Loose, notes[i])
		}
	}
	for _, s := range sources {
		p.Files = append(p.Files, layout(s, notesIn(notes, s.Path)))
	}
	return p
}

// notesIn picks the notes on path, by line.
func notesIn(notes []note, path string) []note {
	var in []note
	for _, n := range notes {
		if n.File == path {
			in = append(in, n)
		}
	}
	slices.SortStableFunc(in, func(a, b note) int { return cmp.Compare(a.Line, b.Line) })
	return in
}

// layout draws one file: its lines marked by the diff, then grouped by the
// finding that owns each.
func layout(s Source, notes []note) file {
	f := file{Path: s.Path, Fixed: s.Fixed}
	lines := f.diff(s)
	f.count(lines)
	onLines := f.place(notes, len(lines))
	f.Before = blocks(lines, owners(lines, onLines), onLines)
	return f
}

// diff numbers the before lines with their marks, and sets the after view
// when the fix changed the file.
func (f *file) diff(s Source) []line {
	before := split(s.Before)
	if !s.Fixed {
		return numbered(before, make([]string, len(before)))
	}
	after := split(s.After)
	beforeMarks, afterMarks := marks(before, after)
	f.After = numbered(after, afterMarks)
	return numbered(before, beforeMarks)
}

// count tallies the lines the fix deletes and edits.
func (f *file) count(lines []line) {
	for _, l := range lines {
		switch l.Mark {
		case deleted:
			f.Deleted++
		case edited:
			f.Changed++
		}
	}
}

// place keeps the notes on a line of the file's n lines, and puts the rest
// with the findings on the whole file.
func (f *file) place(notes []note, n int) []note {
	var onLines []note
	for _, note := range notes {
		if note.Line <= 0 || note.Line > n {
			f.Whole = append(f.Whole, note)
		} else {
			onLines = append(onLines, note)
		}
	}
	return onLines
}

// owners gives each line the index in notes, sorted by line, of the finding
// that owns it, or -1. A finding owns Line through EndLine, where a later
// one owns its own lines; a changed line nobody owns joins the one above.
func owners(lines []line, notes []note) []int {
	owner := ranges(notes, len(lines))
	above := startedAbove(notes, len(lines))
	for i, l := range lines {
		if owner[i] < 0 && l.Mark != kept {
			owner[i] = above[i]
		}
	}
	return owner
}

// ranges gives each of n lines the index in notes of the last finding whose
// Line through EndLine covers it, or -1.
func ranges(notes []note, n int) []int {
	owner := slices.Repeat([]int{-1}, n)
	for i, note := range notes {
		for l := note.Line; l <= min(max(note.Line, note.EndLine), n); l++ {
			owner[l-1] = i
		}
	}
	return owner
}

// startedAbove gives each of n lines the index in notes of the last finding
// that starts on or above it, or -1. The notes are sorted by line.
func startedAbove(notes []note, n int) []int {
	above, last, next := make([]int, n), -1, 0
	for i := range above {
		for next < len(notes) && notes[next].Line <= i+1 {
			last, next = next, next+1
		}
		above[i] = last
	}
	return above
}

// blocks groups lines into runs of one owner.
func blocks(lines []line, owner []int, notes []note) []block {
	var out []block
	shown := map[int]bool{}
	for i, l := range lines {
		if i > 0 && owner[i] == owner[i-1] {
			out[len(out)-1].Lines = append(out[len(out)-1].Lines, l)
			continue
		}
		b := block{Lines: []line{l}}
		if o := owner[i]; o >= 0 {
			b.Note, b.First = &notes[o], !shown[o]
			shown[o] = true
		}
		out = append(out, b)
	}
	return out
}

// split cuts text into lines, dropping the empty one after a final newline
// and a carriage return before each newline.
func split(text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

// numbered numbers lines from 1 with their marks.
func numbered(texts, marks []string) []line {
	out := make([]line, len(texts))
	for i, t := range texts {
		out[i] = line{N: i + 1, Text: t, Mark: marks[i]}
	}
	return out
}
