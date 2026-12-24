package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Every credential shape the forges issue, plus PEM keys, JWTs and common cloud and model keys.
var (
	tokenRE = regexp.MustCompile(`gh[opsur]_[A-Za-z0-9_]{20,}|github_pat_[A-Za-z0-9_]{20,}|gl(?:pat|dt|rt|cbt|ptt|ft|soat|agent|oas|imt|ffct)-[A-Za-z0-9_\-.]{15,}|v1\.[0-9a-f]{40}`)
	otherRE = regexp.MustCompile(`eyJ[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}|(?:AKIA|ASIA)[0-9A-Z]{16}|xox[abeoprs]-[A-Za-z0-9-]{10,}|xapp-[A-Za-z0-9-]{10,}|sk-[A-Za-z0-9_\-]{20,}|AIza[A-Za-z0-9_\-]{30,}|npm_[A-Za-z0-9]{30,}|age-secret-key-1[a-z0-9]{20,}|AGE-SECRET-KEY-1[A-Z0-9]{20,}`)
	pemRE   = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----.*?(?:-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----|$)`)
	userRE  = regexp.MustCompile(`(https?://)[^/\s"'@\\]+@`)
	pairRE  = regexp.MustCompile(`(?i)(["']?[a-z0-9_.-]*(?:password|passwd|secret|token|api[_-]?key|private[_-]?key|credential|authorization)["']?\s*[:=]\s*["']?(?:bearer |basic |token )?)([A-Za-z0-9+/_=.\-]{16,})`)
	mailRE  = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	nameRE  = regexp.MustCompile(`(?i)token|secret|passw|private|credential|api_?key|_key$|^key$|_pat$|cookie|session_?id|auth`)
	hexRE   = regexp.MustCompile(`^[0-9a-f]{40}$|^[0-9a-f]{64}$`)
)

// cleaner removes the secrets it knows by value, the ones it knows by shape, and what identifies this person and machine.
type cleaner struct {
	secrets []string
	paths   []string // old, new pairs, longest first
	names   []string // repositories that must not be named, in lower case
	salt    []byte
}

// learn remembers a value that must not appear in a record, in any common encoding.
func (c *cleaner) learn(v string) {
	v = strings.TrimSpace(v)
	if len(v) < 8 || slices.Contains(c.secrets, v) {
		return
	}
	c.secrets = append(c.secrets, v)
	slices.SortFunc(c.secrets, func(a, b string) int { return len(b) - len(a) })
}

var pathName = regexp.MustCompile(`[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+`)

// others gives every repository that the settings name, and that is not on the list, a made-up name throughout the record.
func (c *cleaner) others(settings string, repos []string) {
	for _, l := range strings.Split(settings, "\n") {
		k, v, ok := strings.Cut(l, "=")
		if !ok || !strings.Contains(k, "REPO") && !strings.Contains(k, "PROJECT") {
			continue
		}
		for _, n := range pathName.FindAllString(v, -1) {
			if !slices.Contains(repos, strings.ToLower(n)) {
				c.names = append(c.names, strings.ToLower(n))
				c.paths = append(c.paths, n, "other/repo-"+c.tag(strings.ToLower(n)))
			}
		}
	}
}

// tag is a short name that stays the same within one store and cannot be turned back.
func (c *cleaner) tag(s string) string {
	h := hmac.New(sha256.New, c.salt)
	h.Write([]byte(s))
	return hex.EncodeToString(h.Sum(nil)[:4])
}

func encodings(v string) []string {
	out := []string{v, url.QueryEscape(v), hex.EncodeToString([]byte(v))}
	// A value inside a longer base64 text shows up in one of three alignments; the ends that depend on neighbours are cut.
	for pad := range 3 {
		b := append(make([]byte, pad), v...)
		s := base64.RawStdEncoding.EncodeToString(b)
		from, to := (pad*8+5)/6, (len(b)*8)/6
		if to-from >= 8 {
			out = append(out, s[from:to], strings.NewReplacer("+", "-", "/", "_").Replace(s[from:to]))
		}
	}
	return out
}

func dummy(tok string) string {
	i := strings.LastIndexAny(tok[:min(len(tok), 12)], "_-.")
	return tok[:i+1] + strings.Repeat("0", 36)
}

func (c *cleaner) text(s string) string {
	for _, v := range c.secrets {
		if tokenRE.FindString(v) == v { // keep the shape, so that a replay still reads a token where there was one
			s = strings.ReplaceAll(s, v, dummy(v))
		}
		for _, e := range encodings(v) {
			s = strings.ReplaceAll(s, e, "SCRUBBED")
		}
	}
	s = tokenRE.ReplaceAllStringFunc(s, dummy)
	s = pemRE.ReplaceAllString(s, "SCRUBBED-KEY")
	s = otherRE.ReplaceAllString(s, "SCRUBBED")
	s = userRE.ReplaceAllString(s, "${1}")
	s = pairRE.ReplaceAllStringFunc(s, func(m string) string {
		p := pairRE.FindStringSubmatch(m)
		if hexRE.MatchString(p[2]) || strings.HasSuffix(p[2], strings.Repeat("0", 36)) {
			return m
		}
		return p[1] + "SCRUBBED"
	})
	s = mailRE.ReplaceAllStringFunc(s, func(m string) string {
		l := strings.ToLower(m)
		if strings.HasSuffix(l, "@users.noreply.github.com") || strings.HasPrefix(l, "noreply@") || strings.HasPrefix(l, "git@") || strings.Contains(l, "example.") {
			return m
		}
		return "person-" + c.tag(l) + "@example.invalid"
	})
	for i := 0; i+1 < len(c.paths); i += 2 {
		s = strings.ReplaceAll(s, c.paths[i], c.paths[i+1])
	}
	return s
}

// leaks reports whether a finished record still holds a known secret or a credential shape. Such a record is thrown away.
func (c *cleaner) leaks(b []byte) bool {
	s := string(b)
	un := strings.NewReplacer(`\n`, "\n", `\"`, `"`, `\\`, `\`, `\/`, "/").Replace(s)
	low := strings.ToLower(un)
	if slices.ContainsFunc(c.names, func(n string) bool { return strings.Contains(low, n) }) {
		return true
	}
	for _, t := range []string{s, un} {
		for _, v := range c.secrets {
			for _, e := range encodings(v) {
				if strings.Contains(t, e) {
					return true
				}
			}
		}
		if pemRE.MatchString(t) || otherRE.MatchString(t) {
			return true
		}
		for _, m := range tokenRE.FindAllString(t, -1) {
			if m != dummy(m) {
				return true
			}
		}
	}
	return false
}

// salt keeps person-… names stable within one store. It stays on this machine.
func salt() ([]byte, error) {
	p := filepath.Join(store(), "salt")
	if b, err := os.ReadFile(p); err == nil && len(b) == 32 {
		return b, nil
	}
	b := make([]byte, 32)
	rand.Read(b)
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return os.ReadFile(p)
	}
	defer f.Close()
	_, err = f.Write(b)
	return b, err
}
