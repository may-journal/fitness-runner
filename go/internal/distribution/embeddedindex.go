package distribution

import (
	"embed"
	"encoding/json"
)

// embedded holds the check release index a release build fetched into
// EmbeddedIndexFile. A source build holds only the placeholder beside it.
//
//go:embed embedded
var embedded embed.FS

// EmbeddedIndexFile is where a release build writes the index it embeds,
// relative to this package. Git ignores it, so the release tree stays clean.
const EmbeddedIndexFile = "embedded/index.json"

// embeddedIndex is the format 1 index this release embeds, and whether it
// embeds one.
func embeddedIndex() (checkIndex, bool) {
	var index checkIndex
	data, err := embedded.ReadFile(EmbeddedIndexFile)
	ok := err == nil && json.Unmarshal(data, &index) == nil && index.Format == 1
	return index, ok
}
