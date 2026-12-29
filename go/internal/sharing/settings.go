package sharing

import (
	"encoding/json"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/repocheck"
)

// configFile holds a folder check's own settings, which no other repo has.
const configFile = "config.json"

// everywhere are the root files any repo may have, so naming one ties a
// check to no repo.
var everywhere = []string{
	"README.md", "CHANGELOG.md", "LICENSE", "AGENTS.md", "CLAUDE.md", "Makefile", "go.mod",
	"package.json", "Package.swift", ".gitignore", ".gitattributes", ".fitnessrc.json",
}

// quotedRe is a string literal on one line, in any of the three quotes.
var quotedRe = regexp.MustCompile("\"([^\"\n]+)\"|'([^'\n]+)'|`([^`\n]+)`")

// Settings names what must become a setting before c suits another repo: each
// config.json key, then each tracked path its code names.
func Settings(c repocheck.Check, root string, tracked []string) []string {
	var found []string
	for _, key := range configKeys(filepath.Join(root, filepath.FromSlash(c.Folder), configFile)) {
		found = append(found, configFile+" key "+key)
	}
	for _, name := range fixedPaths(codeOf(c), tracked) {
		found = append(found, "path "+name)
	}
	return found
}

// configKeys are the top keys of the JSON file, sorted, or none without one.
func configKeys(file string) []string {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var keys map[string]json.RawMessage
	_ = json.Unmarshal(raw, &keys) // a file that is no object has no keys
	return slices.Sorted(maps.Keys(keys))
}

// fixedPaths are the tracked files and folders code names in a string,
// sorted, leaving out those any repo may have.
func fixedPaths(code string, tracked []string) []string {
	known := withFolders(tracked)
	found := map[string]bool{}
	for _, m := range quotedRe.FindAllStringSubmatch(code, -1) {
		name := path.Clean(strings.TrimPrefix(m[1]+m[2]+m[3], "./"))
		if known[name] && !anyRepo(name) {
			found[name] = true
		}
	}
	return slices.Sorted(maps.Keys(found))
}

// anyRepo reports whether a path is one any repo may have.
func anyRepo(name string) bool {
	return slices.Contains(everywhere, name) || name == ".github" || strings.HasPrefix(name, ".github/")
}

// withFolders is the set of files and every folder above one.
func withFolders(files []string) map[string]bool {
	known := map[string]bool{}
	for _, file := range files {
		for name := file; name != "." && !known[name]; name = path.Dir(name) {
			known[name] = true
		}
	}
	return known
}
