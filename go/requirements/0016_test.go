package requirements

import (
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
