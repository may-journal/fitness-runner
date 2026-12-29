package requirements

import (
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func Test0013_1(t *testing.T) {
	cases{
		{"0013.1.1 lines 9 to 20 are tinted under the heading finding", func(t *testing.T) {
			t.Parallel()
			tintedUnder(t, tinted(t, viewPage(t, "readme-dedupe")), 9, 20, "holds a heading no check needs")
		}},
		{"0013.1.2 lines 21 to 25 are tinted under the heading finding", func(t *testing.T) {
			t.Parallel()
			tintedUnder(t, tinted(t, viewPage(t, "readme-dedupe")), 21, 25, "holds a heading no check needs")
		}},
		{"0013.1.3 line 32 is tinted under the text finding", func(t *testing.T) {
			t.Parallel()
			tintedUnder(t, tinted(t, viewPage(t, "readme-dedupe")), 32, 32, "holds text that is no title, summary or link")
		}},
		{"0013.1.4 the page needs no network or script", func(t *testing.T) {
			t.Parallel()
			page := viewPage(t, "readme-dedupe")
			for _, banned := range []string{"<script", "<link", "<img", "src=", "@import", "url("} {
				if strings.Contains(page, banned) {
					t.Errorf("want a page that loads and runs nothing, but it holds %q", banned)
				}
			}
		}},
	}.run(t)
}

func Test0013_2(t *testing.T) {
	t.Run("0013.2.1 the after view equals the --fix output", func(t *testing.T) {
		t.Parallel()
		page := viewPage(t, "readme-dedupe")
		if got, want := afterText(t, page), fixture(t, "go-complexity-readme-fixed.txt"); got != want {
			t.Errorf("want the after view to be the --fix output:\n%s\ngot:\n%s", want, got)
		}
		if got := len(deletedLine.FindAllString(page, -1)); got != 20 {
			t.Errorf("want the 20 lines the fix cuts marked deleted, got %d", got)
		}
	})
	t.Run("0013.2.1 a check with no --fix shows before only", func(t *testing.T) {
		t.Parallel()
		page := viewPage(t, "readme-judge")
		if strings.Contains(page, `class="view after"`) || !strings.Contains(page, "only before shows") {
			t.Errorf("want before only from a check with no --fix:\n%s", page)
		}
		if lines := tinted(t, page); lines[9].message != "holds a heading no check needs" {
			t.Errorf("want the findings tinted still, got line 9 under %q", lines[9].message)
		}
	})
	t.Run("0013.2.2 a check whose finding names no file lists it in words", func(t *testing.T) {
		t.Parallel()
		page := viewPage(t, "loose-judge")
		if !strings.Contains(page, "Not in one file") || !strings.Contains(page, "the pull request has no test that fails without its fix") || strings.Contains(page, "Before shows") {
			t.Errorf("want the finding listed with no file drawn:\n%s", page)
		}
	})
	t.Run("0013.2.2 a failed run keeps that finding in its record, for a page drawn without a second run", func(t *testing.T) {
		t.Parallel()
		repo, record := example(t, "happyRepo", findingsRepo(t)), filepath.Join(t.TempDir(), "fitness.json")
		out, code := fitness(t, repo, nil, "--all", "--checks=loose-judge", "--json="+record)
		sees(t, out, code, 1)
		raw, err := os.ReadFile(record)
		mustDo(t, err)
		if !strings.Contains(string(raw), `"message": "the pull request has no test that fails without its fix"`) {
			t.Errorf("want the record to keep the finding, got %s", raw)
		}
	})
}

func Test0013_3(t *testing.T) {
	cases{
		{"0013.3.1 the reports action draws each failed check's page into the reports", func(t *testing.T) {
			t.Parallel()
			run, temp := findingsCIRun(t)
			sees(t, run.out, run.code, 0)
			page := filepath.Join(temp, "fitness-reports", "findings", "readme-dedupe.html")
			if got := run.rp.calls("fitness"); len(got) != 2 || got[0] != "view readme-dedupe --out "+page || !strings.HasPrefix(got[1], "view no-files ") {
				t.Errorf("want a page drawn for each failed check only, got %q", got)
			}
			if run.env != "FITNESS_FINDINGS_PAGE_1=readme-dedupe\nFITNESS_FINDINGS_PAGES=readme-dedupe\n" {
				t.Errorf("want only the drawn page named, got env %q", run.env)
			}
		}},
		{"0013.3.2 the job summary names the page beside the reports link", func(t *testing.T) {
			t.Parallel()
			run := runFitnessCI(t, ciStep{file: "fitness-reports", command: "report-outcome",
				env: []string{"JOB_STATUS=failure", "ALREADY_ANNOTATED=true", "REPORTS_URL=https://example.com/reports", "FITNESS_FINDINGS_PAGES=readme-dedupe"}})
			sees(t, run.out, run.code, 0)
			want := "[Download complete Fitness reports](https://example.com/reports). They hold a findings page for each failed check: `findings/readme-dedupe.html`.\n"
			if run.summary != want {
				t.Errorf("want the summary to name the page, got %q", run.summary)
			}
		}},
	}.run(t)
}

func Test0013_4(t *testing.T) {
	cases{
		{"0013.4.1 one comment links each failed check's page once, and a sixth page its reports", func(t *testing.T) {
			t.Parallel()
			pages := "readme-dedupe go-complexity cspell gofmt go-vet prose-budget"
			urls := []string{"https://example.com/a/1", "https://example.com/a/2", "https://example.com/a/3", "https://example.com/a/4", "https://example.com/a/5"}
			run := commentPages(t, pages, urls, "")
			sees(t, run.out, run.code, 0)
			posted := postedOnAutoMerge(run.rp, 2)
			for i, check := range strings.Fields(pages)[:5] {
				linkedOnce(t, posted, check, "[findings page](https://example.com/a/"+strconv.Itoa(i+1)+")")
			}
			linkedOnce(t, posted, "prose-budget", "`findings/prose-budget.html` in the [reports](https://example.com/reports)")
			if !strings.Contains(posted, "6 failed checks set findings") || !strings.HasSuffix(posted, `\n\n<!-- fitness:findings-pages:fitness -->`) {
				t.Errorf("want six checks counted and the job's marker last, got %q", posted)
			}
		}},
		{"0013.4.1 a page whose own upload failed links its place in the reports, and the next page keeps its own link", func(t *testing.T) {
			t.Parallel()
			run := commentPages(t, "readme-dedupe go-complexity", []string{"", "https://example.com/a/2"}, "")
			sees(t, run.out, run.code, 0)
			posted := postedOnAutoMerge(run.rp, 2)
			linkedOnce(t, posted, "readme-dedupe", "`findings/readme-dedupe.html` in the [reports](https://example.com/reports)")
			linkedOnce(t, posted, "go-complexity", "[findings page](https://example.com/a/2)")
		}},
		{"0013.4.2 a later run edits that comment in place", func(t *testing.T) {
			t.Parallel()
			run := commentPages(t, "readme-dedupe", []string{"https://example.com/a/9"}, "**Fitness findings pages**\n\nAn older run.\n\n<!-- fitness:findings-pages:fitness -->")
			sees(t, run.out, run.code, 0)
			if !run.rp.called("gh", "-X PATCH "+issuesAutoMerge+"/comments/7 -f body=**Fitness findings pages**") ||
				!run.rp.called("gh", "[findings page](https://example.com/a/9)") || postedOnAutoMerge(run.rp, 2) != "" {
				t.Errorf("want comment 7 edited with the new link and nothing posted, got gh calls %q", run.rp.calls("gh"))
			}
		}},
		{"0013.4.2 a later clean run edits the comment to say so, dropping the old links", func(t *testing.T) {
			t.Parallel()
			run := commentPages(t, "", nil, "**Fitness findings pages**\n\n[findings page](https://example.com/a/9)\n\n<!-- fitness:findings-pages:fitness -->", "RUNNER_TEMP="+judgedJob(t, greenRecord))
			sees(t, run.out, run.code, 0)
			if !run.rp.called("gh", "-X PATCH "+issuesAutoMerge+"/comments/7 -f body=**Fitness findings pages**\\n\\nThis commit has no findings from the fitness job.") ||
				run.rp.called("gh", "-f body=**Fitness findings pages**\\n\\n[findings page]") || postedOnAutoMerge(run.rp, 2) != "" {
				t.Errorf("want comment 7 edited to drop its links and nothing posted, got gh calls %q", run.rp.calls("gh"))
			}
		}},
		{"0013.4.3 a run with no page posts no comment", func(t *testing.T) {
			t.Parallel()
			run := commentPages(t, "", nil, "")
			sees(t, run.out, run.code, 0)
			if run.rp.called("gh", "-f body=") {
				t.Errorf("want no comment without a page, got gh calls %q", run.rp.calls("gh"))
			}
		}},
	}.run(t)
}

// linkedOnce fails unless the comment lists check in exactly one row, the
// one linking its page as link.
func linkedOnce(t *testing.T, posted, check, link string) {
	t.Helper()
	if row := "| " + check + " | " + link + " |"; strings.Count(posted, row) != 1 || strings.Count(posted, "| "+check+" |") != 1 {
		t.Errorf("want %q once, got comment %q", row, posted)
	}
}

// commentPages runs comment-findings-pages in job fitness on PR 2 for the
// named pages, each one's artifact link and extra environment. GitHub lists
// note as the PR's comment 7, or none when it is empty, and pageHead as its
// head.
func commentPages(t *testing.T, pages string, urls []string, note string, extra ...string) ciRun {
	t.Helper()
	listed := []response{{Match: []string{issuesAutoMerge + "/2/comments --paginate"}}}
	if note != "" {
		listed = []response{
			{Match: []string{issuesAutoMerge + "/2/comments --paginate", "fitness:findings-pages:fitness -->"}, Stdout: "7\n"},
			{Match: []string{issuesAutoMerge + "/comments/7 --jq .body"}, Stdout: note + "\n"},
		}
	}
	env := []string{"PR=2", "GITHUB_JOB=fitness", "FITNESS_REPORT_ID=random", "BOT=github-actions[bot]", "GH_TOKEN=token", "REPORTS_URL=https://example.com/reports", "FITNESS_FINDINGS_PAGES=" + pages}
	env = append(env, extra...)
	for i, url := range urls {
		env = append(env, "FINDINGS_PAGE_URL_"+strconv.Itoa(i+1)+"="+url)
	}
	return runFitnessCI(t, ciStep{file: "fitness-reports", command: "comment-findings-pages", env: env,
		saved: map[string][]response{"gh": append(listed, response{Match: []string{"/pulls/2"}, Stdout: pageLook.Stdout}, response{Match: []string{"api "}})}})
}

// findingsCIRun runs draw-findings-pages over a record where readme-dedupe
// failed with findings, no-files failed with none, and tidy passed.
func findingsCIRun(t *testing.T) (ciRun, string) {
	t.Helper()
	temp := t.TempDir()
	record := `{"checks": [{"name": "readme-dedupe", "ok": false}, {"name": "no-files", "ok": false}, {"name": "tidy", "ok": true}]}`
	write(t, filepath.Join(temp, "fitness-performance"), map[string]string{"fitness.json": record})
	saved := map[string][]response{"fitness": {
		{Match: []string{"view", "readme-dedupe"}, Stdout: "drawn\n"},
		{Match: []string{"view", "no-files"}},
	}}
	return runFitnessCI(t, ciStep{file: "fitness-reports", command: "draw-findings-pages", env: []string{"FITNESS=fitness", "RUNNER_TEMP=" + temp}, saved: saved}), temp
}

// viewPage runs `fitness view <check>` on the go-complexity README from
// before readme-dedupe cut it, and returns the page.
func viewPage(t *testing.T, check string) string {
	t.Helper()
	repo := example(t, "happyRepo", findingsRepo(t))
	out := filepath.Join(t.TempDir(), "page.html")
	got, code := fitness(t, repo, nil, "view", check, "--out", out)
	sees(t, got, code, 0, out)
	page, err := os.ReadFile(out)
	mustDo(t, err)
	return string(page)
}

// findingsRepo holds the go-complexity README and two stand-ins for
// readme-dedupe that print its saved result on that README. readme-dedupe's
// --fix writes the README as the real --fix left it; readme-judge has no fix.
func findingsRepo(t *testing.T) map[string]string {
	t.Helper()
	result := fixture(t, "readme-dedupe-result.json")
	files := map[string]string{
		".fitnessrc.json":                   `{"policy": "external"}` + "\n",
		"README.md":                         fixture(t, "go-complexity-readme.txt"),
		"fitness/readme-dedupe/fixed.txt":   fixture(t, "go-complexity-readme-fixed.txt"),
		"fitness/readme-dedupe/result.json": result,
		"fitness/readme-judge/result.json":  result,
	}
	files["fitness/loose-judge/result.json"] = `{"ok":false,"errors":["the pull request has no test that fails without its fix"],"filesChecked":1}` + "\n"
	for name, fix := range map[string]string{"loose-judge": ":", "readme-dedupe": `cp "$here/fixed.txt" README.md`, "readme-judge": ":"} {
		files["fitness/"+name+"/README.md"] = "# " + name + "\n\nStands in for readme-dedupe.\n"
		files["fitness/"+name+"/check"] = "#!/bin/sh\nhere=$(dirname \"$0\")\n" +
			"case \" $* \" in\n" +
			"*\" --describe \"*) echo '{\"name\":\"" + name + "\"}' ;;\n" +
			"*\" --fix \"*) " + fix + "; echo '{\"ok\":true,\"errors\":[],\"filesChecked\":1}' ;;\n" +
			"*) cat \"$here/result.json\"; exit 1 ;;\n" +
			"esac\n"
	}
	return files
}

// fixture reads a file from testdata.
func fixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	mustDo(t, err)
	return string(raw)
}

