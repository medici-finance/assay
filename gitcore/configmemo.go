package gitcore

import (
	"bytes"
	"errors"
	"io"
	"maps"
	"slices"
	"sync"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-git/v5/config"
	format "github.com/go-git/go-git/v5/plumbing/format/config"
	"github.com/go-git/go-git/v5/storage"
	"github.com/go-git/go-git/v5/storage/filesystem"
)

// ConfigMemo keeps the last repository config it parsed, so that a pass over many worktrees of
// one repository parses the config they share once. go-git parses it when it opens a worktree,
// again for each status and again for each upstream, and its parser takes time that grows with
// the square of the number of [branch] sections.
//
// It is not a cache that can go stale: the file is read every time, and the parsed form is used
// only for exactly the same bytes. Each caller gets a copy of its own, because go-git and this
// package both write into what they are given.
type ConfigMemo struct {
	mu     sync.Mutex
	text   []byte
	parsed *config.Config
	parses int
}

// OpenWithConfig is OpenWith with every read of the repository's config going through memo. It is
// for reading: nothing that writes the config works on the Repo it returns.
func OpenWithConfig(dir string, objects ObjectCache, memo *ConfigMemo) (*Repo, error) {
	return openWith(dir, objects, memo, nil)
}

// Parses is how many times a text was parsed: what a test counts.
func (m *ConfigMemo) Parses() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.parses
}

// read returns the config in disk, a repository's admin directory as go-git sees it, or false when
// it cannot be read or parsed: the caller then asks go-git, whose answer and error stand. It goes
// through go-git's file system because that refuses what an ordinary read does not, such as a
// config that is a link out of the .git directory.
func (m *ConfigMemo) read(disk billy.Filesystem) (*config.Config, bool) {
	f, err := disk.Open("config")
	if err != nil {
		return nil, false
	}
	text, err := io.ReadAll(f)
	if cerr := f.Close(); err != nil || cerr != nil {
		return nil, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.parsed == nil || !bytes.Equal(text, m.text) {
		parsed, err := config.ReadConfig(bytes.NewReader(text))
		m.parses++
		if err != nil {
			return nil, false
		}
		m.text, m.parsed = text, parsed
	}
	return copyConfig(m.parsed), true
}

// copyConfig copies all that a holder of a config can reach and write to. The link from a remote,
// branch, submodule or url to its raw section stays with the original: go-git follows it only to
// write the file, which SetConfig refuses here.
func copyConfig(c *config.Config) *config.Config {
	out := *c
	out.Remotes, out.Branches = copyEach(c.Remotes), copyEach(c.Branches)
	out.Submodules, out.URLs = copyEach(c.Submodules), copyEach(c.URLs)
	for _, r := range out.Remotes {
		r.URLs, r.Fetch = slices.Clone(r.URLs), slices.Clone(r.Fetch)
	}
	out.Raw = copyRaw(c.Raw)
	return &out
}

func copyEach[V any](in map[string]*V) map[string]*V {
	out := maps.Clone(in)
	for k, v := range out {
		held := *v
		out[k] = &held
	}
	return out
}

func copyRaw(c *format.Config) *format.Config {
	out := *c
	out.Sections = slices.Clone(c.Sections)
	for i, s := range c.Sections {
		held := *s
		held.Options = copyOptions(s.Options)
		held.Subsections = slices.Clone(s.Subsections)
		for j, sub := range s.Subsections {
			held.Subsections[j] = &format.Subsection{Name: sub.Name, Options: copyOptions(sub.Options)}
		}
		out.Sections[i] = &held
	}
	return &out
}

func copyOptions(in format.Options) format.Options {
	if in == nil {
		return nil
	}
	values, out := make([]format.Option, len(in)), make(format.Options, len(in))
	for i, o := range in {
		values[i] = *o
		out[i] = &values[i]
	}
	return out
}

// over is st with its config read through m.
func (m *ConfigMemo) over(st storage.Storer) storage.Storer {
	tolerant, ok := st.(extensionTolerantStorer)
	if m == nil || !ok {
		return st
	}
	inner := tolerant.Storer
	if a, ok := inner.(alternateStorer); ok {
		inner = a.Storer
	}
	if files, ok := inner.(*filesystem.Storage); ok {
		tolerant.memo, tolerant.disk = m, files.Filesystem()
	}
	return tolerant
}

func (s extensionTolerantStorer) readConfig() (*config.Config, error) {
	if s.memo != nil {
		if cfg, ok := s.memo.read(s.disk); ok {
			return cfg, nil
		}
	}
	return s.Storer.Config()
}

// errMemoConfigWrite is why SetConfig refuses. go-git writes a remote, branch, submodule or url
// from its own link to the raw section, which a copy cannot carry: what the caller changed in
// cfg.Raw there would be left out without a word.
var errMemoConfigWrite = errors.New("gitcore: a repository opened with a ConfigMemo does not write its config; open it without one")

func (s extensionTolerantStorer) SetConfig(cfg *config.Config) error {
	if s.memo != nil {
		return errMemoConfigWrite
	}
	return s.Storer.SetConfig(cfg)
}
