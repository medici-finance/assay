package main

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Exchange is one forge request and the answer it got. Credentials never enter it.
type Exchange struct {
	Method   string            `json:"method"`
	URL      string            `json:"url"`
	Body     string            `json:"body,omitempty"`
	Status   int               `json:"status"`
	Headers  map[string]string `json:"headers,omitempty"`
	Response string            `json:"response,omitempty"`
	Base64   bool              `json:"base64,omitempty"`
}

func (e Exchange) key() string { return e.Method + " " + e.URL + "\n" + e.Body }

// Proxy terminates TLS for every host, and either forwards and records (tape == nil)
// or answers only from the tape. A request the tape does not hold gets a 599 and is
// kept in Misses, so a new request can never pass unnoticed.
type Proxy struct {
	mu       sync.Mutex
	ln       net.Listener
	ca       *x509.Certificate
	caKey    *ecdsa.PrivateKey
	certs    map[string]*tls.Certificate
	tape     map[string][]Exchange
	replay   bool
	upstream http.RoundTripper
	Seen     []Exchange
	Misses   []string
	clock    time.Time
}

var keepHeaders = []string{"Content-Type", "Link", "Etag", "Location", "Retry-After", "X-Ratelimit-Limit", "X-Ratelimit-Remaining",
	"X-Ratelimit-Reset", "X-Ratelimit-Resource", "X-Ratelimit-Used", "X-Total", "X-Total-Pages", "X-Next-Page", "X-Page", "X-Per-Page", "X-Prev-Page", "Date", "Last-Modified"}

func newProxy(tape []Exchange, replay bool) (*Proxy, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	t := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "tape"}, NotBefore: time.Unix(1577836800, 0),
		NotAfter: time.Now().Add(24000 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, t, t, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	ca, _ := x509.ParseCertificate(der)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p := &Proxy{ln: ln, ca: ca, caKey: key, certs: map[string]*tls.Certificate{}, tape: map[string][]Exchange{}, replay: replay}
	for _, e := range tape {
		p.tape[e.key()] = append(p.tape[e.key()], e)
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DisableCompression = false
	p.upstream = tr
	go p.serve()
	return p, nil
}

func (p *Proxy) addr() string { return "http://" + p.ln.Addr().String() }

func (p *Proxy) writeCA(path string) error {
	return os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: p.ca.Raw}), 0o644)
}

func (p *Proxy) cert(host string) (*tls.Certificate, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c := p.certs[host]; c != nil {
		return c, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	t := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host},
		NotBefore: time.Unix(1577836800, 0), NotAfter: time.Now().Add(24000 * time.Hour), ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, t, p.ca, &key.PublicKey, p.caKey)
	if err != nil {
		return nil, err
	}
	c := &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
	p.certs[host] = c
	return c, nil
}

func (p *Proxy) serve() {
	for {
		c, err := p.ln.Accept()
		if err != nil {
			return
		}
		go p.conn(c)
	}
}

func (p *Proxy) conn(c net.Conn) {
	defer c.Close()
	br := bufio.NewReader(c)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	if req.Method != http.MethodConnect {
		p.answer(c, req, "http://"+req.Host)
		return
	}
	fmt.Fprint(c, "HTTP/1.1 200 Connection established\r\n\r\n")
	host, _, _ := net.SplitHostPort(req.Host)
	tc := tls.Server(c, &tls.Config{GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return p.cert(host) }, NextProtos: []string{"http/1.1"}})
	if tc.Handshake() != nil {
		return
	}
	defer tc.Close()
	tbr := bufio.NewReader(tc)
	for {
		r, err := http.ReadRequest(tbr)
		if err != nil {
			return
		}
		if !p.answer(tc, r, "https://"+host) {
			return
		}
	}
}

