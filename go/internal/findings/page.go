package findings

import (
	_ "embed"
	"fmt"
	"html/template"
	"io"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

//go:embed style.html.tmpl
var styleSource string

//go:embed page.html.tmpl
var pageSource string

//go:embed summary.html.tmpl
var summarySource string

var (
	pageTemplate    = styled("page", pageSource)
	summaryTemplate = styled("summary", summarySource)
)

// styled parses source with the styles both pages share.
func styled(name, source string) *template.Template {
	return template.Must(template.Must(template.New(name).Parse(styleSource)).Parse(source))
}

// Write renders check's findings over sources, one per flagged file, as one
// HTML page. It holds no scripts, fonts or requests, so it opens straight
// from a downloaded artifact.
func Write(w io.Writer, check string, found []checkkit.Finding, sources []Source) error {
	return pageTemplate.Execute(w, build(check, found, sources))
}

// WriteWords renders check's findings as a list in words, each led by its
// place, for a page with no file to draw.
func WriteWords(w io.Writer, check string, found []checkkit.Finding) error {
	words := make([]checkkit.Finding, len(found))
	for i, f := range found {
		words[i] = checkkit.Finding{Rule: f.Rule, Message: place(f) + f.Message, Fix: f.Fix}
	}
	return Write(w, check, words, nil)
}

// place is the file and line a finding names, as its message's opening.
func place(f checkkit.Finding) string {
	switch {
	case f.File == "":
		return ""
	case f.Line > 0:
		return fmt.Sprintf("%s:%d: ", f.File, f.Line)
	}
	return f.File + ": "
}

// Result is how one check of a run ended.
type Result struct {
	Name string
	// Ended is passed, failed, timed out, not run or skipped.
	Ended string
	Ms    int64
}

// Summary is the page of a run that has no finding to draw.
type Summary struct {
	Title string
	// Text says how the run ended.
	Text string
	// RunURL is the run's own page, linked when the job failed.
	RunURL string
	Checks []Result
}

// WriteSummary renders s as one HTML page, in the styles of a findings page.
func WriteSummary(w io.Writer, s Summary) error {
	return summaryTemplate.Execute(w, s)
}
