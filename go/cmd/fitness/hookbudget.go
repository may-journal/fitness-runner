package main

import (
	"cmp"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// charsPerToken is how many characters estimatedTokens counts as a token.
const charsPerToken = 4

// blockBudget is the most tokens the job's repo, or a post's first body's
// repo, lets one block hand Claude. Without a repo or a config, the default holds.
func (job hookJob) blockBudget() int {
	root := job.root
	for _, p := range job.parts {
		root = cmp.Or(root, p.root)
	}
	if root == "" {
		return conf.Defaults.BlockBudgetTokens
	}
	speed, _ := conf.Speed(root)
	return speed.BlockBudgetTokens
}

// cutToBudget keeps reason's first lines and its closing one within tokens.
// A budget smaller than the closing line clips the whole reason instead.
func cutToBudget(reason string, tokens int) string {
	room := tokens * charsPerToken
	if utf8.RuneCountInString(reason) <= room {
		return reason
	}
	lines := strings.Split(reason, "\n")
	last, body := lines[len(lines)-1], lines[:len(lines)-1]
	left := room - utf8.RuneCountInString(last) - utf8.RuneCountInString(cutNoteFor(len(body))) - 2
	if len(body) == 0 || left < 0 {
		return clip(reason, room)
	}
	kept := keptLines(body, left)
	return strings.Join(append(kept, cutNoteFor(len(body)-len(kept)), last), "\n")
}

// keptLines is the first of lines that fit in room characters, each with
// its newline. A first line too long to fit is clipped instead.
func keptLines(lines []string, room int) []string {
	var kept []string
	for _, line := range lines {
		size := utf8.RuneCountInString(line) + 1
		if size > room {
			return clipped(kept, line, room)
		}
		kept, room = append(kept, line), room-size
	}
	return kept
}

// clipped adds line, clipped to fit room with its newline, when nothing is
// kept yet, so the block still names what failed.
func clipped(kept []string, line string, room int) []string {
	if len(kept) > 0 || room < 2 {
		return kept
	}
	return []string{clip(line, room-1)}
}

// clip cuts s to room characters, the last an ellipsis. room is at least 1.
func clip(s string, room int) string {
	return string([]rune(s)[:room-1]) + "…"
}

// cutNoteFor is the line that says how many lines the budget left out.
func cutNoteFor(n int) string {
	return fmt.Sprintf("… and %d more lines, past blockBudgetTokens; fix these, and the next block shows the rest.", n)
}