func (p *Proxy) answer(w io.Writer, r *http.Request, base string) bool {
	body, _ := io.ReadAll(r.Body)
	u := base + sortedURI(r.URL)
	e := Exchange{Method: r.Method, URL: u, Body: scrub(string(body))}
	if !utf8.Valid(body) {
		e.Body = "base64:" + base64.StdEncoding.EncodeToString(body)
	}
	if !p.replay && p.local(&e) {
	} else if p.replay {
		p.mu.Lock()
		q := p.tape[e.key()]
		switch {
		case len(q) == 0:
			e.Status, e.Response = 599, `{"message":"tape: request not on tape"}`
			p.Misses = append(p.Misses, e.key())
		case len(q) == 1:
			e = q[0] // the last answer repeats, so a poll loop keeps seeing the final state
		default:
			e, p.tape[e.key()] = q[0], q[1:]
		}
		p.mu.Unlock()
	} else {
		out, err := http.NewRequest(r.Method, base+r.URL.RequestURI(), bytes.NewReader(body))
		if err != nil {
			return false
		}
		out.Header = r.Header.Clone()
		out.Header.Del("Accept-Encoding")
		out.Header.Del("Proxy-Connection")
		if t := os.Getenv("GH_TOKEN"); t != "" && strings.Contains(out.Header.Get("Authorization"), "ghs_0000") {
			out.Header.Set("Authorization", "Bearer "+t)
		}
		resp, err := p.upstream.RoundTrip(out)
		if err != nil {
			e.Status, e.Response = 502, `{"message":"tape: upstream unreachable"}`
		} else {
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			e.Status, e.Headers = resp.StatusCode, map[string]string{}
			for _, h := range keepHeaders {
				if v := resp.Header.Get(h); v != "" {
					e.Headers[h] = v
				}
			}
			if utf8.Valid(b) {
				e.Response = secretWord.ReplaceAllString(string(b), "SCRUBBED")
			} else {
				e.Base64, e.Response = true, base64.StdEncoding.EncodeToString(b)
			}
		}
	}
	p.mu.Lock()
	p.Seen = append(p.Seen, e)
	p.mu.Unlock()
	b := []byte(e.Response)
	if e.Base64 {
		b, _ = base64.StdEncoding.DecodeString(e.Response)
	}
	var h strings.Builder
	fmt.Fprintf(&h, "HTTP/1.1 %d %s\r\n", e.Status, http.StatusText(e.Status))
	ks := make([]string, 0, len(e.Headers))
	for k := range e.Headers {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for _, k := range ks {
		fmt.Fprintf(&h, "%s: %s\r\n", k, e.Headers[k])
	}
	if r.Method == http.MethodHead || e.Status == 204 || e.Status == 304 {
		b = nil
	}
	fmt.Fprintf(&h, "Content-Length: %d\r\n\r\n", len(b))
	if _, err := io.WriteString(w, h.String()); err != nil {
		return false
	}
	_, err := w.Write(b)
	return err == nil
}

// local answers, while recording, the requests that must never leave the lab: the App
// token mint (the lab holds a throwaway key; reads are then forwarded under the recorder's
// own credential) and every write.
func (p *Proxy) local(e *Exchange) bool {
	u, _ := url.Parse(e.URL)
	js := func(code int, body string) bool {
		e.Status, e.Response, e.Headers = code, body, map[string]string{"Content-Type": "application/json; charset=utf-8"}
		return true
	}
	switch {
	case u.Path == "/app/installations":
		return js(200, `[{"id":7000001,"account":{"login":"medici-finance"}}]`)
	case u.Path == "/app":
		return js(200, `{"id":7000,"slug":"lab-app"}`)
	case strings.HasPrefix(u.Path, "/app/installations/") && e.Method == "POST":
		return js(201, `{"token":"ghs_`+strings.Repeat("0", 36)+`","expires_at":"`+p.clock.Add(time.Hour).UTC().Format(time.RFC3339)+`","permissions":{"contents":"write","issues":"write","pull_requests":"write","checks":"read","statuses":"write","actions":"read","metadata":"read"}}`)
	case u.Path == "/installation/token" && e.Method == "DELETE":
		return js(204, "")
	case e.Method == "GET", e.Method == "HEAD", strings.HasSuffix(u.Path, "/graphql") && !strings.Contains(e.Body, "mutation"), strings.HasSuffix(u.Path, "/git-upload-pack"):
		return false
	}
	return js(403, `{"message":"lab: writes are not forwarded while recording"}`)
}

func sortedURI(u *url.URL) string {
	if u.RawQuery == "" {
		return u.EscapedPath()
	}
	return u.EscapedPath() + "?" + u.RawQuery
}

// Every credential shape the forges issue, plus PEM keys and JWTs.
var secretRE = regexp.MustCompile(`gh[opsur]_[A-Za-z0-9_]{20,}|github_pat_[A-Za-z0-9_]{20,}|gl(?:pat|dt|rt|cbt|ptt|ft|soat|agent|oas|imt|ffct)-[A-Za-z0-9_\-.]{15,}|eyJ[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}|AKIA[0-9A-Z]{16}|xox[abprs]-[A-Za-z0-9-]{10,}|sk-[A-Za-z0-9_\-]{20,}|-----BEGIN [A-Z ]*PRIVATE KEY-----[^-]*-----END [A-Z ]*PRIVATE KEY-----`)

// In answers, sk- counts only at the start of a word: cutting it out of a branch name breaks git's length-counted lines. Request bodies keep
// the older rule, because the recorded ones are looked up by their text.
var secretWord = regexp.MustCompile(strings.Replace(secretRE.String(), "|sk-", `|\bsk-`, 1))

func scrub(s string) string { return secretRE.ReplaceAllString(s, "SCRUBBED") }
