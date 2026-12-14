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
	cases{
		{"0013.2.1 the after view equals the --fix output", func(t *testing.T) {
			t.Parallel()
			page := viewPage(t, "readme-dedupe")
			if got, want := afterText(t, page), fixture(t, "go-complexity-readme-fixed.txt"); got != want {
				t.Errorf("want the after view to be the --fix output:\n%s\ngot:\n%s", want, got)
			}
			if got := len(deletedLine.FindAllString(page, -1)); got != 20 {
				t.Errorf("want the 20 lines the fix cuts marked deleted, got %d", got)
			}
		}},
		{"0013.2.2 a check with no --fix shows before only", func(t *testing.T) {
			t.Parallel()
			page := viewPage(t, "readme-judge")
			if strings.Contains(page, `class="view after"`) || !strings.Contains(page, "only before shows") {
				t.Errorf("want before only from a check with no --fix:\n%s", page)
			}
			if lines := tinted(t, page); lines[9].message != "holds a heading no check needs" {
				t.Errorf("want the findings tinted still, got line 9 under %q", lines[9].message)
			}
		}},
	}.run(t)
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
			if run.env != "FITNESS_FINDINGS_PAGES=readme-dedupe\n" {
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
	for name, fix := range map[string]string{"readme-dedupe": `cp "$here/fixed.txt" README.md`, "readme-judge": ":"} {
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
