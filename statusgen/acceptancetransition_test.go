package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitcore"
)

type transitionFixture struct {
	root, path, base, delivery, amendment, descriptor, payload, amended, history string
	forge                                                                        *rlForge
}

func transitionFixtureAt(t *testing.T, merge ...bool) transitionFixture {
	t.Helper()
	return contextFixture(t, merge, nil)
}

func contextFixture(t *testing.T, merge []bool, edit func(string, string) string) transitionFixture {
	t.Helper()
	return contextHistoryFixture(t, merge, edit, nil)
}

func contextHistoryFixture(t *testing.T, merge []bool, edit func(string, string) string, historyEdit func(string) string) transitionFixture {
	t.Helper()
	change := func(stage, body string) string {
		if edit != nil {
			return edit(stage, body)
		}
		return body
	}
	o := vfDefaults()
	o.evidence = ""
	o.verify = strings.Replace(vfVerify, "`false`", "`sh check.sh`", 1)
	if len(merge) > 1 && merge[1] {
		o.verify = strings.Replace(o.verify, "| Expect |", "| Expect | Class |", 1)
		o.verify = strings.Replace(o.verify, "|---|---|---|", "|---|---|---|---|", 1)
		o.verify = strings.Replace(o.verify, "| exit 1 |", "| exit 1 | check |", 1)
	}
	o.status = "verified"
	o.verified = "2026-08-13 human:alex"
	root, _ := vfFixture(t, o)
	path := vfBrief(root)
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	body := change("original", strings.Replace(string(raw), "schema: brief-v1", "schema: brief-v2\nversion: 1", 1))
	if e = os.WriteFile(path, []byte(body), 0644); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(root, "check.sh"), []byte("#!/bin/sh\n# Synthetic local check; the option tightens execution policy.\nexit 1\n"), 0644); e != nil {
		t.Fatal(e)
	}
	vfGit(t, root, vfMailHuman, "remote", "add", "origin", "https://github.com/"+rlRepo+".git")
	vfCommit(t, root, vfMailHuman)
	base := vfRev(t, root, "HEAD")
	// An unrelated delivery edit MUST NOT become accepted by this transition.
	body = strings.Replace(body, "| 1 | `true` | exit 0 |", "| 1 | `false` | exit 9 |", 1)
	body = strings.Replace(body, "\n\n## Evidence", "\n| 3 | `printf supplemental` | exit 0 |\n\n## Evidence", 1)
	body = change("delivery", body)
	if e = os.WriteFile(path, []byte(body), 0644); e != nil {
		t.Fatal(e)
	}
	vfCommit(t, root, vfMailWorker)
	delivery := vfRev(t, root, "HEAD")
	history := "Historical result: row 2 failed; retained for diagnosis.\n"
	body = strings.Replace(body, "## Evidence\n", "## Evidence\n"+history, 1)
	if historyEdit != nil {
		body = historyEdit(body)
	}
	if e = os.WriteFile(path, []byte(body), 0644); e != nil {
		t.Fatal(e)
	}
	vfCommit(t, root, vfMailVerifier)
	if len(merge) > 0 && merge[0] {
		vfGit(t, root, vfMailHuman, "checkout", "-q", "-b", "amendment")
	}
	body = strings.Replace(body, "`sh check.sh`", "`sh check.sh --no-pull`", 1)
	body = change("amendment", strings.Replace(body, "version: 1", "version: 2", 1))
	if e = os.WriteFile(path, []byte(body), 0644); e != nil {
		t.Fatal(e)
	}
	vfCommit(t, root, vfMailHuman)
	if len(merge) > 0 && merge[0] {
		vfGit(t, root, vfMailHuman, "checkout", "-q", "main")
		vfGit(t, root, vfMailHuman, "merge", "--no-ff", "-q", "-m", "amendment", "amendment")
	}
	amendment := vfRev(t, root, "HEAD")
	descriptor := fmt.Sprintf("Verification-Table: delivery=%s base=%s original=%s\nAcceptance-Transition: amendment=%s approval=%s", delivery, base, base, amendment, rlURL(rlRepo, rlIssue, rlComment))
	payload := fmt.Sprintf("Approve acceptance-transition v1\nrepo=%s\nbrief=%s\ndelivery=%s\nbase=%s\noriginal=%s\namendment=%s\nrows=2", rlRepo, vfBriefRel, delivery, base, base, amendment)
	login, ok := HumanLogin("alex")
	if !ok {
		t.Fatal("fixture human missing")
	}
	forge := defaultRLForge()
	forge.commentBody = rlCommentJSONWith(login, "User", rlRepo, rlIssue, payload, rlPosted, rlPosted)
	forge.issueBody = rlIssueJSON("<!-- acceptance-transition: " + vfBriefRel + " -->")
	client := forge.client(t)
	oldClient, oldOpt := transitionClient, transitionForge
	transitionClient = func() *ghClient { return client }
	transitionForge = true
	t.Cleanup(func() { transitionClient = oldClient; transitionForge = oldOpt })
	return transitionFixture{root, path, base, delivery, amendment, descriptor, payload, body, history, forge}
}

func (f transitionFixture) evidence(t *testing.T, mutate func(string) string) {
	t.Helper()
	ev := f.descriptor + "\n\n" + strings.ReplaceAll(witnessTableFor(vfRow1, strings.Replace(vfRow2, "`false`", "`sh check.sh --no-pull`", 1)), vfSHA, f.amendment) + "\n" +
		"| 3 | `printf supplemental` | author-added; execution exit=0; no acceptance credit | sha256:bbbbbbbbbbbb | 2026-08-13 | " + vfRunner + " @ " + f.amendment + " |\n\n" + vfPass + "\n"
	if mutate != nil {
		ev = mutate(ev)
	}
	body := strings.Replace(f.amended, f.history, f.history+"\n"+ev, 1)
	if e := os.WriteFile(f.path, []byte(body), 0644); e != nil {
		t.Fatal(e)
	}
	vfCommit(t, f.root, vfMailVerifier)
	resetReadMemo()
}

