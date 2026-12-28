package domain

import (
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/workref"
)

// WorkIdentity qualifies the existing work, instance, node and attempt IDs.
// Paths are deliberately absent.
type WorkIdentity struct {
	Brief    string `json:"brief"`
	Instance string `json:"instance"`
	Node     string `json:"node"`
	Attempt  string `json:"attempt"`
}

var (
	instanceRE = regexp.MustCompile(`^inst-[a-z0-9][a-z0-9-]{2,62}$`)
	nodeRE     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	ordinalRE  = regexp.MustCompile(`^[1-9][0-9]*$`)
)

func (w WorkIdentity) Validate() error {
	if _, err := workref.Resolve(w.Brief, nil, workref.Registry{}, workref.LegacyQualified); err != nil {
		return refuse("work-identity")
	}
	node, ofInstance := strings.CutPrefix(w.Node, w.Instance+".")
	if !instanceRE.MatchString(w.Instance) || !ofInstance || !nodeRE.MatchString(node) {
		return refuse("instance-identity")
	}
	if n, ofNode := strings.CutPrefix(w.Attempt, w.Node+".a"); !ofNode || !ordinalRE.MatchString(n) {
		return refuse("attempt-identity")
	}
	return nil
}

// AcceptanceBinding is the accepted definition of the work and the candidate it was bound to.
type AcceptanceBinding struct {
	Version   uint64    `json:"version"`
	Digest    string    `json:"digest"`
	Candidate Candidate `json:"candidate"`
}

func (b AcceptanceBinding) Validate(c Candidate) error {
	for _, c := range []Candidate{b.Candidate, c} {
		if err := c.Validate(); err != nil {
			return err
		}
	}
	if b.Candidate != c {
		return refuse("candidate-mismatch")
	}
	if b.Version == 0 || !digestRE.MatchString(b.Digest) {
		return refuse("acceptance-shape")
	}
	return nil
}

// Generation counts how often a judgement was asked for, and which of them this one is.
type Generation struct {
	Requested uint64 `json:"requested"`
	Recorded  uint64 `json:"recorded"`
}

func (g Generation) checkCurrent() error {
	switch {
	case g.Requested == 0 || g.Recorded == 0:
		return refuse("generation-shape")
	case g.Recorded != g.Requested:
		return refuse("stale-generation")
	}
	return nil
}

// Record is the work as it stands now: what a judgement of it has to be about.
type Record struct {
	Work       WorkIdentity       `json:"work"`
	Candidate  Candidate          `json:"candidate"`
	Acceptance *AcceptanceBinding `json:"acceptance,omitempty"`
	Generation Generation         `json:"generation"`
}

func (r Record) Validate() error {
	if err := r.Work.Validate(); err != nil {
		return err
	}
	if r.Acceptance != nil {
		return r.Acceptance.Validate(r.Candidate)
	}
	return r.Candidate.Validate()
}

// Assessment says which work, candidate and definition somebody judged. The gate gives the verdict;
// this only binds one to its subject.
type Assessment struct {
	Work              WorkIdentity `json:"work"`
	Candidate         Candidate    `json:"candidate"`
	AcceptanceVersion uint64       `json:"acceptance-version"`
	AcceptanceDigest  string       `json:"acceptance-digest"`
	Generation        uint64       `json:"generation"`
}

// CheckCurrent refuses a historical result at a new subject, definition or
// reevaluation generation. This is a binding check, not authentication of a result.
func (a Assessment) CheckCurrent(r Record) error {
	if err := r.Validate(); err != nil {
		return err
	}
	if err := r.Generation.checkCurrent(); err != nil {
		return err
	}
	switch {
	case a.Generation != r.Generation.Requested:
		return refuse("stale-generation")
	case a.Work != r.Work || a.Candidate != r.Candidate:
		return refuse("assessment-subject")
	case r.Acceptance == nil || a.AcceptanceVersion != r.Acceptance.Version || a.AcceptanceDigest != r.Acceptance.Digest:
		return refuse("assessment-acceptance")
	}
	return nil
}

func timestamp(s string) bool {
	t, e := time.Parse(time.RFC3339, s)
	return e == nil && t.UTC().Format(time.RFC3339) == s
}
