package convert

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Fate says where the entries of one kind of list went. Each is in exactly one of the other numbers.
type Fate struct {
	Kind                                           string
	Given, Found, Settled, NotApplied, NobodyKnows int
}

// entry is one of them, and how to see on the converted files that it is there.
type entry struct {
	kind, name string
	fate       string // "" when it was applied
	there      func(t *tree.Tree) bool
}

const (
	kindHolds, kindChecks, kindEdits, kindRulings, kindAnswers = "questions held for a person", "checks", "edits", "rulings", "answers"

	settled, notApplied, nobodyKnows = "settled", "not applied", "nobody knows"
)

func (r *Report) list(kind, name, fate string, there func(t *tree.Tree) bool) {
	r.entries = append(r.entries, entry{kind, name, fate, there})
}

// again looks for every entry in the converted files, which t was read from. One that is not there
// and that nobody was told about would be lost for good.
func (r *Report) again(t *tree.Tree) error {
	var lost []string
	for _, kind := range []string{kindHolds, kindChecks, kindEdits, kindRulings, kindAnswers} {
		f := Fate{Kind: kind}
		for _, e := range r.entries {
			if e.kind != kind {
				continue
			}
			f.Given++
			switch {
			case e.fate == settled:
				f.Settled++
			case e.fate == notApplied:
				f.NotApplied++
			case e.fate == nobodyKnows:
				f.NobodyKnows++
			case t == nil: // nothing was written
			case e.there(t):
				f.Found++
			default:
				lost = append(lost, kind+": "+e.name)
			}
		}
		r.Fates = append(r.Fates, f)
	}
	if len(lost) > 0 {
		return fmt.Errorf("%d entries of the lists are not in the converted files: %s", len(lost), strings.Join(lost, "; "))
	}
	return nil
}

func hasHold(id fact.ID, h tree.Hold) func(*tree.Tree) bool {
	return func(t *tree.Tree) bool { b := t.ByID[id]; return b != nil && slices.Contains(b.Holds, h) }
}

// hasChecks: the checks that came of the entry are written as they were made, and one that was
// merged into another is gone.
func hasChecks(b *tree.Brief, e Rewrite, ids []string) func(*tree.Tree) bool {
	return func(t *tree.Tree) bool {
		now := t.ByID[e.Brief]
		if now == nil {
			return false
		}
		find := func(list []fact.Check, id string) *fact.Check {
			if i := slices.IndexFunc(list, func(c fact.Check) bool { return c.ID == id }); i >= 0 {
				return &list[i]
			}
			return nil
		}
		for _, id := range ids {
			made, written := find(b.Checks, id), find(now.Checks, id)
			if made == nil || written == nil || fact.Digest(made) != fact.Digest(written) {
				return false
			}
		}
		if e.Do == "withdraw" {
			return find(now.Checks, e.ID) == nil && slices.ContainsFunc(now.Events, func(x fact.Event) bool {
				return x.Kind == fact.KCheckChange && x.Change != nil && x.Change.Check == e.ID && x.Change.New == ""
			})
		}
		return len(ids) > 0 || e.Do == "merged" && find(now.Checks, e.ID) == nil && find(now.Checks, e.Into) != nil
	}
}

func hasRuling(e Rewrite) func(*tree.Tree) bool {
	return func(t *tree.Tree) bool { b := t.ByID[e.Brief]; return b != nil && b.Ruling == e.Link }
}

func hasAnswer(b fact.ID, note string) func(*tree.Tree) bool {
	return func(t *tree.Tree) bool {
		return t.ByID[b] != nil && slices.ContainsFunc(t.ByID[b].Events, func(e fact.Event) bool { return e.Kind == fact.KNote && e.Note == note })
	}
}

// hasWords: the page was written with the edits. A later edit may have changed the words of an
// earlier one, so what counts is what they came to in texts.
func hasWords(file string, edits Edits, texts map[string]string) func(*tree.Tree) bool {
	did := func(text string, x Edit) bool {
		return x.New != "" && strings.Contains(text, x.New) || x.New == "" && !strings.Contains(text, x.Old)
	}
	return func(t *tree.Tree) bool {
		raw, err := os.ReadFile(filepath.Join(t.Root, path.Clean(file)))
		some := false
		for _, x := range edits {
			if did(texts[file], x) {
				if some = true; !did(string(raw), x) {
					return false
				}
			}
		}
		return err == nil && some
	}
}
