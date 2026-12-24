package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// Exchange is one forge request and its answer, as the comparer stores it (lab/tape/proxy.go).
type Exchange struct {
	Method   string            `json:"method"`
	URL      string            `json:"url"`
	Body     string            `json:"body,omitempty"`
	Status   int               `json:"status"`
	Headers  map[string]string `json:"headers,omitempty"`
	Response string            `json:"response,omitempty"`
	Base64   bool              `json:"base64,omitempty"`
}

type exchange struct {
	Exchange
	req, resp   limited
	enc, reqEnc string // content encodings
	want        int64  // length of the request, when it was given
}

const (
	most  = 8 << 20  // the largest single body or input that is saved
	total = 24 << 20 // the largest run
)

// limited keeps a copy up to the limit, and nothing at all of what goes past it.
type limited struct {
	mu   sync.Mutex
	b    []byte
	over bool
}

func (l *limited) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.over = l.over || len(l.b)+len(p) > most; l.over {
		l.b = nil
	} else {
		l.b = append(l.b, p...)
	}
	return len(p), nil
}

func (l *limited) get() ([]byte, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b, !l.over
}

// Proxy passes every request on unchanged and streams the answer back unchanged. It reads only the forge hosts; a connection to any
// other host goes through closed, and is not read.
type Proxy struct {
	mu      sync.Mutex
	ln      net.Listener
	cfg     Config
	ca      *x509.Certificate
	key     *ecdsa.PrivateKey
	certs   map[string]*tls.Certificate
	up      *http.Transport
	size    int
	open    atomic.Int64 // connections of the command that are still there
	clean   *cleaner
	seen    []*exchange
	tunnels map[string]bool
	bad     string
}

var kept = []string{"Content-Type", "Link", "Etag", "Location", "Retry-After", "X-Ratelimit-Limit", "X-Ratelimit-Remaining", "X-Ratelimit-Reset",
	"X-Ratelimit-Resource", "X-Ratelimit-Used", "X-Total", "X-Total-Pages", "X-Next-Page", "X-Page", "X-Per-Page", "X-Prev-Page", "Date", "Last-Modified"}

func newProxy(cfg Config, c *cleaner) (*Proxy, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	t := &x509.Certificate{SerialNumber: big.NewInt(now.UnixNano()), Subject: pkix.Name{CommonName: "assay-record, this run only"}, NotBefore: now.Add(-24 * time.Hour),
		NotAfter: now.Add(48 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, t, t, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	ca, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	up := http.DefaultTransport.(*http.Transport).Clone() // keeps the caller's own proxy settings
	up.DisableCompression = true
	// Every request gets a connection of its own: one left idle may be closed by the forge just as the next write goes out on it.
	up.DisableKeepAlives, up.ForceAttemptHTTP2, up.TLSNextProto = true, false, map[string]func(string, *tls.Conn) http.RoundTripper{}
	p := &Proxy{ln: ln, cfg: cfg, ca: ca, key: key, certs: map[string]*tls.Certificate{}, up: up, clean: c, tunnels: map[string]bool{}}
	go (&http.Server{Handler: http.HandlerFunc(p.front), ErrorLog: log.New(io.Discard, "", 0)}).Serve(ln)
	return p, nil
}

func (p *Proxy) addr() string { return "http://" + p.ln.Addr().String() }
func (p *Proxy) close()       { p.ln.Close() }
func (p *Proxy) pem() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: p.ca.Raw})
}

func (p *Proxy) spoil(why string) {
	p.mu.Lock()
	if p.bad == "" {
		p.bad = why
	}
	p.seen = nil // nothing of this run will be saved
	p.mu.Unlock()
}

func (p *Proxy) cert(host string) (*tls.Certificate, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c := p.certs[host]; c != nil {
		return c, nil
	}
	now := time.Now()
	t := &x509.Certificate{SerialNumber: big.NewInt(now.UnixNano()), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host}, NotBefore: now.Add(-24 * time.Hour),
		NotAfter: now.Add(48 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, t, p.ca, &p.key.PublicKey, p.key)
	if err != nil {
		return nil, err
	}
	c := &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: p.key}
	p.certs[host] = c
	return c, nil
}

