package checkkit

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Outcome is what one tool run left behind. SpawnErr and Signaled tell a broken
// environment apart from a tool that ran and judged.
type Outcome struct {
	// Code is the exit code, or 1 when the process ended without one.
	Code int
	// Stdout is what the tool printed on standard output.
	Stdout string
	// Stderr is what the tool printed on standard error.
	Stderr string
	// SpawnErr says why the tool could not start, nil when it did.
	SpawnErr error
	// Signaled is true when a signal ended the tool.
	Signaled bool
	// Err is the error the run returned, nil on exit 0.
	Err error
}

// Exec runs cmd with stdout and stderr captured apart. A writer the caller
// already set on cmd.Stderr, such as os.Stderr for live output, still
// receives the stream.
func Exec(cmd *exec.Cmd) Outcome {
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = tee(cmd.Stderr, &stderr)
	o := outcome(timed(cmd))
	o.Stdout, o.Stderr = stdout.String(), stderr.String()
	return o
}

// ExecCombined runs cmd with stdout and stderr in one buffer, in the order
// the tool wrote them, and returns it as Stdout.
func ExecCombined(cmd *exec.Cmd) Outcome {
	var combined bytes.Buffer
	cmd.Stdout, cmd.Stderr = &combined, &combined
	o := outcome(timed(cmd))
	o.Stdout = combined.String()
	return o
}

// Call is one tool run a check made through Exec or ExecCombined: its
// command, wall time and processor time. The runner takes the calls' CPU
// out of the check's own, so a check is judged on its own work.
type Call struct {
	// Command is the tool's name and arguments, cut to commandRunes.
	Command string `json:"command"`
	// Ms is the call's wall time in milliseconds.
	Ms float64 `json:"ms"`
	// ProcessorMs is the processor time, user plus system, the tool and the
	// children it waited on spent, in milliseconds.
	ProcessorMs float64 `json:"cpuMs"`
}

// commandRunes caps a recorded command, since a tool given every file
// would fill the report with paths.
const commandRunes = 200

// calls holds every Call this process made, in the order they ended.
var calls struct {
	sync.Mutex
	list []Call
}

// timed runs cmd and records it as a Call.
func timed(cmd *exec.Cmd) error {
	start := time.Now()
	err := cmd.Run()
	c := Call{Command: commandOf(cmd), Ms: millis(time.Since(start))}
	if s := cmd.ProcessState; s != nil {
		c.ProcessorMs = millis(s.UserTime() + s.SystemTime())
	}
	calls.Lock()
	calls.list = append(calls.list, c)
	calls.Unlock()
	return err
}

// Calls lists every tool call this process made through Exec or
// ExecCombined, in the order they ended.
func Calls() []Call {
	calls.Lock()
	defer calls.Unlock()
	return append([]Call(nil), calls.list...)
}

// commandOf is cmd's program name and arguments, cut to commandRunes.
func commandOf(cmd *exec.Cmd) string {
	args := append([]string{filepath.Base(cmd.Path)}, cmd.Args[min(1, len(cmd.Args)):]...)
	line := []rune(strings.Join(args, " "))
	if len(line) <= commandRunes {
		return string(line)
	}
	return string(line[:commandRunes]) + "..."
}

// millis is d in milliseconds, to the microsecond.
func millis(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000
}

func tee(w io.Writer, buf *bytes.Buffer) io.Writer {
	if w == nil {
		return buf
	}
	return io.MultiWriter(w, buf)
}

// outcome classifies a finished run's error.
func outcome(err error) Outcome {
	o := Outcome{Err: err}
	if err == nil {
		return o
	}
	o.Code = 1
	if errors.Is(err, exec.ErrWaitDelay) {
		return o
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		o.SpawnErr = err
		return o
	}
	if exitErr.ExitCode() > 0 {
		o.Code = exitErr.ExitCode()
	} else {
		o.Signaled = true
	}
	return o
}

// EnvErr is the internal error for a run that never judged: the tool could
// not start, or a signal ended it. Nil when the tool ran to an exit code.
func (o Outcome) EnvErr(name string) error {
	switch {
	case o.SpawnErr != nil:
		return Internal(fmt.Errorf("%s could not start: %w", name, o.SpawnErr))
	case o.Signaled:
		return Internal(fmt.Errorf("%s was stopped by a signal: %w", name, o.Err))
	}
	return nil
}

// noVerdictLines caps how many of a tool's last output lines NoVerdict
// quotes; the last few name the cause.
const noVerdictLines = 5

// NoVerdict is the internal error for a tool that exited nonzero without a
// parseable finding, quoting its last output.
func NoVerdict(name string, code int, output string) error {
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	lines = lines[max(0, len(lines)-noVerdictLines):]
	if len(lines) == 0 {
		return Internal(fmt.Errorf("%s exited %d without a finding or any output", name, code))
	}
	return Internal(fmt.Errorf("%s exited %d without a finding: %s", name, code, strings.Join(lines, " | ")))
}

// sandboxText is output a tool prints when its sandbox, not the code, stopped it.
var sandboxText = []string{"dial tcp", "permission denied", "operation not permitted", "no required module"}

// SandboxText returns the first sandbox phrase in output, matched without
// case, or empty when there is none.
func SandboxText(output string) string {
	lower := strings.ToLower(output)
	for _, phrase := range sandboxText {
		if strings.Contains(lower, phrase) {
			return phrase
		}
	}
	return ""
}
