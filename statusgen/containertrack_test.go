package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// A version-2 (cross-repository) container run mounts two trees: the
// deliverable home the rows run in and the tracking checkout that holds the
// brief. The open step binds both on the host: the home clean at the
// binding's source and the tracking checkout clean at its tracking source,
// and it records each tree's digest in the receipt. The container admits the
// run only when both mounts are read-only and each digests to the tree the
// host bound, and the close step re-binds both on the host.

// trackFixture is a cross-repository fixture with its check written for the
// host steps.
func trackFixture(t *testing.T) (containerFixture, string) {
	t.Helper()
	fx, tracking := newCrossRepoFixture(t)
	t.Setenv("DESK_LOOP", "")
	putFile(t, fx.check, crossCheck(t, crossBinding(t, fx), tracking, fx.home))
	return fx, tracking
}

// stubReadOnlyExcept answers read-only for every path but the directory dir.
func stubReadOnlyExcept(t *testing.T, dir string) {
	t.Helper()
	orig := mountReadOnly
	mountReadOnly = func(p string) (bool, error) { return !sameDirectory(p, dir), nil }
	t.Cleanup(func() { mountReadOnly = orig })
}

// stubGitMasked answers that the tracking tree's git directory is masked, as
// the container's mount masks it; the fixture's host checkout keeps its own.
func stubGitMasked(t *testing.T) {
	t.Helper()
	orig := trackingGitMasked
	trackingGitMasked = func(string) (bool, error) { return true, nil }
	t.Cleanup(func() { trackingGitMasked = orig })
}

// regression: #4619
// TestTrackOpenBindsTrees: the open step of a version-2 run records the
// tracking checkout's tree digest in the receipt, and prints the read-only
// mount for it, only when the tracking checkout is clean at the bound
// tracking source and the home is clean at the bound source. A dirty or
// moved tracking checkout, and a dirty or moved home, each write no receipt.
func TestTrackOpenBindsTrees(t *testing.T) {
	t.Run("control", func(t *testing.T) {
		fx, tracking := trackFixture(t)
		res, out := captureVerifyrunOut(t, fx.openArgs())
		if res.code != verifyrunExitPass {
			t.Fatalf("open: exit %d out %q", res.code, out)
		}
		var r bracketReceipt
		if err := json.Unmarshal([]byte(getFile(t, fx.receipt)), &r); err != nil {
			t.Fatal(err)
		}
		want, err := homeTreeDigest(tracking)
		if err != nil {
			t.Fatal(err)
		}
		if r.TrackingTree != want {
			t.Fatalf("the receipt's tracking tree is %q, want the tracking checkout's %q", r.TrackingTree, want)
		}
		if !strings.Contains(out, "type=bind,source="+tracking+",target="+tracking+",readonly") {
			t.Fatalf("the open step printed no read-only mount for the tracking tree:\n%s", out)
		}
	})
	cases := []struct {
		name  string
		after func(t *testing.T, fx containerFixture, tracking string)
		why   string
	}{
		{"dirty tracking checkout", func(t *testing.T, _ containerFixture, tracking string) {
			putFile(t, filepath.Join(tracking, "stray.txt"), "untracked\n")
		}, "clean tracking checkout"},
		{"moved tracking checkout", func(t *testing.T, _ containerFixture, tracking string) {
			putFile(t, filepath.Join(tracking, "later.txt"), "later\n")
			runGit(t, tracking, "add", ".")
			runGit(t, tracking, "commit", "-q", "-m", "later")
		}, "not the bound tracking source"},
		{"dirty home", func(t *testing.T, fx containerFixture, _ string) {
			putFile(t, filepath.Join(fx.home, "stray.txt"), "untracked\n")
		}, "clean deliverable home"},
		{"moved home", func(t *testing.T, fx containerFixture, _ string) {
			putFile(t, filepath.Join(fx.home, "later.txt"), "later\n")
			runGit(t, fx.home, "add", ".")
			runGit(t, fx.home, "commit", "-q", "-m", "later")
		}, "not the bound source"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fx, tracking := trackFixture(t)
			c.after(t, fx, tracking)
			res, stderr := captureVerifyrun(t, fx.openArgs())
			if res.code == verifyrunExitPass || !strings.Contains(stderr, c.why) {
				t.Fatalf("exit %d stderr %q, want a refusal naming %q", res.code, stderr, c.why)
			}
			if _, err := os.Stat(fx.receipt); err == nil {
				t.Fatal("a refused open wrote a receipt")
			}
		})
	}
}

