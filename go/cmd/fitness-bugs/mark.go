package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// mark records a person's verdict on each pair stdin names. Its lines hold
// four tab-separated fields: the fix PR number, verified or dropped, a
// different causing commit or nothing, and a note.
func mark(o options) error {
	set, err := readSet(o.set)
	if err != nil {
		return err
	}
	lines, err := readLines(os.Stdin)
	if err != nil {
		return err
	}
	if err := set.apply(o.root, lines); err != nil {
		return err
	}
	if err := writeJSON(o.set, set); err != nil {
		return err
	}
	fmt.Printf("%s. Wrote %s\n", set.tally(), o.set)
	return nil
}

// readLines reads r's lines that hold any text.
func readLines(r io.Reader) ([]string, error) {
	var lines []string
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		if strings.TrimSpace(scanner.Text()) != "" {
			lines = append(lines, scanner.Text())
		}
	}
	return lines, scanner.Err()
}

// apply records each verdict line on the pair it names.
func (s *bugSet) apply(root string, lines []string) error {
	index := map[int]int{}
	for i, b := range s.Bugs {
		index[b.Fix] = i
	}
	for _, line := range lines {
		if err := s.verdict(root, index, line); err != nil {
			return err
		}
	}
	return nil
}

// verdict records one verdict line on its pair.
func (s *bugSet) verdict(root string, index map[int]int, line string) error {
	v, err := parseVerdict(line)
	if err != nil {
		return err
	}
	i, ok := index[v.fix]
	if !ok {
		return fmt.Errorf("no pair for fix %d", v.fix)
	}
	b := &s.Bugs[i]
	b.Status, b.Note = v.status, v.note
	if err := b.setCause(root, v.cause); err != nil {
		return err
	}
	return b.causeKnown()
}

// causeKnown fails a verified pair that names no causing commit, which
// score could not check out.
func (b *bug) causeKnown() error {
	if b.Status == statusVerified && b.CauseCommit == "" {
		return fmt.Errorf("fix %d: a verified pair needs the causing commit in its third field", b.Fix)
	}
	return nil
}

// verdictLine is one parsed line of mark's input.
type verdictLine struct {
	fix                 int
	status, cause, note string
}

// parseVerdict reads one tab-separated verdict line.
func parseVerdict(line string) (verdictLine, error) {
	fields := strings.Split(line, "\t")
	if len(fields) != 4 {
		return verdictLine{}, fmt.Errorf("want fix, status, cause commit and note separated by tabs: %q", line)
	}
	fix, err := strconv.Atoi(fields[0])
	if err != nil {
		return verdictLine{}, fmt.Errorf("fix %q is no PR number", fields[0])
	}
	if fields[1] != statusVerified && fields[1] != statusDropped {
		return verdictLine{}, fmt.Errorf("fix %d: status must be verified or dropped, not %q", fix, fields[1])
	}
	return verdictLine{fix, fields[1], fields[2], fields[3]}, nil
}

// setCause points b at the causing commit a person found, when they named
// a different one.
func (b *bug) setCause(root, sha string) error {
	if sha == "" || sha == b.CauseCommit {
		return nil
	}
	cause := lookup(root, sha)
	if cause.pr() == 0 {
		return fmt.Errorf("fix %d: cause commit %s names no PR", b.Fix, sha)
	}
	b.Cause, b.CauseCommit, b.BlamedLines = cause.pr(), cause.sha, 0
	return nil
}
