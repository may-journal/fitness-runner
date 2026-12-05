package comments

// cspell:ignore sdkmanrc

import (
	"context"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/par"
	"github.com/may-journal/fitness-runner/go/pkg/walkfs"
)

// Kind says where a comment block sits.
type Kind string

const (
	// Doc is a block on lines of its own, such as one above a declaration.
	Doc Kind = "doc"
	// Inline is a comment after code on its line.
	Inline Kind = "inline"
)

// Block is one comment block, its 1-based first and last lines, and its text without markers.
type Block struct {
	Path string
	Line int
	End  int
	Lang string
	Kind Kind
	Text string
	// InBody marks a comment in a function body or after code, as JudgeEach places it.
	InBody bool
	// Next is the trimmed code line after an own-line comment, as JudgeEach places it.
	Next string
	// Body measures the outermost function body holding the block, as JudgeEach places it, and is zero outside one.
	Body Body
}

// Body is a function body's brace lines, its comment blocks and their words, and its code tokens.
type Body struct {
	From, To, Blocks, Words, Tokens int
	// Lead marks the first block a run judges in the body, which speaks for the whole body.
	Lead bool `json:"-"`
}

// note is one comment as written, markers included, before adjacent notes join
// into blocks; Code marks a comment a toolchain reads.
type note struct {
	line, end, col int
	text           string
	inline, code   bool
}

// langs maps a file extension to its language name.
var langs = map[string]string{
	".go": "go", ".swift": "swift",
	".ts": "typescript", ".tsx": "typescript", ".mts": "typescript", ".cts": "typescript",
	".js": "javascript", ".jsx": "javascript", ".mjs": "javascript", ".cjs": "javascript",
	".java": "java", ".kt": "kotlin", ".kts": "kotlin", ".rs": "rust",
	".sh": "shell", ".bash": "shell", ".zsh": "shell", ".yml": "yaml", ".yaml": "yaml",
	".gradle": "groovy", ".groovy": "groovy", ".xml": "xml",
	".java-version": "config", ".sdkmanrc": "config", ".tool-versions": "config",
	".nvmrc": "config", ".node-version": "config", ".npmrc": "ini",
}

// Extensions lists, in order, the file extensions whose comments the package
// reads, such as .go. A prose check names the comments it judges with them.
func Extensions() []string {
	return slices.Sorted(maps.Keys(langs))
}

// FilesPattern is a check's Files pattern for the files whose comments the
// package reads by extension. A shell script it knows by its shebang alone
// has no extension, so no pattern finds it.
func FilesPattern() string {
	exts := Extensions()
	for i, ext := range exts {
		exts[i] = regexp.QuoteMeta(strings.TrimPrefix(ext, "."))
	}
	return `\.(` + strings.Join(exts, "|") + `)$`
}

// lexers holds the lexer settings of each C-style language.
var lexers = map[string]Lexer{
	"typescript": {Templates: true},
	"javascript": {Templates: true},
	"java":       {},
	"groovy":     {TripleSingle: true},
	"kotlin":     {Nested: true},
	"rust":       {Nested: true, Lifetimes: true, RawStrings: true},
}

// readers reads each language's comments.
var readers = map[string]func(src []byte) []note{
	"go":         goNotes,
	"swift":      swiftNotes,
	"shell":      shellNotes,
	"yaml":       yamlNotes,
	"typescript": cReader(lexers["typescript"]),
	"javascript": cReader(lexers["javascript"]),
	"java":       cReader(lexers["java"]),
	"groovy":     cReader(lexers["groovy"]),
	"kotlin":     cReader(lexers["kotlin"]),
	"rust":       cReader(lexers["rust"]),
	"xml":        xmlNotes,
	"config":     lineNotes("#"),
	"ini":        lineNotes("#", ";"),
}

// shebang names a shell interpreter on a file's first line, which makes a
// file with no extension a shell script.
var shebang = regexp.MustCompile(`^#!.*\b(sh|bash|zsh)\b`)

// Lang names the language of the file at rel holding src, or "" when no
// reader covers it.
func Lang(rel string, src []byte) string {
	ext := path.Ext(rel)
	if ext == "" && shebang.Match(src) {
		return "shell"
	}
	return langs[ext]
}

// Files returns the comment view of covered paths under root in path order,
// skipping generated files. It reads the runner's shared views where they match.
func Files(root string, paths []string) ([]Block, error) {
	return files(root, paths, false)
}

// files is Files read side by side, placing each file's blocks from the
// same read when place is set. The first read error stops the reads.
func files(root string, paths []string, place bool) ([]Block, error) {
	kept := walkfs.WithoutGenerated(root, slices.DeleteFunc(slices.Clone(paths), uncovered))
	read, err := par.MapErr(context.Background(), len(kept), 0, func(_ context.Context, i int) ([]Block, error) {
		return readBlocks(root, kept[i], place)
	})
	return slices.Concat(read...), err
}

