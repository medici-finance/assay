package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/reviewhome"
)

const (
	portKey = "credential.https://github.com:443.helper"
	ownKey  = "credential.https://github.com.helper"
)

// plantPortPair writes the two entries found on a live host: an empty reset, then helper, both
// under the origin host spelled with its default port.
func plantPortPair(t *testing.T, dir, helper string) {
	t.Helper()
	mustGit(t, dir, "config", "extensions.worktreeConfig", "true")
	mustGit(t, dir, "config", "--worktree", "--add", portKey, "")
	mustGit(t, dir, "config", "--worktree", "--add", portKey, helper)
}

// liveShape writes the config.worktree of an affected review checkout: the inherited pair
// first, then what deskwt wrote. It returns the helper and the config file's path.
func liveShape(t *testing.T, home string) (helper, cfg string) {
	t.Helper()
	helper = deskkit.AppTokenHelper("x-access-token", "/cell/.config/assay/reviewer-token-1234567")
	admin := mustGit(t, home, "rev-parse", "--absolute-git-dir")
	cfg = filepath.Join(admin, "config.worktree")
	rest, err := os.ReadFile(cfg)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	plantPortPair(t, home, helper)
	mustGit(t, home, "config", "--worktree", "credential.helper", "")
	mustGit(t, home, "config", "--worktree", ownKey, helper)
	for _, k := range transportURLKeys {
		mustGit(t, home, "config", "--worktree", "--add", k, "")
		mustGit(t, home, "config", "--worktree", "--add", k, wantAppURL)
	}
	made, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, append(made, rest...), 0o644); err != nil {
		t.Fatal(err)
	}
	return helper, cfg
}

// Retirement accepts the inherited pair in exactly one form. Anything else under that key, or
// the same pair under any other spelling of the URL, still holds.
func TestReviewConfigHoldAcceptsOnlyTheInheritedPair(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	giveOriginHost(t, work)
	home := filepath.Join(t.TempDir(), "review")
	mustGit(t, work, "worktree", "add", "--quiet", "--detach", home)
	home = resolvePath(home)
	helper, cfg := liveShape(t, home)
	admin := filepath.Dir(cfg)
	live, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if why := reviewConfigHold(newSweepCtx(work), work, home, admin); why != "" {
		t.Fatalf("the live shape is held: %s\n%s", why, live)
	}
	set := func(key string, vals ...string) [][]string {
		out := [][]string{{"--unset-all", portKey}}
		for _, v := range vals {
			out = append(out, []string{"--add", key, v})
		}
		return out
	}
	other := deskkit.AppTokenHelper("x-access-token", "/cell/.config/assay/reviewer-token-1234568")
	for _, tc := range []struct {
		name   string
		tamper [][]string
		held   string
	}{
		{"other host", set("credential.https://example.com:443.helper", "", helper), "credential.https://example.com:443.helper"},
		{"other port", set("credential.https://github.com:8443.helper", "", helper), "credential.https://github.com:8443.helper"},
		{"plain http", set("credential.http://github.com:443.helper", "", helper), "credential.http://github.com:443.helper"},
		{"path", set("credential.https://github.com:443/x.helper", "", helper), "credential.https://github.com:443/x.helper"},
		{"user", set("credential.https://u@github.com:443.helper", "", helper), "credential.https://u@github.com:443.helper"},
		{"wildcard host", set("credential.https://*.com:443.helper", "", helper), "credential.https://*.com:443.helper"},
		{"other key", [][]string{{"credential.https://github.com:443.username", "x"}}, "credential.https://github.com:443.username"},
		{"extra value", set(portKey, "", helper, helper), portKey},
		{"extra reset", set(portKey, "", "", helper), portKey},
		{"order", set(portKey, helper, ""), portKey},
		{"no reset", set(portKey, helper), portKey},
		{"reset only", set(portKey, ""), portKey},
		{"one character", set(portKey, "", helper[:len(helper)-1]+"g"), portKey},
		{"trailing blank", set(portKey, "", helper+" "), portKey},
		{"other token file", set(portKey, "", other), portKey},
		{"other user", set(portKey, "", deskkit.AppTokenHelper("oauth2", "/cell/.config/assay/reviewer-token-1234567")), portKey},
		{"program", set(portKey, "", "!/bin/sh -c true"), portKey},
		// The same foreign program under both keys: equality alone is not the proof.
		{"program twice", [][]string{{"--replace-all", portKey, "!/bin/sh -c true", "^!f"}, {"--replace-all", ownKey, "!/bin/sh -c true"}}, portKey},
		{"no own helper", [][]string{{"--unset-all", ownKey}}, portKey},
		{"second own helper", [][]string{{"--add", ownKey, helper}}, portKey},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(cfg, live, 0o644); err != nil {
				t.Fatal(err)
			}
			for _, args := range tc.tamper {
				mustGit(t, home, append([]string{"config", "--worktree"}, args...)...)
			}
			why := reviewConfigHold(newSweepCtx(work), work, home, admin)
			if !strings.Contains(why, "per-worktree configuration sets "+strconv.Quote(tc.held)) {
				t.Fatalf("want %s held, got %q", tc.held, why)
			}
		})
	}
	// A valueless entry is not the empty reset.
	text := strings.Replace(string(live), "\thelper = \n", "\thelper\n", 1)
	if text == string(live) {
		t.Fatalf("fixture: no empty helper line in\n%s", live)
	}
	if err := os.WriteFile(cfg, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if why := reviewConfigHold(newSweepCtx(work), work, home, admin); !strings.Contains(why, strconv.Quote(portKey)) {
		t.Fatalf("valueless reset accepted: %q", why)
	}
}

