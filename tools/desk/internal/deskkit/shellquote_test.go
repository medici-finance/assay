package deskkit

import (
	"os/exec"
	"testing"
)

// A plain path is left as it reads; anything else comes back from a real shell as the one
// word that went in.
//
// regression: #9655
func TestShellQuote(t *testing.T) {
	for _, plain := range []string{"/repo/.worktrees/a-b_c.d", "owner/name@v1.0.0"} {
		if got := ShellQuote(plain); got != plain {
			t.Errorf("ShellQuote(%q) = %q, want it unchanged", plain, got)
		}
	}
	for _, s := range []string{"", "a b", "a'b", `a\b`, "a\nb", "a;b|c&d", "$HOME", "$(id)", "`id`", "*?[x]", "~/x", "#x", "a\"b"} {
		out, err := exec.Command("/bin/sh", "-c", "printf '<%s>' "+ShellQuote(s)).Output()
		if err != nil || string(out) != "<"+s+">" {
			t.Errorf("ShellQuote(%q) = %q, which the shell read as %q (err %v)", s, ShellQuote(s), out, err)
		}
	}
}
