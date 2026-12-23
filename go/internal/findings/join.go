package findings

import (
	"errors"
	"html"
	"strings"
)

// Page is one check's page, as Write drew it.
type Page struct {
	Check string
	HTML  []byte
}

// Join puts every check's page on one page titled title, in order, behind
// links to each. The pages share the first one's styles.
func Join(title string, pages []Page) ([]byte, error) {
	if len(pages) == 0 {
		return nil, errors.New("no findings page to join")
	}
	var links, sections strings.Builder
	for _, p := range pages {
		section, err := p.section()
		if err != nil {
			return nil, err
		}
		name := html.EscapeString(p.Check)
		links.WriteString(`<li><a href="#` + name + `">` + name + "</a></li>\n")
		sections.WriteString(section)
	}
	head, _, _ := strings.Cut(string(pages[0].HTML), "<main>")
	head = strings.Replace(head, "<title>"+html.EscapeString(pages[0].Check)+" findings</title>", "<title>"+html.EscapeString(title)+"</title>", 1)
	return []byte(head + "<main>\n<nav aria-label=\"Failed checks\"><ul>\n" + links.String() + "</ul></nav>\n" + sections.String() + "</main>\n</body>\n</html>\n"), nil
}

// section is the page's content under its check's name. The template escapes
// every quote and angle bracket a file holds, so only its own tags match.
func (p Page) section() (string, error) {
	_, rest, opened := strings.Cut(string(p.HTML), "<main>")
	content, _, closed := strings.Cut(rest, "</main>")
	if !opened || !closed {
		return "", notDrawn(p.Check)
	}
	name := html.EscapeString(p.Check)
	content = strings.ReplaceAll(content, ` id="finding-`, ` id="`+name+`-finding-`)
	return `<section id="` + name + `">` + content + "</section>\n", nil
}

// notDrawn is the error for a page Write did not draw.
func notDrawn(check string) error {
	return errors.New("the findings page of " + check + " is not one fitness view drew")
}
