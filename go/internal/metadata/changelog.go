package metadata

import (
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/internal/aftereffect"
	"github.com/may-journal/fitness-runner/go/pkg/changelog"
	"github.com/may-journal/fitness-runner/go/pkg/par"
)

// changelogErrors holds a PR to one changelog/ entry file, which its
// description links instead of copying. A PR that adds none, such as a
// release PR, is not judged here, and CHANGELOG.md is no part of it.
func changelogErrors(t target, gh aftereffect.Client) []string {
	files, err := entryFiles(t, gh)
	if err != nil {
		return []string{readFailure(fmt.Sprintf("cannot read the %s/ files of PR #%d: %v; check gh authentication and network access, then retry", changelog.EntryDir, t.Number, err), err)}
	}
	errs := releasedErrors(files, gh)
	added, err := ownEntries(addedEntries(files), t, gh)
	if err != nil {
		return append(errs, readFailure(fmt.Sprintf("cannot read the open PRs that PR #%d stacks on: %v; check gh authentication and network access, then retry", t.Number, err), err))
	}
	return append(errs, oneEntryErrors(added, t.Body)...)
}

// ownEntries drops the entry files a lower PR in the stack adds, which
// GitHub lists as this PR's while both share a base. It reads every lower PR side by side.
func ownEntries(added []aftereffect.FileChange, t target, gh aftereffect.Client) ([]aftereffect.FileChange, error) {
	if len(added) == 0 {
		return added, nil
	}
	lower, err := lowerPRs(t, gh)
	if err != nil {
		return added, err
	}
	read, err := par.MapErr(context.Background(), len(lower), len(lower), func(_ context.Context, i int) ([]aftereffect.FileChange, error) {
		return lowerEntryFiles(lower[i], t, gh)
	})
	for _, files := range read {
		theirs := addedEntries(files)
		added = slices.DeleteFunc(added, func(f aftereffect.FileChange) bool {
			return slices.ContainsFunc(theirs, func(o aftereffect.FileChange) bool { return o.Filename == f.Filename })
		})
	}
	return added, err
}

// lowerEntryFiles are the entry files the lower PR h changes: from git at its
// head commit for a local branch, else from GitHub.
func lowerEntryFiles(h aftereffect.PRHead, t target, gh aftereffect.Client) ([]aftereffect.FileChange, error) {
	if t.EntryFilesAt != nil {
		return t.EntryFilesAt(h.SHA)
	}
	return gh.DirFiles(h.Number, changelog.EntryDir)
}

// lowerPRs are the other open PRs whose head commit is one of this PR's
// commits: the PRs it stacks on. The commits say so, never the description.
func lowerPRs(t target, gh aftereffect.Client) ([]aftereffect.PRHead, error) {
	commits, err := prCommits(t, gh)
	if err != nil {
		return nil, err
	}
	heads, err := gh.OpenHeads()
	if err != nil {
		return nil, err
	}
	var lower []aftereffect.PRHead
	for _, h := range withoutTwins(heads, t.Number) {
		if slices.Contains(commits, h.SHA) {
			lower = append(lower, h)
		}
	}
	return lower, nil
}

// withoutTwins drops PR n and each open PR that ends on n's head commit.
// Such a twin is the same work, not a lower PR.
func withoutTwins(heads []aftereffect.PRHead, n int) []aftereffect.PRHead {
	own := slices.IndexFunc(heads, func(h aftereffect.PRHead) bool { return h.Number == n })
	if own < 0 {
		return heads
	}
	sha := heads[own].SHA
	return slices.DeleteFunc(slices.Clone(heads), func(h aftereffect.PRHead) bool { return h.SHA == sha })
}

// prCommits is the local branch's commits when branch-check supplied them,
// else the PR's as GitHub holds them.
func prCommits(t target, gh aftereffect.Client) ([]string, error) {
	if t.Commits != nil {
		return *t.Commits, nil
	}
	return gh.PRCommits(t.Number)
}