// regression: #4619
// TestTrackMountRefused: the container admits a version-2 receipt only when
// the tracking tree the brief sits in digests to the receipt's tracking tree
// and both it and the home are mounted read-only. A receipt with no tracking
// tree, a tracking tree that changed, a brief mounted without its tree, a
// writable tracking or home mount, and a changed home are each refused before
// any row runs; a row that writes into the tracking tree leaves no witness.
// The control runs the row.
func TestTrackMountRefused(t *testing.T) {
	cases := []struct {
		name string
		// edit runs after the receipt is written and returns the brief the
		// container is given.
		edit func(t *testing.T, fx containerFixture, tracking string) string
		why  string
	}{
		{"receipt without tracking tree", func(t *testing.T, fx containerFixture, tracking string) string {
			bare := fx
			bare.tracking = ""
			bare.writeBracketReceipt(t, crossCheck(t, crossBinding(t, fx), tracking, fx.home))
			return fx.brief
		}, "records no tracking tree"},
		{"tracking tree changed", func(t *testing.T, fx containerFixture, tracking string) string {
			putFile(t, filepath.Join(tracking, "stray.txt"), "after the open step\n")
			return fx.brief
		}, "not the tracking tree"},
		{"brief mounted without its tree", func(t *testing.T, fx containerFixture, _ string) string {
			alone := filepath.Join(t.TempDir(), "docs", "brief.md")
			if err := os.MkdirAll(filepath.Dir(alone), 0o755); err != nil {
				t.Fatal(err)
			}
			putFile(t, alone, getFile(t, fx.brief))
			return alone
		}, "not the tracking tree"},
		{"tracking mount writable", func(t *testing.T, fx containerFixture, tracking string) string {
			stubReadOnlyExcept(t, tracking)
			return fx.brief
		}, "not mounted read-only"},
		{"home mount writable", func(t *testing.T, fx containerFixture, _ string) string {
			stubReadOnlyExcept(t, fx.home)
			return fx.brief
		}, "not mounted read-only"},
		{"home tree changed", func(t *testing.T, fx containerFixture, _ string) string {
			putFile(t, filepath.Join(fx.home, "stray.txt"), "after the open step\n")
			return fx.brief
		}, "The container is not running the admitted home"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fx, tracking := trackFixture(t)
			fx.writeBracketReceipt(t, crossCheck(t, crossBinding(t, fx), tracking, fx.home))
			brief := c.edit(t, fx, tracking)
			before := getFile(t, fx.brief)
			args := []string{"--sandbox=" + sandboxContainerNetns, "--root", fx.home, "--brief", brief,
				"--admission-receipt", fx.receipt, "--container-image-digest", fixtureImage, "--witness", fx.witness}
			res, stderr := captureVerifyrun(t, args)
			if res.code == verifyrunExitPass || !strings.Contains(stderr, c.why) {
				t.Fatalf("exit %d stderr %q, want a refusal naming %q", res.code, stderr, c.why)
			}
			fx.assertNothingRan(t, before)
		})
	}

	t.Run("row writes tracking tree", func(t *testing.T) {
		fx, tracking := trackFixture(t)
		scribble := filepath.Join(tracking, "scribble")
		putFile(t, fx.brief, strings.Replace(getFile(t, fx.brief), "touch "+fx.marker, "touch "+fx.marker+" "+scribble, 1))
		runGit(t, tracking, "commit", "-q", "-am", "row writes")
		fx.writeBracketReceipt(t, crossCheck(t, crossBinding(t, fx), tracking, fx.home))
		res, stderr := captureVerifyrun(t, fx.runArgs())
		if res.code == verifyrunExitPass || !strings.Contains(stderr, "changed the mounted tracking tree") {
			t.Fatalf("exit %d stderr %q, want the run refused for the changed tracking tree", res.code, stderr)
		}
		if _, err := os.Stat(fx.witness); err == nil {
			t.Fatal("a run that changed the tracking tree wrote a witness")
		}
	})

	t.Run("control", func(t *testing.T) {
		fx, tracking := trackFixture(t)
		fx.writeBracketReceipt(t, crossCheck(t, crossBinding(t, fx), tracking, fx.home))
		if res, stderr := captureVerifyrun(t, fx.runArgs()); res.code != verifyrunExitPass {
			t.Fatalf("control: exit %d stderr %q", res.code, stderr)
		}
		if _, err := os.Stat(fx.marker); err != nil {
			t.Fatal("control: the row did not run with both trees bound")
		}
	})
}

