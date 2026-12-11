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

// bracketRunArgs is the container run of the bracket with the given --root and
// --brief spelling.
func bracketRunArgs(fx containerFixture, root, brief string) []string {
	return []string{"--sandbox=" + sandboxContainerNetns, "--root", root, "--brief", brief,
		"--admission-receipt", fx.receipt, "--container-image-digest", fixtureImage, "--witness", fx.witness}
}

// runRelativeBracket opens, runs and closes one bracket with the same --root
// and --brief spelling, and fails on the first step that does not pass.
func runRelativeBracket(t *testing.T, fx containerFixture, root, brief string, tick func()) {
	t.Helper()
	for _, args := range [][]string{
		{"--open-bracket", "--root", root, "--brief", brief, "--out", fx.receipt},
		bracketRunArgs(fx, root, brief),
		{"--close-bracket", "--root", root, "--brief", brief, "--admission-receipt", fx.receipt, "--witness", fx.witness},
	} {
		if res, stderr := captureVerifyrun(t, args); res.code != verifyrunExitPass {
			t.Fatalf("%s: exit %d stderr %q", args[0], res.code, stderr)
		}
		tick()
	}
}

// chdirOutside moves the working directory to an empty directory one level
// below a fresh temporary one, so no relative brief path resolves from it.
func chdirOutside(t *testing.T) {
	t.Helper()
	cwd := filepath.Join(t.TempDir(), "cwd")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(cwd)
}

// regression: #4396
// TestBracketRunUsesRoot: the container run, like the open and close steps,
// resolves a relative --brief against --root, so a whole bracket given one
// passes from a directory outside the home.
func TestBracketRunUsesRoot(t *testing.T) {
	t.Run("same repository", func(t *testing.T) {
		fx := bracketRootFixture(t)
		tick := pinBracketClock(t)
		chdirOutside(t)
		runRelativeBracket(t, fx, fx.home, "docs/brief.md", tick)
		if _, err := os.Stat(fx.marker); err != nil {
			t.Fatal("the row did not run")
		}
	})
	t.Run("cross repository", func(t *testing.T) {
		fx, tracking := newCrossRepoFixture(t)
		tick := pinBracketClock(t)
		putFile(t, fx.check, crossCheck(t, crossBinding(t, fx), tracking, fx.home))
		rel, err := filepath.Rel(resolveExisting(fx.home), resolveExisting(fx.brief))
		if err != nil {
			t.Fatal(err)
		}
		chdirOutside(t)
		runRelativeBracket(t, fx, fx.home, rel, tick)
		if _, err := os.Stat(fx.marker); err != nil {
			t.Fatal("the row did not run")
		}
	})
}

// regression: #4396
// TestBracketRelativeRoot: a relative --root is applied to the brief once, so
// a bracket given one opens, runs and closes.
func TestBracketRelativeRoot(t *testing.T) {
	fx := bracketRootFixture(t)
	tick := pinBracketClock(t)
	t.Chdir(filepath.Dir(fx.home))
	runRelativeBracket(t, fx, filepath.Base(fx.home), "docs/brief.md", tick)
	if _, err := os.Stat(fx.marker); err != nil {
		t.Fatal("the row did not run")
	}
}

// regression: #4396
// TestHostRunUsesRoot: a host run, like the bracket's steps, resolves a
// relative --brief against --root, so it runs the rows from a directory
// outside the home, with or without a verifier admission.
func TestHostRunUsesRoot(t *testing.T) {
	for _, c := range []struct {
		name, loop   string
		relativeRoot bool
	}{
		{"no admission", "", false},
		{"verifier admission", "verify-desk", false},
		{"relative root", "verify-desk", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			fx := bracketRootFixture(t)
			t.Setenv("DESK_LOOP", c.loop)
			root := fx.home
			if c.relativeRoot {
				t.Chdir(filepath.Dir(fx.home))
				root = filepath.Base(fx.home)
			} else {
				chdirOutside(t)
			}
			res, stderr := captureVerifyrun(t, []string{"--root", root, "--brief", "docs/brief.md", "--dry-run"})
			if res.code != verifyrunExitPass {
				t.Fatalf("exit %d stderr %q", res.code, stderr)
			}
			if _, err := os.Stat(fx.marker); err != nil {
				t.Fatal("the row did not run")
			}
		})
	}
}

