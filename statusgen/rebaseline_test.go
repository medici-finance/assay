package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The class ruling's coordinates, spelled out so these tests read no new code.
const (
	rbRulingRepo    = "medici-finance/assay"
	rbRulingIssue   = 7869
	rbRulingComment = 7703899104
)

type rbFixture struct {
	root, path, base, delivery, rebase, descriptor string
	payload, issue, ruling, link                   string
	approvalStatus, rulingStatus                   int
	reads                                          int
}

// rbFixtureAt builds base, delivery and an unbumped Verify edit. merge makes
// the edit land as a two-parent merge.
func rbFixtureAt(t *testing.T, merge bool) *rbFixture {
	t.Helper()
	o := vfDefaults()
	o.evidence = ""
	o.status = "verified"
	o.verified = "2026-08-13 human:alex"
	o.verify = "| # | Command | Expect | Class | Shell |\n|---|---|---|---|---|\n" +
		"| 1 | `true` | exit 0 | check | sh |\n| 2 | `true` | exit 0 | check | sh |\n"
	root, _ := vfFixture(t, o)
	path := vfBrief(root)
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	body := strings.Replace(string(raw), "schema: brief-v1", "schema: brief-v2\nversion: 1", 1)
	f := &rbFixture{root: root, path: path}
	f.write(t, body)
	vfGit(t, root, vfMailHuman, "remote", "add", "origin", "https://github.com/"+rlRepo+".git")
	vfCommit(t, root, vfMailHuman)
	f.base = vfRev(t, root, "HEAD")
	body = strings.Replace(body, "## Evidence\n", "## Evidence\nHistorical result retained.\n", 1)
	f.write(t, body)
	vfCommit(t, root, vfMailVerifier)
	f.delivery = vfRev(t, root, "HEAD")
	if merge {
		vfGit(t, root, vfMailHuman, "checkout", "-q", "-b", "edit")
	}
	f.write(t, strings.Replace(body, "| 2 | `true` |", "| 2 | `true && true` |", 1))
	vfCommit(t, root, vfMailHuman)
	if merge {
		vfGit(t, root, vfMailHuman, "checkout", "-q", "main")
		vfGit(t, root, vfMailHuman, "merge", "--no-ff", "-q", "-m", "edit", "edit")
	}
	f.rebase = vfRev(t, root, "HEAD")
	f.descriptor = fmt.Sprintf("Verification-Table: delivery=%s base=%s original=%s\nRe-Baseline: commit=%s approval=%s", f.delivery, f.base, f.base, f.rebase, rlURL(rlRepo, rlIssue, rlComment))
	f.payload = fmt.Sprintf("Approve acceptance-rebaseline v1\nrepo=%s\nbrief=%s\ndelivery=%s\nbase=%s\noriginal=%s\nrebaseline=%s\nruling=https://github.com/%s/issues/%d#issuecomment-%d", rlRepo, vfBriefRel, f.delivery, f.base, f.base, f.rebase, rbRulingRepo, rbRulingIssue, rbRulingComment)
	f.issue = rlIssueJSON("<!-- acceptance-rebaseline: " + vfBriefRel + " -->")
	login, _ := HumanLogin("alex")
	f.ruling = rbRulingJSON(login, "User", rlPosted)
	f.bind(t)
	return f
}

func rbRulingJSON(login, typ, updated string) string {
	return fmt.Sprintf(`{"id":%d,"user":{"login":%q,"type":%q},"issue_url":"https://api.github.com/repos/%s/issues/%d","html_url":"https://github.com/%s/issues/%d#issuecomment-%d","body":"Ruling A.","created_at":%q,"updated_at":%q}`,
		rbRulingComment, login, typ, rbRulingRepo, rbRulingIssue, rbRulingRepo, rbRulingIssue, rbRulingComment, rlPosted, updated)
}

func (f *rbFixture) write(t *testing.T, body string) {
	t.Helper()
	if e := os.WriteFile(f.path, []byte(body), 0644); e != nil {
		t.Fatal(e)
	}
	resetReadMemo()
}

