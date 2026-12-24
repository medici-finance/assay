package outcome

import (
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// Inputs reads what the inputs of a receipt are now.
type Inputs interface {
	// CheckScope fails when the receipt does not cover what its brief declares.
	CheckScope(Receipt) error
	Revision(key string) (revision string, ok bool)
}

type InputState int

const (
	Same InputState = iota
	Changed
	Unreadable
)

var briefPath = regexp.MustCompile(`^docs/streams/[^/]+/brief-[^/]+\.md$`)

// IsBriefPath reports a path a brief: input may name.
func IsBriefPath(rel string) bool { return briefPath.MatchString(rel) }

// compared leaves out the whole brief file where the brief without its Evidence is an input too.
func compared(inputs map[string]string) []string {
	return slices.DeleteFunc(kit.SortedKeys(inputs), func(k string) bool {
		p, file := strings.CutPrefix(k, KeyFile)
		_, brief := inputs[KeyBrief+p]
		return file && brief && IsBriefPath(p)
	})
}

func label(key string) string {
	if p, ok := strings.CutPrefix(key, KeyBrief); ok {
		return p
	}
	return strings.TrimPrefix(key, KeyFile)
}

// Unchanged compares a receipt's inputs with now. A new tool version alone is no change.
func (r Receipt) Unchanged(now Inputs) (InputState, string) {
	if len(r.Inputs) == 0 {
		return Unreadable, "could-not-check the receipt declares no inputs"
	}
	var changed, unreadable []string
	toolNow, labels := "", map[string]int{}
	if err := now.CheckScope(r); err != nil {
		unreadable = append(unreadable, "declared scope: "+err.Error())
	}
	for _, key := range compared(r.Inputs) {
		rev, ok := now.Revision(key)
		switch {
		case !ok:
			unreadable = append(unreadable, label(key))
		case !strings.EqualFold(strings.TrimSpace(rev), strings.TrimSpace(r.Inputs[key])):
			changed = append(changed, key)
			labels[label(key)]++
			if key == KeyTool {
				toolNow = rev
			}
		}
	}
	toolOnly := slices.Equal(changed, []string{KeyTool})
	switch {
	case len(changed) > 0 && !toolOnly:
		for i, key := range changed {
			if labels[label(key)] == 1 {
				changed[i] = label(key)
			}
		}
		return Changed, "changed " + strings.Join(changed, ", ")
	case len(unreadable) > 0:
		return Unreadable, "could-not-check unreadable input(s): " + strings.Join(unreadable, ", ")
	case toolOnly:
		return Same, "unchanged (tool-only change (" + r.Inputs[KeyTool] + " -> " + toolNow + "); blocker unmoved)"
	}
	return Same, "unchanged"
}
