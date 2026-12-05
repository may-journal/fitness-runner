package comments

import (
	"bytes"
	"iter"
	"regexp"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/gitx"
	"github.com/may-journal/fitness-runner/go/pkg/mdx"
)

// Uncommented is src without its comments, each line trimmed and blank lines
// dropped, so versions differing only in comments read the same. Directives,
// shebangs and toolchain comments stay, and it reports false when nothing
// covers rel.
func Uncommented(rel string, src []byte) (string, bool) {
	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	if mdx.IsMarkdown(rel) {
		return trimLines(WithoutHTMLComments(text)), true
	}
	read, ok := readers[Lang(rel, []byte(text))]
	if !ok {
		return "", false
	}
	return trimLines(without(text, read([]byte(text)), cut)), true
}

// CodeView blanks each comment in src, the file at rel, to spaces, keeping
// lines, columns and what a tool reads. A file no reader covers is its own.
func CodeView(rel string, src []byte) []byte {
	if mdx.IsMarkdown(rel) {
		text := strings.ReplaceAll(string(src), "\r\n", "\n")
		return withReturns(src, withoutHTML(text, blankHTML))
	}
	if !bytes.Contains(src, returned) {
		read, ok := readSource(rel, src)
		if !ok {
			return src
		}
		return blanked(src, read.notes)
	}
	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	read, ok := readSource(rel, []byte(text))
	if !ok {
		return src
	}
	return withReturns(src, without(text, read.notes, blank))
}

// returned is the line ending whose carriage return a code view is read
// without and gets back.
var returned = []byte("\r\n")

// codeView is the file's code view as CodeView builds it, from the notes
// already read unless the file's line endings carry returns.
func (s source) codeView() []byte {
	if bytes.Contains(s.src, returned) {
		return CodeView(s.rel, s.src)
	}
	return blanked(s.src, s.notes)
}

// blanked is a copy of src with each comment turned to spaces in place. It
// reads the same as the text without builds with blank.
func blanked(src []byte, notes []note) []byte {
	view := bytes.Clone(src)
	for from, to := range filled(lineStarts(src), notes) {
		for i, c := range view[from:to] {
			if c != '\n' {
				view[from+i] = ' '
			}
		}
	}
	return view
}

// withReturns puts back the carriage returns view lost when src's line
// endings were read as plain newlines.
func withReturns(src []byte, view string) []byte {
	if len(view) == len(src) {
		return []byte(view)
	}
	rows := strings.Split(string(src), "\n")
	out := strings.Split(view, "\n")
	for i, row := range rows[:len(rows)-1] {
		if strings.HasSuffix(row, "\r") {
			out[i] += "\r"
		}
	}
	return []byte(strings.Join(out, "\n"))
}

// cut drops a comment from a view.
func cut(string) string { return "" }

// blank turns a comment into spaces, keeping its line breaks.
func blank(text string) string {
	b := []byte(text)
	for i, c := range b {
		if c != '\n' {
			b[i] = ' '
		}
	}
	return string(b)
}

// without is text with fill applied to each note, except directives and
// notes a toolchain reads.
func without(text string, notes []note, fill func(string) string) string {
	var code strings.Builder
	code.Grow(len(text))
	last := 0
	for from, to := range filled(lineStarts(text), notes) {
		code.WriteString(text[last:from])
		code.WriteString(fill(text[from:to]))
		last = to
	}
	code.WriteString(text[last:])
	return code.String()
}

// filled yields the byte range of each note a view fills, given where each
// line starts. It skips a note that stays and one that starts inside the
// note before it.
func filled(starts []int, notes []note) iter.Seq2[int, int] {
	return func(yield func(from, to int) bool) {
		last := 0
		for _, n := range notes {
			start := starts[n.line-1] + n.col
			if stays(n) || start < last {
				continue
			}
			last = start + len(n.text)
			if !yield(start, last) {
				return
			}
		}
	}
}

// stays reports a note every view keeps: a directive, or a comment a
// toolchain reads.
func stays(n note) bool {
	return n.code || directive(n.text)
}

// trimLines trims each line of text and drops the blank ones.
func trimLines(text string) string {
	var kept []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// mdFence opens or closes a fenced code block in Markdown.
var mdFence = regexp.MustCompile("^\\s*(```|~~~)")

// mdComment matches an inline code span, kept whole, or an HTML comment.
var mdComment = regexp.MustCompile("(?s)`+[^`]*`+|<!--.*?-->")

// WithoutHTMLComments is Markdown without the HTML comments a reader never
// sees. A comment shown in a fenced block or a code span stays.
func WithoutHTMLComments(md string) string {
	return withoutHTML(md, cut)
}

// withoutHTML is md with fill applied to each HTML comment a reader never
// sees.
func withoutHTML(md string, fill func(string) string) string {
	var out strings.Builder
	out.Grow(len(md))
	for i, part := range fenceSplit(md) {
		if i%2 == 0 {
			part = mdComment.ReplaceAllStringFunc(part, func(m string) string {
				if !strings.HasPrefix(m, "<!--") {
					return m
				}
				return fill(m)
			})
		}
		out.WriteString(part)
	}
	return out.String()
}

// blankHTML blanks an HTML comment in a code view, except a tool directive
// such as a duplicate-code marker.
func blankHTML(m string) string {
	if directive(htmlBody(m)) {
		return m
	}
	return blank(m)
}

// htmlBody is an HTML comment's text without its markers, read as a #
// comment so directive reads it as any other.
func htmlBody(m string) string {
	return "# " + strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(m, "<!--"), "-->"))
}

// fenceSplit splits md into runs that take turns, prose first, then a
// fenced block with its fence lines.
func fenceSplit(md string) []string {
	var parts []string
	start, at := 0, 0
	fenced := false
	for line := range strings.SplitAfterSeq(md, "\n") {
		end := at + len(line)
		if mdFence.MatchString(line) {
			cut := at
			if fenced {
				cut = end
			}
			parts = append(parts, md[start:cut])
			start, fenced = cut, !fenced
		}
		at = end
	}
	return append(parts, md[start:])
}

// Edit is one changed file: From is its path at base, before any rename,
// and File its path in the scope being judged.
type Edit struct {
	From, File string
}

// CommentOnly lists the edits whose code is the same at base as in the
// scope being judged. One git call reads every version, and its failure is the error.
func CommentOnly(root, base string, edits []Edit) (map[Edit]bool, error) {
	same := map[Edit]bool{}
	if base == "" {
		return same, nil
	}
	var objects []string
	for _, e := range edits {
		objects = append(objects, base+":"+e.From, gitx.JudgedObject(e.File))
	}
	text, err := gitx.ShowAll(root, objects)
	for _, e := range edits {
		same[e] = sameCode(e, text, base)
	}
	return same, err
}

// sameCode reports whether text holds e's file at base and as judged, with
// the same code in both.
func sameCode(e Edit, text map[string]string, base string) bool {
	before, ok := text[base+":"+e.From]
	if !ok {
		return false
	}
	after, ok := text[gitx.JudgedObject(e.File)]
	if !ok {
		return false
	}
	was, ok := Uncommented(e.From, []byte(before))
	is, _ := Uncommented(e.File, []byte(after))
	return ok && was == is
}