func (f *rbFixture) bind(t *testing.T) {
	t.Helper()
	oldClient, oldForge := transitionClient, transitionForge
	login, _ := HumanLogin("alex")
	transitionClient = func() *ghClient {
		return &ghClient{base: "https://api.github.com", token: "fixture", doer: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			f.reads++
			body, status := f.issue, http.StatusOK
			switch {
			case strings.HasSuffix(r.URL.Path, fmt.Sprintf("/comments/%d", rbRulingComment)):
				body = f.ruling
				if f.rulingStatus != 0 {
					status = f.rulingStatus
				}
			case f.link != "" && strings.HasSuffix(r.URL.Path, fmt.Sprintf("/comments/%d", rlComment+1)):
				body = rlCommentJSONWith(login, "User", rlRepo, rlIssue, f.link, rlPosted, rlPosted)
			case strings.HasSuffix(r.URL.Path, fmt.Sprintf("/comments/%d", rlComment)):
				body = rlCommentJSONWith(login, "User", rlRepo, rlIssue, f.payload, rlPosted, rlPosted)
				if f.approvalStatus != 0 {
					status = f.approvalStatus
				}
			}
			return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
		})}}
	}
	transitionForge = true
	t.Cleanup(func() { transitionClient, transitionForge = oldClient, oldForge })
}

func (f *rbFixture) plan(t *testing.T) (protectedPlan, string) {
	t.Helper()
	resetReadMemo()
	verify, evidence, e := briefSections(f.path)
	if e != nil {
		t.Fatal(e)
	}
	return protectedAcceptanceFor(verify, evidence, f.descriptor, f.path)
}

// regression: #8881
func TestRebaselineAdmitted(t *testing.T) {
	for _, merge := range []bool{false, true} {
		t.Run(fmt.Sprint("merge=", merge), func(t *testing.T) {
			f := rbFixtureAt(t, merge)
			p, why := f.plan(t)
			if why != "" {
				t.Fatal(why)
			}
			rows := briefVerifyRows(p.Verify)
			if len(rows) != 2 || rows[1].Command != "true && true" || p.Original != f.rebase || len(p.Added) != 0 {
				t.Fatalf("owed table is not the re-baselined table: %+v", p)
			}
			if f.reads != 3 {
				t.Fatalf("approval, its issue and the class ruling must each be read: %d", f.reads)
			}
			// The same coordinates without the Re-Baseline line still owe the
			// pre-edit table and refuse the edited one.
			f.descriptor = strings.Split(f.descriptor, "\n")[0]
			if _, why := f.plan(t); !strings.Contains(why, "differs from immutable delivery") {
				t.Fatalf("plain coordinates changed: %q", why)
			}
		})
	}
}

// regression: #8881
func TestRebaselineUnnamedBrief(t *testing.T) {
	for name, mutate := range map[string]func(*rbFixture){
		"issue-marker-other": func(f *rbFixture) {
			f.issue = rlIssueJSON("<!-- acceptance-rebaseline: docs/streams/vf/brief-02-other.md -->")
		},
		"issue-transition-marker": func(f *rbFixture) {
			f.issue = rlIssueJSON("<!-- acceptance-transition: " + vfBriefRel + " -->")
		},
		"payload-other-brief": func(f *rbFixture) {
			f.payload = strings.Replace(f.payload, vfBriefRel, "docs/streams/vf/brief-02-other.md", 1)
		},
		"payload-other-commit": func(f *rbFixture) {
			f.payload = strings.Replace(f.payload, "rebaseline="+f.rebase, "rebaseline="+f.delivery, 1)
		},
		"payload-other-ruling": func(f *rbFixture) {
			f.payload = strings.Replace(f.payload, "issuecomment-7703899104", "issuecomment-7450466206", 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := rbFixtureAt(t, false)
			mutate(f)
			if _, why := f.plan(t); !strings.Contains(why, "re-baseline: ") || !strings.Contains(why, "approval") {
				t.Fatalf("unnamed brief admitted: %q", why)
			}
		})
	}
}

