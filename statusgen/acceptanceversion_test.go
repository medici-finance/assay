package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// migrationStep is one first-parent commit after delivery: a rewrite of the
// brief's bytes, landed directly or as a two-parent merge.
type migrationStep struct {
	edit  func(string) string
	merge bool
}

func swapText(old, next string) func(string) string {
	return func(b string) string { return strings.Replace(b, old, next, 1) }
}

func editsInOrder(edits ...func(string) string) func(string) string {
	return func(b string) string {
		for _, e := range edits {
			b = e(b)
		}
		return b
	}
}

var (
	migrateToV1  = swapText("schema: brief-v1", "schema: brief-v2\nversion: 1")
	migrateToV2  = swapText("schema: brief-v1", "schema: brief-v2\nversion: 2")
	schemaOnly   = swapText("schema: brief-v1", "schema: brief-v2")
	declareV1    = swapText("schema: brief-v2", "schema: brief-v2\nversion: 1")
	editRow1     = swapText("| 1 | `true` |", "| 1 | `true; true` |")
	editRow2     = swapText("| 2 | `true` |", "| 2 | `true && true` |")
	restoreRow2  = swapText("| 2 | `true && true` |", "| 2 | `true` |")
	padVerify    = swapText("\n## Evidence\n", "\n\n## Evidence\n")
	bumpToV2     = swapText("version: 1", "version: 2")
	bumpToV3     = swapText("version: 2", "version: 3")
	noteEvidence = swapText("Historical result retained.\n", "Historical result retained.\nA later note.\n")
)

// migrationFixture delivers a brief-v1 brief with no version, then lands each
// step. The returned revisions follow the steps. f carries the coordinates and
// a forge that answers for both routes; the descriptor names no approval yet.
func migrationFixture(t *testing.T, steps ...migrationStep) (*rbFixture, []string) {
	t.Helper()
	o := vfDefaults()
	o.evidence = ""
	o.status = "verified"
	o.verified = "2026-08-13 human:alex"
	o.verify = "| # | Command | Expect | Class | Shell |\n|---|---|---|---|---|\n" +
		"| 1 | `true` | exit 0 | check | sh |\n| 2 | `true` | exit 0 | check | sh |\n"
	root, _ := vfFixture(t, o)
	f := &rbFixture{root: root, path: vfBrief(root)}
	body := readFileT(t, f.path)
	if !strings.Contains(body, "schema: brief-v1\n") || strings.Contains(body, "version:") {
		t.Fatal("the fixture must deliver an unversioned brief-v1 brief")
	}
	vfGit(t, root, vfMailHuman, "remote", "add", "origin", "https://github.com/"+rlRepo+".git")
	f.base = vfRev(t, root, "HEAD")
	land := func(edit func(string) string) {
		next := edit(body)
		if next == body {
			t.Fatal("a fixture step changed nothing")
		}
		body = next
		f.write(t, body)
		vfCommit(t, root, vfMailHuman)
	}
	land(swapText("## Evidence\n", "## Evidence\nHistorical result retained.\n"))
	f.delivery = vfRev(t, root, "HEAD")
	var revs []string
	for i, s := range steps {
		branch := fmt.Sprintf("step-%d", i)
		if s.merge {
			vfGit(t, root, vfMailHuman, "checkout", "-q", "-b", branch)
		}
		land(s.edit)
		if s.merge {
			vfGit(t, root, vfMailHuman, "checkout", "-q", "main")
			vfGit(t, root, vfMailHuman, "merge", "--no-ff", "-q", "-m", branch, branch)
		}
		revs = append(revs, vfRev(t, root, "HEAD"))
	}
	f.descriptor = fmt.Sprintf("Verification-Table: delivery=%s base=%s original=%s", f.delivery, f.base, f.base)
	f.issue = rlIssueJSON("<!-- acceptance-rebaseline: " + vfBriefRel + " -->\n<!-- acceptance-transition: " + vfBriefRel + " -->")
	login, _ := HumanLogin("alex")
	f.ruling = rbRulingJSON(login, "User", rlPosted)
	f.bind(t)
	return f, revs
}

// rebaselineAs approves rev as the re-baselining commit.
func (f *rbFixture) rebaselineAs(rev string) {
	f.rebase = rev
	f.descriptor += fmt.Sprintf("\nRe-Baseline: commit=%s approval=%s", rev, rlURL(rlRepo, rlIssue, rlComment))
	f.payload = fmt.Sprintf("Approve acceptance-rebaseline v1\nrepo=%s\nbrief=%s\ndelivery=%s\nbase=%s\noriginal=%s\nrebaseline=%s\nruling=https://github.com/%s/issues/%d#issuecomment-%d", rlRepo, vfBriefRel, f.delivery, f.base, f.base, rev, rbRulingRepo, rbRulingIssue, rbRulingComment)
}