// releasedErrors fails each entry file the PR edits or deletes that the newest
// release's tag already holds, since its notes are published.
func releasedErrors(files []aftereffect.FileChange, gh aftereffect.Client) []string {
	changed := editedEntries(files)
	if len(changed) == 0 {
		return nil
	}
	tag, released, err := gh.ReleasedFiles(changelog.EntryDir)
	if err != nil {
		return []string{readFailure(fmt.Sprintf("cannot read the newest release's %s/ files: %v; check gh authentication and network access, then retry", changelog.EntryDir, err), err)}
	}
	return shippedErrors(changed, released, tag)
}

// shippedErrors names each changed entry file that release tag holds.
func shippedErrors(changed, released []string, tag string) []string {
	var errs []string
	for _, p := range changed {
		if slices.Contains(released, p) {
			errs = append(errs, changelog.ReleasedEditError(p, tag))
		}
	}
	return errs
}

// editedEntries are the entry files among files that the PR edits or
// deletes rather than adds. An edit that only drops front matter leaves
// the published notes as they were, so it is not among them.
func editedEntries(files []aftereffect.FileChange) []string {
	var changed []string
	for _, f := range files {
		if f.Status != "added" && !changelog.DropsOnlyFrontMatter(f.Patch) {
			changed = append(changed, f.Filename)
		}
	}
	return changed
}

// oneEntryErrors passes at most one new entry file, which the description
// links and does not copy, and names the extras. Editing or deleting an
// entry file still pending on the base amends that entry, so it needs no
// new one.
func oneEntryErrors(added []aftereffect.FileChange, body string) []string {
	switch {
	case len(added) > 1:
		return []string{extraEntriesError(added)}
	case len(added) == 1:
		return addedEntryErrors(added[0], body)
	}
	return nil
}

// extraEntriesError names the entry file to keep and the ones to fold into it.
func extraEntriesError(added []aftereffect.FileChange) string {
	var names []string
	for _, f := range added {
		names = append(names, f.Filename)
	}
	return fmt.Sprintf("this PR adds %d changelog entries; keep %s and move the bullets of %s into it",
		len(names), names[0], strings.Join(names[1:], ", "))
}

// addedEntries are the entry files among a PR's changed files that it adds.
func addedEntries(files []aftereffect.FileChange) []aftereffect.FileChange {
	var added []aftereffect.FileChange
	for _, f := range files {
		if f.Status == "added" {
			added = append(added, f)
		}
	}
	return added
}

// addedEntryErrors fails an entry file whose name lacks its heading's date or
// whose description neither links it nor copies its bullets.
func addedEntryErrors(f aftereffect.FileChange, body string) []string {
	var errs []string
	if msg := changelog.NameError(f.Filename, changelog.AddedText(f.Patch)); msg != "" {
		errs = append(errs, msg)
	}
	links := changelog.EntryLinks(body)
	if !slices.Contains(links, f.Filename) {
		fix := fmt.Sprintf("link the entry this PR adds in ## Changelog: [Changelog entry](…/%s)", f.Filename)
		if len(links) == 0 {
			errs = append(errs, "PR description has no "+changelog.EntryDir+"/ entry link; "+fix)
		} else {
			errs = append(errs, fmt.Sprintf("PR description links %s; %s", links[0], fix))
		}
	}
	return append(errs, copyErrors(f.Filename, changelog.ReadDiff(f.Patch).Bullets, body)...)
}

// entryFiles is the local branch's entry files when branch-check supplied
// them, else the PR's as GitHub holds them, keeping only entry files.
func entryFiles(t target, gh aftereffect.Client) ([]aftereffect.FileChange, error) {
	files := t.EntryFiles
	if files == nil {
		read, err := gh.DirFiles(t.Number, changelog.EntryDir)
		if err != nil {
			return nil, err
		}
		files = &read
	}
	return slices.DeleteFunc(slices.Clone(*files), func(f aftereffect.FileChange) bool {
		return !changelog.IsEntryPath(f.Filename)
	}), nil
}

