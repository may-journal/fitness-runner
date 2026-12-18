package requirements

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func Test0018_1(t *testing.T) {
	t.Run("0018.1.1 a fitness repo, a session transcript, and a block Claude fixed", func(t *testing.T) {
		t.Parallel()
		repo, cache := example(t, "happyRepo", nil), t.TempDir()
		lines := blockedSession(t, repo, cache, filepath.Join(t.TempDir(), "session.jsonl"))
		pricedBlock(t, lines[0])
		pricedSession(t, lines[4], tokens{108, 21, 3901, 113})
	})
	t.Run("0018.1.2 a fitness repo, and a session whose transcript is unreadable", func(t *testing.T) {
		t.Parallel()
		repo, cache := example(t, "happyRepo", nil), t.TempDir()
		write(t, repo, map[string]string{"notes.md": "A short note.\n"})
		sessionHook(t, repo, cache, editEvent(repo, "notes.md"), "s2", "")
		out, code := sessionHook(t, repo, cache, map[string]any{"hook_event_name": "SessionEnd"}, "s2", t.TempDir())
		silentPass(t, out, code)
		lines := strings.Split(strings.TrimSpace(fiFile(t, filepath.Join(cache, "claude-hooks.jsonl"))), "\n")
		total := lines[len(lines)-1]
		if strings.Contains(total, `"tokens"`) || strings.Contains(total, `"wallMs"`) || !strings.Contains(total, `"hookMs"`) {
			t.Errorf("an unreadable transcript must leave out the transcript's fields and keep the hook's:\n%s", total)
		}
	})
	t.Run("0018.1.3 a fitness repo, and a stop another hook blocked", func(t *testing.T) {
		t.Parallel()
		repo, cache := example(t, "happyRepo", nil), t.TempDir()
		write(t, repo, map[string]string{"notes.md": "A short note.\n"})
		sessionHook(t, repo, cache, editEvent(repo, "notes.md"), "s3", "")
		out, code := sessionHook(t, repo, cache, stopEvent(true), "s3", "")
		silentPass(t, out, code)
		if log := fiFile(t, filepath.Join(cache, "claude-hooks.jsonl")); strings.Contains(log, `"event":"Stop"`) {
			t.Errorf("a stop fitness never blocked must log no run when it comes again:\n%s", log)
		}
	})
	t.Run("0018.1.4 a fitness repo, and a stop blocked before an edit block is fixed", func(t *testing.T) {
		t.Parallel()
		repo, cache, transcript := example(t, "happyRepo", nil), t.TempDir(), filepath.Join(t.TempDir(), "session.jsonl")
		appendTranscript(t, transcript, map[string]any{"type": "user", "timestamp": time.Now().UTC(), "message": map[string]any{"role": "user", "content": "Fix the notes."}})
		write(t, repo, map[string]string{"notes.md": misspelledNote})
		sessionHook(t, repo, cache, editEvent(repo, "notes.md"), "s4", transcript)
		addReply(t, transcript, time.Now().UTC(), "m1", tokens{3, 0, 0, 3}, "")
		sessionHook(t, repo, cache, stopEvent(false), "s4", transcript)
		addReply(t, transcript, time.Now().UTC(), "m2", tokens{7, 0, 0, 7}, "")
		out, code := sessionHook(t, repo, cache, map[string]any{"hook_event_name": "SessionEnd"}, "s4", transcript)
		silentPass(t, out, code)
		lines := strings.Split(strings.TrimSpace(fiFile(t, filepath.Join(cache, "claude-hooks.jsonl"))), "\n")
		splitFixes(t, lines[len(lines)-1], tokens{3, 0, 0, 3}, tokens{7, 0, 0, 7})
	})
}

// blockedSession runs a session with a wait, a red note and its fix, and
// returns the five log lines.
func blockedSession(t *testing.T, repo, cache, transcript string) []string {
	t.Helper()
	start := time.Now().UTC().Add(-time.Minute)
	appendTranscript(t, transcript, map[string]any{"type": "user", "timestamp": start.Add(-30 * time.Second), "message": map[string]any{"role": "user", "content": "Fix the notes."}})
	addReply(t, transcript, start, "m1", tokens{100, 20, 3000, 40}, "gh pr checks 7 --watch")
	addReply(t, transcript, start.Add(10*time.Second), "m0", tokens{}, "gh run watch 5")
	addResult(t, transcript, start.Add(20*time.Second), "m0")
	addResult(t, transcript, start.Add(30*time.Second), "m1")
	write(t, repo, map[string]string{"notes.md": misspelledNote})
	sessionHook(t, repo, cache, editEvent(repo, "notes.md"), "s1", transcript)
	for _, use := range []tokens{{5, 0, 900, 10}, {5, 0, 900, 70}} {
		addReply(t, transcript, time.Now().UTC(), "m2", use, "")
	}
	write(t, repo, map[string]string{"notes.md": "A short note.\n"})
	fixed := editEvent(repo, "notes.md")
	fixed["tool_name"] = "Edit"
	sessionHook(t, repo, cache, fixed, "s1", transcript)
	write(t, repo, map[string]string{"stop.md": misspelledNote})
	sessionHook(t, repo, cache, stopEvent(false), "s1", transcript)
	addReply(t, transcript, time.Now().UTC(), "m4", tokens{2, 0, 0, 2}, "")
	sessionHook(t, repo, cache, stopEvent(true), "s1", transcript)
	addReply(t, transcript, time.Now().UTC(), "m3", tokens{1, 1, 1, 1}, "")
	out, code := sessionHook(t, repo, cache, map[string]any{"hook_event_name": "SessionEnd"}, "s1", transcript)
	silentPass(t, out, code)
	lines := strings.Split(strings.TrimSpace(fiFile(t, filepath.Join(cache, "claude-hooks.jsonl"))), "\n")
	if len(lines) != 5 {
		t.Fatalf("want an edit block and pass, a stop block and stop again, and the total, got:\n%s", strings.Join(lines, "\n"))
	}
	return lines
}
