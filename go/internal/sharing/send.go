package sharing

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// Offer is one lifted check on its way to the checks repo.
type Offer struct {
	Lifted
	Route Route
	// Settings names what the check still takes from its repo.
	Settings []string
	// Closest are the shared checks that read most like it.
	Closest []Match
	// entry is the changelog entry's path in the clone, or empty when the
	// checks repo keeps none.
	entry string
}

// changelogFolder holds one entry file per change, in a repo that has it.
const changelogFolder = "changelog"

// Prepare adds what the checks repo asks beside a new check: a changelog entry
// and a line in the config's packages.
func (o *Offer) Prepare(now time.Time) error {
	if info, err := os.Stat(filepath.Join(o.Clone, changelogFolder)); err == nil && info.IsDir() {
		o.entry = path.Join(changelogFolder, now.Format("2006-01-02-1504")+"-"+o.Name+".md")
		text := fmt.Sprintf("### %s\n\n> Every repo can run the `%s` check.\n\n- Feat: `%s` joins the shared checks.\n- Docs: its README says what it fails.\n- Build: it builds and runs beside the shared ones.\n", now.Format("2006.01.02.1504"), o.Name, o.Name)
		if err := o.add(o.entry, []byte(text)); err != nil {
			return err
		}
	}
	return o.listPackage()
}

// packageRe is a config line that lists one check's folder as a package.
var packageRe = regexp.MustCompile(`(?m)^(\s*)"(cmd/` + checkkit.BinPrefix + `[a-z0-9-]+)",?$`)

// listPackage adds the check's folder to the packages the config lists, in
// name order. A config that lists no check by name stays as it is.
func (o *Offer) listPackage() error {
	file := filepath.Join(o.Clone, conf.FileName)
	raw, err := os.ReadFile(file)
	if err != nil {
		return ignoreMissing(err)
	}
	return os.WriteFile(file, []byte(withPackage(string(raw), o.Folder)), 0o644)
}

// withPackage is config with folder listed before the first check that sorts
// after it, else after the last one.
func withPackage(config, folder string) string {
	listed := packageRe.FindAllStringSubmatchIndex(config, -1)
	if len(listed) == 0 {
		return config
	}
	for _, m := range listed {
		if config[m[4]:m[5]] > folder {
			return config[:m[0]] + config[m[2]:m[3]] + `"` + folder + "\",\n" + config[m[0]:]
		}
	}
	last := listed[len(listed)-1]
	closing := last[5] + 1 // past the last name's end quote
	return config[:closing] + ",\n" + config[last[2]:last[3]] + `"` + folder + `"` + config[closing:]
}

