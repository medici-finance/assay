package deskkit

import (
	"os/exec"
	"strings"
	"testing"
)

// The set of characters a word may carry unquoted is pinned exactly, so widening it (adding
// `;`, `&`, `*`, ...) fails here rather than in a shell.
//
// regression: #9665
func TestShellQuoteBareSet(t *testing.T) {
	const bare = "ABCDEFGHIJKLMNOPQRSTUVWXYZ" + "abcdefghijklmnopqrstuvwxyz" + "0123456789" + "_./@%+=:,-"
	for r := rune(0); r < 256; r++ {
		word := "x" + string(r) + "y"
		got, want := ShellQuote(word) == word, strings.ContainsRune(bare, r)
		if got != want {
			t.Errorf("%q left unquoted = %v, want %v", r, got, want)
		}
	}
}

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
	for _, s := range []string{"", "a b", "a'b", `a\b`, "a\nb", "a;b|c&d", "$HOME", "$(id)", "`id`", "*?[x]", "~", "#x", "a\"b"} {
		out, err := exec.Command("/bin/sh", "-c", "printf '<%s>' "+ShellQuote(s)).Output()
		if err != nil || string(out) != "<"+s+">" {
			t.Errorf("ShellQuote(%q) = %q, which the shell read as %q (err %v)", s, ShellQuote(s), out, err)
		}
	}
}
