// Command fitness-check-go-count passes, counting the Go files it reaches
// and noting the arguments it was given. It prints text of its own first.
package main

import (
	"fmt"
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
			if len(args) > 0 {
				return checkkit.Info(len(checkkit.ChangedFiles()), "args: "+strings.Join(args, " ")), nil
			}
			return checkkit.Pass(len(checkkit.ChangedFiles())), nil
		},
	})
}
