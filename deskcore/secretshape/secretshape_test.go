package secretshape

import (
	"strings"
	"testing"
)

// The values are put together here, so that nothing in the tree has the form of a secret.
// regression: #10207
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
		if got := Of("send this:\n" + c.text + "\nand stop"); got != c.name {
			t.Errorf("%s on a later line: %q", c.name, got)
		}
		for _, esc := range []string{`\n`, `\r\n`, `\t`, `\\n`, `\x0a`, `\u000a`, `\u0009`, `\012`, `\11`} {
			text := "send this:" + esc + c.text + `\nand stop`
			if got := Of(text); got != c.name {
				t.Errorf("%s after %s: %q", c.name, esc, got)
			}
			if cut := Cut(text, "-"); strings.Contains(cut, x) && c.name != "private key" {
				t.Errorf("%s after %s: %q still holds it", c.name, esc, cut)
			}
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

// A header that does not start the value, and an address whose user is the credential.
// regression: #10207
func TestOfAnywhere(t *testing.T) {
	name, made := "Authori"+"zation", "opaque-"+strings.Repeat("z", 6)
	code := "made0up" + strings.Repeat("z", 6)
	key := "made-up-" + strings.Repeat("z", 12)
	uuid := "00000000-1111-4222-8333-" + strings.Repeat("4", 12)
	for want, texts := range map[string][]string{
		"authorization header": {
			"curl -H '" + name + ": token " + made + "' https://example.invalid", `curl -H "` + name + ": " + made + `" https://example.invalid`,
			"curl -H '" + name + `: Digest username="a", response="` + made + `"'`, "curl -H " + name + ":" + made + " https://example.invalid",
			"curl --header=" + name + ":" + made, "curl -H 'Proxy-" + name + ": Negotiate " + made + "'", `run "curl -H \"` + name + ": token " + made + `\""`,
			"send this:\n" + name + ": token " + made, "send this:\r\n" + name + ": " + made + "\r\nAccept: text/plain", "send this:\n  " + strings.ToLower(name) + ": " + made,
			"send this:\n" + name + `: Digest username="$USER", response="` + made + `"`, "trace:\n> " + name + ": token " + made, "send this:\n" + name + `: Digest username="a", response="` + made + `"`,
			`{"` + name + `": "token ` + made + `"}`, "http GET example.invalid " + name + ":" + made,
			"send " + name + ": token " + code + " with it", "send " + name + `: Digest username="a", response="` + made + `" with it`,
			"send " + name + ": " + strings.Repeat("z9", 10) + " with it", "push, then " + name + ": hmac " + strings.Repeat("z", 20),
			// What follows the value does not hide it.
			"send this:\n" + name + ": " + uuid + " # the robot", "send this:\n" + name + ": " + uuid + ", then stop", "send this:\n" + name + ": token " + made + " # the robot",
			"send this:\n" + name + ": token " + made + " // the robot", "curl -H '" + name + ": " + uuid + ", then stop' https://example.invalid", `{"` + name + `": "` + uuid + `, then stop"}`,
			`{"` + name + `": ["token ` + made + `"]}`, `{"` + name + "\": [\n  \"" + made + "\"\n]}", "send " + name + ": " + uuid + " with it", "send " + name + `: "` + uuid + `" with it`,
			"send " + name + ": SG." + strings.Repeat("z9", 11) + "." + strings.Repeat("z9", 21) + " with it", "send " + name + ": key-" + strings.Repeat("z", 20) + " with it",
			"curl -H " + name + `:\ ` + uuid + " https://example.invalid", "curl -H " + name + `:\ token\ ` + made + " https://example.invalid",
			// One text for each part of the patterns that no text above needs.
			"curl -H " + name + ": " + made, "curl --header " + name + ": " + made, "send this:\n- " + name + ": token " + made, "send this:\n* " + name + ": token " + made,
			"send this:\n+ " + name + ": token " + made, "send this:\n2. " + name + ": token " + made,
			// Whatever stands before the name.
			`printf 'GET / HTTP/1.1\r\n` + name + ": token " + code + `\r\n\r\n'`, `printf 'GET / HTTP/1.1\r\n` + name + ": " + uuid + `\r\n\r\n'`,
			`printf 'GET / HTTP/1.1\r\n` + name + ": token " + made + `\r\n\r\n'`, `{"body":"send this:\n` + name + ": token " + key + `"}`,
			`{"body":"send this:\n` + name + ":" + made + `"}`, `send this:\t` + name + ": token " + code + " with it",
			"see HTTP_" + strings.ToUpper(name) + ": token " + code + " with it", "HTTP_" + strings.ToUpper(name) + ": " + uuid + " with it", "see X_" + name + ": " + uuid + " with it",
			"send this:\nHTTP_" + strings.ToUpper(name) + ": token " + made, "curl -H HTTP_" + strings.ToUpper(name) + ":" + made, "see re" + name + ": token " + code + " with it",
			"send this:\nHTTP_PROXY_" + strings.ToUpper(name) + ": token " + made, `{"body":"send this:\\n` + name + ": token " + made + `\\nAccept: text/plain"}`, "send " + name + `:\ttoken ` + code + " with it",
			"send " + name + ": token zzzzzzzz1 with it", "send " + name + ": token z1zzzzzz with it",
		},
		"login in an address": {
			"https://" + key + "@example.invalid/b", "clone https://" + key + ":@example.invalid/b.git now", "redis://" + key + "@example.invalid",
			"https://example.invalid:8443/cb?next=https://" + key + "@example.invalid",
		},
	} {
		for _, text := range texts {
			if got := Of(text); got != want {
				t.Errorf("%q is %q, want %q", text, got, want)
			}
			cut := Cut(text, "-")
			for _, v := range []string{made, code, key, uuid} {
				if strings.Contains(cut, v) {
					t.Errorf("%q still holds it", cut)
				}
			}
		}
	}
	// Only the character before the name goes with a credential that is found behind an escape.
	if got, want := Cut(`first\n, send this:\t`+name+":"+made+" with it", "-"), `first\n, send this:\- with it`; got != want {
		t.Errorf("cut to %q, want %q", got, want)
	}
	for _, plain := range []string{
		"needs authorization: ask the owner", "Not started. Authorization: ask the owner first", "Scope: one file\nAuthorization: ask the owner",
		"Scope: one file\n- authorization: requires approval from the owner", "says authorization: token required for a push",
		"needs authorization: token refresh fails", "the authorization: digest mismatch is known", "needs authorization: see docs/streams/example/brief-09.md",
		"needs authorization: 2026-12-30 at the latest", `the "authorization: ask the owner" line`, "the authorization header is missing", "authorizations: 12345678 of them",
		"Scope: one file\nAuthorization: 2026-12-30 at the latest", "Scope: one file\nAuthorization: requires approval, then a merge", "needs authorization: brief-09-instance-contract.md first",
		"Scope: one file\nAuthorization: [redacted]", "see human-authorization:act-00000001", "curl -H Authorization:\\ $GH_TOKEN https://example.invalid", `{"Authorization": ["token $GH_TOKEN"]}`,
		"curl -H 'Authorization: token $GH_TOKEN' https://example.invalid", `curl -H "Authorization: Bearer ${API_TOKEN}"`, "curl -H 'Authorization: token <from the operator>'",
		"send this:\nAuthorization: token $GH_TOKEN", "send this:\nAuthorization: Digest username=\"$USER\"", "curl -H 'Authorization: ***'", `{"Authorization": "token {{ .Token }}"}`,
		`{"body":"Scope: one file\nAuthorization: ask the owner\n"}`, `printf 'Authorization: token $GH_TOKEN\r\n'`, `printf 'GET / HTTP/1.1\r\nAuthorization: token $GH_TOKEN\r\n\r\n'`,
		`the pattern \nauthorization: see the spec`, `C:\new\tools\notes.md`,
		"https://user@example.invalid/o/r", "https://x-access-token@example.invalid/o/r.git", "ssh://git@github.com/example-org/project.git", "postgres://postgres:@example.invalid/db",
		"https://$GH_TOKEN_OF_THE_ROLE@example.invalid", "https://${GH_TOKEN_OF_THE_ROLE}@example.invalid", "https://<token of the role>@example.invalid", "https://<token-of-the-role>:@example.invalid",
		"https://a-long-name.example.invalid/a@b", "https://a-long-name.example.invalid?to=a@b", "git@github.com:example-org/project.git",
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
