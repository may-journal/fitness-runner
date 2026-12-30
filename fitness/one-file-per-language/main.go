// Command one-file-per-language holds one rule: each language module is one lang.Module
// value in its own file.
//
// It reads each file in go/pkg/lang/langs beside the registry in langs.go,
// and fails one that declares no lang.Module value or more than one. To fix
// one, give each language its own file with its one module.
package main

import (
	"fmt"
	"path"
	"strings"

	"github.com/may-journal/fitness-runner/go/check"
)

// Rule is the check.
var Rule = check.Check{Files: `\.go$`, Run: run}

func main() { check.Main(Rule) }

func run(ctx *check.Context) (check.Result, error) {
	var found []check.Finding
	files := modules(ctx)
	if len(files) == 0 {
		found = append(found, check.Finding{Rule: "reads-modules", Message: "found no language module, so its scan is broken",
			Fix: "read them from where they live now"})
	}
	for _, f := range files {
		text, err := ctx.Read(f)
		if err != nil {
			return check.Result{}, err
		}
		if n := strings.Count(text, "= lang.Module{"); n != 1 {
			found = append(found, check.Finding{File: f, Rule: "one-module-per-file", Message: fmt.Sprintf("declares %d language modules", n),
				Fix: "give each language its own file with its one lang.Module value"})
		}
	}
	return check.Found(len(files), found...), nil
}

// modules lists the files beside the registry in go/pkg/lang/langs.
func modules(ctx *check.Context) []string {
	var out []string
	for _, f := range ctx.Files(".go") {
		if path.Dir(f) == "go/pkg/lang/langs" && path.Base(f) != "langs.go" && !strings.HasSuffix(f, "_test.go") {
			out = append(out, f)
		}
	}
	return out
}
