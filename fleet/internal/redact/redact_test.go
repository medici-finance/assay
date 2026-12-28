package redact_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/fakes"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

// Every kind of secret is found wherever it stands, and what stands around it stays.
func TestEveryKindOfSecretIsHidden(t *testing.T) {
	for _, s := range fakes.Secrets() {
		for _, around := range [][2]string{{"before ", " after"}, {"before \x1b[31m", "\x1b[0m after"}, {`before {"a":"x\n`, `\n"} after`}, {"before (", "), after"}, {"before\n", "\nafter"}} {
			hidden := strings.Replace(s.Text, s.Core, "[redacted]", 1)
			if strings.HasPrefix(s.Name, "App key") {
				hidden = "[redacted key]"
			}
			got, want := redact.String(around[0]+s.Text+around[1]), around[0]+hidden+around[1]
			if strings.HasPrefix(s.Name, "database password") { // what follows without a space could be part of it
				got, want = s.Left(got), ""
			}
			if got != want {
				t.Errorf("%s: %q, want %q", s.Name, got, want)
			}
			got = redact.String(around[0] + s.Text + around[1])
			if again := redact.String(got); again != got {
				t.Errorf("%s: redacted twice it is %q, once %q", s.Name, again, got)
			}
		}
	}
}

// Each letter that a kind of secret may have is seen as part of it, and it is known from its shortest length on.
func TestAlphabetsOfSecrets(t *testing.T) {
	const url, b64, hex = "aZ09_-", "aZ09+/=", "a0f9"
	for _, c := range []struct {
		before, letters, after string
		least                  int
	}{
		{"ghp_", url, " ", 20}, {"ghs_12345678901234567890.", url, " ", 1}, {"ghs_12345678901234567890.a.", url, " ", 1}, {"github_pat_", "aZ09_", " ", 20}, {"sk-ant-", url, " ", 8},
		{"eyJ", url, ".eyJ12345678 ", 8}, {"eyJ12345678.eyJ", url + ".", " ", 8}, {"eC1hY2Nlc3MtdG9rZW46", b64, " ", 1}, {"7.", hex, " ", 64},
		{"Authorization: Basic ", "aZ09+/_.~=-", " ", 16}, {"authorization = 'bearer ", "aZ09+/_.~=-", "'", 16}, {"AUTHORIZATION=token  ", "aZ09+/_.~=-", " ", 16}, {`\"Authorization\" : \"Bearer `, "aZ09+/_.~=-", `\"`, 16},
		{"x-api-key: ", "aZ09+/_.~=-", " ", 16}, {"'X-Api-Key' : '", "aZ09+/_.~=-", "'", 16}, {`\"x-api-key\":\"`, "aZ09+/_.~=-", `\"`, 16}, {"X-API-KEY=", "aZ09+/_.~=-", " ", 16},
		{"://", "aZ09_.~-", "@h", 20}, {"://u:", "aZ09_.~-!*(),;:&=+@#}>%", "@h", 1}, {"://:", "aZ09", "@h", 1}, {"://u:%4F", "a", "@h", 0}, {"://u:%0a", "a", "@h", 0}, {"://u:%fA", "a", "@h", 0}, {"://u:%9e", "a", "@h", 0},
		{"PGPASSWORD=a", "aZ09/@:$%<{", " ", 1}, {"PGPASSWORD=", "aZ09/", `"`, 1}, {"HOST=x password=", "aZ09/@:", " ", 1}, {"user=x PASSWORD='", "a $%<{\"", "' ", 1}, {"dbname=x password=", "a", "'", 1},
	} {
		for i := range c.letters {
			ch := c.letters[i : i+1]
			whole := strings.Repeat("a", max(c.least-1, 0)) + ch + strings.Repeat("a", 3) + ch // after as many as are needed
			least := strings.Repeat("a", max(c.least-1, 0))
			if c.least > 1 {
				least = ch + strings.Repeat("a", c.least-1)
			} else if c.least == 1 {
				least = "a"
			}
			for _, secret := range []string{whole, least} {
				got := redact.String("<" + c.before + secret + c.after + ">")
				if strings.Contains(got, "a"+ch) || strings.Contains(got, "aa") || !strings.Contains(got, "[redacted]") || !strings.HasSuffix(got, c.after[len(c.after)-1:]+">") {
					t.Errorf("%s with %q: %q", c.before+secret, ch, got)
				}
			}
		}
		if c.least > 1 {
			short := c.before + strings.Repeat("a", c.least-1) + c.after
			if got := redact.String(short); got != short {
				t.Errorf("%q is too short to be one, and became %q", short, got)
			}
		}
	}
}

