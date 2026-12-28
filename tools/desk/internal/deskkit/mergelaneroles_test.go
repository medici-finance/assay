package deskkit

import (
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// The lane that merges Evidence reads the roles from the same roster entries as the desks, in Python
// (tools/evidence-automerge/merge_clean.py). It may refuse what this reader takes, for example an App with
// two roles, but it must never take another App for a role.
func TestTheMergeLaneReadsTheRolesAsTheRosterDoes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the lane runs on Linux")
	}
	good := "verifier=v-app:11,reviewer=r-app:12,release=m-app:13"
	rosters := map[string]bool{
		good: true,
		"verifier=github:v-app:11;Reviewer=R-App:12\n\trelease=m-app:13": true,
		good + ",worker=w-app:14,x-app:15,verifier=gitlab:g:16":          false,
		good + ",worker=w-app:14,x-app:15,worker2=gitlab:g:16":           true,
		good + ",reviewer=other-app:14":                                  false,
		good + ",worker=r-app:12":                                        false,
		"verifier=v-app:11,reviewer=r-app,release=m-app:13":              false,
		"verifier=v-app:11,reviewer=:12,release=m-app:13":                false,
		"verifier=v-app:11,a=reviewer=r-app:12,release=m-app:13":         false,
		"verifier=v-app:11,reviewer=a=r-app:12,release=m-app:13":         false,
		"verifier=v-app:11,reviewer=@r-app:12,release=m-app:13":          false,
		"verifier=v-app:11,reviewer=r-app:+12,release=m-app:13":          false,
		"verifier=v-app:11, reviewer = r-app:12,release=m-app:13":        false,
		"": false,
	}
	for roster, taken := range rosters {
		cmd := exec.Command("python3", "-B", "-c", `import json,sys
sys.path.insert(0,"../../../evidence-automerge")
import merge_clean as m
try: print(json.dumps(m.lane_apps("evidence")))
except ValueError: print("{}")`)
		cmd.Env = append(os.Environ(), EnvTrustedBotSlugs+"="+roster)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%q: %v", roster, err)
		}
		var lane map[string]struct {
			Login string
			ID    int64
		}
		if err := json.Unmarshal(out, &lane); err != nil {
			t.Fatal(err)
		}
		if (len(lane) == 3) != taken {
			t.Errorf("%q: the lane read %v", roster, lane)
		}
		cfg := parseConfig(ClassWrite, "test", map[string]string{EnvTrustedBotSlugs: roster})
		for role, app := range lane {
			slug := strings.TrimSuffix(app.Login, "[bot]")
			if cfg.RoleBots[role] != slug || cfg.Bots[slug] != app.ID {
				t.Errorf("%q: %s is %v in the lane, %s:%d in the roster", roster, role, app, cfg.RoleBots[role], cfg.Bots[cfg.RoleBots[role]])
			}
		}
	}
}