// ignoreMissing is err, or nil when it says a file does not exist.
func ignoreMissing(err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Leaks names each private word the offer would publish. A public source has
// none, and neither has a route only its members can read.
func (o *Offer) Leaks(tracked []string) ([]string, error) {
	if !o.Route.Source.Private || !o.Route.public() {
		return nil, nil
	}
	texts, err := o.Texts()
	if err != nil {
		return nil, err
	}
	texts["the Plan"], texts["the pull request"] = o.planBody(), o.pullBody("")
	known, err := git(context.Background(), o.Clone, "ls-tree", "-r", "--name-only", "HEAD")
	return Private{Repo: o.Route.Source.Name, Files: tracked, Known: strings.Split(known, "\n"), Public: o.Route.publicRepos()}.Leaks(texts), err
}

// branch is the branch the offer pushes to the fork.
func (o *Offer) branch() string {
	return "feat/share-" + o.Name
}

// title is the commit's and the pull request's title.
func (o *Offer) title() string {
	return "feat(" + o.Name + "): add the check to the shared ones"
}

// Send pushes the offer to the fork, and only there. It then opens the Plan
// and the draft pull request that closes it, and returns both addresses.
func (o *Offer) Send(ctx context.Context) (plan, pull string, err error) {
	if err := o.push(ctx); err != nil {
		return "", "", err
	}
	if plan, err = o.openPlan(ctx); err != nil {
		return "", "", fmt.Errorf("%s is on %s, but its Plan did not open: %w", o.branch(), o.Route.Fork.Name, err)
	}
	owner, _, _ := strings.Cut(o.Route.Fork.Name, "/")
	pull, err = gh(ctx, "pr", "create", "--draft", "--repo", o.Route.Checks.Name, "--base", o.Route.Checks.Branch,
		"--head", owner+":"+o.branch(), "--title", o.title(), "--body", o.pullBody(path.Base(plan)))
	if err != nil {
		return plan, "", fmt.Errorf("%s is on %s and its Plan is %s, but no pull request opened: %w", o.branch(), o.Route.Fork.Name, plan, err)
	}
	return plan, pull, nil
}

// push commits the offer in the clone and pushes it to a new branch of the
// fork. It never forces, so a branch already there stays as it is.
func (o *Offer) push(ctx context.Context) error {
	for _, args := range [][]string{
		{"checkout", "--quiet", "-b", o.branch()},
		{"add", "--all"},
		{"commit", "--quiet", "-m", o.title()},
	} {
		if _, err := git(ctx, o.Clone, args...); err != nil {
			return fmt.Errorf("nothing was sent: %w", err)
		}
	}
	if _, err := git(ctx, o.Clone, "push", "--quiet", remote(o.Route.Fork.Name), "HEAD:refs/heads/"+o.branch()); err != nil {
		return fmt.Errorf("nothing was sent; if %s already has a %s branch, finish or delete that one first: %w", o.Route.Fork.Name, o.branch(), err)
	}
	return nil
}

// openPlan opens the offer's Plan in the checks repo and returns its
// address. Only someone who may triage there can label it.
func (o *Offer) openPlan(ctx context.Context) (string, error) {
	args := []string{"issue", "create", "--repo", o.Route.Checks.Name, "--title", "[Plan] Every repo can run the " + o.Name + " check", "--body", o.planBody()}
	if o.Route.Checks.Can.Triage {
		args = append(args, "--label", "Plan")
	}
	return gh(ctx, args...)
}

// planBody is the Plan's text, in the shape of the Plan template.
func (o *Offer) planBody() string {
	steps := []string{"Add the `" + o.Name + "` check with its README and tests"}
	for _, taken := range o.Settings {
		steps = append(steps, "Make the "+quoteLast(taken)+" a setting any repo can change")
	}
	return "> Every repo can run the `" + o.Name + "` check.\n\n## Background\n\n" +
		o.Summary + " One repo runs this check as its own today. A draft pull request holds the code." + o.near() +
		"\n\n## What needs to happen\n\n- [ ] " + strings.Join(steps, "\n- [ ] ") + "\n"
}

// quoteLast is text with its last word as code.
func quoteLast(text string) string {
	at := strings.LastIndex(text, " ") + 1
	return text[:at] + "`" + text[at:] + "`"
}

// near is a sentence that names the closest shared checks, or nothing.
func (o *Offer) near() string {
	if len(o.Closest) == 0 {
		return ""
	}
	names := make([]string, len(o.Closest))
	for i, m := range o.Closest {
		names[i] = "`" + m.Name + "`"
	}
	return " The closest shared checks are " + strings.Join(names, " and ") + "."
}

// pullBody is the pull request's text, which closes the Plan of the number
// plan.
func (o *Offer) pullBody(plan string) string {
	body := "> Every repo can run the `" + o.Name + "` check.\n\n## Background\n\nCloses #" + plan + "\n\n" +
		o.Summary + " One repo runs this check as its own today, and it builds and passes its tests here." + o.near() + "\n"
	if o.entry != "" {
		body += "\n## Changelog\n\n- [Changelog entry](https://github.com/" + o.Route.Fork.Name + "/blob/" + o.branch() + "/" + o.entry + ")\n"
	}
	return body
}