// linkAs approves rev as the one amendment of row 1's command, starting from
// the accepted revision. chain selects the link=1 form over the one-line form.
func (f *rbFixture) linkAs(from, rev string, chain bool) {
	url := rlURL(rlRepo, rlIssue, rlComment+1)
	if chain {
		f.descriptor += fmt.Sprintf("\nAcceptance-Transition: link=1 amendment=%s approval=%s", rev, url)
		f.link = fmt.Sprintf("Approve acceptance-transition v2\nrepo=%s\nbrief=%s\ndelivery=%s\nbase=%s\noriginal=%s\nlink=1\npredecessor=%s\namendment=%s\nrows=1:Command", rlRepo, vfBriefRel, from, f.base, f.base, from, rev)
		return
	}
	f.descriptor += fmt.Sprintf("\nAcceptance-Transition: amendment=%s approval=%s", rev, url)
	f.link = fmt.Sprintf("Approve acceptance-transition v1\nrepo=%s\nbrief=%s\ndelivery=%s\nbase=%s\noriginal=%s\namendment=%s\nrows=1", rlRepo, vfBriefRel, from, f.base, f.base, rev)
}

// refuses plans f and requires a structural refusal: it contains want and no
// forge read happened, so no approval could have rescued it.
func (f *rbFixture) refuses(t *testing.T, want string) {
	t.Helper()
	f.reads = 0
	if _, why := f.plan(t); !strings.Contains(why, want) {
		t.Fatalf("wanted %q, got %q", want, why)
	}
	if f.reads != 0 {
		t.Fatal("a structural refusal read the forge")
	}
}

// regression: #9517
// TestMigratedRebaseline: delivered with no version, migrated to version 1,
// edited without a bump, then edited with version 2.
func TestMigratedRebaseline(t *testing.T) {
	for name, before := range map[string][]migrationStep{
		"direct":         {{edit: migrateToV1}},
		"merge":          {{edit: migrateToV1, merge: true}},
		"evidence-first": {{edit: noteEvidence}, {edit: migrateToV1}},
		"schema-first":   {{edit: schemaOnly}, {edit: declareV1}},
	} {
		t.Run(name, func(t *testing.T) {
			f, revs := migrationFixture(t, append(before, migrationStep{edit: editRow2}, migrationStep{edit: editsInOrder(bumpToV2, editRow1)})...)
			rebase, amendment := revs[len(revs)-2], revs[len(revs)-1]
			f.rebaselineAs(rebase)
			f.linkAs(rebase, amendment, true)
			p, why := f.plan(t)
			if why != "" {
				t.Fatal(why)
			}
			rows := briefVerifyRows(p.Verify)
			if rows[0].Command != "true; true" || rows[1].Command != "true && true" || p.Original != rebase || p.Revisions["1"] != amendment || p.Changes != "1=Command" {
				t.Fatalf("plan %+v", p)
			}
			// The human approval still decides: without it nothing is admitted.
			f.payload = "looks good"
			if _, why := f.plan(t); !strings.Contains(why, "re-baseline: ") || !strings.Contains(why, "approval") {
				t.Fatalf("unapproved re-baseline: %q", why)
			}
		})
	}
}

// regression: #9517
// TestMigratedTransition: delivered with no version, migrated to version 1,
// then edited only with version 2.
func TestMigratedTransition(t *testing.T) {
	for _, chain := range []bool{true, false} {
		for _, merge := range []bool{false, true} {
			t.Run(fmt.Sprintf("chain=%v/merge=%v", chain, merge), func(t *testing.T) {
				f, revs := migrationFixture(t, migrationStep{edit: noteEvidence}, migrationStep{edit: migrateToV1, merge: merge},
					migrationStep{edit: editsInOrder(bumpToV2, editRow1), merge: merge})
				f.linkAs(f.delivery, revs[2], chain)
				p, why := f.plan(t)
				if why != "" {
					t.Fatal(why)
				}
				if rows := briefVerifyRows(p.Verify); rows[0].Command != "true; true" || p.Revisions["1"] != revs[2] || p.Changes != "1=Command" {
					t.Fatalf("plan %+v", p)
				}
				f.link = "looks good"
				if _, why := f.plan(t); !strings.Contains(why, "approval") {
					t.Fatalf("unapproved transition: %q", why)
				}
			})
		}
	}
}

// unmigrated lists histories whose unversioned revisions never count as
// version 1. The last revision before the edit under test ends each one.
var unmigrated = map[string][]migrationStep{
	"verify-changed":  {{edit: editsInOrder(migrateToV1, editRow2)}},
	"verify-spacing":  {{edit: editsInOrder(migrateToV1, padVerify)}},
	"edited-restored": {{edit: editRow2}, {edit: restoreRow2}, {edit: migrateToV1}},
	"lands-at-2":      {{edit: migrateToV2}},
}

