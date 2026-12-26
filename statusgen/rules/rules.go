// Package rules is the lint table: every standing question asked of one loaded tree.
// Whether a change may happen (approvals, who verified, closing a brief) is package gate.
package rules

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Table is every rule. The Problem rows stop a merge; the Notice rows are for the next reader.
var Table = slices.Concat(schemaRules, refRules, stateRules, registerRules, checkRules, guardRules, freezeRules, limitRules)

// say reports one thing about the current subject; key names the part of it that is wrong.
type say func(key, format string, a ...any)

type emit = func(tree.Finding)

func onBrief(b *tree.Brief, report emit) say {
	return func(key, format string, a ...any) {
		report(tree.Finding{Brief: b.ID, Path: b.Path, Key: key, Msg: fmt.Sprintf(format, a...), About: briefs(b)})
	}
}

func onPath(path string, report emit) say {
	return func(key, format string, a ...any) {
		report(tree.Finding{Path: path, Key: key, Msg: fmt.Sprintf(format, a...), About: files(path)})
	}
}

func briefs(bs ...*tree.Brief) (s tree.Subject) {
	for _, b := range bs {
		s.Briefs = append(s.Briefs, b.ID)
	}
	return s
}

func files(ps ...string) tree.Subject {
	return tree.Subject{Paths: slices.DeleteFunc(ps, func(p string) bool { return p == "" })}
}

// about is for a rule whose problem concerns something else than the place it is shown at.
func about(s tree.Subject, report emit) emit {
	return func(f tree.Finding) {
		f.About = s
		report(f)
	}
}

// eachBrief asks f about every brief on the board that keep accepts.
func eachBrief(keep func(*tree.Brief) bool, f func(t *tree.Tree, b *tree.Brief, out say)) func(*tree.Tree, emit) {
	return func(t *tree.Tree, report emit) {
		for _, s := range t.Streams {
			for _, b := range s.Briefs {
				if keep(b) {
					f(t, b, onBrief(b, report))
				}
			}
		}
	}
}

func eachStream(f func(t *tree.Tree, s *tree.Stream, out say)) func(*tree.Tree, emit) {
	return func(t *tree.Tree, report emit) {
		for _, s := range t.Streams {
			f(t, s, onPath(streamFile(s), report))
		}
	}
}

func streamFile(s *tree.Stream) string {
	if s.Path == "" || strings.HasSuffix(s.Path, ".md") {
		return s.Path
	}
	return s.Path + "/README.md"
}

// typed is a brief whose file follows a brief schema; older free-form files have nothing to check.
func typed(b *tree.Brief) bool { return b.Meta != nil && b.Meta["schema"] != nil && !b.Placeholder }

// open is a typed brief somebody can still act on. A closed record is not edited, so advice
// about it would only repeat for ever.
func open(b *tree.Brief) bool {
	switch b.State.Status {
	case fact.Verified, fact.Done, fact.Withdrawn:
		return false
	}
	return typed(b) && !b.Archived
}

func isPlaceholder(b *tree.Brief) bool { return b.Placeholder }

// added keeps only what check says now and did not say at the merge base: the change's own doing.
// Without a base there is nothing to compare, so it says nothing.
func added(check func(*tree.Tree, emit)) func(*tree.Tree, emit) {
	type id struct {
		b         fact.ID
		path, key string
	}
	key := func(f tree.Finding) id {
		if f.Brief != "" {
			return id{b: f.Brief, key: f.Key} // a renamed file is still the same brief
		}
		return id{path: f.Path, key: f.Key}
	}
	return func(t *tree.Tree, report emit) {
		if t.Base == nil {
			return
		}
		old := map[id]bool{}
		check(t.Base, func(f tree.Finding) { old[key(f)] = true })
		check(t, func(f tree.Finding) {
			if !f.Unknown && !old[key(f)] {
				report(f)
			}
		})
	}
}

// groupBy returns the keys that more than one item has, with those items, in key order.
func groupBy[T any](items []T, key func(T) string) []group[T] {
	m := map[string][]T{}
	for _, it := range items {
		if k := key(it); k != "" {
			m[k] = append(m[k], it)
		}
	}
	var out []group[T]
	for k, v := range m {
		if len(v) > 1 {
			out = append(out, group[T]{k, v})
		}
	}
	slices.SortFunc(out, func(a, b group[T]) int { return cmp.Compare(a.key, b.key) })
	return out
}

type group[T any] struct {
	key   string
	items []T
}
