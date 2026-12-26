package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// listStrong names the one model that the roster in home calls strong.
func listStrong(t *testing.T, home, model string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(home, ".config", "assay", "roster.env"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(deskkit.EnvStrongModels + "=" + model + "\n"); err != nil {
		t.Fatal(err)
	}
	deskkit.ReloadConfig()
}

func TestVerifierModel(t *testing.T) {
	for name, c := range map[string]struct {
		kit, front, model, tier string
		tables, owed            bool
		want                    int
	}{
		"strong, listed":              {kit: "verifier", front: "gate: human\n", model: "oak-7", tier: "strong"},
		"strong, not listed":          {kit: "verifier", front: "gate: human\n", model: "elm-2", tier: "strong", want: deskkit.ExitRefused},
		"strong in other letters":     {kit: "verifier", front: "gate: model\n", model: "elm-2", tier: " Strong ", want: deskkit.ExitRefused},
		"signed off by a person":      {kit: "verifier", front: "gate: human\n", model: "oak-7", tier: "any", owed: true},
		"carries a risk":              {kit: "verifier", front: "gate: model\nrisk:\n  regulatory: no\n  customer: yes\n  irreversible: no\n  sensitive-data: no\n", model: "elm-2", tier: "any", owed: true},
		"plain brief, unlisted model": {kit: "verifier", front: "gate: model\nrisk:\n  regulatory: no\n  customer: no\n  irreversible: no\n  sensitive-data: no\n", model: "elm-2", tier: "any"},
		"asks for strong, not listed": {kit: "verifier", front: "gate: model\nexec-tier: strong\n", model: "elm-2", tier: "strong", want: deskkit.ExitRefused},
		"tables, not listed":          {kit: "verifier", front: "gate: human\n", model: "elm-2", tier: "strong", tables: true, want: deskkit.ExitUnverifiable},
		"tables, weak":                {kit: "verifier", front: "gate: human\n", model: "elm-2", tier: "any", tables: true, want: deskkit.ExitUnverifiable},
		"a worker, tables":            {kit: "worker", front: "gate: human\n", model: "elm-2", tier: "strong", tables: true},
		"a worker needs no listing":   {kit: "worker", front: "gate: human\n", model: "elm-2", tier: "strong"},
		"a reviewer needs no listing": {kit: "review", front: "gate: human\n", model: "elm-2", tier: "strong"},
		"a brief that cannot be read": {kit: "verifier", front: "gate: [\n", model: "elm-2", tier: "strong", want: deskkit.ExitRefused},
	} {
		t.Run(name, func(t *testing.T) {
			home, root := t.TempDir(), t.TempDir()
			t.Setenv("HOME", home)
			plantFixtureRoster(t, home)
			listStrong(t, home, "oak-7")
			dir := filepath.Join(root, "docs/streams/example-stream")
			keep := filepath.Join(dir, "records")
			if c.tables {
				keep = dir
			}
			if err := os.MkdirAll(keep, 0o755); err != nil {
				t.Fatal(err)
			}
			brief := filepath.Join(dir, "brief-14-x.md")
			if err := os.WriteFile(brief, []byte("---\nbrief: example-stream/14\n"+c.front+"---\n\n# Brief\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{brief, "docs/streams/example-stream/brief-14-x.md"} {
				o := dispatchOpts{item: "issue-14", root: root, brief: path, kit: c.kit, model: c.model, tier: c.tier}
				b, _ := readBriefAdmission(o)
				var err error
				said := captureStderr(t, func() { err = new(dispatchPlan).checkBriefAdmission(o, b, "") })
				if (said != "") != c.owed {
					t.Errorf("%s: said %q", path, said)
				}
				if got := deskkit.ExitCodeOf(err); got != c.want {
					t.Errorf("%s: exit %d, want %d: %v", path, got, c.want, err)
				}
			}
		})
	}
}
