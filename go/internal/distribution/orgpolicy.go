package distribution

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/may-journal/fitness-runner/go/pkg/conf"
	"github.com/may-journal/fitness-runner/go/pkg/gitx"
)

// orgPolicyRecord is one answer about an org's policy file: its text, or
// none when the org's .github repo holds no such file.
type orgPolicyRecord struct {
	Found bool   `json:"found"`
	Text  string `json:"text"`
	// Anonymous marks an answer read without a token, which a private
	// .github repo gives as a 404.
	Anonymous bool `json:"anonymous,omitempty"`
}

// orgPolicyFolder holds each org's recorded policy in the cache.
const orgPolicyFolder = "org-policy"

// ReadOrgPolicies makes every config load apply the repo's org policy, as
// OrgPolicies reads it. Without a cache folder, a load reads none.
func ReadOrgPolicies(log io.Writer) {
	if cache, err := CacheDir(); err == nil {
		conf.ReadPoliciesWith(OrgPolicies(cache, log))
	}
}

// OrgPolicies is the conf.PolicyReader the engine runs with, which reads each
// org's policy once per process as orgPolicy does.
func OrgPolicies(cache string, log io.Writer) conf.PolicyReader {
	var read sync.Map
	return func(root string) (*conf.Policy, error) {
		org := repoOrg(root)
		if org == "" {
			return nil, nil
		}
		once, _ := read.LoadOrStore(org, sync.OnceValues(func() (*conf.Policy, error) {
			return orgPolicy(cache, org, log)
		}))
		return once.(func() (*conf.Policy, error))()
	}
}

// repoOrg is the owner of root's GitHub origin, or "" without one.
func repoOrg(root string) string {
	slug, err := gitx.Repo(root).OriginSlug()
	if err != nil {
		return ""
	}
	org, _, _ := strings.Cut(slug, "/")
	return org
}

// orgPolicy reads org's policy from a record younger than indexFresh, else
// from GitHub, else from the last record, as log then says. Pre-commit
// reads only the record, as a commit asks the network nothing.
func orgPolicy(cache, org string, log io.Writer) (*conf.Policy, error) {
	dir := filepath.Join(cache, orgPolicyFolder)
	if record, ok := readFresh[orgPolicyRecord](dir, org+".json", indexFresh); ok && !lacksToken(record) {
		return policyOf(org, record)
	}
	if atCommit() {
		return lastPolicy(dir, org, nil, log)
	}
	record, err := askOrgPolicy(dir, org)
	if err != nil {
		return lastPolicy(dir, org, err, log)
	}
	recordFresh(dir, org+".json", record)
	return policyOf(org, record)
}

// committing is set by ReadRecordedPolicies, for the engine's commit-msg hook.
var committing bool

// ReadRecordedPolicies makes this process read only recorded policies, as
// a commit asks the network nothing.
func ReadRecordedPolicies() {
	committing = true
}

// atCommit reports whether this process runs for a commit's hook: the
// engine a hook started, or the installer git started as the hook.
func atCommit() bool {
	hook := filepath.Base(os.Args[0])
	return committing || os.Getenv("FITNESS_INTERNAL_HOOK") == "pre-commit" || hook == "pre-commit" || hook == "commit-msg"
}

// lacksToken reports whether record found no policy without a token, while
// this run has one that may read a private .github repo.
func lacksToken(record orgPolicyRecord) bool {
	return record.Anonymous && !record.Found && envToken() != ""
}

// askOrgPolicy reads org's policy from GitHub, unless a read in the last
// unansweredFresh failed, so one hook waits for GitHub once. That read's
// error is the one it repeats.
func askOrgPolicy(dir, org string) (orgPolicyRecord, error) {
	marker := org + "-unanswered.json"
	if why, ok := readFresh[string](dir, marker, unansweredFresh); ok {
		return orgPolicyRecord{}, errors.New(why + ", a minute ago")
	}
	record, err := fetchOrgPolicy(org)
	if err != nil {
		recordFresh(dir, marker, err.Error())
	}
	return record, err
}

// lastPolicy is org's last recorded policy however old, or none. A read
// that failed with err makes log name which one the run applies.
func lastPolicy(dir, org string, err error, log io.Writer) (*conf.Policy, error) {
	var last freshRecord[orgPolicyRecord]
	data, readErr := readCacheFile(filepath.Join(dir, org+".json"), maxMetadataBytes)
	recorded := readErr == nil && json.Unmarshal(data, &last) == nil
	if err != nil {
		fmt.Fprintf(log, "fitness: warning: could not read %s/.github/%s (%v), so this run applies %s\n", org, conf.PolicyFile, err, applied(recorded, last))
	}
	return policyOf(org, last.Value)
}

// applied names the policy a run falls back to: the last recorded one, or
// none when nothing recorded a policy file.
func applied(recorded bool, last freshRecord[orgPolicyRecord]) string {
	if recorded && last.Value.Found {
		return "the policy read " + last.Checked.Format(time.DateTime)
	}
	return "no org policy"
}

// policyOf parses a recorded answer, nil when the org has no policy file.
func policyOf(org string, record orgPolicyRecord) (*conf.Policy, error) {
	if !record.Found {
		return nil, nil
	}
	return conf.ParsePolicy(org, []byte(record.Text))
}

// fetchOrgPolicy asks GitHub's API for org's policy file, with GH_TOKEN or
// GITHUB_TOKEN when set, so a run starts no gh. A missing file is a record
// of none; any other failure is an error.
func fetchOrgPolicy(org string) (orgPolicyRecord, error) {
	ctx, cancel := context.WithTimeout(context.Background(), checkLookupTimeout)
	defer cancel()
	url := apiRoot() + "/repos/" + org + "/.github/contents/" + conf.PolicyFile
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return orgPolicyRecord{}, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	token := envToken()
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := lookupClient().Do(request)
	if err != nil {
		return orgPolicyRecord{}, err
	}
	defer response.Body.Close()
	record, err := policyAnswer(response)
	record.Anonymous = token == ""
	return record, err
}

// policyAnswer is the record one API answer makes: the file, none for 404,
// or an error naming any other status.
func policyAnswer(response *http.Response) (orgPolicyRecord, error) {
	switch response.StatusCode {
	case http.StatusNotFound:
		return orgPolicyRecord{}, nil
	case http.StatusOK:
		data, err := readBounded(response.Body, maxMetadataBytes)
		if err != nil {
			return orgPolicyRecord{}, err
		}
		return policyContents(data)
	}
	return orgPolicyRecord{}, fmt.Errorf("GitHub answered HTTP %d", response.StatusCode)
}

// fileContents is what GitHub's contents API says of one file.
type fileContents struct {
	Type     string `json:"type"`
	Name     string `json:"name"`
	Encoding string `json:"encoding"`
	Content  string `json:"content"`
}

// policyContents is the policy file a contents answer holds. An answer that
// is not that file, as a host other than GitHub may give, is an error.
func policyContents(data []byte) (orgPolicyRecord, error) {
	var file fileContents
	if json.Unmarshal(data, &file) != nil || file.Type != "file" || file.Name != conf.PolicyFile || file.Encoding != "base64" {
		return orgPolicyRecord{}, errors.New("GitHub's answer holds no " + conf.PolicyFile)
	}
	text, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(file.Content, "\n", ""))
	return orgPolicyRecord{Found: true, Text: string(text)}, err
}
