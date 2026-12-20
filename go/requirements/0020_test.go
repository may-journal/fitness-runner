package requirements

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func Test0020_1(t *testing.T) {
	cases{
		{"a Go module of three check programs, built for this platform and one other", func(t *testing.T) {
			t.Parallel()
			dir, out := buildBundles(t)
			for _, platform := range []string{platformBundles, otherBundles} {
				asset := "fitness-bundle-" + versionBundles + "-" + platform + ".tar"
				sees(t, out, 0, 0, "wrote "+filepath.Join(dir, asset)+" with 3 checks")
				archive, err := os.ReadFile(filepath.Join(dir, asset))
				mustDo(t, err)
				sum, err := os.ReadFile(filepath.Join(dir, asset+".sha256"))
				mustDo(t, err)
				if want := fmt.Sprintf("%x  %s\n", sha256.Sum256(archive), asset); string(sum) != want {
					t.Errorf("%s.sha256 = %q, want %q", asset, sum, want)
				}
				indexedBundles(t, dir, platform)
			}
		}},
	}.run(t)
}

func Test0020_2(t *testing.T) {
	cases{
		{"the fixture's bundle program, asked for one check by name, then for two in one run, each with its own arguments", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			program := programBundles(t, dir)
			repo := repoBundlesNamed(t)
			alone, code := execute(t, func() *exec.Cmd {
				return exec.Command(program, "check", "todo-free", "--root", repo)
			})
			sees(t, alone, code, 1, `"errors":["todo.md: holds a TODO"]`)
			pids := filepath.Join(t.TempDir(), "pids")
			request := `{"root": "` + repo + `", "checks": [{"name": "todo-free"}, {"name": "go-count", "args": ["--fast", "x"]}]}`
			var many string
			cmd := started(t, func() *exec.Cmd {
				cmd := exec.Command(program, "run")
				cmd.Stdin, cmd.Env = strings.NewReader(request), append(os.Environ(), "BUNDLE_PIDS="+pids)
				return cmd
			}, func(cmd *exec.Cmd) error {
				out, err := cmd.Output()
				many = string(out)
				return err
			})
			sees(t, many, cmd.ProcessState.ExitCode(), 0, `"errors":["todo.md: holds a TODO"]`, `"info":["args: --fast x"]`)
			absentText(t, many, "go-count counted")
			for _, reply := range []string{`{"name":"todo-free","exit":1,`, `{"name":"go-count","exit":0,`} {
				if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(reply)).MatchString(many) {
					t.Errorf("each reply must start its own line of stdout, but %s does not:\n%s", reply, many)
				}
			}
			oneProcessBundles(t, pids, many)
		}},
		{"the fixture's bundle program, running a check that reads a body from stdin beside another", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			request := `{"root": "` + repoBundlesNamed(t) + `", "checks": [{"name": "todo-free"}, {"name": "go-count", "args": ["--stdin"]}]}`
			cmd := exec.Command(programBundles(t, dir), "run")
			cmd.Stdin = strings.NewReader(request)
			many, err := cmd.Output()
			mustDo(t, err)
			sees(t, string(many), 0, 0, `"info":["stdin piped: false"]`)
		}},
	}.run(t)
}

func Test0020_3(t *testing.T) {
	cases{
		{"a repo naming a bundle from a private releases repo, and an empty cache", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			r := serveBundles(t, dir, false)
			repo, cache := repoBundlesNamed(t), t.TempDir()
			pids := filepath.Join(t.TempDir(), "pids")
			out, code := runBundles(t, repo, envBundles(r, cache, pids), checksBundles)
			sees(t, out, code, 1, "downloaded bundle acme/checks v1.2.3 with 3 checks", "todo.md: holds a TODO")
			oneProcessBundles(t, pids, out)
			again, code := runBundles(t, repo, envBundles(r, cache, pids), checksBundles)
			sees(t, again, code, 1, "todo.md: holds a TODO")
			absentText(t, again, "downloaded bundle")
			r.downloadedOnce(t)
			for _, check := range []string{"todo-free", "go-count", "crashes"} {
				alone, _ := runBundles(t, repo, envBundles(r, cache, pids), "--checks="+check)
				sameVerdictBundles(t, check, out, alone)
			}
		}},
		{"the same repo, and a bundle whose SHA-256 file does not match its archive", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			r := serveBundles(t, dir, true)
			out, _ := runBundles(t, repoBundlesNamed(t), envBundles(r, t.TempDir(), filepath.Join(t.TempDir(), "pids")), checksBundles)
			sees(t, out, 0, 0, "bundle acme/checks v1.2.3 did not install", "checksum mismatch for fitness-bundle-v1.2.3-"+platformBundles+".tar")
			absentText(t, out, "holds a TODO")
		}},
	}.run(t)
}

func Test0020_4(t *testing.T) {
	cases{
		{"a repo naming a bundle, one of whose checks leaves the process", func(t *testing.T) {
			t.Parallel()
			dir, _ := buildBundles(t)
			r := serveBundles(t, dir, false)
			env := envBundles(r, t.TempDir(), filepath.Join(t.TempDir(), "pids"), "BUNDLE_CRASH=1")
			out, code := runBundles(t, repoBundlesNamed(t), env, checksBundles)
			sees(t, out, code, 1, "the bundle process ended with no result for", "todo.md: holds a TODO", "check ended without a result (exit status 7)")
			if !strings.Contains(row(out, "crashes"), "info") {
				t.Errorf("the crashing check must run again alone and its row name the crash:\n%s", out)
			}
		}},
	}.run(t)
}
