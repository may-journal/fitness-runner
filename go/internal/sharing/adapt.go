package sharing

import (
	_ "embed"
	"go/format"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/conf"
)

// programFolder is the checks repo's package that runs each of its checks. A
// repo without one takes a check as it is.
const programFolder = "internal/program"

// programName is what a check calls that package, since its own code may
// already declare a program.
const programName = "sharedProgram"

// docFile embeds a shared check's README, which --describe summarizes.
const docFile = "doc.go"

//go:embed doc.go.tmpl
var sharedDoc string

var (
	// mainRe is the call that runs a repo's own check, whose variable is group 1.
	mainRe = regexp.MustCompile(`\bcheck\.Main\((\w+)\)`)
	// sdkRe is the line that imports the check SDK.
	sdkRe = regexp.MustCompile(`(?m)^\t"github\.com/` + regexp.QuoteMeta(conf.DefaultReleaseRepo) + `/go/check"$`)
	// moduleRe is a go.mod's own name, as group 1. Every go.mod has one.
	moduleRe = regexp.MustCompile(`(?m)^module (\S+)`)
)

// adapt makes the copied check run as the checks repo's others do: its
// program package runs it, and a doc.go embeds its README.
func (l *Lifted) adapt() error {
	if !l.has(programFolder) || l.has(l.Folder+"/"+docFile) {
		return nil
	}
	source, err := l.read(l.Folder + "/main.go")
	if err != nil || !adaptable(source) {
		return err
	}
	return l.rewrite(source)
}

// adaptable reports whether source runs its check the way the SDK's docs show.
func adaptable(source string) bool {
	return mainRe.MatchString(source) && sdkRe.MatchString(source)
}

// rewrite writes main.go from source, run by the checks repo's program
// package, and the doc.go it reads its README from.
func (l *Lifted) rewrite(source string) error {
	mod, err := l.read("go.mod")
	if err != nil {
		return err
	}
	module := moduleRe.FindStringSubmatch(mod)[1]
	source = mainRe.ReplaceAllString(source, programName+".Main(docSource, $1.Shared())")
	source = sdkRe.ReplaceAllString(source, "$0\n\t"+programName+" \""+module+"/"+programFolder+"\"")
	text, err := format.Source([]byte(source))
	if err != nil {
		return err
	}
	if err := os.WriteFile(l.full(l.Folder+"/main.go"), text, 0o644); err != nil {
		return err
	}
	return l.add(l.Folder+"/"+docFile, []byte(strings.ReplaceAll(sharedDoc, "NAME", l.Name)))
}

// full is the path of a file or folder of the clone, given relative to it.
func (l *Lifted) full(name string) string {
	return filepath.Join(l.Clone, filepath.FromSlash(name))
}

// has reports whether the clone holds a file or folder.
func (l *Lifted) has(name string) bool {
	_, err := os.Stat(l.full(name))
	return err == nil
}

// read is the text of one file of the clone.
func (l *Lifted) read(name string) (string, error) {
	raw, err := os.ReadFile(l.full(name))
	return string(raw), err
}
