package requirements

import (
	"encoding/json"
	"strings"
	"testing"
)

// houseWarning is what a run says of a profiles key in file that uses the
// old name of the local profile.
func houseWarning(file string) string {
	return "fitness: warning: " + file + " sets profiles to house, the old name of local; write local instead"
}

func Test1397_1(t *testing.T) {
	cases{
		{"profiles set to universal, and a check in the local profile", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", profileCheck("local", `, "profiles": ["universal"]`))
			out, code := fitness(t, repo, nil)
			sees(t, out, code, 0, "its profile, local, is not in profiles")
			if !strings.Contains(row(out, "house-rule"), "skipped") {
				t.Errorf("a check outside the profiles must show skipped, got row %q", row(out, "house-rule"))
			}
			if !strings.Contains(row(out, "markdown-links"), "passed") {
				t.Errorf("a universal check must still run, got row %q", row(out, "markdown-links"))
			}
		}},
		{"profiles set to universal and local, and a check in the local profile", func(t *testing.T) {
			t.Parallel()
			out, code := fitness(t, example(t, "happyRepo", profileCheck("local", `, "profiles": ["universal", "local"]`)), nil)
			sees(t, out, code, 0, allPassedWith(1))
			passedWith(t, out, "house-rule", "1")
			if strings.Contains(out, "the old name of local") {
				t.Errorf("profiles naming local must draw no warning:\n%s", out)
			}
		}},
		{"no profiles set, and a check in the local profile", func(t *testing.T) {
			t.Parallel()
			out, code := fitness(t, example(t, "happyRepo", profileCheck("local", "")), nil)
			sees(t, out, code, 0, allPassedWith(1))
			passedWith(t, out, "house-rule", "1")
		}},
		{"profiles set to a name that is no profile", func(t *testing.T) {
			t.Parallel()
			out, code := fitness(t, example(t, "happyRepo", profileCheck("local", `, "profiles": ["Universal", ""]`)), nil)
			sees(t, out, code, 1, "profiles names Universal, which is no profile; use universal or local",
				"profiles names , which is no profile; use universal or local")
		}},
		{"profiles set to universal, and `fitness config`", func(t *testing.T) {
			t.Parallel()
			out, code := fitness(t, example(t, "happyRepo", profileCheck("local", `, "profiles": ["universal"]`)), nil, "config")
			sees(t, out, code, 0, "its profile, local, is not in profiles")
		}},
	}.run(t)
}

func Test1397_2(t *testing.T) {
	cases{
		{"a repo's own check that declares the local profile", func(t *testing.T) {
			t.Parallel()
			listsLocal(t, "local")
		}},
		{"a repo's own check that declares the old name house", func(t *testing.T) {
			t.Parallel()
			listsLocal(t, "house")
		}},
	}.run(t)
}

// listsLocal fails t unless `fitness list` puts a check that declares
// profile declared in the local profile, and a built-in one in universal.
func listsLocal(t *testing.T, declared string) {
	t.Helper()
	repo := example(t, "happyRepo", profileCheck(declared, ""))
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
	if profiles["house-rule"] != "local" || profiles["markdown-links"] != "universal" {
		t.Errorf("fitness list must print each check's profile, got house-rule %q and markdown-links %q", profiles["house-rule"], profiles["markdown-links"])
	}
}

func Test1397_3(t *testing.T) {
	cases{
		{"an org policy naming local, and a repo config leaving it out", func(t *testing.T) {
			t.Parallel()
			loosens(t, "org-profiles", `["universal", "local"]`)
		}},
		{"an org policy naming local by both names, and a repo config leaving it out", func(t *testing.T) {
			t.Parallel()
			out, org := loosens(t, "org-profiles-both", `["universal", "house", "local"]`)
			if want := org + "/.github/fitness-policy.json sets profiles to house, the old name of local"; !strings.Contains(read(out), read(want)) {
				t.Errorf("the run must say the policy uses the old name, missing %q:\n%s", want, out)
			}
			if n := strings.Count(read(out), "it leaves out local"); n != 1 {
				t.Errorf("the run must name the missing profile once, named it %d times:\n%s", n, out)
			}
		}},
	}.run(t)
}

// loosens fails t unless a repo running only universal checks is red
// under an org policy of profiles, a JSON list. It returns the run's
// output and the org's name.
func loosens(t *testing.T, name, profiles string) (out, org string) {
	t.Helper()
	repo, env, org := orgRepo(t, name, `{"profiles": ["universal"]}`, `{"profiles": `+profiles+`}`)
	out, code := fitness(t, repo, env, "--all")
	sees(t, out, code, 1, ".fitnessrc.json sets profiles, which loosens the org policy in "+org+"/.github/fitness-policy.json: it leaves out local, which the org runs")
	return out, org
}

func Test1397_4(t *testing.T) {
	cases{
		{"profiles set to universal and house, and a check that declares either name", func(t *testing.T) {
			t.Parallel()
			for _, declared := range []string{"local", "house"} {
				out, code := fitness(t, example(t, "happyRepo", profileCheck(declared, `, "profiles": ["universal", "house"]`)), nil)
				sees(t, out, code, 0, allPassedWith(1), houseWarning(".fitnessrc.json"))
				passedWith(t, out, "house-rule", "1")
				if n := strings.Count(out, "the old name of local"); n != 1 {
					t.Errorf("a run must warn of the old name once, warned %d times:\n%s", n, out)
				}
			}
		}},
		{"profiles set to house, and `fitness config` and `fitness list`", func(t *testing.T) {
			t.Parallel()
			repo := example(t, "happyRepo", profileCheck("local", `, "profiles": ["house"]`))
			for _, command := range []string{"config", "list"} {
				out, code := fitness(t, repo, nil, command)
				sees(t, out, code, 0, houseWarning(".fitnessrc.json"))
			}
		}},
		{"an org policy naming house, and a repo config naming local", func(t *testing.T) {
			t.Parallel()
			repo, env, org := orgRepo(t, "org-profiles-old", `{"profiles": ["universal", "local"]}`, `{"profiles": ["universal", "house"]}`)
			out, code := fitness(t, repo, env, "config")
			sees(t, out, code, 0, houseWarning(org+"/.github/fitness-policy.json"))
		}},
		{"an org policy naming local, and a repo config naming house", func(t *testing.T) {
			t.Parallel()
			repo, env, _ := orgRepo(t, "org-profiles-new", `{"profiles": ["universal", "house"]}`, `{"profiles": ["universal", "local"]}`)
			out, code := fitness(t, repo, env, "config")
			sees(t, out, code, 0, houseWarning(".fitnessrc.json"))
		}},
	}.run(t)
}

// profileCheck is a repo whose own check, house-rule, declares profile and
// passes, with more appended to its config's keys.
func profileCheck(profile, more string) map[string]string {
	describe, _ := json.Marshal(map[string]string{"name": "house-rule", "profile": profile})
	return map[string]string{
		".fitnessrc.json":                 `{"localChecks": "checks"` + more + "}\n",
		"checks/fitness-check-house-rule": "#!/bin/sh\nif [ \"$1\" = --describe ]; then\n  echo '" + string(describe) + "'\n  exit 0\nfi\necho '" + passing + "'\n",
	}
}
