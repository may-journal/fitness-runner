package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/may-journal/fitness-runner/go/internal/bundling"
	"github.com/may-journal/fitness-runner/go/internal/report"
)

// runBundle handles `fitness bundle`: it builds a Go module's check programs
// into one bundle archive per platform, each with the index of its checks.
func runBundle(args []string) int {
	flags := flag.NewFlagSet("fitness bundle", flag.ContinueOnError)
	o := bundling.Options{Log: os.Stderr}
	flags.StringVar(&o.Version, "version", "", "the bundle's release version, such as v1.2.3")
	flags.StringVar(&o.Module, "module", ".", "the folder of the Go module that holds the checks")
	flags.StringVar(&o.Checks, "checks", bundling.DefaultChecks, "the glob, relative to the module, of the check program folders")
	flags.StringVar(&o.Out, "out", "dist", "the folder the archives and their SHA-256 files go to")
	flags.Func("platform", "a GOOS-GOARCH pair to build, repeatable; unset builds darwin and linux on amd64 and arm64", func(p string) error {
		o.Platforms = append(o.Platforms, p)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "fitness bundle: takes flags only, not %q\n", flags.Arg(0))
		return 2
	}
	if _, err := bundling.Build(context.Background(), o); err != nil {
		report.Error("fitness bundle", err)
		return 1
	}
	return 0
}