// front takes the command's CONNECT requests.
func (p *Proxy) front(w http.ResponseWriter, r *http.Request) {
	p.open.Add(1)
	defer p.open.Add(-1)
	if r.Method != http.MethodConnect {
		http.Error(w, "assay-record takes only https", http.StatusBadRequest)
		p.spoil("used plain http")
		return
	}
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil {
		http.Error(w, "bad host", http.StatusBadRequest)
		return
	}
	read := port == "443" && slices.Contains(p.cfg.Hosts, strings.ToLower(host))
	if !read {
		p.mu.Lock()
		p.tunnels[strings.ToLower(r.Host)] = true
		p.mu.Unlock()
	}
	// The far side is reached before the command is told that it can go on, so an unreachable forge still shows as a failed connection.
	far, err := p.dial(r.Host)
	if err != nil {
		http.Error(w, "cannot connect", http.StatusBadGateway)
		if read {
			p.spoil("the forge could not be reached")
		}
		return
	}
	c, buf, err := w.(http.Hijacker).Hijack()
	if err != nil {
		far.Close()
		return
	}
	io.WriteString(c, "HTTP/1.1 200 Connection established\r\n\r\n")
	near := net.Conn(&joined{Conn: c, r: buf})
	if !read {
		go func() { io.Copy(far, near); half(far) }()
		io.Copy(near, far)
		near.Close()
		far.Close()
		return
	}
	tc := tls.Server(near, &tls.Config{NextProtos: []string{"http/1.1"}, GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return p.cert(host) }})
	if err := tc.Handshake(); err != nil {
		tc.Close()
		far.Close()
		p.spoil("the command refused the recorder's certificate")
		return
	}
	up, first, at := p.up.Clone(), make(chan net.Conn, 1), time.Now()
	first <- far
	up.Proxy = nil // dial goes through the caller's own proxy
	up.DialContext = func(_ context.Context, _, addr string) (net.Conn, error) {
		select {
		case c := <-first:
			if time.Since(at) < 5*time.Second {
				return c, nil
			}
			c.Close()
		default:
		}
		return p.dial(addr)
	}
	defer func() {
		select {
		case c := <-first:
			c.Close()
		default:
		}
	}()
	one := &single{c: tc, done: make(chan struct{})}
	srv := &http.Server{Handler: p.forward("https://"+host, up), ErrorLog: log.New(io.Discard, "", 0), ConnState: func(_ net.Conn, s http.ConnState) {
		if s == http.StateClosed || s == http.StateHijacked {
			one.close()
		}
	}}
	srv.Serve(one)
}

type joined struct {
	net.Conn
	r io.Reader
}

func (j *joined) Read(b []byte) (int, error) { return j.r.Read(b) }

func half(c net.Conn) {
	if t, ok := c.(interface{ CloseWrite() error }); ok {
		t.CloseWrite()
	}
}

// single is a listener with one connection to give.
type single struct {
	c    net.Conn
	once sync.Once
	end  sync.Once
	done chan struct{}
}

func (s *single) Accept() (c net.Conn, err error) {
	s.once.Do(func() { c = s.c })
	if c != nil {
		return c, nil
	}
	<-s.done
	return nil, net.ErrClosed
}
func (s *single) close()         { s.end.Do(func() { close(s.done) }) }
func (s *single) Close() error   { return nil }
func (s *single) Addr() net.Addr { return s.c.LocalAddr() }

// dial reaches a host that is not read, through the caller's own proxy if there is one.
func (p *Proxy) dial(addr string) (net.Conn, error) {
	via, err := http.ProxyFromEnvironment(&http.Request{URL: &url.URL{Scheme: "https", Host: addr}})
	if err != nil {
		return nil, err
	}
	d := net.Dialer{Timeout: 30 * time.Second}
	if via == nil {
		return d.Dial("tcp", addr)
	}
	if via.Scheme != "http" {
		return nil, net.UnknownNetworkError(via.Scheme)
	}
	c, err := d.Dial("tcp", via.Host)
	if err != nil {
		return nil, err
	}
	q := "CONNECT " + addr + " HTTP/1.1\r\nHost: " + addr + "\r\n"
	if via.User != nil {
		pw, _ := via.User.Password()
		q += "Proxy-Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(via.User.Username()+":"+pw)) + "\r\n"
	}
	if _, err := io.WriteString(c, q+"\r\n"); err != nil {
		c.Close()
		return nil, err
	}
	// One byte at a time, so that nothing of the tunnel itself is swallowed.
	var head []byte
	for b := make([]byte, 1); !bytes.HasSuffix(head, []byte("\r\n\r\n")) && len(head) < 16<<10; head = append(head, b[0]) {
		if _, err := io.ReadFull(c, b); err != nil {
			c.Close()
			return nil, err
		}
	}
	if f := strings.Fields(string(head)); len(f) < 2 || f[1] != "200" {
		c.Close()
		return nil, net.UnknownNetworkError("proxy refused")
	}
	return c, nil
}

