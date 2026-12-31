package deskkit

// forgetransport.go — the transport of the GitHub backends ResolveForge builds.
//
// Every one of them sends through the shared read layer (forgesharedreads.go) and, under it, the
// counting transport. A caller may install a wrapper between the two: it sees exactly the
// requests that go to the forge, with the validators the layer adds and the 304s that answer them.
// deskboard's per-sweep cost meter and quota floor is the one user (issue #2421). It sits beside
// SetGitHubCustodyMinter for the same reason that hook exists: the resolver stays the single
// construction site, and the caller's own behaviour is handed in.
//
// The wrapper sees each request AFTER go-gh's header layer (the Authorization header is already
// set). It is never applied to the CI workflow-token backend (ReadOnlyForgeForCIToken) or to the
// GitLab backend, and neither is the layer.

import (
	"net/http"

	"github.com/medici-finance/assay/gitcore"
)

// GitHubTransportWrapper wraps the base round-tripper a resolved GitHub backend sends
// through and returns the one it should use instead.
type GitHubTransportWrapper func(base http.RoundTripper) http.RoundTripper

// githubTransportWrapper is the installed wrapper; nil in every tool but the one that opts in.
var githubTransportWrapper GitHubTransportWrapper

// SetGitHubTransport installs fn as the wrapper ResolveForge applies to every GitHub backend
// it constructs in this process. Passing nil removes it.
func SetGitHubTransport(fn GitHubTransportWrapper) {
	githubTransportWrapper = fn
}

// githubSeamClient is the client ResolveForge hands a GitHub backend: the shared read layer over
// the installed wrapper, if any, over the counting transport. Only what reaches the last one is a
// forge call.
func githubSeamClient() *http.Client {
	next := countRoundTrips(http.DefaultTransport)
	if githubTransportWrapper != nil {
		next = githubTransportWrapper(next)
	}
	return &http.Client{Transport: countedTransport{next: sharedReadTransport(next)}, Timeout: ForgeRequestTimeout}
}

// countingTransport counts each actual HTTP round-trip for the local perf record
// (perf.go) and delegates. An explicitly supplied invocation observer additionally
// wraps response-body lifetime without reading ahead, buffering or changing its
// bytes/errors. No observer retains the existing count-and-delegate path.
// It lives here, beside the transport seam, so the perf files themselves import no network
// package at all.
// countedTransport marks a composed adapter whose leaf already counts attempts.
// The outer adapter may refuse locally; only the leaf represents HTTP work.
type countedTransport struct{ next http.RoundTripper }

func (c countedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return c.next.RoundTrip(req)
}

type countingTransport struct {
	next   http.RoundTripper
	mirror *mirrorAttemptState
}

func (c countingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if c.mirror != nil {
		return c.mirror.roundTrip(c.next, req)
	}
	perfCountForgeCall()
	resp, err := observeRoundTrip(c.next, req)
	if resp != nil {
		noteForgeLimit(resp.Header)
	}
	return resp, err
}

// countRoundTrips wraps rt (http.DefaultTransport when nil) in the counting transport. A
// transport already counting is returned as is, so a double install never double-counts.
func countRoundTrips(rt http.RoundTripper) http.RoundTripper {
	if rt == nil {
		rt = http.DefaultTransport
	}
	switch rt.(type) {
	case countingTransport, countedTransport:
		return rt
	}
	return countingTransport{next: rt}
}

// gatewayTransport adds the header of a gateway in front of GitLab. A transport already counting
// stays recognisable as one, so countRoundTrips does not count it again.
func gatewayTransport(rt http.RoundTripper) http.RoundTripper {
	switch rt.(type) {
	case countingTransport, countedTransport:
		return countedTransport{next: gitcore.GatewayTransport(rt)}
	}
	return gitcore.GatewayTransport(rt)
}

// countingClient returns a COPY of c whose transport counts round-trips (a fresh client on
// http.DefaultTransport when c is nil). The caller's client is never mutated, so a test
// client shared across backends keeps exactly the transport it was built with.
func countingClient(c *http.Client) *http.Client {
	cp := boundedCopy(c)
	cp.Transport = countRoundTrips(cp.Transport)
	return cp
}