// A key of which only the start or only the end is there is still a key.
func TestPartOfAKeyIsHidden(t *testing.T) {
	for _, s := range fakes.Secrets() {
		if !strings.HasPrefix(s.Name, "App key") {
			continue
		}
		at := strings.Index(s.Text, s.Core)
		for _, part := range []string{s.Text[:len(s.Text)-40], s.Text[:at+60], s.Text[at:], s.Text[at+30:]} {
			if left := s.Left(redact.String("x " + part)); left != "" {
				t.Errorf("%s is left of %q", left, part)
			}
		}
	}
}

// An agent reads source code through this. What only names a secret, or looks a little like one, must come through unchanged.
func TestOtherTextStaysAsItIs(t *testing.T) {
	for _, s := range []string{
		`curl -H "Authorization: Bearer $TOKEN" -H "x-api-key: ${KEY}" https://$USER:$PASS@host/x`,
		`req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))`,
		"Authorization: Bearer <attempt token>", "postgres://fleet:${PW}@db/fleet", "postgres://fleet:<password>@db/fleet", `fmt.Sprintf("postgres://%s:%s@%s:%d/%s", u, p)`,
		"http://127.0.0.1:8080/a@b", "http://localhost:8080?to=a@example.com", "git@github.com:o/r.git", "https://docs.example/@scope/name",
		`["http://a:1","b@c"]`, `['http://a:1','b@c']`, "http://a\nb:c@d", "http://a:\nc@d", "http://a:b\nc@d", "http://a/b:c@d", "http://a@b:c@d/", "http://a:/c@d", `"http://a":"b@c"`, "'http://a':'b@c'", "http://u:{pw}@h", "http://u:%s@h", "http://u:%d@h", "http://a:1?b=c@d", "http://a:?b=c@d",
		`http://a:"b@c"`, "http://a:'b@c'", "user=x password=\"y\"", "PGPASSWORD=$PW PGPASSWORD=${PW} PGPASSWORD=<it> PGPASSWORD={pw} PGPASSWORD=%s PGPASSWORD='", "PGPASSWORD= x",
		"user=x password=$PW host=y", "password=secret, said the page", "connect(password=password)",
		strings.Repeat("0a1b2c3d", 5) + " " + strings.Repeat("0a1b2c3d", 8), "7.5", "v1.0a1b2c3d", "risk-antenna", "ghp_ is the prefix", "ghost_writer", "eyJhbGciOiJIUzI1NiJ9 alone",
		"-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----", "-----BEGIN PUBLIC KEY-----\nMIIB\n-----END PUBLIC KEY-----", "the token of the authorization: basic understanding",
	} {
		if got := redact.String(s); got != s {
			t.Errorf("%q became %q", s, got)
		}
	}
	if got := redact.String("plain\x00 text"); got != "plain text" {
		t.Errorf("NUL: %q", got)
	}
}

// What a process was told to hide it hides in any form, also the password alone out of an address. A short one would tear words apart.
func TestValuesOfThisProcessAreHidden(t *testing.T) {
	redact.Hide("bad\x7f://address", "plain-operator-word", "plain-operator-word-and-more", " spaced-out-word\n", "postgres://u:odd%2Fpass%20word@db/x", "", "ab", "sevenly", "eightful")
	for in, want := range map[string]string{
		"xplain-operator-wordx": "x[redacted]x", "plain-operator-word-and-more": "[redacted]", "a spaced-out-word b": "a [redacted] b",
		"password odd/pass word was refused": "password [redacted] was refused", "is postgres://u:odd%2Fpass%20word@db/x valid": "is [redacted] valid",
		"abc sevenly": "abc sevenly", "eightful": "[redacted]", "PGPASSWORD=abc d": "PGPASSWORD=[redacted] d",
	} {
		if got := redact.String(in); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
}

type broken struct{}

func (broken) Write([]byte) (int, error) { return 0, fmt.Errorf("full") }

// A log goes through a writer that hides, and the logger does not notice.
func TestLogIsRedacted(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(redact.Writer(&out), nil))
	for _, s := range fakes.Secrets() {
		out.Reset()
		log.Warn("it said "+s.Text+" and", "err", "failed\n"+s.Text, "after", "end")
		if left := s.Left(out.String()); left != "" || !strings.HasSuffix(out.String(), "\"after\":\"end\"}\n") {
			t.Errorf("%s: %s", left, out.String())
		}
	}
	long := "ghp_" + strings.Repeat("a", 40)
	if n, err := redact.Writer(&out).Write([]byte(long)); n != len(long) || err != nil {
		t.Errorf("a shorter text is no short write: %d %v", n, err)
	}
	if n, err := redact.Writer(broken{}).Write([]byte("x")); n != 0 || err == nil {
		t.Errorf("a failed write: %d %v", n, err)
	}
}
