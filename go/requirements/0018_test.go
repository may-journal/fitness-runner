package requirements

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
	t.Run("0018.1.5 a fitness repo whose config sets the hookLog keys, and a session with a block in a subfolder", func(t *testing.T) {
		t.Parallel()
		cache, transcript := t.TempDir(), filepath.Join(t.TempDir(), "session.jsonl")
		repo := example(t, "happyRepo", map[string]string{".fitnessrc.json": `{"hookLog": {"folder": "logs",` +
			` "rotateBytes": 100, "charsPerToken": 2, "waitCommands": ["gh run watch"]}}`})
		sub := filepath.Join(repo, "docs")
		start := time.Now().UTC().Add(-time.Minute)
		addReply(t, transcript, start, "m1", tokens{1, 0, 0, 1}, "gh pr checks 7 --watch")
		addReply(t, transcript, start.Add(10*time.Second), "m0", tokens{}, "gh run watch 5 | tail -1")
		addResult(t, transcript, start.Add(20*time.Second), "m0")
		addResult(t, transcript, start.Add(30*time.Second), "m1")
		write(t, repo, map[string]string{"docs/notes.md": misspelledNote})
		sessionHook(t, sub, cache, editEvent(repo, "docs/notes.md"), "s5", transcript)
		out, code := sessionHook(t, sub, cache, map[string]any{"hook_event_name": "SessionEnd"}, "s5", transcript)
		silentPass(t, out, code)
		configuredLog(t, cache, filepath.Join(repo, "logs", "claude-hooks.jsonl"))
	})
}

// configuredLog asserts the log sits at file, not in cache, with the lines
// configuredLines wants.
func configuredLog(t *testing.T, cache, file string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(cache, "claude-hooks.jsonl")); err == nil {
		t.Errorf("a configured folder must hold the log in place of the cache folder %s", cache)
	}
	configuredLines(t, file)
}

