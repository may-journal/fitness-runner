package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/comments"
)

// usageEntry is one documented form of the command line, read from its
// comment by `go generate` into usage.go.
type usageEntry struct {
	// synopses are the forms, after `fitness`.
	synopses []string
	// summary says what the form does.
	summary string
}

// printUsage writes the command summary, generated from the comments on
// the forms that run checks and on each subcommands table entry.
func printUsage() int {
	fmt.Println("fitness: run the configured checks.")
	writeForms(os.Stdout)
	fmt.Println("\nNew here, or an AI? Run `fitness llms`: one page that explains the whole CLI.")
	return 0
}

// writeForms writes every documented form of the command line.
func writeForms(w io.Writer) {
	fmt.Fprintln(w, "\nRun checks:")
	writeEntries(w, runnerUsage)
	fmt.Fprintln(w, "\nCommands:")
	writeEntries(w, commandUsage)
}

// writeEntries writes each entry's forms, then its summary indented below.
func writeEntries(w io.Writer, entries []usageEntry) {
	for _, e := range entries {
		for _, s := range e.synopses {
			fmt.Fprintln(w, "  "+strings.TrimSpace("fitness "+s))
		}
		fmt.Fprintln(w, "      "+e.summary)
	}
}

// runLLMs handles `fitness llms`: the page that teaches an AI the whole CLI,
// the same one each release attaches as llms.txt. It prints the package comment
// up to its first heading, then the forms, checks and topics.
func runLLMs(args []string) int {
	if len(args) > 0 {
		fmt.Fprintln(os.Stderr, "fitness llms: takes no arguments")
		return 2
	}
	fmt.Println("# fitness\n\n" + comments.Unnamed("Command fitness", comments.Opening(ownSource("main.go"))))
	writeForms(os.Stdout)
	fmt.Printf("\nChecks:\n  %s  %s\n", localBranch, firstSentence(localBranchDoc()))
	fmt.Println("  Every other check: https://github.com/may-journal/fitness-checks/tree/main/cmd")
	fmt.Println("\nTopics, as `fitness docs <topic>`:")
	listTopics(os.Stdout)
	return 0
}
