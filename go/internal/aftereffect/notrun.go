package aftereffect

import "strings"

// notRunSep joins the check a NotRun finding names to why it could not run.
const notRunSep = " could not run: "

// NotRun is the finding of check name when it gave no result, with reason,
// why it could not run.
func NotRun(name, reason string) string {
	if reason == "" {
		reason = "it printed no result"
	}
	return name + notRunSep + reason
}

// notRunCheck reads a NotRun finding back into its check and reason. A
// check's own findings never start with a bare check name and notRunSep.
func notRunCheck(finding string) (name, reason string, ok bool) {
	name, reason, ok = strings.Cut(finding, notRunSep)
	return name, reason, ok && name != "" && !strings.ContainsAny(name, " \n")
}

// NoneRan reports whether errs hold findings and each one says a check could
// not run, so nothing judged the text.
func NoneRan(errs []string) bool {
	for _, e := range errs {
		if _, _, ok := notRunCheck(e); !ok {
			return false
		}
	}
	return len(errs) > 0
}

// Partly rewords the NotRun findings in errs for a text other checks did
// judge. They then fail it closed as findings, and NoneRan no longer holds.
func Partly(errs []string) []string {
	out := make([]string, len(errs))
	for i, e := range errs {
		out[i] = e
		if name, reason, ok := notRunCheck(e); ok {
			out[i] = name + " gave no result: " + reason
		}
	}
	return out
}

// notRunList groups the NotRun findings in errs by reason, one line per
// reason naming every check it kept from running.
func notRunList(errs []string) []string {
	var reasons []string
	checks := map[string][]string{}
	for _, e := range errs {
		name, reason, ok := notRunCheck(e)
		if !ok {
			continue
		}
		if checks[reason] == nil {
			reasons = append(reasons, reason)
		}
		checks[reason] = append(checks[reason], name)
	}
	lines := make([]string, len(reasons))
	for i, reason := range reasons {
		lines[i] = strings.Join(checks[reason], ", ") + notRunSep + reason
	}
	return lines
}
