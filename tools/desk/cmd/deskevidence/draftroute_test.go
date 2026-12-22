package main

import (
	"bytes"
	"maps"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const (
	gatedRepo = "example-org/tracker"
	gatedPath = "docs/streams/x/brief.md"
)

// gatedSetup is an unsanctioned landing against a forge that would ACCEPT a direct write to
// main (GitHub never reports the default branch as closed), so any write naming main is the
// tool's own breach of the gate, not something a forge would have stopped.
func gatedSetup(t *testing.T) (*fakeForge, *bytes.Buffer, string) {
	t.Helper()
	f, errBuf := setupFake(t)
	t.Setenv("VERIFIER_MAIN_OK", "")
	return f, errBuf, rootWithFile(t, gatedPath, "row\n")
}

// assertDraftOnly checks the one shape the route may produce: one write to a side branch cut
// from main, one draft change back onto main, and no write naming main.
func assertDraftOnly(t *testing.T, f *fakeForge) string {
	t.Helper()
	if len(f.writes) != 1 || len(f.changes) != 1 {
		t.Fatalf("writes=%d changes=%d, want one side-branch write and one draft change", len(f.writes), len(f.changes))
	}
	w := f.writes[0]
	if w.Branch == "main" || !strings.HasPrefix(w.Branch, "evidence/") || w.StartBranch != "main" {
		t.Fatalf("write branch=%q start=%q, want an evidence/* side branch cut from main", w.Branch, w.StartBranch)
	}
	if f.changes[0].Head != w.Branch || f.changes[0].Base != "main" {
		t.Fatalf("draft head/base = %q/%q, want %q/main", f.changes[0].Head, f.changes[0].Base, w.Branch)
	}
	if len(f.holds) != 1 {
		t.Fatalf("merge-holds opened = %d, want 1", len(f.holds))
	}
	return w.Branch
}

// regression: #8550
func TestGatedEvidenceDraft(t *testing.T) {
	for _, branch := range []string{"main", "refs/heads/main", "master"} {
		t.Run(branch, func(t *testing.T) {
			f, errBuf, root := gatedSetup(t)
			code := run([]string{gatedRepo, branch, "--evidence-file", gatedPath, "--root", root})
			if code != deskkit.ExitOK {
				t.Fatalf("exit = %d, want 0 (stderr %q)", code, errBuf.String())
			}
			bare := strings.TrimPrefix(branch, "refs/heads/")
			if len(f.writes) != 1 || f.writes[0].StartBranch != bare || f.writes[0].Branch == bare {
				t.Fatalf("writes = %+v, want one side write cut from %s", f.writes, bare)
			}
			side := f.writes[0].Branch
			if len(f.changes) != 1 || f.changes[0].Head != side || f.changes[0].Base != bare {
				t.Fatalf("changes = %+v, want one draft %s -> %s", f.changes, side, bare)
			}
			out := stdout.(*bytes.Buffer).String()
			if !strings.Contains(out, side) || !strings.Contains(out, "further rows") {
				t.Fatalf("stdout does not say where the rest of the run lands: %q", out)
			}
			// The reason is the missing sanction, not a forge limit (review F3/S1).
			if !strings.Contains(out, "human-gated") || strings.Contains(out, "takes no direct write") {
				t.Fatalf("stdout names a forge limit, not the missing sanction: %q", out)
			}
		})
	}
}

// regression: #8550
func TestGatedOutcomeDraft(t *testing.T) {
	f, errBuf, root := gatedSetup(t)
	line := completeFail(t, `{"ts":"2026-09-07T02:00:00Z","brief":"example-stream/14","outcome":"verify-fail","sha":"0000002"}`)
	rec := writeRepoFile(t, "record.json", line+"\n")
	code := run([]string{gatedRepo, "main", "--outcome-record", rec, "--root", root})
	if code != deskkit.ExitOK {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, errBuf.String())
	}
	assertDraftOnly(t, f)
	body := f.changes[0].Body
	if !strings.Contains(body, "human-gated") || !strings.Contains(body, "\nBrief: example-stream/14\n") {
		t.Fatalf("draft body lacks the gate reason or the brief trailer: %q", body)
	}
}