var (
	findingBlock = regexp.MustCompile(`(?s)<div class="block finding[^"]*" data-finding="(\d+)">\s*<p class="note"[^>]*><b>[^<]*</b> <span class="msg">([^<]*)</span>.*?<ol class="lines">(.*?)</ol>`)
	lineNumber   = regexp.MustCompile(`<li value="(\d+)"`)
	deletedLine  = regexp.MustCompile(`<li value="\d+" class="deleted">`)
	afterView    = regexp.MustCompile(`(?s)<section class="view after"[^>]*>.*?<ol class="lines">(.*?)</ol>`)
	lineCode     = regexp.MustCompile(`<code>(.*?)</code>`)
)

// tint is the finding that tints a line: its number on the page and its
// message.
type tint struct {
	finding, message string
}

// tinted maps each line of the before view that a finding tints to it.
func tinted(t *testing.T, page string) map[int]tint {
	t.Helper()
	lines := map[int]tint{}
	for _, block := range findingBlock.FindAllStringSubmatch(page, -1) {
		for _, n := range lineNumber.FindAllStringSubmatch(block[3], -1) {
			number, err := strconv.Atoi(n[1])
			mustDo(t, err)
			lines[number] = tint{block[1], html.UnescapeString(block[2])}
		}
	}
	return lines
}

// afterText is the after view's lines as text, each ending in a newline.
func afterText(t *testing.T, page string) string {
	t.Helper()
	view := afterView.FindStringSubmatch(page)
	if view == nil {
		t.Fatalf("the page has no after view:\n%s", page)
	}
	var text strings.Builder
	for _, code := range lineCode.FindAllStringSubmatch(view[1], -1) {
		text.WriteString(html.UnescapeString(code[1]) + "\n")
	}
	return text.String()
}

// tintedUnder fails unless one finding with message tints lines first
// through last, and another or none tints the line before them.
func tintedUnder(t *testing.T, lines map[int]tint, first, last int, message string) {
	t.Helper()
	for n := first; n <= last; n++ {
		if lines[n].message != message || lines[n].finding != lines[first].finding {
			t.Errorf("want line %d under the finding on line %d, %q, got %+v", n, first, message, lines[n])
		}
	}
	if lines[first-1].finding == lines[first].finding {
		t.Errorf("want line %d outside the finding on line %d, got %+v", first-1, first, lines[first-1])
	}
}
