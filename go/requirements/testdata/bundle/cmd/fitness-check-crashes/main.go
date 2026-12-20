// Command fitness-check-crashes leaves its process at once when BUNDLE_CRASH
// is set, and passes otherwise.
package main

import (
	"os"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

func main() {
	checkkit.Main(checkkit.Check{
		Describe: checkkit.Describe{Name: "crashes", Summary: "Leaves its process when BUNDLE_CRASH is set.", Files: `\.txt$`},
		Run: func(string, []string) (checkkit.Result, error) {
			if os.Getenv("BUNDLE_CRASH") != "" {
				os.Exit(7)
			}
			return checkkit.Pass(1), nil
		},
	})
}
