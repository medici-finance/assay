package main

import (
	"bytes"
	"compress/zlib"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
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
	otherRE = regexp.MustCompile(`eyJ[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}|(?:AKIA|ASIA)[0-9A-Z]{16}|xox[abeoprs]-[A-Za-z0-9-]{10,}|xapp-[A-Za-z0-9-]{10,}|\bsk-[A-Za-z0-9_\-]{20,}|AIza[A-Za-z0-9_\-]{30,}|npm_[A-Za-z0-9]{30,}|hooks\.slack\.com/[A-Za-z]+/[A-Za-z0-9/_-]+|age-secret-key-1[a-z0-9]{20,}|AGE-SECRET-KEY-1[A-Z0-9]{20,}`)
	pemRE   = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----.*?(?:-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----|$)`)
	userRE  = regexp.MustCompile(`(https?://)[^/\s"'@\\]+@`)
	pairRE  = regexp.MustCompile(`(?i)(["']?[a-z0-9_.-]*(?:password|passwd|secret|token|api[_-]?key|private[_-]?key|credential|authorization)["']?\s*[:=]\s*["']?(?:bearer |basic |token )?)([A-Za-z0-9+/_=.\-]{16,})`)
	mailRE  = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	signRE  = regexp.MustCompile(`((?:[?&;]|\\u0026)(?i:sig|signature|token|access_token|jwt|key|x-amz-[a-z-]+|x-goog-[a-z-]+|se|sp|spr|sv|sr|st|skoid|sktid|ske|sks|skt|skv)=)[^&"'\s\\]+`)
	nameRE  = regexp.MustCompile(`token|secret|passw|passphrase|(^|[_-])pass$|pwd|private|credential|api_?key|[_-]key$|^key$|_pat$|cookie|session_?id|auth|webhook|dsn|pem$|database_url|connection`)
)

// cleaner removes the secrets it knows by value, the ones it knows by shape, and what identifies this person and machine.
type cleaner struct {
	cfg     Config
	secrets []string
	paths   []string // old, new pairs, longest first
	names   []string // repositories that must not be named, in lower case
	short   bool     // a secret is too short to be removed without harm to other text
	salt    []byte
}

// inside looks for secrets in git data: as it is, and in every compressed object it holds.
func (c *cleaner) inside(b []byte) bool {
	hit := func(s []byte) bool {
		t := string(s)
		return tokenRE.Match(s) || otherRE.Match(s) || pemRE.Match(s) || c.named(t) || slices.ContainsFunc(c.secrets, func(v string) bool { return strings.Contains(t, v) })
	}
	if hit(b) {
		return true
	}
	for i := 0; i+2 < len(b); i++ {
		if b[i]&0x0f != 8 || (int(b[i])<<8|int(b[i+1]))%31 != 0 {
			continue
		}
		z, err := zlib.NewReader(bytes.NewReader(b[i:]))
		if err != nil {
			continue
		}
		out, _ := io.ReadAll(io.LimitReader(z, most))
		if len(out) > 0 && hit(out) {
			return true
		}
	}
	return false
}

// secretName reports whether something by this name is likely to hold a secret.
func secretName(n string) bool {
	if n == "PWD" || n == "OLDPWD" || n == "SSH_AUTH_SOCK" {
		return false
	}
	return nameRE.MatchString(strings.ReplaceAll(strings.ToLower(n), "author", ""))
}

var harmless = regexp.MustCompile(`^(?i:true|false|yes|no|on|off|none|null|[0-9]{0,5})$`)

// learn remembers a value that must not appear in a record, in any common encoding.
func (c *cleaner) learn(v string) {
	v = strings.TrimSpace(v)
	switch {
	case harmless.MatchString(v) || slices.Contains(c.secrets, v):
	case len(v) < 6:
		c.short = true
	default:
		c.secrets = append(c.secrets, v)
		if _, path, ok := strings.Cut(v, "://"); ok { // an address with a secret in it: its long parts too
			for _, x := range strings.FieldsFunc(path, func(r rune) bool { return strings.ContainsRune("/?&=:@", r) }) {
				if len(x) >= 16 && !strings.Contains(x, ".") {
					c.secrets = append(c.secrets, x)
				}
			}
		}
		slices.SortFunc(c.secrets, func(a, b string) int { return len(b) - len(a) })
	}
}

// learnFrom takes a value that is a secret, or the path of a file that holds one.
func (c *cleaner) learnFrom(v string) {
	if strings.HasPrefix(v, "~/") {
		h, _ := os.UserHomeDir()
		v = filepath.Join(h, v[2:])
	}
	if fi, err := os.Stat(v); err == nil && strings.Contains(v, "/") {
		if fi.Mode().IsRegular() && fi.Size() < 1<<20 {
			if b, err := os.ReadFile(v); err == nil {
				c.learnFile(string(b))
			}
		}
		return
	}
	c.learn(v)
}

// learnFile takes a file that is secret as a whole, and each of its lines.
func (c *cleaner) learnFile(s string) {
	if len(s) < 16<<10 {
		c.learn(s)
	}
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); len(l) >= 12 && !strings.HasPrefix(l, "-----") {
			c.learn(l)
		}
	}
	c.learnFields(s)
}