// regression: #8881
func TestRebaselineEditedRuling(t *testing.T) {
	login, _ := HumanLogin("alex")
	for name, tc := range map[string]struct {
		mutate func(*rbFixture)
		want   string
	}{
		"ruling-edited":   {func(f *rbFixture) { f.ruling = rbRulingJSON(login, "User", "2026-12-15T00:00:00Z") }, "class ruling comment was edited"},
		"ruling-missing":  {func(f *rbFixture) { f.rulingStatus = 404 }, "class ruling comment is deleted"},
		"ruling-bot":      {func(f *rbFixture) { f.ruling = rbRulingJSON("assay-desk-app[bot]", "Bot", rlPosted) }, "not written by a personal account"},
		"ruling-unmapped": {func(f *rbFixture) { f.ruling = rbRulingJSON("example-stranger", "User", rlPosted) }, "not written by the mapped human"},
		"approval-edited": {func(f *rbFixture) {
			f.payload = f.payload + "\n"
			f.approvalStatus = 0
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			f := rbFixtureAt(t, false)
			tc.mutate(f)
			if name == "approval-edited" {
				// The approval comment itself edited after posting.
				old := transitionClient
				transitionClient = func() *ghClient {
					c := old()
					inner := c.doer
					c.doer = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
						resp, err := inner.Do(r)
						if err == nil && strings.HasSuffix(r.URL.Path, fmt.Sprintf("/comments/%d", rlComment)) {
							b, _ := io.ReadAll(resp.Body)
							resp.Body = io.NopCloser(strings.NewReader(strings.Replace(string(b), `"updated_at":"`+rlPosted, `"updated_at":"2026-10-01T10:00:00Z`, 1)))
						}
						return resp, err
					})}
					return c
				}
				tc.want = "edited after it was posted"
			}
			if _, why := f.plan(t); !strings.Contains(why, "re-baseline: ") || !strings.Contains(why, tc.want) {
				t.Fatalf("wanted %q, got %q", tc.want, why)
			}
		})
	}
}

// regression: #8881
func TestRebaselineStructural(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(*rbFixture, *testing.T)
		want string
	}{
		"alone": {func(f *rbFixture, _ *testing.T) {
			f.descriptor = strings.Split(f.descriptor, "\n")[1]
		}, "requires immutable delivery provenance"},
		"bumped": {func(f *rbFixture, t *testing.T) {
			raw, _ := os.ReadFile(f.path)
			f.write(t, strings.Replace(string(raw), "version: 1", "version: 2", 1))
			vfCommit(t, f.root, vfMailHuman)
			bumped := vfRev(t, f.root, "HEAD")
			f.descriptor = strings.Replace(f.descriptor, "commit="+f.rebase, "commit="+bumped, 1)
		}, "version changed"},
		"not-an-edit": {func(f *rbFixture, _ *testing.T) {
			f.descriptor = strings.Replace(f.descriptor, "commit="+f.rebase, "commit="+f.delivery, 1)
		}, "must follow the delivery"},
		"later-edit": {func(f *rbFixture, t *testing.T) {
			raw, _ := os.ReadFile(f.path)
			f.write(t, strings.Replace(string(raw), "| 1 | `true` |", "| 1 | `true; true` |", 1))
			vfCommit(t, f.root, vfMailHuman)
		}, "differs from the re-baselined delivery"},
		"duplicate": {func(f *rbFixture, _ *testing.T) {
			f.descriptor += "\n" + strings.Split(f.descriptor, "\n")[1]
		}, "one literal live Re-Baseline line"},
	} {
		t.Run(name, func(t *testing.T) {
			f := rbFixtureAt(t, false)
			tc.edit(f, t)
			f.reads = 0
			if _, why := f.plan(t); !strings.Contains(why, tc.want) {
				t.Fatalf("wanted %q, got %q", tc.want, why)
			}
			if f.reads != 0 {
				t.Fatal("a structural refusal read the forge")
			}
		})
	}
}