// regression: #4396
// TestCheckUsesRoot: --check given a relative --brief audits, from outside the
// home, the witness a run recorded in the brief under --root.
func TestCheckUsesRoot(t *testing.T) {
	fx := bracketRootFixture(t)
	chdirOutside(t)
	for _, args := range [][]string{
		{"--root", fx.home, "--brief", fx.brief},
		{"--root", fx.home, "--brief", fx.brief, "--check"},
		{"--root", fx.home, "--brief", "docs/brief.md", "--check"},
	} {
		if res, stderr := captureVerifyrun(t, args); res.code != verifyrunExitPass {
			t.Fatalf("%v: exit %d stderr %q", args, res.code, stderr)
		}
	}
}

// regression: #4396
// TestAdmittedRunNoRoot: with no --root, a verifier-admitted run reads the
// brief its admission was asked about, under the repository toplevel.
func TestAdmittedRunNoRoot(t *testing.T) {
	fx := bracketRootFixture(t)
	t.Setenv("DESK_LOOP", "verify-desk")
	sub := filepath.Join(fx.home, "tools")
	if err := os.MkdirAll(filepath.Join(sub, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sub)
	res, stderr := captureVerifyrun(t, []string{"--brief", "docs/brief.md", "--dry-run"})
	if res.code != verifyrunExitPass {
		t.Fatalf("exit %d stderr %q", res.code, stderr)
	}
	if _, err := os.Stat(fx.marker); err != nil {
		t.Fatal("the row did not run")
	}
}

// regression: #4396
// TestAdmittedRunLinkRoot: with --root spelled through a symlink, a
// verifier-admitted run reads a relative --brief from the resolved root, as
// admission does.
func TestAdmittedRunLinkRoot(t *testing.T) {
	fx := bracketRootFixture(t)
	t.Setenv("DESK_LOOP", "verify-desk")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(fx.home, link); err != nil {
		t.Fatal(err)
	}
	brief := filepath.Join("..", filepath.Base(resolveExisting(fx.home)), "docs", "brief.md")
	chdirOutside(t)
	res, stderr := captureVerifyrun(t, []string{"--root", link, "--brief", brief, "--dry-run"})
	if res.code != verifyrunExitPass {
		t.Fatalf("exit %d stderr %q", res.code, stderr)
	}
	if _, err := os.Stat(fx.marker); err != nil {
		t.Fatal("the row did not run")
	}
}

// regression: #4396
// TestAdmittedRunOneBrief: a verifier-admitted run refuses a --root or --brief
// spelling that does not open the file admission checked.
func TestAdmittedRunOneBrief(t *testing.T) {
	for _, name := range []string{"brief spelling", "root spelling"} {
		t.Run(name, func(t *testing.T) {
			fx := bracketRootFixture(t)
			t.Setenv("DESK_LOOP", "verify-desk")
			root, brief := fx.home, "docs/brief.md"
			target, link := t.TempDir(), filepath.Join(fx.home, "docs", "hop")
			if name == "brief spelling" {
				brief = "docs/hop/../brief.md"
			} else {
				target, link = filepath.Join(fx.home, "docs"), filepath.Join(t.TempDir(), "hop")
				root = link + "/.."
			}
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			chdirOutside(t)
			res, stderr := captureVerifyrun(t, []string{"--root", root, "--brief", brief, "--dry-run"})
			if res.code != verifyrunExitCouldNot || !strings.Contains(stderr, "does not open the brief admission checked") {
				t.Fatalf("exit %d stderr %q", res.code, stderr)
			}
			if _, err := os.Stat(fx.marker); err == nil {
				t.Fatal("a row ran")
			}
		})
	}
}

// TestHostRunKeepsAdmitted: a cross-repository host run whose --root is the
// deliverable home still reads the tracking brief its admission names, given
// relative to the tracking checkout.
func TestHostRunKeepsAdmitted(t *testing.T) {
	fx, tracking := newCrossRepoFixture(t)
	t.Setenv("DESK_LOOP", "verify-desk")
	runGit(t, fx.home, "rm", "-q", "docs/brief.md")
	runGit(t, fx.home, "commit", "-m", "the brief lives in the tracking checkout")
	putFile(t, fx.check, crossCheck(t, crossBinding(t, fx), tracking, fx.home))
	chdirOutside(t)
	res, stderr := captureVerifyrun(t, []string{"--root", fx.home, "--brief", "docs/brief.md", "--dry-run"})
	if res.code != verifyrunExitPass {
		t.Fatalf("exit %d stderr %q", res.code, stderr)
	}
	if _, err := os.Stat(fx.marker); err != nil {
		t.Fatal("the row did not run")
	}
	if log := getFile(t, fx.log); !strings.Contains(log, "--brief docs/brief.md") {
		t.Fatalf("admission was not asked about the brief as named: %q", log)
	}
}
