package forgereads

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Options wires the layer to its program.
type Options struct {
	// Next sends what the layer does not answer.
	Next http.RoundTripper
	// Root is the directory everything is kept under. An error turns the layer off.
	Root func() (string, error)
	// Identity names the admission a token was granted: which App, which installation, which
	// permissions. "" is "not known", and then the token is its own admission.
	Identity func(token string) string
	// TryLock takes an exclusive advisory lock without waiting, Unlock releases it, and IsBusy
	// recognises the refusal of one that is held.
	TryLock func(*os.File) error
	Unlock  func(*os.File) error
	IsBusy  func(error) bool
	// WritesOnly passes every read on untouched, and only tells the host about writes.
	WritesOnly bool
	// Process is the program this transport works for; nil is Current.
	Process *Process
}

// Transport is the layer. It is safe for concurrent use.
type Transport struct {
	o Options
	p *Process
}

// New returns the layer over o.Next.
func New(o Options) *Transport {
	if o.Process == nil {
		o.Process = Current
	}
	return &Transport{o: o, p: o.Process}
}

// Next is the transport under this one, for a caller that must have the forge's own answer to
// every attempt.
func (t *Transport) Next() http.RoundTripper { return t.o.Next }

// HeldError stands for a connection failure another process had, for one that waited with it.
type HeldError struct{ Msg string }

func (e *HeldError) Error() string   { return e.Msg }
func (e *HeldError) Timeout() bool   { return false }
func (e *HeldError) Temporary() bool { return true }

var _ net.Error = (*HeldError)(nil)

// read is one lookup under way. token is the digest of the credential, admission of what it was
// granted; the token itself is kept nowhere.
type read struct {
	*Transport
	question
	req                      *http.Request
	root, key, path          string
	token, admission, accept string
	waited                   bool
	floor                    int64 // what this read must be younger than, as of its beginning
}

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	q := ask(req)
	if q.kind == bypass || t.o.WritesOnly && q.kind != write {
		return t.pass(req, q)
	}
	root, err := t.o.Root()
	if err != nil {
		root = ""
	}
	if q.kind == write {
		return t.write(req, q, root)
	}
	t.p.add(func(c *Counters) { c.Lookup++ })
	r := &read{Transport: t, question: q, req: req, root: root, accept: req.Header.Get("Accept"), floor: t.p.floor(q)}
	if root == "" {
		t.p.add(func(c *Counters) { c.Miss++ })
		return t.pass(req, q)
	}
	r.identify()
	if !t.p.mayJoin(r.key) {
		return r.fetch()
	}
	return r.join()
}

// pass sends a read as it is. The command holds its answer like any other, so reads after it are
// held to it.
func (t *Transport) pass(req *http.Request, q question) (*http.Response, error) {
	resp, err := t.o.Next.RoundTrip(req)
	if err == nil && q.resource != "" { // "" is not the forge
		t.p.took("", q, t.p.moment())
		resp.Body = readCloser{resp.Body, t.atEnd(resp.Body, q)}
	}
	return resp, err
}

// atEnd closes body and notes that only then the command has all of the answer.
func (t *Transport) atEnd(body io.Closer, q question) io.Closer {
	return closer(func() error {
		t.p.took("", q, t.p.moment())
		return body.Close()
	})
}

// identify works out under whom and where the answer is kept.
func (r *read) identify() {
	f := strings.Fields(r.req.Header.Get("Authorization"))
	secret := f[len(f)-1]
	r.token = sumHex([]byte("token\n" + secret))
	r.admission = r.token
	if r.o.Identity != nil {
		if id := r.o.Identity(secret); id != "" {
			r.admission = sumHex([]byte("admission\n" + id))
		}
	}
	var b strings.Builder
	for _, part := range []string{r.admission, r.req.Method, r.req.URL.String(), r.accept, r.req.Header.Get("X-GitHub-Api-Version"), string(r.body)} {
		b.WriteString(strconv.Itoa(len(part)) + ":" + part)
	}
	r.key = sumHex([]byte(b.String())) + restSuffix
	if r.kind == query {
		r.key = strings.TrimSuffix(r.key, restSuffix) + querySuffix
	}
	r.path = filepath.Join(r.root, "http", repoDir(r.repo), r.key)
}