// readBlocks returns the comment blocks of the file at rel from the
// runner's views, else from one read of the file.
func readBlocks(root, rel string, place bool) ([]Block, error) {
	if shared, ok := sharedBlocks(root, rel); ok {
		return shared, nil
	}
	src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, err
	}
	read, _ := readSource(rel, src)
	blocks := read.blocks()
	if place {
		read.place(blocks, nil)
	}
	return blocks, nil
}

// covered reports a path whose extension a reader covers, or one with
// none, which a shebang may make a shell script.
func covered(rel string) bool {
	ext := path.Ext(rel)
	return ext == "" || langs[ext] != ""
}

// uncovered reports a path no reader covers.
func uncovered(rel string) bool {
	return !covered(rel)
}

// Source returns the comment blocks of one file. It skips tool directives
// and a license header.
func Source(rel string, src []byte) []Block {
	read, _ := readSource(rel, src)
	return read.blocks()
}

// source is one file read once. Its blocks, its code view and its function
// bodies come from the same notes and the same parse.
type source struct {
	rel, lang string
	src       []byte
	notes     []note
	// parsed is the parse of a Go file, or nil for any other language and
	// for Go that does not parse.
	parsed *goFile
}

// readSource reads the comments of the file at rel holding src, or reports
// false when no reader covers it.
func readSource(rel string, src []byte) (source, bool) {
	s := source{rel: rel, lang: Lang(rel, src), src: src}
	if s.lang == "go" {
		s.notes, s.parsed = readGo(src)
		return s, true
	}
	read, ok := readers[s.lang]
	if ok {
		s.notes = read(src)
	}
	return s, ok
}

// blocks returns the file's comment blocks as Source describes them, or nil
// for a file no reader covers.
func (s source) blocks() []Block {
	blocks := withoutLicense(join(s.notes))
	for i := range blocks {
		blocks[i].Path, blocks[i].Lang = s.rel, s.lang
	}
	return blocks
}

// lines splits src into lines without their endings.
func lines(src []byte) []string {
	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	return strings.Split(text, "\n")
}

// at is the note for the comment from byte from to to of line n.
func at(n int, line string, from, to int) note {
	return note{line: n, end: n, col: from, text: line[from:to], inline: codeBefore(line, from)}
}

// codeBefore reports code before byte at on its line.
func codeBefore(line string, at int) bool {
	return strings.TrimSpace(line[:at]) != ""
}

// cReader reads C-style source through a lexer with lex's settings.
func cReader(lex Lexer) func(src []byte) []note {
	return func(src []byte) []note { return cNotes(lines(src), lex) }
}

// cNotes reads the comments of C-style lines through lex.
func cNotes(src []string, lex Lexer) []note {
	r := &cRead{}
	for i, line := range src {
		for _, sp := range lex.Line(line) {
			r.span(i+1, line, sp)
		}
	}
	if r.open != nil {
		r.notes = append(r.notes, *r.open)
	}
	return r.notes
}

// cRead collects notes span by span, holding a block comment open over
// lines.
type cRead struct {
	notes []note
	open  *note
}

func (r *cRead) span(n int, line string, sp Span) {
	switch sp.Part {
	case LineComment:
		r.notes = append(r.notes, at(n, line, sp.From, sp.To))
	case BlockComment:
		r.block(n, line, sp)
	}
}

func (r *cRead) block(n int, line string, sp Span) {
	if r.open == nil {
		first := at(n, line, sp.From, sp.To)
		r.open = &first
	} else {
		r.open.text += "\n" + line[sp.From:sp.To]
		r.open.end = n
	}
	if !sp.Open {
		r.notes, r.open = append(r.notes, *r.open), nil
	}
}

// offsets turns byte offsets of src into notes, through the offset each
// line starts at.
type offsets struct {
	src    string
	starts []int
}

func newOffsets(src string) offsets {
	return offsets{src: src, starts: lineStarts(src)}
}

