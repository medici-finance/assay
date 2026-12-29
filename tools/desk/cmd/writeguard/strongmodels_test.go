package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/deskcore/trust"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func TestStrongModelsAreTheOwners(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	roster := deskkit.ConfigHomePath()
	if !strings.HasPrefix(roster, home) {
		t.Fatalf("the test would write %s", roster)
	}
	if err := os.MkdirAll(filepath.Dir(roster), 0o700); err != nil {
		t.Fatal(err)
	}
	const line = trust.StrongModelsKey + "=oak-7\n"
	if err := os.WriteFile(roster, []byte("ASSAY_BLESS_LOGIN=ada:1\n"+line), 0o600); err != nil {
		t.Fatal(err)
	}
	type m = map[string]any
	for name, c := range map[string]struct {
		tool    string
		in      m
		refused bool
	}{
		"edit of the list":           {"Edit", m{"file_path": roster, "old_string": line, "new_string": ""}, true},
		"edit that adds a list":      {"MultiEdit", m{"file_path": roster, "edits": []m{{"old_string": "x", "new_string": line}}}, true},
		"edit of another key":        {"Edit", m{"file_path": roster, "old_string": "ada:1", "new_string": "ada:2"}, false},
		"write with another list":    {"Write", m{"file_path": roster, "content": trust.StrongModelsKey + "=elm-2\n"}, true},
		"write without the list":     {"Write", m{"file_path": roster, "content": "ASSAY_BLESS_LOGIN=ada:1\n"}, true},
		"write that keeps the list":  {"Write", m{"file_path": roster, "content": "ASSAY_BLESS_LOGIN=ada:3\n" + line}, false},
		"write of a new roster":      {"Write", m{"file_path": filepath.Join(t.TempDir(), "roster.env"), "content": line}, true},
		"write of a page about it":   {"Write", m{"file_path": filepath.Join(home, "notes.md"), "content": line}, false},
		"append":                     {"Bash", m{"command": "echo " + trust.StrongModelsKey + "=elm-2 >> " + roster}, true},
		"append, quoted home":        {"Bash", m{"command": `printf '%s\n' "` + trust.StrongModelsKey + `=elm-2" | tee -a "$HOME/.config/assay/roster.env"`}, true},
		"sed in place":               {"Bash", m{"command": "sed -i s/" + trust.StrongModelsKey + "=.*// " + roster}, true},
		"behind a shell variable":    {"Bash", m{"command": `for d in ~/.config/assay; do echo ` + trust.StrongModelsKey + `=elm-2 >> "$d/roster.env"; done`}, true},
		"read, errors away":          {"Bash", m{"command": "cat " + roster + " 2>/dev/null | grep -c " + trust.StrongModelsKey}, false},
		"read":                       {"Bash", m{"command": "grep " + trust.StrongModelsKey + " " + roster}, false},
		"other key":                  {"Bash", m{"command": "echo ASSAY_SCAN_REPOS=a/b >> " + roster}, false},
		"repository variable":        {"Bash", m{"command": "gh variable set " + trust.StrongModelsKey + " --body elm-2"}, true},
		"repository variable, -R":    {"Bash", m{"command": "gh -R a/b variable delete " + trust.StrongModelsKey}, true},
		"variable by the interface":  {"Bash", m{"command": "gh api -X PATCH repos/a/b/actions/variables/" + trust.StrongModelsKey + " -f value=elm-2"}, true},
		"variable of an Environment": {"Bash", m{"command": "gh api -X PATCH repos/a/b/environments/e/variables/" + trust.StrongModelsKey + " -f value=elm-2"}, true},
		"variable, read":             {"Bash", m{"command": "gh api repos/a/b/actions/variables/" + trust.StrongModelsKey}, false},
		"variable, listed":           {"Bash", m{"command": "gh variable list | grep " + trust.StrongModelsKey}, false},
	} {
		raw, err := json.Marshal(c.in)
		if err != nil {
			t.Fatal(err)
		}
		cmd, _ := c.in["command"].(string)
		if _, refused := strongModelsRefusal(hookInput{Cwd: home, ToolName: c.tool, ToolInput: raw}, cmd, nil); refused != c.refused {
			t.Errorf("%s: refused %v", name, refused)
		}
	}
}
