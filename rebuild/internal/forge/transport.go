// Package forge reads and writes GitHub and GitLab behind one interface.
package forge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	RequestTimeout = 30 * time.Second
	MaxBody        = 32 << 20
)

// Calls counts the requests this process sent to a forge.
var Calls atomic.Int64

// GitHubTransport, when set, wraps every GitHub request.
var GitHubTransport func(http.RoundTripper) http.RoundTripper

type countRequests struct{}

func (countRequests) RoundTrip(r *http.Request) (*http.Response, error) {
	Calls.Add(1)
	return http.DefaultTransport.RoundTrip(r)
}

// HTTPClient sends counted requests with the forge timeout.
func HTTPClient() *http.Client {
	return &http.Client{Transport: countRequests{}, Timeout: RequestTimeout}
}

type bodyLimit struct{}

// capBodies refuses a body over the limit instead of cutting it. An error
// answer is read whole here, because the client libraries read it unbounded.
type capBodies struct{ next http.RoundTripper }

func (c capBodies) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := c.next.RoundTrip(req)
	if err != nil || resp.Body == nil {
		return resp, err
	}
	limit, ok := req.Context().Value(bodyLimit{}).(int64)
	if !ok {
		limit = MaxBody
	}
	what := req.Method + " " + req.URL.Path
	if resp.StatusCode/100 == 2 {
		resp.Body = &cappedBody{ReadCloser: resp.Body, left: limit, limit: limit, what: what}
		return resp, nil
	}
	raw, err := readCapped(resp.Body, what, limit)
	_ = resp.Body.Close()
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	return resp, nil
}

type cappedBody struct {
	io.ReadCloser
	left, limit int64
	what        string
}

func (b *cappedBody) Read(p []byte) (int, error) {
	if b.left < 0 {
		return 0, overCap(b.what, b.limit)
	}
	if int64(len(p)) > b.left+1 {
		p = p[:b.left+1]
	}
	n, err := b.ReadCloser.Read(p)
	if b.left -= int64(n); b.left < 0 {
		return n - 1, overCap(b.what, b.limit)
	}
	return n, err
}

type overCapError struct{ limit int64 }

func (e *overCapError) Error() string {
	return fmt.Sprintf("forge response body exceeds the %d-byte cap", e.limit)
}

func overCap(what string, limit int64) error {
	return kit.Unverifiable(fmt.Sprintf("%s: response body exceeds the %d-byte forge body cap — refused, never read as a truncated answer",
		what, limit), &overCapError{limit})
}

// OverCap reports a body refused for its size.
func OverCap(err error) bool { var e *overCapError; return errors.As(err, &e) }

func readCapped(body io.Reader, what string, limit int64) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(body, limit+1))
	if int64(len(raw)) > limit {
		return nil, overCap(what, limit)
	}
	return raw, err
}

// ReadBody reads a forge answer up to the cap.
func ReadBody(body io.Reader, what string) ([]byte, error) { return readCapped(body, what, MaxBody) }

type contextTransport struct {
	ctx  context.Context
	next http.RoundTripper
}

// RoundTrip ends the request when either context does.
func (t contextTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(t.ctx, cancel)
	if t.ctx.Err() != nil {
		cancel()
	}
	done := func() { stop(); cancel() }
	resp, err := t.next.RoundTrip(r.WithContext(ctx))
	if err != nil {
		done()
		return resp, err
	}
	resp.Body = closeThen{resp.Body, done}
	return resp, nil
}

type closeThen struct {
	io.ReadCloser
	done func()
}

func (b closeThen) Close() error { defer b.done(); return b.ReadCloser.Close() }

// APIError is an answer with an error status.
type APIError struct {
	Status       int
	Method, Path string
	Body         string
	Message      string
	limited      bool
}

func (e *APIError) Error() string {
	text := fmt.Sprintf("forge API %s %s returned HTTP %d", e.Method, e.Path, e.Status)
	if e.Body != "" {
		text += ": " + e.Body
	}
	return text
}

func statusOf(err error) int {
	var e *APIError
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}

func NotFound(err error) bool  { return statusOf(err) == http.StatusNotFound }
func Forbidden(err error) bool { return statusOf(err) == http.StatusForbidden }
func RateLimited(err error) bool {
	var e *APIError
	return errors.As(err, &e) && (e.Status == http.StatusTooManyRequests || e.limited)
}

