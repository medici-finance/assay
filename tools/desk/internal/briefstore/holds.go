package briefstore

import (
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Holds lists what a human must rule on before a brief may pass implemented, with the reason
// of each. A list that does not read is itself a hold, so that a typing error lifts nothing.
func Holds(content string) []tree.Hold {
	front, _, err := briefdoc.Split(content)
	if err != nil || !strings.Contains("\n"+front, "\nholds:") {
		return nil
	}
	var m struct {
		Holds []struct {
			ID     string `yaml:"id"`
			Why    string `yaml:"why"`
			State  string `yaml:"state"`
			Ruling string `yaml:"ruling"`
			OnCard bool   `yaml:"on-card"`
		} `yaml:"holds"`
	}
	if err := yaml.Unmarshal([]byte(front), &m); err != nil {
		return []tree.Hold{{Why: "the holds of this brief do not read: " + strings.Join(strings.Fields(err.Error()), " "), State: tree.HoldOpen}}
	}
	var out []tree.Hold
	for _, h := range m.Holds {
		if h.State == "" {
			h.State = tree.HoldOpen
		}
		out = append(out, tree.Hold{ID: h.ID, Why: h.Why, State: h.State, Ruling: h.Ruling, OnCard: h.OnCard && h.ID != ""})
	}
	return out
}

// HoldReason says in one line why the brief waits for a human, or "" when it does not. A hold
// the sign-off card rules on still leaves the checks to run: the card is raised once they passed.
func HoldReason(holds []tree.Hold, passed bool) string {
	var out []string
	for _, h := range holds {
		if h.OnCard && !passed {
			continue
		}
		why := strings.Join(strings.Fields(h.Why), " ")
		if h.ID != "" {
			why = h.ID + ": " + why
		}
		out = append(out, why)
	}
	if len(out) == 0 {
		return ""
	}
	return "on hold for a human — " + strings.Join(out, "; ")
}
