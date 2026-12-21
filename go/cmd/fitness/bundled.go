package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/may-journal/fitness-runner/go/internal/distribution"
	"github.com/may-journal/fitness-runner/go/pkg/bundle"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// bundledCheck is a check a bundle the repo names provides: the bundle's
// program and the check's line in its index.
type bundledCheck struct {
	program string
	desc    checkkit.Describe
}

// bundledChecks maps each check a named bundle provides by name.
// loadBundles fills it before any check resolves.
var bundledChecks = map[string]bundledCheck{}

// loadBundles installs each bundle .fitnessrc.json names, downloading only
// uncached ones. Its checks stand in for installed programs of their names.
func loadBundles(args []string) {
	bundles := namedBundles(args)
	if len(bundles) == 0 {
		return
	}
	installer, err := distribution.New("", "", os.Stderr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fitness: warning: no bundle installs: %v\n", err)
		return
	}
	if installedPrograms == nil {
		installedPrograms = map[string]string{}
	}
	for _, b := range bundles {
		addBundle(installer, b)
	}
}

// namedBundles lists the bundles the repo names, for a command line that
// runs checks with the built-ins on.
func namedBundles(args []string) []conf.Bundle {
	if builtinsOff() || len(args) > 0 && !runsChecks(args[0]) {
		return nil
	}
	cfg, _ := loadConfig(".")
	return cfg.BundlesOf()
}

// addBundle installs bundle b and hands its checks to the run, or warns
// that it did not install.
func addBundle(installer *distribution.Installer, b conf.Bundle) {
	got, err := installer.InstallBundle(context.Background(), b.Repo, b.Version)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fitness: warning: bundle %s %s did not install, so its checks do not run from it: %v\n", b.Repo, b.Version, err)
		return
	}
	if got.Downloaded {
		fmt.Fprintf(os.Stderr, "fitness: downloaded bundle %s %s with %d checks\n", b.Repo, b.Version, len(got.Index.Checks))
	}
	for _, d := range got.Index.Checks {
		warnTaken(d.Name, b)
		bundledChecks[d.Name] = bundledCheck{program: got.Program, desc: d}
		installedPrograms[d.Name] = got.Program
	}
}

// adoptLinkedChecks runs each installed check that links to a checks
// bundle, as fitness-install and the fetch link them, from that bundle.
// Those checks then share one process, but a named bundle keeps its own.
func adoptLinkedChecks() {
	found := map[string]distribution.InstalledBundle{}
	for name, path := range installedPrograms {
		if _, named := bundledChecks[name]; named {
			continue
		}
		target, err := filepath.EvalSymlinks(path)
		if err != nil {
			continue
		}
		// A program that is no bundle stays as it is, holding no check.
		b, seen := found[target]
		if !seen {
			b, _ = distribution.LinkedBundle(path)
			found[target] = b
		}
		adoptCheck(name, b)
	}
}

// adoptCheck hands check name to the run from bundle b, when b holds it.
func adoptCheck(name string, b distribution.InstalledBundle) {
	for _, d := range b.Index.Checks {
		if d.Name == name {
			bundledChecks[name] = bundledCheck{program: b.Program, desc: d}
			installedPrograms[name] = b.Program
			return
		}
	}
}

// warnTaken says when bundle b's check name replaces another bundle's check
// of that name. Replacing an installed program is what a bundle is for.
func warnTaken(name string, b conf.Bundle) {
	if _, ok := bundledChecks[name]; ok {
		fmt.Fprintf(os.Stderr, "fitness: warning: bundle %s %s replaces the %s of an earlier bundle\n", b.Repo, b.Version, name)
	}
}

// bundledProgram is the program of check name when a bundle provides it at
// bin: the bundle started under the check's own program name.
func bundledProgram(name, bin string) (checkkit.Program, bool) {
	b, ok := bundledChecks[name]
	if !ok || b.program != bin {
		return checkkit.Program{}, false
	}
	return checkkit.Program{Path: bin, Name: checkkit.BinPrefix + name}, true
}

// bundledDescribe is the index line of the bundled check prog starts, so a
// bundle's checks need no handshake.
func bundledDescribe(prog checkkit.Program) (checkkit.Describe, bool) {
	name, ok := strings.CutPrefix(prog.Name, checkkit.BinPrefix)
	if !ok {
		return checkkit.Describe{}, false
	}
	b, ok := bundledChecks[name]
	if !ok || b.program != prog.Path {
		return checkkit.Describe{}, false
	}
	return b.desc, true
}

