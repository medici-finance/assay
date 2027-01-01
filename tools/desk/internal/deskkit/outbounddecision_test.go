package deskkit

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// A decision reports nothing until Report, which writes what OutboundCheck writes, once, and gives
// the same answer.
func TestOutboundDecisionReportsOnce(t *testing.T) {
	const machinePath = "see /ho" + "me/someone/work/notes.md"
	for _, tc := range []struct {
		name, answer, body, override string
		refused                      bool
		rows                         []string
	}{
		{"allowed", "allow", "a note", "", false, nil},
		{"blocked by the callout", "block house word", "a note", "", true, []string{"outbound_callout"}},
		{"overridden, then blocked", "block house word", machinePath, "a fixture path, not a real one",
			true, []string{ScanOverrideVerb, "outbound_callout"}},
		{"refused by the compiled layer", "allow", machinePath, "", true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, dir := ocStub(t, "allow")
			script := filepath.Join(dir, "decision.sh")
			if err := os.WriteFile(script, []byte("#!/bin/sh\ncat >/dev/null\necho note >&2\necho '"+tc.answer+"'\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			ocConfigure(t, map[string]string{EnvOutboundCallout: script})
			w := OutboundWrite{Repo: obPublic, Kind: OutboundKindComment, NumberHint: 7,
				Fields: []OutboundField{{Name: "body", Text: tc.body}}}

			fresh := func() *bytes.Buffer {
				SetOutboundContext(OutboundContext{Tool: "decision", Verb: "test", OverrideReason: tc.override})
				var out bytes.Buffer
				t.Cleanup(SetOutboundNoticeWriter(&out))
				return &out
			}
			wantOut := fresh()
			wantErr := OutboundCheck(w)
			wantRows := len(decisionRows(t))

			out := fresh()
			before := len(decisionRows(t))
			d := DecideOutbound(w)
			if out.Len() != 0 || len(decisionRows(t)) != before {
				t.Fatalf("deciding reported: %d rows, %q", len(decisionRows(t))-before, out)
			}
			if (d.Err() != nil) != tc.refused || (wantErr != nil) != tc.refused {
				t.Fatalf("decided %v, OutboundCheck %v, want refused = %t", d.Err(), wantErr, tc.refused)
			}
			for range 2 {
				if err := d.Report(); (err == nil) != (wantErr == nil) || (err != nil && err.Error() != wantErr.Error()) {
					t.Fatalf("Report = %v, OutboundCheck = %v", err, wantErr)
				}
			}
			if out.String() != wantOut.String() {
				t.Errorf("printed %q, OutboundCheck prints %q", out, wantOut)
			}
			rows := decisionRows(t)[before:]
			if len(rows) != len(tc.rows) || wantRows != len(tc.rows) {
				t.Fatalf("rows = %d, OutboundCheck wrote %d, want %v", len(rows), wantRows, tc.rows)
			}
			for i, e := range rows {
				if e.Verb != tc.rows[i] {
					t.Errorf("row %d = %s, want %s", i, e.Verb, tc.rows[i])
				}
			}
		})
	}
}

func decisionRows(t *testing.T) []Entry {
	t.Helper()
	e, err := LoadEntries()
	if err != nil {
		t.Fatal(err)
	}
	return e
}
