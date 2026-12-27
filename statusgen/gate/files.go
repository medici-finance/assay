package gate

import (
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
)

// onItsFiles: a merge can name a brief and do something else, such as mend a page beside it. Where no
// person signs, at least one delivery has to change a file that the brief says it would.
func (s *subject) onItsFiles(fact.Status) []Reason {
	if len(s.b.Files) == 0 || s.flags.guarded() {
		return nil
	}
	ms := s.work()
	if len(ms) == 0 {
		return nil // reviewed says so
	}
	unread := false
	for _, m := range ms {
		repo := s.t.Repo
		if m.there != nil {
			repo = m.there.Repo
		}
		files, whole := s.changes(m)
		if s.b.Declares(repo, files) {
			return nil
		}
		unread = unread || !whole || len(files) == 0
	}
	if p, _ := s.accepted(s.afterDelivery); p != nil || s.yes {
		return nil
	}
	if unread {
		return unknown("files-untouched", "operator", "not every file that the delivery changed was read, and none of those read is one that the brief names under files")
	}
	return unknown("files-untouched", "author", "no delivery changes a file that the brief names under files ("+strings.Join(s.b.Files, ", ")+"), so it may be about something else; if the work moved, correct the list, or let a person sign")
}
