package metadata

import (
	_ "embed"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// kindTitleFile is the part of .fitnessrc.json that ties issue titles to
// kind labels.
type kindTitleFile struct {
	// IssueKinds maps each issue title prefix, such as "[Plan]", to the kind
	// label an issue with that prefix carries. Unset, each kind issue-check
	// knows maps its own name in brackets to itself.
	IssueKinds map[string]string `json:"issueKinds"`
}

// kindTitleSource is this file, whose doc comments describe the key.
//
//go:embed titles.go
var kindTitleSource []byte

// kindTitleSection is the issueKinds key, registered so the schema lists it.
var kindTitleSection = conf.Register[kindTitleFile](kindTitleFile{}, kindTitleSource)

// kindTitles reads root's title prefixes by label, defaulting to "[Kind]"
// for each kind in kinds.
func kindTitles(root string, kinds map[string]issueKind) (map[string]string, error) {
	file, err := kindTitleSection.Load(root)
	if file != nil && file.IssueKinds != nil {
		return file.IssueKinds, err
	}
	prefixes := map[string]string{}
	for label := range kinds {
		prefixes["["+label+"]"] = label
	}
	return prefixes, err
}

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
