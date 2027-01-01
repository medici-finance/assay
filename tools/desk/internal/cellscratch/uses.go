package cellscratch

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// This file keeps what a repository that stays needs from elsewhere in the scratch. A
// repository can have its objects, its refs or all of its Git directory in another entry,
// which then need not look like a repository at all. Every repository that stays counts,
// whoever's task it lies in, also in another cell, and every entry a sweep would take can
// be what it needs.
//
// It reads names, links and pointer files only, and starts no Git: a repository can be too
// broken for Git and still lose its objects.

const (
	usesEntries = 1 << 20 // names read below one place before it counts as unread
	usesLinks   = 255     // links followed for one path
)

// useScan is one look at every repository around this scratch root.
type useScan struct {
	s      *Store
	places []usePlace
	leads  map[string][]lead // by file or directory of Git data: where it leads
	git    map[string]bool   // by entry: gitData
}

// usePlace is a repository, or a directory that could not be read and may hold one.
type usePlace struct {
	path   string
	unread error
}

// lead is one place something in a Git directory names. An open one could not be followed:
// its path is as far as it got, and words says what it named. Blind stands for "anywhere".
type lead struct {
	path  string
	open  bool
	blind bool
}

// NeighbourRoots names the scratch roots of other cells on this machine. Their repositories may
// use what lies in this one; nothing in them is ever changed.
func (s *Store) NeighbourRoots(paths ...string) { s.neighbours = paths }

func (s *Store) lookForUses() *useScan {
	u := &useScan{s: s, leads: map[string][]lead{}, git: map[string]bool{}}
	looked := map[string]bool{}
	for _, root := range slices.Concat([]string{s.Path}, s.neighbours) {
		if at := resolved(root); !looked[at] {
			looked[at] = true
			u.find(at)
		}
	}
	return u
}

// find lists the repositories below root. It follows no link and does not enter what it
// found, except to look for more beside a bare repository's own files.
func (u *useScan) find(root string) {
	names := 0
	bare := ""
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if stop := u.s.stopped(); stop != nil {
			return stop
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil // a live desk removes things
		}
		if err != nil {
			u.places = append(u.places, usePlace{p, err})
			return fs.SkipDir
		}
		if names++; names > usesEntries {
			return fmt.Errorf("more than %d names", usesEntries)
		}
		switch {
		case metadataPath(d.Name()), foreignRepo(d.Name()):
			u.places = append(u.places, usePlace{path: p})
			if d.IsDir() {
				return fs.SkipDir
			}
		case strings.EqualFold(d.Name(), "HEAD") || d.Name() == "objects":
			if dir := filepath.Dir(p); dir != bare && bareLooking(dir) {
				bare = dir
				u.places = append(u.places, usePlace{path: dir})
			}
		}
		return nil
	})
	if err != nil {
		u.places = append(u.places, usePlace{root, err})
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

// used answers which of units, slash paths from the scratch root that one removal would
// take together, something outside them needs, and why. Whatever is needed stays, and then
// needs things itself.
func (u *useScan) used(units []string) map[string]string {
	keep := map[string]string{}
	base := resolved(u.s.Path)
	type unit struct {
		name, path string
		info       os.FileInfo
	}
	var going []unit
	for _, name := range units {
		p := filepath.Join(base, filepath.FromSlash(name))
		info, err := os.Lstat(p)
		if err != nil {
			continue // gone, or the removal says why
		}
		going = append(going, unit{name, p, info})
	}
	holds := func(v unit, p string) bool {
		if inside(v.path, p) {
			return true
		}
		// The same directory under another name: a mount, or other letter case.
		for at := p; ; at = filepath.Dir(at) {
			if info, err := os.Stat(at); err == nil && os.SameFile(info, v.info) {
				return true
			}
			if filepath.Dir(at) == at {
				return false
			}
		}
	}
	done := map[string]bool{}
	for again := true; again; {
		again = false
		for _, place := range u.places {
			if done[place.path] || slices.ContainsFunc(going, func(v unit) bool { return inside(v.path, place.path) }) {
				continue
			}
			done[place.path] = true
			shown := u.shown(place.path)
			leads := []lead{{blind: true}}
			if place.unread == nil {
				leads = u.follow(place.path)
			}
			going = slices.DeleteFunc(going, func(v unit) bool {
				for _, l := range leads {
					switch {
					case l.blind && u.gitData(v.path):
						keep[v.name] = "could-not-check whether a repository at " + shown + " uses its Git data"
					case l.blind:
						continue
					case l.open && couldMean(l.path, v.name), holds(v, l.path):
						keep[v.name] = "a repository that stays uses its Git data: " + shown
					default:
						continue
					}
					again = true
					return true
				}
				return false
			})
		}
	}
	return keep
}

// shown is path for a report: from the scratch root, or whole when it lies elsewhere.
func (u *useScan) shown(path string) string {
	if rel, err := filepath.Rel(resolved(u.s.Path), path); err == nil && filepath.IsLocal(rel) {
		return filepath.ToSlash(rel)
	}
	return path
}

// couldMean reports that a path which leads nowhere here may be another name for unit, as
// one written in a container is: it names the unit's task, or an entry called the same.
func couldMean(path, unit string) bool {
	id, _, _ := strings.Cut(unit, "/")
	last := unit[strings.LastIndexByte(unit, '/')+1:]
	for _, part := range strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' }) {
		if strings.EqualFold(part, id) || strings.EqualFold(part, last) {
			return true
		}
	}
	return false
}

