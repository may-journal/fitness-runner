package findings

import (
	_ "embed"
	"html/template"
	"io"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

//go:embed page.html.tmpl
var pageSource string

var pageTemplate = template.Must(template.New("page").Parse(pageSource))

// Write renders check's findings over sources, one per flagged file, as one
// HTML page. It holds no scripts, fonts or requests, so it opens straight
// from a downloaded artifact.
func Write(w io.Writer, check string, found []checkkit.Finding, sources []Source) error {
	return pageTemplate.Execute(w, build(check, found, sources))
}