// learnFields takes the values of the settings in a file whose name says that they are secret, whatever they look like.
func (c *cleaner) learnFields(s string) {
	for _, l := range strings.Split(s, "\n") {
		k, v, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(l), "export "), "=")
		if ok && !strings.ContainsAny(k, " {\"") && secretName(k) {
			c.learnFrom(strings.Trim(strings.TrimSpace(v), `"'`))
		}
	}
	for _, m := range fieldRE.FindAllStringSubmatch(s, -1) {
		if secretName(m[1]) {
			var v string
			if json.Unmarshal([]byte(`"`+m[2]+`"`), &v) == nil {
				c.learnFrom(v)
			}
		}
	}
}

// others gives every repository that the settings name, and that is not on the list, a made-up name throughout the record.
func (c *cleaner) others(settings string, repos []string) {
	for _, l := range strings.Split(settings, "\n") {
		k, v, ok := strings.Cut(l, "=")
		if ok && strings.Contains(k, "WITHHELD") {
			for _, n := range strings.FieldsFunc(v, func(r rune) bool { return strings.ContainsRune(",; \t\"'", r) }) {
				if n = strings.ToLower(n); len(n) > 2 && !slices.Contains(c.names, n) {
					c.names = append(c.names, n)
				}
			}
			continue
		}
		if !ok || !strings.Contains(k, "REPO") && !strings.Contains(k, "PROJECT") && !strings.Contains(k, "ROOTS") && !strings.Contains(k, "CHECKOUTS") {
			continue
		}
		for _, n := range strings.FieldsFunc(v, func(r rune) bool { return strings.ContainsRune(",;:=| \t\"'", r) }) {
			if l := strings.ToLower(n); slashed.MatchString(n) && !slices.Contains(repos, l) && !slices.Contains(c.names, l) {
				c.names = append(c.names, l)
				if c.cfg.owners != nil {
					o, _, _ := strings.Cut(l, "/")
					*c.cfg.owners = append(*c.cfg.owners, o)
				}
				c.paths = append(c.paths, n, "other/repo-"+c.tag(l))
				if _, last, _ := strings.Cut(n, "/"); len(last) >= 8 {
					c.paths = append(c.paths, last, "repo-"+c.tag(l))
				}
			}
		}
	}
}

// named reports whether a text names a repository that the settings know and the list does not hold.
func (c *cleaner) named(s string) bool {
	l := strings.ToLower(s)
	return slices.ContainsFunc(c.names, func(n string) bool { return strings.Contains(l, n) })
}

// rename gives every repository that is not on the list a made-up name.
func (c *cleaner) rename(s string) string {
	for _, n := range c.cfg.refs(s) {
		if !strings.HasPrefix(n, "other/repo-") {
			to := "other/repo-" + c.tag(strings.ToLower(n))
			s = strings.ReplaceAll(s, n, to)
			for _, slash := range []string{`\/`, "%2F", "%2f"} {
				s = strings.ReplaceAll(s, strings.ReplaceAll(n, "/", slash), strings.ReplaceAll(to, "/", slash))
			}
		}
	}
	return s
}

// tag is a short name that stays the same within one store and cannot be turned back.
func (c *cleaner) tag(s string) string {
	h := hmac.New(sha256.New, c.salt)
	h.Write([]byte(s))
	return hex.EncodeToString(h.Sum(nil)[:4])
}

func encodings(v string) []string {
	js, _ := json.Marshal(v) // as Go writes it: & < > as well as quotes and line ends
	plain := strings.NewReplacer("\\", "\\\\", `"`, `\"`, "\n", `\n`, "\t", `\t`, "\r", `\r`).Replace(v)
	out := []string{v, string(js[1 : len(js)-1]), plain, url.QueryEscape(v), url.PathEscape(v), hex.EncodeToString([]byte(v))}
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
	s = c.rename(s)
	s = tokenRE.ReplaceAllStringFunc(s, dummy)
	s = pemRE.ReplaceAllString(s, "SCRUBBED-KEY")
	s = otherRE.ReplaceAllString(s, "SCRUBBED")
	s = signRE.ReplaceAllString(s, "${1}SCRUBBED")
	s = userRE.ReplaceAllString(s, "${1}")
	s = pairRE.ReplaceAllStringFunc(s, func(m string) string {
		p := pairRE.FindStringSubmatch(m)
		if strings.HasSuffix(p[2], strings.Repeat("0", 36)) {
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
	if c.named(un) || slices.ContainsFunc(c.cfg.refs(un), func(n string) bool { return !strings.HasPrefix(n, "other/repo-") }) {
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

// readSalt gives the key that keeps person-… names stable within one store. It is made at install and stays on this machine.
func readSalt() ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(store(), "salt"))
	if err == nil && len(b) != 32 {
		err = os.ErrInvalid
	}
	return b, err
}
