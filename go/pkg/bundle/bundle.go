// Package bundle runs many checks from one program: a bundle. `fitness
// bundle` builds the program from a Go module's check programs, one per
// platform, beside an index of its checks. A repo names the bundle in
// .fitnessrc.json, and fitness runs every check it reaches in one process.
// The ADR at https://github.com/may-journal/fitness-runner/issues/1348
// decides why.
//
// `fitness bundle --version=v1.2.3` builds each cmd/fitness-check-<name> of
// a module that requires a fitness-runner/go release holding this package.
// Each check stays a package main program, so it still builds and runs alone.
//
// Each platform gets the Asset archive and its .sha256 file, as sha256sum
// prints it. The archive holds the Program and its IndexFile.
//
// The program answers three command lines:
//
//	fitness-bundle check <name> [args]  runs one check as its own program would
//	fitness-bundle run                  runs the checks a Request on stdin names
//	fitness-bundle list                 prints each check's name, one per line
//
// Started as `fitness-check-<name>`, it runs that check, so a bundle also
// stands in for each check's own program.
//
// A run prints one Reply line per check as each ends. A check that leaves the
// process, by os.Exit or a crash in its own goroutine, ends the run. Every
// check still running then gets no Reply. The runner starts each of those
// again alone, so the crash names its check.
//
// What a check prints during a run goes to stderr, so stdout holds only
// replies. Checks share one process's memory, so none may change state
// another reads, and two that register one flag name fail the build.
//
// A run downloads a bundle a repo names once, through the GitHub releases
// API with the run's token. It refuses one whose .sha256 file does not match.
// Each bundled check stands in for a pinned check of its name.
package bundle

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// Format is the version of the archive layout, the Index and the run
// protocol. A runner refuses a bundle whose Index declares another.
const Format = 1

// Program is the name of the bundle program inside each archive.
const Program = "fitness-bundle"

// IndexFile is the name of the Index inside each archive.
const IndexFile = "index.json"

// TagPrefix starts the release tag of every bundle, such as
// fitness-bundle-v1.2.3, and the name of each of its archives.
const TagPrefix = "fitness-bundle-"

// Asset is the archive name of a bundle version for a platform, such as
// fitness-bundle-v1.2.3-darwin-arm64.tar. Its SHA-256 file adds .sha256.
func Asset(version, platform string) string {
	return TagPrefix + version + "-" + platform + ".tar"
}

// Index lists every check a bundle holds, in name order.
type Index struct {
	// Format is the Format the bundle was built with.
	Format int `json:"format"`
	// Version is the bundle's release version, such as v1.2.3.
	Version string `json:"version"`
	// Checks holds each check's --describe line: its name, the patterns of
	// the files it reads, its stage and the rest of its metadata.
	Checks []checkkit.Describe `json:"checks"`
}

// Names lists the name of each check in the index, in its order.
func (x Index) Names() []string {
	names := make([]string, len(x.Checks))
	for i, d := range x.Checks {
		names[i] = d.Name
	}
	return names
}

// Request is what `fitness-bundle run` reads on stdin.
type Request struct {
	// Root is the repo the checks judge.
	Root string `json:"root"`
	// Checks are the checks to run, side by side.
	Checks []Job `json:"checks"`
}

// Job is one check a Request names, with its own arguments.
type Job struct {
	Name string   `json:"name"`
	Args []string `json:"args,omitempty"`
}

// Reply is the line `fitness-bundle run` prints once one check ends.
type Reply struct {
	Name string `json:"name"`
	// Exit is the code the check's own program would exit with.
	Exit int `json:"exit"`
	// Ms is the check's wall time in milliseconds.
	Ms int64 `json:"ms"`
	// Result is what the check's own program would print.
	Result checkkit.Result `json:"result"`
}

// Main is the entry point of a bundle program. checks maps each check's name
// to the main function of its own program.
func Main(checks map[string]func()) {
	os.Exit(dispatch(checks, os.Args, os.Stdin, os.Stdout, os.Stderr))
}

// usage names the command lines a bundle answers.
const usage = "use check <name> [args], run, or list"

