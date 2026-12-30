package deskkit

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// The lane that merges Evidence reads the roles from the same roster entries as the desks, in Python
// (tools/evidence-automerge/merge_clean.py). It may refuse what this reader takes, but it must never take
// another App for a role, nor miss that an App of the lane stands there twice. Both readers run the same
// table, testdata/rosters.json beside the lane.
func TestTheMergeLaneReadsTheRolesAsTheRosterDoes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the lane runs on Linux")
	}
	const lane = "../../../evidence-automerge"
	table, err := os.ReadFile(lane + "/testdata/rosters.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Roster, Says string }
	if err := json.Unmarshal(table, &cases); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("python3", "-B", "-c", `import json,os,sys
sys.path.insert(0,sys.argv[1])
import merge_clean as m
out=[]
for case in json.load(sys.stdin):
    os.environ[m.ROSTER]=case["roster"]
    try: out.append(m.lane_apps("evidence"))
    except ValueError: out.append({})
print(json.dumps(out))`, lane)
	cmd.Stdin = bytes.NewReader(table)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var read []map[string]struct {
		Login string
		ID    int64
	}
	if err := json.Unmarshal(out, &read); err != nil || len(read) != len(cases) || len(cases) < 50 {
		t.Fatalf("%d cases, %d answers: %v", len(cases), len(read), err)
	}
	twice := 0
	for i, c := range cases {
		if (len(read[i]) == 3) != (c.Says == "") {
			t.Errorf("%q: the lane read %v", c.Roster, read[i])
		}
		cfg := parseConfig(ClassWrite, "test", map[string]string{EnvTrustedBotSlugs: c.Roster})
		for role, app := range read[i] {
			slug := strings.TrimSuffix(app.Login, "[bot]")
			if cfg.RoleBots[role] != slug || cfg.Bots[slug] != app.ID {
				t.Errorf("%q: %s is %v in the lane, %s:%d in the roster", c.Roster, role, app, cfg.RoleBots[role], cfg.Bots[cfg.RoleBots[role]])
			}
		}
		var seen []BotIdentity
		for _, entry := range splitList(c.Roster) {
			if _, app, found := strings.Cut(entry, "="); found {
				entry = app
			}
			app, ok := splitBotEntry(entry)
			if !ok || app.Forge != ForgeGitHub {
				continue
			}
			for _, before := range seen {
				if app.Slug == before.Slug || app.ID != 0 && app.ID == before.ID {
					twice++
					if len(read[i]) != 0 {
						t.Errorf("%q: %s:%d stands there twice, and the lane goes on", c.Roster, app.Slug, app.ID)
					}
				}
			}
			seen = append(seen, app)
		}
	}
	if twice < 30 {
		t.Errorf("only %d cases with an App that stands there twice", twice)
	}
}
