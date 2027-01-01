package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Only a plain origin address is pushed to. The checkout's ssh program is a stub that
// records its arguments and exits 1, so no host is contacted.
//
// regression: #9630
func TestAsRole_PushUserHostChars(t *testing.T) {
	at := "@" + "github.com"
	for name, tc := range map[string]struct {
		prefix string
		suffix string
		want   string // the host argument ssh is given; "" when the push is refused first
	}{
		"plain":       {"git" + at + ":", ".git", "git" + at},
		"scp user":    {"[other.example]" + at + ":", ".git", ""},
		"ssh encoded": {"ssh://%5Bother.example%5D" + at + "/", ".git", ""},
		"ssh port":    {"ssh://" + "git" + at + ":22/", ".git", "git" + at},
		"path 1":      {"ssh://" + "git" + at + "/", "?@" + "[other.example]/x", ""},
		"path 2":      {"ssh://" + "git" + at + "/", "#@" + "[other.example]/x", ""},
		"path 3":      {"ssh://" + "git" + at + "/", "?%40%5Bother.example%5D/x", ""},
	} {
		for _, key := range []string{"remote.origin.url", "remote.origin.pushurl"} {
			t.Run(name+" "+key, func(t *testing.T) {
				dir := t.TempDir()
				log := filepath.Join(dir, "log")
				stub := filepath.Join(dir, "ssh")
				if err := os.WriteFile(stub, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" >>'"+log+"'\nexit 1\n"), 0o700); err != nil {
					t.Fatal(err)
				}
				_, calls, _ := setupDestination(t, destinationCase{repoConfig: [][]string{
					{key, tc.prefix + allowedSlug + tc.suffix},
					{"core.sshCommand", stub},
					{"ssh.variant", "ssh"},
				}})
				token := filepath.Join(dir, "token")
				if err := os.WriteFile(token, []byte(fixtureToken), 0o600); err != nil {
					t.Fatal(err)
				}
				mints := 0
				t.Cleanup(deskkit.SetRoleTokenMinter(func(string, string) (string, string, error) {
					mints++
					return token, "", nil
				}))
				code := run([]string{"push", "--as", "worker"})
				b, _ := os.ReadFile(log)
				args := strings.Fields(string(b))
				if tc.want != "" {
					if !slices.Contains(args, tc.want) {
						t.Fatalf("exit = %d, ssh arguments %q; want host %s", code, args, tc.want)
					}
					return
				}
				if code != deskkit.ExitRefused || mints != 0 || gitCallWith(*calls, "push") != nil || len(args) != 0 {
					t.Fatalf("exit = %d, mints = %d, ssh arguments %q; want exit %d before any mint or push", code, mints, args, deskkit.ExitRefused)
				}
			})
		}
	}
}
