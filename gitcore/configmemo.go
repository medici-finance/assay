package gitcore

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/go-git/go-git/v5/config"
	format "github.com/go-git/go-git/v5/plumbing/format/config"
	"github.com/go-git/go-git/v5/storage"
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

// OpenWithConfig is OpenWith with every read of the repository's config going through memo.
func OpenWithConfig(dir string, objects ObjectCache, memo *ConfigMemo) (*Repo, error) {
	return openWith(dir, objects, memo)
}

// Parses is how many times a text was parsed: what a test counts.
func (m *ConfigMemo) Parses() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.parses
}

// read returns the config of the repository whose common directory is common, or false when the
// file cannot be read or parsed: the caller then asks go-git, whose answer and error stand.
func (m *ConfigMemo) read(common string) (*config.Config, bool) {
	text, err := os.ReadFile(filepath.Join(common, "config"))
	if err != nil {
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
// write the file (SetConfig), and a memo's storer parses anew after that.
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

// forget makes the next read parse the file whatever it holds.
func (m *ConfigMemo) forget() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.text, m.parsed = nil, nil
}

// over is st with its config read through m, for the repository whose admin directory is gitDir.
func (m *ConfigMemo) over(st storage.Storer, gitDir string) storage.Storer {
	tolerant, ok := st.(extensionTolerantStorer)
	if m == nil || !ok {
		return st
	}
	common, err := commonDirOf(gitDir)
	if err != nil {
		return st
	}
	if common == "" {
		common = gitDir
	}
	tolerant.memo, tolerant.common = m, common
	return tolerant
}

func (s extensionTolerantStorer) readConfig() (*config.Config, error) {
	if s.memo != nil {
		if cfg, ok := s.memo.read(s.common); ok {
			return cfg, nil
		}
	}
	return s.Storer.Config()
}

// SetConfig writes the config as go-git does. cfg may have come from the memo, whose raw sections
// that write changes.
func (s extensionTolerantStorer) SetConfig(cfg *config.Config) error {
	if s.memo != nil {
		s.memo.forget()
	}
	return s.Storer.SetConfig(cfg)
}