// gitData reports that something below path can hold what a repository needs.
func (u *useScan) gitData(path string) bool {
	if yes, known := u.git[path]; known {
		return yes
	}
	err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil || metadataPath(d.Name()) || foreignRepo(d.Name()) || d.IsDir() && (bareLooking(p) || objectStore(p)) {
			return errors.New("yes") // also when it cannot be read
		}
		return nil
	})
	u.git[path] = err != nil
	return err != nil
}

// follow returns everything the repository at place leads to, through any number of steps.
func (u *useScan) follow(place string) []lead {
	var out []lead
	seen := map[string]bool{}
	queue := []string{place}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		if seen[at] {
			continue
		}
		seen[at] = true
		for _, l := range u.read(at) {
			out = append(out, l)
			if !l.open && !l.blind {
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
	to := func(from, target string) { out = append(out, trail(from, target)...) }
	blind := func() { out = append(out, lead{blind: true}) }
	info, err := os.Lstat(at)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		blind()
	case info.Mode()&fs.ModeSymlink != 0:
		to(filepath.Dir(at), filepath.Base(at))
		out = append(out, pointers(at, true)...)
	case !info.IsDir():
		out = pointers(at, true)
	default:
		// A store far outside can be large, and the names of its objects lead nowhere.
		far := !inside(resolved(u.s.Path), at)
		names := 0
		err := filepath.WalkDir(at, func(p string, d fs.DirEntry, err error) error {
			if stop := u.s.stopped(); stop != nil {
				return stop
			}
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			if names++; names > usesEntries {
				return errors.New("too many names")
			}
			switch {
			case d.Type()&fs.ModeSymlink != 0:
				to(filepath.Dir(p), d.Name())
				out = append(out, pointers(p, false)...)
			case d.IsDir() && far && p != at && fanout.MatchString(d.Name()):
				return fs.SkipDir
			case d.Type().IsRegular():
				out = append(out, pointers(p, false)...)
			}
			return nil
		})
		if err != nil {
			blind()
		}
	}
	u.leads[at] = out
	return out
}

// configPath finds the settings that name a place the repository cannot do without.
var configPath = regexp.MustCompile(`(?im)^\s*(?:\[[^\]\n]*\]\s*)?(?:worktree|path)\s*=\s*(.*?)\s*$`)

// pointers reads the file at, when it is one that names another place. It may be a link: what
// it says is meant from where the link stands. gitFile says that it stands where a Git
// directory is looked for, whatever it is called.
func pointers(at string, gitFile bool) []lead {
	dir, kind := filepath.Dir(at), filepath.Base(at)
	switch kind {
	case "commondir", "config", "config.worktree": // Git
	case "git_target", "repo", "repository", "sharedpath", "location": // Jujutsu, Got, Mercurial and Sapling, Bazaar
	case "alternates":
		if filepath.Base(dir) != "info" {
			return nil
		}
		dir = filepath.Dir(dir)
	default:
		if !gitFile {
			return nil
		}
		kind = ".git"
	}
	info, err := os.Stat(at)
	if errors.Is(err, fs.ErrNotExist) || err == nil && info.IsDir() {
		return nil // where it leads is noted already
	}
	if err == nil && kind == ".git" && info.Size() > 1<<16 {
		return nil // an object or an index, and no pointer
	}
	if err == nil && (!info.Mode().IsRegular() || info.Size() > gitMetaLimit) {
		err = errors.New("no pointer file")
	}
	var b []byte
	if err == nil {
		b, err = os.ReadFile(at)
	}
	if err != nil {
		return []lead{{blind: true}}
	}
	var out []lead
	to := func(target string) {
		if target = strings.TrimPrefix(target, "file://"); target != "" {
			out = append(out, trail(dir, target)...)
		}
	}
	switch kind {
	case ".git":
		if target, ok := strings.CutPrefix(string(b), "gitdir:"); ok {
			to(strings.TrimSpace(target))
		} else if metadataPath(filepath.Base(at)) {
			return []lead{{blind: true}}
		}
	case "config", "config.worktree":
		for _, m := range configPath.FindAllStringSubmatch(string(b), -1) {
			value := m[1]
			if quoted, err := strconv.Unquote(value); err == nil {
				value = quoted
			}
			to(value)
		}
	case "alternates":
		for line := range strings.Lines(string(b)) {
			line = strings.TrimRight(line, "\r\n")
			if line == "" || line[0] == '#' {
				continue
			}
			if line[0] == '"' {
				quoted, err := strconv.Unquote(line)
				if err != nil {
					return append(out, lead{blind: true})
				}
				line = quoted
			}
			to(line)
		}
	default:
		to(strings.TrimSpace(string(b)))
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
			// What it got to may still be the place, and the rest may name it otherwise.
			whole := filepath.Join(append([]string{next}, rest...)...)
			if !errors.Is(err, fs.ErrNotExist) {
				out = append(out, lead{blind: true})
			}
			return append(out, lead{path: whole, open: true}, lead{path: target, open: true})
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			at = next
			continue
		}
		out = append(out, lead{path: next, open: false})
		if links++; links > usesLinks {
			return append(out, lead{blind: true})
		}
		to, err := os.Readlink(next)
		if err != nil {
			return append(out, lead{blind: true})
		}
		if filepath.IsAbs(to) {
			volume = filepath.VolumeName(to)
			at, to = volume+string(filepath.Separator), to[len(volume):]
		}
		rest = append(split(to), rest...)
	}
	return append(out, lead{path: at})
}
