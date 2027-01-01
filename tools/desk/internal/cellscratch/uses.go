package cellscratch

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// This file keeps what a repository that stays needs from elsewhere in the scratch. A
// repository can have its objects, its refs or all of its Git directory in another entry,
// which then need not look like a repository at all. Every repository that stays counts,
// whoever's task it lies in, also in another cell, and every entry a sweep would take can
// be what it needs.
//
// It reads names, links and pointer files only, and starts no Git: a repository can be too
// broken for Git and still lose its objects. It lists and reads nothing outside the known
// scratch roots; a path that leads there is resolved by its names and noted.

// usesLinks bounds the links followed for one path.
const usesLinks = 255

// useScan is one look at every repository around this scratch root.
type useScan struct {
	s      *Store
	roots  []string          // the scratch roots searched, this store's first, links resolved
	places []string          // repositories: a Git directory, a .git file, or another system's
	unread map[string]bool   // places that could not be read, which may hide a repository
	leads  map[string][]lead // by file or directory of Git data: where it leads
	ended  time.Time
	cost   time.Duration
}

// lead is one place something in a Git directory names. An open one ends where nothing is;
// without a path it could not be read at all.
type lead struct {
	path string
	open bool
}

// NeighbourRoots names the scratch roots of other cells on this machine. Their repositories may
// use what lies in this one; nothing in them is ever changed.
func (s *Store) NeighbourRoots(paths ...string) { s.neighbours = paths }

func (s *Store) lookForUses() *useScan {
	began := time.Now()
	u := &useScan{s: s, unread: map[string]bool{}, leads: map[string][]lead{}}
	for _, root := range slices.Concat([]string{s.Path}, s.neighbours) {
		if at := resolved(root); !slices.Contains(u.roots, at) {
			u.roots = append(u.roots, at)
			u.find(at)
		}
	}
	u.ended, u.cost = time.Now(), time.Since(began)
	return u
}

// beforeRemoval is the look right before task id loses something. That task is searched
// again. The rest is only when the last search is ten times as old as it took, so all
// searches together cost a sweep little more than one, however many tasks it clears.
func (u *useScan) beforeRemoval(id string) *useScan {
	if time.Since(u.ended) > 10*u.cost {
		return u.s.lookForUses()
	}
	task := filepath.Join(u.roots[0], id)
	u.places = slices.DeleteFunc(u.places, func(p string) bool { return inside(task, p) })
	for at := range u.leads {
		if inside(task, at) {
			delete(u.leads, at)
		}
	}
	u.find(task)
	return u
}

func (u *useScan) known(path string) bool {
	return slices.ContainsFunc(u.roots, func(root string) bool { return inside(root, path) })
}

// find lists the repositories below root. It does not enter what it found, except to look
// for more beside a bare repository's own files.
func (u *useScan) find(root string) {
	bare := ""
	u.walk(root, func(p string, d fs.DirEntry) bool {
		switch {
		case metadataPath(d.Name()), foreignRepo(d.Name()):
			u.places = append(u.places, p)
			return false
		case strings.EqualFold(d.Name(), "HEAD") || d.Name() == "objects":
			if dir := filepath.Dir(p); dir != bare && bareLooking(dir) {
				bare = dir
				u.places = append(u.places, dir)
			}
		}
		return true
	}, func(p string) { u.unread[p] = true })
}

// walk visits everything below dir, a page of names at a time, and enters a directory when
// visit says so. It follows no link. What a live desk removes meanwhile is passed over.
func (u *useScan) walk(dir string, visit func(p string, d fs.DirEntry) bool, unread func(p string)) {
	f, err := os.Open(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		unread(dir)
		return
	}
	for {
		page, err := f.ReadDir(1024)
		for _, d := range page {
			if p := filepath.Join(dir, d.Name()); visit(p, d) && d.IsDir() {
				u.walk(p, visit, unread)
			}
		}
		if err != nil || u.s.stopped() != nil {
			if err = errors.Join(err, f.Close()); !errors.Is(err, io.EOF) && !errors.Is(err, fs.ErrNotExist) {
				unread(dir)
			}
			return
		}
	}
}

// bareLooking reports a directory laid out as a Git directory, with or without a HEAD.
func bareLooking(dir string) bool {
	has := func(name string) bool {
		_, err := os.Lstat(filepath.Join(dir, name))
		return err == nil
	}
	return has("HEAD") && (has("objects") || has("refs") || has("packed-refs") || has("reftable") || has("commondir")) || headless(dir)
}

// headless reports an object store with refs beside it: a bare repository that lost its HEAD.
func headless(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "refs")); err != nil {
		if _, err = os.Stat(filepath.Join(dir, "packed-refs")); err != nil {
			return false
		}
	}
	return objectStore(filepath.Join(dir, "objects"))
}

var fanout = regexp.MustCompile(`^[0-9a-f]{2}$`)

// objectStore reports a directory that looks like Git's objects.
func objectStore(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && slices.ContainsFunc(entries, storeName)
}

