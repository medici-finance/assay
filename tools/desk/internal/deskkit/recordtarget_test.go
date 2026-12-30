package deskkit

import "testing"

func TestEvidenceTargetInRecords(t *testing.T) {
	r := VerifierReceipt{Binding: VerifierBinding{Brief: "docs/streams/made/brief-01-one.md"}}
	for target, want := range map[string]bool{
		"docs/streams/made/records/01/20260101T000000Z-run-0a1b2c3d.json":      true,
		"docs/streams/made/records/02/20260101T000000Z-run-0a1b2c3d.json":      false,
		"docs/streams/other/records/01/20260101T000000Z-run-0a1b2c3d.json":     false,
		"docs/streams/made/records/01/sub/20260101T000000Z-run-0a1b2c3d.json":  false,
		"docs/streams/made/records/01/import.jsonl":                            false,
		"docs/streams/made/records/01/../02/20260101T000000Z-run-0a1b2c3.json": false,
	} {
		if err := r.CheckEvidenceTarget(target); (err == nil) != want {
			t.Errorf("%s: %v", target, err)
		}
	}
}
