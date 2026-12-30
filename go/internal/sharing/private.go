package sharing

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/repocheck"
)

// Private is what a private source repo must not show the public: its org,
// its name and its files.
type Private struct {
	// Repo is the source repo, as owner/name.
	Repo string
	// Files are its tracked files, but the ones being sent.
	Files []string
	// Public are repos anyone may read, as owner/name. Their owners' names and
	// the files in Known say nothing private.
	Public []string
	// Known are the files of the public checks repo.
	Known []string
}

// Leaks names each private word in files, given by path, as path:line: word.
func (p Private) Leaks(files map[string]string) []string {
	says := append(p.names(), p.files())
	var found []string
	for file, text := range files {
		for i, line := range strings.Split(file+"\n"+text, "\n") {
			for _, word := range leaksIn(p.clean(line), says) {
				found = append(found, fmt.Sprintf("%s:%d: %s", file, max(i, 1), word))
			}
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

// finder names the private words one line holds.
type finder func(line string) []string

// leaksIn is what every finder names in line.
func leaksIn(line string, says []finder) []string {
	var found []string
	for _, find := range says {
		found = append(found, find(line)...)
	}
	return found
}

// clean is line without the public repos' full names, whose owner may be the
// source repo's own.
func (p Private) clean(line string) string {
	for _, repo := range p.Public {
		line = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(repo)).ReplaceAllString(line, "")
	}
	return line
}

// orgRepo is the repo any org may have for its own settings, so its name says
// nothing private.
const orgRepo = ".github"

// names find the source repo's name, and its owner's unless a public repo
// has the same one.
func (p Private) names() []finder {
	owner, name, _ := strings.Cut(p.Repo, "/")
	var found []finder
	if name != orgRepo {
		found = append(found, named(name))
	}
	if !slices.ContainsFunc(p.Public, func(repo string) bool { return strings.EqualFold(path.Dir(repo), owner) }) {
		found = append(found, named(owner))
	}
	return found
}

// separatorRe parts the words of a repo or org name.
var separatorRe = regexp.MustCompile(`[-_.]+`)

// named finds a name in any case. One of several words is found joined,
// spaced or inside a longer word too, such as my-app in MyAppKit.
func named(name string) finder {
	words := slices.DeleteFunc(separatorRe.Split(name, -1), func(word string) bool { return word == "" })
	for i, word := range words {
		words[i] = regexp.QuoteMeta(word)
	}
	pattern := `(?i)` + strings.Join(words, `[-_. ]?`)
	if len(words) == 1 {
		pattern = `(?i)\b` + words[0] + `\b`
	}
	re := regexp.MustCompile(pattern)
	return func(line string) []string { return re.FindAllString(line, -1) }
}

// pathRe is a run of the letters a path may hold.
var pathRe = regexp.MustCompile(`[\w.+/-]+`)

// inEachCheck are the names a check's folder holds in any repo, so they say
// nothing private. A path to one still names its check.
var inEachCheck = []string{repocheck.Program, "main.go", "main_test.go"}

// files finds the source repo's file paths and file names, but those the
// checks repo or any check has too.
func (p Private) files() finder {
	private := map[string]bool{}
	for _, file := range p.Files {
		private[file], private[path.Base(file)] = true, true
	}
	for _, file := range slices.Concat(p.Known, everywhere, inEachCheck) {
		delete(private, file)
		delete(private, path.Base(file))
	}
	return func(line string) []string {
		var found []string
		for _, word := range pathRe.FindAllString(line, -1) {
			word = strings.Trim(word, "./")
			if private[word] || strings.Contains(word, "/") && private[path.Base(word)] {
				found = append(found, word)
			}
		}
		return found
	}
}
