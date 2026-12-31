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

// scoped is every key in dir's own config, in file order.
func scoped(t *testing.T, dir string) []string {
	t.Helper()
	return gitLines(t, dir, "config", "--worktree", "--name-only", "--list")
}

func credentialKeys(keys []string) []string {
	keys = slices.DeleteFunc(keys, func(k string) bool { return !strings.HasPrefix(k, "credential.") })
	slices.Sort(keys)
	return keys
}

const (
	otherHostKey    = "credential.https://ghe.example.org.helper"
	otherHostHelper = "!f(){ echo username=me; echo password=OTHER-HOST; }; f"
)

func roleLogin(t *testing.T, dir string) bool {
	t.Helper()
	return strings.Contains(credentialFill(t, dir, "https", "github.com:443"), "password="+fixtureTokenValue)
}

// A new checkout deskwt gives a role transport keeps no credential key copied from the worktree
// it was cut from. wire-role is given a worktree that already exists, so there only the
// spellings of the role's own host go. The parent keeps its own.
func TestRoleWorktreeInheritsNoCredentialKeys(t *testing.T) {
	requireGitListReset(t)
	for _, inherit := range []bool{true, false} {
		for _, verb := range []string{"add", "role-init", "wire-role"} {
			t.Run(verb+"/inherit="+strconv.FormatBool(inherit), func(t *testing.T) {
				work := newRepo(t)
				withEnv(t, work)
				giveOriginHost(t, work)
				root := filepath.Join(t.TempDir(), "root")
				mustGit(t, work, "worktree", "add", "--quiet", "--detach", root)
				rootKeys := []string{"credential.helper", otherHostKey, ownKey, portKey, portKey, "credential.usehttppath"}
				want := []string{"credential.helper", ownKey}
				if inherit {
					liveShape(t, root) // a desk home: the pair, then what deskwt wrote
					mustGit(t, root, "config", "--worktree", "credential.useHttpPath", "true")
					mustGit(t, root, "config", "--worktree", otherHostKey, otherHostHelper)
					// The premise: git itself copies the keys.
					bare := filepath.Join(t.TempDir(), "bare")
					mustGit(t, root, "worktree", "add", "--quiet", "--detach", bare)
					if got := credentialKeys(scoped(t, bare)); !slices.Equal(got, rootKeys) {
						t.Fatalf("fixture: git copied %v", got)
					}
					if verb == "wire-role" {
						want = []string{"credential.helper", otherHostKey, ownKey, "credential.usehttppath"}
					}
				}
				getwd = func() (string, error) { return root, nil } // withEnv restores it
				var home string
				switch verb {
				case "add":
					home = mustProvision(t, []string{"add", "review-x", "--detach", "--role", "reviewer"})
				case "role-init":
					home = mustProvision(t, []string{"role-init", "--role", "worker", "--session", "s1", "--no-fetch"})
				case "wire-role":
					home = filepath.Join(t.TempDir(), "session-root")
					mustGit(t, root, "worktree", "add", "--quiet", "--detach", home)
					if rc, diag := runCapErr(t, []string{"wire-role", home, "--role", "verifier"}); rc != 0 {
						t.Fatalf("%d %s", rc, diag)
					}
				}
				if got := credentialKeys(scoped(t, home)); !slices.Equal(got, want) {
					t.Fatalf("credential keys in the new worktree = %v, want %v", got, want)
				}
				if !roleLogin(t, home) {
					t.Fatal("the role's own helper does not answer")
				}
				if inherit {
					if got := credentialKeys(scoped(t, root)); !slices.Equal(got, rootKeys) {
						t.Fatalf("the home's own keys changed: %v", got)
					}
				}
			})
		}
	}
}

// homeShapes are credential blocks a role home can hold, each in the order written. Git reads
// them top to bottom and an empty credential.helper throws away every helper above it, so each
// order is a case of its own. H stands for the role's helper.
var homeShapes = []struct{ name, block string }{
	{"own reset pair", "own reset pair"},
	{"pair reset own", "pair reset own"},
	{"reset own pair", "reset own pair"},
	{"pair own", "pair own"},
	{"own pair", "own pair"},
	{"own", "own"},
	{"pair", "pair"},
	{"path own", "path own"},
	{"own path", "own path"},
	{"path own reset", "path own reset"},
	{"own store", "own store"},
	{"reset own store", "reset own store"},
	{"user own reset pair", "user own reset pair"},
	{"other own reset pair", "other own reset pair"},
	{"other own", "other own"},
	{"own reset pair other", "own reset pair other"},
	{"nothing", ""},
}