// landOnce runs one routed landing and then puts the base back as it was: the fake keeps one
// content map for every branch, and a side-branch write must not appear on main.
func landOnce(t *testing.T, f *fakeForge, errBuf *bytes.Buffer, args []string) string {
	t.Helper()
	base := maps.Clone(f.files)
	if code := run(args); code != deskkit.ExitOK {
		t.Fatalf("first run exit = %d (stderr %q)", code, errBuf.String())
	}
	f.files = base
	return assertDraftOnly(t, f)
}

// A second run of the same landing must neither rewrite the side branch nor report success
// with no change open: it opens the missing draft, and once one is open it is a noop.
// regression: #8550
func TestGatedDraftResumes(t *testing.T) {
	f, errBuf, root := gatedSetup(t)
	args := []string{gatedRepo, "main", "--evidence-file", gatedPath, "--root", root}
	side := landOnce(t, f, errBuf, args)
	f.refFiles = map[string]string{side: "row\n"}

	f.changes, f.holds = nil, nil // the first run's draft never opened
	if code := run(args); code != deskkit.ExitOK {
		t.Fatalf("resume exit = %d (stderr %q)", code, errBuf.String())
	}
	if len(f.writes) != 1 || len(f.changes) != 1 || f.changes[0].Head != side {
		t.Fatalf("resume: writes=%d changes=%+v, want no new write and the draft opened", len(f.writes), f.changes)
	}

	scriptChanges(f, false, deskkit.ChangeRef{Number: 4242, State: "OPEN", HeadRef: side})
	if code := run(args); code != deskkit.ExitOK {
		t.Fatalf("third run exit = %d (stderr %q)", code, errBuf.String())
	}
	if len(f.writes) != 1 || len(f.changes) != 1 {
		t.Fatalf("third run: writes=%d changes=%d, want a noop", len(f.writes), len(f.changes))
	}
	if out := stdout.(*bytes.Buffer).String(); !strings.Contains(out, "#4242 is open") {
		t.Fatalf("noop does not name the open change: %q", out)
	}
}

// The resume check asks by head branch: an open draft older than the recent-changes window is
// still seen, so a resumed landing does not open a second draft beside it.
// regression: #8549
func TestGatedResumeSeesOldDraft(t *testing.T) {
	f, errBuf, root := gatedSetup(t)
	args := []string{gatedRepo, "main", "--evidence-file", gatedPath, "--root", root}
	side := landOnce(t, f, errBuf, args)
	f.refFiles = map[string]string{side: "row\n"}
	f.beyondWindow = []deskkit.ChangeRef{{Number: 4243, State: "OPEN", HeadRef: side}}
	if code := run(args); code != deskkit.ExitOK {
		t.Fatalf("resume exit = %d (stderr %q)", code, errBuf.String())
	}
	if len(f.writes) != 1 || len(f.changes) != 1 {
		t.Fatalf("resume: writes=%d changes=%d, want a noop on the old open draft", len(f.writes), len(f.changes))
	}
	if out := stdout.(*bytes.Buffer).String(); !strings.Contains(out, "#4243 is open") {
		t.Fatalf("noop does not name the old open draft: %q", out)
	}
}

// A side branch somebody else authored is never turned into a draft under the verifier.
// regression: #8550
func TestGatedResumeForeignTip(t *testing.T) {
	f, errBuf, root := gatedSetup(t)
	args := []string{gatedRepo, "main", "--evidence-file", gatedPath, "--root", root}
	f.refFiles = map[string]string{landOnce(t, f, errBuf, args): "row\n"}
	f.changes = nil
	f.commitAuthorLogin = "someone-else"
	if code := run(args); code == deskkit.ExitOK {
		t.Fatal("resume on a foreign tip exit = 0, want a refusal")
	}
	if len(f.writes) != 1 || len(f.changes) != 0 {
		t.Fatalf("writes=%d changes=%d, want neither a write nor a draft", len(f.writes), len(f.changes))
	}
}