// bundleGroups lists, by bundle program, the indices of the checks that run
// from it, for each bundle that runs two or more. One check runs alone.
func bundleGroups(checks []resolved) map[string][]int {
	groups := map[string][]int{}
	testing := map[string]bool{}
	for i, c := range checks {
		if sharesBundle(c) && !secondTestRunner(c, testing) {
			groups[c.prog.Path] = append(groups[c.prog.Path], i)
		}
	}
	maps.DeleteFunc(groups, func(_ string, group []int) bool { return len(group) < 2 })
	return groups
}

// secondTestRunner reports whether c is a test runner whose bundle already
// has one, which testing notes. It runs alone, so each process times the
// tests of one runner.
func secondTestRunner(c resolved, testing map[string]bool) bool {
	if stageOf(c) != checkkit.StageTests {
		return false
	}
	second := testing[c.prog.Path]
	testing[c.prog.Path] = true
	return second
}

// sharesBundle reports whether c runs in its bundle's process. A body check
// runs alone, since bundle v1.0.0 leaves it the request's pipe as its body.
func sharesBundle(c resolved) bool {
	_, ok := bundledDescribe(c.prog)
	return ok && c.desc.Scope != checkkit.ScopeBlob
}

// inBundle reports whether check i runs in one of groups.
func inBundle(groups map[string][]int, i int) bool {
	for _, group := range groups {
		if slices.Contains(group, i) {
			return true
		}
	}
	return false
}

// bundleRun is one bundle process: the checks it runs, by their index in
// the run, and each one's outcome so far.
type bundleRun struct {
	root, program    string
	checks           []resolved
	group            []int
	passthrough, env []string
	ends             stageEnds
	out              *streams
	heartbeat        bool
	outcomes         map[int]outcome
	limits           map[int]time.Time
	cuts             map[int]bool
	start            time.Time
	stderr           lockedWriter
	replies          chan bundle.Reply
	waited           chan error
	stop             func()
}

// runBundled runs a group of one bundle's checks in one process, each under
// its stage's total. A check left with no result runs again alone.
func runBundled(root string, checks []resolved, group []int, ends stageEnds, passthrough, env []string, out *streams, heartbeat bool) map[int]outcome {
	b := &bundleRun{root: root, program: checks[group[0]].prog.Path, checks: checks, group: group, passthrough: passthrough, env: env, ends: ends, out: out, heartbeat: heartbeat,
		outcomes: map[int]outcome{}, limits: map[int]time.Time{}, cuts: map[int]bool{}}
	jobs := b.budget()
	if len(jobs) > 0 {
		if err := b.startProcess(jobs); err != nil {
			for _, i := range b.waiting() {
				b.outcomes[i] = outcome{stderr: b.watch(i).stderr, startErr: err.Error()}
			}
		} else {
			b.collect()
		}
	}
	b.rerunLeft()
	return b.outcomes
}

// budget gives each check its stage's time left, and the run's deadline
// cuts, and returns the jobs of those with time left.
func (b *bundleRun) budget() []bundle.Job {
	b.start = time.Now()
	var jobs []bundle.Job
	for _, i := range b.group {
		budget, cut := deadlineBudget(b.ends.limit(checkkit.StageOf(b.checks[i].desc)))
		if budget <= 0 {
			b.outcomes[i] = outcome{stderr: b.watch(i).stderr, cut: cut, neverStarted: true}
			continue
		}
		b.limits[i], b.cuts[i] = b.start.Add(budget), cut
		jobs = append(jobs, bundle.Job{Name: b.checks[i].name, Args: b.passthrough})
	}
	return jobs
}

// watch is how the run follows check i.
func (b *bundleRun) watch(i int) watch {
	return b.out.watch(i, b.heartbeat)
}

// startProcess starts the bundle's run on jobs, reading its replies as they
// come.
func (b *bundleRun) startProcess(jobs []bundle.Job) error {
	request, err := json.Marshal(bundle.Request{Root: b.root, Checks: jobs})
	if err != nil {
		return err
	}
	cmd := exec.Command(b.program, "run")
	cmd.Dir, cmd.Stdin, cmd.Stderr = b.root, bytes.NewReader(request), &b.stderr
	cmd.Env = append(append([]string{}, b.env...), protocolVar())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	done := trackRunning(cmd.Process.Pid, liveCheck{name: "bundle of " + strings.Join(jobNames(jobs), ", "), start: b.start, limit: b.longest()})
	b.replies, b.waited = make(chan bundle.Reply), make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 0, 64<<10), 64<<20)
		for scanner.Scan() {
			var reply bundle.Reply
			if json.Unmarshal(scanner.Bytes(), &reply) == nil {
				b.replies <- reply
			}
		}
		_, _ = io.Copy(io.Discard, stdout)
		close(b.replies)
		b.waited <- cmd.Wait()
		done()
	}()
	b.stop = func() { stopGroup(cmd.Process.Pid, b.waited) }
	return nil
}

