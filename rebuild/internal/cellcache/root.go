package cellcache

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// root is an open cache directory. Every read of it stays on its device and belongs to this user.
type root struct {
	*os.Root
	dev uint64
}

func openRoot(path string) (r root, err error) {
	if r.Root, err = os.OpenRoot(path); err != nil {
		return r, err
	}
	info, err := r.Stat(".")
	if err == nil {
		r.dev, _, err = identity(info)
	}
	if err != nil {
		r.Close()
	}
	return r, err
}

// meta reads a small file, and refuses one that is replaced while it is opened.
func (r root) meta(name string, most int64) ([]byte, error) {
	invalid := fmt.Errorf("invalid cache metadata file %s", name)
	was, err := r.Lstat(name)
	if err != nil {
		return nil, err
	}
	if checkEntry(was, r.dev) != nil || !was.Mode().IsRegular() || was.Size() > most {
		return nil, invalid
	}
	f, err := r.OpenFile(name, os.O_RDONLY|noBlock, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	now, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if checkEntry(now, r.dev) != nil || !now.Mode().IsRegular() {
		return nil, invalid
	}
	if !os.SameFile(was, now) {
		return nil, fmt.Errorf("cache metadata file %s changed during the read", name)
	}
	b, err := io.ReadAll(io.LimitReader(f, most+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > most {
		return nil, fmt.Errorf("oversized cache metadata file %s", name)
	}
	return b, nil
}

func marker(domain string) string { return schema + "\n" + domain + "\n" }

func (r root) ownedBy(domain string) bool {
	b, err := r.meta("owner", 1024)
	return err == nil && string(b) == marker(domain)
}

func (r root) lastReport() (rep Report, unreadable, malformed error) {
	b, err := r.meta("report.json", reportLimit)
	if err != nil {
		return rep, err, nil
	}
	return rep, nil, json.Unmarshal(b, &rep)
}

// adopt takes the policy out of a report, if it is the policy of the cache at path.
func (rep Report) adopt(path, domain string) (*Policy, error) {
	p := rep.Policy
	if p.Domain != domain {
		return nil, errors.New("recorded policy's trust domain does not match the root's ownership marker")
	}
	here, err := filepath.EvalSymlinks(path)
	there, err2 := filepath.EvalSymlinks(p.Root)
	if err != nil || err2 != nil || here != there {
		return nil, errors.New("recorded policy names a different cache root")
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &p, nil
}

// Load reads the policy that a marked cache runs under. It is nil for a directory that is missing or has no marker.
func Load(path string) (*Policy, error) {
	if err := validatePath(path); err != nil {
		return nil, err
	}
	r, err := openRoot(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer r.Close()
	owner, err := r.meta("owner", 1024)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(owner), "\n")
	if len(lines) != 3 || lines[0] != schema || lines[2] != "" {
		return nil, errors.New("cache ownership marker is not in this schema")
	}
	rep, unreadable, malformed := r.lastReport()
	switch {
	case unreadable != nil:
		return nil, fmt.Errorf("marked cache root has no readable report of the policy it runs under: %v", unreadable)
	case malformed != nil:
		return nil, fmt.Errorf("cache report is not parseable: %v", malformed)
	case rep.Schema != schema:
		return nil, errors.New("cache report is not in this schema")
	}
	return rep.adopt(path, lines[1])
}
