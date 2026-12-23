package gitcore

import (
	"os"
	"testing"

	"github.com/medici-finance/assay/gitcore/gittest"
)

// regression: #9630
func TestOriginUserHostChars(t *testing.T) {
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_CONFIG_PARAMETERS", "")
	const path = ":example-org/one.git"
	at := "@" + "github.com"
	for authority, want := range map[string]string{
		"git" + at:             "ssh://github.com/example-org/one.git",
		"org-1_2.x" + at:       "ssh://github.com/example-org/one.git",
		"github.com":           "ssh://github.com/example-org/one.git",
		"[other.example]" + at: "",
		"a[b" + at:             "",
		"a%5Bb" + at:           "",
		"git@[github.com]":     "",
		at:                     "",
	} {
		f := gittest.NewFixture(t)
		mustOut(t, f, "remote", "add", "origin", authority+path)
		got, err := OriginAuthority(f.Dir)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("OriginAuthority with user and host %q = %q, %v; want %q", authority, got, err, want)
		}
	}
}

// regression: #9630
func TestOriginPathChars(t *testing.T) {
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_CONFIG_PARAMETERS", "")
	const path = "example-org/one.git"
	for _, prefix := range []string{"ssh://github.com/", "github.com:"} {
		for _, suffix := range []string{"", "?x", "#x", "%20x", "@x", "[x", "]x", `\x`} {
			f := gittest.NewFixture(t)
			mustOut(t, f, "remote", "add", "origin", prefix+path+suffix)
			want := ""
			if suffix == "" {
				want = "ssh://github.com/" + path
			}
			got, err := OriginAuthority(f.Dir)
			if got != want || (err == nil) != (want != "") {
				t.Errorf("OriginAuthority(%q) = %q, %v; want %q", prefix+path+suffix, got, err, want)
			}
		}
	}
}

// regression: #9630
func TestSCPHostChars(t *testing.T) {
	for authority, want := range map[string]string{
		"a.b-c_1":      "a.b-c_1",
		"u.v-w_2@host": "host",
		"a@b@host":     "",
		"a@":           "",
		"":             "",
	} {
		if got, ok := SCPHost(authority); got != want || ok != (want != "") {
			t.Errorf("SCPHost(%q) = %q, %v; want %q", authority, got, ok, want)
		}
	}
	for _, c := range "+%~!:/?#[]\\ é" {
		for _, authority := range []string{"ho" + string(c) + "st", "u" + string(c) + "v@host"} {
			if got, ok := SCPHost(authority); ok {
				t.Errorf("SCPHost(%q) = %q; want a refusal", authority, got)
			}
		}
	}
}
