package change

import (
	"errors"
	"strings"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func TestTierBelowTheFloor(t *testing.T) {
	for tier, want := range map[string]FloorOutcome{"strong": FloorAllow, "any": FloorNoticeAllow, "weak": FloorRefuse, "": FloorRefuse} {
		d := Stamp{Model: "m", Tier: tier}.clears()
		if d.Outcome != want || want == FloorRefuse && !strings.Contains(d.Message, "BELOW the floor") {
			t.Errorf("tier %q: %v %s; want %v", tier, d.Outcome, d.Message, want)
		}
	}
}

func TestDispositionRecords(t *testing.T) {
	for _, c := range []struct {
		d    Disposition
		want string
	}{
		{Disposition{Verdict: "NEEDS-REBASE", RecordedAt: "2026-01-01"}, ""},
		{Disposition{Verdict: "CLOSED", Evidence: "x", RecordedAt: "2026-01-01"}, `unknown disposition verdict "CLOSED"`},
		{Disposition{Evidence: "x", RecordedAt: "2026-01-01"}, `unknown disposition verdict ""`},
		{Disposition{Verdict: "SUPERSEDED", RecordedAt: "2026-01-01"}, "a SUPERSEDED disposition requires --evidence"},
		{Disposition{Verdict: "NEEDS-REBASE"}, "disposition requires a recorded date"},
	} {
		err := c.d.Validate()
		if (err == nil) != (c.want == "") || err != nil && (!kit.IsRefused(err) || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%+v: %v; want %q", c.d, err, c.want)
		}
	}
	if r := ReadDispositionLabels(nil, errors.New("down")); r.State != CouldNotCheck || r.Reason != "disposition index read failed: down" || r.DispatchEligible() {
		t.Errorf("unreadable labels: %+v; want could-not-check", r)
	}
}
