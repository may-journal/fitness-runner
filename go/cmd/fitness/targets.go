package main

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// targetChecks names the checks the working folder's repo runs that
// declare the target at virtual path doc.
func targetChecks(doc string) ([]string, error) {
	_, _, suite, err := blobConfig()
	if err != nil {
		return nil, err
	}
	checks, err := resolveList(reachable(suite))
	var names []string
	for _, c := range checks {
		if checkkit.Declares(c.desc, doc) {
			names = append(names, c.name)
		}
	}
	return names, err
}

// reachable keeps the names in suite that are installed.
func reachable(suite []string) []string {
	found, _ := installedChecks(suite)
	return found
}

// targetChecksIn is targetChecks for the repo at root, or for the org
// defaults when root is "". It returns to the folder it started in.
func targetChecksIn(root, doc string) ([]string, error) {
	if root == "" {
		defaults, err := os.MkdirTemp("", "fitness-org-defaults-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(defaults)
		root = defaults
	}
	back, err := into(root)
	if err != nil {
		return nil, err
	}
	defer back()
	return targetChecks(doc)
}

// bashCommand is the JSON a Bash command's checks read at
// checkkit.BashCommandPath.
type bashCommand struct {
	Command string `json:"command"`
	Cwd     string `json:"cwd"`
}

// commandPart judges a Bash command with the checks that declare its
// target, under its repo's config. It is false when none declares it, or
// when listing them fails, which a run of the suite reports instead.
func commandPart(in claudeHookInput) (postPart, bool) {
	if in.Tool != "Bash" || strings.TrimSpace(in.Input.Command) == "" {
		return postPart{}, false
	}
	root := postRoot(in.Cwd, "")
	names, err := targetChecksIn(root, checkkit.BashCommandPath)
	if err != nil || len(names) == 0 {
		return postPart{}, false
	}
	text, _ := json.Marshal(bashCommand{in.Input.Command, in.Cwd})
	return postPart{subject: "this Bash command", text: string(text), root: root, args: targetArgs(checkkit.BashCommandPath, names)}, true
}

// targetArgs is the `fitness --blob` command line that judges the target at
// virtual path doc with the checks names.
func targetArgs(doc string, names []string) []string {
	return []string{blobFlag, "-", asFlag + "=" + doc, "--checks=" + strings.Join(names, ",")}
}
