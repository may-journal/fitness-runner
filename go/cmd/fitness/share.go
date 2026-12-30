package main

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/report"
	"github.com/may-journal/fitness-runner/go/internal/sharing"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
	"github.com/may-journal/fitness-runner/go/pkg/repocheck"
)

// shareRequest is what one `fitness share` command line asks for.
type shareRequest struct {
	// name is the check to share, or empty for a survey of them all.
	name string
	// try are the other local repos to compare with and run the check in.
	try []string
	// dryRun stops before the question, and yes answers it.
	dryRun, yes bool
	// asJSON prints the survey for a script.
	asJSON bool
}

// sharer holds what `fitness share` reads once: the repo, its tracked files
// and the shared checks' summaries by name.
type sharer struct {
	shareRequest
	root    string
	tracked []string
	shared  map[string]string
	out     io.Writer
}

// runShare handles `fitness share`: alone it surveys the repo's own checks, and
// with a name it offers that one to every repo.
func runShare(args []string) int {
	req, err := shareArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Print(shareHelp)
		return 0
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "fitness share: %v; run `fitness share --help`\n", err)
		return 2
	}
	if err := req.run(); err != nil {
		report.Error("fitness share", err)
		return 1
	}
	return 0
}

// run does what the command line asks.
func (req shareRequest) run() error {
	s, err := newSharer(req)
	if err != nil {
		return err
	}
	if req.name == "" {
		return s.survey()
	}
	return s.offer(context.Background())
}