func shapeText(t *testing.T, block, helper string) string {
	t.Helper()
	q := func(v string) string { return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + "\"\n" }
	parts := map[string]string{
		"own":   "[credential \"https://github.com\"]\n\thelper = " + q(helper),
		"user":  "[credential \"https://github.com\"]\n\tusername = x-access-token\n",
		"pair":  "[credential \"https://github.com:443\"]\n\thelper =\n\thelper = " + q(helper),
		"reset": "[credential]\n\thelper =\n",
		"path":  "[credential]\n\tuseHttpPath = true\n",
		"store": "[credential]\n\thelper = store --file /nowhere\n",
		"other": "[credential \"https://ghe.example.org\"]\n\thelper = " + q(otherHostHelper),
	}
	text := "[user]\n\tname = x\n\temail = x@example.org\n"
	for _, p := range strings.Fields(block) {
		if parts[p] == "" {
			t.Fatalf("no part %q", p)
		}
		text += parts[p]
	}
	return text
}

// roleHome is a provisioned worker home, its config.worktree and its helper.
func roleHome(t *testing.T) (home, cfg, helper string) {
	t.Helper()
	work := newRepo(t)
	withEnv(t, work)
	giveOriginHost(t, work)
	home = mustProvision(t, []string{"role-init", "--role", "worker", "--session", "s1", "--no-fetch"})
	cfg = filepath.Join(mustGit(t, home, "rev-parse", "--absolute-git-dir"), "config.worktree")
	return home, cfg, mustGit(t, home, "config", "--worktree", "--get", ownKey)
}