// regression: #4619
// TestTrackV1Unchanged: a version-1 receipt runs as before, on a home that is
// not mounted read-only, and a version-1 receipt that carries a tracking tree
// is refused before any row runs.
func TestTrackV1Unchanged(t *testing.T) {
	fx := newContainerFixture(t)
	t.Setenv("DESK_LOOP", "")
	stubMountRO(t, false)
	fx.writeBracketReceipt(t, validCheck)
	clean := getFile(t, fx.receipt)
	before := getFile(t, fx.brief)
	putFile(t, fx.receipt, strings.Replace(clean, `"tree":`, `"tracking_tree":"sha256:`+strings.Repeat("0", 64)+`","tree":`, 1))
	res, stderr := captureVerifyrun(t, fx.runArgs())
	if res.code == verifyrunExitPass || !strings.Contains(stderr, "version-1 receipt carries no tracking tree") {
		t.Fatalf("exit %d stderr %q, want the tracking tree refused on a version-1 receipt", res.code, stderr)
	}
	fx.assertNothingRan(t, before)

	putFile(t, fx.receipt, clean)
	if res, stderr := captureVerifyrun(t, fx.runArgs()); res.code != verifyrunExitPass {
		t.Fatalf("version-1 control: exit %d stderr %q", res.code, stderr)
	}
	if _, err := os.Stat(fx.marker); err != nil {
		t.Fatal("version-1 control: the row did not run")
	}
}

// regression: #4619
// TestTrackCloseRebinds: the close step re-derives the tracking tree on the
// host. A tracking checkout that changed between open and close appends
// nothing, even when the witness's Tracking-Tree-Digest line is rewritten to
// the moved checkout; restored, the close appends the bracket line.
func TestTrackCloseRebinds(t *testing.T) {
	fx, tracking := trackFixture(t)
	clock := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	savedNow := nowFunc
	nowFunc = func() time.Time { return clock }
	t.Cleanup(func() { nowFunc = savedNow })
	if res, stderr := captureVerifyrun(t, fx.openArgs()); res.code != verifyrunExitPass {
		t.Fatalf("open: exit %d stderr %q", res.code, stderr)
	}
	if res, stderr := captureVerifyrun(t, fx.runArgs()); res.code != verifyrunExitPass {
		t.Fatalf("container run: exit %d stderr %q", res.code, stderr)
	}
	clock = clock.Add(time.Minute)
	witness := getFile(t, fx.witness)
	closeArgs := fx.closeArgs()
	ignored := filepath.Join(tracking, ".git", "info", "exclude")
	putFile(t, ignored, "stray.txt\n")
	stray := filepath.Join(tracking, "stray.txt")
	putFile(t, stray, "ignored, but inside the tracking tree\n")
	res, stderr := captureVerifyrun(t, closeArgs)
	if res.code == verifyrunExitPass || !strings.Contains(stderr, "recorded at the open step") {
		t.Fatalf("exit %d stderr %q, want the close refused for the changed tracking tree", res.code, stderr)
	}
	if got := getFile(t, fx.witness); got != witness {
		t.Fatalf("a refused close changed the witness:\n%s", got)
	}
	// A witness whose Tracking-Tree-Digest line was rewritten to the moved
	// checkout agrees with the host, so only the receipt's open-step digest
	// can refuse it.
	moved, err := homeTreeDigest(tracking)
	if err != nil {
		t.Fatal(err)
	}
	opened := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(trackingTreeDigestPrefix) + `\S+$`)
	if len(opened.FindAllString(witness, -1)) != 1 {
		t.Fatalf("the witness does not hold one %sline:\n%s", trackingTreeDigestPrefix, witness)
	}
	putFile(t, fx.witness, opened.ReplaceAllLiteralString(witness, trackingTreeDigestPrefix+moved))
	res, stderr = captureVerifyrun(t, closeArgs)
	if res.code == verifyrunExitPass || !strings.Contains(stderr, "recorded at the open step") {
		t.Fatalf("exit %d stderr %q, want the close refused for a witness rewritten to the moved tracking tree", res.code, stderr)
	}
	putFile(t, fx.witness, witness)
	if err := os.Remove(stray); err != nil {
		t.Fatal(err)
	}
	if res, stderr := captureVerifyrun(t, closeArgs); res.code != verifyrunExitPass {
		t.Fatalf("restored close: exit %d stderr %q", res.code, stderr)
	}
	if !strings.Contains(getFile(t, fx.witness), admissionBracketPrefix) {
		t.Fatal("the restored close appended no bracket line")
	}
}

