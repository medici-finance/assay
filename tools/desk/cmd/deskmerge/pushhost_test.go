package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// The merge is pushed only to the host the repo's fetch endpoint is on, read from a plain
// address. The checkout's ssh program is a stub that records its arguments and exits 1.
//
// regression: #9630
func TestPushDestinationHost(t *testing.T) {
	at := "@" + "forge.example"
	for name, tc := range map[string]struct {
		prefix, suffix string
		reaches        string // the host argument ssh is given; "" when the push is refused first
	}{
		"plain scp":     {"git" + at + ":", ".git", "git" + at},
		"plain ssh":     {"ssh://" + "git" + at + "/", ".git", "git" + at},
		"other host":    {"git" + "@" + "other.example:", ".git", ""},
		"other https":   {"https://other.example/", ".git", ""},
		"user scp":      {"[other.example]" + at + ":", ".git", ""},
		"ssh encoded":   {"ssh://%5Bother.example%5D" + at + "/", ".git", ""},
		"https mark":    {"https://forge.example?x/", ".git", ""},
		"https hash":    {"https://forge.example#x/", ".git", ""},
		"early mark":    {"ssh://" + "git" + at + "/x?/", ".git", ""},
		"cleartext":     {"http://forge.example/", ".git", ""},
		"git scheme":    {"git://forge.example/", ".git", ""},
		"remote helper": {"other::x/", ".git", ""},
	} {
		for _, dry := range []bool{false, true} {
			if dry {
				if !strings.HasSuffix(name, "scp") {
					continue // the gate runs before the dry run answers; two cases show it
				}
				name += " (dry run)"
			}
			t.Run(name, func(t *testing.T) {
				withScratchTemp(t)
				w := newWorld(t, map[string]string{"pr.txt": "a\n"}, map[string]string{"main.txt": "b\n"})
				dir := t.TempDir()
				log, stub := filepath.Join(dir, "log"), filepath.Join(dir, "ssh")
				if err := os.WriteFile(stub, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" >>'"+log+"'\nexit 1\n"), 0o700); err != nil {
					t.Fatal(err)
				}
				for _, kv := range [][2]string{
					{"remote.origin.pushurl", tc.prefix + testRepo + tc.suffix},
					{"core.sshCommand", stub},
					{"ssh.variant", "ssh"},
					{"protocol.https.allow", "never"},
					{"protocol.http.allow", "never"},
					{"protocol.git.allow", "never"},
				} {
					git(t, w.root, "config", kv[0], kv[1])
				}
				w.install(t, defaultPR(), true)
				prev := fetchEndpointFn
				fetchEndpointFn = func(string, string) (deskkit.ForgeGitEndpoint, error) {
					return deskkit.ForgeGitEndpoint{Host: "forge.example"}, nil
				}
				t.Cleanup(func() { fetchEndpointFn = prev })

				args := []string{verbMerge, "-R", testRepo, "7", "--repo-root", w.root, "--rulings", w.rulingsFile(t, signOffURL)}
				if dry {
					args = append(args, "--dry-run")
				}
				code, out := cli(args...)
				b, _ := os.ReadFile(log)
				if tc.reaches == "" {
					if code != deskkit.ExitRefused || len(b) != 0 {
						t.Fatalf("exit = %d, ssh arguments %q; want exit %d and no push\n%s", code, b, deskkit.ExitRefused, out)
					}
					w.assertNoPush(t)
					return
				}
				if dry {
					if code != deskkit.ExitOK || len(b) != 0 {
						t.Fatalf("dry run exit = %d, ssh arguments %q; want 0 and none\n%s", code, b, out)
					}
					return
				}
				if !strings.Contains(string(b), tc.reaches+"\n") {
					t.Fatalf("exit = %d, ssh arguments %q; want host %s\n%s", code, b, tc.reaches, out)
				}
			})
		}
	}
}

// An endpoint that cannot be resolved leaves the push host unproven, so nothing is pushed.
//
// regression: #9630
func TestPushHostUnresolved(t *testing.T) {
	root := redactFixtureRepo(t, plantedHTTPS+"example-org/example-repo.git")
	prev := fetchEndpointFn
	t.Cleanup(func() { fetchEndpointFn = prev })
	fetchEndpointFn = func(string, string) (deskkit.ForgeGitEndpoint, error) {
		return deskkit.ForgeGitEndpoint{}, deskkit.Unverifiable("no endpoint", nil)
	}
	assertRedacted(t, gatePushDestinations(root, "example-org/example-repo"), "no endpoint")
	fetchEndpointFn = func(string, string) (deskkit.ForgeGitEndpoint, error) {
		return deskkit.ForgeGitEndpoint{Host: "forge.example"}, nil
	}
	assertRedacted(t, gatePushDestinations(root, "example-org/example-repo"), "is not a plain https or SSH address on forge.example")
}
