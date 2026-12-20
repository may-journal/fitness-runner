// Command fitness-check-todo-free fails each Markdown file at the repo root
// that holds a TODO.
package main

import (
	"os"
	"path/filepath"
	"strings"

	bundled "example.com/bundled"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

func main() {
	checkkit.Main(checkkit.Check{
		Describe: checkkit.Describe{Name: "todo-free", Summary: "Fails each Markdown file that holds a TODO.", Files: `\.md$`},
		Run:      run,
	})
}

// run judges each Markdown file at root.
func run(root string, _ []string) (checkkit.Result, error) {
	bundled.NotePID()
	files, err := filepath.Glob(filepath.Join(root, "*.md"))
	var found []checkkit.Finding
	for _, f := range files {
		data, _ := os.ReadFile(f)
		if strings.Contains(string(data), "TODO") {
			found = append(found, checkkit.Finding{File: filepath.Base(f), Rule: "todo", Message: "holds a TODO"})
		}
	}
	return checkkit.Found(len(files), func(f checkkit.Finding) string { return f.File + ": " + f.Message }, found...), err
}
