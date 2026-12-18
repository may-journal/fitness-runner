package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

// hookCostDays is how many days `fitness hook-cost` reads by default.
const hookCostDays = 7

// unnamedCheck heads the row of blocks that name no check, such as an
// unread body or an old block.
const unnamedCheck = "(unnamed)"

// checkCost is one check's row: what its blocks cost. A block that names
// several checks splits its cost evenly among them.
type checkCost struct {
	Check  string `json:"check"`
	Blocks int    `json:"blocks"`
	// Priced counts the blocks whose session total priced them.
	Priced        int      `json:"pricedBlocks"`
	MessageTokens float64  `json:"messageTokens"`
	HookMs        float64  `json:"hookMs"`
	FixTokens     *float64 `json:"fixTokens"`
	FixMs         *float64 `json:"fixMs"`
}

// costSummary is fitness's share of the priced sessions' tokens and time.
type costSummary struct {
	Days     int   `json:"days"`
	Sessions int   `json:"sessions"`
	Unknown  int   `json:"unknownSessions"`
	Tokens   int   `json:"sessionTokens"`
	WallMs   int64 `json:"sessionMs"`
	// FitnessTokens and FitnessMs are what the priced blocks' fixes and the
	// hooks spent.
	FitnessTokens int   `json:"fitnessTokens"`
	FitnessMs     int64 `json:"fitnessMs"`
	WaitMs        int64 `json:"waitMs"`
}

// hookCost is what `fitness hook-cost --json` prints.
type hookCost struct {
	Checks  []*checkCost `json:"checks"`
	Summary costSummary  `json:"summary"`
}

// runHookCost prints what each check cost in the hook log's last days.
func runHookCost(args []string) int {
	asJSON, rest := takeJSONFlag(args)
	days, err := daysFlag(rest)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fitness hook-cost:", err)
		return usageExit
	}
	file, err := hookLogFile()
	var cost hookCost
	if err == nil {
		cost, err = readHookCost(file, days, time.Now())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fitness hook-cost:", err)
		return 1
	}
	if asJSON {
		return writeJSON(os.Stdout, cost)
	}
	printHookCost(os.Stdout, cost)
	return 0
}

// daysFlag reads `--days=<n>`, or the default for none.
func daysFlag(args []string) (int, error) {
	value, rest, err := oneValueFlag(args, "--days", "<n>")
	if len(rest) > 0 {
		return 0, fmt.Errorf("unknown argument %q; use --days=<n>, --json or nothing", rest[0])
	}
	if err != nil || value == "" {
		return hookCostDays, err
	}
	return wholeDays(value)
}

// wholeDays reads a count of days, 1 or more.
func wholeDays(value string) (int, error) {
	days, err := strconv.Atoi(value)
	if err != nil || days < 1 {
		return 0, errors.New("--days takes a whole number of days, 1 or more")
	}
	return days, nil
}

// loggedTotal is the part of a SessionEnd line the cost reads. Tokens is
// nil when the session has no transcript prices.
type loggedTotal struct {
	HookMs int64      `json:"hookMs"`
	Tokens *tokenUse  `json:"tokens"`
	WallMs int64      `json:"wallMs"`
	WaitMs int64      `json:"waitMs"`
	Fixes  []blockFix `json:"fixes"`
}

// costLog is the log's lines by session, and when each session's last
// line was written.
type costLog struct {
	events map[string][]hookLogLine
	totals map[string]loggedTotal
	ends   map[string]time.Time
}

// readHookCost reads the log and its .old file since days before now.
func readHookCost(file string, days int, now time.Time) (hookCost, error) {
	since := now.Add(-time.Duration(days) * 24 * time.Hour)
	log := costLog{events: map[string][]hookLogLine{}, totals: map[string]loggedTotal{}, ends: map[string]time.Time{}}
	for _, name := range []string{file + ".old", file} {
		err := eachLine(name, log.add)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return hookCost{}, err
		}
	}
	cost := log.cost(since)
	cost.Summary.Days = days
	return cost, nil
}

// add keeps one log line.
func (l costLog) add(raw []byte) {
	var line hookLogLine
	if json.Unmarshal(raw, &line) != nil {
		return
	}
	l.ends[line.Session] = maxTime(l.ends[line.Session], line.Time)
	if line.Event != "SessionEnd" {
		l.events[line.Session] = append(l.events[line.Session], line)
		return
	}
	var total loggedTotal
	if json.Unmarshal(raw, &total) == nil {
		l.totals[line.Session] = total
	}
}

// cost sums the sessions that ended since into one row per check and the
// summary.
func (l costLog) cost(since time.Time) hookCost {
	rows := map[string]*checkCost{}
	var sum costSummary
	for _, session := range l.sessions(since) {
		total, ok := l.totals[session]
		priced := ok && total.Tokens != nil
		sum.add(total, priced)
		for _, line := range l.events[session] {
			addBlock(rows, line, priced)
		}
		if priced {
			addFixes(rows, total.Fixes)
		}
	}
	checks := slices.Collect(maps.Values(rows))
	slices.SortFunc(checks, byCost)
	return hookCost{Checks: checks, Summary: sum}
}

