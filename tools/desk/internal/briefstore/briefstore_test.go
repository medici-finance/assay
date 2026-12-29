package briefstore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const front = "---\nbrief: a:b:s:01\n"

func TestRows(t *testing.T) {
	for _, c := range []struct {
		name, brief string
		native, bad bool
		want        []Row
	}{
		{name: "table", brief: front + "---\n## Verify\n| # | Command | Expect |\n|--|--|--|\n| 1 | `true` | exit 0 |\n"},
		{name: "no frontmatter", brief: "checks: []\n"},
		{name: "empty list", brief: front + "checks: []\n---\n", native: true},
		{name: "runnable and judged", native: true, brief: front + `checks:
  - {id: "1", class: ci, run: "a | b", expect: [{kind: exit, op: ==, value: "0"}], text: note}
  - {id: "2", class: human, target: "is it right"}
  - {id: "3", class: service, run: ":"}
---
`, want: []Row{
			{ID: "1", Class: "check:ci", Command: "a | b", Cell: "a | b", Expect: "exit 0; note"},
			{ID: "2", Class: "gate:human", Cell: "is it right", Refused: "x"},
			{ID: "3", Class: "check", Command: ":", Cell: ":", Refused: "x"},
		}},
		{name: "duplicate id", native: true, bad: true, brief: front + "checks:\n  - {id: a, class: ci}\n  - {id: a, class: ci}\n---\n"},
		{name: "unknown class", native: true, bad: true, brief: front + "checks:\n  - {id: a, class: other}\n---\n"},
		{name: "unknown field", native: true, bad: true, brief: front + "checks:\n  - {id: a, class: ci, exec: x}\n---\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			rows, native, err := Rows(c.brief)
			if native != c.native || (err != nil) != c.bad || len(rows) != len(c.want) {
				t.Fatalf("native %v, err %v, rows %+v", native, err, rows)
			}
			for i, w := range c.want {
				g := rows[i]
				if g.ID != w.ID || g.Class != w.Class || g.Command != w.Command || g.Cell != w.Cell || g.Expect != w.Expect ||
					(g.Refused != "") != (w.Refused != "") {
					t.Errorf("row %d = %+v, want %+v", i, g, w)
				}
			}
		})
	}
}

func TestConverted(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"docs/streams/new/records/01", "docs/streams/old", "docs/records"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for stream, want := range map[string]bool{"new": true, "old": false, "gone": false, "": false, "..": false, "../streams/new": false} {
		if StreamConverted(root, stream) != want {
			t.Errorf("StreamConverted(%q) = %v", stream, !want)
		}
	}
	other := t.TempDir()
	if err := os.MkdirAll(filepath.Join(other, "docs/streams/old/records"), 0o755); err != nil {
		t.Fatal(err)
	}
	for brief, want := range map[string]bool{
		"new/01": true, "old/01": false, "new": false, "/01": false, "new/": false, "new/01/x": false, "spec.md": false, "": false,
		"docs/streams/new/brief-01-x.md": true, "./docs/streams/new/brief-01-x.md": true, "docs/streams/old/brief-01-x.md": false,
		"mydocs/streams/new/brief-01-x.md": false, "docs/streams/README.md": false,
		filepath.Join(root, "docs/streams/new/brief-01-x.md"):  true,
		filepath.Join(root, "docs/streams/old/brief-01-x.md"):  false,
		filepath.Join(other, "docs/streams/old/brief-01-x.md"): true, // the root given is not where it lies
		filepath.Join(other, "docs/streams/new/brief-01-x.md"): false,
	} {
		if Converted(root, brief) != want {
			t.Errorf("Converted(%q) = %v", brief, !want)
		}
	}
	if !AnyConverted(root) || AnyConverted(t.TempDir()) {
		t.Error("AnyConverted")
	}
}

func TestRecordOf(t *testing.T) {
	for p, want := range map[string]string{
		"docs/streams/s/records/01/x.json":    "s/01",
		"docs/streams/s/records/01/x.jsonl":   "",
		"docs/streams/s/records/x.json":       "",
		"docs/streams/s/records/01/a/x.json":  "",
		"docs/streams/s/records/../../x.json": "",
		"docs/streams/s/README.md":            "",
		"/docs/streams/s/records/01/x.json":   "",
		"docs/archive/s/records/01/x.json":    "",
	} {
		id, ok := RecordOf(p)
		if ok != (want != "") || ok && string(id) != want {
			t.Errorf("RecordOf(%q) = %q, %v", p, id, ok)
		}
	}
	if Stream("docs/streams/s/brief-01-x.md") != "s" || Stream("docs/streams/README.md") != "" || Stream("other/s/x") != "" {
		t.Error("Stream")
	}
}

func TestHideReferencesIn(t *testing.T) {
	root := t.TempDir()
	event := func(repo string) (rel string) {
		e := fact.Event{V: 1, Kind: fact.KDelivery, Brief: "made/01", At: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
			Basis: fact.Recorded, Delivery: &fact.Delivery{Repo: repo, PR: 7, Merge: "0123456"}}
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		rel = "docs/streams/made/records/01/" + e.FileName()
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, rel), raw, 0o644); err != nil {
			t.Fatal(err)
		}
		return rel
	}
	own, other := event("example-org/register"), event("example-org/closed")
	if now, err := HideReferencesIn(root, own, "example-org/register", nil); err != nil || now != own {
		t.Errorf("its own name: %s became %s, %v", own, now, err)
	}
	now, err := HideReferencesIn(root, other, "example-org/register", nil)
	if err != nil || now == other {
		t.Fatalf("another repository: %s, %v", now, err)
	}
	raw, err := os.ReadFile(filepath.Join(root, now))
	if err != nil {
		t.Fatal(err)
	}
	if e, err := fact.DecodeEvent(raw); err != nil || e.Delivery.Repo != deskkit.WithheldRef || e.FileName() != filepath.Base(now) {
		t.Errorf("%s holds %s, %v", now, raw, err)
	}
	if _, err := os.Stat(filepath.Join(root, other)); err == nil {
		t.Error("the record that names it is still there")
	}
}

// A run in which a check failed is a FAIL, not a run that could not look.
func TestVerdictOfAHeldRunWithAFailure(t *testing.T) {
	for _, c := range []struct {
		calls, check fact.Result
		want         briefdoc.Verdict
	}{{fact.Held, fact.Fail, briefdoc.VerdictFail}, {fact.Pass, fact.Fail, briefdoc.VerdictFail}, {fact.Held, fact.Held, briefdoc.VerdictBlocked},
		{fact.Unknown, fact.Unknown, briefdoc.VerdictNone}, {fact.Pass, fact.Pass, briefdoc.VerdictPass}} {
		if got := Verdict(&fact.Run{Verdict: c.calls, Checks: []fact.CheckResult{{Result: c.check}}}); got != c.want {
			t.Errorf("%s over %s: %q, want %q", c.calls, c.check, got, c.want)
		}
	}
}