// regression: #3467
func TestAcceptanceTransition(t *testing.T) {
	cases := []string{"approved", "approved-merge", "approved-scp", "approved-ssh", "approved-crlf", "origin-gitlab", "origin-ghe", "origin-ssh-port", "issue-marker-missing", "issue-marker-other", "tampered-current", "changed-expect", "offline", "absent", "bot", "stale", "edited", "other-brief", "wrong-base", "wrong-original", "wrong-amendment", "missing-row", "old-witness", "supplement-credit", "original-launder", "missing-provenance", "duplicate", "fenced", "quoted", "lost-history"}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			f := transitionFixtureAt(t, name == "approved-merge")
			f.evidence(t, func(ev string) string {
				switch name {
				case "wrong-base":
					return strings.Replace(ev, "base="+f.base, "base="+f.delivery, 1)
				case "wrong-original":
					return strings.Replace(ev, "original="+f.base, "original="+f.delivery, 1)
				case "wrong-amendment":
					return strings.Replace(ev, "amendment="+f.amendment, "amendment="+f.base, 1)
				case "missing-row":
					return strings.Replace(ev, strings.ReplaceAll(vfRow1, vfSHA, f.amendment), "", 1)
				case "old-witness":
					return strings.ReplaceAll(ev, " @ "+f.amendment, " @ "+f.delivery)
				case "original-launder":
					return strings.Replace(ev, "pass exit=0", "author-added; execution exit=0; no acceptance credit", 1)
				case "supplement-credit":
					return strings.Replace(ev, "author-added; execution exit=0; no acceptance credit", "pass exit=0", 1)
				case "missing-provenance":
					return strings.Join(strings.Split(ev, "\n")[1:], "\n")
				case "fenced":
					return strings.Replace(ev, "Acceptance-Transition:", "```\nAcceptance-Transition:", 1) + "\n```"
				case "duplicate":
					return f.descriptor + "\n" + ev
				case "quoted":
					return strings.Replace(ev, "Acceptance-Transition:", "> Acceptance-Transition:", 1)
				}
				return ev
			})
			switch name {
			case "approved-scp":
				vfGit(t, f.root, vfMailHuman, "remote", "set-url", "origin", "git@github.com:"+rlRepo+".git")
			case "approved-ssh":
				vfGit(t, f.root, vfMailHuman, "remote", "set-url", "origin", "ssh://git@github.com:22/"+rlRepo+".git")
			case "approved-crlf":
				f.forge.commentBody = strings.ReplaceAll(f.forge.commentBody, `\n`, `\r\n`)
			case "origin-gitlab":
				vfGit(t, f.root, vfMailHuman, "remote", "set-url", "origin", "https://gitlab.example/"+rlRepo+".git")
			case "origin-ghe":
				vfGit(t, f.root, vfMailHuman, "remote", "set-url", "origin", "git@ghe.example:"+rlRepo+".git")
			case "origin-ssh-port":
				vfGit(t, f.root, vfMailHuman, "remote", "set-url", "origin", "ssh://git@other.example:2222/"+rlRepo+".git")
			case "issue-marker-missing":
				f.forge.issueBody = rlIssueJSON("Decision without an acceptance-transition marker.")
			case "issue-marker-other":
				f.forge.issueBody = rlIssueJSON("<!-- acceptance-transition: docs/streams/vf/brief-02-other.md -->")
			case "offline":
				transitionForge = false
			case "absent":
				f.forge.commentStatus = 404
			case "bot":
				f.forge.commentBody = rlCommentJSONWith(vfRunner, "Bot", rlRepo, rlIssue, f.payload, rlPosted, rlPosted)
			case "stale":
				f.forge.commentBody = strings.ReplaceAll(f.forge.commentBody, f.amendment, f.delivery)
			case "edited":
				f.forge.commentBody = strings.Replace(f.forge.commentBody, `"updated_at":"`+rlPosted, `"updated_at":"2026-10-01T10:00:00Z`, 1)
			case "other-brief":
				f.forge.commentBody = strings.ReplaceAll(f.forge.commentBody, vfBriefRel, "docs/streams/vf/brief-02-other.md")
			case "tampered-current", "changed-expect":
				raw, _ := os.ReadFile(f.path)
				before, after := "`sh check.sh --no-pull`", "`true`"
				if name == "changed-expect" {
					before, after = "exit 1", "exit 0"
				}
				os.WriteFile(f.path, []byte(strings.Replace(string(raw), before, after, 1)), 0644)
				vfCommit(t, f.root, vfMailHuman)
			case "lost-history":
				raw, _ := os.ReadFile(f.path)
				os.WriteFile(f.path, []byte(strings.Replace(string(raw), f.history, "", 1)), 0644)
				vfCommit(t, f.root, vfMailVerifier)
			}
			verify, evidence, e := briefSections(f.path)
			if e != nil {
				t.Fatal(e)
			}
			findings, why := closureWitnesses(verify, evidence, f.path)
			pass := why == "" && len(findings) == 3
			for _, v := range findings {
				pass = pass && closureSatisfied(v)
			}
			want := strings.HasPrefix(name, "approved")
			if pass != want {
				t.Fatalf("closure accepted=%v want=%v: %s %+v", pass, want, why, findings)
			}
			streams, _, e := loadStreams(f.root)
			if e != nil {
				t.Fatal(e)
			}
			cov := evaluateCoverage(f.root, streams, coverageOptions{Revision: f.amendment})
			if cov["vf/01"].Released != want {
				t.Fatalf("coverage: %+v", cov["vf/01"])
			}
			problems := protectedClosureProblems(streams)
			if (len(problems) == 0) != want {
				t.Fatalf("lint: %v", problems)
			}
			data, _, e := loadReconcileFoldData(f.root)
			if e != nil || len(data) != 1 {
				t.Fatalf("fold input: %v", e)
			}
			_, ok, why := foldVerified(data[0], cov)
			if ok != want {
				t.Fatalf("reconcile accepted=%v: %s", ok, why)
			}
			args := []string{"--root", f.root, "--brief", "vf/01"}
			if transitionForge {
				args = append(args, "--acceptance-forge")
			}
			code, out, diag := captureVerifyclosure(t, args)
			if (code == 0) != want {
				t.Fatalf("verifyclosure: %d %s %s", code, out, diag)
			}
			args = []string{"--check", "--brief", f.path}
			if transitionForge {
				args = append(args, "--acceptance-forge")
			}
			res, diag := captureVerifyrun(t, args)
			if (res.code == 0) != want {
				t.Fatalf("verifyrun: %d %s", res.code, diag)
			}
			readme := filepath.Join(f.root, "docs/streams/vf/README.md")
			raw, err := os.ReadFile(readme)
			if err != nil {
				t.Fatal(err)
			}
			pending := strings.Replace(string(raw), "| verified | 2026-08-13 human:alex |", "| implemented | — |", 1)
			if err = os.WriteFile(readme, []byte(pending), 0644); err != nil {
				t.Fatal(err)
			}
			// #6734: the flip needs an agreeing outcome record at the flipped revision.
			vfOutcomeCommitted(t, f.root, "verified", f.amendment, "2026-08-14T12:00:00Z")
			resetReadMemo()
			_, err = planVerifyFlip(f.root, "vf/01", f.amendment, vfRunner)
			if (err == nil) != want {
				t.Fatalf("status promotion: %v accepted=%v", err, want)
			}

		})
	}
}

