package conf

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// PolicyFile is the org policy's file, at the root of the org's .github
// repo, where org-wide defaults already live.
const PolicyFile = "fitness-policy.json"

// Policy is an org's fitness-policy.json: settings every repo of the org
// takes beside its own .fitnessrc.json. A repo may add checks and tighten a
// setting, and a repo key that loosens one fails the run by name.
type Policy struct {
	// Org is the GitHub org whose .github repo holds the policy.
	Org string `json:"-"`
	// Policy is org or external, as the repo key is. Org refuses a repo's
	// external policy, and external lets a repo choose org.
	Policy string `json:"policy" enum:"org,external"`
	// RequiredChecks joins the repo's own list. A repo may not turn off or
	// leave out a check the org requires.
	RequiredChecks []string `json:"requiredChecks"`
	// Profiles lists the check profiles every repo runs. A repo may add
	// profiles, and leaving one out fails.
	Profiles []string `json:"profiles"`
	// CheckVersions joins the repo's own pins. A repo may pin what the org
	// leaves unpinned, and may not pin a key the org pins to another version.
	CheckVersions map[string]string `json:"checkVersions"`
	// Bundles joins the repo's own bundles. A repo may not name a bundle the
	// org names at another version.
	Bundles []Bundle `json:"bundles"`
	// PlanApprovers lists who may approve a Plan in every repo. A repo may
	// list fewer of them, and naming anyone else fails.
	PlanApprovers []string `json:"planApprovers"`
	// AgentAccount names the account agents write as in every repo. A repo may
	// not name another.
	AgentAccount string `json:"agentAccount"`
	// set names each key the policy file sets.
	set []string
	// warnings says what to rename for each deprecated name the file uses.
	warnings []string
}

// Where names the policy's file as owner/repo/path.
func (p *Policy) Where() string {
	return p.Org + "/.github/" + PolicyFile
}

// sets reports whether the policy file sets top-level key.
func (p *Policy) sets(key string) bool {
	return p != nil && slices.Contains(p.set, key)
}

// policyType is Policy, whose json tags name the keys a policy may set.
var policyType = reflect.TypeFor[Policy]()

// policyKeys are the keys an org policy may set, in Policy's order.
func policyKeys() []string {
	var keys []string
	for _, f := range jsonFields(policyType) {
		keys = append(keys, f.key)
	}
	return keys
}

// ParsePolicy reads org's policy file. A key an org policy may not set, or a
// value of the wrong shape, is an error naming the file.
func ParsePolicy(org string, raw []byte) (*Policy, error) {
	p := &Policy{Org: org}
	if err := p.decode(raw); err != nil {
		return nil, fmt.Errorf("%s: %w", p.Where(), err)
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	p.Profiles, p.warnings = currentProfiles(p.Where(), p.Profiles)
	return p, nil
}

// decode fills p from raw and records the keys raw sets.
func (p *Policy) decode(raw []byte) error {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		return err
	}
	p.set = slices.Sorted(maps.Keys(keys))
	return json.Unmarshal(raw, p)
}

// validate fails a key an org policy may not set, and a policy value that is
// neither org nor external.
func (p *Policy) validate() error {
	for _, key := range p.set {
		if !slices.Contains(policyKeys(), key) {
			return fmt.Errorf("%s sets %q, which an org policy may not set; it may set %s", p.Where(), key, strings.Join(policyKeys(), ", "))
		}
	}
	if !slices.Contains([]string{"", "org", "external"}, p.Policy) {
		return fmt.Errorf("%s sets policy %q; use org or external", p.Where(), p.Policy)
	}
	return nil
}

// PolicyReader returns the org policy over the repo at root, or nil when
// its org has none.
type PolicyReader func(root string) (*Policy, error)

// policyReader is the reader Load applies, nil until a program sets one.
var policyReader PolicyReader

// ReadPoliciesWith makes Load apply the org policy read reports. A program
// that never calls it reads each repo's config alone.
func ReadPoliciesWith(read PolicyReader) {
	policyReader = read
}

// OrgPolicy is the org policy over the repo at root, or nil without one.
func OrgPolicy(root string) (*Policy, error) {
	if policyReader == nil {
		return nil, nil
	}
	return policyReader(root)
}