// regression: #4619
// TestTrackGitDirMasked: the tracking checkout's git directory is not readable
// inside the container. The open step prints a mount that masks the tracking
// checkout's top-level .git directory, and the container refuses a version-2
// run whose tracking tree shows a git directory with anything in it, so the
// checkout's .git/config is never readable by a row. An empty (masked) git
// directory, a gitfile and no .git entry at all are admitted.
func TestTrackGitDirMasked(t *testing.T) {
	t.Run("open prints the mask", func(t *testing.T) {
		fx, tracking := trackFixture(t)
		res, out := captureVerifyrunOut(t, fx.openArgs())
		if res.code != verifyrunExitPass {
			t.Fatalf("open: exit %d out %q", res.code, out)
		}
		if !strings.Contains(out, "--mount type=tmpfs,target="+filepath.Join(tracking, ".git")+",readonly") {
			t.Fatalf("the open step printed no mount masking the tracking checkout's git directory:\n%s", out)
		}
	})
	t.Run("unmasked git directory refused", func(t *testing.T) {
		fx, tracking := trackFixture(t)
		trackingGitMasked = gitDirEmpty
		if _, err := os.Stat(filepath.Join(tracking, ".git", "config")); err != nil {
			t.Fatalf("fixture: the tracking checkout has no .git/config: %v", err)
		}
		fx.writeBracketReceipt(t, crossCheck(t, crossBinding(t, fx), tracking, fx.home))
		before := getFile(t, fx.brief)
		res, stderr := captureVerifyrun(t, fx.runArgs())
		if res.code == verifyrunExitPass || !strings.Contains(stderr, "git directory") {
			t.Fatalf("exit %d stderr %q, want the run refused while the tracking checkout's .git/config is readable", res.code, stderr)
		}
		fx.assertNothingRan(t, before)
	})
	for _, c := range []struct {
		name string
		mask func(t *testing.T, gitDir string)
	}{
		{"masked git directory admitted", func(t *testing.T, gitDir string) {
			if err := os.Mkdir(gitDir, 0o555); err != nil {
				t.Fatal(err)
			}
		}},
		{"gitfile admitted", func(t *testing.T, gitDir string) {
			putFile(t, gitDir, "gitdir: /unmounted-host/git/worktrees/tracking\n")
		}},
		{"no git entry admitted", func(*testing.T, string) {}},
	} {
		t.Run(c.name, func(t *testing.T) {
			fx, tracking := trackFixture(t)
			trackingGitMasked = gitDirEmpty
			fx.writeBracketReceipt(t, crossCheck(t, crossBinding(t, fx), tracking, fx.home))
			gitDir := filepath.Join(tracking, ".git")
			hidden := filepath.Join(t.TempDir(), "git-metadata")
			if err := os.Rename(gitDir, hidden); err != nil {
				t.Fatal(err)
			}
			c.mask(t, gitDir)
			res, stderr := captureVerifyrun(t, fx.runArgs())
			_ = os.Chmod(gitDir, 0o755)
			_ = os.RemoveAll(gitDir)
			if err := os.Rename(hidden, gitDir); err != nil {
				t.Fatal(err)
			}
			if res.code != verifyrunExitPass {
				t.Fatalf("exit %d stderr %q, want the run admitted", res.code, stderr)
			}
			if _, err := os.Stat(fx.marker); err != nil {
				t.Fatal("the row did not run")
			}
		})
	}
}

