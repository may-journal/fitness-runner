// cspell:ignore autorelease
package requirements

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func Test0016_1(t *testing.T) {
	cases{
		{"a push that merges a release PR", func(t *testing.T) {
			t.Parallel()
			tag := jobsCheckout(workflowRelease(t, "ci.yml"))["tag-release"]
			hasAll(t, "the tag job", tag, "startsWith(github.event.head_commit.message, '"+mergedRelease+"')",
				"googleapis/release-please-action@", "skip-github-pull-request: true", "timeout-minutes: 2\n")
			for _, slow := range []string{"needs:", "setup-go", "actions/checkout@", "go run"} {
				if strings.Contains(tag, slow) {
					t.Errorf("the tag job must start at the merge and set up no Go, but holds %q:\n%s", slow, tag)
				}
			}
		}},
		{"a release tagged 7 s after its merge, then one tagged 20 s after", func(t *testing.T) {
			t.Parallel()
			merged := time.Date(2026, 12, 16, 19, 20, 30, 0, time.FixedZone("", -6*3600))
			for seconds, warns := range map[int]bool{7: false, 20: true} {
				run := runFitnessCI(t, ciStep{file: "ci.yml", command: "record-tag-time", env: []string{
					"TAG=v1.2.3", "MERGED_AT=" + merged.Format(time.RFC3339), "TAGGED_AT=" + itoa(int(merged.Unix())+seconds),
				}})
				sees(t, run.out, run.code, 0)
				sees(t, run.summary, 0, 0, "### Tagged v1.2.3 "+itoa(seconds)+" s after the merge")
				if strings.Contains(run.out, "::warning::") != warns {
					t.Errorf("a tag %d s after the merge warns = %v, want %v:\n%s", seconds, !warns, warns, run.out)
				}
			}
		}},
	}.run(t)
}

func Test0016_2(t *testing.T) {
	cases{
		{"any other push to main", func(t *testing.T) {
			t.Parallel()
			please := jobsCheckout(workflowRelease(t, "ci.yml"))["release-please"]
			hasAll(t, "the release-please job", please, "needs: fitness\n", "!startsWith(github.event.head_commit.message, '"+mergedRelease+"')")
		}},
	}.run(t)
}

func Test0016_3(t *testing.T) {
	cases{
		{"a release PR built from main and its change, then the squash commit its merge tags", func(t *testing.T) {
			t.Parallel()
			pr, merge := treesRelease(t)
			built := runStepRelease(t, "distribution.yml", "bundle", "Name the tree the build is of", pr, nil)
			tagged := runStepRelease(t, "release.yml", "release-build", "Name the tree the tag is of", merge, nil)
			if built.code != 0 || built.outputs == "" || built.outputs != tagged.outputs {
				t.Errorf("the tag must name the tree the release PR built, got %q and %q:\n%s", built.outputs, tagged.outputs, built.out)
			}
		}},
		{"a tag whose tree a passing release PR run kept beside expired and fork copies", func(t *testing.T) {
			t.Parallel()
			const find = "Find the release PR run that built this tree"
			lookup := "api repos/" + repoPR + "/actions/artifacts?name=fitness-release-abc123"
			run := runStepRelease(t, "release.yml", "release-build", find, t.TempDir(), []response{{Match: []string{lookup}, Stdout: "run=42\n"}}, "TREE=abc123")
			sees(t, run.out, run.code, 0)
			if !run.rp.called("gh", lookup) || run.outputs != "run=42\n" {
				t.Errorf("the tag must look up the files kept for its tree, got gh calls %q and output %q", run.rp.calls("gh"), run.outputs)
			}
			kept := `{"artifacts":[` + keptRelease(40, false, 9, "release-please--branches--main") + `,` +
				keptRelease(41, true, 1, "release-please--branches--main") + `,` + keptRelease(43, false, 1, "feature") + `,` +
				keptRelease(42, false, 1, "release-please--branches--main") + `]}`
			if got := jqRelease(t, stepRelease(t, "release.yml", "release-build", find), kept); got != "run=42\n" {
				t.Errorf("the lookup must name this repo's release PR run whose files have not expired, got %q", got)
			}
		}},
		{"the tag's release workflow, and the files it publishes", func(t *testing.T) {
			t.Parallel()
			release := workflowRelease(t, "release.yml")
			for _, build := range []string{"distribution.yml", "build-release-bundle", "goreleaser-bundles", "goreleaser-tools"} {
				if strings.Contains(release, build) {
					t.Errorf("the tag must publish the release PR's files without building, but its workflow holds %q", build)
				}
			}
			download := stepRelease(t, "release.yml", "release-build", "Download the files the release PR built and tested")
			hasAll(t, "the download", download, "name: fitness-release-${{ steps.tree.outputs.sha }}", "run-id: ${{ steps.build.outputs.run }}", "path: out")
			publish, err := os.ReadFile("../../.goreleaser-publish.yml")
			mustDo(t, err)
			hasAll(t, "the publish config", string(publish), "builds:\n  - skip: true", "glob: 'out/fitness-{{ .Version }}-*.tar.gz'", "glob: 'out/fitness-install-{{ .Version }}-*'")
		}},
	}.run(t)
}

