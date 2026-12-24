package handoff

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// What one run reads at most. Results past maxResults are cut, and the receipt says so.
const (
	maxFiles      = 20000
	maxFileBytes  = 1 << 20
	maxTotalBytes = 256 << 20
	maxResults    = 2000
)

// These are unnamed types because the JSON decoder prints a field's type when a snapshot has the wrong one.
type (
	sourceEntry = struct {
		ID       string `json:"id"`
		Cell     string `json:"cell"`
		Repo     string `json:"repo"`
		Role     string `json:"role"`
		Required bool   `json:"required"`
	}
	declaredEdge = struct {
		Subject string `json:"subject"`
		Edge    string `json:"edge"`
		Term    string `json:"term"`
		Locator string `json:"locator"`
		Version string `json:"version"`
	}
	claimEntry = struct {
		Subject       string `json:"subject"`
		Claim         string `json:"claim"`
		BriefRevision string `json:"brief_revision"`
		ObservedAt    string `json:"observed_at"`
		Owner         string `json:"owner"`
		Checkpoint    string `json:"checkpoint"`
	}
	productInput = struct {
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
	}
)

type snapshotFile struct {
	DeclaredBy   string          `json:"declared_by"`
	Target       json.RawMessage `json:"target"`
	Terms        []string        `json:"terms"`
	DecidingRole string          `json:"deciding_role"`
	Sources      []sourceEntry   `json:"sources"`
	Edges        []declaredEdge  `json:"edges"`
	Claims       []claimEntry    `json:"claims"`
	Proposals    []string        `json:"proposals"`
	Product      *productInput   `json:"product"`
}

type Snapshot struct {
	snapshotFile
	target    Target
	sources   []source
	proposals []proposal
}

// A source is one repository's plans ("plan") or its engineering guidelines ("guideline").
type source struct {
	sourceEntry
	unavailable bool
	files       map[string][]byte
}

type proposal struct {
	locator string
	*Handoff
}

func snapshotErr(format string, a ...any) error { return fmt.Errorf("snapshot: "+format, a...) }

// Load reads snapshot.json, the proposals it names, and sources/<id>/ for each source. A source that cannot be read
// whole is unavailable, which is a stated gap; anything else wrong is an error.
func Load(fsys fs.FS) (*Snapshot, error) {
	raw, err := readLimited(fsys, "snapshot.json")
	if err != nil {
		return nil, snapshotErr("snapshot.json: %v", err)
	}
	s := &Snapshot{}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s.snapshotFile); err != nil {
		return nil, snapshotErr("snapshot.json: %v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, snapshotErr("snapshot.json: trailing data after the snapshot object")
	}
	if len(s.Target) == 0 {
		return nil, snapshotErr("target: required field is absent")
	}
	tree, err := parseStrict(s.Target)
	if err != nil {
		return nil, snapshotErr("target: %v", err)
	}
	if err := new(decoder).decode(&s.target, tree, "$.target"); err != nil {
		return nil, snapshotErr("%v", err)
	}
	for _, p := range s.Proposals {
		if !fs.ValidPath(p) || p == "." {
			return nil, snapshotErr("proposal %q is not a path inside the snapshot", p)
		}
		b, err := readLimited(fsys, p)
		var h *Handoff
		if err == nil {
			h, err = DecodeHandoff(b)
		}
		if err != nil {
			return nil, snapshotErr("proposal %s: %v", p, err)
		}
		s.proposals = append(s.proposals, proposal{p, h})
	}
	if err := s.validate(); err != nil {
		return nil, err
	}
	for _, e := range s.Sources {
		files, ok := readSource(fsys, "sources/"+e.ID)
		s.sources = append(s.sources, source{e, !ok, files})
	}
	return s, nil
}

// fullID completes a brief reference to its four parts.
func fullID(ref string, declaring *workref.Context) (string, *workref.Context, error) {
	r, err := workref.ResolveQualified(ref, declaring)
	return r.Compatibility, &workref.Context{Cell: r.Cell, Repo: r.Repo}, err
}