// RateLimitText matches what GitHub says when it limits a caller.
var RateLimitText = regexp.MustCompile(`(?i)secondary rate limit|(http )?429|too many requests`)

// ErrEmptyRepo means the repository has no commits yet.
var ErrEmptyRepo = errors.New("forge repository has no commits (empty repository)")

// ErrHoldNotApplicable means the forge has no merge holds.
var ErrHoldNotApplicable = errors.New("merge-hold: not applicable on this forge")

type tokenMissing struct{ *kit.DeskError }

func (e *tokenMissing) Unwrap() error { return e.DeskError }

// TokenMissing reports a request that had no minted token to go out with.
func TokenMissing(err error) bool { var e *tokenMissing; return errors.As(err, &e) }

// passing marks a failure that a smaller page may get past.
type passing struct{ *kit.DeskError }

func (e *passing) Unwrap() error { return e.DeskError }

func isPassing(err error) bool {
	if RateLimited(err) {
		return false
	}
	var p *passing
	if errors.As(err, &p) {
		return true
	}
	switch statusOf(err) {
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// unknown builds the usual could-not-check error.
func unknown(format string, args ...any) error {
	return kit.Unverifiable(fmt.Sprintf(format, args...), nil)
}
func refuse(format string, args ...any) error { return kit.Refused(fmt.Sprintf(format, args...)) }

func because(err error, format string, args ...any) error {
	return kit.Unverifiable(fmt.Sprintf(format, args...), err)
}

func (r Repo) valid() bool { return ValidSlug(r.Slug()) }

var slugPart = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// ValidSlug accepts exactly one owner/name pair.
func ValidSlug(s string) bool {
	owner, name, ok := strings.Cut(s, "/")
	for _, p := range []string{owner, name} {
		ok = ok && p != "." && p != ".." && slugPart.MatchString(p)
	}
	return ok
}

// RepoOf splits a slug at its first slash.
func RepoOf(slug string) Repo { owner, name, _ := strings.Cut(slug, "/"); return Repo{owner, name} }

// RefPath checks a ref such as heads/x and drops a leading refs/.
func RefPath(ref string) (string, error) {
	r := strings.TrimPrefix(ref, "refs/")
	if r == "" {
		return "", unknown("refusing an empty ref path — DeleteRef addresses a ref inside the repo, not an endpoint")
	}
	if strings.HasPrefix(r, "/") || strings.HasSuffix(r, "/") {
		return "", unknown("refusing ref %q: a ref path has no leading or trailing separator", ref)
	}
	if !strings.Contains(r, "/") {
		return "", unknown("refusing ref %q: a ref path must be namespaced (\"heads/<branch>\", \"tags/<tag>\", \"heads/dispatch/<key>\")", ref)
	}
	return r, checkRefParts(ref, r)
}

func checkRefParts(ref, path string) error {
	for _, p := range strings.Split(path, "/") {
		why := ""
		switch {
		case p == "":
			why = "it has an empty path component"
		case p == "." || p == "..":
			why = fmt.Sprintf("%q would traverse out of the ref namespace", p)
		case p[0] == '.':
			why = "a component may not begin with a dot"
		case p[0] == '-':
			why = "a component may not begin with a dash (it would read as an option)"
		case strings.HasSuffix(p, ".lock"):
			why = "a component may not end in .lock"
		case strings.Contains(p, ".."):
			why = fmt.Sprintf("%q contains \"..\"", p)
		case strings.Contains(p, "@{"):
			why = fmt.Sprintf("%q contains the reflog sequence \"@{\"", p)
		default:
			for _, r := range p {
				if r < 0x20 || strings.ContainsRune(" ~^:?*[\\\x7f%#\"'<>|&;$`\n\r\t", r) {
					why = fmt.Sprintf("component %q carries the forbidden character %q", p, r)
					break
				}
			}
		}
		if why != "" {
			return unknown("refusing ref %q: %s", ref, why)
		}
	}
	return nil
}

// ParseTarget reads the kind a caller named.
func ParseTarget(s string) (Target, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "issue":
		return TargetIssue, nil
	case "change", "pr", "mr":
		return TargetChange, nil
	}
	return "", refuse("refused: unknown target kind %q (want one of: issue, mr; pr is an alias of mr)", s)
}

func (t Target) check(call string, repo Repo, number int) error {
	if t == TargetIssue || t == TargetChange {
		return nil
	}
	return refuse("refused: %s: unknown target kind %q for %s#%d", call, string(t), repo.Slug(), number)
}

func (c LabelChange) requireTarget() error {
	if c.Target == TargetIssue || c.Target == TargetChange {
		return nil
	}
	return refuse("refusing to apply labels with no target kind (LabelChange.Target=%q) — "+
		"say whether the number is an issue or a change; on GitLab the two are separate sequences", string(c.Target))
}

func (s ChangeStates) any() bool { return s.Open || s.Merged || s.Closed }

// Want says whether a change in this state was asked for.
func (s ChangeStates) Want(state string) bool {
	switch strings.ToUpper(strings.TrimSpace(state)) {
	case "OPEN":
		return s.Open
	case "MERGED":
		return s.Merged
	case "CLOSED":
		return s.Closed
	}
	return false
}

func (q IssueListQuery) check() error {
	if q.State != "open" && q.State != "closed" && q.State != "all" {
		return refuse("issue list: unknown state %q (want open, closed or all)", q.State)
	}
	if strings.Contains(q.Label, ",") {
		return refuse("issue list: label %q contains a comma, which the forge reads as a list of labels — one label only", q.Label)
	}
	return nil
}

// RunID checks a run's number.
func RunID(run RunRef) (int64, error) {
	id := strings.TrimSpace(run.ID)
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 || strconv.FormatInt(n, 10) != id {
		return 0, unknown("could-not-check: run id %q is not a bare positive integer — "+
			"a run is addressed by the forge's own id, never a path", kit.StripControl(run.ID))
	}
	return n, nil
}

func (in RunWorkflowInput) ref() (string, error) {
	r := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(in.Ref), "refs/heads/"), "refs/tags/")
	if r == "" {
		return "", unknown("could-not-check: a run needs a branch or tag to run on — the ref is empty")
	}
	return r, checkRefParts(in.Ref, r)
}

