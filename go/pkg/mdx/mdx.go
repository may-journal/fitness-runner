// cspell:ignore mkdn mdwn

// Package mdx holds the markdown parsing primitives the markdown and mermaid
// checks share, mirroring the TypeScript helpers they were ported from.
package mdx

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// Exts are the file endings GitHub renders as Markdown, so a check about
// Markdown reads every document and not only `.md`.
var Exts = []string{".md", ".markdown", ".mdown", ".mkdn", ".mkd", ".mdwn"}

// WithMDX is Exts plus MDX, for checks that judge a document's links,
// diagrams or front matter. MDX also holds imports, JSX and JSX comments,
// so prose and file name checks read only Exts.
var WithMDX = append(append([]string{}, Exts...), ".mdx")

// IsMarkdown reports whether rel has one of Exts.
func IsMarkdown(rel string) bool {
	return HasExt(rel, Exts)
}

// HasExt reports whether rel ends in one of exts, matched by case as the
// file walkers match them.
func HasExt(rel string, exts []string) bool {
	ext := path.Ext(rel)
	for _, e := range exts {
		if ext == e {
			return true
		}
	}
	return false
}

// quoteMarkers matches the blockquote markers that open a line: each `>`
// with the spaces around it.
var quoteMarkers = regexp.MustCompile(`^[ \t]*(>[ \t]?)+`)

// Unquote returns content with each line's leading blockquote markers turned
// to spaces, byte for byte. A quoted fence or table then parses as the reader
// sees it, and every offset still points into the original text.
func Unquote(content string) string {
	lines, _ := UnquoteLines(content)
	return strings.Join(lines, "\n")
}

// UnquoteLines is Unquote split into lines, with whether each was quoted, so
// a parser can end a quoted block with its quote.
func UnquoteLines(content string) (lines []string, quoted []bool) {
	lines = strings.Split(content, "\n")
	quoted = make([]bool, len(lines))
	var state quoteState
	for i, line := range lines {
		lines[i], quoted[i] = state.next(line)
	}
	return lines, quoted
}

// quoteState tracks the open fence while Unquote walks a document, and
// whether a quote opened it. A line inside an unquoted fence is code.
type quoteState struct {
	fence  string
	quoted bool
}

// next returns line unquoted, unless it sits inside a fence opened outside
// a quote, and whether it was quoted.
func (s *quoteState) next(line string) (string, bool) {
	if s.fence != "" && !s.quoted {
		s.fence = closeFence(s.fence, line)
		return line, false
	}
	loc := quoteMarkers.FindStringIndex(line)
	if loc != nil {
		line = strings.ReplaceAll(line[:loc[1]], ">", " ") + line[loc[1]:]
	}
	s.track(line, loc != nil)
	return line, loc != nil
}

// track closes the open fence when line ends it, or opens the one line
// begins. Only a quote opened a fence still open here, and as in CommonMark
// that fence ends with its quote.
func (s *quoteState) track(line string, quoted bool) {
	if !quoted {
		s.fence = ""
	}
	if s.fence != "" {
		s.fence = closeFence(s.fence, line)
	} else if m := fenceOpen.FindStringSubmatch(line); m != nil {
		s.fence, s.quoted = m[1], quoted
	}
}

// closeFence returns "" when line closes the fence opened by marker, else
// marker.
func closeFence(marker, line string) string {
	if strings.HasPrefix(strings.TrimLeft(line, " \t"), marker) {
		return ""
	}
	return marker
}

// FrontMatter returns the YAML front matter body (the lines between the
// leading "---" fence pair) and whether the document has one. The opening
// fence must be the very first line.
func FrontMatter(content string) (string, bool) {
	lines := strings.Split(content, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], "\r") != "---" {
		return "", false
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], "\r") == "---" {
			return strings.Join(lines[1:i], "\n"), true
		}
	}
	return "", false
}

// Fence is one fenced code block.
type Fence struct {
	// Info is the trimmed info string after the opening marker (e.g. "mermaid").
	Info string
	// Line is the 1-based line number of the opening fence.
	Line int
	// Body is the block content, fences excluded.
	Body string
}

var fenceOpen = regexp.MustCompile("^\\s*(`{3,}|~{3,})\\s*(.*)$")