// Whatever order a home holds its credential keys in, wiring it again leaves the role logged
// in, and so is a checkout cut from it. A helper for another host answers as it did before.
func TestWiringLogsInWhateverTheOrder(t *testing.T) {
	requireGitListReset(t)
	home, cfg, helper := roleHome(t)
	otherLogin := func(dir string) bool {
		return strings.Contains(credentialFill(t, dir, "https", "ghe.example.org"), "password=OTHER-HOST")
	}
	for i, c := range homeShapes {
		t.Run(c.name, func(t *testing.T) {
			text := shapeText(t, c.block, helper)
			writeFile(t, cfg, text)
			other := otherLogin(home)
			getwd = func() (string, error) { return home, nil }
			cut := mustProvision(t, []string{"add", "cut-" + strconv.Itoa(i), "--detach", "--role", "reviewer"})
			if !roleLogin(t, cut) {
				t.Fatalf("a checkout cut from the home has no login:\n%v", scoped(t, cut))
			}
			if got := credentialKeys(scoped(t, cut)); !slices.Equal(got, []string{"credential.helper", ownKey}) {
				t.Fatalf("the checkout kept %v", got)
			}
			if again, err := os.ReadFile(cfg); err != nil || string(again) != text {
				t.Fatalf("cutting a checkout changed the home (%v):\n%s", err, again)
			}
			mustProvision(t, []string{"role-init", "--role", "worker", "--session", "s1", "--no-fetch"})
			if !roleLogin(t, home) {
				t.Fatalf("the rewired home has no login:\n%v", scoped(t, home))
			}
			keys := credentialKeys(scoped(t, home))
			if slices.Contains(keys, portKey) {
				t.Fatalf("the rewired home kept %v", keys)
			}
			if strings.Contains(c.block, "other") != slices.Contains(keys, otherHostKey) || otherLogin(home) != other {
				t.Fatalf("the other host's login was %v, now %v: %v", other, otherLogin(home), keys)
			}
			// A second wiring changes nothing.
			before, err := readCredentialSettings(home, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := wireRoleTransport(home, "worker", "example-org/tracker"); err != nil {
				t.Fatal(err)
			}
			if after, err := readCredentialSettings(home, cfg); err != nil || !slices.Equal(after, before) {
				t.Fatalf("a second wiring changed the settings (%v):\n%v\n%v", err, before, after)
			}
		})
	}
}

// Each git call of a wiring fails once, for every order of keys. The wiring reports it, and
// the home keeps the login it had.
func TestWiringThatFailsKeepsTheLogin(t *testing.T) {
	requireGitListReset(t)
	home, cfg, helper := roleHome(t)
	real, mint := execCommand, roleCredential
	defer func() { execCommand, roleCredential = real, mint }()
	for _, c := range homeShapes {
		text := shapeText(t, c.block, helper)
		writeFile(t, cfg, text)
		had := roleLogin(t, home)
		check := func(step string, err error) {
			t.Helper()
			if err == nil {
				t.Fatalf("%s/%s: the wiring hid the failure", c.name, step)
			}
			if had && !roleLogin(t, home) {
				t.Fatalf("%s/%s: the login is gone (%v):\n%v", c.name, step, err, scoped(t, home))
			}
			if _, err := os.Lstat(cfg + ".lock"); !os.IsNotExist(err) {
				t.Fatalf("%s/%s: a lock file was left (%v)", c.name, step, err)
			}
		}
		roleCredential = func(string, deskkit.ForgeRepo, string) (deskkit.RoleCredential, error) {
			return deskkit.RoleCredential{}, deskkit.Unverifiable("no mint", nil)
		}
		_, err := wireRoleTransport(home, "worker", "example-org/tracker")
		check("mint", err)
		roleCredential = mint
		for n := 1; ; n++ {
			writeFile(t, cfg, text)
			calls := 0
			execCommand = func(name string, args ...string) *exec.Cmd {
				if calls++; calls == n {
					return exec.Command("git", "-C", cfg, "status") // exit 128; git config's 1 means "not set"
				}
				return real(name, args...)
			}
			_, err := wireRoleTransport(home, "worker", "example-org/tracker")
			execCommand = real
			if calls < n {
				if err != nil || !roleLogin(t, home) || n < 10 {
					t.Fatalf("%s: after %d calls: %v", c.name, calls, err)
				}
				break
			}
			check("call "+strconv.Itoa(n), err)
		}
	}
}

// A home that fetches over a local path and pushes over https is given no role helper, so
// wiring it takes none away.
func TestWiringALocalFetchKeepsThePushLogin(t *testing.T) {
	requireGitListReset(t)
	home, cfg, helper := roleHome(t)
	for _, c := range homeShapes {
		writeFile(t, cfg, shapeText(t, c.block, helper))
		mustGit(t, home, "config", "--worktree", "--add", "remote.origin.url", "")
		mustGit(t, home, "config", "--worktree", "--add", "remote.origin.url", filepath.Join(t.TempDir(), "example-org", "tracker.git"))
		mustGit(t, home, "config", "--worktree", "remote.origin.pushurl", wantAppURL)
		had := roleLogin(t, home)
		if _, err := wireRoleTransport(home, "worker", "example-org/tracker"); err != nil {
			t.Fatal(err)
		}
		if got := roleLogin(t, home); got != had {
			t.Fatalf("%s: login was %v, now %v:\n%v", c.name, had, got, scoped(t, home))
		}
	}
}

// A reused home keeps every setting its owner made for something other than the role's host as
// a whole, value for value, and the rest of the file is not touched.
func TestRewiringKeepsTheOwnersSettings(t *testing.T) {
	requireGitListReset(t)
	home, cfg, helper := roleHome(t)
	keep := "[credential \"https://ghe.example.org\"]\n\thelper = \"!f(){ echo \\\"a\\\\b\\tc\\\"; }; f\"\n\tusername = me\n" +
		"[credential \"https://github.com/other-org\"]\n\thelper = cache\n" +
		"[credential \"https://me@github.com\"]\n\thelper = cache\n" +
		"[credential \"http://github.com\"]\n\thelper = cache\n" +
		"[credential \"https://a\\\"b\\\\c=d.*[x]\"]\n\tuseHttpPath\n"
	writeFile(t, cfg, "# a note\n"+shapeText(t, "own reset pair", helper)+keep+"[core]\n\tabbrev = 9")
	list := func(pattern string) string {
		return mustGit(t, home, "config", "--worktree", "-z", "--get-regexp", pattern)
	}
	kept := `^credential\.(https://ghe|https://github\.com/|https://me@|http://|https://a)`
	want := list(kept)
	if n := strings.Count(want, "\x00"); n != 6 {
		t.Fatalf("fixture: %d settings in %q", n, want)
	}
	if _, err := wireRoleTransport(home, "worker", "example-org/tracker"); err != nil {
		t.Fatal(err)
	}
	if got := list(kept); got != want {
		t.Fatalf("settings became\n%q, want\n%q", got, want)
	}
	if got := mustGit(t, home, "config", "--worktree", "--get", "core.abbrev"); got != "9" {
		t.Fatalf("core.abbrev = %q", got)
	}
	if text, err := os.ReadFile(cfg); err != nil || !strings.HasPrefix(string(text), "# a note\n[user]") {
		t.Fatalf("the rest of the file changed (%v):\n%s", err, text)
	}
	if !roleLogin(t, home) {
		t.Fatal("no login")
	}
}

func TestNamesHost(t *testing.T) {
	for key, want := range map[string]bool{
		"credential.https://github.com.helper":                 true,
		"credential.https://github.com:443.helper":             true,
		"credential.https://github.com:443/.helper":            true,
		"credential.HTTPS://GitHub.com.username":               true,
		"credential.github.com.helper":                         true,
		"credential.github.com:443.helper":                     true,
		"credential.helper":                                    false,
		"credential.usehttppath":                               false,
		"credential.https://github.com:8443.helper":            false,
		"credential.http://github.com.helper":                  false,
		"credential.http://github.com:443.helper":              false,
		"credential.https://github.com.evil.org.helper":        false,
		"credential.https://notgithub.com.helper":              false,
		"credential.https://github.com/org.helper":             false,
		"credential.https://u@github.com.helper":               false,
		"credential.https://*.com.helper":                      false,
		"credential.https://ghe.example.org.helper":            false,
		"credential.https://ghe.example.org/github.com.helper": false,
	} {
		if got := namesHost(key, "github.com"); got != want {
			t.Errorf("namesHost(%q) = %v, want %v", key, got, want)
		}
	}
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
	if why := reviewConfigHold(work, home, admin); why != "" {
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
			why := reviewConfigHold(work, home, admin)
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
	if why := reviewConfigHold(work, home, admin); !strings.Contains(why, strconv.Quote(portKey)) {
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
