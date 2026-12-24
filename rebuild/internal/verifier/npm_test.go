package verifier

import (
	"strings"
	"testing"
)

func TestNpmLock(t *testing.T) {
	entry := func(resolved, more string) string {
		return `{"lockfileVersion":3,"packages":{"":{"name":"p"},"node_modules/x":{"version":"1.0.0","resolved":"` + resolved +
			`","integrity":"sha512-` + strings.Repeat("A", 86) + `=="` + more + `}}}`
	}
	const good = "https://registry.npmjs.org/x/-/x-1.0.0.tgz"
	for _, c := range []struct{ lock, want string }{
		{entry(good, ""), ""},
		{entry(good, `,"dependencies":{"y":"^1.2.0"}`), ""},
		{entry(good, `,"dependencies":{"y":"git://a/b"}`), "not a registry version range"},
		{entry(good, `,"link":true`), "is a link to a local directory"},
		{entry(good, `,"hasShrinkwrap":true`), "sets hasShrinkwrap"},
		{entry(good, `,"Resolved":"x"`), "npm reads only the exact key"},
		{entry(good, `,"resolved":"y"`), "repeats the key"},
		{entry("http://registry.npmjs.org/x.tgz", ""), "not an https tarball"},
		{entry("https://github.com/a/b.tgz", ""), "a hosted git address"},
		{entry("https://a@b.c/x.tgz", ""), "npm staging installs only registry tarballs"},
		{strings.Replace(entry(good, ""), "sha512-", "sha1-", 1), "has no sha512 integrity"},
		{strings.Replace(entry(good, ""), "node_modules/x", "../x", 1), "is not a node_modules path"},
		{strings.Replace(entry(good, ""), `"":{"name":"p"},`, "", 1), "has no root entry"},
		{strings.Replace(entry(good, ""), `:3,`, `:1,`, 1), "needs version 2 or 3"},
		{`{"lockfileVersion":3}`, "has no packages map"},
		{`[]`, "is not a JSON object"},
	} {
		if got := npmLockProblem([]byte(c.lock)); c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s\n  gives %q, want %q", c.lock, got, c.want)
		}
	}
}
