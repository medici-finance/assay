package cli

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/statusgen/tree"
)

// under is a run in a job, or on a desk, with these variables.
func (r repo) under(env []string, args ...string) (int, string) {
	r.Helper()
	var o, e bytes.Buffer
	env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "GIT_CONFIG_NOSYSTEM=1"}, env...)
	c := &Call{Ask: r.ask, Ctx: context.Background(), In: strings.NewReader(""), Out: &o, Err: &e, Env: env, Now: *r.now}
	code := c.Do(append(args, "--root", r.dir))
	return code, o.String() + e.String()
}

func (r repo) trunk() {
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.git("checkout", "-q", "-b", "work")
}

// Without the file nobody is trusted, so a desk must not call anything clean.
func TestLintWithoutARoster(t *testing.T) {
	r := newRepo(t)
	r.trunk()
	at := filepath.Join(os.Getenv("HOME"), ".config/assay/roster.env")
	if code, out := r.under(nil, "--lint"); code != Yes {
		t.Fatalf("%d %s", code, out)
	}
	if code, out := r.under(nil, "--lint", "--json"); code != Yes || !strings.Contains(out, `"pass"`) {
		t.Errorf("%d %s", code, out)
	}
	if err := os.Rename(at, at+".away"); err != nil {
		t.Fatal(err)
	}
	if code, out := r.under(nil, "--lint"); code != Refused || !strings.Contains(out, "LINT: REFUSED") || !strings.Contains(out, "there is no roster") {
		t.Errorf("no roster: %d %s", code, out)
	}
	if code, out := r.under(nil, "conform"); code != Yes {
		t.Errorf("the shape of a file is no matter of trust: %d %s", code, out)
	}
	if err := os.Mkdir(at, 0o700); err != nil { // there, and no file
		t.Fatal(err)
	}
	if code, out := r.under(nil, "--lint"); code != Refused {
		t.Errorf("a roster that does not read: %d %s", code, out)
	}
	t.Setenv("GITHUB_ACTIONS", "true")
	if code, out := r.under(nil, "--lint"); code != Yes {
		t.Errorf("in a job, which has it from variables: %d %s", code, out)
	}
}

func TestLintWithoutABase(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(repo)
		args string
		code int
	}{
		"nothing decided": {func(repo) {}, "--lint", Yes},
		"with the forge":  {func(repo) {}, "--lint --forge", Yes},
		"a finding": {func(r repo) {
			r.write("docs/streams/findings/F-slow.md", "---\nid: F-slow\ndate: 2029-12-30\ntitle: Slow\naffects: [alpha/01]\nresolved: no\nack: worker\n---\n")
		}, "--lint", No},
		"a closed brief": {func(r repo) {
			r.git("rm", "-q", "--cached", "docs/streams/alpha/records/01/import.jsonl")
			r.write("docs/streams/alpha/records/01/import.jsonl", `{"v":1,"kind":"state","brief":"alpha/01","at":"2029-12-30T00:00:00Z","by":{},"basis":"imported","state":{"to":"done"}}`+"\n")
			r.git("commit", "-q", "--amend", "-m", "start") // it is what the conversion brought
		}, "--lint", No},
		"a person's ruling": {func(r repo) {
			r.write(one, brief("01", "depends: []\ndecision-issue: 4\nruling: https://github.com/acme/app/issues/4#issuecomment-1\n"))
		}, "--lint", No},
		"a guarded brief": {func(r repo) {
			r.write(one, strings.NewReplacer("gate: model", "gate: human", "customer: no", "customer: yes").Replace(brief("01", "depends: []\ngate-why: a customer sees it\n")))
		}, "--lint", No},
		"a person signs": {func(r repo) {
			r.write(one, strings.Replace(brief("01", "depends: []\ngate-why: a customer sees it\n"), "gate: model", "gate: human", 1))
		}, "--lint", No},
		"a brief with a risk": {func(r repo) {
			r.write(one, strings.Replace(brief("01", "depends: []\n"), "customer: no", "customer: yes", 1))
		}, "--lint", No},
		"a rule about a change": {func(repo) {}, "lint register-deleted", No},
		"a rule about the tree": {func(repo) {}, "lint ref-resolves", Yes},
	} {
		r := newRepo(t)
		c.do(r)
		r.commit(worker, "more")
		code, out := r.under(nil, strings.Fields(c.args)...)
		said := strings.Contains(out, "[no-base]")
		if code != c.code || said == (name == "a rule about the tree") || c.code == No && !strings.Contains(out, "that matters for") {
			t.Errorf("%s: %d\n%s", name, code, out)
		}
		r.trunk()
		if code, out := r.under(nil, strings.Fields(c.args)...); strings.Contains(out, "[no-base]") {
			t.Errorf("%s, with a base: %d\n%s", name, code, out)
		}
	}
}

