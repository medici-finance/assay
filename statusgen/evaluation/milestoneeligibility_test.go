package evaluation_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/board"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/report/milestone"
	"github.com/medici-finance/assay/statusgen/tree"
)

const (
	capabilityY = "assay:assay:stream-y:m-01@1"
	capabilityZ = "assay:assay:stream-z:m-02@1"
)

type edit struct{ file, old, new string } // file is below docs/streams; no old text: a new file

var (
	yDone     = edit{"stream-y/README.md", "| S | todo |", "| S | done |"}
	yNeedsZ   = edit{"stream-y/milestones/m-01-y-capability.md", "requires-milestones: []", `requires-milestones: ["stream-z:m-02@1"]`}
	zOpen     = edit{"stream-z/README.md", "| S | done |", "| S | todo |"}
	dependsOn = edit{"build/brief-12-gated.md", "depends: []", `depends: ["build/14"]`}
)

// eligibility is what the desk tools are told of a brief of the example in spec/milestone-v1.md: build/12 waits
// for the capability of stream-y, and belongs, like build/11, to a milestone that needs stream-z's at its end.
func eligibility(t *testing.T, id fact.ID, accepted map[string]milestone.Acceptance, edits ...edit) (board.Eligibility, *board.Decision) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../testdata/milestone-support/13/tree")); err != nil {
		t.Fatal(err)
	}
	for _, e := range append([]edit{
		{"build/README.md", "| S | done | 2026-07-12 | 2026-07-18 |", "| S | todo | — | — |"},
		{dependsOn.file, dependsOn.new, dependsOn.old},
	}, edits...) {
		p := filepath.Join(root, "docs/streams", e.file)
		raw, err := os.ReadFile(p)
		if e.old != "" && (err != nil || strings.Count(string(raw), e.old) != 1) {
			t.Fatalf("%s: %q is not there once: %v", e.file, e.old, err)
		}
		if err := os.WriteFile(p, []byte(strings.Replace(string(raw), e.old, e.new, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tr, err := tree.Load(context.Background(), tree.Options{Root: root, Repo: "example-org/tracker", Now: time.Date(2026, 7, 20, 0, 0, 0, 0, time.UTC),
		Env: []string{"ASSAY_ALLOWED_REPOS=example-org/tracker:public"}})
	if err != nil {
		t.Fatal(err)
	}
	b := board.Build(tr, board.Options{Accepted: accepted})
	d := b.Decision(id)
	if d == nil {
		t.Fatalf("%s is not on the board", id)
	}
	return b.Eligibility(d), d
}

func accept(refs ...string) map[string]milestone.Acceptance {
	out := map[string]milestone.Acceptance{}
	for _, r := range refs {
		out[r] = milestone.Acceptance{State: "accepted"}
	}
	return out
}

func decided(state string, blockers ...string) map[string]milestone.Acceptance {
	return map[string]milestone.Acceptance{capabilityY: {State: state, Blockers: blockers}}
}

// regression: #6114
func TestMilestoneEligibility(t *testing.T) {
	t.Run("who only contributes starts", func(t *testing.T) {
		for _, edits := range [][]edit{nil, {zOpen}, {yDone}} {
			if e, d := eligibility(t, "build/11", nil, edits...); e.Verdict != "eligible" || len(e.Holds) > 0 || !d.Eligible() {
				t.Errorf("build/11 takes over what its milestone needs: %+v", e)
			}
		}
	})

	raw, err := os.ReadFile("../testdata/milestone-support/13/tree/docs/streams/stream-y/milestones/m-01-y-capability.md")
	if err != nil {
		t.Fatal(err)
	}
	draft := edit{"stream-y/milestones/m-02-draft.md", "", strings.NewReplacer("m-01", "m-02", "docs/spec.md", "docs/none.md").Replace(string(raw))}

	const unread = "whether stream-y:m-01@1 was accepted could not be checked"
	for name, c := range map[string]struct {
		accepted map[string]milestone.Acceptance
		edits    []edit
		want     string // the verdict, and the state and the reason of the one hold
	}{
		"reached": {accept(capabilityY), []edit{yDone}, "eligible"},
		"reached, and its milestone's own end is open":    {accept(capabilityY), []edit{yDone, zOpen}, "eligible"},
		"reached, and the record of another one is open":  {accept(capabilityY), []edit{yDone, draft}, "eligible"},
		"accepted, and its source is not there":           {accept(capabilityY), []edit{yDone, {yNeedsZ.file, `"docs/spec.md"`, `"docs/none.md"`}}, "could-not-check could-not-check the records of stream-y:m-01@1 could not all be read: milestones/m-01-y-capability.md: source \"docs/none.md\" could not be read: there is no such file"},
		"no acceptance was read":                          {nil, []edit{yDone}, "could-not-check could-not-check " + unread},
		"another version was accepted":                    {accept("assay:assay:stream-y:m-01@2"), []edit{yDone}, "could-not-check could-not-check " + unread},
		"another milestone was accepted":                  {accept(capabilityZ, "assay:assay:build:m-03@1"), []edit{yDone}, "could-not-check could-not-check " + unread},
		"the same name in another repository":             {accept("assay:other:stream-y:m-01@1"), []edit{yDone}, "could-not-check could-not-check " + unread},
		"outstanding":                                     {decided("outstanding"), []edit{yDone}, "held unsatisfied stream-y:m-01@1: acceptance outstanding: "},
		"revoked":                                         {decided("revoked", "C01"), []edit{yDone}, "held unsatisfied stream-y:m-01@1: acceptance revoked: C01"},
		"superseded":                                      {decided("superseded"), []edit{yDone}, "held unsatisfied stream-y:m-01@1: acceptance superseded: "},
		"accepted, and something blocks it":               {decided("accepted", "C01"), []edit{yDone}, "held unsatisfied stream-y:m-01@1: acceptance accepted: C01"},
		"accepted, and its work is open":                  {accept(capabilityY), nil, "held unsatisfied stream-y/01 is todo"},
		"accepted, and its work is only verified":         {accept(capabilityY), []edit{{yDone.file, yDone.old, "| S | verified |"}}, "held unsatisfied stream-y/01 is verified"},
		"accepted, and its work was given up":             {accept(capabilityY), []edit{{yDone.file, yDone.old, "| S | withdrawn |"}}, "held unsatisfied stream-y/01 is withdrawn"},
		"accepted, and what it needs is open":             {accept(capabilityY, capabilityZ), []edit{yDone, yNeedsZ, zOpen}, "held unsatisfied stream-z/01 is todo"},
		"accepted, and what it needs was not":             {accept(capabilityY), []edit{yDone, yNeedsZ}, "could-not-check could-not-check whether stream-z:m-02@1 was accepted could not be checked"},
		"what it needs was accepted, and it was not":      {accept(capabilityZ), []edit{yDone, yNeedsZ}, "could-not-check could-not-check " + unread},
		"it and what it needs":                            {accept(capabilityY, capabilityZ), []edit{yDone, yNeedsZ}, "eligible"},
		"accepted, and some of its work is not to be had": {accept(capabilityY), []edit{yDone, {yNeedsZ.file, `"assay:assay:stream-y:b-01"]`, `"assay:assay:stream-y:b-01", "stream-y:b-09"]`}}, "could-not-check could-not-check there is no brief stream-y/09"},
		"accepted, and it waits for itself":               {accept(capabilityY), []edit{yDone, {yNeedsZ.file, yNeedsZ.old, `requires-milestones: ["stream-y:m-01@1"]`}}, "held unsatisfied stream-y:m-01@1 waits for itself"},
		"accepted, and a page beside it cannot be read":   {accept(capabilityY), []edit{yDone, {"stream-y/milestones/M1.md", "", "x"}}, "could-not-check could-not-check the records of stream-y:m-01@1 could not all be read: milestones/M1.md: unrecognized entry in the milestones directory; it may hide a record"},
	} {
		t.Run(name, func(t *testing.T) {
			e, d := eligibility(t, "build/12", c.accepted, c.edits...)
			got := e.Verdict
			for _, h := range e.Holds {
				got += " " + h.State + " " + h.Reason
			}
			if got != c.want || d.Eligible() != (c.want == "eligible") {
				t.Errorf("%q, want %q (the board: %v)", got, c.want, d.Reasons)
			}
		})
	}

	// The accepted capability takes away its own hold. Every other one stays.
	for code, edits := range map[board.Code][]edit{
		board.Depends:        {dependsOn},
		board.Gate:           {{"build/brief-12-gated.md", "depends: []", "depends: []\ngates: [{on: \"#17\", type: behavioural-gate, reason: a person decides}]"}},
		board.StreamInactive: {{"build/README.md", "status: active", "status: parked"}},
		board.NotOpen:        {{"build/README.md", "| L | todo |", "| L | implemented |"}},
		board.Environment:    {{"build/brief-12-gated.md", "depends: []", "depends: []\nblocked-by: env"}},
		board.QueueBreached:  {{"build/brief-12-gated.md", "depends: []", "depends: []\nmeasures: no-such-queue"}},
	} {
		t.Run(string(code), func(t *testing.T) {
			_, d := eligibility(t, "build/12", accept(capabilityY), append(edits, yDone)...)
			if d.Eligible() || d.Offered || len(d.Reasons) != 1 || d.Reasons[0].Code != code || strings.HasPrefix(d.Reasons[0].Detail, "not a reference") {
				t.Errorf("the hold is gone: %+v", d.Reasons)
			}
		})
	}
}