func Test0016_4(t *testing.T) {
	t.Run("0016.4.1 a release PR's CI, whose kept files wait on smoke and every shard", func(t *testing.T) {
		t.Parallel()
		jobs := jobsCheckout(workflowRelease(t, "distribution.yml"))
		hasAll(t, "the bundle job", jobs["bundle"], "SNAPSHOT: true\n", "RELEASE_PR: ${{ startsWith(github.head_ref, 'release-please--') }}")
		hasAll(t, "the keep job", jobs["keep"], "needs: [bundle, smoke, requirements]\n", "if: ${{ startsWith(github.head_ref, 'release-please--') }}",
			"name: fitness-release-${{ needs.bundle.outputs.tree }}")
	})
	t.Run("0016.4.1 a release PR's bundle build, and GitHub fails the release index read", func(t *testing.T) {
		t.Parallel()
		run := runFitnessCI(t, ciStep{file: "distribution.yml", command: "build-release-bundle", env: []string{"SNAPSHOT=true", "RELEASE_PR=true"},
			files: map[string]string{embeddedPlaceholder: `{"format": 0}`},
			saved: map[string][]response{
				"curl":       {{Match: []string{"fitness-check-index/index.json"}, Stderr: "curl: (22) The requested URL returned error: 504\n", Exit: 22}},
				"goreleaser": {{Match: []string{"release"}}},
			}})
		sees(t, run.out, run.code, 1, "Could not embed the release index, so the release PR build, which its tag publishes, stops")
		if run.rp.called("goreleaser") {
			t.Errorf("a release PR must not build without the release index, got %q", run.rp.calls("goreleaser"))
		}
	})
	t.Run("0016.4.2 main moves under an open release PR, one already holding main, and one GitHub cannot update", func(t *testing.T) {
		t.Parallel()
		list := response{Match: []string{"pr list --state open --label autorelease: pending"}, Stdout: `[{"number":23}]` + "\n"}
		update := "api -X PUT repos/" + repoPR + "/pulls/23/update-branch"
		for _, c := range []struct {
			answer response
			want   string
		}{
			{response{Match: []string{update}, Stdout: "{}\n"}, "::notice::Brought main into release PR #23"},
			{response{Match: []string{update}, Stderr: "gh: There are no new commits on the base branch. (HTTP 422)\n", Exit: 1}, "::notice::Release PR #23 already holds main."},
			{response{Match: []string{update}, Stderr: "gh: merge conflict between base and head (HTTP 422)\n", Exit: 1},
				"::warning::Could not bring main into release PR #23, so its tag will find no build of its tree: gh: merge conflict"},
		} {
			run := runFitnessCI(t, ciStep{file: "ci.yml", command: "update-release-branch", saved: map[string][]response{"gh": {list, c.answer}}})
			sees(t, run.out, run.code, 0, c.want)
			if !run.rp.called("gh", update) {
				t.Errorf("main must merge into the release PR, got gh calls %q", run.rp.calls("gh"))
			}
		}
	})
}

func Test0016_5(t *testing.T) {
	cases{
		{"a tag whose tree no passing release PR run kept", func(t *testing.T) {
			t.Parallel()
			const why = "Say why the tag publishes nothing"
			hasAll(t, "the explaining step", stepRelease(t, "release.yml", "release-build", why), "if: ${{ failure() && steps.build.outputs.run == '' }}")
			lookup := stepRelease(t, "release.yml", "release-build", "Find the release PR run that built this tree")
			for _, body := range []string{`{"artifacts":[]}`, `{"artifacts":[` + keptRelease(41, true, 1, "release-please--branches--main") + `]}`} {
				if got := jqRelease(t, lookup, body); got != "run=\n" {
					t.Errorf("with no kept files the lookup must name no run, got %q", got)
				}
			}
			run := runStepRelease(t, "release.yml", "release-build", why, t.TempDir(), nil, "TREE=abc123")
			sees(t, run.out, run.code, 0, "::error::No passing release PR run kept files for tree abc123, so the tag publishes nothing.")
		}},
	}.run(t)
}

// keptRelease is one artifact as the artifacts API lists it. Its run is on
// branch of repository head, and this repo is 1.
func keptRelease(run int, expired bool, head int, branch string) string {
	return fmt.Sprintf(`{"expired":%t,"workflow_run":{"id":%d,"repository_id":1,"head_repository_id":%d,"head_branch":%q}}`, expired, run, head, branch)
}

// treesRelease is a release PR's merge ref and the squash commit its merge
// makes: two repos with the same files and different commits.
func treesRelease(t *testing.T) (pr, merge string) {
	t.Helper()
	files := map[string]string{"version.txt": "1.2.3\n", "README.md": "# app\n"}
	pr, merge = t.TempDir(), t.TempDir()
	commit(t, pr, files, "Merge 4f1c into 9a2b")
	commit(t, merge, files, mergedRelease+"1.2.3 (#23)")
	return pr, merge
}
