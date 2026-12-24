// Package outcome reads the register of what each verification of a brief ended in.
package outcome

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

const Dir = "docs/streams/verify-outcomes"

// Record is one landed outcome. Source tells the layout and the file it came from.
type Record struct {
	Brief, TS, Name, Source, Digest string
	Raw                             []byte
}

func Parse(raw []byte) (Record, error) {
	line := bytes.TrimSpace(raw)
	if len(line) == 0 {
		return Record{}, errors.New("empty verify-outcome record")
	}
	var head struct {
		Brief string `json:"brief"`
		TS    string `json:"ts"`
	}
	if err := json.Unmarshal(line, &head); err != nil {
		return Record{}, fmt.Errorf("invalid verify-outcome record JSON: %w", err)
	}
	if strings.TrimSpace(head.Brief) == "" {
		return Record{}, errors.New("verify-outcome record has no brief key")
	}
	sum := sha256.Sum256(append(slices.Clone(line), '\n'))
	return Record{Brief: head.Brief, TS: head.TS, Raw: slices.Clone(line), Digest: hex.EncodeToString(sum[:])[:12]}, nil
}

var briefKey = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/[0-9]+$`)

// FileName is the name a record lands under, or "" when its brief key or time does not allow one.
func (r Record) FileName() string {
	at, err := time.Parse(time.RFC3339, r.TS)
	if err != nil || !briefKey.MatchString(r.Brief) {
		return ""
	}
	return r.Brief[strings.IndexByte(r.Brief, '/')+1:] + "-" + at.UTC().Format("20060102T150405Z") + "-" + r.Digest + ".json"
}

// Canonical is the content of the record's file.
func (r Record) Canonical() []byte { return append(slices.Clone(r.Raw), '\n') }

// CheckPath refuses a path that is not one of a record: <stream>/<file> below Dir.
func CheckPath(p string) error {
	clean := path.Clean(p)
	rest, below := strings.CutPrefix(clean, Dir+"/")
	stream, file, _ := strings.Cut(rest, "/")
	switch {
	case p == "":
		return errors.New("empty verify-outcome record target path")
	case p[0] == '/':
		return fmt.Errorf("verify-outcome record target %q is an absolute path", p)
	case !below:
		return fmt.Errorf("verify-outcome record target %q resolves to %q, outside %s", p, clean, Dir)
	case stream == "" || file == "" || strings.Contains(file, "/"):
		return fmt.Errorf("verify-outcome record target %q does not have the expected <stream>/<file> depth under %s", p, Dir)
	}
	return nil
}

// Read gives every record under fsys once: one file each, then the lines of the older logs, where an
// unusable line is passed over. label is the root as messages show it.
func Read(fsys fs.FS, label string) (records []Record, err error) {
	seen := map[string]bool{}
	add := func(r Record, name, source string) {
		if !seen[r.Digest] {
			seen[r.Digest] = true
			r.Name, r.Source = name, source
			records = append(records, r)
		}
	}
	fail := func(what, rel string, err error) ([]Record, error) {
		return nil, fmt.Errorf("could-not-check: %s %s: %w", what, path.Join(label, rel), err)
	}
	streams, err := fs.ReadDir(fsys, Dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fail("cannot read", Dir, err)
	}
	for _, s := range streams {
		if !s.IsDir() {
			continue
		}
		dir := path.Join(Dir, s.Name())
		files, err := fs.ReadDir(fsys, dir)
		if err != nil {
			return fail("cannot read", dir, err)
		}
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			rel := path.Join(dir, f.Name())
			raw, err := fs.ReadFile(fsys, rel)
			if err != nil {
				return fail("cannot read record", rel, err)
			}
			r, err := Parse(raw)
			if err != nil {
				return fail("malformed verify-outcome record", rel, err)
			}
			add(r, f.Name(), "record:"+path.Join(label, rel))
		}
	}
	logs, _ := fs.Glob(fsys, "docs/streams/verify-outcomes*.jsonl")
	for _, rel := range logs {
		raw, err := fs.ReadFile(fsys, rel)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return fail("cannot read", rel, err)
		}
		for line := range bytes.SplitSeq(raw, []byte("\n")) {
			if r, err := Parse(line); err == nil && r.FileName() != "" {
				add(r, r.FileName(), "legacy:"+path.Join(label, rel))
			}
		}
	}
	return records, nil
}
