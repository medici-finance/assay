package runner

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/medici-finance/assay/statusgen/needs"
)

// The published brief schema names the matchers, operators and needs that a runner knows, and no other.
func TestPublishedMatchers(t *testing.T) {
	raw, err := os.ReadFile("../../schemas/brief-v4.json")
	if err != nil {
		t.Fatal(err)
	}
	type node struct {
		Enum       []string
		Items      *node
		Properties map[string]*node
	}
	var s node
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	check := s.Properties["checks"].Items.Properties
	expect := check["expect"].Items.Properties
	ops := map[string]bool{}
	for _, k := range kinds {
		for _, op := range k.ops {
			ops[op] = true
		}
	}
	for _, c := range []struct {
		name            string
		published, read []string
	}{
		{"kind", expect["kind"].Enum, slices.Collect(maps.Keys(kinds))},
		{"op", expect["op"].Enum, slices.Collect(maps.Keys(ops))},
		{"needs", check["needs"].Items.Enum, needs.Things()},
	} {
		slices.Sort(c.published)
		slices.Sort(c.read)
		if !slices.Equal(c.published, c.read) {
			t.Errorf("%s: published %q, read %q", c.name, c.published, c.read)
		}
	}
}