// regression: #8881
func TestRebaselineExecution(t *testing.T) {
	f := rbFixtureAt(t, false)
	vfGit(t, f.root, vfMailVerifier, "config", "user.name", vfRunner)
	vfGit(t, f.root, vfMailVerifier, "config", "user.email", vfMailVerifier)
	record := filepath.Join(t.TempDir(), "record.txt")
	if err := os.WriteFile(record, []byte(f.descriptor), 0600); err != nil {
		t.Fatal(err)
	}
	result, diag := captureVerifyrun(t, []string{"--root", f.root, "--brief", f.path, "--acceptance-record", record, "--acceptance-forge"})
	if result.code != 0 {
		t.Fatalf("execution %d %s", result.code, diag)
	}
	_, ev, _ := briefSections(f.path)
	if rows := parseEvidenceRows(ev); witnessCommandOf(rows["2"][0].Text) != "true && true" || !strings.Contains(ev, "Re-Baseline: commit="+f.rebase) {
		t.Fatalf("re-baselined execution %s", ev)
	}
	vfAppend(t, f.root, "\n\n"+vfPass)
	vfCommit(t, f.root, vfMailVerifier)
	resetReadMemo()
	streams, _, e := loadStreams(f.root)
	if e != nil {
		t.Fatal(e)
	}
	if problems := protectedClosureProblems(streams); len(problems) != 0 {
		t.Fatalf("fresh closure %v", problems)
	}
	// A witness older than the re-baselining commit ran another table: refuse.
	raw, _ := os.ReadFile(f.path)
	if err := os.WriteFile(f.path, []byte(strings.ReplaceAll(string(raw), " @ "+f.rebase, " @ "+f.delivery)), 0644); err != nil {
		t.Fatal(err)
	}
	vfCommit(t, f.root, vfMailVerifier)
	resetReadMemo()
	streams, _, _ = loadStreams(f.root)
	if problems := protectedClosureProblems(streams); len(problems) == 0 || !strings.Contains(strings.Join(problems, "\n"), "fresh witness") {
		t.Fatalf("stale witness credited: %v", problems)
	}
}

// regression: #8881
func TestRebaselineThenTransition(t *testing.T) {
	// Mixed history: an unbumped edit re-baselined, then a bumped amendment
	// approved as link 1 of a chain that starts at the re-baselining commit.
	f := rbFixtureAt(t, false)
	raw, _ := os.ReadFile(f.path)
	body := strings.Replace(string(raw), "version: 1", "version: 2", 1)
	f.write(t, strings.Replace(body, "| 1 | `true` |", "| 1 | `true; true` |", 1))
	vfCommit(t, f.root, vfMailHuman)
	amendment := vfRev(t, f.root, "HEAD")
	f.issue = rlIssueJSON("<!-- acceptance-rebaseline: " + vfBriefRel + " -->\n<!-- acceptance-transition: " + vfBriefRel + " -->")
	f.link = fmt.Sprintf("Approve acceptance-transition v2\nrepo=%s\nbrief=%s\ndelivery=%s\nbase=%s\noriginal=%s\nlink=1\npredecessor=%s\namendment=%s\nrows=1:Command", rlRepo, vfBriefRel, f.rebase, f.base, f.base, f.rebase, amendment)
	f.descriptor += fmt.Sprintf("\nAcceptance-Transition: link=1 amendment=%s approval=%s", amendment, rlURL(rlRepo, rlIssue, rlComment+1))
	if transition, why := acceptanceRecordKind(f.descriptor); why != "" || !transition {
		t.Fatalf("mixed record kind %v %q", transition, why)
	}
	p, why := f.plan(t)
	if why != "" {
		t.Fatal(why)
	}
	rows := briefVerifyRows(p.Verify)
	if rows[0].Command != "true; true" || rows[1].Command != "true && true" || p.Original != f.rebase || p.Revisions["1"] != amendment || p.Changes != "1=Command" {
		t.Fatalf("mixed plan %+v", p)
	}
	// Without the re-baseline the chain would start at the delivery and the
	// unbumped edit stays unaccounted.
	lines := strings.Split(f.descriptor, "\n")
	f.descriptor = lines[0] + "\n" + lines[2]
	if _, why := f.plan(t); why == "" {
		t.Fatal("chain without the re-baseline admitted the unbumped edit")
	}
}

