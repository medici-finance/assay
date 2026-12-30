package tree

import (
	"encoding/json"
	"maps"
	"slices"
)

// List is what the forge holds of something, or that nobody read it. An empty list and an unread
// one look alike and mean the opposite, so its items come only together with that.
type List[T any] struct {
	items []T
	read  bool
}

// Read makes a list that was read to its end.
func Read[T any](items ...T) List[T] { return List[T]{items, true} }

// All gives the items, and false with none of them when the list was not read. Whoever takes the
// items has to say what happens then; TestNoReadIsTakenForGranted finds who does not.
func (l List[T]) All() (items []T, read bool) {
	if !l.read {
		return nil, false
	}
	return l.items, true
}

// Add extends a list that was read, and starts one that was not.
func (l *List[T]) Add(items ...T) { l.items, l.read = append(l.items, items...), true }

// MarshalJSON writes null for a list that was not read.
func (l List[T]) MarshalJSON() ([]byte, error) {
	if !l.read {
		return []byte("null"), nil
	}
	if l.items == nil {
		return []byte("[]"), nil
	}
	return json.Marshal(l.items)
}

func (l *List[T]) UnmarshalJSON(b []byte) error {
	*l = List[T]{}
	if err := json.Unmarshal(b, &l.items); err != nil {
		return err
	}
	if l.read = l.items != nil; len(l.items) == 0 {
		l.items = nil // so that a list comes back as it was written
	}
	return nil
}

// Unread says why one of these areas of the forge is not known to its end, or "" when all are.
func (f *Forge) Unread(areas ...string) string {
	if f == nil {
		return "the forge was not read"
	}
	for _, a := range append([]string{"all"}, areas...) {
		if why := f.Missing[a]; why != "" {
			return why
		}
	}
	return ""
}

// Asked is false when this call never looked at the area, as in a run without the forge.
func (f *Forge) Asked(area string) bool { return f != nil && f.Missing[area] != NotAsked }

// ListPRs gives the pull requests that were read, by number, and why there may be more.
func (f *Forge) ListPRs(areas ...string) ([]*PR, string) {
	if f == nil {
		return nil, f.Unread()
	}
	return sorted(f.PRs), f.Unread(areas...)
}

// ListIssues gives the issues that were read, by number, and why there may be more.
func (f *Forge) ListIssues(areas ...string) ([]*Issue, string) {
	if f == nil {
		return nil, f.Unread()
	}
	return sorted(f.Issues), f.Unread(areas...)
}

func sorted[T any](m map[int]T) []T {
	out := make([]T, 0, len(m))
	for _, n := range slices.Sorted(maps.Keys(m)) {
		out = append(out, m[n])
	}
	return out
}
