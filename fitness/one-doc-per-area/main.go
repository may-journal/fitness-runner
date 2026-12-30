// Command one-doc-per-area holds one rule: each requirement doc names one area, and
// no two docs name the same one.
//
// It reads the name of each doc in docs/requirements. It fails a doc whose
// area does not start with checks-, engine-, hooks- or github-, and two docs
// that name the same area. To fix one, extend the area's existing doc.
package main

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/check"
)

// doc matches a requirement doc's name and takes its area.
var doc = regexp.MustCompile(`^docs/requirements/\d{4}-(.+)\.md$`)

// kinds are the area prefixes this repo names its docs with.
var kinds = []string{"checks-", "engine-", "hooks-", "github-"}

// Rule is the check.
var Rule = check.Check{Files: `\.md$`, Run: run}

func main() { check.Main(Rule) }

func run(ctx *check.Context) (check.Result, error) {
	owners := map[string]string{}
	var found []check.Finding
	for _, f := range ctx.Files(".md") {
		m := doc.FindStringSubmatch(f)
		if m == nil {
			continue
		}
		found = append(found, area(f, m[1], owners)...)
	}
	if len(owners) == 0 {
		found = append(found, check.Finding{Rule: "reads-docs", Message: "found no requirement doc, so its scan is broken",
			Fix: "read them from where they live now"})
	}
	return check.Found(len(owners), found...), nil
}

// area judges one doc's area against its kind and the docs before it.
func area(f, name string, owners map[string]string) []check.Finding {
	var found []check.Finding
	if !slices.ContainsFunc(kinds, func(k string) bool { return strings.HasPrefix(name, k) }) {
		found = append(found, check.Finding{File: f, Rule: "area-kind", Message: "names no kind of area",
			Fix: "start its area with checks-, engine-, hooks- or github-"})
	}
	if prior, taken := owners[name]; taken {
		found = append(found, check.Finding{File: f, Rule: "one-doc-per-area", Message: "covers the area of " + path.Base(prior) + "",
			Fix: "fold the newer doc into the older one"})
	}
	owners[name] = f
	return found
}
