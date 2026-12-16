package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/actions"
)

func init() {
	register("record-tag-time", "Write the seconds from MERGED_AT, the merge, to TAGGED_AT, the tag, into the job summary for TAG, warning past 15 s.", nil, recordTagTime)
}

// tagBudget is how long a merged release PR may take to be tagged.
const tagBudget = 15 * time.Second

func recordTagTime(actions.Step, []string) error {
	merged, err := time.Parse(time.RFC3339, env("MERGED_AT"))
	if err != nil {
		return fmt.Errorf("MERGED_AT: %w", err)
	}
	unix, err := strconv.ParseInt(env("TAGGED_AT"), 10, 64)
	if err != nil {
		return fmt.Errorf("TAGGED_AT: %w", err)
	}
	took := time.Unix(unix, 0).Sub(merged).Round(time.Second)
	if took > tagBudget {
		actions.Warning(fmt.Sprintf("Tagging %s took %s from the merge, over %s.", env("TAG"), took, tagBudget))
	}
	return actions.Summary(fmt.Sprintf("### Tagged %s %d s after the merge", env("TAG"), int(took.Seconds())))
}
