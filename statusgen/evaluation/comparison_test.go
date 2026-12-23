package evaluation

import (
	"strings"
	"testing"
	"time"
)

// regression: #9527. These are rechecked reader inputs, never row approval.
func TestComparisonReader(t *testing.T) {
	for _, marked := range []bool{false, true} {
		for _, kind := range []string{"preservation", "delivery-range"} {
			parent := BaseMatch
			row, fault, reason := "3", "embedded import", "forbidden engine"
			if kind == "delivery-range" {
				parent = BaseParentRefusal
				row, fault, reason = "6", "journal route", "required route missing"
			}
			s := ComparisonSubject{
				Repo: "example/repo", Brief: "graph-execution/41", Row: row, Version: 1, Marked: marked,
				Kind: kind, Fault: fault, Assertion: reason, Ruling: "design",
				Parent: strings.Repeat("1", 40), Delivery: strings.Repeat("2", 40),
				Source: strings.Repeat("3", 40), FaultMerge: strings.Repeat("4", 40),
				CheckDigest: sha256Hex([]byte("check+expect")), RunnerDigest: sha256Hex([]byte("runner")),
				CleanDigest: sha256Hex([]byte("clean")), FaultDigest: sha256Hex([]byte(fault)),
			}
			at := time.Unix(100, 0)
			authority := ComparisonAuthority{
				Policy: "1b", Reviewed: s, Approved: s, MergedAt: at, ApprovedAt: at.Add(time.Second),
				IndependentReview: true, MappedHuman: true, Approval: "row approval",
			}
			run := func(id, tier string) ComparisonRun {
				r := ComparisonRun{Subject: s, Approval: authority.Approval, AdmittedAt: at.Add(2 * time.Second),
					Verifier: ControlAdmission{Run: id, Issue: "issue-" + id, Source: s.Source, Model: "model-" + id, Tier: tier},
				}
				for i := range r.Steps {
					output := []byte("fixture " + id + string(rune('a'+i)))
					step := ComparisonStep{InputDigest: s.CleanDigest, Result: BaseMatch, RetainedOutput: output, OutputDigest: sha256Hex(output)}
					if i == 1 {
						step.InputDigest = s.FaultDigest
						step.Result = BaseMismatch
						step.Reason = s.Assertion
					}
					r.Steps[i] = step
				}
				return r
			}
			pair := [2]ComparisonRun{run("a", "strong"), run("b", "any")}
			if why := ComparisonProblem(s, parent, BaseMatch, authority, pair[:]); why != "" {
				t.Fatal(kind, marked, why)
			}
			reject := func(name string, p, d BaseObservation, a ComparisonAuthority, r []ComparisonRun) {
				t.Helper()
				if ComparisonProblem(s, p, d, a, r) == "" {
					t.Errorf("%s marked=%t accepted %s", kind, marked, name)
				}
			}
			reject("missing history", BaseUnavailable, BaseMatch, authority, pair[:])
			reject("failed delivery", parent, BaseMismatch, authority, pair[:])
			reject("one run", parent, BaseMatch, authority, pair[:1])
			for name, mutate := range map[string]func(*ComparisonAuthority){
				"no ruling":             func(a *ComparisonAuthority) { a.Policy = "" },
				"option 2":              func(a *ComparisonAuthority) { a.Policy = "2" },
				"stale review":          func(a *ComparisonAuthority) { a.IndependentReview = false },
				"missing merge":         func(a *ComparisonAuthority) { a.MergedAt = time.Time{} },
				"unmapped":              func(a *ComparisonAuthority) { a.MappedHuman = false },
				"edited":                func(a *ComparisonAuthority) { a.Edited = true },
				"wrong row":             func(a *ComparisonAuthority) { a.Approved.Row = "11a" },
				"wrong table":           func(a *ComparisonAuthority) { a.Approved.Marked = !marked },
				"substitute fault":      func(a *ComparisonAuthority) { a.Reviewed.Fault = "other" },
				"approval before merge": func(a *ComparisonAuthority) { a.ApprovedAt = at },
			} {
				a := authority
				mutate(&a)
				reject(name, parent, BaseMatch, a, pair[:])
			}
			for name, mutate := range map[string]func(*ComparisonRun){
				"stale ruling":     func(r *ComparisonRun) { r.Approval = "previous" },
				"premature":        func(r *ComparisonRun) { r.AdmittedAt = authority.ApprovedAt },
				"replayed":         func(r *ComparisonRun) { r.Verifier.Run = "b" },
				"same issue":       func(r *ComparisonRun) { r.Verifier.Issue = "issue-b" },
				"same model":       func(r *ComparisonRun) { r.Verifier.Model = "MODEL-B" },
				"no strong model":  func(r *ComparisonRun) { r.Verifier.Tier = "any" },
				"wrong source":     func(r *ComparisonRun) { r.Verifier.Source = s.Parent },
				"wrong parent":     func(r *ComparisonRun) { r.Subject.Parent = s.Source },
				"runner swap":      func(r *ComparisonRun) { r.Subject.RunnerDigest = s.FaultDigest },
				"inert fault":      func(r *ComparisonRun) { r.Steps[1].Result = BaseMatch },
				"broken harness":   func(r *ComparisonRun) { r.Steps[1].Result = BaseUnavailable },
				"wrong assertion":  func(r *ComparisonRun) { r.Steps[1].Reason = "compile" },
				"wrong input":      func(r *ComparisonRun) { r.Steps[1].InputDigest = s.CleanDigest },
				"lost clean rerun": func(r *ComparisonRun) { r.Steps[2] = ComparisonStep{} },
				"edited output":    func(r *ComparisonRun) { r.Steps[0].RetainedOutput = []byte("edited") },
			} {
				runs := pair
				mutate(&runs[0])
				reject(name, parent, BaseMatch, authority, runs[:])
			}
		}
	}
}
