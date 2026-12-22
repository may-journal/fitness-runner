package release

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// WriteChecks rewrites every file Generated returns, so no one keeps the
// generated Go file by hand.
func (c Config) WriteChecks() error {
	files, err := c.Generated()
	if err != nil {
		return err
	}
	for path, body := range files {
		if err := os.WriteFile(filepath.Join(c.Root, filepath.FromSlash(path)), body, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Stale lists each generated file differing from what WriteChecks would
// write, with the total; an error means the generator cannot read something.
func (c Config) Stale() (stale []string, total int, err error) {
	files, err := c.Generated()
	if err != nil {
		return nil, 0, err
	}
	for _, path := range slices.Sorted(maps.Keys(files)) {
		differs, err := c.differs(path, files[path])
		if err != nil {
			return nil, 0, err
		}
		if differs {
			stale = append(stale, path)
		}
	}
	return stale, len(files), nil
}

// differs reports whether the file at path, relative to the root, holds
// other than want. A missing file differs; any other read error is returned.
func (c Config) differs(path string, want []byte) (bool, error) {
	got, err := os.ReadFile(filepath.Join(c.Root, filepath.FromSlash(path)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	return !bytes.Equal(got, want), nil
}

// Generated returns each file the generator writes, by repository path. That is
// usage.go, from the usage comments.
func (c Config) Generated() (map[string][]byte, error) {
	usage, err := c.usage()
	if err := errors.Join(c.onlyLocalBranch(), c.noPages(), err); err != nil {
		return nil, err
	}
	body, err := usageSource(usage)
	return map[string][]byte{usageFile: body}, err
}

// docsFolder once held the runner's help pages, relative to the repository root.
const docsFolder = "go/docs"

// noPages fails each Markdown file under docsFolder, since the help commands
// print doc comments.
func (c Config) noPages() error {
	var errs []error
	err := filepath.WalkDir(filepath.Join(c.Root, filepath.FromSlash(docsFolder)), func(file string, _ fs.DirEntry, err error) error {
		if err == nil && strings.EqualFold(filepath.Ext(file), ".md") {
			rel, _ := filepath.Rel(c.Root, file)
			errs = append(errs, fmt.Errorf("%s: delete this page; put each fact in the doc comment of the setting or command it describes, which `fitness docs` prints", filepath.ToSlash(rel)))
		}
		return err
	})
	if !errors.Is(err, fs.ErrNotExist) {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// localBranchFolder is the package of local-branch, the one check the
// engine runs itself, relative to the repository root.
const localBranchFolder = "go/cmd/fitness-check-local-branch"

// onlyLocalBranch fails any check package under go/cmd beside local-branch,
// which the engine would never link: each other check lives in
// fitness-checks.
func (c Config) onlyLocalBranch() error {
	dirs, err := filepath.Glob(filepath.Join(c.Root, "go", "cmd", "fitness-check-*"))
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		if rel := "go/cmd/" + filepath.Base(dir); rel != localBranchFolder {
			return fmt.Errorf("%s: the engine runs only local-branch; move this check to fitness-checks", rel)
		}
	}
	return nil
}

// Input reports whether a changed path can change the generator's verdict: a
// Go source or a file in go/docs.
func Input(path string) bool {
	return strings.HasSuffix(path, ".go") || strings.HasPrefix(path, docsFolder+"/")
}
