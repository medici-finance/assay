package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const nonRisk = "---\nstatus: todo\ngate: model\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\n---\n"

// Whatever check the forge requires has to be there and green. Its name plays no part.
func TestAnyRequiredCheckHasToBeGreen(t *testing.T) {
	const name = "a-check-nobody-knows"
	done := func(result string) []rollupEntry {
		return []rollupEntry{{Name: name, Status: "completed", Conclusion: result}}
	}
	inRules := `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"` + name + `"}]}}]`
	for _, required := range []struct {
		by    string
		apply func(*stub)
	}{
		{"branch protection", func(s *stub) { s.requiredChecks = []string{name} }},
		{"a ruleset", func(s *stub) { s.rulesBody = inRules }},
	} {
		for _, c := range []struct {
			name string
			own  []rollupEntry
			bare bool // no other check reported either
			want int
		}{
			{name: "green", own: done("success"), want: deskkit.ExitOK},
			{name: "green as a commit status", own: []rollupEntry{{Context: name, State: "SUCCESS"}}, want: deskkit.ExitOK},
			{name: "missing", want: deskkit.ExitUnverifiable},
			{name: "missing, as all others", bare: true, want: deskkit.ExitUnverifiable},
			{name: "red", own: done("failure"), want: deskkit.ExitRefused},
			{name: "cancelled", own: done("cancelled"), want: deskkit.ExitRefused},
			{name: "out of time", own: done("timed_out"), want: deskkit.ExitRefused},
			{name: "red as a commit status", own: []rollupEntry{{Context: name, State: "FAILURE"}}, want: deskkit.ExitRefused},
			{name: "not finished", own: []rollupEntry{{Name: name, Status: "in_progress"}}, want: deskkit.ExitUnverifiable},
			{name: "finished without a result", own: []rollupEntry{{Name: name, Status: "completed"}}, want: deskkit.ExitUnverifiable},
		} {
			t.Run(required.by+"/"+c.name, func(t *testing.T) {
				s := newStub()
				s.install(t)
				s.reviews = approvalAtHead(t, headSHA)
				s.pr.Body = "Brief: example-stream/15\n"
				plantBriefRoot(t, privateCIRepo, "example-stream", "15", nonRisk)
				if c.bare {
					s.rollup = nil
				}
				s.rollup = append(s.rollup, c.own...)
				required.apply(s)
				var got int
				out := captureStderr(t, func() { got = run([]string{"7", "--repo", privateCIRepo}) })
				if got != c.want || s.flipped() != (c.want == deskkit.ExitOK) {
					t.Fatalf("exit %d, want %d; flipped: %v\n%s", got, c.want, s.flipped(), out)
				}
				if c.want != deskkit.ExitOK && !strings.Contains(out, name) {
					t.Errorf("the refusal does not name the check: %s", out)
				}
			})
		}
	}
}
