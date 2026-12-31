package forge_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/fakes"
	"github.com/medici-finance/assay/fleet/internal/forge"
)

func run(id int, name string, app int, status, conclusion string) fakes.CheckRun {
	return fakes.CheckRun{ID: id, Name: name, App: app, Status: status, Conclusion: conclusion, URL: fmt.Sprintf("https://ci.invalid/%d", id)}
}

// What a branch of GitHub requires, and how it stands with one commit. Only what GitHub itself counts as passed is passed.
func TestRequiredChecks(t *testing.T) {
	b := newBench(t)
	need := func(names ...string) (l []fakes.Need) {
		for _, n := range names {
			l = append(l, fakes.Need{Context: n})
		}
		return l
	}
	done := func(c string) fakes.Checks {
		return fakes.Checks{Needs: need("test"), Runs: []fakes.CheckRun{run(1, "test", 5, "completed", c)}}
	}
	status := func(state string, needs, by int) fakes.Checks {
		return fakes.Checks{Needs: []fakes.Need{{Context: "sweep", App: needs}}, Statuses: []fakes.Status{{ID: 4, Context: "sweep", State: state, URL: "https://ci.invalid/s", App: by}}}
	}
	var many, manyStates fakes.Checks
	many.Needs, manyStates.Needs = need("last", "missing"), need("last", "missing")
	for i := range 230 {
		many.Runs = append(many.Runs, run(i+1, fmt.Sprint("other", i), 5, "completed", "failure"))
		manyStates.Statuses = append(manyStates.Statuses, fakes.Status{ID: i + 2, Context: fmt.Sprint("other", i), State: "failure"})
	}
	many.Runs = append(many.Runs, run(999, "last", 5, "completed", "success"))
	manyStates.Statuses = append([]fakes.Status{{ID: 1, Context: "last", State: "success"}}, manyStates.Statuses...) // the oldest comes last
	manyRules := fakes.Checks{Rules: strings.Fields(strings.Repeat("deletion ", 230)), Needs: need("test")}
	for _, c := range []struct {
		what          string
		is            fakes.Checks
		waits, failed string
	}{
		{"nothing is required", fakes.Checks{Rules: []string{"deletion", "pull_request"}, Runs: []fakes.CheckRun{run(1, "test", 5, "completed", "failure")}}, "", ""},
		{"success", done("success"), "", ""},
		{"neutral", done("neutral"), "", ""},
		{"skipped", done("skipped"), "", ""},
		{"failure", done("failure"), "", "test: failure, https://ci.invalid/1"},
		{"timed out", done("timed_out"), "", "test: timed_out, https://ci.invalid/1"},
		// These say nothing about the work: building it again would not help.
		{"cancelled", done("cancelled"), "test (cancelled)", ""},
		{"stale", done("stale"), "test (stale)", ""},
		{"wants a person", done("action_required"), "test (action_required)", ""},
		{"could not start", done("startup_failure"), "test (startup_failure)", ""},
		{"a word of tomorrow", done("splendid"), "test (splendid)", ""},
		{"done without a result", done(""), "test (no result)", ""},
		{"queued", fakes.Checks{Needs: need("test"), Runs: []fakes.CheckRun{run(1, "test", 5, "queued", "")}}, "test", ""},
		{"running", fakes.Checks{Needs: need("test"), Runs: []fakes.CheckRun{run(1, "test", 5, "in_progress", "")}}, "test", ""},
		{"never started", fakes.Checks{Needs: need("sweep", "test")}, "sweep (not started), test (not started)", ""},
		{"of another commit", fakes.Checks{Needs: need("test"), Runs: []fakes.CheckRun{{ID: 1, Name: "test", HeadSHA: commitB, Status: "completed", Conclusion: "success"}}}, "test (not started)", ""},
		{"run again: the newest counts, wherever it stands", fakes.Checks{Needs: need("test", "lint"), Runs: []fakes.CheckRun{
			run(7, "test", 5, "completed", "success"), run(3, "test", 5, "completed", "failure"), run(2, "lint", 5, "completed", "success"), run(9, "lint", 5, "in_progress", "")}}, "lint", ""},
		{"two apps, one of them asked for", fakes.Checks{Needs: []fakes.Need{{Context: "test", App: 5}}, Runs: []fakes.CheckRun{
			run(1, "test", 5, "completed", "success"), run(2, "test", 6, "completed", "failure")}}, "", ""},
		{"two apps, the wrong one passed", fakes.Checks{Needs: []fakes.Need{{Context: "test", App: 5}}, Runs: []fakes.CheckRun{run(2, "test", 6, "completed", "success")}},
			"test (only from another App than GitHub asks for)", ""},
		{"two apps, both asked for", fakes.Checks{Needs: []fakes.Need{{Context: "test", App: 5}, {Context: "test", App: 6}}, Runs: []fakes.CheckRun{
			run(1, "test", 5, "completed", "success"), run(2, "test", 6, "completed", "failure")}}, "", "test: failure, https://ci.invalid/2"},
		{"two apps, any will do: both must have passed", fakes.Checks{Needs: need("test"), Runs: []fakes.CheckRun{
			run(1, "test", 5, "completed", "failure"), run(2, "test", 6, "completed", "success")}}, "", "test: failure, https://ci.invalid/1"},
		{"status passed", status("success", 0, 0), "", ""},
		{"status pending", status("pending", 0, 0), "sweep", ""},
		{"status failed", status("failure", 0, 0), "", "sweep: failure, https://ci.invalid/s"},
		{"status without a result", status("error", 0, 0), "sweep (error)", ""},
		{"status of the App", status("success", 5, 5), "", ""},
		{"status of another App", status("success", 5, 55), "sweep (only from another App than GitHub asks for)", ""},
		{"status of a person", status("success", 5, 0), "sweep (only from another App than GitHub asks for)", ""},
		{"status: the newest counts", fakes.Checks{Needs: need("sweep"), Statuses: []fakes.Status{{ID: 1, Context: "sweep", State: "pending"}, {ID: 2, Context: "sweep", State: "success"}}}, "", ""},
		{"status: the newest counts, whoever set it", fakes.Checks{Needs: need("sweep"), Statuses: []fakes.Status{{ID: 1, Context: "sweep", State: "failure", App: 5}, {ID: 2, Context: "sweep", State: "success"}}}, "", ""},
		{"status: the newest of the App counts", fakes.Checks{Needs: []fakes.Need{{Context: "sweep", App: 5}}, Statuses: []fakes.Status{{ID: 1, Context: "sweep", State: "failure", App: 5}, {ID: 2, Context: "sweep", State: "success"}}}, "", "sweep: failure"},
		{"a status and a run of one name: both", fakes.Checks{Needs: need("test"), Runs: []fakes.CheckRun{run(1, "test", 5, "completed", "success")}, Statuses: []fakes.Status{{ID: 2, Context: "test", State: "pending"}}}, "test", ""},
		{"classic protection", fakes.Checks{Needs: []fakes.Need{{Context: "test", Classic: true}, {Context: "lint", Classic: true, App: 5}}, Runs: []fakes.CheckRun{run(1, "lint", 6, "completed", "success")}},
			"test (not started), lint (only from another App than GitHub asks for)", ""},
		{"classic protection that is not enforced", fakes.Checks{Needs: []fakes.Need{{Context: "test", Classic: true, Off: true}}}, "", ""},
		{"classic and a ruleset ask for the same", fakes.Checks{Needs: []fakes.Need{{Context: "test", Classic: true}, {Context: "test"}}}, "test (not started)", ""},
		{"classic and a ruleset", fakes.Checks{Needs: []fakes.Need{{Context: "a", Classic: true}, {Context: "b"}}, Runs: []fakes.CheckRun{run(1, "a", 1, "completed", "success"), run(2, "b", 1, "completed", "failure")}}, "", "b: failure, https://ci.invalid/2"},
		{"failed and running", fakes.Checks{Needs: need("a", "b"), Runs: []fakes.CheckRun{run(1, "a", 1, "in_progress", ""), run(2, "b", 1, "completed", "failure")}}, "a", "b: failure, https://ci.invalid/2"},
		{"many runs", many, "missing (not started)", ""},
		{"many statuses", manyStates, "missing (not started)", ""},
		{"many rules", manyRules, "test (not started)", ""},
		{"rules that nothing here can read", fakes.Checks{Rules: []string{"workflows", "code_scanning", "workflows", "required_deployments"}}, "the rule workflows (the fleet cannot tell whether it is met), the rule code_scanning (the fleet cannot tell whether it is met), the rule required_deployments (the fleet cannot tell whether it is met)", ""},
	} {
		b.fake.SetChecks(repo, c.is)
		got, err := b.forge.Required(t.Context(), repo, "main", commitA, 1)
		if err != nil || strings.Join(got.Waits, ", ") != c.waits || strings.Join(got.Failed, ", ") != c.failed || got.By != "GitHub" {
			t.Errorf("%s: waits %q, failed %q, by %q, %v", c.what, got.Waits, got.Failed, got.By, err)
		}
	}

	before := b.state().Requests["read"]
	b.fake.SetChecks(repo, fakes.Checks{})
	if _, err := b.forge.Required(t.Context(), repo, "main", commitA, 1); err != nil {
		t.Fatal(err)
	}
	if n := b.state().Requests["read"] - before; n != 2 {
		t.Errorf("%d reads where nothing is required", n)
	}
}

