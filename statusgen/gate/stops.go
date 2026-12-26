package gate

import (
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Stops sorts problems by the briefs whose next step they stop. A problem stops a brief when it is
// about the brief, about something the judgement of the brief rests on, or about everything. The
// rest stops none of them: a mistake elsewhere on the board is no reason to hold back finished work.
func Stops(t *tree.Tree, ids []fact.ID, fs []tree.Finding) (stops map[fact.ID][]tree.Finding, rest []tree.Finding) {
	sides := []side{{index(t), t.Reg.Decisions}}
	if t.Base != nil {
		sides = append(sides, side{index(t.Base), t.Base.Reg.Decisions})
	}
	folder := func(p string) bool { return t.Paths[p] == tree.Dir || t.Paths[p] == tree.Absent }
	bases := map[fact.ID]*basis{}
	for _, id := range ids {
		bases[id] = restsOn(sides, id)
	}
	stops = map[fact.ID][]tree.Finding{}
	for _, f := range fs {
		free := true
		for id, on := range bases {
			if f.About.Everything() || on.touches(f.About, folder) {
				stops[id], free = append(stops[id], f), false
			}
		}
		if free {
			rest = append(rest, f)
		}
	}
	return stops, rest
}

type side struct {
	*board
	designs []tree.Record
}

// basis is what the judgement of one brief rests on.
type basis struct {
	ids   []fact.ID
	at    []string // files, exactly
	dirs  []string // and all below
	files []string // as the brief declares them
}

// restsOn takes the brief from both sides of a change and by both its names, so that a change
// cannot take a problem away from a brief by editing what the brief names.
func restsOn(sides []side, id fact.ID) *basis {
	out := &basis{ids: []fact.ID{normID(id)}}
	var all []*tree.Brief
	for _, bd := range sides {
		for _, b := range bd.byID[normID(id)] {
			all = append(all, b)
			for _, o := range sides {
				all = append(all, o.sharing(b)...)
			}
		}
	}
	for _, b := range all {
		out.ids = append(out.ids, normID(b.ID))
		out.at = append(out.at, b.Path)
		if b.Stream != nil {
			dir := b.Stream.Path
			out.at = append(out.at, dir, dir+"/README.md", dir+"/records")
			out.dirs = append(out.dirs, dir+"/records/"+b.ID.Num())
		}
		for _, s := range sides {
			for _, r := range s.designs {
				if b.Design != "" && r.ID == b.Design {
					out.at = append(out.at, r.Path)
				}
			}
		}
		out.files = append(out.files, b.Files...)
	}
	return out
}

func (on *basis) touches(s tree.Subject, folder func(string) bool) bool {
	return slices.ContainsFunc(s.Briefs, func(id fact.ID) bool { return slices.Contains(on.ids, normID(id)) }) ||
		slices.ContainsFunc(s.Paths, func(p string) bool {
			p = path.Clean(p)
			return slices.Contains(on.at, p) || slices.ContainsFunc(on.dirs, func(d string) bool { return strings.HasPrefix(p+"/", d+"/") }) ||
				slices.ContainsFunc(on.files, func(f string) bool { return declares(f, p, folder(p)) })
		})
}

// declares: the path is what the entry of files names or lies in it, or is a folder that may hold it.
// Of an entry that cannot be read nobody knows what it leaves out. An entry that takes in the whole
// board names the files of every brief, so it says nothing about any one of them.
func declares(entry, p string, folder bool) bool {
	const board = "docs/streams"
	ok, err := covers(entry, p)
	if ok && strings.HasPrefix(p, board+"/") {
		all, _ := covers(entry, board)
		return !all
	}
	parts := strings.Split(path.Clean(entry), "/")
	for i := 1; folder && !ok && err == nil && i < len(parts); i++ {
		ok, err = tree.Match(strings.Join(parts[:i], "/"), p)
	}
	return ok || err != nil
}

// covers takes a folder written without the / at its end too.
func covers(entry, p string) (bool, error) {
	ok, err := tree.Match(entry, p)
	if !ok && err == nil && !strings.ContainsAny(entry, "*?[") {
		return tree.Match(entry+"/", p)
	}
	return ok, err
}
