package git

import (
	"os"
	"path/filepath"
	"testing"

	gogit "github.com/go-git/go-git/v5"
)

func TestRemoteURLs(t *testing.T) {
	const rewrite = "[url \"https://real.example/\"]\n\tinsteadOf = short:\n"
	for name, c := range map[string]struct{ config, any, fetch string }{
		"plain":        {"[remote \"o\"]\n\turl = https://a.example/o/r\n", "https://a.example/o/r", "https://a.example/o/r"},
		"push only":    {"[remote \"o\"]\n\tpushurl = https://p.example/o/r\n", "https://p.example/o/r", ""},
		"both":         {"[remote \"o\"]\n\tpushurl = https://p.example/o/r\n\turl = https://a.example/o/r\n", "https://a.example/o/r", "https://a.example/o/r"},
		"rewritten":    {rewrite + "[remote \"o\"]\n\tpushurl = short:o/r\n", "https://real.example/o/r", ""},
		"other remote": {"[remote \"x\"]\n\turl = https://a.example/o/r\n", "", ""},
	} {
		dir := t.TempDir()
		if _, err := gogit.PlainInit(dir, false); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".git", "config"), []byte("[core]\n\tbare = false\n"+c.config), 0o644); err != nil {
			t.Fatal(err)
		}
		r, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := r.AnyRemoteURL("o"); got != c.any || (err == nil) != (c.any != "") {
			t.Errorf("%s: any URL %q, %v", name, got, err)
		}
		got, err := r.RemoteURLs("o")
		if (err == nil) != (c.fetch != "") || err == nil && (len(got) != 1 || got[0] != c.fetch) {
			t.Errorf("%s: fetch URLs %q, %v", name, got, err)
		}
	}
}
