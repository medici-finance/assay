package main

import (
	"slices"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

func TestRunTier(t *testing.T) {
	for name, c := range map[string]struct {
		records, need, strength, want string
		refused                       bool
	}{
		"tables: what the brief asks for":     {"", "strong", "", "strong", false},
		"tables: nothing asked":               {"", "", "strong", "any", false},
		"records: the runner's own":           {"yes", "", "strong", "strong", false},
		"records: a runner nobody rated":      {"yes", "any", "", "any", false},
		"records: a weak runner for a strong": {"yes", "strong", "", "any", true},
		"records: a rating nobody knows":      {"yes", "any", "huge", "huge", true},
	} {
		it := loopengine.Item{ID: "example-stream/1", ExecTier: c.need, Payload: map[string]string{recordsKey: c.records}}
		if got, err := runTier(it, c.strength); got != c.want || (err != nil) != c.refused {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

func TestNativeEnv(t *testing.T) {
	t.Setenv("ASSAY_TIER", "strong")
	t.Setenv("GH_TOKEN", "x")
	for strength, want := range map[string]string{"": "ASSAY_TIER=any", "strong": "ASSAY_TIER=strong"} {
		env := nativeEnv(t.TempDir(), "small", strength)
		if !slices.Contains(env, want) || !slices.Contains(env, "ASSAY_MODEL=small") || slices.Contains(env, "GH_TOKEN=x") {
			t.Errorf("%q: %v", strength, env)
		}
	}
}