// liveReview is a confirmed review checkout with the live config, cut from a base whose origin
// is the network address.
func liveReview(t *testing.T) (work string, r reviewhome.Receipt, admin string) {
	t.Helper()
	work, r, admin = finishedReview(t)
	liveShape(t, r.Home)
	giveOriginHost(t, work)
	old := listDispatchClaims
	listDispatchClaims = func(string, string) (map[string]bool, error) { return map[string]bool{}, nil }
	t.Cleanup(func() { listDispatchClaims = old })
	return work, r, admin
}

// The live shape retires with no edit to its config, and every other reason to keep a review
// checkout still keeps it.
func TestInheritedPairRetiresAndOtherHoldsStay(t *testing.T) {
	for _, tc := range []struct {
		name string
		arm  func(t *testing.T, work string, r reviewhome.Receipt)
		ack  bool
		held string // "" = retired
	}{
		{"finished", nil, true, ""},
		{"handoff pending", nil, false, "awaiting reviewer exit"},
		{"dirty", func(t *testing.T, _ string, r reviewhome.Receipt) {
			writeFile(t, filepath.Join(r.Home, "README.md"), "changed\n")
		}, true, "files require handoff"},
		{"untracked", func(t *testing.T, _ string, r reviewhome.Receipt) {
			writeFile(t, filepath.Join(r.Home, "notes"), "n\n")
		}, true, "files require handoff"},
		{"unpushed", func(t *testing.T, work string, r reviewhome.Receipt) {
			dropTrackingRef(t, work, r.Head)
			next := execCommand // withEnv restores it
			execCommand = func(name string, args ...string) *exec.Cmd {
				if slices.Contains(args, "ls-remote") { // the forge publishes no such head
					return exec.Command("git", "--version")
				}
				return next(name, args...)
			}
		}, true, "no longer advertises"},
		{"new commit", func(t *testing.T, _ string, r reviewhome.Receipt) {
			mustGit(t, r.Home, "-c", "user.name=t", "-c", "user.email=t@example.org", "commit", "--quiet", "--allow-empty", "-m", "local")
		}, true, "HEAD changed"},
		{"locked", func(t *testing.T, work string, r reviewhome.Receipt) { bareLock(t, work, r.Home) }, true, "locked"},
		{"claimed", func(_ *testing.T, _ string, r reviewhome.Receipt) {
			listDispatchClaims = func(string, string) (map[string]bool, error) { return map[string]bool{r.Key: true}, nil }
		}, true, "cannot prove release"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			work, r, admin := liveReview(t)
			if tc.ack {
				if err := r.Acknowledge(admin); err != nil {
					t.Fatal(err)
				}
			}
			if tc.arm != nil {
				tc.arm(t, work, r)
			}
			out := pruneOK(t, "--no-singleton")
			if tc.held == "" {
				if !strings.Contains(out, "review_retired=1 review_backlog=0") {
					t.Fatal(out)
				}
				gone(t, r.Home, out)
				return
			}
			if !strings.Contains(out, "review_retired=0 review_backlog=1") || !strings.Contains(out, tc.held) {
				t.Fatalf("want held for %q:\n%s", tc.held, out)
			}
			assertExists(t, r.Home)
		})
	}
}

// Retirement never runs a credential helper of the checkout: not the accepted pair, and not a
// planted one, which holds the checkout.
func TestRetirementRunsNoCredentialHelper(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the probe is a POSIX shell script")
	}
	for _, planted := range []bool{false, true} {
		t.Run("planted="+strconv.FormatBool(planted), func(t *testing.T) {
			_, r, _ := liveReview(t)
			dir := t.TempDir()
			marker := filepath.Join(dir, "ran")
			// The desk's helper reads its token file with cat; this cat leaves a mark.
			cat := filepath.Join(dir, "cat")
			writeFile(t, cat, "#!/bin/sh\necho ran >> '"+marker+"'\n")
			if err := os.Chmod(cat, 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			if planted {
				mustGit(t, r.Home, "config", "--worktree", "--unset-all", portKey)
				mustGit(t, r.Home, "config", "--worktree", "--add", portKey, "")
				mustGit(t, r.Home, "config", "--worktree", "--add", portKey, "!f(){ cat x; }; f")
			}
			// The probe works: asking git for a credential in the checkout runs the helper.
			ask := exec.Command("git", "-C", r.Home, "credential", "fill")
			ask.Stdin = strings.NewReader("protocol=https\nhost=github.com:443\n\n")
			ask.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS=")
			_, _ = ask.CombinedOutput()
			if err := os.Remove(marker); err != nil {
				t.Fatalf("fixture: the helper did not run when asked: %v", err)
			}
			rc, out, diag := runCapBoth(t, []string{"review-exited", r.Home, r.Attempt})
			want := "review checkout retired"
			if planted {
				want = "per-worktree configuration sets " + strconv.Quote(portKey)
			}
			if rc != 0 || !strings.Contains(out, want) {
				t.Fatalf("%d %s %s", rc, out, diag)
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("retirement ran a credential helper (%v)", err)
			}
		})
	}
}
