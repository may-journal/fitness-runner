package metadata

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"sync"

	"github.com/may-journal/fitness-runner/go/internal/distribution"
	"github.com/may-journal/fitness-runner/go/pkg/checkkit"
)

// GitHubAPI is the address of GitHub's API: GITHUB_API_URL, else api.github.com
// for github.com, else GitHubHost itself, as GitHub Enterprise Server serves it.
func GitHubAPI() *url.URL {
	if u, err := url.Parse(os.Getenv("GITHUB_API_URL")); err == nil && u.Host != "" {
		return u
	}
	host := GitHubHost()
	if host == "github.com" {
		host = "api.github.com"
	}
	return &url.URL{Scheme: "https", Host: host}
}

// probeGitHub probes GitHubAPI once per process. In a commit hook a timed-out
// probe is recorded for a minute, so the commit's other hook waits no more.
var probeGitHub = sync.OnceValue(func() string {
	api := GitHubAPI()
	proxy := proxyFor(api)
	if distribution.SilentProbeRecorded(api.Host, proxy) {
		return api.Host
	}
	err := checkkit.Probe(api)
	if err == nil {
		return ""
	}
	if timedOut(err) {
		distribution.RecordSilentProbe(api.Host, proxy)
	}
	return api.Host
})

// proxyFor is the full URL of the proxy api goes through, or empty for none.
func proxyFor(api *url.URL) string {
	if u, err := checkkit.ProxyFor(api); err == nil && u != nil {
		return u.String()
	}
	return ""
}

// timedOut reports whether err is a probe that got no answer in time, not a
// refusal, which the next probe answers quickly anyway.
func timedOut(err error) bool {
	var netErr net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout())
}

// UnreachableGitHub probes GitHub's API host once per process and returns it
// when silent. A commit hook reuses the record its other hook made within a
// minute, so one commit waits for one probe.
func UnreachableGitHub() string {
	return probeGitHub()
}