// storeName reports a directory that Git keeps in an object store.
func storeName(e fs.DirEntry) bool {
	return e.IsDir() && (e.Name() == "pack" || e.Name() == "info" || fanout.MatchString(e.Name()))
}

// used answers which of units, slash paths from the scratch root that one removal would take
// together from task id, something outside them needs, and why. Whatever is needed stays, and
// then needs things itself. What cannot be read holds up its own task only.
func (u *useScan) used(id string, units []string) map[string]string {
	began := time.Now()
	defer func() { u.cost += time.Since(began) }()
	keep := map[string]string{}
	task := filepath.Join(u.roots[0], id)
	going := map[string]string{} // by path: the unit
	infos := map[string]os.FileInfo{}
	for _, name := range units {
		p := filepath.Join(u.roots[0], filepath.FromSlash(name))
		if info, err := os.Lstat(p); err == nil { // else gone, or the removal says why
			going[p], infos[p] = name, info
		}
	}
	// needs reports that l leads into the unit at path, by name or under another name for the
	// same directory: a mount, or other letter case.
	needs := func(l lead, path, place string) bool {
		if l.path == "" {
			return inside(task, place)
		}
		if l.open {
			return !u.known(l.path) && couldMean(l.path, going[path])
		}
		for at := l.path; !inside(path, l.path); at = filepath.Dir(at) {
			if info, err := os.Stat(at); err == nil && os.SameFile(info, infos[path]) {
				return true
			}
			if filepath.Dir(at) == at {
				return false
			}
		}
		return true
	}
	// A finished task's clone goes without a proof, but not from under a worktree it lists
	// and nobody can look at.
	for _, place := range u.places {
		for path, name := range going {
			if inside(path, place) {
				if at := u.hiddenWorktree(place); at != "" {
					keep[name] = "one of its worktrees cannot be looked at: " + u.shown(at)
					delete(going, path)
				}
			}
		}
	}
	done := map[string]bool{}
	for again := true; again; {
		again = false
		for _, place := range u.places {
			if done[place] || slices.ContainsFunc(sortedNames(going), func(path string) bool { return inside(path, place) }) {
				continue
			}
			done[place] = true
			leads := u.follow(place)
			for path, name := range going {
				if slices.ContainsFunc(leads, func(l lead) bool { return needs(l, path, place) }) {
					keep[name] = "a repository that stays uses it, or may: " + u.shown(place)
					delete(going, path)
					again = true
				}
			}
		}
	}
	return keep
}

// hiddenWorktree returns a worktree that the repository at place lists and that cannot be
// looked at, for any reason but that it is gone; "" if there is none.
func (u *useScan) hiddenWorktree(place string) string {
	if info, err := os.Stat(place); err != nil || !info.IsDir() {
		return ""
	}
	admins, err := worktreeAdmins(place)
	if err != nil {
		return filepath.Join(place, "worktrees")
	}
	for _, admin := range admins {
		b, ok := u.small(filepath.Join(admin, "gitdir"))
		at := strings.TrimSpace(string(b))
		if !ok {
			return admin
		}
		if at == "" {
			continue
		}
		if !filepath.IsAbs(at) {
			at = filepath.Join(admin, at)
		}
		if _, err := os.Lstat(at); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return filepath.Dir(at)
		}
	}
	return ""
}

// shown is path for a report: from the scratch root, or whole when it lies elsewhere.
func (u *useScan) shown(path string) string {
	if rel, err := filepath.Rel(u.roots[0], path); err == nil && filepath.IsLocal(rel) {
		return filepath.ToSlash(rel)
	}
	return path
}

// notRead lists, for the report, what may hide a repository.
func (u *useScan) notRead() []string {
	var out []string
	for path := range u.unread {
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) { // else it went with its task
			out = append(out, u.shown(path))
		}
	}
	slices.Sort(out)
	return out[:min(len(out), removesShown)]
}

// couldMean reports that a path which leads nowhere here may be another name for unit, as
// one written in a container is: it names the unit's task, or has work/<entry> in it.
func couldMean(path, unit string) bool {
	id, rest, _ := strings.Cut(unit, "/")
	path = filepath.ToSlash(path) + "/"
	return strings.Contains(path, "/"+id+"/") || rest != "work" && strings.Contains(path, "/"+rest+"/")
}

// follow returns everything the repository at place leads to, through any number of steps.
func (u *useScan) follow(place string) []lead {
	var out []lead
	seen := map[string]bool{}
	queue := []string{place}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		if seen[at] || !u.known(at) {
			continue
		}
		seen[at] = true
		for _, l := range u.read(at) {
			if out = append(out, l); l.path == "" {
				u.unread[at] = true
			} else if !l.open {
				queue = append(queue, l.path)
			}
		}
	}
	return out
}

