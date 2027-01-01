package cellscratch

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// removingSuffix marks a work entry whose Git data was proved to be elsewhere and whose
// removal began. The name alone proves nothing: see finishing.
const removingSuffix = ".assay-removing"

const removingSchema = "assay-scratch-removing-v1"

// removing is <task>/removing.json: the repositories one sweep had proved when it began to
// remove them, each by its name in the work dir and the file numbers of every directory in
// it, its own first. The time of the file is the time of the proof.
type removing struct {
	Schema  string              `json:"schema"`
	ID      string              `json:"id"`
	Entries map[string][]uint64 `json:"entries"`
}

func removingName(id string) string { return id + "/removing.json" }

// noteRemoving records names, as they will be called, before the first of them goes.
func (s *Store) noteRemoving(id string, names []string, seen pins) error {
	note := removing{Schema: removingSchema, ID: id, Entries: map[string][]uint64{}}
	for _, name := range names {
		var numbers []uint64
		err := deskkit.PagedWalkDir(s.root.FS(), name, s.inventoryLimit(), s.stopped, func(p string, d fs.DirEntry, err error) error {
			if err != nil || p != name && !d.IsDir() {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if p == name && seen[name] != nil && !os.SameFile(seen[name], info) {
				return errChanged
			}
			if number, _, ok := fileMark(info); ok {
				numbers = append(numbers, number)
			}
			return nil
		})
		if err != nil {
			return err
		}
		if len(numbers) > 0 {
			note.Entries[strings.TrimSuffix(name, removingSuffix)+removingSuffix] = numbers
		}
	}
	b, err := json.Marshal(note)
	if err != nil {
		return err
	}
	return s.atomic(removingName(id), b)
}

// finishing reports that name is what an earlier sweep left when its removal was cut short,
// and nothing else: the task's own record says it was proved, it and every directory in it were
// there then, and no file in it is new or changed since. Such a repository may be too broken to be judged, and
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
	was := note.Entries[name]
	if !ok || len(was) == 0 || was[0] != number {
		return false
	}
	known := map[uint64]bool{}
	for _, n := range was {
		known[n] = true
	}
	_, at, _ := fileMark(proved)
	err = deskkit.PagedWalkDir(s.root.FS(), name, s.inventoryLimit(), s.stopped, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		number, changed, ok := fileMark(info)
		if d.IsDir() { // its time moves with every removal in it
			if !known[number] {
				return errors.New("was not there")
			}
			return nil
		}
		// Moving a file here changes this time too, whatever its content's age.
		if !ok || changed.After(at) {
			return errors.New("changed since")
		}
		return nil
	})
	return err == nil
}
