package change_test

import (
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/change"
)

func TestUnstampedChange(t *testing.T) {
	for risk, want := range map[change.FloorRisk]change.FloorOutcome{
		change.NotRiskClassed: change.FloorNoticeAllow,
		change.RiskClassed:    change.FloorRefuse,
		change.RiskUnknown:    change.FloorRefuse,
	} {
		if d := change.Floor(change.Timeline{}, false, change.ClaimHeld, risk); d.Outcome != want {
			t.Errorf("risk %d: %d %s", risk, d.Outcome, d.Message)
		}
	}
}

func TestStampNobodyApplied(t *testing.T) {
	tl := change.Timeline{Present: []string{"dispatched-model:claude-opus-5", "dispatched-tier:strong"}}
	if d := change.Floor(tl, false, change.ClaimHeld, change.NotRiskClassed); d.Outcome != change.FloorRefuse {
		t.Errorf("a stamp with no event cleared the floor: %s", d.Message)
	}
	if d := change.Floor(tl, false, change.ClaimReleased, change.NotRiskClassed); d.Outcome != change.FloorNoticeAllow {
		t.Errorf("a stamp from a finished dispatch still counts: %s", d.Message)
	}
}