// read returns what one file or directory of Git data leads to directly.
func (u *useScan) read(at string) []lead {
	if known, ok := u.leads[at]; ok {
		return known
	}
	var out []lead
	info, err := os.Lstat(at)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		out = []lead{{}}
	case info.Mode()&fs.ModeSymlink != 0:
		out = append(trail(filepath.Dir(at), filepath.Base(at)), u.pointers(at, true)...)
	case !info.IsDir():
		out = u.pointers(at, true)
	default:
		// Git resolves the lenders of an object store from the store's real place, however it
		// reached the list. at may be a Git directory or a store.
		for _, store := range []string{at, filepath.Join(at, "objects")} {
			out = append(out, u.lenders(resolved(store), filepath.Join(store, "info", "alternates"))...)
		}
		u.walk(at, func(p string, d fs.DirEntry) bool {
			if d.Type()&fs.ModeSymlink != 0 {
				out = append(out, trail(filepath.Dir(p), d.Name())...) // the link itself is read next
			} else if d.Type().IsRegular() {
				out = append(out, u.pointers(p, false)...)
			}
			return true
		}, func(string) { out = append(out, lead{}) })
	}
	u.leads[at] = out
	return out
}

// small reads a pointer file, through links within the scratch roots only. ok is false when
// it should have been read and was not.
func (u *useScan) small(at string) (b []byte, ok bool) {
	to := resolved(at)
	info, err := os.Stat(to)
	if !u.known(to) || err != nil && !errors.Is(err, fs.ErrPermission) || err == nil && info.IsDir() {
		return nil, true // nothing to read here; where it leads is noted apart
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > gitMetaLimit {
		return nil, false
	}
	b, err = os.ReadFile(to)
	return b, err == nil
}

// lenders reads the list of object stores that the one at store borrows from.
func (u *useScan) lenders(store, list string) []lead {
	b, ok := u.small(list)
	if !ok {
		return []lead{{}}
	}
	var out []lead
	for line := range strings.Lines(string(b)) {
		line = strings.TrimRight(line, "\r\n")
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '"' {
			if quoted, err := strconv.Unquote(line); err == nil {
				line = quoted // else Git takes it as it is
			}
		}
		out = append(out, trail(store, line)...)
	}
	return out
}

// configPath finds the settings that name a place the repository cannot do without.
var configPath = regexp.MustCompile(`(?im)^\s*(?:\[[^\]\n]*\]\s*)?(?:worktree|path)\s*=\s*"?(.*?)"?\s*$`)

// pointers reads the file at, when it is one that names another place. gitFile says that it
// stands where a Git directory is looked for, whatever it is called.
func (u *useScan) pointers(at string, gitFile bool) []lead {
	dir, name := filepath.Dir(at), filepath.Base(at)
	switch name {
	case "commondir", "config", "config.worktree": // Git
	case "git_target", "repo", "repository", "sharedpath", "location": // Jujutsu, Got, Mercurial and Sapling, Bazaar
	default:
		if info, err := os.Stat(at); !gitFile || err == nil && info.Mode().IsRegular() && info.Size() > 1<<16 {
			return nil // an object or an index is no pointer
		}
		b, ok := u.small(at)
		if !ok {
			return []lead{{}}
		}
		if target, is := strings.CutPrefix(string(b), "gitdir:"); is {
			return trail(dir, strings.TrimSpace(target))
		}
		return nil
	}
	b, ok := u.small(at)
	if !ok {
		return []lead{{}}
	}
	targets := []string{strings.TrimSpace(string(b))}
	if strings.HasPrefix(name, "config") {
		targets = nil
		for _, m := range configPath.FindAllStringSubmatch(string(b), -1) {
			targets = append(targets, m[1])
		}
	}
	var out []lead
	for _, target := range targets {
		if target = strings.TrimPrefix(target, "file://"); target != "" {
			out = append(out, trail(dir, target)...)
		}
	}
	return out
}

// trail follows target from the directory dir one name at a time, as the system does, and
// returns every link it passed and where it ended: each of them is needed.
func trail(dir, target string) []lead {
	if !filepath.IsAbs(target) {
		target = dir + string(filepath.Separator) + target
	}
	split := func(p string) []string {
		return strings.FieldsFunc(filepath.ToSlash(p), func(r rune) bool { return r == '/' })
	}
	volume := filepath.VolumeName(target)
	at, rest := volume+string(filepath.Separator), split(target[len(volume):])
	var out []lead
	for links := 0; len(rest) > 0; {
		name := rest[0]
		rest = rest[1:]
		switch name {
		case ".":
			continue
		case "..":
			at = filepath.Dir(at)
			continue
		}
		next := filepath.Join(at, name)
		info, err := os.Lstat(next)
		if err != nil {
			if errors.Is(err, fs.ErrPermission) {
				out = append(out, lead{})
			}
			return append(out, lead{path: filepath.Join(append([]string{next}, rest...)...), open: true})
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			at = next
			continue
		}
		out = append(out, lead{path: next})
		if links++; links > usesLinks {
			return out // it ends nowhere, for Git too
		}
		to, err := os.Readlink(next)
		if err != nil {
			return append(out, lead{})
		}
		if filepath.IsAbs(to) {
			volume = filepath.VolumeName(to)
			at, to = volume+string(filepath.Separator), to[len(volume):]
		}
		rest = append(split(to), rest...)
	}
	return append(out, lead{path: at})
}
