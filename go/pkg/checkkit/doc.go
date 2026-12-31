// Package checkkit is the contract between the runner and a check binary: its
// JSON result, its exit codes and its Main.
//
// # Protocol
//
// The runner starts each check as `fitness-check-<name> --root <dir> [args]`
// in the repo root. The check prints one JSON Result on stdout and anything
// for people on stderr. It exits 0 when it passed, 1 when it found problems
// and 3 when it could not judge.
//
// `--describe` prints the check's Describe line, so the runner keeps no
// registry. It reports a protocol number, and a check that reports none
// speaks protocol 1. A check of another protocol stops the run, which names
// the command that reinstalls it.
//
// # Environment
//
// The runner sets these before it starts a check:
//
//	FITNESS_CHECK_NAME      the check's name
//	FITNESS_PROTOCOL        the protocol the runner speaks
//	FITNESS_ENABLED_CHECKS  each check in the run, one per line
//	FITNESS_STAGED_FILES    the staged paths, one per line
//	FITNESS_CHANGED_FILES   the paths a scoped run judges, one per line
//	FITNESS_SCOPE_FILE      a file listing what `--dir` or `--file` names
//	FITNESS_TRACKED_FILES   the shared list of tracked files
//	FITNESS_VIEWS_DIR       the shared code and comment views
//	FITNESS_PACKAGES        each package root, one per line
//	FITNESS_CTX_MESSAGE     the `--message` value a commit check judges
//
// Unset, FITNESS_CHANGED_FILES means the check judges every file.
//
// # A check that cannot judge
//
// A check that cannot judge reports info, which never fails a run. Causes are
// a panic, an error from Run, a failed start or output that is no JSON. A
// timeout fails, and so does a printed result whose ok is false.
//
// Helpers mark an environment error with Internal, which becomes info. Exec
// tells a tool that never started, or that a signal ended, from one that
// ran. NoVerdict covers a tool that failed without a finding, and SandboxText
// spots what a sandbox stopped.
//
// # Documents
//
// Every input a run judges is a document with a path, so one Files pattern
// decides which checks it reaches. A file has its own path, and the constants
// beside CommitMessagePath name every other input's. A target, such as
// BashCommandPath, reaches only a check whose pattern finds it alone.
//
// A target is also what puts a check in the Claude hook. One that declares
// BashCommandPath runs before each Bash command, and one that declares
// PostPath before each post to GitHub.
//
// A check reads a GitHub body or piped text through `--body-file` and reports
// it as one file. It never calls GitHub for that body. The GitHub commands
// fetch the body, run their checks on it and act on the findings.
//
// # Applicability
//
// Every check runs in every repo. Where it does not apply, it passes with
// filesChecked 0. Requires names what it needs beyond its documents. A run
// that lacks one, or does not know it, skips the check and says why.
package checkkit