// Fences returns every fenced code block in document order, an unterminated
// one running to the end of the document.
func Fences(content string) []Fence {
	lines := strings.Split(content, "\n")
	var out []Fence
	for i := 0; i < len(lines); i++ {
		m := fenceOpen.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		marker := m[1]
		var body []string
		j := i + 1
		for ; j < len(lines); j++ {
			if strings.HasPrefix(strings.TrimLeft(lines[j], " \t"), marker) {
				break
			}
			body = append(body, lines[j])
		}
		out = append(out, Fence{
			Info: strings.TrimSpace(m[2]),
			Line: i + 1,
			Body: strings.Join(body, "\n"),
		})
		i = j
	}
	return out
}

// SplitTableRow splits a GFM table row into trimmed cells, dropping one
// leading and one trailing pipe.
func SplitTableRow(line string) []string {
	inner := strings.TrimSpace(line)
	inner = strings.TrimPrefix(inner, "|")
	inner = strings.TrimSuffix(inner, "|")
	cells := strings.Split(inner, "|")
	for i, c := range cells {
		cells[i] = strings.TrimSpace(c)
	}
	return cells
}

var tableSeparator = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$`)

// IsTableSeparator reports whether the line is a GFM table separator row.
func IsTableSeparator(line string) bool {
	return tableSeparator.MatchString(line)
}

// IsTableHeader reports whether header and separator open a GFM table: a
// row holding a pipe, then a separator row with as many cells.
func IsTableHeader(header, separator string) bool {
	return strings.Contains(header, "|") && !IsTableSeparator(header) && IsTableSeparator(separator) &&
		len(SplitTableRow(header)) == len(SplitTableRow(separator))
}

// Heading is one ATX markdown heading found outside fenced code.
type Heading struct {
	// Level is the number of leading '#' (1-6).
	Level int
	// Text is the trimmed heading text after the marker.
	Text string
	// Line is the 1-based line number of the heading.
	Line int
}

var atxHeading = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)

// Headings returns every ATX heading in document order, skipping fenced
// code, so a "## foo" sample is not counted.
func Headings(content string) []Heading {
	return HeadingsIn(blankFenced(content))
}

// HeadingsIn is Headings over lines that BlankFenced returned, for a caller
// that already split the document.
func HeadingsIn(lines []string) []Heading {
	var out []Heading
	for i, line := range lines {
		if hm := atxHeading.FindStringSubmatch(strings.TrimRight(line, "\r")); hm != nil {
			out = append(out, Heading{
				Level: len(hm[1]),
				Text:  strings.TrimSpace(hm[2]),
				Line:  i + 1,
			})
		}
	}
	return out
}

// TextLine is a source line paired with its 1-based line number.
type TextLine struct {
	Num  int
	Text string
}

// NonFencedLines returns one TextLine per line, emptying fenced lines so scans
// skip them while line numbers stay accurate.
func NonFencedLines(content string) []TextLine {
	blanked := blankFenced(content)
	out := make([]TextLine, len(blanked))
	for i, line := range blanked {
		out[i] = TextLine{Num: i + 1, Text: strings.TrimRight(line, "\r")}
	}
	return out
}

// StripCode returns content with fenced blocks blanked and inline code spans
// replaced by a space, so issue-reference scans see only prose.
func StripCode(content string) string {
	return codeSpanRe.ReplaceAllString(strings.Join(blankFenced(content), "\n"), " ")
}

// StripComments returns content with each HTML comment replaced by a space,
// since GitHub renders none of it.
func StripComments(content string) string {
	return htmlCommentRe.ReplaceAllString(content, " ")
}

// hiddenOpener matches what opens text GitHub never renders as Markdown: a
// fenced block, an HTML comment or a code span.
var hiddenOpener = regexp.MustCompile("(?m)^[ \\t>]*(?:(?:[-*+]|\\d+[.)])[ \\t]+)?(?:(`{3,})[^`\\n]*|(~{3,})[^\\n]*)$|(<!--)|(`+)")

// Shown returns content with its code and HTML comments replaced by spaces. It
// reads them in one pass, so an opener inside another hides nothing.
func Shown(content string) string {
	var shown strings.Builder
	for {
		m := hiddenOpener.FindStringSubmatchIndex(content)
		if m == nil {
			return shown.String() + content
		}
		end := hiddenEnd(content, m)
		shown.WriteString(content[:m[0]])
		if end < 0 {
			end = m[1]
			shown.WriteString(content[m[0]:end])
		}
		shown.WriteString(" ")
		content = content[end:]
	}
}

