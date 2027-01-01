package cellscratch

import (
	"encoding/json"
	"errors"
	"io/fs"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// removingSuffix marks a work entry whose Git data was proved to be elsewhere and whose
// removal began. The name alone proves nothing: see finishing.
const removingSuffix = ".assay-removing"

const removingSchema = "assay-scratch-removing-v1"

// removing is <task>/removing.json: the repositories one sweep had proved when it began to
// remove them, each by its name in the work dir and its file number. The time of the file
// is the time of the proof.
type removing struct {
	Schema  string            `json:"schema"`
	ID      string            `json:"id"`
	Entries map[string]uint64 `json:"entries"`
}

func removingName(id string) string { return id + "/removing.json" }

// noteRemoving records names, as they will be called, before the first of them goes.
func (s *Store) noteRemoving(id string, names []string, seen pins) error {
	note := removing{Schema: removingSchema, ID: id, Entries: map[string]uint64{}}
	for _, name := range names {
		info := seen[name]
		if info == nil {
			var err error
			if info, err = s.root.Lstat(name); err != nil {
				return err
			}
		}
		if number, _, ok := fileMark(info); ok {
			note.Entries[strings.TrimSuffix(name, removingSuffix)+removingSuffix] = number
		}
	}
	b, err := json.Marshal(note)
	if err != nil {
		return err
	}
	return s.atomic(removingName(id), b)
}

// finishing reports that name is what an earlier sweep left when its removal was cut short,
// and nothing else: the task's own record says it was proved, it is the same directory, and no
// file in it is new or changed since. Such a repository may be too broken to be judged, and
// what it still holds was judged then. Anything else with this name is judged like any other.
func (s *Store) finishing(id, name string) bool {
	if !strings.HasSuffix(name, removingSuffix) {
		return false
	}
	b, err := s.read(removingName(id), gitMetaLimit)
	var note removing
	if err != nil || json.Unmarshal(b, &note) != nil || note.Schema != removingSchema || note.ID != id {
		return false
	}
	proved, err := s.root.Lstat(removingName(id))
	if err != nil {
		return false
	}
	top, err := s.root.Lstat(name)
	if err != nil {
		return false
	}
	number, _, ok := fileMark(top)
	if was, noted := note.Entries[name]; !ok || !noted || was != number {
		return false
	}
	_, at, _ := fileMark(proved)
	err = deskkit.PagedWalkDir(s.root.FS(), name, s.inventoryLimit(), s.stopped, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		// Moving a file here changes this time too, whatever its content's age.
		if _, changed, ok := fileMark(info); !ok || changed.After(at) {
			return errors.New("changed since")
		}
		return nil
	})
	return err == nil
}
