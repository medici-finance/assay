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
	for authority, want := range map[string]string{
		"git@github.com":             "ssh://github.com/example-org/one.git",
		"org-1_2.x@github.com":       "ssh://github.com/example-org/one.git",
		"github.com":                 "ssh://github.com/example-org/one.git",
		"[other.example]@github.com": "",
		"a[b@github.com":             "",
		"a%5Bb@github.com":           "",
		"git@[github.com]":           "",
		"@github.com":                "",
	} {
		f := gittest.NewFixture(t)
		mustOut(t, f, "remote", "add", "origin", authority+path)
		got, err := OriginAuthority(f.Dir)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("OriginAuthority with user and host %q = %q, %v; want %q", authority, got, err, want)
		}
	}
}