// regression: #8881
// TestRebaselineNoReturn: after a re-baseline, the table before it is no
// longer an accepted state. The planner refuses a brief whose table returned
// to the delivered one, and the Verify-edit guard's walk (#8876) starts at the
// re-baselining commit, so its first accepted state is the re-baselined table
// and the delivered table is not reachable from it.
func TestRebaselineNoReturn(t *testing.T) {
	for _, merge := range []bool{false, true} {
		t.Run(fmt.Sprint("merge", merge), func(t *testing.T) {
			f := rbFixtureAt(t, merge)
			raw, err := os.ReadFile(f.path)
			if err != nil {
				t.Fatal(err)
			}
			fps := strings.Fields(gitOutT(t, f.root, "rev-list", "--first-parent", "--reverse", "HEAD"))
			delivery, rebase := slices.Index(fps, f.delivery), slices.Index(fps, f.rebase)
			if delivery < 0 || rebase <= delivery {
				t.Fatalf("fixture history %v", fps)
			}
			withLine := strings.Replace(string(raw), "Historical result retained.\n", "Historical result retained.\n\n"+f.descriptor+"\n", 1)
			start, why := rebaselineHistoryStart(fps, delivery, []byte(withLine))
			if why != "" || start != rebase {
				t.Fatalf("guard walk starts at %d (%q), want the re-baselining commit %d", start, why, rebase)
			}
			at := func(c string) string {
				v, _ := briefSectionsOf(gitOutT(t, f.root, "show", c+":"+vfBriefRel))
				return v
			}
			if first := at(fps[start]); first == at(f.delivery) || !strings.Contains(first, "true && true") {
				t.Fatalf("the guard's first accepted state is still the delivered table:\n%s", first)
			}
			if start, why := rebaselineHistoryStart(fps, delivery, raw); why != "" || start != delivery {
				t.Fatalf("without a line the walk starts at the delivery: %d %q", start, why)
			}
			stray := strings.Replace(withLine, "commit="+f.rebase, "commit="+f.base, 1)
			if start, why := rebaselineHistoryStart(fps, delivery, []byte(stray)); start != -1 || !strings.Contains(why, "not on the first-parent history after the delivery") {
				t.Fatalf("a re-baseline before the delivery was followed: %d %q", start, why)
			}
			// A brief verified twice carries the line once per run (F1): the
			// same coordinates repeated are one mark; lines that disagree fail
			// closed.
			line := strings.SplitN(f.descriptor, "\n", 2)[1]
			twice := strings.Replace(withLine, f.descriptor, f.descriptor+"\n\n"+line, 1)
			if start, why := rebaselineHistoryStart(fps, delivery, []byte(twice)); why != "" || start != rebase {
				t.Fatalf("a repeated identical line was not followed: %d %q", start, why)
			}
			disagree := strings.Replace(withLine, f.descriptor, f.descriptor+"\n\n"+strings.Replace(line, "commit="+f.rebase, "commit="+f.delivery, 1), 1)
			if start, why := rebaselineHistoryStart(fps, delivery, []byte(disagree)); start != -1 || !strings.Contains(why, "different commits") {
				t.Fatalf("disagreeing lines were followed: %d %q", start, why)
			}

			// The planner: the table returned to the delivered one refuses.
			f.write(t, strings.Replace(string(raw), "| 2 | `true && true` |", "| 2 | `true` |", 1))
			vfCommit(t, f.root, vfMailHuman)
			if _, why := f.plan(t); !strings.Contains(why, "differs from the re-baselined delivery") {
				t.Fatalf("a return to the pre-re-baseline table was admitted: %q", why)
			}
		})
	}
}

// rbGuardBase lands line in the brief's Evidence (a descriptor pull request
// leaves the Verify section unchanged), then an unlinked edit of row 2 on
// main, and points the Verify-edit guard at that base.
func rbGuardBase(t *testing.T, f *rbFixture, line string) string {
	t.Helper()
	raw, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Replace(string(raw), "Historical result retained.\n", "Historical result retained.\n\n"+line+"\n", 1)
	f.write(t, body)
	vfCommit(t, f.root, vfMailVerifier)
	f.write(t, strings.Replace(body, "| 2 | `true && true` |", "| 2 | `true || true` |", 1))
	vfCommit(t, f.root, vfMailHuman)
	vePR(t, f.root, vfRev(t, f.root, "HEAD"), "")
	return body
}