// regression: #3467
func TestTransitionExecution(t *testing.T) {
	runTransitionExecution(t, transitionFixtureAt(t))
}

func runTransitionExecution(t *testing.T, f transitionFixture) {
	t.Helper()
	vfGit(t, f.root, vfMailVerifier, "config", "user.name", vfRunner)
	vfGit(t, f.root, vfMailVerifier, "config", "user.email", vfMailVerifier)
	descriptor := filepath.Join(t.TempDir(), "transition.txt")
	if err := os.WriteFile(descriptor, []byte(f.descriptor), 0600); err != nil {
		t.Fatal(err)
	}
	result, diag := captureVerifyrun(t, []string{"--brief", f.path, "--root", f.root, "--acceptance-record", descriptor, "--acceptance-forge"})
	if result.code != 0 {
		t.Fatalf("execution: %d %s", result.code, diag)
	}
	_, ev, err := briefSections(f.path)
	if err != nil {
		t.Fatal(err)
	}
	rows := parseEvidenceRows(ev)
	for id, command := range map[string]string{"1": "true", "2": "sh check.sh --no-pull", "3": "printf supplemental"} {
		got := rows[id]
		if len(got) != 1 || witnessCommandOf(got[0].Text) != command || witnessTreeOf(got[0].Text) != f.amendment {
			t.Fatalf("row %s: %+v", id, got)
		}
	}
	if !strings.Contains(rows["3"][0].Text, "author-added; execution exit=0; no acceptance credit") {
		t.Fatalf("supplemental: %s", rows["3"][0].Text)
	}
	// The runner does not create a verdict: an independent verifier inspects the
	// primary output and finalizes the retained record before closure.
	if _, why := closureWitnesses(extractSectionByPrefix(f.amended, "Verify"), ev, f.path); why == "" {
		t.Fatal("unfinished execution was accepted as a completed independent run")
	}
	// Finalize the actual runner output under the independent verifier identity.
	vfAppend(t, f.root, "\n\n"+vfPass)
	vfCommit(t, f.root, vfMailVerifier)
	resetReadMemo()
	code, out, diag := captureVerifyclosure(t, []string{"--root", f.root, "--brief", "vf/01", "--acceptance-forge"})
	if code != 0 {
		t.Fatalf("completed actual execution: %d %s %s", code, out, diag)
	}
	streams, _, err := loadStreams(f.root)
	if err != nil {
		t.Fatal(err)
	}
	cov := evaluateCoverage(f.root, streams, coverageOptions{Revision: f.amendment})
	if !cov["vf/01"].Released {
		t.Fatalf("actual execution coverage: %+v", cov["vf/01"])
	}
}

