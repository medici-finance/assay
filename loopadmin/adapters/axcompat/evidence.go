package axcompat

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/loopadmin/runner"
)

// State is a claim's classification: the property its statement names was
// checked and holds, was checked and does not hold, or could not be checked.
type State string

const (
	CheckedClean  State = "checked-clean"
	CheckedFailed State = "checked-failed"
	CouldNotCheck State = "could-not-check"
)

// Boundary is where a credential is held relative to the task.
type Boundary string

const (
	// BoundaryNone: no credential reaches the task or its sandbox.
	BoundaryNone Boundary = "none"
	// BoundaryBrokered: the credential stays outside the sandbox and a
	// broker the task cannot read uses it on the task's behalf.
	BoundaryBrokered Boundary = "brokered"
	// BoundaryTaskVisible: the task, or anything in its sandbox, can read it.
	BoundaryTaskVisible Boundary = "task-visible"
)

// Decision is the production-readiness conclusion a report reaches.
type Decision string

const (
	Go      Decision = "go"
	NoGo    Decision = "no-go"
	Unknown Decision = "unknown"
)

// TrustGaps are the claims every production qualification needs checked-clean.
// A missing one leaves the decision unknown.
var TrustGaps = []string{
	"control-api-access",
	"debug-execution",
	"credential-custody",
	"network-enforcement",
	"cancellation",
	"duplicate-launch",
}

// Source is the pinned upstream the excerpts were taken from.
type Source struct {
	Repository    string `json:"repository"`
	Revision      string `json:"revision"`
	CommitDate    string `json:"commit_date"`
	License       string `json:"license"`
	LicensePath   string `json:"license_path"`
	LicenseSHA256 string `json:"license_sha256"`
	Copyright     string `json:"copyright"`
}

// Excerpt is one retained byte range of one upstream file.
type Excerpt struct {
	ID            string `json:"id"`
	Path          string `json:"path"`
	Lines         string `json:"lines"`
	FileSHA256    string `json:"file_sha256"`
	FileBlob      string `json:"file_blob"`
	Excerpt       string `json:"excerpt"`
	ExcerptSHA256 string `json:"excerpt_sha256"`
}

// Manifest is testdata/axcompat/manifest.json.
type Manifest struct {
	Note     string    `json:"note"`
	Source   Source    `json:"source"`
	Excerpts []Excerpt `json:"excerpts"`
}

// Ref points a claim at the exact text of one excerpt that backs it.
type Ref struct {
	Excerpt string `json:"excerpt"`
	Quote   string `json:"quote"`
}

// Claim is one classified statement about AX at the pinned revision.
type Claim struct {
	ID        string   `json:"id"`
	Statement string   `json:"statement"`
	State     State    `json:"state"`
	Boundary  Boundary `json:"boundary,omitempty"`
	Evidence  []Ref    `json:"evidence"`
}

type claimFile struct {
	Claims []Claim `json:"claims"`
}

// Evidence is a loaded manifest, its claims and the excerpt bytes as found.
// An excerpt that could not be read is held as nil: it backs nothing.
type Evidence struct {
	Manifest Manifest
	Claims   []Claim
	texts    map[string][]byte
}

// Result is one claim's evaluated classification. Recorded is what the claim
// file says; State is what the evidence supports.
type Result struct {
	Claim    string
	Recorded State
	State    State
	Note     string
}

// Report is an evaluated claim set and the decision it supports.
type Report struct {
	Revision string
	Results  []Result
	Decision Decision
}

// ErrEvidence is a manifest or claim file that does not validate.
var ErrEvidence = errors.New("axcompat: evidence does not validate")

var (
	sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)
	gitObject = regexp.MustCompile(`^[0-9a-f]{40}$`)
	lineRange = regexp.MustCompile(`^[1-9][0-9]*-[1-9][0-9]*$`)
)

// LoadEvidence reads manifest.json, claims.json and every excerpt from fsys.
// It refuses a manifest or claim file that does not validate. It does not
// check excerpt hashes: Evaluate does, claim by claim, so a mutated source
// invalidates exactly the claims it backs.
func LoadEvidence(fsys fs.FS) (Evidence, error) {
	var ev Evidence
	if err := readStrict(fsys, "manifest.json", &ev.Manifest); err != nil {
		return Evidence{}, err
	}
	var cf claimFile
	if err := readStrict(fsys, "claims.json", &cf); err != nil {
		return Evidence{}, err
	}
	ev.Claims = cf.Claims
	if err := ev.validate(); err != nil {
		return Evidence{}, err
	}
	ev.texts = map[string][]byte{}
	for _, x := range ev.Manifest.Excerpts {
		b, err := fs.ReadFile(fsys, x.Excerpt)
		if err != nil {
			b = nil
		}
		ev.texts[x.ID] = b
	}
	return ev, nil
}

func readStrict(fsys fs.FS, name string, v any) error {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return fmt.Errorf("%w: %s unreadable", ErrEvidence, name)
	}
	if err := runner.DecodeStrict(b, v); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrEvidence, name, err)
	}
	return nil
}

