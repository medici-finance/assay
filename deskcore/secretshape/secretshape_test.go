package secretshape

import (
	"strings"
	"testing"
)

// The values are put together here, so that nothing in the tree has the form of a secret.
func TestOf(t *testing.T) {
	x := strings.Repeat("aB3", 14)
	digits := strings.Repeat("A1", 8)
	for _, c := range []struct{ name, text string }{
		{"github token", "gh" + "p_" + x}, {"github token", "github" + "_pat_" + x},
		{"gitlab token", "use gl" + "pat-" + x}, {"gitlab token", "gl" + "dt-" + x},
		{"npm token", "np" + "m_" + x}, {"google key", "AI" + "za" + x}, {"google client secret", "GOC" + "SPX-" + x},
		{"aws key id", "AK" + "IA" + digits}, {"model or payment key", "s" + "k-" + x}, {"model or payment key", "s" + "k_live_" + x},
		{"slack token", "xo" + "xb-" + x}, {"private key", "-----BEGIN RSA " + "PRIVATE KEY-----"},
		{"signed token", "ey" + "J" + x + "." + x + "." + x},
		{"authorization header", "Bearer " + x}, {"authorization header", "Authorization" + ": " + x},
		{"authorization header", "PRIVATE-" + "TOKEN: " + x}, {"authorization header", "curl -H 'Cookie" + ": session=" + x + "'"},
		{"login in an address", "https://user:" + "abc" + "@example.invalid/b"}, {"login in an address", "redis://:" + "a/b" + "@example.invalid"},
		{"value of a secret name", "AWS_SECRET_ACCESS_KEY=" + x}, {"value of a secret name", "password=" + "hunter22"}, {"value of a secret name", `clientSecret="` + x + `"`},
	} {
		if got := Of(c.text); got != c.name {
			t.Errorf("%s: %q", c.name, got)
		}
		if cut := Cut("see "+c.text, "-"); strings.Contains(cut, x) && c.name != "private key" && !strings.Contains(c.text, ": ") {
			t.Errorf("%s: %q still holds it", c.name, cut)
		}
	}
	for _, plain := range []string{
		"", "the token is in the vault", "TOKEN=$GH_TOKEN", "password=<from the operator>", `api_key="${KEY}"`, "https://example.invalid/a@b", "https://example.invalid:8443/x",
		"https://user:$PASS@example.invalid", "needs authorization: ask the owner", "sha256:" + strings.Repeat("0a", 32), "task-skeleton-for-the-first-release",
	} {
		if got := Of(plain); got != "" {
			t.Errorf("%q is a %s", plain, got)
		}
	}
}

func TestNames(t *testing.T) {
	for _, n := range []string{"token", "access_token", "accessToken", "clientSecret", "API-KEY", "apiKey", "aws_secret_access_key", "awsSecretAccessKey", "credentials"} {
		if !Names(n) {
			t.Errorf("%s passes", n)
		}
	}
	for _, n := range []string{"tokens", "maxTokens", "secretary", "key", "author", "keyId", "passes"} {
		if Names(n) {
			t.Errorf("%s is refused", n)
		}
	}
}
