package mdtemplate

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/mdx"
)

// headingForms match each way a heading can be written besides a # line at
// the margin, so none slips a section past its template.
var headingForms = struct{ indented, html, underline, plain *regexp.Regexp }{
	indented:  regexp.MustCompile(`^ {1,3}(#{1,6}\s+.*?)\s*$`),
	html:      regexp.MustCompile(`(?i)^\s*(<h[1-6][\s>].*?)\s*$`),
	underline: regexp.MustCompile(`^ {0,3}(?:=+|-+)\s*$`),
	plain:     regexp.MustCompile(`^ {0,3}[^\s#>|<` + "`" + `*+-]`),
}

// templateSections fails each heading of body the template lacks or body
// repeats, then a body whose sections differ from the template's in order.
func (s Shape) templateSections(body string) []Finding {
	left := slices.Clone(s.sections)
	var out []Finding
	for _, h := range sectionHeadings(body) {
		if i := slices.Index(left, h.Text); h.Level == 2 && i >= 0 {
			left = slices.Delete(left, i, i+1)
			continue
		}
		out = append(out, Finding{h.Line, fmt.Sprintf("section %s is not in %s; move what it says to the place that owns it, or cut it", quoteHeading(h), s.path)})
	}
	if have := h2s(body); !slices.Equal(ownSections(have, s.sections), s.sections) {
		out = append(out, Finding{0, fmt.Sprintf("sections must open with %s as %s does", quoteSections(s.sections), s.path)})
	}
	return out
}

// ownSections keeps the headings that are among the template's sections.
func ownSections(have, sections []string) []string {
	return slices.DeleteFunc(slices.Clone(have), func(name string) bool { return !slices.Contains(sections, name) })
}

// quoteHeading is h as its author wrote it.
func quoteHeading(h mdx.Heading) string {
	if h.Level == 0 {
		return "`" + h.Text + "`"
	}
	return "`" + strings.Repeat("#", h.Level) + " " + h.Text + "`"
}

// sectionHeadings lists every heading after the doc's title, in any form.
// One written another way than with # at the margin has level 0.
func sectionHeadings(body string) []mdx.Heading {
	heads := mdx.Headings(body)
	if i := slices.IndexFunc(heads, func(h mdx.Heading) bool { return h.Level == 1 }); i >= 0 {
		heads = slices.Delete(heads, i, i+1)
	}
	lines := mdx.NonFencedLines(body)
	for i := frontMatterLines(body); i < len(lines); i++ {
		if text := oddHeading(lines, i); text != "" {
			heads = append(heads, mdx.Heading{Text: text, Line: lines[i].Num})
		}
	}
	return heads
}

// oddHeading is the text of a heading at line i that is indented, underlined
// or HTML, or "".
func oddHeading(lines []mdx.TextLine, i int) string {
	line := lines[i].Text
	for _, form := range []*regexp.Regexp{headingForms.indented, headingForms.html} {
		if m := form.FindStringSubmatch(line); m != nil {
			return m[1]
		}
	}
	if i+1 < len(lines) && underlined(line, lines[i+1].Text) {
		return strings.TrimSpace(line)
	}
	return ""
}

// underlined reports a line of prose that the next line makes a heading.
func underlined(line, next string) bool {
	return headingForms.plain.MatchString(line) && headingForms.underline.MatchString(next)
}

// frontMatterLines is how many lines body's front matter takes.
func frontMatterLines(body string) int {
	rest := mdx.StripFrontMatter(body)
	return strings.Count(body, "\n") - strings.Count(rest, "\n")
}