func (ev Evidence) validate() error {
	s := ev.Manifest.Source
	switch {
	case s.Revision != Revision:
		return fmt.Errorf("%w: source.revision is not the pinned revision", ErrEvidence)
	case blank(s.Repository) || blank(s.License) || blank(s.LicensePath) || blank(s.Copyright):
		return fmt.Errorf("%w: source attribution incomplete", ErrEvidence)
	case !sha256Hex.MatchString(s.LicenseSHA256):
		return fmt.Errorf("%w: source.license_sha256", ErrEvidence)
	case len(ev.Manifest.Excerpts) == 0:
		return fmt.Errorf("%w: no excerpts", ErrEvidence)
	}
	excerpts := map[string]bool{}
	for i, x := range ev.Manifest.Excerpts {
		at := fmt.Sprintf("excerpts[%d]", i)
		clean := path.Clean(x.Excerpt)
		switch {
		case blank(x.ID) || excerpts[x.ID]:
			return fmt.Errorf("%w: %s.id blank or repeated", ErrEvidence, at)
		case blank(x.Path) || !lineRange.MatchString(x.Lines):
			return fmt.Errorf("%w: %s path or lines", ErrEvidence, at)
		case !sha256Hex.MatchString(x.FileSHA256) || !gitObject.MatchString(x.FileBlob) || !sha256Hex.MatchString(x.ExcerptSHA256):
			return fmt.Errorf("%w: %s hashes", ErrEvidence, at)
		case clean != x.Excerpt || !strings.HasPrefix(clean, "excerpts/") || !fs.ValidPath(clean):
			return fmt.Errorf("%w: %s.excerpt", ErrEvidence, at)
		}
		excerpts[x.ID] = true
	}
	claims := map[string]bool{}
	for i, c := range ev.Claims {
		at := fmt.Sprintf("claims[%d]", i)
		switch {
		case blank(c.ID) || claims[c.ID]:
			return fmt.Errorf("%w: %s.id blank or repeated", ErrEvidence, at)
		case blank(c.Statement):
			return fmt.Errorf("%w: %s.statement", ErrEvidence, at)
		case c.State != CheckedClean && c.State != CheckedFailed && c.State != CouldNotCheck:
			return fmt.Errorf("%w: %s.state", ErrEvidence, at)
		case c.Boundary != "" && c.Boundary != BoundaryNone && c.Boundary != BoundaryBrokered && c.Boundary != BoundaryTaskVisible:
			return fmt.Errorf("%w: %s.boundary", ErrEvidence, at)
		case c.ID == "credential-custody" && c.Boundary == "":
			return fmt.Errorf("%w: %s.boundary required for custody", ErrEvidence, at)
		case len(c.Evidence) == 0:
			return fmt.Errorf("%w: %s.evidence", ErrEvidence, at)
		}
		for j, r := range c.Evidence {
			if !excerpts[r.Excerpt] || blank(r.Quote) {
				return fmt.Errorf("%w: %s.evidence[%d]", ErrEvidence, at, j)
			}
		}
		claims[c.ID] = true
	}
	return nil
}

// Evaluate classifies every claim from its evidence. A claim any of whose
// references does not dereference to its excerpt's exact recorded bytes and
// quoted text is could-not-check, whatever the claim file records. A custody
// claim whose boundary leaves the credential readable by the task is never
// checked-clean.
func Evaluate(ev Evidence) Report {
	rep := Report{Revision: ev.Manifest.Source.Revision}
	byID := map[string]Excerpt{}
	for _, x := range ev.Manifest.Excerpts {
		byID[x.ID] = x
	}
	states := map[string]State{}
	for _, c := range ev.Claims {
		r := Result{Claim: c.ID, Recorded: c.State, State: c.State}
		switch {
		case !ev.bound(c, byID):
			r.State, r.Note = CouldNotCheck, "evidence does not match the pinned excerpt"
		case c.ID == "credential-custody" && c.State == CheckedClean && !boundaryQualifies(c.Boundary):
			r.State, r.Note = CheckedFailed, "a task-readable credential is not a custody boundary"
		}
		states[c.ID] = r.State
		rep.Results = append(rep.Results, r)
	}
	rep.Decision = decide(states)
	return rep
}

// bound reports whether every reference of c dereferences to its excerpt's
// exact recorded bytes and contains the quoted text.
func (ev Evidence) bound(c Claim, byID map[string]Excerpt) bool {
	for _, ref := range c.Evidence {
		x, ok := byID[ref.Excerpt]
		b := ev.texts[ref.Excerpt]
		if !ok || b == nil {
			return false
		}
		if digest(b) != x.ExcerptSHA256 {
			return false
		}
		if !bytes.Contains(b, []byte(ref.Quote)) {
			return false
		}
	}
	return true
}

// boundaryQualifies reports whether a credential boundary keeps the credential
// out of the task's reach.
func boundaryQualifies(b Boundary) bool {
	switch b {
	case BoundaryNone, BoundaryBrokered:
		return true
	}
	return false
}

// decide is no-go when any claim failed, unknown when any claim or required
// trust gap could not be checked, and go only when every one is checked-clean.
func decide(states map[string]State) Decision {
	d := Go
	for _, id := range TrustGaps {
		if _, ok := states[id]; !ok {
			d = Unknown
		}
	}
	for _, s := range states {
		switch s {
		case CheckedFailed:
			return NoGo
		case CouldNotCheck:
			d = Unknown
		}
	}
	return d
}

// State returns a claim's evaluated state, or could-not-check when the report
// has no such claim.
func (r Report) State(claim string) State {
	for _, x := range r.Results {
		if x.Claim == claim {
			return x.State
		}
	}
	return CouldNotCheck
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
