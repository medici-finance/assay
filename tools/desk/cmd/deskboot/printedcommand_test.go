package main

// The commands deskboot PRINTS for an operator to paste. deskboot runs none of them, so the
// only proof that one is right is to paste it: each test below boots from a root whose name
// holds a space and shell metacharacters, hands the printed command to /bin/sh with recording
// stand-ins for the programs it names, and asserts the root arrived as ONE argument.

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// hostileDir is a directory name that splits, chains and expands when it is pasted bare.
const hostileDir = "my repo; $HOME 'q'"

func hostileRoot(t *testing.T, parent string) string {
	t.Helper()
	p := filepath.Join(parent, hostileDir)
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// pasted runs one printed command in /bin/sh and returns the arguments the stand-in for
// deskwt, git or upgrade-assay received. PATH holds only the stand-ins, so a command that
// splits at a metacharacter cannot reach a real program.
func pasted(t *testing.T, command string) []string {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "args")
	// `echo .` keeps the `cd "$(deskwt role-init …)"` form runnable.
	shim := "#!/bin/sh\nprintf '%s\\n' \"$@\" >> \"$ARGLOG\"\necho .\n"
	for _, name := range []string{"deskwt", "git", "upgrade-assay"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(shim), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("/bin/sh", "-c", command)
	cmd.Dir = t.TempDir()
	cmd.Env = []string{"PATH=" + bin, "ARGLOG=" + log}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("pasting %q failed: %v\n%s", command, err, out)
	}
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Errorf("pasting %q ran none of the programs it names: %v", command, err)
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
}

// assertPastable checks EVERY backticked span in out that mentions the hostile root, not only
// the expected ones, so a command added to one of these messages is checked too. wantPrefixes
// names the commands that must be among them.
func assertPastable(t *testing.T, out, root string, wantPrefixes ...string) {
	t.Helper()
	var spans []string
	for i, part := range strings.Split(out, "`") {
		if i%2 == 1 && strings.Contains(part, "my repo") {
			spans = append(spans, part)
		}
	}
	for _, want := range wantPrefixes {
		if !slices.ContainsFunc(spans, func(s string) bool { return strings.HasPrefix(s, want) }) {
			t.Errorf("no printed command starting %q carries the root:\n%s", want, out)
		}
	}
	for _, s := range spans {
		if got := pasted(t, s); !slices.Contains(got, root) {
			t.Errorf("pasted command %q passed %q, want the root %q as one argument", s, got, root)
		}
	}
}

func bootFromHostileRoot(t *testing.T, replies ...reply) (out, root string) {
	t.Helper()
	s := &stub{}
	home, base := s.install(t)
	root = hostileRoot(t, base)
	// The first match wins, so the scenario's replies go ahead of the happy ones.
	s.replies = append(replies, happyStub(t, writeToken(t, home))...)
	out = captureStderr(t, func() int { return run([]string{"the-desk", "--root", root}) })
	return out, root
}

// regression: #9655
func TestPruneRemedyQuotesTheRoot(t *testing.T) {
	out, root := bootFromHostileRoot(t, reply{match: "deskwt prune", fail: true})
	assertPastable(t, out, root, "deskwt prune --repo ")
}

// regression: #9655
func TestSharedCheckoutFixQuotesTheRoot(t *testing.T) {
	out, root := bootFromHostileRoot(t,
		reply{match: "rev-parse --absolute-git-dir", stdout: "/repo/.git"})
	assertPastable(t, out, root, "deskwt role-init ", `cd "$(deskwt role-init `)
}

// regression: #9655
func TestBehindMainHealQuotesTheRoot(t *testing.T) {
	out, root := bootFromHostileRoot(t,
		reply{match: "merge-base --is-ancestor FETCH_HEAD HEAD", fail: true})
	assertPastable(t, out, root, "git -C ")
}

// regression: #9655
func TestPinDriftRestoreQuotesTheRoot(t *testing.T) {
	out, root := bootFromHostileRoot(t, reply{match: "show FETCH_HEAD:.assay-versions",
		stdout: "desk-tools v1.0.9 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"})
	assertPastable(t, out, root, "git -C ")
}

// The re-pin remedy is parenthesised, not backticked, so it is cut out by its own bounds.
//
// regression: #9655
func TestAheadOfPinRemedyQuotesTheRoot(t *testing.T) {
	f := newPinFixture(t, pinNow)
	f.pinnedShim(t, "deskboard")
	old := deskkit.ReleaseTag
	deskkit.ReleaseTag = "v1.0.43"
	t.Cleanup(func() { deskkit.ReleaseTag = old })
	root := hostileRoot(t, f.root)
	writePins(t, root, "desk-tools "+pinNow+" 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\n")

	out := captureStderr(t, func() int {
		if _, _, err := binaryPinCheck(bootOpts{role: "worker-desk", root: root}); err != nil {
			t.Errorf("binaryPinCheck: %v", err)
		}
		return 0
	})
	_, rest, found := strings.Cut(out, "(upgrade-assay ")
	command, _, closed := strings.Cut(rest, "), never reinstall")
	if !found || !closed {
		t.Fatalf("no re-pin command in:\n%s", out)
	}
	if got := pasted(t, "upgrade-assay "+command); !slices.Contains(got, root) {
		t.Errorf("pasted re-pin command passed %q, want the root %q as one argument", got, root)
	}
}