// What could not be read is never passed.
func TestRequiredChecksThatCannotBeRead(t *testing.T) {
	b := newBench(t)
	passed := fakes.Checks{Needs: []fakes.Need{{Context: "test"}}, Runs: []fakes.CheckRun{run(1, "test", 5, "completed", "success")}}
	for _, d := range []string{"/rules/branches/main", "/branches/main", "/check-runs", "/statuses"} {
		passed.Deny = []string{d}
		b.fake.SetChecks(repo, passed)
		if _, err := b.forge.Required(t.Context(), repo, "main", commitA, 1); err == nil || !strings.Contains(err.Error(), "403") {
			t.Errorf("%s forbidden: %v", d, err)
		}
	}
	if _, err := b.forge.Required(t.Context(), "acme/other", "main", commitA, 1); err == nil {
		t.Error("another repository was read")
	}

	good := map[string]string{
		"rules":    `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test","integration_id":5}]}}]`,
		"branches": `{"protected":false,"protection":{"enabled":false,"required_status_checks":{"enforcement_level":"off","contexts":[],"checks":[]}}}`,
		"runs":     `{"total_count":1,"check_runs":[{"id":1,"name":"test","head_sha":"` + commitA + `","status":"completed","conclusion":"success","app":{"id":5}}]}`,
		"statuses": `[]`,
	}
	kindOf := func(r *http.Request) string {
		for k, end := range map[string]string{"rules": "/rules/branches/main", "runs": "/check-runs", "statuses": "/statuses"} {
			if strings.HasSuffix(r.URL.Path, end) {
				return k
			}
		}
		return "branches"
	}
	for _, c := range []struct {
		where string
		code  int
		text  string
		ok    bool
	}{
		{"", 0, "", true},
		{"rules", 502, "", false}, {"branches", 502, "", false}, {"runs", 502, "", false}, {"statuses", 502, "", false},
		{"rules", 404, "{}", false}, {"branches", 404, "{}", false}, {"runs", 401, "{}", false},
		{"rules", 200, "<html>", false}, {"rules", 200, "{}", false}, {"rules", 200, "null", false}, {"runs", 200, "{}", false}, {"statuses", 200, "null", false},
		{"rules", 200, `[{"type":"required_status_checks"}]`, false},
		{"rules", 200, `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":""}]}}]`, false},
		{"rules", 200, `[{}]`, false},
		{"branches", 200, `{}`, false}, {"branches", 200, `{"protected":true}`, false}, {"branches", 200, `{"protected":false}`, true},
		{"runs", 200, `{"total_count":2,"check_runs":[{"id":1,"name":"test","head_sha":"` + commitA + `","status":"completed","conclusion":"success","app":{"id":5}}]}`, false}, // one is kept back
		// What a private repository without a paid plan answers: it cannot have rules, so it has none.
		{"rules", 403, `{"message":"Upgrade to GitHub Pro or make this repository public to enable this feature."}`, true},
		{"runs", 403, `{"message":"Upgrade to GitHub Pro or make this repository public to enable this feature."}`, false},
	} {
		s := newSays(t, func(r *http.Request) (int, string) {
			k := kindOf(r)
			if p := r.URL.Query().Get("page"); p != "1" && p != "" { // no more pages
				return 200, map[string]string{"runs": `{"total_count":2,"check_runs":[]}`}[k] + map[bool]string{true: "[]"}[k != "runs"]
			}
			if k == c.where {
				return c.code, c.text
			}
			return 200, good[k]
		})
		got, err := s.forge().Required(t.Context(), repo, "main", commitA, 1)
		if (err == nil) != c.ok || err == nil && len(got.Waits)+len(got.Failed) > 0 {
			t.Errorf("%s %d %s: %+v, %v", c.where, c.code, c.text, got, err)
		}
	}

	s := newSays(t, func(*http.Request) (int, string) { return 429, "" })
	var limited forge.RateLimited
	if _, err := s.forge().Required(t.Context(), repo, "main", commitA, 1); !errors.As(err, &limited) {
		t.Errorf("a pause that was asked for: %v", err)
	}
	// A list without an end is no answer.
	s = newSays(t, func(*http.Request) (int, string) {
		l := make([]map[string]any, 100)
		for i := range l {
			l[i] = map[string]any{"type": "deletion"}
		}
		out, _ := json.Marshal(l)
		return 200, string(out)
	})
	at := time.Now()
	if _, err := s.forge().Required(t.Context(), repo, "main", commitA, 1); err == nil || time.Since(at) > 20*time.Second {
		t.Errorf("an endless list: %v", err)
	}
}