// forward sends a request on as it is and streams the answer back as it comes.
func (p *Proxy) forward(base string, up *http.Transport) http.Handler {
	target, _ := url.Parse(base)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e := &exchange{want: r.ContentLength, Exchange: Exchange{Method: r.Method, URL: base + r.URL.RequestURI()}, reqEnc: r.Header.Get("Content-Encoding")}
		if _, v, ok := strings.Cut(r.Header.Get("Authorization"), " "); ok {
			p.mu.Lock()
			p.clean.learn(v)
			if b, err := base64.StdEncoding.DecodeString(v); err == nil {
				if _, pw, ok := strings.Cut(string(b), ":"); ok {
					p.clean.learn(pw)
				}
			}
			p.mu.Unlock()
		}
		if t := r.Header.Get("Private-Token"); t != "" {
			p.mu.Lock()
			p.clean.learn(t)
			p.mu.Unlock()
		}
		p.mu.Lock()
		if p.bad == "" {
			p.seen = append(p.seen, e)
		}
		p.mu.Unlock()
		if r.Body != nil && r.Body != http.NoBody {
			r.Body = &copying{ReadCloser: r.Body, p: p, to: &e.req}
		}
		(&httputil.ReverseProxy{Transport: up, FlushInterval: -1, ErrorLog: log.New(io.Discard, "", 0),
			Rewrite: func(q *httputil.ProxyRequest) {
				q.Out.URL.Scheme, q.Out.URL.Host = target.Scheme, target.Host
				q.Out.Host = q.In.Host
				q.Out.URL.RawQuery = q.In.URL.RawQuery
			},
			ModifyResponse: func(a *http.Response) error {
				e.Status, e.Headers, e.enc = a.StatusCode, map[string]string{}, a.Header.Get("Content-Encoding")
				for _, h := range kept {
					if v := a.Header.Get(h); v != "" {
						e.Headers[h] = v
					}
				}
				a.Body = &copying{ReadCloser: a.Body, p: p, to: &e.resp, answer: true}
				return nil
			},
			// Without the recorder the command would see a broken connection, so it sees one now. Such a run is not saved.
			ErrorHandler: func(http.ResponseWriter, *http.Request, error) {
				p.spoil("a connection failed")
				panic(http.ErrAbortHandler)
			},
		}).ServeHTTP(w, r)
	})
}

type copying struct {
	io.ReadCloser
	p           *Proxy
	to          *limited
	answer, end bool
}

func (c *copying) Read(b []byte) (int, error) {
	n, err := c.ReadCloser.Read(b)
	if n > 0 {
		c.p.mu.Lock()
		c.p.size += n
		full, bad := c.p.size > total, c.p.bad != ""
		c.p.mu.Unlock()
		if !bad {
			c.to.Write(b[:n])
			if _, ok := c.to.get(); !ok || full {
				c.p.spoil("too large")
			}
		}
	}
	if err == io.EOF {
		c.end = true
	} else if err != nil && !(errors.Is(err, http.ErrBodyReadAfterClose) && !c.answer) { // the last look at a request that was sent
		c.p.spoil("a connection failed")
	}
	return n, err
}

func (c *copying) Close() error {
	if c.answer && !c.end {
		c.p.spoil("an answer was not read to its end")
	}
	return c.ReadCloser.Close()
}

func plain(b []byte, enc string) ([]byte, bool) {
	switch enc {
	case "", "identity":
		return b, true
	case "gzip":
		z, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return nil, len(b) == 0
		}
		out, err := io.ReadAll(io.LimitReader(z, most+1))
		return out, err == nil && len(out) <= most
	}
	return nil, false
}

var (
	fullName = regexp.MustCompile(`"(?:full_name|nameWithOwner|path_with_namespace|fullPath)"\s*:\s*"([^"]+)"`)
	private  = regexp.MustCompile(`"(?:private|isPrivate)"\s*:\s*true|"public"\s*:\s*false|"visibility"\s*:\s*"(?i:private|internal)"`)
	linkRE   = regexp.MustCompile(`"(?:[A-Za-z_]*[uU]rl|resourcePath)"\s*:\s*"([^"]+)"`)
	minted   = regexp.MustCompile(`"token"\s*:\s*"([^"]+)"`)
)

// learn remembers the tokens an answer handed out.
func (e *exchange) learn(c *cleaner) {
	b, _ := e.resp.get()
	if b, ok := plain(b, e.enc); ok && strings.Contains(e.URL, "/access_tokens") {
		for _, m := range minted.FindAllSubmatch(b, -1) {
			c.learn(string(m[1]))
		}
	}
}

