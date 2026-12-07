package walkfs

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"

	"github.com/may-journal/fitness-runner/go/pkg/gitx"
)

// generatedAttr is the .gitattributes attribute that marks a file as
// generated, the same mark GitHub's linguist reads.
const generatedAttr = "linguist-generated"

// WithoutGenerated drops the files root's .gitattributes marks
// linguist-generated, such as lock files, which checks like cspell cannot judge.
// Outside a git repo, or when git fails, it drops only files an earlier answer marked.
func WithoutGenerated(root string, files []string) []string {
	if len(files) == 0 {
		return files
	}
	generated := generatedSet(root, files)
	var kept []string
	for _, f := range files {
		if !generated[f] {
			kept = append(kept, f)
		}
	}
	return kept
}

// generatedMemo keeps each root's linguist-generated answers for the process,
// letting a check that walks often ask git about each file once.
var generatedMemo = struct {
	sync.Mutex
	roots map[string]map[string]bool
}{roots: map[string]map[string]bool{}}

// generatedSet reports which files carry linguist-generated, asking
// `git check-attr` only about files neither the runner nor this process
// has an answer for yet.
// When git fails, the answers already known still count.
func generatedSet(root string, files []string) map[string]bool {
	seedGenerated()
	key := filepath.Clean(root)
	var answers map[string]bool
	if ask := unasked(key, files); len(ask) > 0 {
		answers = askGenerated(root, ask)
	}
	return rememberAmong(key, answers, files)
}

// unasked lists the files root has no answer for yet.
func unasked(root string, files []string) []string {
	generatedMemo.Lock()
	defer generatedMemo.Unlock()
	known := generatedMemo.roots[root]
	var ask []string
	for _, f := range files {
		if _, seen := known[f]; !seen {
			ask = append(ask, f)
		}
	}
	return ask
}

// rememberAmong stores git's answers for root, if any, and returns the set
// of files that root's known answers mark generated, under one lock.
func rememberAmong(root string, answers map[string]bool, files []string) map[string]bool {
	generatedMemo.Lock()
	defer generatedMemo.Unlock()
	known := generatedMemo.roots[root]
	if known == nil {
		known = make(map[string]bool, len(answers))
		generatedMemo.roots[root] = known
	}
	for f, on := range answers {
		known[f] = on
	}
	set := make(map[string]bool)
	for _, f := range files {
		if known[f] {
			set[f] = true
		}
	}
	return set
}

// askGenerated runs `git check-attr` on files and returns an answer for
// each, or nil when git fails.
func askGenerated(root string, files []string) map[string]bool {
	out, err := gitx.Repo(root).CheckAttr(generatedAttr, files)
	if err != nil {
		return nil
	}
	set := parseCheckAttr([]byte(out))
	answers := make(map[string]bool, len(files))
	for _, f := range files {
		answers[f] = set[f]
	}
	return answers
}

// parseCheckAttr keeps the paths whose value in `git check-attr -z` output is
// "set" or "true", dropping empty fields so the triples stay aligned.
func parseCheckAttr(out []byte) map[string]bool {
	fields := splitNUL(out)
	set := make(map[string]bool)
	for i := 0; i+2 < len(fields); i += 3 {
		if isOn(fields[i+2]) {
			set[fields[i]] = true
		}
	}
	return set
}

// isOn reports whether a check-attr value turns the attribute on.
func isOn(value string) bool {
	return value == "set" || value == "true"
}

// GeneratedFilesEnv names the variable handing every check the file
// ShareGenerated wrote, so a run asks git about generated files once.
const GeneratedFilesEnv = "FITNESS_GENERATED_FILES"

// ShareGenerated asks git once which of files, all in s, are generated, and writes the answers for checks to read.
// It returns the file's env entry and remover, or none without a list or answers.
func ShareGenerated(root string, s Shared, files []string) (env []string, remove func()) {
	none := func() {}
	if s.Env == nil {
		return nil, none
	}
	key := filepath.Clean(root)
	generated := generatedSet(key, files)
	if len(unasked(key, files)) > 0 {
		return nil, none
	}
	var b bytes.Buffer
	b.Write(encodeTracked([]string{key, s.Index, s.Stamp}, nil))
	for _, f := range files {
		b.WriteString(answerMark(generated[f]) + f)
		b.WriteByte(0)
	}
	file, err := WriteShared("fitness-generated-*", b.Bytes())
	if err != nil {
		return nil, none
	}
	return []string{GeneratedFilesEnv + "=" + file}, func() { _ = os.Remove(file) }
}

// answerMark starts each shared path: 1 for a generated file, 0 otherwise.
func answerMark(generated bool) string {
	if generated {
		return "1"
	}
	return "0"
}

// sharedGenerated loads, once per process, the runner's answers into the
// memo of the root they name, when its index is unchanged.
var sharedGenerated sync.Once

// seedGenerated reads the runner's shared answers, if any, into the memo.
func seedGenerated() {
	sharedGenerated.Do(func() {
		path := os.Getenv(GeneratedFilesEnv)
		if path == "" {
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return
		}
		root, answers, ok := parseGenerated(data)
		if ok {
			rememberAmong(root, answers, nil)
		}
	})
}

// parseGenerated decodes a shared answers file, accepting it only when its
// index stamp is still current.
func parseGenerated(data []byte) (root string, answers map[string]bool, ok bool) {
	entries := bytes.SplitN(data, []byte{0}, 4)
	if len(entries) < 4 {
		return "", nil, false
	}
	if stamp, ok := indexStamp(string(entries[1])); !ok || stamp != string(entries[2]) {
		return "", nil, false
	}
	answers = map[string]bool{}
	for _, entry := range splitNUL(entries[3]) {
		answers[entry[1:]] = entry[0] == '1'
	}
	return string(entries[0]), answers, true
}
