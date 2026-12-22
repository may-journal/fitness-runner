package requirements

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// attestRelease is the attest step's pin of GitHub's own action.
const attestRelease = "uses: actions/attest-build-provenance@4d101475d8b20a2381f78447822ac1eab6504dd8 # v4.2.2\n"

func Test0023_1(t *testing.T) {
	cases{
		{"the tag's release workflow", func(t *testing.T) {
			t.Parallel()
			release := workflowRelease(t, "release.yml")
			jobs := jobsCheckout(release)
			hasAll(t, "the workflow", release, "\npermissions: {}\njobs:\n")
			hasAll(t, "the attest job", jobs["attest"], "      attestations: write\n", "      id-token: write\n", attestRelease,
				"out/fitness-*.tar.gz\n", "out/fitness-install-*\n")
			for name, job := range jobs {
				if name != "attest" && signsAttest(job) {
					t.Errorf("only the attest job may sign, but job %q may too:\n%s", name, job)
				}
			}
		}},
		{"published files GitHub cannot prove the release workflow attested", func(t *testing.T) {
			t.Parallel()
			repo, assets := publishedRelease(t)
			refused := standIn(t, map[string][]response{"gh": {{Match: []string{"attestation verify"}, Stderr: "no attestations found for subject\n", Exit: 1}}})
			out, code := releaseToolRun(t, repo, append(servedRelease(t, assets, nil), refused.env...), "verify-published")
			sees(t, out, code, 1, "GitHub cannot prove "+repoPR+"'s release workflow attested published fitness-1.0.1-linux-arm64.tar.gz", "no attestations found")
			asked := "fitness-1.0.1-linux-arm64.tar.gz --repo " + repoPR + " --cert-identity-regex " + tagSigned(repoPR) + " --deny-self-hosted-runners"
			if !refused.called("gh", asked) {
				t.Errorf("the check must ask GitHub about the downloaded file, got gh calls %q", refused.calls("gh"))
			}
		}},
	}.run(t)
}

func Test0023_2(t *testing.T) {
	cases{
		{"a workflow running the Fitness action, and an installer GitHub cannot prove", func(t *testing.T) {
			t.Parallel()
			action := actionSteps(t)
			if count := attestCount(t, action, "      - uses: actions/attest-build-provenance@v4\n"); count != "1" {
				t.Fatalf("an attesting release must count its attest step, got %q", count)
			}
			verifyAttest(t, action, response{Match: []string{"attestation verify"}})
			verifyAttest(t, action, response{Match: []string{"attestation verify"}, Stderr: "no attestations found\n", Exit: 1})
		}},
		{"a workflow running the Fitness action, and an installer from a release before attestations", func(t *testing.T) {
			t.Parallel()
			action := actionSteps(t)
			if count := attestCount(t, action, "jobs: {}\n"); count != "0" {
				t.Fatalf("a release from before attestations must count none, got %q", count)
			}
			hasAll(t, "the verify step", stepCIFetch(t, action, "Verify the installer's attestation"), "if: ${{ steps.attests.outputs.count != '0' }}\n")
			hasAll(t, "the notice step", stepCIFetch(t, action, "Say the release predates attestations"), "if: ${{ steps.attests.outputs.count == '0' }}\n")
		}},
	}.run(t)
}

// actionSteps is the root action, which must read the release's workflow and
// verify the installer after the download and before making it runnable.
func actionSteps(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(ciFile("action.yml"))
	mustDo(t, err)
	action := string(raw)
	order := []string{"id: download\n", "id: workflow\n", "id: attests\n", "id: attested\n", "id: runnable\n"}
	for n := 1; n < len(order); n++ {
		if strings.Index(action, order[n-1]) > strings.Index(action, order[n]) {
			t.Fatalf("the action must run %q before %q", order[n-1], order[n])
		}
	}
	return action
}

// runStep runs the action's step called name with env while gh gives answers.
// It returns the output, the exit code and the gh stand-in.
func runStep(t *testing.T, action, name string, env []string, answers ...response) (string, int, replays) {
	t.Helper()
	_, script, _ := strings.Cut(stepCIFetch(t, action, name), "\n      run: ")
	rp := standIn(t, map[string][]response{"gh": answers})
	out, code := execute(t, func() *exec.Cmd {
		cmd := exec.Command("bash", "--noprofile", "--norc", "-e", "-o", "pipefail", "-c", strings.TrimSpace(script))
		cmd.Env = append(append(userEnv(), rp.env...), env...)
		return cmd
	})
	return out, code, rp
}