// finish cleans one exchange, or gives the reason the whole run may not be saved.
func (e *exchange) finish(cfg Config, c *cleaner, known *nodes) string {
	if e.Status == 0 {
		return "a request got no answer"
	}
	reqRaw, ok1 := e.req.get()
	respRaw, ok2 := e.resp.get()
	if !ok1 || !ok2 {
		return "too large"
	}
	if e.want > 0 && int64(len(reqRaw)) != e.want {
		return "a request was not sent to its end"
	}
	req, ok1 := plain(reqRaw, e.reqEnc)
	resp, ok2 := plain(respRaw, e.enc)
	if !ok1 || !ok2 {
		return "an unreadable encoding"
	}
	repos := cfg.Repos
	u, err := url.Parse(e.URL)
	if err != nil {
		return "a request that cannot be read"
	}
	if !allowed(u, repos) {
		return "touched a repository or account page not on the list"
	}
	if private.Match(resp) {
		return "an answer described something private"
	}
	for _, m := range fullName.FindAllSubmatch(resp, -1) {
		if !slices.Contains(repos, strings.ToLower(string(m[1]))) {
			return "an answer named a repository not on the list"
		}
	}
	for _, m := range linkRE.FindAllSubmatch(resp, -1) {
		if len(cfg.refs(string(m[1]))) > 0 {
			return "an answer named a repository not on the list"
		}
	}
	if len(cfg.refs(e.URL)) > 0 || slices.ContainsFunc(kept, func(h string) bool { return len(cfg.refs(e.Headers[h])) > 0 }) {
		return "an answer pointed to a repository not on the list"
	}
	if strings.Contains(u.Path, "/app/installations") && !strings.HasSuffix(u.Path, "/access_tokens") && e.Status == 200 {
		if resp, ok1 = ownInstallations(resp, repos); !ok1 {
			return "an answer named an installation not on the list"
		}
	}
	if c.named(string(req)) || c.named(string(resp)) || c.named(e.URL) {
		return "a request named a repository not on the list"
	}
	if strings.HasSuffix(u.Path, "/graphql") {
		if why := known.ask(req, repos); why != "" {
			return why
		}
	}
	known.add(resp)
	e.URL = c.text(e.URL)
	for _, s := range []struct {
		b   []byte
		out *string
		req bool
	}{{req, &e.Body, true}, {resp, &e.Response, false}} {
		switch {
		case utf8.Valid(s.b):
			*s.out = c.text(string(s.b))
		case !strings.Contains(u.Path, "/git-") && !strings.HasSuffix(u.Path, "/info/refs"):
			return "binary data"
		case c.inside(s.b):
			return "a secret in git data"
		case s.req:
			*s.out = "base64:" + base64.StdEncoding.EncodeToString(s.b)
		default:
			e.Base64, *s.out = true, base64.StdEncoding.EncodeToString(s.b)
		}
	}
	for k, v := range e.Headers {
		e.Headers[k] = c.text(v)
	}
	return ""
}

// ownInstallations takes the installations of other owners out of an answer.
func ownInstallations(b []byte, repos []string) ([]byte, bool) {
	own := func(m json.RawMessage) bool {
		var x struct{ Account struct{ Login string } }
		return json.Unmarshal(m, &x) == nil && x.Account.Login != "" &&
			slices.ContainsFunc(repos, func(r string) bool { return strings.HasPrefix(r, strings.ToLower(x.Account.Login)+"/") })
	}
	var all []json.RawMessage
	if json.Unmarshal(b, &all) != nil {
		return b, own(b)
	}
	keep := slices.DeleteFunc(slices.Clone(all), func(m json.RawMessage) bool { return !own(m) })
	if len(keep) == len(all) {
		return b, true
	}
	out, err := json.Marshal(keep)
	return out, err == nil
}

// allowed reports whether a request concerns only listed repositories, or is one of the calls that name none.
func allowed(u *url.URL, repos []string) bool {
	p := strings.ToLower(strings.Trim(u.Path, "/"))
	for _, x := range []string{"graphql", "api/graphql", "rate_limit", "app", "app/installations", "installation/token", "meta", "user", "version", "api/v4/version", "api/v4/user"} {
		if p == x {
			return true
		}
	}
	if strings.HasPrefix(p, "app/installations/") || strings.HasPrefix(p, "users/") && strings.Count(p, "/") == 1 {
		return true
	}
	esc := strings.ToLower(strings.Trim(u.EscapedPath(), "/"))
	if strings.Contains(p, "..") {
		return false
	}
	return slices.ContainsFunc(repos, func(r string) bool {
		for _, x := range []string{"repos/" + r, r, r + ".git", "api/v4/projects/" + strings.ReplaceAll(r, "/", "%2f")} {
			if p == x || strings.HasPrefix(p, x+"/") || esc == x || strings.HasPrefix(esc, x+"/") {
				return true
			}
		}
		return false
	})
}