// lineStarts lists the byte offset each line of src starts at.
func lineStarts[T string | []byte](src T) []int {
	count := 1
	for i := range len(src) {
		if src[i] == '\n' {
			count++
		}
	}
	starts := make([]int, 1, count)
	for i := range len(src) {
		if src[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// note is the note for the comment from byte start to end.
func (o offsets) note(start, end int) note {
	line := sort.SearchInts(o.starts, start+1)
	lineStart := o.starts[line-1]
	text := o.src[start:end]
	return note{line: line, end: line + strings.Count(text, "\n"), col: start - lineStart, text: text, inline: codeBefore(o.src[lineStart:], start-lineStart)}
}

// swiftNotes reads the comments of Swift source through WalkSwift.
func swiftNotes(src []byte) []note {
	offs := newOffsets(string(src))
	var notes []note
	WalkSwift(offs.src, SwiftVisitor{
		Comment: func(start, end int) { notes = append(notes, offs.note(start, end)) },
		String:  func(int, int, string) {},
	})
	return notes
}

// join drops directives and joins line comments on adjacent lines of
// their own into one block. A block comment or an inline comment stands
// alone.
func join(notes []note) []Block {
	var blocks []Block
	var prev note
	// rows are the lines of the block being joined, written to its Text
	// once it ends, so a long block is copied once.
	var rows []string
	end := func() {
		if len(rows) > 1 {
			blocks[len(blocks)-1].Text = strings.Join(rows, "\n")
		}
		rows = rows[:0]
	}
	for _, n := range notes {
		if directive(n.text) {
			continue
		}
		text := strip(n.text)
		if continues(prev, n) {
			blocks[len(blocks)-1].End = n.end
		} else {
			end()
			blocks = append(blocks, Block{Line: n.line, End: n.end, Kind: kind(n), Text: text})
		}
		rows = append(rows, text)
		prev = n
	}
	end()
	return blocks
}

// continues reports a note that carries on the block prev ended on the
// line before.
func continues(prev, n note) bool {
	return n.line == prev.end+1 && ownLine(prev) && ownLine(n)
}

// ownLine reports a // or # comment on a line of its own.
func ownLine(n note) bool {
	return !n.inline && (strings.HasPrefix(n.text, "//") || strings.HasPrefix(n.text, "#"))
}

func kind(n note) Kind {
	if n.inline {
		return Inline
	}
	return Doc
}

// goDirective matches a Go directive such as //go:build, //line, //export or
// //extern, or the line that marks a generated file, which tools read.
var goDirective = regexp.MustCompile(`^//([a-z0-9]+:[a-z0-9]|line |export |extern | Code generated .* DO NOT EDIT\.$)`)

// toolDirectives open a comment that speaks to a tool, not a reader.
// Each is matched in the case and form the tool reads, so prose that
// only starts with a tool name stays.
var toolDirectives = []string{
	"swiftlint:", "eslint-disable", "eslint-enable", "prettier-ignore", "jscpd:", "duplicate-code:",
	"@ts-", "+build", "yaml-language-server:",
}

// spellDirective matches cspell in any case, as cSpell is its usual spelling.
var spellDirective = regexp.MustCompile(`^(?i:cspell|spell-checker):`)

// shellDirective matches ShellCheck's lower-case `shellcheck key=` form.
var shellDirective = regexp.MustCompile(`^shellcheck\s+(disable|enable|source|source-path|shell|external-sources)=`)

// directive reports a comment that is a tool directive or a shebang.
func directive(text string) bool {
	if goDirective.MatchString(text) || strings.HasPrefix(text, "#!") {
		return true
	}
	first, _, _ := strings.Cut(strip(text), "\n")
	words := strings.TrimSpace(first)
	return spellDirective.MatchString(words) || shellDirective.MatchString(words) || toolPrefix(words)
}

// toolPrefix reports a first line that opens with one of toolDirectives.
func toolPrefix(words string) bool {
	for _, d := range toolDirectives {
		if strings.HasPrefix(words, d) {
			return true
		}
	}
	return false
}

// licenseWords mark a file's leading block as a license header.
var licenseWords = regexp.MustCompile(`(?i)\b(copyright|spdx-license-identifier|licensed under)\b`)

// withoutLicense drops a license header: a file's first block, on lines
// of its own, naming a copyright or license.
func withoutLicense(blocks []Block) []Block {
	if len(blocks) > 0 && blocks[0].Kind == Doc && licenseWords.MatchString(blocks[0].Text) {
		return blocks[1:]
	}
	return blocks
}

// strip removes a comment's markers: // or # with one space after it, the
// extra / or ! of a doc comment, and a block's /* */ and leading stars.
func strip(text string) string {
	if body, ok := strings.CutPrefix(text, "/*"); ok {
		return stripBlock(strings.TrimSuffix(body, "*/"))
	}
	if body, ok := strings.CutPrefix(text, "<!--"); ok {
		return stripBlock(strings.TrimSuffix(body, "-->"))
	}
	body, ok := strings.CutPrefix(text, "//")
	if ok {
		body = strings.TrimLeft(body, "/!")
	} else {
		body = strings.TrimPrefix(strings.TrimPrefix(text, ";"), "#")
	}
	return strings.TrimRight(strings.TrimPrefix(body, " "), " \t\r")
}

// stripBlock trims each line of a block comment's body, drops its leading
// stars, and drops blank first and last lines.
func stripBlock(body string) string {
	rows := strings.Split(strings.TrimLeft(body, "*!"), "\n")
	for i, row := range rows {
		rows[i] = strings.TrimSpace(row)
		if i > 0 {
			rows[i] = strings.TrimSpace(strings.TrimPrefix(rows[i], "*"))
		}
	}
	return strings.Trim(strings.Join(rows, "\n"), "\n")
}