// attestCount runs the steps that read and count the attest steps of release
// v1.2.0, whose tag holds workflow, and gives the count they output.
func attestCount(t *testing.T, action, workflow string) string {
	t.Helper()
	temp := t.TempDir()
	output := filepath.Join(temp, "output")
	env := []string{"RUNNER_TEMP=" + temp, "TAG=v1.2.0", "REPO=may-journal/fitness-runner", "GITHUB_OUTPUT=" + output}
	out, code, _ := runStep(t, action, "Read the release's workflow", env,
		response{Match: []string{"api", "repos/may-journal/fitness-runner/contents/.github/workflows/release.yml?ref=v1.2.0"}, Stdout: workflow})
	sees(t, out, code, 0)
	out, code, _ = runStep(t, action, "Count the release workflow's attest steps", env)
	sees(t, out, code, 0)
	raw, err := os.ReadFile(output)
	mustDo(t, err)
	return strings.TrimSpace(strings.TrimPrefix(string(raw), "count="))
}

// signsAttest reports whether job may mint an OIDC token or write
// attestations.
func signsAttest(job string) bool {
	return strings.Contains(job, "id-token:") || strings.Contains(job, "attestations: write")
}

// verifyAttest runs the action's verify step while gh gives answer. The step
// must exit as gh does, once asked about the installer.
func verifyAttest(t *testing.T, action string, answer response) {
	t.Helper()
	temp := t.TempDir()
	out, code, rp := runStep(t, action, "Verify the installer's attestation", []string{"RUNNER_TEMP=" + temp, "REPO=may-journal/fitness-runner"}, answer)
	sees(t, out, code, answer.Exit)
	hasAll(t, "the gh call", strings.Join(rp.calls("gh"), "\n"),
		"attestation verify "+temp+"/fitness-install --repo may-journal/fitness-runner --cert-identity-regex "+tagSigned("may-journal/fitness-runner")+" --deny-self-hosted-runners")
}

// tagSigned is the only signer a check accepts: repo's release workflow run
// from a release tag.
func tagSigned(repo string) string {
	return `^https://github\.com/` + regexp.QuoteMeta(repo) + `/\.github/workflows/release\.yml@refs/tags/v`
}

func Test0023_3(t *testing.T) {
	cases{
		{"a workflow pinning another publisher's action by tag, then this repo's workflows and actions", func(t *testing.T) {
			t.Parallel()
			tagged := "    steps:\n      - uses: actions/checkout@v5\n      - uses: ./.github/actions/setup-go-cache\n" +
				"      - uses: may-journal/fitness-runner@v1\n      - uses: actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16 # v6.5.0\n"
			if got := unpinnedAttest(tagged); len(got) != 1 || got[0] != "actions/checkout@v5" {
				t.Errorf("want only the tag pin of another publisher's action refused, got %q", got)
			}
			files := yamlFiles(t, "../..")
			for _, file := range files {
				refusePinAttest(t, file)
			}
			if len(files) < 20 {
				t.Errorf("want the test to read every workflow and action, read %d", len(files))
			}
		}},
	}.run(t)
}

// refusePinAttest fails t for each action of another publisher that the
// workflow or action at file uses by tag.
func refusePinAttest(t *testing.T, file string) {
	t.Helper()
	raw, err := os.ReadFile(file)
	mustDo(t, err)
	for _, ref := range unpinnedAttest(string(raw)) {
		t.Errorf("%s uses %s; name a full commit SHA with the tag in a comment, such as actions/checkout@<sha> # v5.1.0", file, ref)
	}
}

// usesAttest is one `uses:` of a step or reusable workflow and what follows
// it on the line.
var usesAttest = regexp.MustCompile(`(?m)^\s*(?:-\s+)?uses:\s*(\S+)(.*)$`)

// pinnedAttest is a full commit SHA followed by its tag in a comment.
var pinnedAttest = regexp.MustCompile(`@[0-9a-f]{40}$`)

// unpinnedAttest is each action of another publisher that text uses without
// a full commit SHA and its tag in a comment. This repo's own actions and
// workflows count as its own, local or at a major tag.
func unpinnedAttest(text string) []string {
	var refs []string
	for _, m := range usesAttest.FindAllStringSubmatch(text, -1) {
		ref, rest := m[1], strings.TrimSpace(m[2])
		if ownAttest(ref) || pinnedAttest.MatchString(ref) && strings.HasPrefix(rest, "# v") {
			continue
		}
		refs = append(refs, ref)
	}
	return refs
}

// ownAttest reports whether ref names this repo's own action or workflow.
func ownAttest(ref string) bool {
	return strings.HasPrefix(ref, "./") || strings.HasPrefix(ref, "$/") || strings.HasPrefix(ref, "may-journal/fitness-runner/") ||
		strings.HasPrefix(ref, "may-journal/fitness-runner@")
}
