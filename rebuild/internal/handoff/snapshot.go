package handoff

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// Read limits of a snapshot, and the most results that a query keeps.
const (
	maxFiles   = 20000
	maxFile    = 1 << 20
	maxTotal   = 256 << 20
	maxResults = 2000
)

// snapshotFile is snapshot.json. Its names and shape show in the text of a decoding error.
type snapshotFile struct {
	DeclaredBy   string          `json:"declared_by"`
	Target       json.RawMessage `json:"target"`
	Terms        []string        `json:"terms"`
	DecidingRole string          `json:"deciding_role"`
	Sources      []struct {
		ID       string `json:"id"`
		Cell     string `json:"cell"`
		Repo     string `json:"repo"`
		Role     string `json:"role"`
		Required bool   `json:"required"`
	} `json:"sources"`
	Edges []struct {
		Subject string `json:"subject"`
		Edge    string `json:"edge"`
		Term    string `json:"term"`
		Locator string `json:"locator"`
		Version string `json:"version"`
	} `json:"edges"`
	Claims []struct {
		Subject       string `json:"subject"`
		Claim         string `json:"claim"`
		BriefRevision string `json:"brief_revision"`
		ObservedAt    string `json:"observed_at"`
		Owner         string `json:"owner"`
		Checkpoint    string `json:"checkpoint"`
	} `json:"claims"`
	Proposals []string `json:"proposals"`
	Product   *struct {
		Targets []struct {
			Outcome   string `json:"outcome"`
			Revision  string `json:"revision"`
			Approval  string `json:"approval"`
			Reference string `json:"reference"`
		} `json:"targets"`
		Relationships []struct {
			Subject string `json:"subject"`
			Outcome string `json:"outcome"`
		} `json:"relationships"`
	} `json:"product"`
}

// Snapshot is the plan and the guidelines as they are now: a declaration, and the files of each source.
type Snapshot struct {
	snapshotFile
	by        workref.Identity
	target    Target
	files     map[string]map[string][]byte // by source; none for a source that could not be read
	proposals []*Handoff                   // as Proposals names them
}

func bad(format string, a ...any) error { return fmt.Errorf("snapshot: "+format, a...) }

func Load(from fs.FS) (*Snapshot, error) {
	raw, err := readFile(from, "snapshot.json")
	if err != nil {
		return nil, bad("snapshot.json: %v", err)
	}
	s := &Snapshot{files: map[string]map[string][]byte{}}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s.snapshotFile); err != nil {
		return nil, bad("snapshot.json: %v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, bad("snapshot.json: trailing data after the snapshot object")
	}
	if len(s.Target) == 0 {
		return nil, bad("target: required field is absent")
	}
	tree, err := parse(s.Target)
	if err != nil {
		return nil, bad("target: %v", err)
	}
	if err := new(reader).record(tree, "$.target", &s.target); err != nil {
		return nil, bad("%v", err)
	}
	for _, p := range s.Proposals {
		if !fs.ValidPath(p) || p == "." {
			return nil, bad("proposal %q is not a path inside the snapshot", p)
		}
		raw, err := readFile(from, p)
		if err != nil {
			return nil, bad("proposal %s: %v", p, err)
		}
		h, err := Decode(raw)
		if err != nil {
			return nil, bad("proposal %s: %v", p, err)
		}
		s.proposals = append(s.proposals, h)
	}
	if err := s.check(); err != nil {
		return nil, err
	}
	for _, src := range s.Sources {
		if files := readSource(from, "sources/"+src.ID); files != nil {
			s.files[src.ID] = files
		}
	}
	return s, nil
}