// Check runs of one name and App: the newest counts, and beside it those of other workflows.
func TestRunsOfOneName(t *testing.T) {
	type one struct {
		id, suite, flow int // flow 0: a suite that is not of GitHub Actions
		end             string
		name            string // "" is test
	}
	const no, yes = "failure", "success"
	for _, c := range []struct {
		what          string
		runs          []one
		flows         int // how the list of workflow runs is answered; 0 is that nobody may ask
		waits, failed string
	}{
		{"two workflows, the older failed", []one{{1, 10, 1, no, ""}, {2, 11, 2, yes, ""}}, 200, "", "test: failure, https://ci.invalid/1"},
		{"two workflows, the older is running", []one{{1, 10, 1, "", ""}, {2, 11, 2, yes, ""}}, 200, "test", ""},
		{"two workflows, the older was cancelled", []one{{1, 10, 1, "cancelled", ""}, {2, 11, 2, yes, ""}}, 200, "test (cancelled)", ""},
		{"two workflows, both passed", []one{{1, 10, 1, yes, ""}, {2, 11, 2, yes, ""}}, 0, "", ""},
		{"two workflows, the newer failed", []one{{1, 10, 1, yes, ""}, {2, 11, 2, no, ""}}, 0, "", "test: failure, https://ci.invalid/2"},
		{"one workflow, started again by an event", []one{{1, 10, 1, no, ""}, {2, 11, 1, yes, ""}}, 200, "", ""},
		{"one workflow, cancelled and started again", []one{{1, 10, 1, "cancelled", ""}, {2, 11, 1, yes, ""}}, 200, "", ""},
		{"one workflow, run again by hand", []one{{1, 10, 1, no, ""}, {2, 10, 1, yes, ""}}, 0, "", ""},
		{"one workflow started again, then another", []one{{1, 10, 1, no, ""}, {2, 11, 1, yes, ""}, {3, 12, 2, yes, ""}}, 200, "", ""},
		{"started again and failed, then another", []one{{1, 10, 1, yes, ""}, {2, 11, 1, no, ""}, {3, 12, 2, yes, ""}}, 200, "", "test: failure, https://ci.invalid/2"},
		{"suites of no workflow", []one{{1, 10, 0, no, ""}, {2, 11, 0, yes, ""}}, 200, "", "test: failure, https://ci.invalid/1"},
		{"which workflow may not be asked", []one{{1, 10, 1, no, ""}, {2, 11, 1, yes, ""}}, 403, "test (an older run has not passed; to see whether it still counts the App needs Actions: Read-only)", ""},
		{"a job that nobody requires", []one{{1, 10, 1, no, "lint"}, {2, 11, 2, yes, "lint"}, {3, 12, 1, yes, ""}}, 0, "", ""},
	} {
		s := newSays(t, func(r *http.Request) (int, string) {
			var runs, flows []map[string]any
			for _, o := range c.runs {
				name, status := o.name, "completed"
				if name == "" {
					name = "test"
				}
				if o.end == "" {
					status = "in_progress"
				}
				runs = append(runs, map[string]any{"id": o.id, "name": name, "head_sha": commitA, "status": status, "conclusion": o.end, "html_url": fmt.Sprintf("https://ci.invalid/%d", o.id),
					"app": map[string]any{"id": 5}, "check_suite": map[string]any{"id": o.suite}})
				if o.flow != 0 {
					flows = append(flows, map[string]any{"check_suite_id": o.suite, "workflow_id": o.flow})
				}
			}
			answer := func(v any) (int, string) { b, _ := json.Marshal(v); return 200, string(b) }
			switch {
			case strings.HasSuffix(r.URL.Path, "/rules/branches/main"):
				return 200, `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"}]}}]`
			case strings.HasSuffix(r.URL.Path, "/check-runs"):
				return answer(map[string]any{"total_count": len(runs), "check_runs": runs})
			case strings.HasSuffix(r.URL.Path, "/statuses"):
				return 200, `[]`
			case strings.HasSuffix(r.URL.Path, "/actions/runs"):
				if c.flows == 0 || r.URL.Query().Get("head_sha") != commitA {
					t.Errorf("%s: asked for %s", c.what, r.URL)
				}
				if c.flows != 200 {
					return c.flows, `{}`
				}
				return answer(map[string]any{"workflow_runs": append([]map[string]any{}, flows...)})
			}
			return 200, `{"protected":false}`
		})
		got, err := s.forge().Required(t.Context(), repo, "main", commitA, 1)
		if err != nil || strings.Join(got.Waits, ", ") != c.waits || strings.Join(got.Failed, ", ") != c.failed {
			t.Errorf("%s: waits %q, failed %q, %v", c.what, got.Waits, got.Failed, err)
		}
	}
}

