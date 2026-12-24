package checkkit

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

// retryWaits are the pauses between tries of a call that may pass on a
// second try. A call runs at most once more than there are waits.
var retryWaits = []time.Duration{2 * time.Second, 5 * time.Second}

// transientText is output naming a failure that may pass on its own. It is
// a dropped or refused connection, or a server too busy to answer.
var transientText = []string{
	"could not connect to server", "failed to connect to", "connection refused",
	"connection reset", "connection timed out", "i/o timeout", "tls handshake timeout",
	"temporarily unavailable", "bad gateway", "service unavailable",
	"gateway timeout", "too many requests", "error connecting to",
	"unexpected eof", "client.timeout exceeded",
}

// transientStatus is an HTTP 5xx or 429 status as gh, git and go print it.
// Examples are "HTTP 500", "returned error: 502" and "status code: 503".
var transientStatus = regexp.MustCompile(`(http(/[0-9.]+)?|returned error:|status code:) (5[0-9][0-9]|429)\b`)

// Transient reports whether a failed call's output names a failure that may
// pass on its own. A 4xx answer or a failed login is never transient.
func Transient(output string) bool {
	low := strings.ToLower(output)
	return transientStatus.MatchString(low) || slices.ContainsFunc(transientText, func(s string) bool { return strings.Contains(low, s) })
}

// Retry runs try until it succeeds, fails for good, ctx ends or the waits
// run out. try reports whether its failure may pass on its own.
func Retry(ctx context.Context, what string, try func() (transient bool, err error)) error {
	return RetryAfter(ctx, what, retryWaits, try)
}

// RetryAfter is Retry with the caller's own waits between tries.
func RetryAfter(ctx context.Context, what string, waits []time.Duration, try func() (transient bool, err error)) error {
	transient, err := try()
	for _, wait := range waits {
		if err == nil || !transient || !pause(ctx, what, wait) {
			return err
		}
		transient, err = try()
	}
	return err
}

// pause says what failed and waits before the next try. It reports false
// when ctx ended first.
func pause(ctx context.Context, what string, wait time.Duration) bool {
	fmt.Fprintf(os.Stderr, "fitness: %s failed in a way that may pass, so it tries again in %s\n", what, wait)
	select {
	case <-ctx.Done():
		return false
	case <-time.After(wait):
		return true
	}
}
