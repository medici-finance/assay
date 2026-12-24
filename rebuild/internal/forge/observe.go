package forge

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

// Observer receives one performance observation for every request sent; the zero value observes nothing.
type Observer struct {
	Sink   *perfrec.Session
	Origin perfrec.Origin
}

// ObserverFor observes only when the command's own options chose a performance profile.
func ObserverFor(ctx perfrec.Context, s *perfrec.Session, origin perfrec.Origin) Observer {
	if ctx.Profile() == "" || s == nil {
		return Observer{}
	}
	return Observer{s, origin}
}

// ObserveAuth is a client whose requests are counted as authentication in the performance record.
func ObserveAuth(c *http.Client, ctx perfrec.Context, s *perfrec.Session) *http.Client {
	o := ObserverFor(ctx, s, perfrec.OriginDirect)
	if o.Sink == nil {
		return c
	}
	s.ObserveRequests()
	seen := *c
	next := c.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	seen.Transport = o.watch(next, perfrec.RequestAuthentication, false)
	return &seen
}

func (o Observer) watch(next http.RoundTripper, class perfrec.RequestClass, gitlab bool) http.RoundTripper {
	if o.Sink == nil {
		return next
	}
	return observing{next, o, class, gitlab}
}

type observing struct {
	http.RoundTripper
	to     Observer
	class  perfrec.RequestClass
	gitlab bool
}

func (o observing) RoundTrip(r *http.Request) (*http.Response, error) {
	seen := perfrec.RequestObservation{Class: o.class, Origin: cmp.Or(o.to.Origin, perfrec.OriginUnknown), Protocol: "rest", Resource: "core",
		Points: perfrec.Points{Coverage: perfrec.CoverageUnsupported, Unit: perfrec.UnitNone}}
	switch {
	case o.class == perfrec.RequestAuthentication:
		seen.Protocol, seen.Resource = "http", "authentication"
	case !o.gitlab && r.URL.Path == "/graphql":
		seen.Protocol, seen.Resource = "graphql", "graphql"
		seen.Points = perfrec.Points{Coverage: perfrec.CoverageUnknown, Unit: perfrec.UnitGitHubPoints}
	case o.gitlab && r.URL.Path == "/api/graphql":
		seen.Protocol, seen.Resource = "graphql", "complexity"
		seen.Points = perfrec.Points{Coverage: perfrec.CoverageUnknown, Unit: perfrec.UnitGitLabComplexity}
	case strings.HasPrefix(r.URL.Path, "/search/"):
		seen.Resource = "search"
	}
	b := &observedBody{start: time.Now(), sink: o.to.Sink, seen: seen}
	resp, err := o.RoundTripper.RoundTrip(r)
	if err != nil {
		b.seen.Outcome = outcome(0, err)
		b.finish(err)
		return resp, err
	}
	b.seen.Outcome = outcome(resp.StatusCode, nil)
	b.waits = seen.Protocol == "graphql" && resp.StatusCode/100 == 2
	b.priced = b.waits && r.Context().Value(priced{}) != nil
	b.ReadCloser = resp.Body
	cp := *resp
	cp.Body = b
	return &cp, nil
}

func outcome(status int, err error) string {
	if err != nil {
		var ne net.Error
		switch {
		case errors.Is(err, context.Canceled):
			return "cancelled"
		case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
			return "timeout"
		}
		return "error"
	}
	if status == http.StatusNotModified {
		return "304"
	}
	if status/100 >= 2 && status/100 <= 5 {
		return string(rune('0'+status/100)) + "xx"
	}
	return "error"
}

// observedBody reports its request once: when it is read to the end or, for a
// GraphQL answer, when it is closed.
type observedBody struct {
	io.ReadCloser
	start, end    time.Time
	sink          *perfrec.Session
	seen          perfrec.RequestObservation
	waits, priced bool
	mu            sync.Mutex
	once          sync.Once
	bytes         int64
	text          bytes.Buffer
}

func (b *observedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.mu.Lock()
	b.bytes += int64(n)
	if b.priced {
		b.text.Write(p[:n])
	}
	if err != nil && b.end.IsZero() {
		b.end = time.Now()
	}
	b.mu.Unlock()
	if err != nil && !(b.waits && err == io.EOF) {
		b.finish(err)
	}
	return n, err
}

func (b *observedBody) Close() error {
	err := b.ReadCloser.Close()
	b.finish(err)
	return err
}

func (b *observedBody) finish(err error) {
	b.once.Do(func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.end.IsZero() {
			b.end = time.Now()
		}
		ms, count := b.end.Sub(b.start).Milliseconds(), b.bytes
		b.seen.DurationMs, b.seen.DurationCoverage, b.seen.Bytes = &ms, perfrec.CoverageMeasured, &count
		if err != nil && err != io.EOF {
			b.seen.Outcome = outcome(0, err)
		}
		if b.priced {
			b.seen.Points = price(b.text.Bytes(), b.seen.Points)
		}
		b.sink.ObserveRequest(b.seen)
	})
}

// priced marks a request whose query also asks what it cost.
type priced struct{}

func withPrice(query, ask string) string {
	end := strings.LastIndex(query, "}")
	return query[:end] + " _assayPerf:" + ask + query[end:]
}

func price(raw []byte, p perfrec.Points) perfrec.Points {
	if p.Unit == perfrec.UnitGitLabComplexity && !json.Valid(raw) {
		return p
	}
	var env struct {
		Data struct {
			Meta map[string]json.RawMessage `json:"_assayPerf"`
		}
	}
	err := json.Unmarshal(raw, &env)
	value := env.Data.Meta[map[perfrec.PointUnit]string{perfrec.UnitGitHubPoints: "cost", perfrec.UnitGitLabComplexity: "score"}[p.Unit]]
	if err == nil && (len(value) == 0 || string(value) == "null") {
		return p
	}
	var n int64
	if err != nil || json.Unmarshal(value, &n) != nil || n < 0 {
		p.Coverage = perfrec.CoverageFailed
		return p
	}
	p.Coverage, p.Value = perfrec.CoverageMeasured, &n
	return p
}

// pricedQuery adds the cost question to the reads that may carry it.
func (g *GitHub) pricedQuery(query string) (string, bool) {
	if g.Observer.Sink == nil || g.base() != GitHubAPI || !strings.HasPrefix(query, strings.SplitN(commentsHead, "%s", 2)[0]) &&
		!slices.Contains([]string{openChangesQuery, listChangesQuery, reviewQueueQuery, listIssuesQuery, issueStateEventsQuery,
			issueTrustQuery, pullTrustQuery, issueEventsQuery, recordQuery, historyQuery, labelsQuery, commentsQuery,
			pendingQuery, pendingFilesQuery}, query) {
		return query, false
	}
	return withPrice(query, "rateLimit{cost}"), true
}