// apply joins the policy with repo's config, which is nil without a file.
// It fails each repo key that loosens the policy by name.
func (p *Policy) apply(repo *Config) (*Config, error) {
	var merged Config
	if repo != nil {
		merged = *repo
	}
	merged.warnings = slices.Concat(merged.warnings, p.warnings)
	errs := []error{
		p.policy(&merged), p.required(&merged), p.profiles(&merged),
		p.versions(&merged), p.bundles(&merged), p.approvers(&merged), p.agent(&merged),
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &merged, nil
}

// loosens is the error for a repo key that loosens the policy.
func (p *Policy) loosens(key, why string) error {
	return fmt.Errorf("%s sets %s, which loosens the org policy in %s: %s; remove it from %s", FileName, key, p.Where(), why, FileName)
}

// policy takes the org's policy unless the repo sets one, refusing external
// under an org policy of org.
func (p *Policy) policy(c *Config) error {
	switch {
	case p.Policy == "":
		return nil
	case c.Policy == "":
		c.Policy = p.Policy
	case p.Policy == "org" && c.Policy != "org":
		return p.loosens("policy "+c.Policy, "the org runs every check as the shared bar")
	}
	return nil
}

// required joins the org's required checks to the repo's. A repo may not
// turn one off or leave one out of its checks list.
func (p *Policy) required(c *Config) error {
	var errs []error
	for _, name := range p.RequiredChecks {
		if slices.Contains(c.DisabledChecks, name) {
			errs = append(errs, p.loosens("disabledChecks", "it turns off "+name+", which the org requires"))
		}
		if len(c.LegacyChecks) > 0 && !slices.Contains(c.LegacyChecks, name) {
			errs = append(errs, p.loosens("checks", "it leaves out "+name+", which the org requires"))
		}
	}
	c.RequiredChecks = union(p.RequiredChecks, c.RequiredChecks)
	return errors.Join(errs...)
}

// profiles takes the org's profiles unless the repo lists its own, which
// must hold every profile the org runs.
func (p *Policy) profiles(c *Config) error {
	if len(c.Profiles) == 0 {
		c.Profiles = slices.Clone(p.Profiles)
		return nil
	}
	return p.leftOut(c.Profiles)
}

// leftOut is the error for each org profile that repo, the repo's own list,
// lacks. It uses today's names, so it also gives the policy's warnings, which
// a failed load would lose.
func (p *Policy) leftOut(repo []string) error {
	var errs []error
	for _, name := range p.Profiles {
		if !slices.Contains(repo, name) {
			errs = append(errs, p.loosens("profiles", "it leaves out "+name+", which the org runs"))
		}
	}
	if len(errs) == 0 {
		return nil
	}
	for _, warning := range p.warnings {
		errs = append(errs, errors.New(warning))
	}
	return errors.Join(errs...)
}

// versions joins the org's pins to the repo's, refusing a repo pin of a
// key the org pins to another version.
func (p *Policy) versions(c *Config) error {
	if len(p.CheckVersions) == 0 {
		return nil
	}
	merged := map[string]string{}
	maps.Copy(merged, c.CheckVersions)
	var errs []error
	for _, key := range slices.Sorted(maps.Keys(p.CheckVersions)) {
		errs = append(errs, p.repins(key, c.CheckVersions))
		merged[key] = p.CheckVersions[key]
	}
	c.CheckVersions = merged
	return errors.Join(errs...)
}

// repins is the error for a repo pin of key, among pins, at a version other
// than the org's, else nil.
func (p *Policy) repins(key string, pins map[string]string) error {
	if got, ok := pins[key]; ok && got != p.CheckVersions[key] {
		return p.loosens(fmt.Sprintf("checkVersions %q to %s", key, got), "the org pins it to "+p.CheckVersions[key])
	}
	return nil
}

// bundles joins the org's bundles to the repo's, refusing a repo bundle of
// a repo the org names at another version.
func (p *Policy) bundles(c *Config) error {
	merged := slices.Clone(p.Bundles)
	var errs []error
	for _, b := range c.Bundles {
		i := slices.IndexFunc(p.Bundles, func(o Bundle) bool { return strings.EqualFold(o.Repo, b.Repo) })
		switch {
		case i < 0:
			merged = append(merged, b)
		case p.Bundles[i].Version != b.Version:
			errs = append(errs, p.loosens("bundles "+b.Repo+" "+b.Version, "the org names it at "+p.Bundles[i].Version))
		}
	}
	c.Bundles = merged
	return errors.Join(errs...)
}

// approvers takes the org's Plan approvers unless the repo lists some of
// them, refusing a repo that names anyone else.
func (p *Policy) approvers(c *Config) error {
	if len(p.PlanApprovers) == 0 {
		return nil
	}
	if len(c.PlanApprovers) == 0 {
		c.PlanApprovers = slices.Clone(p.PlanApprovers)
		return nil
	}
	var errs []error
	for _, login := range c.PlanApprovers {
		if !slices.ContainsFunc(p.PlanApprovers, func(o string) bool { return strings.EqualFold(o, login) }) {
			errs = append(errs, p.loosens("planApprovers", "it names "+login+", whom the org does not list"))
		}
	}
	return errors.Join(errs...)
}

// agent takes the org's agent account, refusing a repo that names another.
func (p *Policy) agent(c *Config) error {
	if p.AgentAccount == "" {
		return nil
	}
	if c.AgentAccount != "" && !strings.EqualFold(c.AgentAccount, p.AgentAccount) {
		return p.loosens("agentAccount", "the org's agents write as "+p.AgentAccount)
	}
	c.AgentAccount = p.AgentAccount
	return nil
}

// union is a, then each name of b that a lacks, or nil when both are empty.
func union(a, b []string) []string {
	out := slices.Clone(a)
	for _, name := range b {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}