// repoDir is the directory of one repository's answers, "_" for what is about none.
func repoDir(repo string) string {
	if repo == "" {
		return "_"
	}
	return strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' {
			return c
		}
		return '_'
	}, strings.Replace(repo, "/", "__", 1))
}

// write sends a write and makes every answer from before its end unusable: in this process, which
// from here on asks the forge itself, and for the others on this host. It is recorded on both sides
// of the request, whatever comes back, because a write that failed may have been done.
func (t *Transport) write(req *http.Request, q question, root string) (*http.Response, error) {
	t.p.sentWrite()
	note := func() {
		if at, ok := t.p.now(); ok && t.p.ok && root != "" {
			noteWrite(root, q.repo, t.p.boot, at)
			noteWrite(root, everywhere, t.p.boot, at)
		}
	}
	note()
	resp, err := t.o.Next.RoundTrip(req)
	note()
	return resp, err
}

// wrote is the latest write that could have changed the answer: to its repository or to one the
// write did not name, and for a read about no one repository, any.
func (r *read) wrote() (int64, bool) {
	now, ok := r.p.now()
	if !ok {
		return 0, false
	}
	if r.repo == "" {
		return lastWrite(r.root, everywhere, r.p.boot, now)
	}
	here, ok := lastWrite(r.root, r.repo, r.p.boot, now)
	unnamed, ok2 := lastWrite(r.root, "", r.p.boot, now)
	return max(here, unnamed), ok && ok2
}

// young says whether an answer to a request sent at started, in boot, is one this read may take.
func (r *read) young(boot string, started, ended int64) bool {
	now, ok := r.p.now()
	return ok && boot == r.p.boot && started > r.floor && started <= ended && ended <= now && now-started <= int64(maxShareAge)
}

// stored returns the stored answer when this read may take it.
func (r *read) stored() *Entry {
	var head Entry
	if _, ok := readFile(r.path, &head, false); !ok || !head.about(r.path, r.req.URL.String(), r.accept) || !r.young(head.Boot, head.Started, head.Ended) {
		return nil
	}
	e := r.load() // the file may have been replaced since: judge what was read
	if e == nil || !r.young(e.Boot, e.Started, e.Ended) {
		return nil
	}
	if last, ok := r.wrote(); !ok || e.Started <= last {
		return nil
	}
	return e
}

func (r *read) load() *Entry { return LoadEntry(r.path, r.req.URL.String(), r.accept) }

func (r *read) holdPath(resource string) string {
	return filepath.Join(r.root, "holds", r.admission[:32]+"-"+resource)
}

const anyResource = "any"

// outcomes are the places a failure of this read may be recorded.
func (r *read) outcomes() []string {
	return []string{r.path + ".out", r.holdPath(r.resource), r.holdPath(anyResource)}
}

// heldFailure returns the recorded failure this read may take instead of asking: one of an attempt
// made since this process started, that came after what this read is held to. It says nothing about
// what the forge holds, so its attempt need not have started after that.
func (r *read) heldFailure() *outcome {
	for _, path := range r.outcomes() {
		o := loadOutcome(path)
		now, ok := r.p.now()
		if ok && o != nil && o.Boot == r.p.boot && o.Started > r.p.born && o.Ended > r.floor && o.Ended <= now && now < o.Until && !r.p.knowsFailure(r.key, o.ID) {
			return o
		}
	}
	return nil
}

