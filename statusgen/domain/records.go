// Package domain holds the subject of an operation and pure records that are bound to it: who made a
// piece of evidence, and what an assessment was about. No result authorizes an effect, records a
// human act, or advances a lifecycle.
package domain

import (
	"regexp"

	"github.com/medici-finance/assay/statusgen/workref"
)

// Refusal carries a stable code and three-state outcome, never input values.
type Refusal struct {
	Code  string
	State string
}

func (r *Refusal) Error() string { return r.State + ": " + r.Code }
func refuse(code string) error   { return &Refusal{code, "checked-failed"} }
func unknown(code string) error  { return &Refusal{code, "could-not-check"} }

// EvidenceRevision is the revision the brief at the judged base carries for
// Evidence: its explicit version: when declared (version > 0), else 1 for a
// brief-v2-or-later schema, else none (zero) for brief-v1.
func EvidenceRevision(schema string, version uint64) uint64 {
	if version > 0 {
		return version
	}
	if schema == "" || schema == "brief-v1" {
		return 0
	}
	return 1
}

// CheckSubject compares the approved subject, rebuilt from the brief at the
// judged base, with the subject the Evidence presents. A different subject is
// checked-failed; an approved revision met by a presented reference with none
// is could-not-check, so a normalized legacy id never erases a revision. It
// replaces no other check: AcceptanceBinding.Validate still binds the candidate.
func CheckSubject(approved, presented workref.Subject) error {
	if approved.Revision != 0 && presented.Revision == 0 && approved.LogicalKey == presented.LogicalKey {
		return unknown("work-subject")
	}
	if !workref.SameSubject(approved, presented) {
		return refuse("work-subject")
	}
	return nil
}

var (
	objectRE = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	digestRE = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	repoRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// Candidate names a frozen input. Branch names and paths are not subjects.
// Digests identify content, not authenticity, cleanliness or authorization.
type Candidate struct {
	Repository     string `json:"repository"`
	BaseCommit     string `json:"base-commit"`
	BaseTree       string `json:"base-tree"`
	Commit         string `json:"commit"`
	Tree           string `json:"tree"`
	ManifestDigest string `json:"manifest-digest"`
}

func (c Candidate) Validate() error {
	if !repoRE.MatchString(c.Repository) || !digestRE.MatchString(c.ManifestDigest) {
		return refuse("candidate-shape")
	}
	for _, oid := range []string{c.BaseCommit, c.BaseTree, c.Commit, c.Tree} {
		if !objectRE.MatchString(oid) {
			return refuse("candidate-object")
		}
	}
	if len(c.BaseCommit) != len(c.Commit) || len(c.BaseTree) != len(c.Commit) || len(c.Tree) != len(c.Commit) {
		return refuse("candidate-object-format")
	}
	return nil
}