// GitLab has one check: the pipeline of the merge request, where the project says that it must succeed.
func TestRequiredPipeline(t *testing.T) {
	b := newBench(t)
	if err := b.fake.AsGitLab(0); err != nil {
		t.Fatal(err)
	}
	f, err := forge.New(forge.Site{Kind: forge.GitLab, API: b.url, Git: b.url, Repo: repo}, forge.StaticToken(secret))
	if err != nil {
		t.Fatal(err)
	}
	head := b.commit(b.origin, "work")
	if err := f.Push(t.Context(), b.local, repo, "x/a", head, nil); err != nil {
		t.Fatal(err)
	}
	n, err := f.OpenPR(t.Context(), repo, "x/a", "t", "")
	if err != nil {
		t.Fatal(err)
	}
	one := func(status string) fakes.Checks {
		return fakes.Checks{Pipeline: true, Heads: []*fakes.Pipeline{{Status: status, URL: "https://ci.invalid/p"}}}
	}
	skipped := one("skipped")
	skipped.Skipped = true
	old := one("success")
	old.Heads[0].SHA = b.origin
	free := one("failed")
	free.Pipeline = false
	for _, c := range []struct {
		what          string
		is            fakes.Checks
		waits, failed string
	}{
		{"not required", free, "", ""},
		{"success", one("success"), "", ""},
		{"skipped", one("skipped"), "the pipeline (skipped)", ""},
		{"skipped, which is enough", skipped, "", ""},
		{"failed", one("failed"), "", "the pipeline: failed, https://ci.invalid/p"},
		{"cancelled", one("canceled"), "the pipeline (canceled)", ""},
		{"a person must start it", one("manual"), "the pipeline (manual)", ""},
		{"running", one("running"), "the pipeline (running)", ""},
		{"none", fakes.Checks{Pipeline: true}, "the pipeline (not started)", ""},
	} {
		b.fake.SetChecks(repo, c.is)
		got, err := f.Required(t.Context(), repo, "main", head, n)
		if err != nil || strings.Join(got.Waits, ", ") != c.waits || strings.Join(got.Failed, ", ") != c.failed || got.By != "GitLab" {
			t.Errorf("%s: waits %q, failed %q, by %q, %v", c.what, got.Waits, got.Failed, got.By, err)
		}
	}
	b.fake.SetChecks(repo, one("success"))
	if got, err := f.Required(t.Context(), repo, "main", commitA, n); err != nil || strings.Join(got.Waits, "") != "the pipeline (the last one ran for another commit)" {
		t.Errorf("another commit: %+v, %v", got, err)
	}
	if _, err := f.Required(t.Context(), repo, "main", head, 0); err == nil {
		t.Error("passed without a merge request")
	}
	for _, d := range []string{"/projects/acme%2Fapp", "/merge_requests/1"} {
		c := one("success")
		c.Deny = []string{d}
		b.fake.SetChecks(repo, c)
		if _, err := f.Required(t.Context(), repo, "main", head, n); err == nil {
			t.Errorf("%s forbidden: passed", d)
		}
	}
}