// regression: #9517
func TestUnmigratedTransition(t *testing.T) {
	const want = "transition requires a versioned brief-v2 definition"
	for name, steps := range unmigrated {
		bump := bumpToV2
		if name == "lands-at-2" {
			bump = bumpToV3
		}
		t.Run(name, func(t *testing.T) {
			f, revs := migrationFixture(t, append(steps[:len(steps):len(steps)], migrationStep{edit: editsInOrder(bump, editRow1)})...)
			f.linkAs(f.delivery, revs[len(revs)-1], true)
			f.refuses(t, want)
		})
	}
	// The migration itself is the named amendment: its parent has no version.
	for name, migrate := range map[string]func(string) string{"amendment-at-1": migrateToV1, "amendment-at-2": migrateToV2} {
		for _, chain := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/chain=%v", name, chain), func(t *testing.T) {
				f, revs := migrationFixture(t, migrationStep{edit: editsInOrder(migrate, editRow1)})
				f.linkAs(f.delivery, revs[0], chain)
				f.refuses(t, want)
			})
		}
	}
	for _, chain := range []bool{true, false} {
		t.Run(fmt.Sprintf("never-versioned/chain=%v", chain), func(t *testing.T) {
			f, revs := migrationFixture(t, migrationStep{edit: editRow1})
			f.linkAs(f.delivery, revs[0], chain)
			f.refuses(t, want)
		})
	}
}

// regression: #9517
func TestUnmigratedRebaseline(t *testing.T) {
	for name, steps := range unmigrated {
		t.Run(name, func(t *testing.T) {
			f, revs := migrationFixture(t, append(steps[:len(steps):len(steps)], migrationStep{edit: swapText("| 1 | `true` |", "| 1 | `true || true` |")})...)
			f.rebaselineAs(revs[len(revs)-1])
			f.refuses(t, "the version changed between delivery and the re-baselining commit")
		})
	}
	// An edit made before the migration, re-baselined, does not move the start
	// of the migration check: a chain after it still meets an unversioned brief.
	t.Run("edited-before-migration", func(t *testing.T) {
		f, revs := migrationFixture(t, migrationStep{edit: editRow2}, migrationStep{edit: migrateToV1}, migrationStep{edit: editsInOrder(bumpToV2, editRow1)})
		f.rebaselineAs(revs[0])
		f.linkAs(revs[0], revs[2], true)
		if _, why := f.plan(t); !strings.Contains(why, "transition requires a versioned brief-v2 definition") {
			t.Fatalf("a Verify edit before the migration was hidden: %q", why)
		}
	})
	t.Run("never-versioned-chain", func(t *testing.T) {
		f, revs := migrationFixture(t, migrationStep{edit: editRow2}, migrationStep{edit: editRow1})
		f.rebaselineAs(revs[0])
		f.linkAs(revs[0], revs[1], true)
		if _, why := f.plan(t); !strings.Contains(why, "transition requires a versioned brief-v2 definition") {
			t.Fatalf("a brief that never gained a version was admitted: %q", why)
		}
	})
}

// regression: #9517
// TestMigratedVersionReads pins the reader itself: an explicit version is never
// reinterpreted, and only revisions from delivery on can count as version 1.
func TestMigratedVersionReads(t *testing.T) {
	f, revs := migrationFixture(t, migrationStep{edit: noteEvidence}, migrationStep{edit: migrateToV1}, migrationStep{edit: swapText("version: 1", "version: 0")})
	read := func(rev string) (string, error) {
		verify, _ := briefSectionsOf(gitOutT(t, f.root, "show", rev+":"+vfBriefRel))
		return verify, nil
	}
	version := acceptanceVersions(f.path, f.delivery, read)
	for _, tc := range []struct {
		name, rev string
		want      int
	}{{"base", f.base, 0}, {"delivery", f.delivery, 1}, {"before-migration", revs[0], 1}, {"migration", revs[1], 1}, {"explicit-zero", revs[2], 0}} {
		if v, e := version(tc.rev); e != nil || v != tc.want {
			t.Errorf("%s: version %d (%v), want %d", tc.name, v, e, tc.want)
		}
	}
	// Never versioned and never edited: nothing gives the delivery a version.
	f, _ = migrationFixture(t, migrationStep{edit: noteEvidence})
	if v, e := acceptanceVersions(f.path, f.delivery, read)(f.delivery); e != nil || v != 0 {
		t.Errorf("a brief that never gained a version counted as version %d (%v)", v, e)
	}
	unreadable := acceptanceVersions(f.path, f.delivery, func(string) (string, error) { return "", os.ErrInvalid })
	if v, e := unreadable(f.delivery); e != nil || v != 0 {
		t.Errorf("an unreadable table counted as version %d (%v)", v, e)
	}
}
