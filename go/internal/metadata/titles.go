package metadata

import (
	_ "embed"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/conf"
	"github.com/may-journal/fitness-runner/go/pkg/mdtemplate"
)

// kindTitleFile is the part of .fitnessrc.json that ties issue titles to
// kind labels.
type kindTitleFile struct {
	// IssueKinds maps each issue title prefix, such as "[Plan]", to the kind
	// label an issue with that prefix carries. It adds to the built-in kinds
	// and template title prefixes; an empty label drops a prefix.
	IssueKinds map[string]string `json:"issueKinds"`
}

// kindTitleSource is this file, whose doc comments describe the key.
//
//go:embed titles.go
var kindTitleSource []byte

// kindTitleSection is the issueKinds key, registered so the schema lists it.
var kindTitleSection = conf.Register[kindTitleFile](kindTitleFile{}, kindTitleSource)

// kindTitles reads root's title prefixes by label: "[Kind]" for each
// built-in kind, each template title's bracketed prefix, then issueKinds
// over them. An issueKinds entry mapped to "" drops that prefix.
func kindTitles(root string) (map[string]string, error) {
	prefixes := map[string]string{}
	for label := range kindRules {
		prefixes["["+label+"]"] = label
	}
	for label, template := range mdtemplate.IssueTemplates(root) {
		if m := templateTitle.FindStringSubmatch(template); m != nil {
			prefixes[m[1]] = label
		}
	}
	file, err := kindTitleSection.Load(root)
	if file != nil {
		maps.Copy(prefixes, file.IssueKinds)
	}
	maps.DeleteFunc(prefixes, func(_, label string) bool { return label == "" })
	return prefixes, err
}

// templateTitle matches an issue template's front matter title that opens
// with a bracketed prefix, such as `title: "[Bug] Short name"`.
var templateTitle = regexp.MustCompile(`(?m)^title:\s*["']?(\[[^\]\s]+\])`)

// titleErrors names where t's title prefix and its kind labels disagree. It
// also returns the label the title's prefix names, or "".
func titleErrors(t target, prefixes map[string]string) ([]string, string) {
	sorted := slices.Sorted(maps.Keys(prefixes))
	titled := func(prefix string) bool { return strings.HasPrefix(t.Title, prefix+" ") }
	errs, named := unlabeledPrefix(t, sorted, prefixes, titled)
	for _, label := range t.Labels {
		errs = append(errs, missingPrefix(label, sorted, prefixes, titled)...)
	}
	return errs, named
}

// unlabeledPrefix names the label t's title prefix calls for, and a
// finding when t lacks that label.
func unlabeledPrefix(t target, sorted []string, prefixes map[string]string, titled func(string) bool) ([]string, string) {
	i := slices.IndexFunc(sorted, titled)
	if i < 0 {
		return nil, ""
	}
	prefix, label := sorted[i], prefixes[sorted[i]]
	if slices.Contains(t.Labels, label) {
		return nil, label
	}
	return []string{fmt.Sprintf("Issue-check judges issues by label, so this %s is never checked. "+
		"Add the %s label, or drop the %s prefix.", prefix, label, prefix)}, label
}

// missingPrefix is the finding for a kind label whose prefixes the title
// lacks, or none.
func missingPrefix(label string, sorted []string, prefixes map[string]string, titled func(string) bool) []string {
	own := slices.DeleteFunc(slices.Clone(sorted), func(p string) bool { return prefixes[p] != label })
	if len(own) == 0 || slices.ContainsFunc(own, titled) {
		return nil
	}
	return []string{fmt.Sprintf("Issue-check reads an issue's kind from its title too, so the %s label needs a title that starts with %s. "+
		"Rename it to `%s Short name`, or swap the label for the kind it is.", label, own[0], own[0])}
}