// hiddenEnd is where the text that match m of hiddenOpener opens ends, or -1
// when nothing closes it. An open fence runs to the end.
func hiddenEnd(content string, m []int) int {
	rest := content[m[1]:]
	closer := regexp.MustCompile(`-->`)
	switch {
	case m[2] >= 0:
		closer = regexp.MustCompile(`(?m)^[ \t>]*` + content[m[2]:m[3]] + "`*[ \\t]*$|\\z")
	case m[4] >= 0:
		closer = regexp.MustCompile(`(?m)^[ \t>]*` + content[m[4]:m[5]] + `~*[ \t]*$|\z`)
	case m[8] >= 0:
		return spanEnd(content, m[8], m[9])
	}
	if at := closer.FindStringIndex(rest); at != nil {
		return m[1] + at[1]
	}
	return -1
}

// spanEnd is where the code span that content[start:end] opens closes, or -1.
// The next run of as many backticks closes it.
func spanEnd(content string, start, end int) int {
	for _, run := range backticks.FindAllStringIndex(content[end:], -1) {
		if run[1]-run[0] == end-start {
			return end + run[1]
		}
	}
	return -1
}

// backticks matches one run of backticks.
var backticks = regexp.MustCompile("`+")

// blankFenced is BlankFenced over content's lines.
func blankFenced(content string) []string {
	return blankFencedLines(strings.Split(content, "\n"))
}

// BlankFenced returns a copy of lines with every line inside a fenced code
// block replaced by "", so line indices hold.
func BlankFenced(lines []string) []string {
	return blankFencedLines(slices.Clone(lines))
}

// blankFencedLines blanks fenced lines in place. Fence detection mirrors
// Fences: a block closes at the first line whose trimmed start begins with the
// same marker.
func blankFencedLines(lines []string) []string {
	inFence := false
	marker := ""
	for i, line := range lines {
		if inFence {
			if strings.HasPrefix(strings.TrimLeft(line, " \t"), marker) {
				inFence = false
			}
			lines[i] = ""
			continue
		}
		if m := fenceOpen.FindStringSubmatch(line); m != nil {
			inFence, marker = true, m[1]
			lines[i] = ""
		}
	}
	return lines
}

// Prose extraction: Prose and WordCount share one frozen masking spec between
// the text-readability and prose-budget checks.

var (
	htmlCommentRe   = regexp.MustCompile(`(?s)<!--.*?-->`)
	listItemRe      = regexp.MustCompile(`^(?:[-*+]|\d+\.)\s+(.*)$`)
	checkboxRe      = regexp.MustCompile(`^\[[xX ]\]\s*`)
	codeSpanRe      = regexp.MustCompile("`[^`]+`")
	linkRe          = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	urlRe           = regexp.MustCompile(`https?://\S+`)
	versionRe       = regexp.MustCompile(`\bv?\d+(?:\.\d+)+\b`)
	terminalRe      = regexp.MustCompile(`[.!?:;]$`)
	sentenceSplitRe = regexp.MustCompile(`[.!?]+(?:\s+|$)`)
)

// abbrevPairs neutralize common mid-sentence periods before splitting.
var abbrevPairs = [][2]string{
	{"e.g.", "eg"}, {"E.g.", "eg"}, {"i.e.", "ie"}, {"I.e.", "ie"},
	{"etc.", "etc"}, {"vs.", "vs"}, {"cf.", "cf"},
}

// Sentences splits text into its sentences after abbreviation protection,
// dropping parts with no alphanumeric content. Feed it Prose output (or one
// masked paragraph); a text with no boundary yields one sentence.
func Sentences(text string) []string {
	text = protectAbbrev(text)
	var out []string
	for _, part := range sentenceSplitRe.Split(text, -1) {
		if strings.IndexFunc(part, IsAlnum) >= 0 {
			out = append(out, strings.TrimSpace(part))
		}
	}
	return out
}