var cellName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// check refuses a declaration with a wrong value, and completes the briefs it names.
func (s *Snapshot) check() (err error) {
	if s.by, err = qualified(s.DeclaredBy, nil); err != nil {
		return bad("declared_by: %v", err)
	}
	if err := s.target.check(); err != nil {
		return bad("%v", err)
	}
	if !is("role", s.DecidingRole) {
		return bad("deciding_role %q is not a role name", s.DecidingRole)
	}
	for _, t := range s.Terms {
		if !is("locator", t) {
			return bad("term %q is empty or carries whitespace", t)
		}
	}
	ids := map[string]bool{}
	for _, src := range s.Sources {
		switch {
		case !is("name", src.ID):
			return bad("source id %q is not a name", src.ID)
		case ids[src.ID]:
			return bad("source %q is listed twice", src.ID)
		case !cellName.MatchString(src.Cell) || !cellName.MatchString(src.Repo):
			return bad("source %q: cell and repo are lower-case names", src.ID)
		case src.Role != "plan" && src.Role != "guideline":
			return bad("source %q: role %q is not plan or guideline", src.ID, src.Role)
		}
		ids[src.ID] = true
	}
	subject := func(what string, i int, ref *string) error {
		id, err := qualified(*ref, &s.by)
		if err != nil {
			return bad("%s %d subject: %v", what, i, err)
		}
		*ref = name(id)
		return nil
	}
	for i := range s.Edges {
		e := &s.Edges[i]
		if err := subject("edge", i, &e.Subject); err != nil {
			return err
		}
		switch {
		case e.Edge == "" || strings.Contains(e.Edge, "|") || !strings.Contains("|"+edges+"|", "|"+e.Edge+"|"):
			return bad("edge %d: %q is not one of %v", i, e.Edge, strings.Split(edges, "|"))
		case !is("locator", e.Term) || !is("locator", e.Locator):
			return bad("edge %d: term and locator are non-empty and carry no whitespace", i)
		case e.Version != "" && !is("locator", e.Version):
			return bad("edge %d: version carries whitespace", i)
		}
	}
	for i := range s.Claims {
		c := &s.Claims[i]
		if err := subject("claim", i, &c.Subject); err != nil {
			return err
		}
		switch {
		case !is("locator", c.Claim):
			return bad("claim %d: claim is a non-empty locator", i)
		case !is("revision", c.BriefRevision):
			return bad("claim %d: brief_revision is 7-64 lower-case hex", i)
		case !is("time", c.ObservedAt):
			return bad("claim %d: observed_at is a UTC timestamp", i)
		case !is("role", c.Owner):
			return bad("claim %d: owner is a role name", i)
		case !is("text", c.Checkpoint):
			return bad("claim %d: checkpoint is non-blank text", i)
		}
	}
	if s.Product == nil {
		return nil
	}
	seen := map[string]bool{}
	for i, t := range s.Product.Targets {
		k := t.Outcome + "@" + t.Revision
		switch {
		case !is("outcome", t.Outcome):
			return bad("product target %d: outcome %q is not <cell>:<repo>:REQ-<slug>", i, t.Outcome)
		case !is("version", t.Revision):
			return bad("product target %d: revision %q is not a revision name", i, t.Revision)
		case t.Approval != approved && t.Approval != "unapproved" && t.Approval != "unavailable":
			return bad("product target %d: approval %q is not approved, unapproved or unavailable", i, t.Approval)
		case !is("locator", t.Reference):
			return bad("product target %d: reference is a non-empty locator", i)
		case seen[k]:
			return bad("product target %s is listed twice", k)
		}
		seen[k] = true
	}
	for i := range s.Product.Relationships {
		rel := &s.Product.Relationships[i]
		if err := subject("product relationship", i, &rel.Subject); err != nil {
			return err
		}
		k := rel.Subject + "\x00" + rel.Outcome
		if !is("outcome", rel.Outcome) {
			return bad("product relationship %d: outcome %q is not <cell>:<repo>:REQ-<slug>", i, rel.Outcome)
		}
		if seen[k] {
			return bad("product relationship %d: %s to %s is listed twice", i, rel.Subject, rel.Outcome)
		}
		seen[k] = true
	}
	return nil
}

func readFile(from fs.FS, name string) ([]byte, error) {
	f, err := from.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err == nil && len(b) > maxFile {
		err = fmt.Errorf("larger than the %d-byte read limit", maxFile)
	}
	if err != nil {
		return nil, err
	}
	return b, nil
}

// readSource reads a source's Markdown files: all of them within the limits, or none.
func readSource(from fs.FS, dir string) map[string][]byte {
	if st, err := fs.Stat(from, dir); err != nil || !st.IsDir() {
		return nil
	}
	files, total := map[string][]byte{}, 0
	err := fs.WalkDir(from, dir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && p != dir && strings.HasPrefix(d.Name(), "."):
			return fs.SkipDir
		case !d.Type().IsRegular() || path.Ext(d.Name()) != ".md":
			return nil
		case len(files) >= maxFiles:
			return fs.ErrInvalid
		}
		b, err := readFile(from, p)
		if err != nil {
			return err
		}
		if total += len(b); total > maxTotal {
			return fs.ErrInvalid
		}
		files[strings.TrimPrefix(p, dir+"/")] = b
		return nil
	})
	if err != nil {
		return nil
	}
	return files
}