// commands maps each command a bundle answers to its handler, which gets the
// arguments after it.
var commands = map[string]func(checks map[string]func(), args []string, stdin io.Reader, stdout, stderr io.Writer) int{
	"check": func(checks map[string]func(), args []string, _ io.Reader, _, stderr io.Writer) int {
		if len(args) == 0 {
			fmt.Fprintln(stderr, "fitness-bundle check: name a check")
			return 2
		}
		return runAlone(checks, args[0], args[1:], stderr)
	},
	"run": func(checks map[string]func(), _ []string, stdin io.Reader, stdout, stderr io.Writer) int {
		return runMany(checks, stdin, stdout, stderr)
	},
	"list": func(checks map[string]func(), _ []string, _ io.Reader, stdout, _ io.Writer) int {
		for _, name := range slices.Sorted(maps.Keys(checks)) {
			fmt.Fprintln(stdout, name)
		}
		return 0
	},
}

// dispatch routes a bundle's command line and returns its exit code.
func dispatch(checks map[string]func(), argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if name, ok := strings.CutPrefix(filepath.Base(argv[0]), checkkit.BinPrefix); ok {
		return runAlone(checks, name, argv[1:], stderr)
	}
	if len(argv) < 2 {
		fmt.Fprintln(stderr, "fitness-bundle: "+usage)
		return 2
	}
	command, ok := commands[argv[1]]
	if !ok {
		fmt.Fprintf(stderr, "fitness-bundle: unknown command %q; %s\n", argv[1], usage)
		return 2
	}
	return command(checks, argv[2:], stdin, stdout, stderr)
}

// runAlone runs check name as its own program, which exits the process.
func runAlone(checks map[string]func(), name string, args []string, stderr io.Writer) int {
	main, ok := checks[name]
	if !ok {
		fmt.Fprintf(stderr, "fitness-bundle: no check %s in this bundle; `fitness-bundle list` names them\n", name)
		return 2
	}
	os.Args = append([]string{checkkit.BinPrefix + name}, args...)
	main()
	return 0
}

// runMany runs the checks the Request on stdin names side by side, printing
// each Reply as it ends. What a check prints goes to stderr, so stdout holds
// only replies.
func runMany(checks map[string]func(), stdin io.Reader, stdout, stderr io.Writer) int {
	var req Request
	if err := json.NewDecoder(stdin).Decode(&req); err != nil {
		fmt.Fprintf(stderr, "fitness-bundle run: read the request: %v\n", err)
		return 2
	}
	keep := os.Stdout
	os.Stdout = os.Stderr
	defer func() { os.Stdout = keep }()
	// The request used stdin up. A check that reads a body from stdin must
	// find none there, as it finds none run alone.
	restore, err := emptyStdin()
	if err != nil {
		fmt.Fprintf(stderr, "fitness-bundle run: %v\n", err)
		return 2
	}
	defer restore()
	found, err := captureAll(checks, req.Checks)
	if err != nil {
		fmt.Fprintf(stderr, "fitness-bundle run: %v\n", err)
		return 2
	}
	out := bufio.NewWriter(stdout)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i, job := range req.Checks {
		wg.Go(func() {
			start := time.Now()
			result, exit := checkkit.RunCheck(found[i], req.Root, job.Args)
			line, _ := json.Marshal(Reply{Name: job.Name, Exit: exit, Ms: time.Since(start).Milliseconds(), Result: result})
			mu.Lock()
			defer mu.Unlock()
			_, _ = out.Write(append(line, '\n'))
			_ = out.Flush()
		})
	}
	wg.Wait()
	return 0
}

// emptyStdin points os.Stdin at the null device until restore is called.
func emptyStdin() (restore func(), err error) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		return nil, err
	}
	keep := os.Stdin
	os.Stdin = null
	return func() {
		os.Stdin = keep
		_ = null.Close()
	}, nil
}

// captureAll reads each job's Check from its program's main, one at a time,
// with the job's arguments in os.Args and fresh flags.
func captureAll(checks map[string]func(), jobs []Job) ([]checkkit.Check, error) {
	found := make([]checkkit.Check, len(jobs))
	for i, job := range jobs {
		main, ok := checks[job.Name]
		if !ok {
			return nil, fmt.Errorf("no check %s in this bundle", job.Name)
		}
		os.Args = append([]string{checkkit.BinPrefix + job.Name}, job.Args...)
		flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
		c, ok := checkkit.CheckOf(main)
		if !ok {
			return nil, fmt.Errorf("check %s never reached checkkit.Main", job.Name)
		}
		if c.Describe.Name == "" {
			c.Describe.Name = job.Name
		}
		found[i] = c
	}
	return found, nil
}
