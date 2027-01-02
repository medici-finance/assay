package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// The kept pull request lists hold private text, so they go after seven unused days with any run of
// a deskboard verb, also one that is refused or finds nothing to read.
func TestAnyRunDeletesUnusedPullRequestLists(t *testing.T) {
	for _, verb := range []string{"dispatch", "actions", "throughput"} {
		t.Run(verb, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir()) // no roster, no roots: nothing to read
			deskkit.ReloadConfig()
			t.Cleanup(deskkit.ReloadConfig)
			state, err := deskkit.StateDir()
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(state, "kept-lists")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			file := func(name string, days int) string {
				path, at := filepath.Join(dir, name), time.Now().Add(-time.Duration(days)*24*time.Hour-time.Minute)
				if err := os.WriteFile(path, []byte("text"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(path, at, at); err != nil {
					t.Fatal(err)
				}
				return path
			}
			old, left, used := file("o__r.history.x.json.gz", 7), file(".tmp-77", 8), file("o__s.history.x.json.gz", 6)
			var out, errb bytes.Buffer
			if code := run([]string{verb}, &out, &errb); verb == "actions" && code == deskkit.ExitOK {
				t.Fatalf("exit 0: this run was to be refused\n%s", out.String())
			}
			for _, path := range []string{old, left} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("%s is still there (%v)", filepath.Base(path), err)
				}
			}
			if _, err := os.Stat(used); err != nil {
				t.Errorf("a list used six days ago: %v", err)
			}
		})
	}
}