// join answers from what another process fetched, or fetches for everybody while the others wait.
func (r *read) join() (*http.Response, error) {
	ctx := r.req.Context()
	limit := time.Now().Add(waitMax)
	if d, ok := ctx.Deadline(); ok {
		if half := time.Now().Add(time.Until(d) / 2); half.Before(limit) {
			limit = half
		}
	}
	var lock *os.File
	defer func() {
		if lock != nil {
			_ = lock.Close()
		}
	}()
	for pause := 2 * time.Millisecond; ; pause = min(pause*3/2, 25*time.Millisecond) {
		if e := r.stored(); e != nil {
			return r.hit(e), nil
		}
		if o := r.heldFailure(); o != nil {
			if o.Plain {
				return r.fetch()
			}
			return r.fail(o)
		}
		if lock == nil {
			if lock = openLock(r.path + ".lock"); lock == nil {
				return r.fetch()
			}
		}
		err := r.o.TryLock(lock)
		if err == nil {
			defer func() { _ = r.o.Unlock(lock) }()
			// The one before may have finished between the look and the lock.
			if e := r.stored(); e != nil {
				return r.hit(e), nil
			}
			if o := r.heldFailure(); o != nil && !o.Plain {
				return r.fail(o)
			}
			return r.fetch()
		}
		if !r.o.IsBusy(err) {
			return r.fetch()
		}
		r.waited = true
		if r.p.gaveUp() || !time.Now().Before(limit) {
			r.p.giveUp()
			r.p.add(func(c *Counters) { c.WaitAbandon++ })
			return r.fetch()
		}
		timer := time.NewTimer(min(pause, max(time.Until(limit), 0)))
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			r.p.add(func(c *Counters) { c.WaitAbandon++ })
			r.dropBody()
			return nil, ctx.Err()
		}
	}
}

func openLock(path string) *os.File {
	open := func() (*os.File, error) { return os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) }
	f, err := open()
	if errors.Is(err, os.ErrNotExist) && os.MkdirAll(filepath.Dir(path), 0o700) == nil {
		f, err = open()
	}
	if err != nil {
		return nil
	}
	return f
}

// dropBody closes the request body, as a RoundTripper must when it does not send it.
func (r *read) dropBody() {
	if r.req.Body != nil {
		_ = r.req.Body.Close()
	}
}

func (r *read) hit(e *Entry) *http.Response {
	r.p.add(func(c *Counters) {
		c.Hit++
		if r.waited {
			c.WaitShared++
		}
	})
	r.p.took(r.key, r.question, e.Ended)
	r.dropBody()
	return r.replay(http.StatusOK, e.Headers, e.Body, e)
}

func (r *read) fail(o *outcome) (*http.Response, error) {
	r.p.add(func(c *Counters) { c.WaitFailed++ })
	r.p.sawFailure(r.key, o.ID)
	r.dropBody()
	if o.Status == 0 {
		return nil, &HeldError{Msg: o.Err}
	}
	if n, err := strconv.ParseInt(o.Headers["Retry-After"], 10, 64); err == nil {
		now, _ := r.p.now()
		o.Headers["Retry-After"] = strconv.FormatInt(max(1, n-(now-o.Started)/int64(time.Second)), 10)
	}
	return r.replay(o.Status, o.Headers, o.Body, nil), nil
}

// replay builds the response, with this token's own validators from e.
func (r *read) replay(status int, headers map[string]string, body []byte, e *Entry) *http.Response {
	h := http.Header{}
	for k, v := range headers {
		h.Set(k, v)
	}
	if e != nil {
		v, _ := e.Validator(r.token)
		if v.ETag != "" {
			h.Set("ETag", v.ETag)
		}
		if v.LastModified != "" {
			h.Set("Last-Modified", v.LastModified)
		}
	}
	return &http.Response{
		Status: strconv.Itoa(status) + " " + http.StatusText(status), StatusCode: status,
		Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: h, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Request: r.req,
	}
}

// fetch asks the forge, with this token's validators for a stored answer when it has any, and
// stores what comes back.
func (r *read) fetch() (*http.Response, error) {
	r.p.add(func(c *Counters) { c.Miss++ })
	var old *Entry
	conditional := false
	out := r.req
	if r.kind == restGet {
		if old = r.load(); old != nil {
			if v, ok := old.Validator(r.token); ok {
				conditional = true
				out = r.req.Clone(r.req.Context())
				if v.ETag != "" {
					out.Header.Set("If-None-Match", v.ETag)
				}
				if v.LastModified != "" {
					out.Header.Set("If-Modified-Since", v.LastModified)
				}
			}
		}
	}
	started, _ := r.p.now()
	resp, err := r.o.Next.RoundTrip(out)
	if err != nil {
		r.failedToAsk(err, started)
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusNotModified && conditional:
		return r.confirmed(resp, old, started), nil
	case resp.StatusCode == http.StatusOK:
		return r.received(resp, old, started), nil
	}
	return r.refused(resp, started), nil
}

