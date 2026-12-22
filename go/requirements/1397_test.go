package requirements

import (
	"encoding/json"
	"strings"
	"testing"
)

func Test1397_1(t *testing.T) {
	cases{
		{"profiles set to universal, and a house style check of the repo's own", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", houseCheck(`, "profiles": ["universal"]`))
			out, code := fitness(t, repo, nil)
			sees(t, out, code, 0, "its profile, house, is not in profiles")
			if !strings.Contains(row(out, "house-rule"), "skipped") {
				t.Errorf("a house style check outside the profiles must show skipped, got row %q", row(out, "house-rule"))
			}
			if !strings.Contains(row(out, "markdown-links"), "passed") {
				t.Errorf("a universal check must still run, got row %q", row(out, "markdown-links"))
			}
		}},
		{"no profiles set, and a house style check of the repo's own", func(t *testing.T) {
			t.Parallel()
			out, code := fitness(t, example(t, "happyRepo", houseCheck("")), nil)
			sees(t, out, code, 0, allPassedWith(1))
			passedWith(t, out, "house-rule", "1")
		}},
		{"profiles set to a name that is no profile", func(t *testing.T) {
			t.Parallel()
			out, code := fitness(t, example(t, "happyRepo", houseCheck(`, "profiles": ["Universal"]`)), nil)
			sees(t, out, code, 1, "profiles names Universal, which is no profile; use universal or house")
		}},
		{"profiles set to universal, and `fitness config`", func(t *testing.T) {
			t.Parallel()
			out, code := fitness(t, example(t, "happyRepo", houseCheck(`, "profiles": ["universal"]`)), nil, "config")
			sees(t, out, code, 0, "its profile, house, is not in profiles")
		}},
	}.run(t)
}

func Test1397_2(t *testing.T) {
	cases{
		{"a repo with a house style check of its own", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", houseCheck(""))
			out, code := fitness(t, repo, nil, "list")
			sees(t, out, code, 0, "CHECK SCOPE STAGE PROFILE ENABLED SUMMARY")
			var listed []struct {
				Name    string `json:"name"`
				Profile string `json:"profile"`
			}
			stdoutOf(t, repo, &listed, "list", "--json")
			profiles := map[string]string{}
			for _, c := range listed {
				profiles[c.Name] = c.Profile
			}
			if profiles["house-rule"] != "house" || profiles["markdown-links"] != "universal" {
				t.Errorf("fitness list must print each check's profile, got house-rule %q and markdown-links %q", profiles["house-rule"], profiles["markdown-links"])
			}
		}},
	}.run(t)
}

func Test1397_3(t *testing.T) {
	cases{
		{"an org policy running the house profile, and a repo config leaving it out", func(t *testing.T) {
			t.Parallel()
			repo, env, org := orgRepo(t, "org-profiles", `{"profiles": ["universal"]}`, `{"profiles": ["universal", "house"]}`)
			out, code := fitness(t, repo, env, "--all")
			sees(t, out, code, 1, ".fitnessrc.json sets profiles, which loosens the org policy in "+org+"/.github/fitness-policy.json: it leaves out house, which the org runs")
		}},
	}.run(t)
}

// houseCheck is a repo whose local check house-rule declares the house
// profile and passes, with more appended to its config's keys.
func houseCheck(more string) map[string]string {
	describe, _ := json.Marshal(map[string]string{"name": "house-rule", "profile": "house"})
	return map[string]string{
		".fitnessrc.json":                 `{"localChecks": "checks"` + more + "}\n",
		"checks/fitness-check-house-rule": "#!/bin/sh\nif [ \"$1\" = --describe ]; then\n  echo '" + string(describe) + "'\n  exit 0\nfi\necho '" + passing + "'\n",
	}
}
