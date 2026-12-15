package requirements

import (
	"strings"
	"testing"
)

func Test0015_1(t *testing.T) {
	plan := func(t *testing.T) response { return issuePR(t, 11, planPR("- [x] Write the tests."), "Plan") }
	cases{
		{"a plain PR whose body says it stacks on #12, which GitHub holds in a stack without it", func(t *testing.T) {
			t.Parallel()
			body := strings.Replace(prPR(11), "This change is a test fixture.", "This change is a test fixture. It stacks on #12.", 1)
			out, code, rp := rerunPR(t, "test(app): add one file", body, plan(t), nativeStacks(12, 13))
			sees(t, out, code, 1, `"stacks on" in line 5 says this PR is stacked, but GitHub holds it in no native stack`)
			if !rp.called("gh", "repos/"+repoPR+"/stacks") {
				t.Errorf("want GitHub's stacks read for PR %s#1, got gh calls %q", repoPR, rp.calls("gh"))
			}
		}},
		{"a plain PR whose title says it is stacked", func(t *testing.T) {
			t.Parallel()
			out, code, _ := rerunPR(t, "test(app): add one stacked file", prPR(11), plan(t), nativeStacks(12, 13))
			sees(t, out, code, 1, `"stacked" in the title says this PR is stacked, but GitHub holds it in no native stack`)
		}},
		{"a PR whose body says it stacks on #12, which GitHub's stacks list holds above #12", func(t *testing.T) {
			t.Parallel()
			body := strings.Replace(prPR(11), "This change is a test fixture.", "This change is a test fixture. It stacks on #12.", 1)
			out, code, _ := rerunPR(t, "test(app): add one file", body, plan(t), nativeStacks(12, 1))
			sees(t, out, code, 0, "Passed.")
		}},
	}.run(t)
}

// nativeStacks is GitHub listing one open native stack holding prs, bottom
// first, as pr-native-stack reads it.
func nativeStacks(prs ...int) response {
	numbers := make([]string, len(prs))
	for i, n := range prs {
		numbers[i] = itoa(n)
	}
	return response{Match: []string{"repos/" + repoPR + "/stacks"}, Stdout: `{"number":3,"open":true,"prs":[` + strings.Join(numbers, ",") + "]}\n"}
}