// regression: #4619
// TestTrackWitnessBindsTree: a version-2 container witness records the
// tracking tree in one Tracking-Tree-Digest line directly under its
// Tree-Digest line, so the bracket's witness= digest covers the tracking
// binding. The close step refuses a witness whose line is not the tracking
// tree the host re-derives. Once bracketed, --bracket-digest counts the line,
// and an edited line, a missing or doubled line under a recomputed witness=,
// or the line under a version-1 attestation, is a mismatch that --credit does
// not credit.
func TestTrackWitnessBindsTree(t *testing.T) {
	fx, tracking := trackFixture(t)
	clock := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	savedNow := nowFunc
	nowFunc = func() time.Time { return clock }
	t.Cleanup(func() { nowFunc = savedNow })
	if res, stderr := captureVerifyrun(t, fx.openArgs()); res.code != verifyrunExitPass {
		t.Fatalf("open: exit %d stderr %q", res.code, stderr)
	}
	if res, stderr := captureVerifyrun(t, fx.runArgs()); res.code != verifyrunExitPass {
		t.Fatalf("container run: exit %d stderr %q", res.code, stderr)
	}
	clock = clock.Add(time.Minute)
	trackingTree, err := homeTreeDigest(tracking)
	if err != nil {
		t.Fatal(err)
	}
	witness := getFile(t, fx.witness)
	own := trackingTreeDigestPrefix + trackingTree
	lines := strings.Split(witness, "\n")
	at := -1
	for i, l := range lines {
		if strings.HasPrefix(l, treeDigestPrefix) && i+1 < len(lines) {
			at = i + 1
		}
	}
	if strings.Count(witness, trackingTreeDigestPrefix) != 1 || at < 0 || lines[at] != own {
		t.Fatalf("the container witness does not carry one %q line directly under its Tree-Digest line:\n%s", own, witness)
	}

	// The close compares the witness's line with the host's tracking tree.
	other := "sha256:" + strings.Repeat("1", 64)
	putFile(t, fx.witness, strings.Replace(witness, own, trackingTreeDigestPrefix+other, 1))
	res, stderr := captureVerifyrun(t, fx.closeArgs())
	if res.code == verifyrunExitPass || !strings.Contains(stderr, "Tracking-Tree-Digest") {
		t.Fatalf("exit %d stderr %q, want the close refused for a witness whose tracking tree is not the host's", res.code, stderr)
	}
	putFile(t, fx.witness, witness)
	if res, stderr := captureVerifyrun(t, fx.closeArgs()); res.code != verifyrunExitPass {
		t.Fatalf("close: exit %d stderr %q", res.code, stderr)
	}
	closed := getFile(t, fx.witness)
	above, line, _ := strings.Cut(closed, admissionBracketPrefix)
	if above != witness {
		t.Fatalf("the close changed the witness above its bracket:\n%s", closed)
	}
	const counted = "span-lines=tree-digest:1,container-image:1,attestation:1,tracking-tree-digest:1"
	if res, out := captureVerifyrunOut(t, []string{"--bracket-digest", "--witness", tempWitness(t, closed)}); res.code != verifyrunExitPass ||
		!strings.Contains(out, " verdict=match "+counted) {
		t.Fatalf("--bracket-digest of the closed witness: exit %d output %q, want verdict=match %s", res.code, out, counted)
	}

	// A span edited after the close, with its witness= recomputed where the
	// edit would otherwise only move the digest.
	recomputed := func(span string) string {
		return span + admissionBracketPrefix + strings.Replace(line, digestOf(t, witness), digestOf(t, span), 1)
	}
	att := regexp.MustCompile(`(?m)^Verification-Attestation: .*$`).FindString(witness)
	v1 := regexp.MustCompile(` source-repo=\S+| tracking-source=\S+`).ReplaceAllString(att, "")
	if _, ok := parseContainerAttestation(v1); !ok || v1 == att {
		t.Fatalf("fixture: cannot derive a version-1 attestation from %q", att)
	}
	for _, c := range []struct{ name, text, why string }{
		{"edited line", strings.Replace(closed, own, trackingTreeDigestPrefix+other, 1), ""},
		{"missing line, recomputed", recomputed(strings.Replace(witness, own+"\n", "", 1)), "Tracking-Tree-Digest"},
		{"two lines, recomputed", recomputed(strings.Replace(witness, own+"\n", own+"\n"+own+"\n", 1)), "Tracking-Tree-Digest"},
		{"malformed line, recomputed", recomputed(strings.Replace(witness, own, trackingTreeDigestPrefix+"sha256:short", 1)), "Tracking-Tree-Digest"},
		{"line under a version-1 attestation, recomputed", recomputed(strings.Replace(witness, att, v1, 1)), "Tracking-Tree-Digest"},
	} {
		t.Run(c.name, func(t *testing.T) {
			res, out := captureVerifyrunOut(t, []string{"--bracket-digest", "--witness", tempWitness(t, c.text)})
			if res.code == verifyrunExitPass || !strings.Contains(out, " verdict=mismatch ") || !strings.Contains(out, c.why) {
				t.Fatalf("exit %d output %q, want verdict=mismatch naming %q", res.code, out, c.why)
			}
			for _, check := range bracketChecks(c.text) {
				if v := (&creditContext{}).credit(check); v.verdict != creditNotCredited {
					t.Fatalf("--credit of the edited span: %s, want %s", v.verdict, creditNotCredited)
				}
			}
		})
	}
	// Control: the same version-1 attestation without the line, recomputed,
	// is bound to its span.
	plain := recomputed(strings.Replace(strings.Replace(witness, att, v1, 1), own+"\n", "", 1))
	if res, out := captureVerifyrunOut(t, []string{"--bracket-digest", "--witness", tempWitness(t, plain)}); res.code != verifyrunExitPass ||
		!strings.Contains(out, " verdict=match span-lines=tree-digest:1,container-image:1,attestation:1\n") {
		t.Fatalf("version-1 control: exit %d output %q", res.code, out)
	}
}