// protectAbbrev rewrites known abbreviations so their periods stop looking
// like sentence boundaries.
func protectAbbrev(text string) string {
	for _, p := range abbrevPairs {
		text = strings.ReplaceAll(text, p[0], p[1])
	}
	return text
}

// Prose extracts the prose from raw markdown under the frozen masking spec,
// ending each block as a sentence.
func Prose(content string) string {
	content = StripComments(content)
	e := &proseExtractor{}
	for _, ln := range strings.Split(StripFrontMatter(content), "\n") {
		e.line(ln)
	}
	e.flush()
	return MaskInline(strings.Join(e.units, " "))
}

// StripFrontMatter returns content with a leading --- front matter block
// removed, if present.
func StripFrontMatter(content string) string {
	lines := strings.Split(content, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return content
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return strings.Join(lines[i+1:], "\n")
		}
	}
	return content
}

// WordCount returns the number of prose words in text: whitespace-separated
// tokens carrying at least one alphanumeric character. Pair it with Prose to
// count the words in a markdown document.
func WordCount(text string) int {
	n := 0
	for _, tok := range strings.Fields(text) {
		if AlnumLen(tok) > 0 {
			n++
		}
	}
	return n
}

// AlnumLen counts the ASCII alphanumeric characters in one token.
func AlnumLen(tok string) int {
	n := 0
	for _, r := range tok {
		if IsAlnum(r) {
			n++
		}
	}
	return n
}

// IsAlnum reports whether r is an ASCII letter or digit.
func IsAlnum(r rune) bool {
	lower := r | 0x20
	return (lower >= 'a' && lower <= 'z') || (r >= '0' && r <= '9')
}

// MaskInline applies the inline masks to a paragraph or list item before the
// words in it are counted.
func MaskInline(s string) string {
	s = codeSpanRe.ReplaceAllString(s, "code")
	s = linkRe.ReplaceAllString(s, "$1")
	s = urlRe.ReplaceAllString(s, " ")
	s = versionRe.ReplaceAllString(s, " ")
	return s
}

// proseExtractor folds markdown lines into prose units; each finished unit
// gets terminal punctuation so block ends read as sentence boundaries.
type proseExtractor struct {
	units   []string
	buf     []string
	inFence bool
}

// line consumes one raw markdown line.
func (e *proseExtractor) line(ln string) {
	t := strings.TrimSpace(ln)
	if strings.HasPrefix(t, "```") {
		e.inFence = !e.inFence
		e.flush()
		return
	}
	if e.inFence || isProseBreak(t, ln) {
		e.flush()
		return
	}
	if DashOnly(t) {
		return
	}
	e.consume(t)
}

// DashOnly reports whether a trimmed line is one or more dashes and nothing
// else, such as a Measurement's `-` or a `---` rule. It holds no prose, so
// prose readers skip it without ending the paragraph around it.
func DashOnly(t string) bool {
	return t != "" && strings.Trim(t, "-") == ""
}

// ListItem returns a list item's text without marker or checkbox, so ticking
// a box adds no word; ok is false for other lines.
func ListItem(line string) (text string, ok bool) {
	m := listItemRe.FindStringSubmatch(line)
	if m == nil {
		return "", false
	}
	return checkboxRe.ReplaceAllString(m[1], ""), true
}

// isProseBreak reports whether the line ends the current prose unit without
// contributing text: blank lines, table rows, and headings.
func isProseBreak(trimmed, orig string) bool {
	return trimmed == "" || strings.HasPrefix(trimmed, "|") || strings.HasPrefix(orig, "#")
}

// consume adds one content line to the current unit; a new list item first
// closes the previous unit, and blockquote/checkbox markers are stripped.
func (e *proseExtractor) consume(t string) {
	if item, ok := ListItem(t); ok {
		e.flush()
		e.buf = append(e.buf, strings.TrimPrefix(item, "> "))
		return
	}
	e.buf = append(e.buf, checkboxRe.ReplaceAllString(strings.TrimPrefix(t, "> "), ""))
}

// flush closes the current unit, adding terminal punctuation when missing.
func (e *proseExtractor) flush() {
	joined := strings.TrimSpace(strings.Join(e.buf, " "))
	e.buf = nil
	if joined == "" {
		return
	}
	if !terminalRe.MatchString(joined) {
		joined += "."
	}
	e.units = append(e.units, joined)
}
