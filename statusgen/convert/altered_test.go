package convert_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/convert"
	"github.com/medici-finance/assay/statusgen/fact"
)

func TestChecksThatChangedAfterTheWork(t *testing.T) {
	const file = "docs/streams/demo/brief-01-a.md"
	for name, c := range map[string]struct {
		how      string
		person   bool // the brief asks for one
		changed  bool
		approved bool
	}{
		"nothing said":            {"", false, true, false},
		"open":                    {convert.AlteredOpen, false, true, false},
		"approved":                {convert.AlteredApproved, true, true, true},
		"unguarded":               {convert.AlteredUnguarded, false, true, true},
		"unguarded, and it is":    {convert.AlteredUnguarded, true, true, false},
		"approved, never changed": {convert.AlteredApproved, false, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			root := demo(t, "\n")
			save := func(path, text, title string) {
				path = filepath.Join(root, path)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
				run(t, root, "git", "add", "-A")
				run(t, root, "git", "-c", "user.name=w", "-c", "user.email=w@example.com", "-c", "commit.gpgsign=false", "commit", "-qm", title)
			}
			raw, err := os.ReadFile(filepath.Join(root, file))
			if err != nil {
				t.Fatal(err)
			}
			text := string(raw)
			if c.person {
				text = strings.Replace(text, "gate: model", "gate: human", 1)
			}
			save("notes.txt", "x\n", "notes")
			save(file, text+"\n", "edit")
			save("code.go", "package x\n", "the work (#8)\n\nBrief: demo/01")
			if c.changed {
				save(file, strings.ReplaceAll(text, demoCommand, demoCommand+" -v"), "mend the check")
			}
			rep, err := convert.Run(context.Background(), root, convert.Options{Altered: c.how})
			if err != nil {
				t.Fatal(err)
			}
			b := load(t, root).ByID["demo/01"]
			marked := slices.ContainsFunc(b.Events, func(e fact.Event) bool {
				return e.Kind == fact.KApproval && e.Basis == fact.Imported && e.Note == fact.ChecksDigest(b.Checks) && e.Approval.Scope == "check-change" && e.Approval.Verdict == fact.Pass
			})
			i := slices.IndexFunc(rep.Altered, func(a convert.Altered) bool { return a.Brief == "demo/01" })
			if marked != c.approved || (i >= 0) != c.changed || i >= 0 && rep.Altered[i].Approved != c.approved {
				t.Errorf("marked %v; %s; report %+v", marked, b.State.Status, rep.Altered)
			}
		})
	}
	if _, err := convert.Run(context.Background(), demo(t, "\n"), convert.Options{Altered: "yes"}); err == nil {
		t.Error("it took a word that it does not know")
	}
}