func (in RunWorkflowInput) checkInputs() error {
	for k := range in.Inputs {
		if strings.TrimSpace(k) == "" || strings.ContainsAny(k, " =[]\n\r\t") {
			return unknown("could-not-check: run input name %q is not a plain name", kit.StripControl(k))
		}
	}
	return nil
}

func (in ApproveGateInput) name() (string, error) {
	g := strings.TrimSpace(in.Gate)
	if g == "" || kit.StripControl(g) != g {
		return "", unknown("could-not-check: gate name %q is empty or not printable", kit.StripControl(in.Gate))
	}
	return g, nil
}

// ParseGateShape reads the kind of gate a caller named; empty means the forge's own.
func ParseGateShape(s string) (string, error) {
	switch t := strings.TrimSpace(s); t {
	case "", GateEnvironment, GateManualJob:
		return t, nil
	}
	return "", unknown("could-not-check: %q is not a gate shape — the shapes are %q and %q", s, GateEnvironment, GateManualJob)
}

// Bounds on what a run's log may hold.
const (
	logPartKeep = 4 << 20
	logMaxBytes = 64 << 20
	logMaxParts = 200
	maxLogPages = 25
)

var errLogTooLong = errors.New("run log exceeds its read bound")

// logTail counts what it is given, up to a limit, and keeps the end of it.
type logTail struct {
	keep int
	n    int64
	buf  []byte
}

func (s *logTail) Write(p []byte) (int, error) {
	if s.n+int64(len(p)) > logMaxBytes {
		return 0, errLogTooLong
	}
	s.n += int64(len(p))
	s.buf = append(s.buf, p...)
	if s.keep > 0 && len(s.buf) > 2*s.keep {
		s.buf = append(s.buf[:0], s.buf[len(s.buf)-s.keep:]...)
	}
	return len(p), nil
}

func (s *logTail) tail() (string, bool) {
	if s.keep > 0 && len(s.buf) > s.keep {
		s.buf = s.buf[len(s.buf)-s.keep:]
	}
	return string(s.buf), s.keep > 0 && s.n > int64(s.keep)
}

func quoted(names []string) string {
	if len(names) == 0 {
		return "nothing"
	}
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = strconv.Quote(kit.StripControl(n))
	}
	return strings.Join(q, ", ")
}
