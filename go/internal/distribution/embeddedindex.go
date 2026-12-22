package distribution

import (
	"embed"
	"encoding/json"

	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// embedded holds the check release index a release build fetched into
// EmbeddedIndexFile. A source build holds only the placeholder beside it.
//
//go:embed embedded
var embedded embed.FS

// EmbeddedIndexFile is where a release build writes the index it embeds,
// relative to this package. Git ignores it, so the release tree stays clean.
const EmbeddedIndexFile = "embedded/index.json"

// EmbeddedIndex is the release index this release embeds, byte for byte as
// GitHub served it, or nil in a source build. It is nil too when
// FITNESS_CHECKS_REPO names another repo, whose index no release embeds.
func EmbeddedIndex() []byte {
	if conf.CustomChecksRepo() {
		return nil
	}
	data, err := embedded.ReadFile(EmbeddedIndexFile)
	if err != nil {
		return nil
	}
	return data
}

// embeddedIndex is the format 1 index this release embeds, and whether it
// embeds one.
func embeddedIndex() (checkIndex, bool) {
	var index checkIndex
	data := EmbeddedIndex()
	ok := data != nil && json.Unmarshal(data, &index) == nil && index.Format == 1
	return index, ok
}
