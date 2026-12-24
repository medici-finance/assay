package main

import "testing"

func TestIsNewRecord(t *testing.T) {
	const dir = "docs/streams/made/records/01/"
	for _, c := range []struct {
		status, path string
		want         bool
	}{
		{"??", dir + "20260101T000000Z-delivery-0a1b2c3d.json", true},
		{"??", dir + "20260101T000000Z-state-0a1b2c3d.json", true},
		{" M", dir + "20260101T000000Z-state-0a1b2c3d.json", false},
		{" D", dir + "20260101T000000Z-state-0a1b2c3d.json", false},
		{"??", dir + "20260101T000000Z-run-0a1b2c3d.json", false},
		{"??", dir + "20260101T000000Z-approval-0a1b2c3d.json", false},
		{"??", dir + "import.jsonl", false},
		{"??", "docs/streams/made/20260101T000000Z-state-0a1b2c3d.json", false},
	} {
		if got := isNewRecord(c.status, c.path); got != c.want {
			t.Errorf("%s %s: %v", c.status, c.path, got)
		}
	}
}