// copyErrors fails a description that repeats a bullet the PR adds to file;
// the description links the entry instead.
func copyErrors(file string, bullets []string, body string) []string {
	text := strings.Join(strings.Fields(body), " ")
	var errs []string
	for _, bullet := range bullets {
		if line := strings.Join(strings.Fields(bullet), " "); strings.Contains(text, line) {
			errs = append(errs, fmt.Sprintf("PR description copies the %s line %q; link the entry instead", file, line))
		}
	}
	return errs
}

// branchEntryFiles are the entry files the local tip changes against the PR's
// base commit, with the status and diff GitHub will show. It diffs them side by side.
func branchEntryFiles(ctx context.Context, root, tip string, pr *branchPR) ([]aftereffect.FileChange, error) {
	span, lines, err := entryLines(ctx, root, tip, pr)
	if err != nil {
		return nil, err
	}
	found, err := par.MapErr(ctx, len(lines), len(lines), func(ctx context.Context, i int) (*aftereffect.FileChange, error) {
		return entryChange(ctx, root, span, lines[i])
	})
	if err != nil {
		return nil, err
	}
	var files []aftereffect.FileChange
	for _, f := range found {
		if f != nil {
			files = append(files, *f)
		}
	}
	return files, nil
}

// branchEntryNames are the entry files head changes against the PR's base
// commit, with their status but no diff.
func branchEntryNames(ctx context.Context, root, head string, pr *branchPR) ([]aftereffect.FileChange, error) {
	_, lines, err := entryLines(ctx, root, head, pr)
	var files []aftereffect.FileChange
	for _, line := range lines {
		if code, name, ok := strings.Cut(line, "\t"); ok && changelog.IsEntryPath(name) {
			files = append(files, aftereffect.FileChange{Filename: name, Status: gitStatus(code)})
		}
	}
	return files, err
}

// entryLines are git's --name-status lines for the changelog folder from the
// PR's base commit to tip, and the span they cover.
func entryLines(ctx context.Context, root, tip string, pr *branchPR) (string, []string, error) {
	span := pr.BaseSHA + "..." + tip
	out, err := exec.CommandContext(ctx, "git", "-C", root, "diff", "--name-status", "--no-renames", span, "--", changelog.EntryDir).Output()
	if err != nil {
		return span, nil, fmt.Errorf("cannot list %s/ changes from base commit %s: %w", changelog.EntryDir, pr.BaseSHA, err)
	}
	return span, strings.Split(strings.TrimSpace(string(out)), "\n"), nil
}

// branchCommits are the commits the local tip holds past the PR's base
// commit.
func branchCommits(ctx context.Context, root, tip string, pr *branchPR) ([]string, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", root, "rev-list", pr.BaseSHA+".."+tip, "--").Output()
	if err != nil {
		return nil, fmt.Errorf("cannot list the commits from base commit %s: %w", pr.BaseSHA, err)
	}
	return strings.Fields(string(out)), nil
}

// entryChange is the entry file one --name-status line names, with its
// diff over span, or nil when the line names no entry file.
func entryChange(ctx context.Context, root, span, line string) (*aftereffect.FileChange, error) {
	code, name, ok := strings.Cut(line, "\t")
	if !ok || !changelog.IsEntryPath(name) {
		return nil, nil
	}
	patch, err := exec.CommandContext(ctx, "git", "-C", root, "diff", span, "--", name).Output()
	if err != nil {
		return nil, fmt.Errorf("cannot diff %s over %s: %w", name, span, err)
	}
	return &aftereffect.FileChange{Filename: name, Status: gitStatus(code), Patch: string(patch)}, nil
}

// gitStatus is the GitHub file status for git's --name-status code.
func gitStatus(code string) string {
	if status, ok := map[string]string{"A": "added", "D": "removed"}[code]; ok {
		return status
	}
	return "modified"
}