// rbGuardHead commits body as the pull request's head.
func rbGuardHead(t *testing.T, f *rbFixture, body string) {
	t.Helper()
	f.write(t, body)
	vfCommit(t, f.root, vfMailWorker)
}

// regression: #8881
func TestRebaselineGuardWalk(t *testing.T) {
	const rebased, delivered = "| 2 | `true && true` |", "| 2 | `true` |"
	for _, merge := range []bool{false, true} {
		t.Run(fmt.Sprint("merge=", merge), func(t *testing.T) {
			f := rbFixtureAt(t, merge)
			body := rbGuardBase(t, f, f.descriptor)
			rbGuardHead(t, f, strings.Replace(body, rebased, delivered, 1))
			if got := verifyEditGuardProblems(f.root); len(got) != 1 || !strings.Contains(got[0], "without an acceptance transition") {
				t.Fatalf("a return to the pre-re-baseline table must be refused, got %q", got)
			}
			rbGuardHead(t, f, body)
			if got := verifyEditGuardProblems(f.root); len(got) != 0 {
				t.Fatalf("a return to the re-baselined table must pass, got %q", got)
			}
		})
	}
	t.Run("off-history", func(t *testing.T) {
		f := rbFixtureAt(t, false)
		body := rbGuardBase(t, f, strings.Replace(f.descriptor, "commit="+f.rebase, "commit="+strings.Repeat("deadbeef", 5), 1))
		for _, table := range []string{rebased, delivered} {
			rbGuardHead(t, f, strings.Replace(body, rebased, table, 1))
			if got := verifyEditGuardProblems(f.root); len(got) != 1 {
				t.Fatalf("a Re-Baseline line off the first-parent history must fail closed (%s), got %q", table, got)
			}
		}
	})
}

// rbGuardReturns judges two pull requests against the guard base already set:
// a return to the pre-re-baseline (delivered) table must be refused and a
// return to the re-baselined table must pass.
func rbGuardReturns(t *testing.T, f *rbFixture, body string) {
	t.Helper()
	const rebased, delivered = "| 2 | `true && true` |", "| 2 | `true` |"
	rbGuardHead(t, f, strings.Replace(body, rebased, delivered, 1))
	if got := verifyEditGuardProblems(f.root); len(got) != 1 || !strings.Contains(got[0], "without an acceptance transition") {
		t.Fatalf("a return to the pre-re-baseline table must be refused, got %q", got)
	}
	rbGuardHead(t, f, body)
	if got := verifyEditGuardProblems(f.root); len(got) != 0 {
		t.Fatalf("a return to the re-baselined table must pass, got %q", got)
	}
}

// regression: #8881
// TestRebaselineGuardRepeat: the guard keeps the re-baselined anchor for a
// brief whose Evidence re-records the line on every run (verified twice) and
// for a brief archived to done/ after its re-baselining commit.
func TestRebaselineGuardRepeat(t *testing.T) {
	t.Run("verified-twice", func(t *testing.T) {
		f := rbFixtureAt(t, false)
		rbGuardReturns(t, f, rbGuardBase(t, f, f.descriptor+"\n\n"+f.descriptor))
	})
	t.Run("archived", func(t *testing.T) {
		f := rbFixtureAt(t, false)
		raw, err := os.ReadFile(f.path)
		if err != nil {
			t.Fatal(err)
		}
		body := strings.Replace(string(raw), "Historical result retained.\n", "Historical result retained.\n\n"+f.descriptor+"\n", 1)
		f.write(t, body)
		vfCommit(t, f.root, vfMailVerifier)
		const dst = "docs/streams/vf/done/brief-01-flip.md"
		veArchive(t, f.root, dst, nil)
		f.path = filepath.Join(f.root, filepath.FromSlash(dst))
		f.write(t, strings.Replace(body, "| 2 | `true && true` |", "| 2 | `true || true` |", 1))
		vfCommit(t, f.root, vfMailHuman)
		vePR(t, f.root, vfRev(t, f.root, "HEAD"), "")
		rbGuardReturns(t, f, body)
	})
}
