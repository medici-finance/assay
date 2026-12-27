package main

import (
	"strings"
	"testing"
)

func TestReviewerIsSomebodyElse(t *testing.T) {
	base := map[string]string{"FORGE_TOKEN": "l", "REVIEWER": "rev-app:8", "REVIEWER_FORGE_TOKEN": "r"}
	for name, c := range map[string]struct {
		set  map[string]string
		fail string
	}{
		"both":                 {nil, ""},
		"none":                 {map[string]string{"REVIEWER": ""}, ""},
		"no credential":        {map[string]string{"REVIEWER_FORGE_TOKEN": ""}, "REVIEWER"},
		"the lander's token":   {map[string]string{"REVIEWER_FORGE_TOKEN": "l"}, "same token"},
		"the lander's App":     {map[string]string{"FORGE_TOKEN": "", "FORGE_APP_ID": "1", "REVIEWER_FORGE_TOKEN": "", "REVIEWER_FORGE_APP_ID": "1"}, "same App"},
		"no account number":    {map[string]string{"REVIEWER": "rev-app"}, "REVIEWER must be"},
		"principal is missing": {map[string]string{"P": ""}, "FLEET_ON_BEHALF_OF"},
	} {
		t.Run(name, func(t *testing.T) {
			for _, k := range []string{"FORGE_APP_ID", "REVIEWER_FORGE_APP_ID"} {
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
			r, err := reviewer("http://f.invalid", "http://f.invalid", "o/r", principal)
			if c.fail == "" {
				if err != nil || name == "none" != (r == nil) || r != nil && r.Login != "rev-app[bot]" {
					t.Error(r, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), c.fail) {
				t.Errorf("got %v, want %q", err, c.fail)
			}
		})
	}
}
