package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// A row may name, by digest, the list of the files its run read. That list lies in the git directory of the run's
// checkout and is copied before the forge is asked anything, because the checkout may go away.

const (
	readsDir = "assay-read-sets"
	readsCap = 16 << 20
)

var (
	readsToken    = regexp.MustCompile(`\(reads sha256:([0-9a-f]{64})\)`)
	errNotRegular = errors.New("not a regular file")
	errReplaced   = errors.New("changed while it was opened")
)

func readDigests(content []byte) (out []string) {
	for _, m := range readsToken.FindAllSubmatch(content, -1) {
		out = append(out, string(m[1]))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

type readSets struct {
	dir     string
	missing string // why dir is not known
	files   map[string][]byte
	broken  map[string]string // why a file cannot be used
}

func captureReads(content []byte, root string) (r readSets) {
	digests := readDigests(content)
	if digests == nil {
		return r
	}
	at, err := filepath.Abs(root)
	if err == nil {
		at, err = git.Dir(at)
	}
	if err != nil || !filepath.IsAbs(at) {
		r.missing = "the git dir of " + root + ", which holds " + readsDir + ", could not be located"
		return r
	}
	r = readSets{dir: filepath.Join(at, readsDir), files: map[string][]byte{}, broken: map[string]string{}}
	for _, d := range digests {
		b, why := readState(filepath.Join(r.dir, d))
		if got := kit.Sha256Hex(b); why == "" && got != d {
			why = "hashes to " + got
		}
		if r.broken[d] = why; why == "" {
			r.files[d] = b
		}
	}
	return r
}

func readState(file string) (b []byte, why string) {
	const unreadable, special = "cannot be read", "is not a regular file"
	f, err := openState(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, "is absent"
	case errors.Is(err, errNotRegular):
		return nil, special
	case errors.Is(err, errReplaced):
		return nil, "changed while it was read"
	case err != nil:
		return nil, unreadable
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, unreadable
	}
	if !fi.Mode().IsRegular() {
		return nil, special
	}
	if b, err = io.ReadAll(io.LimitReader(f, readsCap+1)); err != nil {
		return nil, unreadable
	}
	if len(b) > readsCap || fi.Size() > readsCap {
		return nil, fmt.Sprintf("is larger than the %d-byte cap", readsCap)
	}
	return b, ""
}

// pair gives the files that must land with a change, those of the digests it adds.
func (r readSets) pair(c update) (files []forge.CompanionFile, err error) {
	landed := readDigests(c.old)
	added := slices.DeleteFunc(readDigests(c.new), func(d string) bool { return slices.Contains(landed, d) })
	if len(added) == 0 {
		return nil, nil
	}
	if r.missing != "" {
		return nil, kit.Refused("refused: " + c.path + " introduces read-set file(s) " + strings.Join(added, ",") + " and the run's state directory " +
			"cannot be located: " + r.missing + ". Land from the verifier execution checkout, before the worktree is removed")
	}
	var broken []string
	for _, d := range added {
		if b, ok := r.files[d]; ok {
			files = append(files, forge.CompanionFile{File: path.Join(path.Dir(c.path), "reads", d), Content: b})
			continue
		}
		why := r.broken[d]
		if why == "" {
			why = "was not read"
		}
		broken = append(broken, filepath.Join(r.dir, d)+" "+why)
	}
	if broken != nil {
		return nil, kit.Refused("refused: " + c.path + " names read-set files it cannot land with: " + strings.Join(broken, "; ") + ". The landing takes " +
			"each file from the run's state directory (git rev-parse --git-path " + readsDir + "), which is deleted with a linked worktree: land before " +
			"the worktree is removed")
	}
	return files, nil
}
