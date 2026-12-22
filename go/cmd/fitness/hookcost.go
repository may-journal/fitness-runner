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

	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// unnamedCheck heads the row of blocks that name no check, such as an
// unread body or an old block.
const unnamedCheck = "(unnamed)"

// checkCost is one check's row in `fitness hook-cost`: what its blocks cost.
// A block that names several checks splits its cost evenly among them.
type checkCost struct {
	// Check is the check's name, or (unnamed) for blocks that name none.
	Check string `json:"check"`
	// Blocks counts the blocks that named the check.
	Blocks int `json:"blocks"`
	// Priced counts the blocks whose session total priced them.
	Priced int `json:"pricedBlocks"`
	// MessageTokens is the tokens of the blocks' messages.
	MessageTokens float64 `json:"messageTokens"`
	// HookMs is the time the blocks' hooks took.
	HookMs float64 `json:"hookMs"`
	// FixTokens is what the priced blocks' fixes spent, or null when unknown.
	FixTokens *float64 `json:"fixTokens"`
	// FixMs is how long those fixes took, or null when unknown.
	FixMs *float64 `json:"fixMs"`
	// FixDollars is what the fix tokens cost at the configured prices,
	// absent when none are set.
	FixDollars *float64 `json:"fixDollars,omitempty"`
}

// costSummary is the summary `fitness hook-cost --json` adds: fitness's share
// of the priced sessions' tokens and time.
type costSummary struct {
	// Days is how many days of sessions it read.
	Days int `json:"days"`
	// Sessions counts the sessions that ended in those days.
	Sessions int `json:"sessions"`
	// Unknown counts those with no token total, which no share includes.
	Unknown int `json:"unknownSessions"`
	// Tokens is what the priced sessions spent.
	Tokens int `json:"sessionTokens"`
	// WallMs is how long the priced sessions lasted.
	WallMs int64 `json:"sessionMs"`
	// FitnessTokens is what the priced blocks' fixes spent.
	FitnessTokens int `json:"fitnessTokens"`
	// FitnessMs is the time of those fixes and of the hooks.
	FitnessMs int64 `json:"fitnessMs"`
	// WaitMs is the time in the waitCommands.
	WaitMs int64 `json:"waitMs"`
	// Prices says whether the config sets token prices.
	Prices bool `json:"pricesConfigured"`
	// SessionDollars prices the sessions' tokens, absent without prices.
	SessionDollars *float64 `json:"sessionDollars,omitempty"`
	// FitnessDollars prices the fixes' tokens, absent without prices.
	FitnessDollars *float64 `json:"fitnessDollars,omitempty"`
}

// hookCost is what `fitness hook-cost --json` prints.
type hookCost struct {
	Checks  []*checkCost `json:"checks"`
	Summary costSummary  `json:"summary"`
}

// runHookCost prints what each check cost in the hook log's last days.
func runHookCost(args []string) int {
	asJSON, rest := takeJSONFlag(args)
	cost, code := hookCostOf(rest)
	switch {
	case code != 0:
		return code
	case asJSON:
		return writeJSON(os.Stdout, cost)
	}
	printHookCost(os.Stdout, cost)
	return 0
}

// hookCostOf reads the log for the window args or the config set. On a
// failure it prints why and returns the exit code.
func hookCostOf(args []string) (hookCost, int) {
	root, _ := repoRoot() // outside a repo, every key takes its default
	cfg, err := conf.HookLogOf(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fitness hook-cost:", err)
		return hookCost{}, 1
	}
	days, err := daysFlag(args, cfg.CostDays)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fitness hook-cost:", err)
		return hookCost{}, usageExit
	}
	cost, err := configuredCost(cfg, root, days)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fitness hook-cost:", err)
		return hookCost{}, 1
	}
	return cost, 0
}

// configuredCost reads the hook log cfg places in root for days, at cfg's
// prices.
func configuredCost(cfg conf.HookLog, root string, days int) (hookCost, error) {
	file, err := hookLogFile(cfg, root)
	if err != nil {
		return hookCost{}, err
	}
	return readHookCost(file, days, cfg.Prices, time.Now())
}