// The side lane does not come through admitLanding's branch check, so it holds its own.
// regression: #8550
func TestGatedDraftDoneBranch(t *testing.T) {
	f, errBuf, root := gatedSetup(t)
	args := []string{gatedRepo, "main", "--evidence-file", gatedPath, "--root", root}
	side := landOnce(t, f, errBuf, args)
	scriptChanges(f, false, deskkit.ChangeRef{Number: 9, State: "CLOSED", HeadRef: side})
	if code := run(args); code != deskkit.ExitRefused {
		t.Fatalf("landing on a finished side branch exit = %d, want %d", code, deskkit.ExitRefused)
	}
	if len(f.writes) != 1 || len(f.changes) != 1 {
		t.Fatalf("writes=%d changes=%d, want the second run to add neither", len(f.writes), len(f.changes))
	}
}

// regression: #8550
func TestGatedDraftDryRun(t *testing.T) {
	line := `{"ts":"2026-09-07T02:00:00Z","brief":"example-stream/14","outcome":"verify-fail","sha":"0000002"}`
	for name, shape := range map[string]func(*testing.T) []string{
		"evidence": func(*testing.T) []string { return []string{"--evidence-file", gatedPath} },
		"outcome": func(t *testing.T) []string {
			return []string{"--outcome-record", writeRepoFile(t, "record.json", completeFail(t, line)+"\n")}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, errBuf, root := gatedSetup(t)
			args := append([]string{gatedRepo, "main", "--root", root, "--dry-run"}, shape(t)...)
			if code := run(args); code != deskkit.ExitOK {
				t.Fatalf("exit = %d (stderr %q)", code, errBuf.String())
			}
			out := stdout.(*bytes.Buffer).String()
			if !strings.Contains(out, "side branch evidence/") || !strings.Contains(out, "draft") {
				t.Fatalf("plan does not name the side branch and draft: %q", out)
			}
			if f.putCalls != 0 || len(f.changes) != 0 {
				t.Fatalf("dry-run wrote: puts=%d changes=%d", f.putCalls, len(f.changes))
			}
		})
	}
}

// The shapes that need the branch already holding the Evidence have no draft route.
// regression: #8550
func TestGatedNoDraftShape(t *testing.T) {
	for name, extra := range map[string][]string{
		"flip":   {"--outcome-record", "/nonexistent/r.json", "--flip-verified"},
		"remove": {"--remove-superseded", "docs/a.json", "--superseded-by", "docs/b.json"},
	} {
		t.Run(name, func(t *testing.T) {
			f, errBuf, root := gatedSetup(t)
			code := run(append([]string{gatedRepo, "main", "--root", root}, extra...))
			if code != deskkit.ExitRefused {
				t.Fatalf("exit = %d, want %d", code, deskkit.ExitRefused)
			}
			if !strings.Contains(errBuf.String(), "no draft route") || len(f.hits) != 0 {
				t.Fatalf("want a pre-network refusal naming the missing route: %q hits=%v", errBuf.String(), f.hits)
			}
		})
	}
}

// The backstop holds for a landing shape that forgets the route: it is refused at the write,
// never landed on the gated branch.
// regression: #8550
func TestGatedBaseNeverWritten(t *testing.T) {
	f, _, _ := gatedSetup(t)
	routed := (&auditCtx{draftRoute: true}).guardBase(f)
	for _, branch := range []string{"main", "refs/heads/main", "master"} {
		_, err := routed.WriteFile(deskkit.ForgeRepo{}, deskkit.WriteFileInput{File: gatedPath, Branch: branch})
		if err == nil || !strings.Contains(err.Error(), "draft route") {
			t.Fatalf("write to %s on the draft route = %v, want a refusal", branch, err)
		}
	}
	if f.putCalls != 0 || len(f.writes) != 0 {
		t.Fatalf("a refused write reached the forge: puts=%d", f.putCalls)
	}
}
