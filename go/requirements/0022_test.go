package requirements

import (
	"fmt"
	"testing"
)

// acSections is a doc whose template lists two sections, and acPlain one
// whose template lists none.
const (
	acSections = "# Journey\n\n## Legend\n\nWhat each node means.\n\n## Journey\n\nThe steps.\n"
	acPlain    = "# Components\n\nWhat the diagram shows.\n"
)

func Test0022_1(t *testing.T) {
	cases{
		{"a doc with a section, a deeper heading and a repeated section past its template's", func(t *testing.T) {
			t.Parallel()
			out, code := againstTemplate(t, acSections, acSections+"\n## Box diagram\n\n### Details\n\n## Legend\n")
			sees(t, out, code, 1, "doc.md:11: section `## Box diagram` is not in the template", "doc.md:13: section `### Details` is not in the template",
				"doc.md:15: section `## Legend` is not in the template", "move what it says to the place that owns it, or cut it")
		}},
		{"a doc whose template lists no section, with one, and one written indented, underlined or in HTML", func(t *testing.T) {
			t.Parallel()
			out, code := againstTemplate(t, acPlain, acPlain+"\n## Speed gate\n\n  ## Indented\n\nUnderlined\n---\n\n<h2>Tagged</h2>\n")
			sees(t, out, code, 1, "doc.md:5: section `## Speed gate`", "doc.md:7: section `## Indented`", "doc.md:9: section `Underlined`", "doc.md:12: section `<h2>Tagged</h2>`")
		}},
		{"a doc whose sections are out of order, and one without a section", func(t *testing.T) {
			t.Parallel()
			for _, doc := range []string{"# Journey\n\n## Journey\n\nSteps.\n\n## Legend\n\nNodes.\n", "# Journey\n\n## Legend\n\nNodes.\n"} {
				out, code := againstTemplate(t, acSections, doc)
				sees(t, out, code, 1, "sections must open with `## Legend`, `## Journey` as the template does")
			}
		}},
		{"docs with exactly their template's sections, one with front matter, a table and a heading in a code fence", func(t *testing.T) {
			t.Parallel()
			fenced := "---\nname: components\n---\n\n" + acPlain + "\n| A | B |\n| --- | --- |\n| 1 | 2 |\n\n```md\n## Sample\n```\n"
			for doc, template := range map[string]string{acSections: acSections, acPlain: acPlain, fenced: acPlain} {
				out, code := againstTemplate(t, template, doc)
				sees(t, out, code, 0)
			}
		}},
	}.run(t)
}

// againstTemplate runs a check of the repo's own that reads doc.md against
// template with the shared template reader, as doc-template does.
func againstTemplate(t *testing.T, template, doc string) (string, int) {
	t.Helper()
	body := fmt.Sprintf("\traw, err := os.ReadFile(ctx.Root + \"/doc.md\")\n\tif err != nil {\n\t\treturn check.Result{}, err\n\t}\n"+
		"\tvar errs []string\n\tfor _, f := range mdtemplate.ShapeFromTemplate(\"the template\", %q).Validate(string(raw)) {\n"+
		"\t\terrs = append(errs, fmt.Sprintf(\"doc.md:%%d: %%s\", f.Line, f.Text))\n\t}\n"+
		"\tif len(errs) > 0 {\n\t\treturn check.Fail(1, errs...), nil\n\t}\n\treturn check.Pass(1), nil\n", template)
	files := with(builtCheck(t, "doc-sections", "", body, "fmt", "os", "github.com/may-journal/fitness-runner/go/pkg/mdtemplate"), map[string]string{"doc.md": doc})
	return fitness(t, example(t, "happyRepo", files), nil, "check", "doc-sections")
}
