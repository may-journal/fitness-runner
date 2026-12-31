package requirements

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func Test1506_1(t *testing.T) {
	cases{
		{"1506.1.1 the hooks run the release the commit ran", func(t *testing.T) {
			t.Parallel()
			file := olderHooks(t, "0.0.1")
			out := commitWithHook(t)
			if !strings.Contains(fiFile(t, file), installOnly(t)+"/fitness claude-hook") || strings.Contains(fiFile(t, file), "fitness-0.0.1-") {
				t.Errorf("want the hooks on the newer release, got:\n%s\n%s", out, fiFile(t, file))
			}
			if again := commitWithHook(t); strings.Contains(again, file) {
				t.Errorf("want no word once the hooks run the newest release, got:\n%s", again)
			}
		}},
		{"1506.1.2 a release asked for by its exact version stays", func(t *testing.T) {
			t.Parallel()
			file := olderHooks(t, "0.0.2")
			asked := filepath.Dir(strings.Replace(installOnly(t), fitnessVersion(t), "0.0.2", 1))
			mustDo(t, os.MkdirAll(asked, 0o700))
			t.Cleanup(func() { _ = os.RemoveAll(asked) })
			mustDo(t, os.WriteFile(filepath.Join(asked, "requested"), nil, 0o600))
			before := fiFile(t, file)
			if commitWithHook(t); fiFile(t, file) != before {
				t.Errorf("want the asked for release to stay, got:\n%s", fiFile(t, file))
			}
		}},
	}.run(t)
}

func Test1506_2(t *testing.T) {
	cases{
		{"1506.2.1 an installed hook finds the released checks and shows the red ones", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", nil)
			write(t, repo, map[string]string{"notes.md": misspelledNote})
			out, code := installedHook(t, repo, editEvent(repo, "notes.md"))
			sees(t, out, code, 0, `"decision":"block"`, "fitness: cspell failed on notes.md")
			git(t, repo, "add", "notes.md")
			out, code = installedHook(t, repo, stopEvent(false))
			sees(t, out, code, 0, `"decision":"block"`, "[cspell] notes.md:1")
		}},
	}.run(t)
}

// olderHooks is a Claude Code settings file whose Fitness hooks run release
// version, as an install of that release left it.
func olderHooks(t *testing.T, version string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "settings.json")
	claudeSettings(t, file)
	mustDo(t, os.WriteFile(file, []byte(strings.ReplaceAll(fiFile(t, file), "fitness-"+fitnessVersion(t), "fitness-"+version)), 0o600))
	return file
}

// fitnessVersion is the candidate's version, as its cache folder names it.
func fitnessVersion(t *testing.T) string {
	t.Helper()
	return strings.Split(filepath.Base(filepath.Dir(installOnly(t))), "-")[1]
}

// commitWithHook runs the candidate's pre-commit hook in a clean repo and
// returns its output.
func commitWithHook(t *testing.T) string {
	t.Helper()
	cmd := exec.Command(filepath.Join(installOnly(t), "fitness"), "hook", "pre-commit")
	cmd.Dir, cmd.Env = example(t, "happyRepo", nil), userEnv()
	out, _ := cmd.CombinedOutput()
	return string(out)
}
