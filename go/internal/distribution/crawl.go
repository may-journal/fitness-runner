package distribution

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"sync/atomic"
	"time"
)

// crawlSpeed and crawlSeconds say when a download crawls. It stays under
// that many bytes a second for that many seconds in a row.
const (
	crawlSpeed   = 100_000
	crawlSeconds = 5
)

// errCrawled marks a download dropped for crawling, which a new connection
// usually cures.
var errCrawled = errors.New("the server sent under 100 KB/s for 5 seconds, so run it again")

// crawlWaits are the pauses between the 4 tries of a bundle download.
var crawlWaits = []time.Duration{2 * time.Second, 2 * time.Second, 2 * time.Second}

// dropCrawls is a transport that drops a crawling download. Each request
// opens its own connection, so a retry never lands on the one that crawled.
type dropCrawls struct{}

// patientClient waits for a slow answer to the last try of a download on a
// self-hosted runner. Its 210 seconds fit the 5 minutes of the shortest jobs.
var patientClient = &http.Client{Timeout: 210 * time.Second, Transport: ownConnection{}}

// ownConnection is a transport that opens a connection for each request.
type ownConnection struct{}

// RoundTrip sends request over a connection of its own.
func (ownConnection) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.Close = true
	return http.DefaultTransport.RoundTrip(request)
}

// triesOf runs try through client, and its last of the tries of crawlWaits
// through patientClient on a self-hosted runner.
func triesOf(client *http.Client, try func(*http.Client) error) func() error {
	left := len(crawlWaits)
	return func() error {
		if left == 0 && os.Getenv(downloadsDirEnv) != "" {
			client = patientClient
		}
		left--
		return try(client)
	}
}

// RoundTrip sends request and watches how fast its answer's body arrives.
func (dropCrawls) RoundTrip(request *http.Request) (*http.Response, error) {
	ctx, drop := context.WithCancelCause(request.Context())
	request = request.Clone(ctx)
	request.Close = true
	response, err := http.DefaultTransport.RoundTrip(request)
	if err != nil {
		drop(err)
		return nil, err
	}
	body := &watchedBody{ReadCloser: response.Body, ctx: ctx, drop: drop}
	go body.watch()
	response.Body = body
	return response, nil
}

// watchedBody is a response body that counts the bytes read from it.
type watchedBody struct {
	io.ReadCloser
	ctx  context.Context
	drop context.CancelCauseFunc
	got  atomic.Int64
}

// Read counts what arrives, and says so when the download was dropped.
func (b *watchedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.got.Add(int64(n))
	if err != nil && errors.Is(context.Cause(b.ctx), errCrawled) {
		err = errCrawled
	}
	return n, err
}

// Close ends the watch with the body.
func (b *watchedBody) Close() error {
	b.drop(nil)
	return b.ReadCloser.Close()
}

// watch drops the download once it crawls, or returns when it ends.
func (b *watchedBody) watch() {
	second := time.NewTicker(time.Second)
	defer second.Stop()
	for slow := 0; slow < crawlSeconds; slow++ {
		select {
		case <-b.ctx.Done():
			return
		case <-second.C:
		}
		if b.got.Swap(0) >= crawlSpeed {
			slow = -1
		}
	}
	b.drop(errCrawled)
}
