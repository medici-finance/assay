package deskkit

import "testing"

// The list comes from the owner's roster file and from nowhere else a session can reach.
func TestStrongModelComesFromTheRoster(t *testing.T) {
	for name, c := range map[string]struct {
		roster, env, model string
		strong             bool
	}{
		"listed":            {"oak-7, Elm-2", "", "elm-2", true},
		"not listed":        {"oak-7", "", "elm-2", false},
		"no list":           {"", "", "oak-7", false},
		"the environment":   {"", "oak-7", "oak-7", false},
		"no model":          {"oak-7", "", "", false},
		"beside a pattern":  {"elm-*,oak-7", "", "oak-7", true},
		"only by a pattern": {"elm-*,oak-7", "", "elm-2", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(EnvStrongModels, c.env)
			vals := map[string]string{EnvBlessLogin: "ada:1", EnvTrustedLogins: "ada:1", EnvTrustedBotSlugs: "desk=x-app:2", EnvAllowedRepos: "a/b:ci:public"}
			if c.roster != "" {
				vals[EnvStrongModels] = c.roster
			}
			withRoster(t, vals)
			if cfg := EffectiveConfig(); !cfg.Configured() {
				t.Fatal(cfg.Problems)
			}
			err := CheckStrongModel(c.model)
			if (err == nil) != c.strong || err != nil && ExitCodeOf(err) != ExitRefused {
				t.Error(err)
			}
			if got := ModelTier(c.model) == ModelFloorTier; got != c.strong {
				t.Error(ModelTier(c.model))
			}
		})
	}
}