// daysFlag reads `--days=<n>`, or the configured days for none.
func daysFlag(args []string, configured int) (int, error) {
	value, rest, err := oneValueFlag(args, "--days", "<n>")
	if len(rest) > 0 {
		return 0, fmt.Errorf("unknown argument %q; use --days=<n>, --json or nothing", rest[0])
	}
	if err != nil || value == "" {
		return configured, err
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

// readHookCost reads the log and its .old file since days before now, and
// prices its tokens when prices sets any.
func readHookCost(file string, days int, prices conf.TokenPrices, now time.Time) (hookCost, error) {
	since := now.Add(-time.Duration(days) * 24 * time.Hour)
	log := costLog{events: map[string][]hookLogLine{}, totals: map[string]loggedTotal{}, ends: map[string]time.Time{}}
	for _, name := range []string{file + ".old", file} {
		err := eachLine(name, log.add)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return hookCost{}, err
		}
	}
	cost := log.cost(since, prices)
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
// summary, in dollars too when prices sets any.
func (l costLog) cost(since time.Time, prices conf.TokenPrices) hookCost {
	rows := map[string]*checkCost{}
	sum := costSummary{Prices: prices != conf.TokenPrices{}}
	for _, session := range l.sessions(since) {
		total, ok := l.totals[session]
		priced := ok && total.Tokens != nil
		sum.add(total, priced, prices)
		for _, line := range l.events[session] {
			addBlock(rows, line, priced)
		}
		if priced {
			addFixes(rows, total.Fixes, prices, sum.Prices)
		}
	}
	checks := slices.Collect(maps.Values(rows))
	slices.SortFunc(checks, byCost)
	return roundDollars(hookCost{Checks: checks, Summary: sum})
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
func (s *costSummary) add(total loggedTotal, priced bool, prices conf.TokenPrices) {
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
	if s.Prices {
		s.SessionDollars = addTo(s.SessionDollars, total.Tokens.dollars(prices))
		s.FitnessDollars = addTo(s.FitnessDollars, fixDollars(total.Fixes, prices))
	}
}

// fixDollars is what the fixes' tokens cost at prices.
func fixDollars(fixes []blockFix, prices conf.TokenPrices) float64 {
	var sum float64
	for _, fix := range fixes {
		sum += fix.Tokens.dollars(prices)
	}
	return sum
}

// dollars is what the count costs at prices, which are per million tokens.
func (u tokenUse) dollars(p conf.TokenPrices) float64 {
	return (float64(u.Input)*p.Input + float64(u.CacheCreation)*p.CacheCreation +
		float64(u.CacheRead)*p.CacheRead + float64(u.Output)*p.Output) / 1e6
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

// addFixes adds each priced block's fix to the rows of its checks, in
// dollars too when inDollars.
func addFixes(rows map[string]*checkCost, fixes []blockFix, prices conf.TokenPrices, inDollars bool) {
	for _, fix := range fixes {
		names, share := shares(fix.Checks)
		for _, name := range names {
			row := costRow(rows, name)
			row.FixTokens = addTo(row.FixTokens, float64(fix.Tokens.total())*share)
			row.FixMs = addTo(row.FixMs, float64(fix.Ms)*share)
			if inDollars {
				row.FixDollars = addTo(row.FixDollars, fix.Tokens.dollars(prices)*share)
			}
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

// printHookCost writes the table and its summary lines, with a fix cost
// column when the config sets token prices.
func printHookCost(w io.Writer, cost hookCost) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	head := "check\tblocks\tpriced\tmessage tokens\tfix tokens\thook time\tfix time"
	if cost.Summary.Prices {
		head += "\tfix cost"
	}
	fmt.Fprintln(tw, head)
	for _, row := range cost.Checks {
		line := fmt.Sprintf("%s\t%d\t%d\t%s\t%s\t%s\t%s", row.Check, row.Blocks, row.Priced, count(row.MessageTokens),
			unknownOr(row.FixTokens, count), duration(row.HookMs), unknownOr(row.FixMs, duration))
		if cost.Summary.Prices {
			line += "\t" + unknownOr(row.FixDollars, dollars)
		}
		fmt.Fprintln(tw, line)
	}
	_ = tw.Flush()
	fmt.Fprintln(w, cost.Summary.text())
}

// text is the summary: fitness's share of the priced sessions, the wait
// commands' share, and the sessions with no prices.
func (s costSummary) text() string {
	priced := s.Sessions - s.Unknown
	if priced == 0 {
		return fmt.Sprintf("Fitness: no priced sessions in the last %d days; %d sessions have no token or time prices.\n%s",
			s.Days, s.Unknown, s.dollarsText())
	}
	lines := []string{fmt.Sprintf("Fitness: %s of %s session tokens and %s of %s session time, in %d priced sessions of the last %d days.",
		share(float64(s.FitnessTokens), float64(s.Tokens)), count(float64(s.Tokens)),
		share(float64(s.FitnessMs), float64(s.WallMs)), duration(float64(s.WallMs)), priced, s.Days)}
	lines = append(lines, fmt.Sprintf("Wait commands: %s, %s of session time.", duration(float64(s.WaitMs)), share(float64(s.WaitMs), float64(s.WallMs))))
	lines = append(lines, s.dollarsText())
	if s.Unknown > 0 {
		lines = append(lines, fmt.Sprintf("Unknown: %d sessions have no token or time prices, and count in no share.", s.Unknown))
	}
	return strings.Join(lines, "\n")
}

// dollarsText is fitness's share of the priced sessions in dollars, or a
// note that the config sets no token prices.
func (s costSummary) dollarsText() string {
	if !s.Prices {
		return "Dollars: no token prices are configured; set hookLog.prices in .fitnessrc.json to see them."
	}
	return fmt.Sprintf("Dollars: fitness cost %s of %s, %s.", dollars(deref(s.FitnessDollars)),
		dollars(deref(s.SessionDollars)), share(deref(s.FitnessDollars), deref(s.SessionDollars)))
}

// roundDollars rounds each dollar sum in cost to a millionth.
func roundDollars(cost hookCost) hookCost {
	for _, row := range cost.Checks {
		row.FixDollars = toMicro(row.FixDollars)
	}
	s := &cost.Summary
	s.SessionDollars, s.FitnessDollars = toMicro(s.SessionDollars), toMicro(s.FitnessDollars)
	return cost
}

// toMicro rounds a sum of dollars to a millionth, dropping float noise,
// and keeps nil as nil.
func toMicro(v *float64) *float64 {
	if v == nil {
		return nil
	}
	rounded := math.Round(*v*1e6) / 1e6
	return &rounded
}

// dollars formats a cost in US dollars, to the cent from a dollar up and
// to a hundredth of a cent below.
func dollars(v float64) string {
	if v >= 1 {
		return fmt.Sprintf("$%.2f", v)
	}
	return fmt.Sprintf("$%.4f", v)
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