// regression: fork PRs run --lint with no roster variables (Actions does not
// pass repository variables to a fork's pull_request workflows), so the
// verifier-bound provenance read is could-not-check there, never a PROBLEM:
// reporting it would red every fork PR that touches a lint-triggering path
// over briefs it never touched. The closure verbs keep refusing.
func TestProtectedClosureProblemsUnavailableRoster(t *testing.T) {
	f := transitionFixtureAt(t)
	f.evidence(t, nil)
	streams, _, err := loadStreams(f.root)
	if err != nil {
		t.Fatal(err)
	}
	if problems := protectedClosureProblems(streams); len(problems) != 0 {
		t.Fatalf("fixture roster must pass lint: %v", problems)
	}
	scanWithRoster(t, scanExampleRoster()) // no verifier= entry
	if p := evidenceActorPolicyFromRoster(); p.Unavailable == "" {
		t.Fatal("the no-verifier roster must make the policy unavailable")
	}
	resetReadMemo()
	if problems := protectedClosureProblems(streams); len(problems) != 0 {
		t.Fatalf("unavailable roster must be could-not-check, not a PROBLEM: %v", problems)
	}
	verify, evidence, err := briefSections(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if _, why := closureWitnesses(verify, evidence, f.path); !strings.Contains(why, "no verifier role is bound") {
		t.Fatalf("the closure verb must still refuse without a bound verifier: %q", why)
	}
}

// regression: #3467
func TestTransitionCISkip(t *testing.T) {
	f := transitionFixtureAt(t, false, true)
	vfGit(t, f.root, vfMailVerifier, "config", "user.name", vfRunner)
	vfGit(t, f.root, vfMailVerifier, "config", "user.email", vfMailVerifier)
	descriptor := filepath.Join(t.TempDir(), "transition.txt")
	if err := os.WriteFile(descriptor, []byte(f.descriptor), 0600); err != nil {
		t.Fatal(err)
	}
	result, diag := captureVerifyrun(t, []string{"--brief", f.path, "--root", f.root, "--acceptance-record", descriptor, "--acceptance-forge", "--ci"})
	if result.code != 0 {
		t.Fatalf("CI execution: %d %s", result.code, diag)
	}
	_, evidence, err := briefSections(f.path)
	if err != nil || len(parseEvidenceRows(evidence)["2"]) != 0 {
		t.Fatalf("CI fabricated row 2 witness: %s %v", evidence, err)
	}
	vfAppend(t, f.root, "\n\n"+vfPass)
	vfCommit(t, f.root, vfMailVerifier)
	resetReadMemo()
	code, out, diag := captureVerifyclosure(t, []string{"--root", f.root, "--brief", "vf/01", "--acceptance-forge"})
	if code == 0 {
		t.Fatalf("CI skip conferred closure: %s %s", out, diag)
	}
	streams, _, err := loadStreams(f.root)
	if err != nil {
		t.Fatal(err)
	}
	if cov := evaluateCoverage(f.root, streams, coverageOptions{Revision: f.amendment}); cov["vf/01"].Released {
		t.Fatalf("CI skip conferred coverage: %+v", cov["vf/01"])
	}
}

// regression: #4596
func TestTransitionRootPaths(t *testing.T) {
	for _, mode := range []string{"dot", "nested", "symlink"} {
		t.Run(mode, func(t *testing.T) {
			f := transitionFixtureAt(t)
			f.evidence(t, nil)
			root := "."
			cwd := f.root
			switch mode {
			case "nested":
				cwd = filepath.Join(f.root, "docs", "streams", "vf")
				root = "../../.."
			case "symlink":
				root = filepath.Join(t.TempDir(), "checkout")
				if err := os.Symlink(f.root, root); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			}
			t.Chdir(cwd)
			streams, _, err := loadStreams(root)
			if err != nil {
				t.Fatal(err)
			}
			if problems := protectedClosureProblems(streams); len(problems) != 0 {
				t.Fatalf("relative-root lint: %v", problems)
			}
			code, out, diag := captureVerifyclosure(t, []string{"--root", root, "--brief", "vf/01", "--acceptance-forge"})
			if code != 0 {
				t.Fatalf("relative-root closure: %d %s %s", code, out, diag)
			}
		})
	}
}

// regression: #4823
func TestSnapshotApprovalContext(t *testing.T) {
	for _, mode := range []string{"approved", "offline", "absent", "bot", "edited", "foreign", "missing", "other-repo", "worktree-other"} {
		t.Run(mode, func(t *testing.T) {
			f := transitionFixtureAt(t)
			f.evidence(t, nil)
			vfGit(t, f.root, vfMailHuman, "remote", "set-url", "origin", "https://github.com:443/"+rlRepo+".git")
			switch mode {
			case "foreign":
				vfGit(t, f.root, vfMailHuman, "remote", "set-url", "origin", "https://gitlab.example/"+rlRepo+".git")
			case "missing":
				vfGit(t, f.root, vfMailHuman, "remote", "remove", "origin")
			case "other-repo":
				vfGit(t, f.root, vfMailHuman, "remote", "set-url", "origin", "https://github.com/other/project.git")
			case "absent":
				f.forge.commentStatus = 404
			case "bot":
				f.forge.commentBody = rlCommentJSONWith(vfRunner, "Bot", rlRepo, rlIssue, f.payload, rlPosted, rlPosted)
			case "edited":
				f.forge.commentBody = strings.Replace(f.forge.commentBody, `"updated_at":"`+rlPosted, `"updated_at":"2026-10-01T10:00:00Z`, 1)
			}
			head := vfRev(t, f.root, "HEAD")
			vfGit(t, f.root, vfMailHuman, "update-ref", "refs/remotes/origin/main", head)
			source := f.root
			if mode == "worktree-other" {
				// The human approval belongs to the shared-config repository. A role
				// worktree overrides that with a different effective repository.
				vfGit(t, f.root, vfMailHuman, "config", "extensions.worktreeConfig", "true")
				source = filepath.Join(t.TempDir(), "linked")
				vfGit(t, f.root, vfMailHuman, "worktree", "add", "--detach", source, head)
				vfGit(t, source, vfMailHuman, "config", "--worktree", "--add", "remote.origin.url", "")
				vfGit(t, source, vfMailHuman, "config", "--worktree", "--add", "remote.origin.url", "https://github.com/other/project.git")
			}
			snapshot := t.TempDir()
			if err := gitcore.CheckoutLocalCommit(source, snapshot, head, "refs/remotes/origin/main"); err != nil {
				t.Fatal(err)
			}
			// Offline must never invoke the approval reader, even though origin survives.
			if mode == "offline" {
				transitionForge = false
				transitionClient = func() *ghClient { t.Fatal("offline approval read"); return nil }
			}
			resetReadMemo()
			path := vfBrief(snapshot)
			verify, evidence, err := briefSections(path)
			if err != nil {
				t.Fatal(err)
			}
			findings, why := closureWitnesses(verify, evidence, path)
			accepted := why == "" && len(findings) == 3
			for _, finding := range findings {
				accepted = accepted && closureSatisfied(finding)
			}
			if accepted != (mode == "approved") {
				t.Fatalf("snapshot closure accepted=%v: %s", accepted, why)
			}
			streams, _, err := loadStreams(snapshot)
			if err != nil {
				t.Fatal(err)
			}
			if problems := protectedClosureProblems(streams); (len(problems) == 0) != (mode == "approved") {
				t.Fatalf("snapshot lint: %v", problems)
			}
		})
	}
}

// regression: #4823 C1 C2
func TestSnapshotOriginFailures(t *testing.T) {
	for _, mode := range []string{"malformed", "push-only", "multiple", "scp-ambiguous", "scp-double-at", "helper"} {
		t.Run(mode, func(t *testing.T) {
			f := transitionFixtureAt(t)
			f.evidence(t, nil)
			switch mode {
			case "scp-ambiguous", "scp-double-at", "helper":
				origin := "git:git@github.com:example-org/example-repo.git"
				if mode == "scp-double-at" {
					// Reserved synthetic user identity; retain both at-signs and the real
					// forge authority. Removing the guard still reaches the forbidden read.
					origin = "git@example.invalid@github.com:example-org/example-repo.git"
				} else if mode == "helper" {
					origin = "ext::https://github.com/" + rlRepo + ".git"
				}
				if !strings.HasSuffix(origin, rlRepo+".git") {
					t.Fatal("synthetic remote must retain the approval fixture repository")
				}
				vfGit(t, f.root, vfMailHuman, "remote", "set-url", "origin", origin)
				got, err := historyGit(f.root, "remote", "get-url", "origin").Output()
				if err != nil || strings.TrimSpace(string(got)) != origin {
					t.Fatalf("native origin control=%q err=%v", got, err)
				}
			case "malformed":
				vfGit(t, f.root, vfMailHuman, "remote", "set-url", "origin", "ssh://git@github.com:o/r.git")
			case "push-only":
				vfGit(t, f.root, vfMailHuman, "config", "--unset-all", "remote.origin.url")
				vfGit(t, f.root, vfMailHuman, "config", "remote.origin.pushurl", "https://github.com/"+rlRepo+".git")
			case "multiple":
				vfGit(t, f.root, vfMailHuman, "config", "--add", "remote.origin.url", "https://github.com/other/project.git")
			}
			head := vfRev(t, f.root, "HEAD")
			vfGit(t, f.root, vfMailHuman, "update-ref", "refs/remotes/origin/main", head)
			snapshot := t.TempDir()
			if err := gitcore.CheckoutLocalCommit(f.root, snapshot, head, "refs/remotes/origin/main"); err != nil {
				t.Fatalf("metadata blocked history: %v", err)
			}
			transitionClient = func() *ghClient { t.Fatal("unavailable authority reached approval read"); return nil }
			resetReadMemo()
			verify, evidence, err := briefSections(vfBrief(snapshot))
			if err != nil {
				t.Fatal(err)
			}
			_, why := closureWitnesses(verify, evidence, vfBrief(snapshot))
			if !strings.Contains(why, "could-not-check repository authority") {
				t.Fatalf("authority consumer did not hold: %s", why)
			}
		})
	}
}

// regression: #4823 C1
func TestSnapshotInjectedOrigin(t *testing.T) {
	for _, mode := range []string{"count", "parameters"} {
		t.Run(mode, func(t *testing.T) {
			f := transitionFixtureAt(t)
			f.evidence(t, nil)
			vfGit(t, f.root, vfMailHuman, "remote", "set-url", "origin", "https://github.com/foreign/project.git")
			head := vfRev(t, f.root, "HEAD")
			vfGit(t, f.root, vfMailHuman, "update-ref", "refs/remotes/origin/main", head)
			approved := "https://github.com/" + rlRepo + ".git"
			t.Setenv("GIT_CONFIG_COUNT", "0")
			t.Setenv("GIT_CONFIG_PARAMETERS", "")
			if mode == "count" {
				t.Setenv("GIT_CONFIG_COUNT", "2")
				t.Setenv("GIT_CONFIG_KEY_0", "remote.origin.url")
				t.Setenv("GIT_CONFIG_VALUE_0", "")
				t.Setenv("GIT_CONFIG_KEY_1", "remote.origin.url")
				t.Setenv("GIT_CONFIG_VALUE_1", approved)
			} else {
				t.Setenv("GIT_CONFIG_PARAMETERS", "'remote.origin.url=' 'remote.origin.url="+approved+"'")
			}
			snapshot := t.TempDir()
			if err := gitcore.CheckoutLocalCommit(f.root, snapshot, head, "refs/remotes/origin/main"); err != nil {
				t.Fatal(err)
			}
			// Positive control: native config injection overrides the snapshot reset,
			// so withholding metadata alone cannot protect this actual consumer.
			native, err := historyGit(snapshot, "remote", "get-url", "origin").Output()
			if err != nil || strings.TrimSpace(string(native)) != approved {
				t.Fatalf("injection control=%q %v", native, err)
			}
			transitionClient = func() *ghClient { t.Fatal("injected foreign authority reached approval reader"); return nil }
			resetReadMemo()
			verify, evidence, err := briefSections(vfBrief(snapshot))
			if err != nil {
				t.Fatal(err)
			}
			_, why := closureWitnesses(verify, evidence, vfBrief(snapshot))
			if !strings.Contains(why, "could-not-check repository authority") {
				t.Fatalf("injected authority did not hold: %s", why)
			}
		})
	}
}

// regression: #4823 C1
func TestSnapshotRewriteFallback(t *testing.T) {
	f := transitionFixtureAt(t)
	f.evidence(t, nil)
	vfGit(t, f.root, vfMailHuman, "config", "--add", "remote.origin.url", "https://github.com/foreign/project.git")
	head := vfRev(t, f.root, "HEAD")
	vfGit(t, f.root, vfMailHuman, "update-ref", "refs/remotes/origin/main", head)
	global := filepath.Join(t.TempDir(), "global")
	approved := "https://github.com/" + rlRepo + ".git"
	body := fmt.Sprintf("[url %q]\n insteadOf = origin\n", approved)
	if err := os.WriteFile(global, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_CONFIG_PARAMETERS", "")
	snapshot := t.TempDir()
	if err := gitcore.CheckoutLocalCommit(f.root, snapshot, head, "refs/remotes/origin/main"); err != nil {
		t.Fatal(err)
	}
	// A real global rewrite manufactures a foreign approval origin from the
	// native missing-remote fallback despite the destination's local reset.
	native, err := historyGit(snapshot, "remote", "get-url", "origin").Output()
	if err != nil || strings.TrimSpace(string(native)) != approved {
		t.Fatalf("rewrite control=%q %v", native, err)
	}
	transitionClient = func() *ghClient { t.Fatal("global fallback reached foreign approval reader"); return nil }
	resetReadMemo()
	verify, evidence, err := briefSections(vfBrief(snapshot))
	if err != nil {
		t.Fatal(err)
	}
	_, why := closureWitnesses(verify, evidence, vfBrief(snapshot))
	if !strings.Contains(why, "could-not-check repository authority") {
		t.Fatalf("global fallback did not hold: %s", why)
	}
}

// regression: #4823 C1 C2 C3
func TestAuthorityNeutralIncludes(t *testing.T) {
	for _, mode := range []string{"matching-ci", "nonmatch-missing", "linked", "worktree-glob", "case-insensitive", "nested", "foreign", "rewrite", "unreadable", "cycle", "depth", "globstar", "approx-foreign"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			t.Setenv("GIT_CONFIG_COUNT", "0")
			t.Setenv("GIT_CONFIG_PARAMETERS", "")
			f := transitionFixtureAt(t)
			f.evidence(t, nil)
			head := vfRev(t, f.root, "HEAD")
			vfGit(t, f.root, vfMailHuman, "update-ref", "refs/remotes/origin/main", head)
			source := f.root
			if mode == "linked" || mode == "worktree-glob" {
				source = filepath.Join(t.TempDir(), "linked")
				vfGit(t, f.root, vfMailHuman, "worktree", "add", "--detach", source, head)
			}
			adminRaw, adminErr := historyGit(source, "rev-parse", "--absolute-git-dir").Output()
			if adminErr != nil {
				t.Fatal(adminErr)
			}
			admin := strings.TrimSpace(string(adminRaw))
			file := filepath.Join(t.TempDir(), "included.config")
			const neutral = "[http \"https://github.com\"]\n extraHeader = fixture-secret\n[credential]\n helper = fixture-secret-helper\n"
			content := neutral
			condition := "gitdir:" + filepath.ToSlash(admin)
			want := true
			switch mode {
			case "nonmatch-missing":
				condition = "gitdir:" + filepath.ToSlash(filepath.Join(t.TempDir(), "absent", ".git"))
			case "worktree-glob":
				condition = "gitdir:" + filepath.ToSlash(filepath.Dir(admin)) + "/*"
			case "case-insensitive":
				condition = "gitdir/i:" + strings.ToUpper(filepath.ToSlash(admin))
			case "foreign":
				content += "[remote \"origin\"]\n url = https://github.com/foreign/project.git\n"
				want = false
			case "rewrite":
				content += "[url \"https://github.com/foreign/\"]\n insteadOf = https://github.com/\n"
				want = false
			case "nested":
				nested := filepath.Join(filepath.Dir(file), "nested.config")
				if err := os.WriteFile(nested, []byte(neutral), 0600); err != nil {
					t.Fatal(err)
				}
				content = fmt.Sprintf("[include]\n path = %q\n", filepath.ToSlash(nested))
			case "cycle":
				content += fmt.Sprintf("[include]\n path = %q\n", filepath.ToSlash(file))
				want = false
			case "depth":
				for i := 0; i < 10; i++ {
					current := filepath.Join(filepath.Dir(file), fmt.Sprintf("level-%d.config", i))
					next := filepath.Join(filepath.Dir(file), fmt.Sprintf("level-%d.config", i+1))
					body := neutral
					if i < 9 {
						body += fmt.Sprintf("[include]\n path = %q\n", filepath.ToSlash(next))
					}
					if err := os.WriteFile(current, []byte(body), 0600); err != nil {
						t.Fatal(err)
					}
				}
				content = fmt.Sprintf("[include]\n path = %q\n", filepath.ToSlash(filepath.Join(filepath.Dir(file), "level-0.config")))
				want = false
			case "unreadable":
				want = false
			case "globstar":
				condition = "gitdir:**"
			case "approx-foreign":
				// A class is not modelled, so the include is read as if it matched.
				condition = "gitdir:/example.invalid/[x]/**"
				content += "[remote \"origin\"]\n url = https://github.com/foreign/project.git\n"
				want = false
			}
			if mode == "unreadable" {
				if err := os.Mkdir(file, 0700); err != nil {
					t.Fatal(err)
				}
			} else if mode != "nonmatch-missing" {
				if err := os.WriteFile(file, []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			// A nonmatching container path in checkout-v7 must never be opened.
			vfGit(t, f.root, vfMailHuman, "config", "includeIf.gitdir:/example.invalid/container/.git.path", filepath.Join(t.TempDir(), "not-present"))
			vfGit(t, f.root, vfMailHuman, "config", "includeIf."+condition+".path", file)
			if mode == "matching-ci" || mode == "linked" || mode == "worktree-glob" || mode == "case-insensitive" || mode == "nested" || mode == "globstar" {
				raw, err := historyGit(source, "config", "--get", "http.https://github.com.extraHeader").Output()
				if err != nil || strings.TrimSpace(string(raw)) != "fixture-secret" {
					t.Fatalf("native include control=%q %v", raw, err)
				}
			}
			got, err := gitcore.OriginAuthority(source)
			if want {
				if err != nil || got != "https://github.com/"+rlRepo+".git" {
					t.Fatalf("supported include authority=%q err=%v", got, err)
				}
			} else if err == nil {
				t.Fatalf("unsupported include supplied authority=%q", got)
			}
			if !want {
				transitionClient = func() *ghClient { t.Fatal("unsupported include reached approval reader"); return nil }
			}
			resetReadMemo()
			verify, evidence, err := briefSections(vfBrief(source))
			if err != nil {
				t.Fatal(err)
			}
			findings, why := closureWitnesses(verify, evidence, vfBrief(source))
			accepted := why == "" && len(findings) == 3
			for _, finding := range findings {
				accepted = accepted && closureSatisfied(finding)
			}
			if accepted != want {
				t.Fatalf("included closure accepted=%v want=%v: %s", accepted, want, why)
			}
			if want {
				snapshot := t.TempDir()
				if err := gitcore.CheckoutLocalCommit(source, snapshot, head, "refs/remotes/origin/main"); err != nil {
					t.Fatal(err)
				}
				config, err := os.ReadFile(filepath.Join(snapshot, ".git", "config"))
				if err != nil || strings.Contains(string(config), "fixture-secret") || strings.Contains(string(config), "include") {
					t.Fatal("included credential/transport config copied")
				}
			}
		})
	}
}

// regression: #4823 C3 C4 C5
func TestGlobalIncludeApproval(t *testing.T) {
	const foreign = "[remote \"origin\"]\n url = https://github.com/foreign/project.git\n"
	for _, tc := range []struct{ name, global, content string }{
		{"home-slash", "[includeIf \"gitdir:~/.assay-fixture-absent/\"]\n path = INC\n", foreign},
		{"abs-slash", "[includeIf \"gitdir:/example.invalid/work/\"]\n path = INC\n", foreign},
		{"onbranch-other", "[includeIf \"onbranch:release/\"]\n path = INC\n", foreign},
		{"identity", "[include]\n path = INC\n", "[user]\n name = fixture\n email = fixture@example.invalid\n"},
		{"missing", "[include]\n path = MISSING\n", ""},
		{"credential-rewrite", "[url \"https://fixture-user:" + "fixture-token" + "@github.com/\"]\n insteadOf = https://github.com/\n", ""},
		{"global-extension", "[extensions]\n worktreeConfig = true\n", ""},
		{"chained-rewrite", "[url \"https://github.com/first-hop/\"]\n insteadOf = https://github.com/\n[url \"https://github.com/second-hop/\"]\n insteadOf = https://github.com/first-hop/\n", ""},
		{"symlink-home", "[includeIf \"gitdir:~/\"]\n path = INC\n", foreign},
		{"authority-include", "[include]\n path = INC\n", foreign},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			inc := filepath.Join(dir, "included.config")
			if tc.content != "" {
				if err := os.WriteFile(inc, []byte(tc.content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			global := filepath.Join(dir, "global")
			body := strings.NewReplacer("INC", filepath.ToSlash(inc), "MISSING", filepath.ToSlash(filepath.Join(dir, "absent.config"))).Replace(tc.global)
			if err := os.WriteFile(global, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			t.Setenv("GIT_CONFIG_COUNT", "0")
			t.Setenv("GIT_CONFIG_PARAMETERS", "")
			f := transitionFixtureAt(t)
			if tc.name == "symlink-home" {
				physical, err := filepath.EvalSymlinks(f.root)
				if err != nil {
					t.Fatal(err)
				}
				link := filepath.Join(dir, "home-link")
				if err := os.Symlink(filepath.Dir(physical), link); err != nil {
					t.Fatal(err)
				}
				t.Setenv("HOME", link)
				t.Setenv("PWD", "/")
			}
			f.evidence(t, nil)
			head := vfRev(t, f.root, "HEAD")
			vfGit(t, f.root, vfMailHuman, "update-ref", "refs/remotes/origin/main", head)
			// Git ignores this worktree origin unless the repository itself enables it.
			if err := os.WriteFile(filepath.Join(f.root, ".git", "config.worktree"), []byte("[remote \"origin\"]\n url =\n url = https://github.com/foreign/worktree.git\n"), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GIT_CONFIG_GLOBAL", global)
			want := tc.name != "authority-include" && tc.name != "chained-rewrite" && tc.name != "symlink-home"
			native, err := historyGit(f.root, "remote", "get-url", "--all", "origin").Output()
			if want && (err != nil || strings.Count(string(native), "\n") != 1 || !strings.Contains(string(native), "github.com/"+rlRepo+".git")) {
				t.Fatalf("native control=%q %v", native, err)
			}
			if !want {
				transitionClient = func() *ghClient { t.Fatal("authority include reached approval reader"); return nil }
			}
			snapshot := t.TempDir()
			if err := gitcore.CheckoutLocalCommit(f.root, snapshot, head, "refs/remotes/origin/main"); err != nil {
				t.Fatal(err)
			}
			for _, root := range []string{f.root, snapshot} {
				resetReadMemo()
				verify, evidence, err := briefSections(vfBrief(root))
				if err != nil {
					t.Fatal(err)
				}
				findings, why := closureWitnesses(verify, evidence, vfBrief(root))
				accepted := why == "" && len(findings) == 3
				for _, finding := range findings {
					accepted = accepted && closureSatisfied(finding)
				}
				if accepted != want {
					t.Fatalf("closure accepted=%v want=%v: %s", accepted, want, why)
				}
				if !want && root == f.root {
					// The consumer names the owner's unavailability class, never a URL.
					class := "an include may affect authority"
					if tc.name == "chained-rewrite" {
						class = "an ambient rewrite changes the origin"
					}
					if !strings.Contains(why, "could-not-check repository authority: repository origin authority is unavailable: "+class) || strings.Contains(why, "foreign") || strings.Contains(why, dir) {
						t.Fatalf("unavailability class not named safely: %s", why)
					}
				}
			}
		})
	}
}

// regression: #4823
// TestVerifierLaunchEnv pins Ruling A: the verifier lane's declared Git
// environment (GIT_CONFIG_GLOBAL at a fixed include-free file,
// GIT_CONFIG_NOSYSTEM=1) keeps an operator includeIf rewrite out of the
// authority read, so the closure reaches a verdict. The reader stays strict:
// an include carrying remote keys in the clone's own config is still refused.
func TestVerifierLaunchEnv(t *testing.T) {
	for _, tc := range []struct {
		name       string
		controlled bool
		include    bool // remote keys moved into a clone-local include.path file
		want       bool
	}{
		{"operator-env", false, false, false},
		{"controlled-inline", true, false, true},
		{"controlled-include", true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			t.Setenv("GIT_CONFIG_COUNT", "0")
			t.Setenv("GIT_CONFIG_PARAMETERS", "")
			f := transitionFixtureAt(t)
			f.evidence(t, nil)
			head := vfRev(t, f.root, "HEAD")
			vfGit(t, f.root, vfMailHuman, "update-ref", "refs/remotes/origin/main", head)
			adminRaw, err := historyGit(f.root, "rev-parse", "--absolute-git-dir").Output()
			if err != nil {
				t.Fatal(err)
			}
			admin := strings.TrimSpace(string(adminRaw))
			// A synthetic operator global: an includeIf that matches this clone and
			// rewrites the forge host. Never the host's own configuration.
			home := t.TempDir()
			rewrite := filepath.Join(home, "rewrite.config")
			if err := os.WriteFile(rewrite, []byte("[url \"https://github.com/foreign/\"]\n insteadOf = https://github.com/\n"), 0600); err != nil {
				t.Fatal(err)
			}
			operator := fmt.Sprintf("[includeIf \"gitdir:%s\"]\n path = %s\n", filepath.ToSlash(admin), filepath.ToSlash(rewrite))
			if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(operator), 0600); err != nil {
				t.Fatal(err)
			}
			if tc.include {
				// The verifier-home shape the issue reports: identity, credential and
				// remote keys carried by an include.path file in the clone config.
				id := filepath.Join(t.TempDir(), "verifier-id.cfg")
				body := "[user]\n name = fixture\n email = fixture@example.invalid\n" +
					"[remote \"origin\"]\n url = https://github.com/" + rlRepo + ".git\n"
				if err := os.WriteFile(id, []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
				vfGit(t, f.root, vfMailHuman, "config", "--unset-all", "remote.origin.url")
				vfGit(t, f.root, vfMailHuman, "config", "include.path", id)
			} else {
				// Identity written inline in the clone's own config, never via include.path.
				vfGit(t, f.root, vfMailHuman, "config", "user.name", "fixture")
			}
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
			if tc.controlled {
				t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
				t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			} else {
				os.Unsetenv("GIT_CONFIG_GLOBAL") // t.Setenv above restores it
			}
			if !tc.want {
				transitionClient = func() *ghClient { t.Fatal("authority include reached approval reader"); return nil }
			}
			resetReadMemo()
			verify, evidence, err := briefSections(vfBrief(f.root))
			if err != nil {
				t.Fatal(err)
			}
			findings, why := closureWitnesses(verify, evidence, vfBrief(f.root))
			accepted := why == "" && len(findings) == 3
			for _, finding := range findings {
				accepted = accepted && closureSatisfied(finding)
			}
			if accepted != tc.want {
				t.Fatalf("closure accepted=%v want=%v: %s", accepted, tc.want, why)
			}
			if !tc.want && !strings.Contains(why, "could-not-check repository authority: repository origin authority is unavailable: an include may affect authority") {
				t.Fatalf("refusal class not named: %s", why)
			}
		})
	}
}

// regression: #4246
func TestTransitionRelativeBrief(t *testing.T) {
	tests := []struct {
		name string
		// brief is the --brief value spelled against the row's working
		// directory; empty keeps the fixture's absolute path.
		brief string
		// rootJoin builds the row's --brief as the fixture repository's
		// root, a slash, and the brief spelling, by plain string
		// concatenation: the raw absolute form of the same spelling, with
		// .. preserved where filepath.Join would clean it away.
		rootJoin bool
		// sub runs the row from a fresh subdirectory of the fixture
		// repository instead of its root.
		sub bool
		// prepare stages the row's filesystem shape once the approving
		// evidence has landed and before the run.
		prepare func(t *testing.T, f transitionFixture)
		// wantCode is the verifyrun exit code; 0 expects acceptance.
		wantCode int
		// want is the refusal substring the run must print; empty expects
		// acceptance, so a refusal cannot hide behind a nonzero code alone.
		want string
		// record drives the row through --acceptance-record instead of
		// --check: a --check audit blames the brief's working-tree file,
		// which a symlinked brief takes out of the repository before the
		// transition's brief-path check ever runs.
		record bool
	}{
		{
			// Sanity: the absolute fixture path from the root is accepted.
			name:     "approved-abs",
			wantCode: 0,
		},
		{
			// The same file named relatively from the root must be accepted
			// with the identical repository-relative payload binding.
			name:     "approved-relative-from-root",
			brief:    vfBriefRel,
			wantCode: 0,
		},
		{
			// The same file named with .. segments from a subdirectory: the
			// outcome and the payload's brief= value must not depend on where
			// the invocation ran from.
			name:     "approved-relative-from-subdir",
			brief:    "../docs/streams/vf/brief-01-flip.md",
			sub:      true,
			wantCode: 0,
		},
		{
			// A relative path naming no file is refused before the transition
			// check: the brief cannot even be read.
			name:     "nonexistent-relative",
			brief:    "docs/streams/vf/no-such-brief.md",
			wantCode: verifyrunExitCouldNot,
			want:     "no such file or directory",
		},
		{
			// A fully approving brief copy outside the repository, addressed
			// with .. segments from a subdirectory: the provenance reads in
			// the brief's directory cannot leave the repository, so the run
			// refuses before the transition's brief-path check.
			name:  "dotdot-escape",
			brief: "../../outside-brief.md",
			sub:   true,
			prepare: func(t *testing.T, f transitionFixture) {
				briefBesideRoot(t, f)
			},
			wantCode: verifyrunExitCouldNot,
			want:     "cannot resolve HEAD as an immutable commit",
		},
		{
			// A brief path that resolves through a symlink whose target sits
			// outside the repository: the canonical path lands outside the
			// root and the transition refuses it. Pinned by its exact message,
			// so a mutant that skips the symlink resolution or the local-path
			// check turns this row red through a different refusal.
			name:   "symlink-escape",
			brief:  vfBriefRel,
			record: true,
			prepare: func(t *testing.T, f transitionFixture) {
				outside := briefBesideRoot(t, f)
				if err := os.Remove(f.path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, f.path); err != nil {
					t.Fatal(err)
				}
			},
			wantCode: verifyrunExitCouldNot,
			want:     "protected table: acceptance transition: cannot resolve brief path",
		},
		{
			// The same escape spelled absolutely: a relative spelling is the
			// working directory plus the raw spelling, uncleaned, so both
			// spellings resolve through the same symlinks and the refusal
			// must not depend on how the command named the brief.
			name:   "symlink-escape-abs",
			record: true,
			prepare: func(t *testing.T, f transitionFixture) {
				outside := briefBesideRoot(t, f)
				if err := os.Remove(f.path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, f.path); err != nil {
					t.Fatal(err)
				}
			},
			wantCode: verifyrunExitCouldNot,
			want:     "protected table: acceptance transition: cannot resolve brief path",
		},
		{
			// A relative brief that escapes through a symlinked directory
			// component followed by ..: the spelling resolves to the
			// byte-identical copy outside the repository, while lexical
			// path cleaning hides the escape and admits the in-repository
			// brief. The refusal must consult the raw spelling; the row is
			// pinned by its exact message.
			name:     "symlink-dotdot-escape",
			brief:    "docs/streams/vf/esc/../brief-01-flip.md",
			record:   true,
			prepare:  symlinkDotdotEscape,
			wantCode: verifyrunExitCouldNot,
			want:     "protected table: acceptance transition: cannot resolve brief path",
		},
		{
			// The same escape spelled absolutely: the raw form is the
			// working directory plus the relative spelling, uncleaned, so
			// the refusal cannot depend on how the command named the brief.
			name:     "symlink-dotdot-escape-abs",
			brief:    "docs/streams/vf/esc/../brief-01-flip.md",
			rootJoin: true,
			record:   true,
			prepare:  symlinkDotdotEscape,
			wantCode: verifyrunExitCouldNot,
			want:     "protected table: acceptance transition: cannot resolve brief path",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := transitionFixtureAt(t)
			f.evidence(t, nil)
			if tt.prepare != nil {
				tt.prepare(t, f)
			}
			dir := f.root
			if tt.sub {
				dir = filepath.Join(f.root, "sub")
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(dir)
			brief := tt.brief
			if tt.rootJoin {
				brief = f.root + "/" + tt.brief
			}
			if brief == "" {
				brief = f.path
			}
			var res verifyrunResult
			var out string
			if tt.record {
				// The acceptance-record driver refuses before any row runs
				// when the transition rejects the brief path, so the identity
				// it would run rows as never matters here; it is pinned to the
				// verifier the sibling execution test uses.
				vfGit(t, f.root, vfMailVerifier, "config", "user.name", vfRunner)
				vfGit(t, f.root, vfMailVerifier, "config", "user.email", vfMailVerifier)
				descriptor := filepath.Join(t.TempDir(), "transition.txt")
				if err := os.WriteFile(descriptor, []byte(f.descriptor), 0o600); err != nil {
					t.Fatal(err)
				}
				res, out = captureVerifyrunOut(t, []string{"--brief", brief, "--root", f.root, "--acceptance-record", descriptor, "--acceptance-forge"})
			} else {
				res, out = captureVerifyrunOut(t, []string{"--check", "--brief", brief, "--acceptance-forge"})
			}
			if res.code != tt.wantCode {
				t.Fatalf("verifyrun: %d, want %d (output: %s)", res.code, tt.wantCode, out)
			}
			if tt.want != "" && !strings.Contains(out, tt.want) {
				t.Fatalf("output = %q, want it to contain %q", out, tt.want)
			}
		})
	}
}

// briefBesideRoot copies the row's fully approving brief to a sibling of the
// fixture repository's root, outside the repository, and returns its path.
func briefBesideRoot(t *testing.T, f transitionFixture) string {
	t.Helper()
	outside := filepath.Join(f.root, "..", "outside-brief.md")
	raw, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(outside) })
	return outside
}

// symlinkDotdotEscape stages the symlink-dotdot-escape rows' filesystem: a
// byte-identical copy of the approving brief outside the repository, and an
// esc symlink in the brief's own directory pointing at a directory outside
// the root, so esc/../<basename> resolves physically to the outside copy.
// The symlink is excluded in the fixture repository's .git/info/exclude, so
// the untracked link cannot trip the later clean-source guard: the escape
// must reach the transition's brief-path check, not be refused for dirt
// first.
func symlinkDotdotEscape(t *testing.T, f transitionFixture) {
	t.Helper()
	out := t.TempDir()
	deep := filepath.Join(out, "deep")
	if err := os.Mkdir(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, filepath.Base(vfBriefRel)), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	escAbs := filepath.Join(filepath.Dir(f.path), "esc")
	escRel := filepath.Join(filepath.Dir(vfBriefRel), "esc")
	if err := os.Symlink(deep, escAbs); err != nil {
		t.Fatal(err)
	}
	exclude, err := os.ReadFile(filepath.Join(f.root, ".git", "info", "exclude"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.root, ".git", "info", "exclude"), append(exclude, escRel+"\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
}