// confirmed serves the stored body after the forge said, just now, that it is current. The answer
// carries the 304's own rate-limit and date headers, so the caller sees the quota as it is.
func (r *read) confirmed(resp *http.Response, e *Entry, started int64) *http.Response {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, metaMax))
	_ = resp.Body.Close()
	if e.Headers == nil {
		e.Headers = map[string]string{}
	}
	for k, v := range pickHeaders(resp.Header, replayHeaders) {
		e.Headers[k] = v
	}
	if tag := resp.Header.Get("ETag"); tag != "" {
		v, _ := e.Validator(r.token)
		v.ETag = tag
		e.SetValidator(v)
	}
	r.keep(e, started)
	r.lift(started)
	full := r.replay(http.StatusOK, e.Headers, e.Body, e)
	full.Proto, full.ProtoMajor, full.ProtoMinor = resp.Proto, resp.ProtoMajor, resp.ProtoMinor
	for k, vs := range resp.Header {
		if strings.HasPrefix(http.CanonicalHeaderKey(k), "X-Ratelimit-") || k == "Date" {
			full.Header[k] = append([]string(nil), vs...)
		}
	}
	return full
}

// received stores a 200 and hands the caller an identical one: what was read, then whatever
// remains (an oversized body), then the original read error (a body cut off on the way must still
// fail the caller exactly as it would have).
func (r *read) received(resp *http.Response, old *Entry, started int64) *http.Response {
	raw, rerr := io.ReadAll(io.LimitReader(resp.Body, BodyMax+1))
	took := func() { r.p.took(r.key, r.question, r.p.moment()) }
	if rerr != nil {
		resp.Body = readCloser{io.MultiReader(bytes.NewReader(raw), errReader{rerr}), resp.Body}
		r.plain(started)
		took()
		return resp
	}
	if len(raw) > BodyMax {
		resp.Body = readCloser{io.MultiReader(bytes.NewReader(raw), resp.Body), r.atEnd(resp.Body, r.question)}
		r.plain(started)
		took()
		return resp
	}
	// The caller closes it, as it would have: what it decodes from the answer (a query's cost) is
	// added to the record of the request until then.
	resp.Body = readCloser{bytes.NewReader(raw), resp.Body}
	if r.kind == query {
		if limited, whole := readGraphQL(raw); limited {
			r.limited(resp, raw, started, r.resource)
			return resp
		} else if !whole {
			r.plain(started)
			took()
			return resp
		}
	}
	r.lift(started)
	if len(raw) == 0 || strings.Contains(r.accept, "json") && !json.Valid(raw) || strings.Contains(resp.Header.Get("Cache-Control"), "no-store") {
		r.plain(started)
		took()
		return resp
	}
	e := &Entry{URL: r.req.URL.String(), Accept: r.accept, Headers: pickHeaders(resp.Header, replayHeaders), Body: raw}
	if old != nil && bytes.Equal(old.Body, raw) {
		e.Validators = old.Validators // still those of this body, for the tokens they were given to
	}
	e.SetValidator(Validator{Token: r.token, ETag: resp.Header.Get("ETag"), LastModified: resp.Header.Get("Last-Modified")})
	r.keep(e, started)
	r.p.add(func(c *Counters) { c.Refresh++ })
	return resp
}

// readGraphQL says whether a GraphQL answer is a rate limit and nothing else, and whether it is
// whole: data and no errors.
func readGraphQL(raw []byte) (limited, whole bool) {
	var in struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Type string `json:"type"`
		} `json:"errors"`
	}
	if json.Unmarshal(raw, &in) != nil {
		return false, false
	}
	data := len(in.Data) > 0 && string(in.Data) != "null"
	for _, e := range in.Errors {
		if !data && strings.HasPrefix(e.Type, "RATE_LIMIT") {
			return true, false
		}
	}
	return false, data && len(in.Errors) == 0
}

// keep stores an answer whose request was sent at started and that is all here now, and notes that
// this process has it.
func (r *read) keep(e *Entry, started int64) {
	ended := r.p.moment()
	e.Boot, e.Started, e.Ended = "", 0, 0
	if r.p.ok {
		e.Boot, e.Started, e.Ended = r.p.boot, started, ended
	}
	if e.Boot != "" || len(e.Validators) > 0 {
		Prune(r.root, time.Now())
		_ = StoreEntry(r.path, e)
	}
	r.p.took(r.key, r.question, ended)
}