// jobNames lists each job's check name.
func jobNames(jobs []bundle.Job) []string {
	names := make([]string, len(jobs))
	for k, job := range jobs {
		names[k] = job.Name
	}
	return names
}

// longest is the time until the last check's limit.
func (b *bundleRun) longest() time.Duration {
	var last time.Time
	for _, end := range b.limits {
		if end.After(last) {
			last = end
		}
	}
	return time.Until(last)
}

// waiting lists the checks that have no outcome yet, in group order.
func (b *bundleRun) waiting() []int {
	var left []int
	for _, i := range b.group {
		if _, ok := b.outcomes[i]; !ok {
			left = append(left, i)
		}
	}
	return left
}

// collect takes each reply as it comes and times out each check past its
// limit. Once every check has an outcome, it stops the process.
func (b *bundleRun) collect() {
	for b.step() {
	}
}

// step takes the next reply, or times out the checks whose limit passed,
// and reports whether a check still waits.
func (b *bundleRun) step() bool {
	left := b.waiting()
	if len(left) == 0 {
		b.finish()
		return false
	}
	timer := time.NewTimer(time.Until(b.nextLimit(left)))
	defer timer.Stop()
	select {
	case reply, open := <-b.replies:
		return b.took(reply, open)
	case now := <-timer.C:
		b.timeOut(now)
	}
	return true
}

// took records reply, or waits for the process once its replies end, and
// reports whether replies may still come.
func (b *bundleRun) took(reply bundle.Reply, open bool) bool {
	if !open {
		<-b.waited
		return false
	}
	b.take(reply)
	return true
}

// finish stops a process whose every check has an outcome, dropping any
// reply it still prints.
func (b *bundleRun) finish() {
	go func() {
		for range b.replies {
		}
	}()
	b.stop()
}

// nextLimit is the soonest limit among the checks in left.
func (b *bundleRun) nextLimit(left []int) time.Time {
	next := b.limits[left[0]]
	for _, i := range left[1:] {
		if b.limits[i].Before(next) {
			next = b.limits[i]
		}
	}
	return next
}

// take records the outcome a reply gives its check.
func (b *bundleRun) take(reply bundle.Reply) {
	for _, i := range b.waiting() {
		if b.checks[i].name == reply.Name {
			o := outcome{res: reply.Result, ms: reply.Ms, started: b.start, ended: time.Now(), stderr: b.watch(i).stderr, exit: reply.Exit}
			b.outcomes[i] = brokenScan(b.checks[i], o)
			b.out.finish(i)
			return
		}
	}
}

// timeOut marks each check whose limit passed by now timed out.
func (b *bundleRun) timeOut(now time.Time) {
	for _, i := range b.waiting() {
		if !b.limits[i].After(now) {
			cut := b.cuts[i]
			b.outcomes[i] = outcome{ms: ranMs(b.checks[i], b.start, true, cut), started: b.start, ended: now, stderr: b.watch(i).stderr, timedOut: true, cut: cut}
			b.out.finish(i)
		}
	}
}

// rerunLeft runs each check the process left with no result again alone,
// side by side, saying so first.
func (b *bundleRun) rerunLeft() {
	left := b.waiting()
	if text := b.stderr.text(); text != "" {
		fmt.Fprintf(os.Stderr, "fitness: the bundle %s wrote:\n%s\n", b.program, text)
	}
	if len(left) == 0 {
		return
	}
	var names []string
	for _, i := range left {
		names = append(names, b.checks[i].name)
	}
	fmt.Fprintf(os.Stderr, "fitness: the bundle process ended with no result for %s; running each alone\n", strings.Join(names, ", "))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, i := range left {
		wg.Go(func() {
			o := runOne(b.root, b.checks[i], b.ends, b.passthrough, b.env, b.watch(i))
			mu.Lock()
			b.outcomes[i] = o
			mu.Unlock()
			b.out.finish(i)
		})
	}
	wg.Wait()
}

// stopGroup ends a bundle process whose every check has an outcome: TERM
// to its group, then KILL after a grace period.
func stopGroup(pid int, waited chan error) {
	select {
	case err := <-waited:
		waited <- err
		return
	default:
	}
	killGroup(pid, syscall.SIGTERM)
	select {
	case err := <-waited:
		waited <- err
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	case <-time.After(2 * time.Second):
		killGroup(pid, syscall.SIGKILL)
	}
}

// lockedWriter holds a process's stderr, which its copier writes while
// the run may read it.
type lockedWriter struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write keeps p.
func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

// text is what was written so far, trimmed.
func (l *lockedWriter) text() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.TrimSpace(l.buf.String())
}
