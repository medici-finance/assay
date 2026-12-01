package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The bracket steps resolve their inputs against --root, never the working
// directory (#4396). The fixture roster maps a bot runner to a configured
// human; the stream README's repo line decides which form of that human the
// receipt's on-behalf-of names, so a brief resolved against the wrong
// directory changes the attribution as well as the brief binding.

const bracketRootOnBehalf = "on-behalf-of human:ada"

// bracketRootFixture is a container fixture whose home carries a stream
// README for the brief and whose git identity is a bot, so the receipt
// records a non-empty on-behalf-of.
func bracketRootFixture(t *testing.T) containerFixture {
	t.Helper()
	fx := newContainerFixture(t)
	t.Setenv("DESK_LOOP", "")
	runGit(t, fx.home, "config", "user.name", "assay-worker-app[bot]")
	runGit(t, fx.home, "config", "user.email", "assay-worker-app[bot]@example.invalid")
	putFile(t, filepath.Join(filepath.Dir(fx.brief), "README.md"), "---\nrepo: example-org/tracker\n---\n# Stream\n")
	runGit(t, fx.home, "add", ".")
	runGit(t, fx.home, "commit", "-m", "stream readme")
	putFile(t, fx.check, validCheck)
	return fx
}

func relativeBracketArgs(step string, fx containerFixture, extra ...string) []string {
	return append([]string{step, "--root", fx.home, "--brief", "docs/brief.md"}, extra...)
}

// regression: #4396
// TestBracketStepsIgnoreWorkingDir: an open and a close given the same
// --root and the same home-relative --brief behave identically from inside
// the home and from outside it, in either order, and the receipt carries the
// same on-behalf-of and brief binding either way.
func TestBracketStepsIgnoreWorkingDir(t *testing.T) {
	var receipts []string
	for _, c := range []struct{ name, open, close string }{
		{"open outside, close inside", "outside", "inside"},
		{"open inside, close outside", "inside", "outside"},
		{"both outside", "outside", "outside"},
		{"both inside", "inside", "inside"},
	} {
		t.Run(c.name, func(t *testing.T) {
			fx := bracketRootFixture(t)
			tick := pinBracketClock(t)
			dirs := map[string]string{"inside": fx.home, "outside": t.TempDir()}

			t.Chdir(dirs[c.open])
			if res, stderr := captureVerifyrun(t, relativeBracketArgs("--open-bracket", fx, "--out", fx.receipt)); res.code != verifyrunExitPass {
				t.Fatalf("open from %s: exit %d stderr %q", c.open, res.code, stderr)
			}
			receipt := getFile(t, fx.receipt)
			if !strings.Contains(receipt, `"on_behalf_of":"`+bracketRootOnBehalf+`"`) {
				t.Fatalf("the receipt does not name %q (a brief read from the wrong directory renders the neutral form):\n%s", bracketRootOnBehalf, receipt)
			}
			receipts = append(receipts, receipt)
			tick()
			t.Chdir(t.TempDir())
			if res, stderr := captureVerifyrun(t, fx.runArgs()); res.code != verifyrunExitPass {
				t.Fatalf("container run: exit %d stderr %q", res.code, stderr)
			}
			t.Chdir(dirs[c.close])
			res, stderr := captureVerifyrun(t, relativeBracketArgs("--close-bracket", fx, "--admission-receipt", fx.receipt, "--witness", fx.witness))
			if res.code != verifyrunExitPass {
				t.Fatalf("close from %s: exit %d stderr %q", c.close, res.code, stderr)
			}
			if !strings.Contains(getFile(t, fx.witness), admissionBracketPrefix) {
				t.Fatal("a successful close appended no Admission-Bracket line")
			}
		})
	}
	// Receipts from the four runs differ only in the fixture's own temp
	// paths; the attribution and the brief binding are the same.
	for _, r := range receipts {
		if !strings.Contains(r, `"Brief":"docs/brief.md"`) || !strings.Contains(r, `"on_behalf_of":"`+bracketRootOnBehalf+`"`) {
			t.Fatalf("receipt lacks the shared brief binding or on-behalf-of:\n%s", r)
		}
	}
}

// TestCloseRefusalNamesBriefDifference: a close whose brief is not the one the
// receipt admits names the home-relative brief the receipt binds and the path
// this run's brief resolved to, so the two are never printed as one string.
// regression: #4396
func TestCloseRefusalNamesBriefDifference(t *testing.T) {
	fx := bracketRootFixture(t)
	tick := pinBracketClock(t)
	if res, stderr := captureVerifyrun(t, fx.openArgs()); res.code != verifyrunExitPass {
		t.Fatalf("open: exit %d stderr %q", res.code, stderr)
	}
	tick()
	if res, stderr := captureVerifyrun(t, fx.runArgs()); res.code != verifyrunExitPass {
		t.Fatalf("container run: exit %d stderr %q", res.code, stderr)
	}
	other := filepath.Join(filepath.Dir(fx.brief), "other.md")
	raw, err := os.ReadFile(fx.brief)
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, other, string(raw))
	runGit(t, fx.home, "add", ".")
	runGit(t, fx.home, "commit", "-m", "other brief")
	args := []string{"--close-bracket", "--root", fx.home, "--brief", "docs/other.md", "--admission-receipt", fx.receipt, "--witness", fx.witness}
	res, stderr := captureVerifyrun(t, args)
	if res.code == verifyrunExitPass {
		t.Fatal("a close for another brief was admitted")
	}
	for _, want := range []string{"admits brief docs/brief.md (home-relative)", "home-relative docs/other.md"} {
		if !strings.Contains(stderr, want) {
			t.Fatalf("refusal does not name the difference %q: %q", want, stderr)
		}
	}
}