// rateText is how GitHub words a limit that no header gives away.
var rateText = regexp.MustCompile(`(?i)rate limit|abuse detection|too many requests`)

// refused records an answer that is not a 200 for those who wait, and hands it on whole. A limit
// or an outage says nothing about what the forge holds; anything else (a 404) is an answer.
func (r *read) refused(resp *http.Response, started int64) *http.Response {
	took := func() { r.p.took(r.key, r.question, r.p.moment()) }
	raw, rerr := io.ReadAll(io.LimitReader(resp.Body, metaMax+1))
	if rerr != nil || len(raw) > metaMax {
		rest := io.Reader(resp.Body)
		if rerr != nil {
			rest = errReader{rerr}
		}
		resp.Body = readCloser{io.MultiReader(bytes.NewReader(raw), rest), r.atEnd(resp.Body, r.question)}
		r.plain(started)
		took()
		return resp
	}
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	spent := resp.Header.Get("X-RateLimit-Remaining") == "0"
	switch code := resp.StatusCode; {
	case code == http.StatusTooManyRequests, code == http.StatusForbidden && (spent || resp.Header.Get("Retry-After") != "" || rateText.Match(raw)):
		resource := anyResource // a secondary limit is on the App, whatever it asks
		if spent {
			resource = r.resource
		}
		r.limited(resp, raw, started, resource)
	case code == http.StatusInternalServerError, code == http.StatusBadGateway, code == http.StatusServiceUnavailable, code == http.StatusGatewayTimeout:
		r.record(r.path+".out", &outcome{Status: code, Headers: pickHeaders(resp.Header, failureHeaders), Body: raw}, started, outageHold)
	default:
		r.plain(started)
		took()
	}
	return resp
}

// limited records a rate limit for every read of this admission against resource.
func (r *read) limited(resp *http.Response, raw []byte, started int64, resource string) {
	hold := rateHold
	if n, err := strconv.ParseInt(resp.Header.Get("Retry-After"), 10, 64); err == nil && n >= 0 {
		hold = min(hold, time.Duration(min(n, 3600))*time.Second)
	} else if at, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && resp.Header.Get("X-RateLimit-Remaining") == "0" {
		hold = min(hold, max(time.Until(time.Unix(at, 0)), 0))
	}
	// Those already waiting get it even when the limit is over by now: they were part of this try.
	hold = max(hold, outageHold)
	r.record(r.holdPath(resource), &outcome{Status: resp.StatusCode, Headers: pickHeaders(resp.Header, failureHeaders), Body: raw}, started, hold)
}

// lift removes the failures that an answer sent for later shows to be over.
func (r *read) lift(started int64) {
	for _, path := range r.outcomes() {
		if o := loadOutcome(path); o != nil && (o.Boot != r.p.boot || o.Started < started) {
			_ = os.Remove(path)
		}
	}
}

// failedToAsk records a connection that failed. A caller that gave up, a request this program
// itself refused to send, and anything else not known to be the network's doing is nobody else's.
func (r *read) failedToAsk(err error, started int64) {
	var op *net.OpError
	var dns *net.DNSError
	if r.req.Context().Err() == nil && (errors.As(err, &op) || errors.As(err, &dns) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)) {
		r.record(r.path+".out", &outcome{Err: err.Error()}, started, outageHold)
		return
	}
	r.plain(started)
}

// plain tells those who wait that there is nothing to take, so that they ask at once and not one
// after another.
func (r *read) plain(started int64) {
	r.record(r.path+".out", &outcome{Plain: true}, started, outageHold)
}

func (r *read) record(path string, o *outcome, started int64, hold time.Duration) {
	now, ok := r.p.now()
	if !ok || !r.p.ok {
		return
	}
	o.ID, o.Boot, o.Started, o.Ended, o.Until = rand.Text(), r.p.boot, started, now, now+int64(hold)
	Prune(r.root, time.Now())
	storeOutcome(path, o)
	r.p.sawFailure(r.key, o.ID)
}

type readCloser struct {
	io.Reader
	io.Closer
}

type closer func() error

func (c closer) Close() error { return c() }

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }
