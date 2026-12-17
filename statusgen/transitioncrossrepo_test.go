package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/deskcore/attestation"
)

// Cross-repository transition admission (DR-crossrepo-transition): a
// version-2 run whose brief lives in a tracking checkout and whose rows run in
// a separate deliverable home may carry an acceptance record. The plan is
// computed from the tracking checkout, the approval is read from
// binding.Repo, and the rows run in the deliverable home.

// crossTransFixture is a tracking checkout holding an amended brief (the
// acceptance-transition fixture), a separate deliverable home the rows run
// in, and a version-2 host check binding both.
type crossTransFixture struct {
	containerFixture
	transitionFixture
	record  string
	binding attestation.Binding
	homeRan string // the deliverable home's check.sh writes this file
	source  string // the deliverable home's HEAD
	reads   *int   // forge client constructions
}

// newCrossTrans builds the fixture. drift gives row 1 an unselected Expect
// change; bracket adds the check:ci Class column the container precheck
// needs. edit may change the binding before the check is written.
func newCrossTrans(t *testing.T, drift, bracket bool, edit func(*attestation.Binding)) crossTransFixture {
	t.Helper()
	c := newContainerFixture(t)
	// The container mounts both trees read-only, as a cross-repository
	// container run must (mount flags are read only on Linux).
	stubMountRO(t, true)
	stubGitMasked(t)
	f := contextFixture(t, nil, func(stage, body string) string {
		if drift {
			if stage == "original" {
				body = strings.Replace(body, "| 1 | `true` | exit 0 |", "| 1 | `printf drift` | exit 0; output is `original` |", 1)
			}
			if stage == "delivery" {
				body = strings.Replace(body, "output is `original`", "output is `drift`", 1)
			}
		}
		if stage == "original" && !drift {
			body = strings.Replace(body, "`true`", "`touch "+c.marker+"`", 1)
		}
		if bracket && stage == "original" {
			body = strings.Replace(body, "| # | Command | Expect |", "| # | Command | Expect | Class |", 1)
			body = strings.Replace(body, "|---|---|---|", "|---|---|---|---|", 1)
			body = strings.Replace(body, "| exit 1 |", "| exit 1 | check:ci |", 1)
			if drift {
				body = strings.Replace(body, "output is `original` |", "output is `original` | check:ci |", 1)
			} else {
				body = strings.Replace(body, "| exit 0 |", "| exit 0 | check:ci |", 1)
			}
		}
		if bracket && stage == "delivery" {
			body = strings.Replace(body, "`printf supplemental` | exit 0 |", "`printf supplemental` | exit 0 | check:ci |", 1)
		}
		return body
	})
	vfGit(t, f.root, vfMailVerifier, "config", "user.name", vfRunner)
	vfGit(t, f.root, vfMailVerifier, "config", "user.email", vfMailVerifier)

	// The deliverable home: its own repository, whose check.sh proves the
	// rows ran here and not in the tracking checkout.
	homeRan := filepath.Join(t.TempDir(), "home-ran")
	runGit(t, c.home, "config", "user.name", vfRunner)
	runGit(t, c.home, "config", "user.email", vfMailVerifier)
	putFile(t, filepath.Join(c.home, "check.sh"), "#!/bin/sh\nprintf home > "+homeRan+"\nexit 1\n")
	runGit(t, c.home, "add", "check.sh")
	runGit(t, c.home, "commit", "-q", "-m", "deliverable")
	source, ok := (coverageRepo{root: c.home}).ResolveCommit("HEAD")
	if !ok {
		t.Fatal("deliverable home has no HEAD")
	}
	c.brief = f.path

	sum := sha256.Sum256([]byte(getFile(t, f.path)))
	b := attestation.Binding{
		Version: 2, Repo: rlRepo, SourceRepo: crossSource, Source: source, TrackingSource: f.amendment,
		TrackingHomeSHA256: strings.Repeat("e", 64), TrackingCheckout: crossCheckout,
		Run: fixtureRun, Brief: vfBriefRel, BriefSHA256: hex.EncodeToString(sum[:]),
		PlanSHA256: strings.Repeat("f", 64), HomeSHA256: strings.Repeat("a", 64),
		Model: "m", Tier: "strong", Checkout: crossCheckout,
	}
	if edit != nil {
		edit(&b)
	}
	putFile(t, c.check, crossCheck(t, b, f.root, c.home))
	record := filepath.Join(t.TempDir(), "record.txt")
	putFile(t, record, f.descriptor+"\n")

	oldNow := nowFunc
	nowFunc = func() time.Time { v, _ := time.Parse(time.RFC3339, fixtureOpened); return v }
	t.Cleanup(func() { nowFunc = oldNow })
	reads := new(int)
	inner := transitionClient
	transitionClient = func() *ghClient { *reads++; return inner() }
	t.Cleanup(func() { transitionClient = inner })
	return crossTransFixture{c, f, record, b, homeRan, source, reads}
}

// host runs the version-2 host lane with the acceptance record.
func (x crossTransFixture) host(t *testing.T, extra ...string) (int, string) {
	t.Helper()
	t.Setenv("DESK_LOOP", "verify-desk")
	args := append([]string{"--brief", x.brief, "--root", x.home, "--acceptance-record", x.record, "--acceptance-forge"}, extra...)
	r, diag := captureVerifyrun(t, args)
	return r.code, diag
}

func (x crossTransFixture) open(t *testing.T) (int, string) {
	t.Helper()
	t.Setenv("DESK_LOOP", "")
	r, diag := captureVerifyrun(t, []string{"--open-bracket", "--root", x.home, "--brief", x.brief, "--out", x.receipt, "--acceptance-record", x.record, "--acceptance-forge"})
	return r.code, diag
}

func (x crossTransFixture) run(t *testing.T) (int, string) {
	t.Helper()
	r, diag := captureVerifyrun(t, append(x.runArgs(), "--acceptance-record", x.record))
	return r.code, diag
}

func (x crossTransFixture) close(t *testing.T) (int, string) {
	t.Helper()
	nowFunc = func() time.Time { v, _ := time.Parse(time.RFC3339, fixtureOpened); return v.Add(time.Minute) }
	r, diag := captureVerifyrun(t, []string{"--close-bracket", "--root", x.home, "--brief", x.brief, "--admission-receipt", x.receipt, "--witness", x.witness, "--acceptance-record", x.record, "--acceptance-forge"})
	return r.code, diag
}

func (x crossTransFixture) receiptMember(t *testing.T) *receiptAcceptance {
	t.Helper()
	var r bracketReceipt
	if err := json.Unmarshal([]byte(getFile(t, x.receipt)), &r); err != nil {
		t.Fatal(err)
	}
	return r.Acceptance
}

func (x crossTransFixture) editReceipt(t *testing.T, edit func(*bracketReceipt)) {
	t.Helper()
	var r bracketReceipt
	if err := json.Unmarshal([]byte(getFile(t, x.receipt)), &r); err != nil {
		t.Fatal(err)
	}
	edit(&r)
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, x.receipt, string(raw)+"\n")
}

// assertNoRow: no row ran anywhere, no witness was written and the tracking
// brief is unchanged.
func (x crossTransFixture) assertNoRow(t *testing.T, before string) {
	t.Helper()
	x.assertNothingRan(t, before)
	if _, err := os.Stat(x.homeRan); err == nil {
		t.Fatal("a Verify row ran in the deliverable home although the run was refused")
	}
}

// regression: #6697
// TestCrossRepoHostTransition: a version-2 host run with an approved
// transition plans from the tracking checkout, reads the approval from
// binding.Repo on the fake forge, and runs the planned rows in the
// deliverable home. An unselected Expect drift is judged by the original
// Expect.
func TestCrossRepoHostTransition(t *testing.T) {
	for _, drift := range []bool{false, true} {
		t.Run(fmt.Sprint("drift=", drift), func(t *testing.T) {
			x := newCrossTrans(t, drift, false, nil)
			code, diag := x.host(t)
			want := verifyrunExitPass
			if drift {
				want = verifyrunExitFail
			}
			if code != want {
				t.Fatalf("host run: exit %d want %d: %s", code, want, diag)
			}
			if *x.reads == 0 {
				t.Fatal("the approval was not read from the forge")
			}
			if getFile(t, x.log) == "" {
				t.Fatal("the host run did not run the verifier admission check")
			}
			if got := getFile(t, x.homeRan); got != "home" {
				t.Fatalf("row 2 did not run in the deliverable home (marker %q)", got)
			}
			if !drift {
				if _, err := os.Stat(x.marker); err != nil {
					t.Fatal("row 1 did not run")
				}
			}
			_, ev, err := briefSections(x.brief)
			if err != nil {
				t.Fatal(err)
			}
			rows := parseEvidenceRows(ev)
			first := "touch " + x.marker
			if drift {
				first = "printf drift"
			}
			for id, command := range map[string]string{"1": first, "2": "sh check.sh --no-pull", "3": "printf supplemental"} {
				got := rows[id]
				if len(got) != 1 || witnessCommandOf(got[0].Text) != command || witnessTreeOf(got[0].Text) != x.source {
					t.Fatalf("row %s is not the planned row run at the deliverable source %s: %+v\n%s", id, x.source, got, ev)
				}
			}
			if !strings.Contains(ev, x.descriptor) || !strings.Contains(ev, "Acceptance-Changes: 2=Command") {
				t.Fatalf("the witness does not carry the transition record:\n%s", ev)
			}
			if !strings.Contains(rows["3"][0].Text, "author-added; execution") {
				t.Fatalf("supplemental row: %s", rows["3"][0].Text)
			}
			if drift && !strings.Contains(rows["1"][0].Text, "| fail exit=0") {
				t.Fatalf("row 1 was not judged by its original Expect: %s", rows["1"][0].Text)
			}
		})
	}
}

// regression: #6697
// TestCrossRepoBracketTransition: the container bracket end to end for a
// version-2 receipt. The open step's acceptance member carries the tracking
// commit and brief digest equal to the binding's; the container step launches
// no deskdispatch, forge or git; the close step appends one Admission-Bracket
// line and --bracket-digest matches. A receipt whose planned tracking commit
// or brief digest differs from the binding's is refused by the container.
func TestCrossRepoBracketTransition(t *testing.T) {
	x := newCrossTrans(t, false, true, nil)
	if code, diag := x.open(t); code != 0 {
		t.Fatalf("open: %d %s", code, diag)
	}
	a := x.receiptMember(t)
	if a == nil || a.TrackingSource != x.binding.TrackingSource || a.BriefSHA256 != x.binding.BriefSHA256 || a.Source != x.source ||
		strings.Join(a.RunSet, ",") != "1,2" || a.Changes != "2=Command" || strings.Join(a.Added, ",") != "3" || a.Original != x.base {
		t.Fatalf("the receipt's acceptance member is not the bound cross-repository plan: %+v", a)
	}
	if !strings.Contains(getFile(t, x.receipt), `"tracking_source":"`+x.amendment+`"`) {
		t.Fatalf("receipt bytes do not carry the tracking commit:\n%s", getFile(t, x.receipt))
	}
	opened := getFile(t, x.receipt)

	// The container refuses a member whose tracking fields differ from the
	// receipt binding, before any row runs.
	for _, c := range []struct {
		name, why string
		edit      func(*receiptAcceptance)
	}{
		{"tracking commit", "planned tracking commit differs from the receipt binding", func(a *receiptAcceptance) { a.TrackingSource = x.delivery }},
		{"brief digest", "planned brief digest differs from the receipt binding", func(a *receiptAcceptance) { a.BriefSHA256 = strings.Repeat("0", 64) }},
		{"missing tracking fields", "missing its tracking commit or brief digest", func(a *receiptAcceptance) { a.TrackingSource, a.BriefSHA256 = "", "" }},
	} {
		x.editReceipt(t, func(r *bracketReceipt) { c.edit(r.Acceptance) })
		code, diag := x.run(t)
		if code == 0 || !strings.Contains(diag, c.why) {
			t.Fatalf("container accepted a receipt whose %s differs: %d %s", c.name, code, diag)
		}
		x.assertNoRow(t, getFile(t, x.brief))
		putFile(t, x.receipt, opened)
	}

	beforeDD := getFile(t, x.log)
	bin := t.TempDir()
	launches := filepath.Join(t.TempDir(), "launches")
	for _, name := range []string{"git", "gh", "deskdispatch"} {
		putFile(t, filepath.Join(bin, name), "#!/bin/sh\necho "+name+" >> "+launches+"\nexit 99\n")
		if err := os.Chmod(filepath.Join(bin, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	oldPath := os.Getenv("PATH")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+oldPath)
	hidden := map[string]string{}
	for _, dir := range []string{x.home, x.root} {
		to := filepath.Join(t.TempDir(), "git-metadata")
		if err := os.Rename(filepath.Join(dir, ".git"), to); err != nil {
			t.Fatal(err)
		}
		hidden[dir] = to
	}
	restore := func() {
		for dir, to := range hidden {
			if _, err := os.Stat(to); err == nil {
				_ = os.Rename(to, filepath.Join(dir, ".git"))
			}
		}
	}
	defer restore()
	client := transitionClient
	transitionClient = func() *ghClient { t.Fatal("container tried to read approval"); return nil }
	code, diag := x.run(t)
	transitionClient = client
	restore()
	t.Setenv("PATH", oldPath)
	if code != verifyrunExitPass {
		t.Fatalf("container: %d %s", code, diag)
	}
	if calls := getFile(t, launches); calls != "" {
		t.Fatalf("container launched authority: %s", calls)
	}
	if getFile(t, x.log) != beforeDD {
		t.Fatal("container repeated admission")
	}
	if got := getFile(t, x.homeRan); got != "home" {
		t.Fatal("the container did not run row 2 in the deliverable home")
	}
	body := getFile(t, x.witness)
	for _, required := range []string{x.descriptor, "Acceptance-Changes: 2=Command", treeDigestPrefix, containerImagePrefix, crossLine(x.binding), "author-added; execution", " @ " + x.source} {
		if !strings.Contains(body, required) {
			t.Fatalf("missing %q:\n%s", required, body)
		}
	}
	if code, diag := x.close(t); code != 0 {
		t.Fatalf("close: %d %s", code, diag)
	}
	body = getFile(t, x.witness)
	if strings.Count(body, admissionBracketPrefix) != 1 {
		t.Fatalf("wrong bracket count:\n%s", body)
	}
	res, out := captureVerifyrunOut(t, []string{"--bracket-digest", "--witness", x.witness})
	if res.code != 0 || !strings.Contains(out, "verdict=match") {
		t.Fatalf("digest: %+v %s", res, out)
	}

	// A version-1 member keeps its bytes: no tracking fields.
	t.Run("version-1 member", func(t *testing.T) {
		f := newTransBracket(t, false)
		f.start(t)
		if raw := getFile(t, f.receipt); strings.Contains(raw, "tracking_source") || strings.Contains(raw, "brief_sha256") {
			t.Fatalf("a version-1 receipt carries cross-repository fields:\n%s", raw)
		}
	})
}

// regression: #6697
// TestCrossRepoTransitionRefusals: every open, host and container refusal
// writes no receipt or witness and runs no row; every close refusal appends
// no Admission-Bracket line.
func TestCrossRepoTransitionRefusals(t *testing.T) {
	login, ok := HumanLogin("alex")
	if !ok {
		t.Fatal("fixture human missing")
	}
	type refusal struct {
		name    string
		edit    func(*attestation.Binding)
		prepare func(*testing.T, crossTransFixture)
		why     string // a fragment the diagnostic must carry; "" for any refusal
		noRead  bool   // refused before any forge read
	}
	cases := []refusal{
		{name: "origin-other", noRead: true, why: "not the bound tracking repository",
			prepare: func(t *testing.T, x crossTransFixture) {
				vfGit(t, x.root, vfMailHuman, "remote", "set-url", "origin", "https://github.com/example-org/other.git")
			}},
		{name: "binding-other", noRead: true, why: "the approval is read only from the bound repository",
			edit: func(b *attestation.Binding) { b.Repo = "example-org/tracked" }},
		{name: "payload-repo-deliverable", why: "does not name the exact transition payload", prepare: func(t *testing.T, x crossTransFixture) {
			x.forge.commentBody = strings.Replace(x.forge.commentBody, "repo="+rlRepo, "repo="+crossSource, 1)
		}},
		{name: "payload-brief-deliverable", why: "does not name the exact transition payload", prepare: func(t *testing.T, x crossTransFixture) {
			x.forge.commentBody = strings.Replace(x.forge.commentBody, "brief="+vfBriefRel, "brief=docs/brief.md", 1)
		}},
		{name: "bot", why: "a bot account is not a human", prepare: func(t *testing.T, x crossTransFixture) {
			x.forge.commentBody = rlCommentJSONWith(login, "Bot", rlRepo, rlIssue, x.payload, rlPosted, rlPosted)
		}},
		{name: "edited", why: "was edited after it was posted", prepare: func(t *testing.T, x crossTransFixture) {
			x.forge.commentBody = strings.Replace(x.forge.commentBody, `"updated_at":"`+rlPosted, `"updated_at":"2026-10-01T10:00:00Z`, 1)
		}},
		{name: "unapproved", why: "does not name the exact transition payload", prepare: func(t *testing.T, x crossTransFixture) {
			x.forge.commentBody = strings.ReplaceAll(x.forge.commentBody, "rows=2", "rows=1")
		}},
		{name: "issue-marker-missing", why: "carries no decision-gate marker", prepare: func(t *testing.T, x crossTransFixture) {
			x.forge.issueBody = rlIssueJSON("Decision without an acceptance-transition marker.")
		}},
		{name: "dirty-tracking", noRead: true, why: "requires a clean tracking checkout",
			prepare: func(t *testing.T, x crossTransFixture) { putFile(t, filepath.Join(x.root, "stray.txt"), "untracked\n") }},
		{name: "tracking-moved", noRead: true, why: "not the bound tracking source",
			edit: func(b *attestation.Binding) { b.TrackingSource = strings.Repeat("c", 40) }},
		{name: "deliverable-moved", noRead: true, why: "not the bound source",
			edit: func(b *attestation.Binding) { b.Source = strings.Repeat("c", 40) }},
		{name: "brief-changed-during-planning", why: "does not hold the bytes the binding admits",
			prepare: func(t *testing.T, x crossTransFixture) {
				inner := transitionClient
				transitionClient = func() *ghClient {
					raw := getFile(t, x.brief)
					if !strings.HasSuffix(raw, "\n\n") {
						putFile(t, x.brief, raw+"\n")
					}
					return inner()
				}
				t.Cleanup(func() { transitionClient = inner })
			}},
	}
	for _, lane := range []string{"open", "host"} {
		for _, c := range cases {
			t.Run(lane+"/"+c.name, func(t *testing.T) {
				x := newCrossTrans(t, false, lane == "open", c.edit)
				if c.prepare != nil {
					c.prepare(t, x)
				}
				before := getFile(t, x.brief)
				var code int
				var diag string
				if lane == "open" {
					code, diag = x.open(t)
					if getFile(t, x.receipt) != "" {
						t.Fatalf("refusal wrote a receipt: %d %s", code, diag)
					}
				} else {
					code, diag = x.host(t)
				}
				if code == 0 {
					t.Fatalf("not refused: %s", diag)
				}
				if c.name == "brief-changed-during-planning" {
					before = getFile(t, x.brief)
				}
				x.assertNoRow(t, before)
				if c.why != "" && !strings.Contains(diag, c.why) {
					t.Fatalf("refused, but not at its own guard (want %q): %s", c.why, diag)
				}
				if c.noRead && *x.reads != 0 {
					t.Fatalf("refused only after %d forge read(s): %s", *x.reads, diag)
				}
			})
		}
	}

	// Host-lane flags that stay refused with --acceptance-record.
	for _, flag := range []string{"fail-first", "in-container", "check"} {
		t.Run("host/"+flag, func(t *testing.T) {
			x := newCrossTrans(t, false, false, nil)
			before := getFile(t, x.brief)
			code, diag := x.host(t, "--"+flag)
			if code == 0 {
				t.Fatalf("--%s was not refused: %s", flag, diag)
			}
			x.assertNoRow(t, before)
			want := "requires host execution and same-repository admission"
			if flag == "fail-first" {
				want = "cannot run --fail-first"
			}
			if !strings.Contains(diag, want) {
				t.Fatalf("--%s refused with another message (want %q): %s", flag, want, diag)
			}
			if *x.reads != 0 {
				t.Fatalf("--%s refused only after a forge read", flag)
			}
		})
	}

	// Source acceptance has no admitted source holding the brief under a
	// version-2 receipt.
	t.Run("open/source-acceptance", func(t *testing.T) {
		x := newCrossTrans(t, false, true, nil)
		before := getFile(t, x.brief)
		t.Setenv("DESK_LOOP", "")
		r, diag := captureVerifyrun(t, []string{"--open-bracket", "--root", x.home, "--brief", x.brief, "--out", x.receipt, "--acceptance-record", x.record, "--acceptance-forge", "--source-acceptance"})
		if r.code == 0 || getFile(t, x.receipt) != "" || !strings.Contains(diag, "source acceptance is not admitted") {
			t.Fatalf("source acceptance was not refused: %d %s", r.code, diag)
		}
		x.assertNoRow(t, before)
		if *x.reads != 0 {
			t.Fatal("source acceptance refused only after a forge read")
		}
	})

	// The close step, after the container ran the rows.
	// Each close refusal must come from its own guard: the host re-plan
	// re-reads the tracking checkout and the approval, so a close that skipped
	// that re-plan would refuse elsewhere and fail the message check.
	closeWant := map[string]string{
		"tracking-moved":   "not the bound tracking source",
		"receipt-tracking": "acceptance plan differs from the host re-plan",
		"edited":           "was edited after it was posted",
		"unreadable":       "HTTP 503",
		"unapproved":       "does not name the exact transition payload",
	}
	for _, name := range []string{"tracking-moved", "receipt-tracking", "edited", "unreadable", "unapproved"} {
		t.Run("close/"+name, func(t *testing.T) {
			x := newCrossTrans(t, false, true, nil)
			if code, diag := x.open(t); code != 0 {
				t.Fatalf("open: %d %s", code, diag)
			}
			if code, diag := x.run(t); code != 0 {
				t.Fatalf("container: %d %s", code, diag)
			}
			switch name {
			case "tracking-moved":
				putFile(t, filepath.Join(x.root, "later.txt"), "later\n")
				vfGit(t, x.root, vfMailHuman, "add", "later.txt")
				vfGit(t, x.root, vfMailHuman, "commit", "-q", "-m", "later")
			case "receipt-tracking":
				x.editReceipt(t, func(r *bracketReceipt) { r.Acceptance.TrackingSource = x.delivery })
			case "edited":
				x.forge.commentBody = strings.Replace(x.forge.commentBody, `"updated_at":"`+rlPosted, `"updated_at":"2026-10-01T10:00:00Z`, 1)
			case "unreadable":
				x.forge.commentStatus = 503
			case "unapproved":
				x.forge.commentBody = strings.ReplaceAll(x.forge.commentBody, "rows=2", "rows=1")
			}
			body := getFile(t, x.witness)
			code, diag := x.close(t)
			if code == 0 || getFile(t, x.witness) != body || strings.Contains(getFile(t, x.witness), admissionBracketPrefix) {
				t.Fatalf("close did not refuse atomically: %d %s", code, diag)
			}
			if !strings.Contains(diag, closeWant[name]) {
				t.Fatalf("close refused, but not at its own guard (want %q): %s", closeWant[name], diag)
			}
		})
	}
}