// shareArgs reads the command line, whose flags may follow the check's name.
func shareArgs(args []string) (shareRequest, error) {
	var req shareRequest
	flags := flag.NewFlagSet("fitness share", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // runShare prints the help and the errors
	flags.BoolVar(&req.dryRun, "dry-run", false, "print the report and send nothing")
	flags.BoolVar(&req.yes, "yes", false, "send without asking")
	flags.BoolVar(&req.asJSON, "json", false, "print the list as JSON")
	flags.Func("try", "another local repo to compare with and run the check in, repeatable", func(folder string) error {
		full, err := filepath.Abs(folder)
		req.try = append(req.try, full)
		return err
	})
	var names []string
	for len(args) > 0 {
		if err := flags.Parse(args); err != nil {
			return req, err
		}
		if args = flags.Args(); len(args) > 0 {
			names, args = append(names, args[0]), args[1:]
		}
	}
	req.name = strings.Join(names, " and ")
	return req, req.wrong(len(names))
}

// wrong says why a request that names so many checks cannot run.
func (req shareRequest) wrong(names int) error {
	if names > 1 {
		return fmt.Errorf("share one check at a time, not %s", req.name)
	}
	if names == 1 && req.asJSON {
		return errors.New("--json lists every check, so name none")
	}
	return nil
}

// newSharer loads the repo's own checks and the shared ones' summaries.
func newSharer(req shareRequest) (*sharer, error) {
	root, err := os.Getwd()
	if err = cmp.Or(installErr, err); err != nil {
		return nil, err
	}
	if err := loadOwn(root); err != nil {
		return nil, err
	}
	tracked, err := gitx.Repo(root).TrackedFiles()
	if err != nil {
		return nil, err
	}
	shared, err := sharedSummaries()
	return &sharer{shareRequest: req, root: root, tracked: tracked, shared: shared, out: os.Stdout}, err
}

// loadOwn loads the checks of the repo at root, whose names stay as written.
func loadOwn(root string) error {
	cfg, err := loadConfig(root)
	if err != nil {
		return err
	}
	return loadLocalChecks(cfg, root)
}

// sharedSummaries maps each installed check to its summary. One whose name a
// local check has keeps an empty summary, since the local program answers.
func sharedSummaries() (map[string]string, error) {
	summaries := map[string]string{}
	for _, name := range allChecks {
		summaries[name] = ""
	}
	names := slices.DeleteFunc(slices.Clone(allChecks), func(name string) bool { _, local := localBins[name]; return local })
	checks, err := resolveList(names)
	for _, c := range checks {
		summaries[c.name] = c.desc.Summary
	}
	return summaries, err
}

// closest is the shared checks that read most like c.
func (s *sharer) closest(c repocheck.Check) []sharing.Match {
	return sharing.Closest(c.Name, repocheck.Summary(c), s.shared)
}

// copies names each check in the tried repos that holds much of c's code.
func (s *sharer) copies(c repocheck.Check) ([]sharing.Match, error) {
	var found []sharing.Match
	for _, folder := range s.try {
		others, err := checksIn(folder)
		if err != nil {
			return nil, err
		}
		for _, m := range sharing.Copies(c, others) {
			found = append(found, sharing.Match{Name: filepath.Base(folder) + "/" + m.Name, Score: m.Score})
		}
	}
	return found, nil
}

// checksIn finds the checks of the repo at folder.
func checksIn(folder string) (map[string]repocheck.Check, error) {
	cfg, err := conf.Load(folder)
	if err != nil {
		return nil, fmt.Errorf("--try=%s: %w", folder, err)
	}
	var configured string
	if cfg != nil {
		configured = cfg.LocalChecks
	}
	return repocheck.Find(folder, configured)
}

// tried is what a check found in one tried repo.
type tried struct {
	// Repo is the repo's folder name.
	Repo string `json:"repo"`
	// Problems counts the findings there.
	Problems int `json:"problems"`
	// Error says why the check could not judge the repo, when it could not.
	Error string `json:"error,omitempty"`
}

// String is the result as a sentence without its period.
func (t tried) String() string {
	switch {
	case t.Error != "":
		return "It could not judge " + t.Repo + ": " + t.Error
	case t.Problems == 1:
		return "It finds 1 problem in " + t.Repo
	}
	return fmt.Sprintf("It finds %d problems in %s", t.Problems, t.Repo)
}

// surveyFindings runs c from this repo in each tried one. A check that runs a
// test suite is left out, since its run belongs to its own repo.
func (s *sharer) surveyFindings(c repocheck.Check) []tried {
	if len(s.try) == 0 {
		return nil
	}
	checks, err := resolveList([]string{c.Name})
	if err == nil && stageOf(checks[0]) == checkkit.StageTests {
		err = errors.New("it runs a test suite, which belongs to this repo")
	}
	if err != nil {
		return s.untried(err)
	}
	return s.findings(checks[0].prog.Path)
}

// untried is every tried repo with the reason the check did not run there.
func (s *sharer) untried(reason error) []tried {
	var found []tried
	for _, folder := range s.try {
		found = append(found, tried{Repo: filepath.Base(folder), Error: reason.Error()})
	}
	return found
}

// findings says how many problems the check at program finds in each tried
// repo, or why it could not judge one.
func (s *sharer) findings(program string) []tried {
	var found []tried
	for _, folder := range s.try {
		ctx, stop := context.WithTimeout(context.Background(), time.Minute)
		n, err := sharing.Findings(ctx, program, folder)
		stop()
		t := tried{Repo: filepath.Base(folder), Problems: n}
		if err != nil {
			t.Error = err.Error()
		}
		found = append(found, t)
	}
	return found
}

// offer lifts the named check, prints its report and sends it once the
// author agrees.
func (s *sharer) offer(ctx context.Context) error {
	c, err := s.offered()
	if err != nil {
		return err
	}
	route, err := s.route(ctx)
	if err != nil {
		return fmt.Errorf("%w; nothing was sent", err)
	}
	if sharing.StateOf(c, allChecks) == sharing.Port {
		return s.port(ctx, c)
	}
	o, err := s.lift(ctx, c, route)
	if err != nil {
		return err
	}
	return s.send(ctx, o)
}

// offered is the named check, when it may be shared.
func (s *sharer) offered() (repocheck.Check, error) {
	c, ok := localBins[s.name]
	if !ok {
		return c, fmt.Errorf("this repo has no check of its own named %q; `fitness share` lists them", s.name)
	}
	switch sharing.StateOf(c, allChecks) {
	case sharing.Own:
		return c, fmt.Errorf("%s proves this repo's own decision or requirement, so it stays here", s.name)
	case sharing.Shared:
		return c, fmt.Errorf("every repo already gets %s; delete %s", s.name, whereLocal(c))
	}
	return c, nil
}

// route finds where this repo's checks go.
func (s *sharer) route(ctx context.Context) (sharing.Route, error) {
	slug, err := gitx.Repo(s.root).OriginSlug()
	if err == nil && slug == "" {
		err = errors.New("this repo has no GitHub origin")
	}
	if err != nil {
		return sharing.Route{}, err
	}
	return sharing.FindRoute(ctx, slug)
}

// note prints one line of an offer's report, or none without values.
func (s *sharer) note(label string, values ...string) {
	if len(values) > 0 {
		fmt.Fprintf(s.out, "  %-9s %s\n", label, strings.Join(values, ", "))
	}
}

// lines prints each sentence of an offer's report on its own line.
func (s *sharer) lines(says []string) {
	for _, line := range says {
		fmt.Fprintln(s.out, "  "+line)
	}
}

// port writes the Go outline of a script check and says what comes next.
func (s *sharer) port(ctx context.Context, c repocheck.Check) error {
	started, err := sharing.Outline(ctx, c, s.root, s.tracked)
	if err != nil {
		return err
	}
	fmt.Fprintf(s.out, "%s is a script, and shared checks are Go.\n\n", c.Name)
	if says := setUp(c, started); len(says) > 0 {
		fmt.Fprintf(s.out, "Started %s in Go\n", c.Name)
		s.lines(says)
	}
	s.note("settings", sharing.Settings(c, s.root, s.tracked)...)
	fmt.Fprintf(s.out, "\nNext: port %s to main.go, delete it once `go -C %s test ./%s` passes, and run `fitness share %s` again\n",
		c.Shown, filepath.Dir(c.Folder), c.Name, c.Name)
	return nil
}

// setUp names each file a port wrote or changed.
func setUp(c repocheck.Check, started sharing.Started) []string {
	if !started.Listed {
		return started.Files
	}
	return append(slices.Clone(started.Files), fmt.Sprintf("%s now lists %s in `packages`", conf.FileName, c.Folder))
}

// lift copies and proves the check, and prints the report on it. A private
// word in what it would send is an error.
func (s *sharer) lift(ctx context.Context, c repocheck.Check, route sharing.Route) (*sharing.Offer, error) {
	dir, err := os.MkdirTemp("", "fitness-share-")
	if err != nil {
		return nil, err
	}
	lifted, err := sharing.Lift(ctx, c, s.root, conf.ChecksRepo(), dir)
	if err != nil {
		return nil, errors.Join(err, os.RemoveAll(dir))
	}
	o := &sharing.Offer{Lifted: lifted, Route: route, Settings: sharing.Settings(c, s.root, s.tracked), Closest: s.closest(c)}
	if err := o.Prepare(time.Now()); err != nil {
		return nil, err
	}
	if err := s.reportOn(c, o); err != nil {
		return nil, err
	}
	return o, s.private(o)
}

// reportOn prints what the author reads before saying yes.
func (s *sharer) reportOn(c repocheck.Check, o *sharing.Offer) error {
	copies, err := s.copies(c)
	if err != nil {
		return err
	}
	fmt.Fprintf(s.out, "%s builds in %s\n", c.Name, o.Route.Checks.Name)
	s.note("tests", map[bool]string{true: "passed", false: "none, so add some before a maintainer asks"}[o.Tested])
	s.note("settings", o.Settings...)
	s.lines(slices.Concat(likely(o.Closest), copied(copies), triedLines(s.findings(o.Program))))
	s.note("sends", o.Files...)
	s.note("to", o.Route.Fork.Name+", your fork")
	s.note("read it", o.Clone)
	return nil
}

// private fails when the offer holds a name only this private repo knows.
func (s *sharer) private(o *sharing.Offer) error {
	sent := localBins[s.name].Folder + "/"
	others := slices.DeleteFunc(slices.Clone(s.tracked), func(file string) bool { return strings.HasPrefix(file, sent) })
	leaks, err := o.Leaks(others)
	if err == nil && len(leaks) > 0 {
		err = fmt.Errorf("it names what only this private repo knows, so nothing was sent; reword each:\n  %s", strings.Join(leaks, "\n  "))
	}
	return err
}

// send asks, then sends the offer and says where it is.
func (s *sharer) send(ctx context.Context, o *sharing.Offer) error {
	if s.dryRun {
		fmt.Fprintln(s.out, "\nDry run, so nothing was sent.")
		return nil
	}
	agreed, err := s.agreed(o)
	if err != nil {
		return err
	}
	if !agreed {
		fmt.Fprintln(s.out, "Nothing was sent.")
		return nil
	}
	plan, pull, err := o.Send(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(s.out, "\nPlan:  %s\nDraft: %s\n", plan, pull)
	return os.RemoveAll(filepath.Dir(o.Clone))
}

// errNoOne says that the question had nobody to answer it.
var errNoOne = errors.New("nothing was sent, since no one is at a terminal to ask; add --yes to send it")

// agreed reports whether the author says to send. Without a terminal only
// --yes says so, and its absence is an error.
func (s *sharer) agreed(o *sharing.Offer) (bool, error) {
	if s.yes {
		return true, nil
	}
	if info, err := os.Stdin.Stat(); err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false, errNoOne
	}
	fmt.Fprintf(s.out, "\nPush to %s and open a draft pull request to %s? [y/N] ", o.Route.Fork.Name, o.Route.Checks.Name)
	answer, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return false, errNoOne // /dev/null looks like a terminal, and ends at once
	}
	return slices.Contains([]string{"y", "yes"}, strings.ToLower(strings.TrimSpace(answer))), nil
}
