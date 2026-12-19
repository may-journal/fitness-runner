package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// setVersion is the bug set format's version; a change that breaks readers
// raises it.
const setVersion = 1

// A pair's status: build proposes candidates, and a person marks each one
// verified or dropped once.
const (
	statusCandidate = "candidate"
	statusVerified  = "verified"
	statusDropped   = "dropped"
)

// A fix's kind, read from its title.
const (
	kindFix    = "fix"
	kindRevert = "revert"
)

// bugSet is the file build writes and score reads, named by --set. It is
// tool-written output, so no repo commits it.
type bugSet struct {
	Version int `json:"version"`
	// Bugs holds the pairs, newest fix first.
	Bugs []bug `json:"bugs"`
}

// bug pairs one merged fix or revert PR with the PR that caused it.
type bug struct {
	// Fix is the fix or revert PR's number, and FixCommit its squash commit.
	Fix       int    `json:"fix"`
	FixCommit string `json:"fixCommit"`
	// Kind is fix or revert.
	Kind string `json:"kind"`
	// Cause is the causing PR's number, absent when none was found.
	Cause int `json:"cause,omitempty"`
	// CauseCommit is the causing PR's squash commit.
	CauseCommit string `json:"causeCommit,omitempty"`
	// BlamedLines counts the fix's blamed lines the cause last touched, absent when a person chose it.
	BlamedLines int `json:"blamedLines,omitempty"`
	// Status is candidate, verified or dropped.
	Status string `json:"status"`
	// Note says why a person verified or dropped the pair.
	Note string `json:"note,omitempty"`
}

// readSet reads the set at path; a missing file is an empty set.
func readSet(path string) (bugSet, error) {
	set := bugSet{Version: setVersion}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return set, nil
	}
	if err != nil {
		return set, err
	}
	return set, json.Unmarshal(data, &set)
}

// writeJSON writes v to path as indented JSON, making its folder.
func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(path, data)
}

// writeListed writes v to path as compact JSON with each object of a top
// level array on its own line, making its folder. A long score file then
// reads as one line per check or pair.
func writeListed(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var fields []string
	dec := json.NewDecoder(bytes.NewReader(data))
	if _, err := dec.Token(); err != nil {
		return err
	}
	for dec.More() {
		field, err := listedField(dec)
		if err != nil {
			return err
		}
		fields = append(fields, field)
	}
	return writeFile(path, []byte("{"+strings.Join(fields, ",")+"}"))
}

// listedField reads the next key and value of an object from dec. Each
// entry of an array of objects goes on its own line.
func listedField(dec *json.Decoder) (string, error) {
	key, err := dec.Token()
	if err != nil {
		return "", err
	}
	name, _ := json.Marshal(key)
	var value json.RawMessage
	err = dec.Decode(&value)
	return string(name) + ":" + listed(value), err
}

// listed puts each object of an array of objects on its own line. It keeps
// any other value as it is.
func listed(value json.RawMessage) string {
	var entries []json.RawMessage
	if json.Unmarshal(value, &entries) != nil || len(entries) == 0 || entries[0][0] != '{' {
		return string(value)
	}
	lines := make([]string, len(entries))
	for i, entry := range entries {
		lines[i] = "  " + string(entry)
	}
	return "[\n" + strings.Join(lines, ",\n") + "\n]"
}

// writeFile writes data and a final newline to path, making its folder.
func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// merge puts found pairs in place of old candidates and keeps every pair a
// person already marked, newest fix first.
func merge(old bugSet, found []bug) bugSet {
	kept := marked(old)
	set := bugSet{Version: setVersion}
	for _, b := range found {
		if m, ok := kept[b.Fix]; ok {
			b = m
			delete(kept, b.Fix)
		}
		set.Bugs = append(set.Bugs, b)
	}
	for _, b := range kept {
		set.Bugs = append(set.Bugs, b)
	}
	sort.Slice(set.Bugs, func(i, j int) bool { return set.Bugs[i].Fix > set.Bugs[j].Fix })
	return set
}

// marked maps each fix a person verified or dropped to its pair.
func marked(set bugSet) map[int]bug {
	kept := map[int]bug{}
	for _, b := range set.Bugs {
		if b.Status != statusCandidate {
			kept[b.Fix] = b
		}
	}
	return kept
}

// tally counts the set's pairs by status, as build and mark print it.
func (s bugSet) tally() string {
	n := map[string]int{}
	for _, b := range s.Bugs {
		n[b.Status]++
	}
	return fmt.Sprintf("%d candidate, %d verified, %d dropped", n[statusCandidate], n[statusVerified], n[statusDropped])
}
