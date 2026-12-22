// Command fitness-check-local-branch runs PR and Plan judgments locally.
//
// It judges the branch's open PR, the issues it closes and the Plans its commits
// name. The judgments are the GitHub Actions commands' own, and nothing is
// posted. A push judges each branch it updates.
//
// It skips a branch with no open PR, a detached HEAD, a deletion and a tag. It
// passes unread in pre-commit, in Actions and in a repo with no GitHub origin.
//
// A linked issue that GitHub answers as missing fails. A read that GitHub or git
// cannot answer is info, such as in a shallow clone.
package check

import _ "embed"

// Source is this file, whose package comment is the check's rule.
//
//go:embed doc.go
var Source []byte
