package prartifact

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/may-journal/fitness-runner/go/pkg/actions"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// apiError is a gh call GitHub answered with a failure.
type apiError struct {
	// status is the HTTP status, such as "404".
	status string
	// text is what gh printed about it.
	text string
	err  error
}

func (e *apiError) Error() string { return e.text }

func (e *apiError) Unwrap() error { return e.err }

// httpStatus matches the status gh ends a failed call's message with.
var httpStatus = regexp.MustCompile(`\(HTTP (\d{3})\)`)

// decoded runs gh api with args and decodes its answer into v. A payload that
// is not nil goes along as JSON.
func decoded(ctx context.Context, v, payload any, args ...string) error {
	input := ""
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		input, args = string(raw), append([]string{"--input", "-"}, args...)
	}
	out, err := gh(ctx, input, args...)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(out), v)
}

// pages reads every page of the list at path.
func pages[T any](ctx context.Context, path string, args ...string) ([]T, error) {
	out, err := gh(ctx, "", append([]string{"--paginate", path}, args...)...)
	if err != nil {
		return nil, err
	}
	return actions.Pages[T](out)
}

// gh runs gh api with args and input on its stdin, and returns its stdout. A
// failure that may pass is tried again, except a post, which could double.
func gh(ctx context.Context, input string, args ...string) (string, error) {
	again := !slices.Contains(args, "POST")
	var o checkkit.Outcome
	_ = checkkit.Retry(ctx, "a GitHub call", func() (bool, error) {
		cmd := exec.CommandContext(ctx, "gh", append([]string{"api"}, args...)...)
		cmd.Stdin = strings.NewReader(input)
		o = checkkit.Exec(cmd)
		return again && o.SpawnErr == nil && checkkit.Transient(o.Stderr), o.Err
	})
	return o.Stdout, failure(o, checkkit.GHErr(ctx, o))
}

// failure adds what gh printed to err, and the HTTP status when it names one.
func failure(o checkkit.Outcome, err error) error {
	text := strings.TrimSpace(o.Stderr)
	if err == nil || text == "" {
		return err
	}
	if m := httpStatus.FindStringSubmatch(text); m != nil {
		return &apiError{status: m[1], text: text, err: err}
	}
	return fmt.Errorf("%w: %s", err, text)
}

// refusal wraps err with ErrUnavailable when GitHub answered that this repo or
// token cannot use artifacts. A rate limit also answers 403, but it passes.
func refusal(err error) error {
	var answer *apiError
	if errors.As(err, &answer) && answer.refuses() {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return err
}

// refuses reports whether the answer is a refusal no later try would change.
func (e *apiError) refuses() bool {
	return slices.Contains([]string{"403", "404", "410"}, e.status) && !strings.Contains(strings.ToLower(e.text), "rate limit")
}
