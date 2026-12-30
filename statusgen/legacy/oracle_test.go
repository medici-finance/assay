package legacy_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// TestCorpusAgainstOldBoard compares what the runs say with the old board's rows.json, named by
// STATUSGEN_ROWS, wherever the old next act states a verdict or a blocker.
func TestCorpusAgainstOldBoard(t *testing.T) {
	file := os.Getenv("STATUSGEN_ROWS")
	if file == "" {
		t.Skip("STATUSGEN_ROWS names no rows.json")
	}
	tr := loadCorpus(t)
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct{ ID, Status, NextAct, Bucket string }
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	same, differ := 0, 0
	for _, r := range rows {
		b := tr.ByID[fact.ID(r.ID)]
		if b == nil || string(b.State.Status) != r.Status {
			t.Errorf("%s: the old board says %s", r.ID, r.Status)
			continue
		}
		v, kind, later := fact.Unknown, "none", false
		for _, e := range b.Events {
			if e.Kind != fact.KRun {
				continue
			}
			if e.Run.Verdict == fact.Pass || e.Run.Verdict == fact.Fail {
				later = e.Run.Blocker == nil && (kind != "none" || later)
				v, kind = e.Run.Verdict, "none"
			}
			if e.Run.Blocker != nil {
				kind, later = e.Run.Blocker.Kind, false
			}
		}
		none := kind == "none"
		for _, c := range []struct {
			says string
			ok   bool
		}{
			{"last verdict is FAIL", v == fact.Fail && none},
			{"close-gate witnesses", v == fact.Pass},
			{"sign off the PASS", v == fact.Pass},
			{"resolve the recorded", v == fact.Pass && (strings.Contains(r.NextAct, "("+kind+")") || kind == "")},
			{"close the sign-off card", none && (v == fact.Pass || r.Status == "verified" && v != fact.Fail)},
			{"fix, cite", kind == "implementation" || kind == "check-definition"},
			{"environment blocker", kind == "environment"},
			{"human action", kind == "human-action"},
			{"none", none && v != fact.Fail},
		} {
			if r.Bucket == "" || !strings.HasPrefix(r.NextAct, c.says) && (c.says == "none" || !strings.Contains(r.NextAct, c.says)) {
				continue
			}
			if same++; !c.ok {
				same, differ = same-1, differ+1
				t.Logf("%s: old %.60q, new %s, blocker %s, a later run without a record: %v", r.ID, r.NextAct, v, kind, later)
			}
			break
		}
	}
	t.Logf("%d agree, %d differ", same, differ)
}
