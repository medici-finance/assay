package main

import (
	"strings"
	"testing"
)

func TestIdentitiesMustDiffer(t *testing.T) {
	base := map[string]string{"FORGE_TOKEN": "l", "VERIFIER": "ver-app:7", "VERIFIER_FORGE_TOKEN": "v", "REVIEWER": "rev-app:8", "REVIEWER_FORGE_TOKEN": "r"}
	for name, c := range map[string]struct {
		set  map[string]string
		fail string
	}{
		"all three":            {nil, ""},
		"none":                 {map[string]string{"VERIFIER": "", "REVIEWER": ""}, ""},
		"no credential":        {map[string]string{"VERIFIER_FORGE_TOKEN": ""}, "VERIFIER"},
		"the lander's token":   {map[string]string{"VERIFIER_FORGE_TOKEN": "l"}, "same token"},
		"each other's token":   {map[string]string{"REVIEWER_FORGE_TOKEN": "v"}, "same token"},
		"one App for both":     {map[string]string{"REVIEWER": "ver-app:7"}, "same name"},
		"the lander's App":     {map[string]string{"FORGE_TOKEN": "", "FORGE_APP_ID": "1", "VERIFIER_FORGE_TOKEN": "", "VERIFIER_FORGE_APP_ID": "1"}, "same App"},
		"no account number":    {map[string]string{"VERIFIER": "ver-app"}, "VERIFIER must be"},
		"principal is missing": {map[string]string{"P": ""}, "FLEET_ON_BEHALF_OF"},
	} {
		t.Run(name, func(t *testing.T) {
			for _, k := range []string{"FORGE_APP_ID", "VERIFIER_FORGE_APP_ID", "REVIEWER_FORGE_APP_ID"} {
				t.Setenv(k, "")
			}
			for _, m := range []map[string]string{base, c.set} {
				for k, v := range m {
					t.Setenv(k, v)
				}
			}
			principal := "kim"
			if _, ok := c.set["P"]; ok {
				principal = ""
			}
			v, r, err := identities("http://f.invalid", "http://f.invalid", principal)
			if c.fail == "" {
				if err != nil || name == "none" != (v == nil && r == nil) || v != nil && (v.Login != "ver-app[bot]" || v.ID != 7) {
					t.Error(v, r, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), c.fail) {
				t.Errorf("got %v, want %q", err, c.fail)
			}
		})
	}
}