// validate also completes every brief reference, so that identities compare as text from here on.
func (s *Snapshot) validate() error {
	id, decl, err := fullID(s.DeclaredBy, nil)
	if err != nil {
		return snapshotErr("declared_by: %v", err)
	}
	s.DeclaredBy = id
	if err := checkTarget(s.target); err != nil {
		return snapshotErr("%v", err)
	}
	if !nameRe.MatchString(s.DecidingRole) {
		return snapshotErr("deciding_role %q is not a role name", s.DecidingRole)
	}
	for _, t := range s.Terms {
		if !locatorRe.MatchString(t) {
			return snapshotErr("term %q is empty or carries whitespace", t)
		}
	}
	ids := map[string]bool{}
	for _, src := range s.Sources {
		switch {
		case !nameRe.MatchString(src.ID):
			return snapshotErr("source id %q is not a name", src.ID)
		case ids[src.ID]:
			return snapshotErr("source %q is listed twice", src.ID)
		case !segmentRe.MatchString(src.Cell) || !segmentRe.MatchString(src.Repo):
			return snapshotErr("source %q: cell and repo are lower-case names", src.ID)
		case src.Role != "plan" && src.Role != "guideline":
			return snapshotErr("source %q: role %q is not plan or guideline", src.ID, src.Role)
		}
		ids[src.ID] = true
	}
	edges := strings.Fields(reflect.TypeFor[Relationship]().Field(1).Tag.Get("one"))
	for i := range s.Edges {
		e := &s.Edges[i]
		if e.Subject, _, err = fullID(e.Subject, decl); err != nil {
			return snapshotErr("edge %d subject: %v", i, err)
		}
		switch {
		case !slices.Contains(edges, e.Edge):
			return snapshotErr("edge %d: %q is not one of %v", i, e.Edge, edges)
		case !locatorRe.MatchString(e.Term) || !locatorRe.MatchString(e.Locator):
			return snapshotErr("edge %d: term and locator are non-empty and carry no whitespace", i)
		case e.Version != "" && !locatorRe.MatchString(e.Version):
			return snapshotErr("edge %d: version carries whitespace", i)
		}
	}
	for i := range s.Claims {
		c := &s.Claims[i]
		if c.Subject, _, err = fullID(c.Subject, decl); err != nil {
			return snapshotErr("claim %d subject: %v", i, err)
		}
		switch {
		case !locatorRe.MatchString(c.Claim):
			return snapshotErr("claim %d: claim is a non-empty locator", i)
		case !revisionRe.MatchString(c.BriefRevision):
			return snapshotErr("claim %d: brief_revision is 7-64 lower-case hex", i)
		case !timeRe.MatchString(c.ObservedAt):
			return snapshotErr("claim %d: observed_at is a UTC timestamp", i)
		case !nameRe.MatchString(c.Owner):
			return snapshotErr("claim %d: owner is a role name", i)
		case !textRe.MatchString(c.Checkpoint):
			return snapshotErr("claim %d: checkpoint is non-blank text", i)
		}
	}
	if s.Product == nil {
		return nil
	}
	seen := map[string]bool{}
	for i, t := range s.Product.Targets {
		k := t.Outcome + "@" + t.Revision
		switch {
		case !outcomeRe.MatchString(t.Outcome):
			return snapshotErr("product target %d: outcome %q is not <cell>:<repo>:REQ-<slug>", i, t.Outcome)
		case !nameRe.MatchString(t.Revision):
			return snapshotErr("product target %d: revision %q is not a revision name", i, t.Revision)
		case t.Approval != "approved" && t.Approval != "unapproved" && t.Approval != "unavailable":
			return snapshotErr("product target %d: approval %q is not approved, unapproved or unavailable", i, t.Approval)
		case !locatorRe.MatchString(t.Reference):
			return snapshotErr("product target %d: reference is a non-empty locator", i)
		case seen[k]:
			return snapshotErr("product target %s is listed twice", k)
		}
		seen[k] = true
	}
	for i := range s.Product.Relationships {
		r := &s.Product.Relationships[i]
		if r.Subject, _, err = fullID(r.Subject, decl); err != nil {
			return snapshotErr("product relationship %d subject: %v", i, err)
		}
		if !outcomeRe.MatchString(r.Outcome) {
			return snapshotErr("product relationship %d: outcome %q is not <cell>:<repo>:REQ-<slug>", i, r.Outcome)
		}
		k := r.Subject + " " + r.Outcome
		if seen[k] {
			return snapshotErr("product relationship %d: %s to %s is listed twice", i, r.Subject, r.Outcome)
		}
		seen[k] = true
	}
	return nil
}

func readLimited(fsys fs.FS, name string) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if err == nil && len(b) > maxFileBytes {
		err = fmt.Errorf("larger than the %d-byte read limit", maxFileBytes)
	}
	return b, err
}

// readSource reads every regular .md file outside dot directories, or nothing when one cannot be read or a limit is passed.
func readSource(fsys fs.FS, dir string) (map[string][]byte, bool) {
	if st, err := fs.Stat(fsys, dir); err != nil || !st.IsDir() {
		return nil, false
	}
	files, total := map[string][]byte{}, 0
	err := fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && p != dir && strings.HasPrefix(d.Name(), "."):
			return fs.SkipDir
		case d.IsDir() || !d.Type().IsRegular() || path.Ext(d.Name()) != ".md":
			return nil
		}
		b, err := readLimited(fsys, p)
		if total += len(b); err == nil && (len(files) >= maxFiles || total > maxTotalBytes) {
			err = fmt.Errorf("%s: past the read limits", dir)
		}
		files[strings.TrimPrefix(p, dir+"/")] = b
		return err
	})
	if err != nil {
		return nil, false
	}
	return files, true
}