// record writes an event of alpha/01 where the tool would.
func (r repo) record(raw string) {
	r.Helper()
	e, err := fact.DecodeEvent([]byte(raw))
	if err != nil {
		r.Fatal(err)
	}
	r.write("docs/streams/alpha/records/01/"+e.FileName(), raw)
}

func TestAClosureThatNeverRan(t *testing.T) {
	r := newRepo(t)
	r.trunk()
	r.record(`{"v":1,"kind":"state","brief":"alpha/01","at":"2030-01-01T00:00:00Z","by":{"login":"worker[bot]","uid":11,"kind":"app"},"basis":"recorded","state":{"to":"done"}}`)
	r.commit(worker, "done")
	if code, out := r.under(nil, "--lint", "--all"); code != No || !strings.Contains(out, "check c1 has not been run [gate-check-not-run]") || strings.Contains(out, "PROBLEM: alpha/01 (done): could-not-check: no delivery") {
		t.Errorf("%d %s", code, out)
	}
}

func TestThePullRequestIsJudgedToo(t *testing.T) {
	r := newRepo(t)
	r.write(one, strings.NewReplacer("gate: model", "gate: human", "customer: no", "customer: yes").Replace(brief("01", "depends: []\ngate-why: a customer sees it\n")))
	r.commit(worker, "a person decides")
	r.trunk()
	dir := t.TempDir()
	event := func(name, text string) []string {
		p := filepath.Join(dir, name)
		if text != "" {
			if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return []string{"GITHUB_EVENT_NAME=pull_request", "GITHUB_EVENT_PATH=" + p}
	}
	snapshot := func(name, body string) string {
		raw, err := forge.Encode("acme/app", &tree.Forge{At: *r.now, PRs: map[int]*tree.PR{7: {Number: 7, State: "open", Body: body, Briefs: forge.Briefs(body)}}})
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	const says, quiet = `{"pull_request":{"number":7,"body":"It works.\n\nBrief: alpha/01\n"},"repository":{"full_name":"acme/app"}}`, `{"pull_request":{"number":7,"body":null},"repository":{"full_name":"acme/app"}}`
	gitlab := []string{"CI_MERGE_REQUEST_IID=7", "CI_MERGE_REQUEST_PROJECT_PATH=acme/app"}
	named, silent := snapshot("named.json", "Brief: alpha/01"), snapshot("silent.json", "It works.")
	for name, c := range map[string]struct {
		env  []string
		args string
		code int
		out  string
	}{
		"no pull request":           {nil, "--lint", Yes, "PASS"},
		"another event":             {[]string{"GITHUB_EVENT_NAME=push"}, "--lint", Yes, "PASS"},
		"it names no brief":         {event("quiet", quiet), "--lint", Yes, "PASS"},
		"it delivers the brief":     {event("says", says), "--lint", No, "gate-needs-ruling"},
		"no event":                  {event("none", ""), "--lint", No, "gate-change-unread"},
		"a broken event":            {event("broken", "{"), "--lint", No, "gate-change-unread"},
		"an event about nothing":    {event("empty", "{}"), "--lint", No, "gate-change-unread"},
		"a merge request":           {append(gitlab, "CI_MERGE_REQUEST_DESCRIPTION=Brief: alpha/01"), "--lint", No, "gate-needs-ruling"},
		"a quiet one":               {gitlab, "--lint", Yes, "PASS"},
		"one cut short":             {append(gitlab, "CI_MERGE_REQUEST_DESCRIPTION=Long", "CI_MERGE_REQUEST_DESCRIPTION_IS_TRUNCATED=true"), "--lint", No, "gate-change-unread"},
		"asked, with the forge":     {nil, "--decision-gate --pr 7 --forge-snapshot " + named, No, "REFUSED"},
		"asked, and it is silent":   {nil, "--decision-gate --pr 7 --forge-snapshot " + silent, Yes, "clean"},
		"asked about one not there": {nil, "--decision-gate --pr 8 --forge-snapshot " + silent, Unchecked, "gate-change-unread"},
		"asked, without the forge":  {nil, "--decision-gate --pr 7 --offline", Unchecked, "gate-change-unread"},
		"asked, from the event":     {event("says", says), "--decision-gate --pr 7 --offline", No, "REFUSED"},
		"edited since the event":    {event("quiet", quiet), "--decision-gate --pr 7 --forge-snapshot " + named, No, "REFUSED"},
	} {
		if code, out := r.under(c.env, strings.Fields(c.args)...); code != c.code || !strings.Contains(out, c.out) {
			t.Errorf("%s: %d, want %d with %s\n%s", name, code, c.code, c.out, out)
		}
	}
}

// Whoever reviews a change reads what a person ruled, in full, and is told to weigh it.
func TestTheReviewerReadsTheRuling(t *testing.T) {
	const at = "https://github.com/acme/app/issues/5#issuecomment-77"
	r := newRepo(t)
	r.trunk()
	r.write(one, brief("01", "depends: []\ndecision-issue: 5\nruling: "+at+"\n"))
	r.write("docs/streams/decisions/DR-a-way-to-store.md", "---\nid: DR-a-way-to-store\ndecided-by: \"human:ada\"\nruling: \""+at+"\"\n---\n")
	r.commit(worker, "link the ruling")
	jobRoster(t)
	for name, c := range map[string]struct {
		comments tree.List[tree.Comment]
		want     string
	}{
		"read": {tree.Read(tree.Comment{ID: 77, Author: fact.Actor{Login: "ada", UID: 20, Kind: "human"}, At: r.now.Add(-2 * time.Hour), Body: "alpha/01: A.\r\nThe key stays\u200b."},
			tree.Comment{ID: 78, Author: fact.Actor{Login: "ada", UID: 20, Kind: "human"}, At: r.now.Add(-time.Hour), Body: "alpha/01: sorry, no"}), "ada wrote this; read whether this carries a condition:\n  | alpha/01: A.\n  | The key stays(U+200B).\n"},
		"unread": {tree.List[tree.Comment]{}, "its text was not read here; read whether this carries a condition\n"},
	} {
		raw, err := forge.Encode("acme/app", &tree.Forge{At: *r.now, Issues: map[int]*tree.Issue{5: {Number: 5, Comments: c.comments}}})
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(t.TempDir(), "forge.json")
		if err := os.WriteFile(p, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, out := r.under(nil, "--decision-gate", "--forge-snapshot", p); !strings.Contains(out, "alpha/01 RULING "+at+" — "+c.want) {
			t.Errorf("%s:\n%s", name, out)
		} else if !strings.Contains(out, "DR-a-way-to-store RULING "+at+" — "+c.want) {
			t.Errorf("%s, of a record that comes in and that no brief cites:\n%s", name, out)
		} else if later := "alpha/01 NOTICE — ada wrote on this brief after the ruling: " + strings.Replace(at, "77", "78", 1); strings.Contains(out, later) != (name == "read") {
			t.Errorf("%s, what came later:\n%s", name, out)
		}
	}
}

// So does whoever reviews a change of a brief in the archive. One that the change leaves alone is not shown.
func TestTheReviewerReadsTheRulingOfAnArchivedBrief(t *testing.T) {
	const at = "https://github.com/acme/app/issues/5#issuecomment-77"
	r := newRepo(t)
	r.write("docs/archive/past/README.md", strings.ReplaceAll(r.read("docs/streams/alpha/README.md"), "alpha", "past"))
	old := func(n, text string) {
		r.write("docs/archive/past/brief-"+n+"-old.md", brief(n, "depends: []\ndecision-issue: 5\nruling: "+at+"\n")+text)
	}
	old("01", "")
	old("02", "")
	r.commit(worker, "an archive")
	r.trunk()
	old("01", "\nOne more line.\n")
	r.commit(worker, "change one of its briefs")
	jobRoster(t)
	_, out := r.under(nil, "--decision-gate", "--offline")
	if !strings.Contains(out, "past/01 RULING "+at) || strings.Contains(out, "past/02") {
		t.Errorf("%s", out)
	}
}

// The ruling of a design record is asked for on the forge also where the brief is in the archive.
func TestTheRulingOfAnArchivedBriefIsAskedFor(t *testing.T) {
	bin := t.TempDir()
	buildInto(t, bin)
	asked := filepath.Join(bin, "asked")
	if err := os.WriteFile(filepath.Join(bin, "deskread"), []byte("#!/bin/sh\necho \"$*\" >> \"$READS\"\nexit 6\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := newRepo(t)
	r.write("docs/archive/past/README.md", strings.ReplaceAll(r.read("docs/streams/alpha/README.md"), "alpha", "past"))
	for _, n := range []string{"01", "02"} {
		r.write("docs/archive/past/brief-"+n+"-old.md", strings.NewReplacer("gate: model", "gate: human", "customer: no", "customer: yes").Replace(
			brief(n, "depends: []\ngate-why: a customer sees it\ndesign: DR-a-way-to-store\ndecision-issue: "+strings.TrimPrefix(n, "0")+"\n")))
	}
	r.write("docs/streams/decisions/DR-a-way-to-store.md", "---\nid: DR-a-way-to-store\ndecided-by: \"human:ada\"\nruling: \"https://github.com/acme/app/issues/5#issuecomment-77\"\n---\n")
	r.commit(worker, "an archive")
	jobRoster(t)
	cmd := exec.Command(filepath.Join(bin, "statusgen"), "--root", r.dir, "--corroborate", "--ruling-record", "docs/streams/decisions/DR-a-way-to-store.md", "--ruling-brief", "past/01")
	cmd.Env = append(os.Environ(), "READS="+asked)
	out, err := cmd.CombinedOutput()
	got, _ := os.ReadFile(asked)
	if err == nil || !strings.Contains(string(out), "could not be read") {
		t.Errorf("nothing was read, and yet: %v\n%s", err, out)
	}
	if want := regexp.MustCompile(`(?m)^comments .*--issue acme/app#1 .*--issue acme/app#5\b`); !want.Match(got) || strings.Contains(string(got), "app#2") {
		t.Errorf("asked\n%s\nand said\n%s", got, out)
	}
}

// GitLab gives a job the first 2,700 characters of the merge request. The rest can name the brief.
func TestALongMergeRequestIsReadInFull(t *testing.T) {
	r := newRepo(t)
	r.write(one, strings.NewReplacer("gate: model", "gate: human", "customer: no", "customer: yes").Replace(brief("01", "depends: []\ngate-why: a customer sees it\n")))
	r.commit(worker, "a person decides")
	r.trunk()
	answer := ""
	gitlab := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch {
		case answer == "error with a body":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"iid":7,"description":"Long."}`)
		case q.URL.Path == "/elsewhere":
			t.Error("the token went to another address")
		case answer == "redirect":
			http.Redirect(w, q, "/elsewhere", http.StatusFound)
		case q.URL.Path != "/api/v4/projects/4/merge_requests/7" || q.Header.Get("JOB-TOKEN") != "job-secret" || answer == "":
			http.NotFound(w, q)
		default:
			_, _ = io.WriteString(w, answer) // the reader stops at its limit
		}
	}))
	defer gitlab.Close()
	env := []string{"CI_MERGE_REQUEST_IID=7", "CI_MERGE_REQUEST_PROJECT_PATH=acme/app", "CI_MERGE_REQUEST_DESCRIPTION=Long",
		"CI_MERGE_REQUEST_DESCRIPTION_IS_TRUNCATED=true", "CI_PROJECT_ID=9", "CI_MERGE_REQUEST_PROJECT_ID=4", "CI_JOB_TOKEN=job-secret", "CI_API_V4_URL=" + gitlab.URL + "/api/v4"}
	for name, c := range map[string]struct {
		answer string
		code   int
		out    string
	}{
		"the rest names the brief": {`{"iid":7,"description":"Long.\n\nBrief: alpha/01"}`, No, "gate-needs-ruling"},
		"it names none":            {`{"iid":7,"description":"Long."}`, Yes, "PASS"},
		"another merge request":    {`{"iid":8,"description":"Long."}`, No, "gate-change-unread"},
		"no text":                  {`{"iid":7}`, No, "gate-change-unread"},
		"too long":                 {`{"iid":7,"description":"` + strings.Repeat("x", 16<<20) + `"}`, No, "it is too long"},
		"not JSON":                 {`<html>`, No, "gate-change-unread"},
		"refused":                  {"", No, "gate-change-unread"},
		"sent elsewhere":           {"redirect", No, "gate-change-unread"},
		"an error with a body":     {"error with a body", No, "GitLab answered 500"},
	} {
		answer = c.answer
		if code, out := r.under(env, "--lint"); code != c.code || !strings.Contains(out, c.out) || strings.Contains(out, "job-secret") {
			t.Errorf("%s: %d, want %d with %s\n%s", name, code, c.code, c.out, out)
		}
	}
	answer = `{"iid":7,"description":"Long."}`
	for _, gone := range []string{"CI_API_V4_URL", "CI_MERGE_REQUEST_PROJECT_ID", "CI_JOB_TOKEN"} {
		less := slices.DeleteFunc(slices.Clone(env), func(v string) bool { return strings.HasPrefix(v, gone+"=") })
		if code, out := r.under(less, "--lint"); code != No || !strings.Contains(out, "no address or token to read the rest") {
			t.Errorf("without %s: %d\n%s", gone, code, out)
		}
	}
}