// configuredLines wants a block rotated to file's .old at two characters a
// token, then a total timing only the 10 s wait.
func configuredLines(t *testing.T, file string) {
	t.Helper()
	var block loggedBlock
	old := fiFile(t, file+".old")
	mustDo(t, json.Unmarshal([]byte(old), &block))
	var total loggedSession
	log := fiFile(t, file)
	mustDo(t, json.Unmarshal([]byte(log), &total))
	if !block.Blocked || block.MessageChars == 0 || block.MessageTokens != (block.MessageChars+1)/2 || total.WaitMs != 10000 {
		t.Errorf("want the block rotated to .old at two characters a token, and a total timing only gh run watch; got:\n%s\n%s", old, log)
	}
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

func Test0018_2(t *testing.T) {
	cache := costLog(t)
	t.Run("0018.2.1 a week of hook log with priced and unknown sessions", func(t *testing.T) {
		t.Parallel()
		out, code := hookCost(t, cache)
		sees(t, out, code, 0, "check blocks priced message tokens fix tokens hook time fix time",
			"cspell 2 2 300 2000 1s 1m0s", "go-vet 2 1 300 1000 1s 30s", "prose-budget 1 0 50 unknown 0s unknown",
			"Fitness: 30.0% of 10000 session tokens and 15.2% of 10m0s session time, in 1 priced sessions of the last 7 days.",
			"Wait commands: 1m0s, 10.0% of session time.", "Unknown: 2 sessions have no token or time prices",
			"Dollars: no token prices are configured")
	})
	t.Run("0018.2.2 the same log read for 30 days as JSON", func(t *testing.T) {
		t.Parallel()
		out, code := hookCost(t, cache, "--days=30", "--json")
		sees(t, out, code, 0, `"check": "cspell"`, `"blocks": 3`, `"pricedBlocks": 2`, `"fixTokens": null`, `"unknownSessions": 3`, `"days": 30`)
	})
	t.Run("0018.2.3 the same log read where the config sets a 30-day window and token prices", func(t *testing.T) {
		t.Parallel()
		repo := example(t, "happyRepo", map[string]string{".fitnessrc.json": `{"hookLog": {"costDays": 30, "prices": {"input": 1000, "cacheRead": 100}}}`})
		out, code := hookCostIn(t, repo, cache)
		sees(t, out, code, 0, "check blocks priced message tokens fix tokens hook time fix time fix cost",
			"cspell 3 2 380 2000 1s 1m0s $0.2000", "go-vet 2 1 300 1000 1s 30s $0.1000", "prose-budget 1 0 50 unknown 0s unknown unknown",
			"in 1 priced sessions of the last 30 days.", "Dollars: fitness cost $0.3000 of $1.90, 15.8%.")
		out, code = hookCostIn(t, repo, cache, "--days=7", "--json")
		sees(t, out, code, 0, `"days": 7`, `"fixDollars": 0.2`, `"pricesConfigured": true`, `"sessionDollars": 1.9`, "\"fitnessDollars\": 0.3\n")
	})
}

// hookCost runs `fitness hook-cost` with args on the hook log in cache,
// and returns its output with each run of spaces cut to one.
func hookCost(t *testing.T, cache string, args ...string) (string, int) {
	t.Helper()
	return hookCostIn(t, t.TempDir(), cache, args...)
}

// hookCostIn runs hookCost's command in the folder dir, whose config it
// reads.
func hookCostIn(t *testing.T, dir, cache string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(filepath.Join(installOnly(t), "fitness"), append([]string{"hook-cost"}, args...)...)
	cmd.Dir, cmd.Env = dir, hookEnv(t, cache)
	out, _ := cmd.CombinedOutput()
	return regexp.MustCompile(` +`).ReplaceAllString(string(out), " "), cmd.ProcessState.ExitCode()
}

// costLog writes a hook log to a new cache folder and returns it. The log
// holds a priced session, two unknown ones and one from ten days ago.
func costLog(t *testing.T) string {
	t.Helper()
	cache, now := t.TempDir(), time.Now().UTC()
	ago := func(m int) string { return now.Add(-time.Duration(m) * time.Minute).Format(time.RFC3339) }
	fixes := `[{"time":"` + ago(50) + `","event":"PostToolUse","tool":"Write","checks":["cspell"],"allowed":true,"ms":30000,"tokens":{"cacheRead":1000}},` +
		`{"time":"` + ago(45) + `","event":"Stop","checks":["cspell","go-vet"],"allowed":true,"ms":60000,"tokens":{"cacheRead":2000}}]`
	lines := []string{
		`{"time":"` + ago(50) + `","session":"a","event":"PostToolUse","tool":"Write","blocked":true,"checks":["cspell"],"messageTokens":100,"ms":200}`,
		`{"time":"` + ago(49) + `","session":"a","event":"PostToolUse","tool":"Write","blocked":false,"ms":100}`,
		`{"time":"` + ago(45) + `","session":"a","event":"Stop","blocked":true,"checks":["cspell","go-vet"],"messageTokens":400,"ms":1000}`,
		`{"time":"` + ago(40) + `","session":"a","event":"SessionEnd","hookMs":1300,"tokens":{"input":1000,"cacheRead":9000},"wallMs":600000,"waitMs":60000,"fixes":` + fixes + `}`,
		`{"time":"` + ago(30) + `","session":"b","event":"PreToolUse","tool":"Bash","blocked":true,"checks":["prose-budget"],"messageTokens":50,"ms":300}`,
		`{"time":"` + ago(29) + `","session":"b","event":"SessionEnd","hookMs":300}`,
		`{"time":"` + ago(10*24*60) + `","session":"c","event":"Stop","blocked":true,"checks":["cspell"],"messageTokens":80,"ms":500}`,
		`{"time":"` + ago(8*24*60) + `","session":"d","event":"Stop","blocked":true,"checks":["go-vet"],"messageTokens":100,"ms":0}`,
		`{"time":"` + ago(6*24*60) + `","session":"d","event":"SessionEnd","hookMs":0}`,
		`{"time":"` + ago(55) + `","session":"a","event":"SessionStart","blocked":true,"checks":["cspell"],"messageTokens":50,"ms":100}`,
	}
	mustDo(t, os.WriteFile(filepath.Join(cache, "claude-hooks.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o600))
	return cache
}
