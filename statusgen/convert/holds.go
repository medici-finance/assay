package convert

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
	"gopkg.in/yaml.v3"
)

// Held is what a person decided about remarks a brief's evidence leaves open: they become holds.
// Src is the lines of the brief they stand in, and each Why is a piece of them, so that nothing
// is held in words the brief does not use.
type Held struct {
	Brief fact.ID     `json:"brief"`
	Src   string      `json:"src"`
	Holds []tree.Hold `json:"holds"`
}

// ReadHolds reads a JSON list of Held.
func ReadHolds(file string) (out []Held, err error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.DisallowUnknownFields()
	if err := d.Decode(&out); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return out, nil
}

// heldBriefs refuses the whole list when one entry does not fit: a hold that is left out would
// let its brief move.
func heldBriefs(t *tree.Tree, list []Held, rep *Report) (map[fact.ID][]tree.Hold, error) {
	out := map[fact.ID][]tree.Hold{}
	for _, e := range list {
		b := t.ByID[e.Brief]
		bad := func(format string, a ...any) error {
			return fmt.Errorf("the holds of %s: "+format, append([]any{e.Brief}, a...)...)
		}
		for _, h := range e.Holds {
			rep.list(kindHolds, string(e.Brief)+" "+h.ID, "", hasHold(e.Brief, h))
		}
		if b == nil || b.Path == "" || b.Stream == nil {
			return nil, bad("there is no such brief")
		}
		if len(b.Holds) > 0 && slices.EqualFunc(b.Holds, e.Holds, func(x, y tree.Hold) bool { return x == y }) {
			continue
		}
		if b.Stream.Native || b.Meta["holds"] != nil || out[e.Brief] != nil {
			return nil, bad("the brief is converted, listed twice or has other holds; add them to its frontmatter by hand")
		}
		raw, err := os.ReadFile(filepath.Join(t.Root, b.Path))
		if err != nil {
			return nil, err
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		lines := strings.Split(text, "\n")
		for _, l := range strings.Split(e.Src, "\n") {
			if e.Src == "" || !slices.Contains(lines, l) {
				return nil, bad("the brief no longer has the lines they were taken from; take them from it again")
			}
		}
		seen := map[string]bool{}
		for _, h := range e.Holds {
			switch {
			case h.ID == "" || seen[strings.ToLower(h.ID)]:
				return nil, bad("%q is not an id of its own", h.ID)
			case h.State != tree.HoldOpen && h.State != tree.HoldUnchecked:
				return nil, bad("%s has the state %q; write %s or %s", h.ID, h.State, tree.HoldOpen, tree.HoldUnchecked)
			case strings.TrimSpace(h.Why) == "" || !strings.Contains(e.Src, h.Why) || !strings.Contains(text, h.Why):
				return nil, bad("%s does not quote the lines it was taken from", h.ID)
			case h.Ask != "" && (strings.TrimSpace(h.Ask) == "" || strings.ContainsAny(h.Ask, "\r\n")):
				return nil, bad("the ask of %s is not one line; write one plain question", h.ID)
			case h.Typed && (!h.OnCard || !h.Answerable()):
				return nil, bad("%s is to be answered on a card: that needs on_card, and an id of letters, digits and '-'", h.ID)
			case h.OnCard && b.Gate != "human":
				return nil, bad("%s is for a sign-off card, and no person signs off this brief", h.ID)
			}
			seen[strings.ToLower(h.ID)] = true
		}
		out[e.Brief] = e.Holds
	}
	return out, nil
}

// holdList renders the frontmatter list and proves that it reads back.
func holdList(hs []tree.Hold) (string, error) {
	type entry struct {
		ID     string `yaml:"id"`
		Ask    string `yaml:"ask,omitempty"`
		Why    string `yaml:"why"`
		State  string `yaml:"state"`
		OnCard bool   `yaml:"on-card,omitempty"`
		Typed  bool   `yaml:"typed,omitempty"`
		Ruling string `yaml:"ruling,omitempty"`
	}
	var list struct{ Holds []entry }
	for _, h := range hs {
		list.Holds = append(list.Holds, entry{h.ID, h.Ask, h.Why, h.State, h.OnCard, h.Typed, h.Ruling})
	}
	y, err := yaml.Marshal(list)
	if err != nil {
		return "", err
	}
	var back struct{ Holds []entry }
	if err := yaml.Unmarshal(y, &back); err != nil {
		return "", err
	}
	if !slices.Equal(back.Holds, list.Holds) {
		return "", errors.New("the holds do not read back as they were written")
	}
	return string(y), nil
}
