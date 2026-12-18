package main

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// charsPerToken is how many characters estimatedTokens counts as a token.
const charsPerToken = 4

// blockBudget is the most tokens root's config lets one block hand Claude.
// A config that can't load gets the default, as the run itself reports it.
func blockBudget(root string) int {
	speed, _ := conf.Speed(root)
	return speed.BlockBudgetTokens
}

// cutToBudget cuts reason to tokens. It keeps the first lines and the last,
// which tells Claude what to do, and says how many it left out.
func cutToBudget(reason string, tokens int) string {
	room := tokens * charsPerToken
	if utf8.RuneCountInString(reason) <= room {
		return reason
	}
	lines := strings.Split(reason, "\n")
	if len(lines) == 1 {
		return string([]rune(reason)[:room-1]) + "…"
	}
	last, body := lines[len(lines)-1], lines[:len(lines)-1]
	room -= utf8.RuneCountInString(last) + utf8.RuneCountInString(cutNoteFor(len(body))) + 2
	kept := keptLines(body, room)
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

// clipped adds line, cut to room characters, when nothing is kept yet, so
// the block still names what failed.
func clipped(kept []string, line string, room int) []string {
	if len(kept) > 0 || room < 2 {
		return kept
	}
	return []string{string([]rune(line)[:room-2]) + "…"}
}

// cutNoteFor is the line that says how many lines the budget left out.
func cutNoteFor(n int) string {
	return fmt.Sprintf("… and %d more lines, past blockBudgetTokens; run `fitness` to see them all.", n)
}
