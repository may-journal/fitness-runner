// Command fitness-check-go-count passes, counting the Go files it reaches
// and noting the arguments it was given. It prints text of its own first.
// It runs a tool that prints BUNDLE_TEST_LOG, as a test runner would.
// Given --stdin alone, it notes whether stdin holds a body, as a body check
// reads one.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	bundled "example.com/bundled"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

func main() {
	checkkit.Main(checkkit.Check{
		Describe: checkkit.Describe{Name: "go-count", Summary: "Passes, counting the Go files it reaches.", Files: `\.go$`, Stage: checkkit.StageTests},
		Run: func(_ string, args []string) (checkkit.Result, error) {
			bundled.NotePID()
			fmt.Println("go-count counted")
			checkkit.Exec(exec.Command("printf", "%s", os.Getenv("BUNDLE_TEST_LOG")))
			if len(args) == 1 && args[0] == "--stdin" {
				info, err := os.Stdin.Stat()
				return checkkit.Info(0, fmt.Sprintf("stdin piped: %t", err == nil && info.Mode()&os.ModeCharDevice == 0)), nil
			}
			if len(args) > 0 {
				return checkkit.Info(len(checkkit.ChangedFiles()), "args: "+strings.Join(args, " ")), nil
			}
			return checkkit.Pass(len(checkkit.ChangedFiles())), nil
		},
	})
}