// sessions names every session that ended in the window, in order. A
// session counts whole, with the blocks it logged before the window.
func (l costLog) sessions(since time.Time) []string {
	var names []string
	for name, end := range l.ends {
		if !end.Before(since) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// add counts one session: its prices when its total has them, else as
// unknown.
func (s *costSummary) add(total loggedTotal, priced bool) {
	s.Sessions++
	if !priced {
		s.Unknown++
		return
	}
	s.Tokens += total.Tokens.total()
	s.WallMs += total.WallMs
	s.WaitMs += total.WaitMs
	s.FitnessMs += total.HookMs
	for _, fix := range total.Fixes {
		s.FitnessTokens += fix.Tokens.total()
		s.FitnessMs += fix.Ms
	}
}

// total is every token the count holds.
func (u tokenUse) total() int {
	return u.Input + u.CacheCreation + u.CacheRead + u.Output
}

// addBlock counts a block line into the rows of the checks it names.
func addBlock(rows map[string]*checkCost, line hookLogLine, priced bool) {
	if !blocks(line) {
		return
	}
	names, share := shares(line.Checks)
	for _, name := range names {
		row := costRow(rows, name)
		row.Blocks++
		row.MessageTokens += float64(line.MessageTokens) * share
		row.HookMs += float64(line.Ms) * share
		if priced {
			row.Priced++
		}
	}
}

// addFixes adds each priced block's fix to the rows of its checks.
func addFixes(rows map[string]*checkCost, fixes []blockFix) {
	for _, fix := range fixes {
		names, share := shares(fix.Checks)
		for _, name := range names {
			row := costRow(rows, name)
			row.FixTokens = addTo(row.FixTokens, float64(fix.Tokens.total())*share)
			row.FixMs = addTo(row.FixMs, float64(fix.Ms)*share)
		}
	}
}

// shares names the rows a block counts in and the share each gets.
func shares(checks []string) ([]string, float64) {
	if len(checks) == 0 {
		return []string{unnamedCheck}, 1
	}
	return checks, 1 / float64(len(checks))
}

// costRow is the check's row, made when new.
func costRow(rows map[string]*checkCost, name string) *checkCost {
	if rows[name] == nil {
		rows[name] = &checkCost{Check: name}
	}
	return rows[name]
}

// addTo adds v to a sum that may not have started.
func addTo(sum *float64, v float64) *float64 {
	next := deref(sum) + v
	return &next
}

// deref is *p, or 0 for nil.
func deref(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// byCost orders rows by fix tokens, then message tokens, then name.
func byCost(a, b *checkCost) int {
	return cmp.Or(cmp.Compare(deref(b.FixTokens), deref(a.FixTokens)),
		cmp.Compare(b.MessageTokens, a.MessageTokens), strings.Compare(a.Check, b.Check))
}

// printHookCost writes the table and its summary lines.
func printHookCost(w io.Writer, cost hookCost) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "check\tblocks\tpriced\tmessage tokens\tfix tokens\thook time\tfix time")
	for _, row := range cost.Checks {
		fmt.Fprintf(tw, "%s\t%d\t%d\t%s\t%s\t%s\t%s\n", row.Check, row.Blocks, row.Priced, count(row.MessageTokens),
			unknownOr(row.FixTokens, count), duration(row.HookMs), unknownOr(row.FixMs, duration))
	}
	_ = tw.Flush()
	fmt.Fprintln(w, cost.Summary.text())
}

// text is the summary: fitness's share of the priced sessions, the wait
// commands' share, and the sessions with no prices.
func (s costSummary) text() string {
	priced := s.Sessions - s.Unknown
	if priced == 0 {
		return fmt.Sprintf("Fitness: no priced sessions in the last %d days; %d sessions have no token or time prices.", s.Days, s.Unknown)
	}
	lines := []string{fmt.Sprintf("Fitness: %s of %s session tokens and %s of %s session time, in %d priced sessions of the last %d days.",
		share(float64(s.FitnessTokens), float64(s.Tokens)), count(float64(s.Tokens)),
		share(float64(s.FitnessMs), float64(s.WallMs)), duration(float64(s.WallMs)), priced, s.Days)}
	lines = append(lines, fmt.Sprintf("Wait commands: %s, %s of session time.", duration(float64(s.WaitMs)), share(float64(s.WaitMs), float64(s.WallMs))))
	if s.Unknown > 0 {
		lines = append(lines, fmt.Sprintf("Unknown: %d sessions have no token or time prices, and count in no share.", s.Unknown))
	}
	return strings.Join(lines, "\n")
}

// unknownOr formats a sum, or "unknown" when no priced block added to it.
func unknownOr(v *float64, format func(float64) string) string {
	if v == nil {
		return "unknown"
	}
	return format(*v)
}

// count formats a token count, rounded to a whole number.
func count(v float64) string {
	return strconv.FormatInt(int64(math.Round(v)), 10)
}

// duration formats milliseconds to the second.
func duration(ms float64) string {
	return (time.Duration(ms) * time.Millisecond).Round(time.Second).String()
}

// share is part as a percent of whole, or "unknown" when whole is 0.
func share(part, whole float64) string {
	if whole == 0 {
		return "unknown"
	}
	return fmt.Sprintf("%.1f%%", 100*part/whole)
}
