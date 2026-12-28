package evaluation

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

var (
	hex64Re    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	objectIDRe = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ComparisonSubject is fixed by the reviewed definition and delivery resolver.
// It is never derived from a row's output. Digests are full lowercase hex.
type ComparisonSubject struct {
	Repo, Brief, Row                                    string
	Version                                             int
	Marked                                              bool
	Kind, Fault, Assertion                              string
	Parent, Delivery, Source                            string
	Ruling, FaultMerge                                  string
	CheckDigest, RunnerDigest, CleanDigest, FaultDigest string
}

func (s ComparisonSubject) complete() bool {
	for _, field := range []string{s.Repo, s.Brief, s.Row, s.Fault, s.Assertion, s.Ruling} {
		if field == "" || strings.TrimSpace(field) != field {
			return false
		}
	}
	for _, id := range []string{s.Parent, s.Delivery, s.Source, s.FaultMerge} {
		if !objectIDRe.MatchString(id) || len(id) != len(s.Parent) || strings.Trim(id, "0") == "" {
			return false
		}
	}
	for _, digest := range []string{s.CheckDigest, s.RunnerDigest, s.CleanDigest, s.FaultDigest} {
		if !hex64Re.MatchString(digest) || strings.Trim(digest, "0") == "" {
			return false
		}
	}
	return s.Version > 0 && s.Parent != s.Delivery && s.CleanDigest != s.FaultDigest
}

// ControlAdmission comes from the independently checked verifier record.
type ControlAdmission struct{ Run, Issue, Source, Model, Tier string }

// IndependentAdmissions is shared with the coordinator. Its row 10 and
// full-table requirements remain with that caller.
func IndependentAdmissions(x, y ControlAdmission) bool {
	for _, a := range []ControlAdmission{x, y} {
		for _, f := range []string{a.Run, a.Issue, a.Source, a.Model} {
			if f == "" || strings.TrimSpace(f) != f {
				return false
			}
		}
		if a.Tier != "strong" && a.Tier != "any" {
			return false
		}
	}
	return (x.Tier == "strong" || y.Tier == "strong") && x.Run != y.Run && x.Issue != y.Issue && !strings.EqualFold(x.Model, y.Model) && x.Source == y.Source
}

// ComparisonAuthority is a fresh reading of the independently reviewed
// merge and the exact unedited decision comment. Never deserialize these
// facts from a witness or cache them across reads. The adapter supplies
// positive Unix seconds from the forge and admission records. Missing,
// unparseable or equal timestamps cannot prove strict ordering.
type ComparisonAuthority struct {
	Policy                                 string
	Reviewed, Approved                     ComparisonSubject
	MergedAt, ApprovedAt                   int64
	IndependentReview, MappedHuman, Edited bool
	Approval                               string
}

// ComparisonStep represents a sealed observation after the adapter checked
// retained bytes against the independently admitted step, in order.
type ComparisonStep struct {
	InputDigest, OutputDigest string
	RetainedOutput            []byte `json:"-"`
	Result                    BaseObservation
	Reason                    string
}

type ComparisonRun struct {
	Subject    ComparisonSubject
	Approval   string
	Verifier   ControlAdmission
	AdmittedAt int64
	Steps      [3]ComparisonStep
}

// ComparisonProblem checks option 1b for either table. An empty result only
// establishes the comparison. It never converts the historical result to
// red or supplies the ordinary table, provenance or acceptance checks.
func ComparisonProblem(s ComparisonSubject, parent, delivery BaseObservation, a ComparisonAuthority, runs []ComparisonRun) string {
	if !s.complete() || a.Policy != "1b" || delivery != BaseMatch {
		return "definition"
	}
	switch s.Kind {
	case "change":
		if parent != BaseMismatch {
			return "parent"
		}
	case "preservation":
		if parent != BaseMatch {
			return "parent"
		}
	case "delivery-range":
		if parent != BaseParentRefusal {
			return "parent"
		}
	default:
		return "kind"
	}
	if a.Reviewed != s || !a.IndependentReview || a.MergedAt <= 0 {
		return "review"
	}
	if a.Approved != s || !a.MappedHuman || a.Edited || strings.TrimSpace(a.Approval) == "" || a.ApprovedAt <= a.MergedAt {
		return "approval"
	}
	if len(runs) != 2 || !IndependentAdmissions(runs[0].Verifier, runs[1].Verifier) {
		return "independence"
	}
	for _, r := range runs {
		if r.Subject != s || r.Approval != a.Approval || r.Verifier.Source != s.Source || r.AdmittedAt <= a.ApprovedAt {
			return "admission"
		}
		for i, step := range r.Steps {
			input, result, reason := s.CleanDigest, BaseMatch, ""
			if i == 1 {
				input, result, reason = s.FaultDigest, BaseMismatch, s.Assertion
			}
			if step.InputDigest != input || step.Result != result || step.Reason != reason {
				return "observation"
			}
			if step.RetainedOutput == nil || step.OutputDigest != sha256Hex(step.RetainedOutput) {
				return "output"
			}
		}
	}
	return ""
}
