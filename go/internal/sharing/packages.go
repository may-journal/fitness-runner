package sharing

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// packagesKey is the setting that lists the folders with their own docs.
const packagesKey = "packages"

// docsFolder holds a package's requirement docs.
const docsFolder = "docs/requirements/"

// hasDocs reports whether any package of a repo with these files states
// requirements.
func hasDocs(tracked []string) bool {
	return slices.ContainsFunc(tracked, func(file string) bool {
		return strings.HasSuffix(file, ".md") && strings.Contains("/"+file, "/"+docsFolder)
	})
}

// addPackage lists folder in the packages of root's config, and reports
// whether it had to. The rest of the config stays as it was written.
func addPackage(root, folder string) (bool, error) {
	file := filepath.Join(root, conf.FileName)
	raw, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		raw, err = []byte("{}\n"), nil
	}
	if err != nil {
		return false, err
	}
	config, err := listing(raw, folder)
	if err != nil {
		return false, fmt.Errorf("%s: %w", conf.FileName, err)
	}
	if bytes.Equal(config, raw) {
		return false, nil
	}
	return true, os.WriteFile(file, config, 0o644)
}

// listing is a config with folder in its packages, or as it was when one of
// them covers the folder.
func listing(raw []byte, folder string) ([]byte, error) {
	members, err := membersOf(raw)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(members, func(m member) bool { return m.key == packagesKey })
	if i < 0 {
		return withKey(raw, members, folder), nil
	}
	var globs []string
	if err := json.Unmarshal(raw[members[i].start:members[i].end], &globs); err != nil {
		return nil, err
	}
	if slices.ContainsFunc(globs, func(glob string) bool { return covers(glob, folder) }) {
		return raw, nil
	}
	return withItem(raw, members[i], globs, folder), nil
}

// covers reports whether a packages glob matches folder.
func covers(glob, folder string) bool {
	ok, err := path.Match(path.Clean(glob), folder)
	return err == nil && ok
}

// member is one top key of a config, with where its value starts and ends.
type member struct {
	key        string
	start, end int
}

// membersOf finds the top keys of a config, in order.
func membersOf(raw []byte) ([]member, error) {
	var config map[string]json.RawMessage
	if err := json.Unmarshal(raw, &config); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	_, err := dec.Token()
	var found []member
	for dec.More() {
		key, bad := dec.Token()
		start, end, worse := valueAt(dec)
		err = errors.Join(err, bad, worse)
		found = append(found, member{fmt.Sprint(key), start, end})
	}
	return found, err
}

// valueAt reads the next value, and says where it starts and ends.
func valueAt(dec *json.Decoder) (start, end int, err error) {
	var value json.RawMessage
	err = dec.Decode(&value)
	end = int(dec.InputOffset())
	return end - len(value), end, err
}

// withKey adds a packages key that lists folder, after the last key that
// sorts before it.
func withKey(raw []byte, members []member, folder string) []byte {
	text := fmt.Sprintf("\n  %q: [\n    %q\n  ]", packagesKey, folder)
	at := bytes.IndexByte(raw, '{') + 1
	switch i := lastBefore(members); {
	case i >= 0:
		at, text = members[i].end, ","+text
	case len(members) > 0:
		text += ","
	default:
		text += "\n"
	}
	return slices.Concat(raw[:at], []byte(text), raw[at:])
}

// lastBefore is the index of the last key that sorts before packages, or -1.
func lastBefore(members []member) int {
	for i, m := range slices.Backward(members) {
		if m.key < packagesKey {
			return i
		}
	}
	return -1
}

// withItem adds folder to the packages value, before the first item that sorts
// after it. The new item is written as its neighbor is, on its own line or not.
func withItem(raw []byte, list member, globs []string, folder string) []byte {
	item, value := fmt.Sprintf("%q", folder), raw[list.start:list.end]
	if len(globs) == 0 {
		return slices.Concat(raw[:list.start], []byte("["+item+"]"), raw[list.end:])
	}
	items, gap := itemsOf(value)
	i := slices.IndexFunc(globs, func(glob string) bool { return glob > folder })
	if i < 0 {
		at := list.start + items[len(items)-1].end
		return slices.Concat(raw[:at], []byte(","+gap+item), raw[at:])
	}
	at := list.start + items[i].start
	return slices.Concat(raw[:at], []byte(item+","+gap), raw[at:])
}

// itemsOf finds each item of a JSON list, and the space before an item.
func itemsOf(value []byte) (items []member, gap string) {
	dec := json.NewDecoder(bytes.NewReader(value))
	_, _ = dec.Token() // the caller read the list already
	for dec.More() {
		start, end, _ := valueAt(dec)
		items = append(items, member{start: start, end: end})
	}
	gap = string(value[1:items[0].start])
	if gap == "" {
		gap = " "
	}
	return items, gap
}
