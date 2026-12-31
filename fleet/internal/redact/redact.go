// Package redact removes secrets from text before it is stored or sent anywhere. Redact first and cut afterwards: half a secret has no
// shape by which it could be known.
package redact

import (
	"bytes"
	"cmp"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
)

const mark = "[redacted]"

// shapes of the secrets that this service has to do with. None asks for a word boundary in front: a token may follow the "n" of an
// escaped line end or the "m" of a colour. What stands for a value, such as $TOKEN or <password>, stays readable.
var shapes = []struct {
	need string // in lower case: a text without it is not searched, as most have none and may be long
	re   *regexp.Regexp
	to   string
}{
	// The end of a private key is optional, and so is the start: a cut-off block is still a key.
	{"private key", regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY.*?(?:-----END [A-Z ]*PRIVATE KEY-----|\z)`), "[redacted key]"},
	{"private key", regexp.MustCompile(`(?s).*-----END [A-Z ]*PRIVATE KEY-----`), "[redacted key]"},
	{"gh", regexp.MustCompile(`gh[pousr]_[A-Za-z0-9_-]{20,}(?:\.[A-Za-z0-9_-]+)*`), mark}, // an App's token may hold a whole JWT
	{"github_pat_", regexp.MustCompile(`github_pat_[A-Za-z0-9_]{20,}`), mark},
	{"sk-ant-", regexp.MustCompile(`sk-ant-[A-Za-z0-9_-]{8,}`), mark},
	{"eyj", regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_.-]{8,}`), mark}, // JWT
	{"ec1h", regexp.MustCompile(`eC1hY2Nlc3MtdG9rZW46[A-Za-z0-9+/=]+`), mark},        // "x-access-token:" and a token, as git sends them
	{".", regexp.MustCompile(`\.[0-9a-f]{64,}`), "." + mark},                         // an attempt's token, after its number
	{"authorization", regexp.MustCompile(`(?i)(authorization` + is + `(?:basic|bearer|token)\s+)` + value), "${1}" + mark},
	{"x-api-key", regexp.MustCompile(`(?i)(x-api-key` + is + `)` + value), "${1}" + mark},
	// The password in a URL, and a token in the place of a user.
	{"://", regexp.MustCompile(`(://[^\s/:@]*:)(?:[^\s/"'?$<{%]|%[0-9A-Fa-f]{2})[^\s/"'?]*@`), "${1}" + mark + "@"},
	{"://", regexp.MustCompile(`://[A-Za-z0-9_.~-]{20,}@`), "://" + mark + "@"},
	{"pgpassword=", regexp.MustCompile(`(PGPASSWORD=)` + word), "${1}" + mark},
}

const (
	is    = `[\\"'\s]*[:=][\\"'\s]*` // between a header and its value, in any notation
	value = `[A-Za-z0-9+/_.~=-]{16,}`
	word  = `(?:'[^'\n]*'|[^\s"'<${%][^\s"']*)` // after "password="
)

// A database address in words. Elsewhere, "password=" is most often source code.
var (
	addressLine = regexp.MustCompile(`(?i).*(?:host|user|dbname)=.*`)
	password    = regexp.MustCompile(`(?i)(password=)` + word)
)

var (
	mu     sync.RWMutex
	hidden []string // the longest first, as one may hold another
)

// Hide makes this process redact these values too, whatever they look like. Of an address with a password both are hidden.
func Hide(values ...string) {
	mu.Lock()
	defer mu.Unlock()
	add := func(v string) {
		if len(v) >= 8 && !slices.Contains(hidden, v) { // a shorter one would tear ordinary words apart
			hidden = append(hidden, v)
		}
	}
	for _, v := range values {
		v = strings.TrimSpace(v)
		add(v)
		if u, err := url.Parse(v); err == nil {
			word, _ := u.User.Password()
			add(word)
		}
	}
	slices.SortStableFunc(hidden, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
}

// Bytes also drops NUL bytes, which the database cannot store in text.
func Bytes(b []byte) []byte {
	b = bytes.ReplaceAll(b, []byte{0}, nil)
	mu.RLock()
	for _, v := range hidden {
		b = bytes.ReplaceAll(b, []byte(v), []byte(mark))
	}
	mu.RUnlock()
	low := bytes.ToLower(b)
	for _, s := range shapes {
		if bytes.Contains(low, []byte(s.need)) {
			b = s.re.ReplaceAll(b, []byte(s.to))
		}
	}
	if bytes.Contains(low, []byte("password=")) {
		b = addressLine.ReplaceAllFunc(b, func(line []byte) []byte { return password.ReplaceAll(line, []byte("${1}"+mark)) })
	}
	return b
}

// String is Bytes for a string.
func String(s string) string { return string(Bytes([]byte(s))) }

type writer struct{ to io.Writer }

// Writer redacts what is written through it. A logger writes each record whole, so no secret is split between two calls.
func Writer(to io.Writer) io.Writer { return writer{to} }

func (w writer) Write(p []byte) (int, error) {
	if _, err := w.to.Write(Bytes(p)); err != nil {
		return 0, err
	}
	return len(p), nil
}
