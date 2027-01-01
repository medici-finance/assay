package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/workref"
)

// A receipt says what was accepted, a comment that a person decided about it, and a policy who may.
const (
	MilestoneReceiptSchema   = "milestone-receipt-v1"
	MilestoneDecisionSchema  = "milestone-decision-v1"
	MilestoneAuthoritySchema = "milestone-authority-v1"
)

// Completeness is what an adapter found out about one fact.
type Completeness string

const (
	Present       Completeness = "present"
	Missing       Completeness = "missing" // looked, and it is not there
	CouldNotCheck Completeness = "could-not-check"
)

var uuidRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var criterionRE = regexp.MustCompile(`^C[0-9]{2,}$`)

// EvidencePointer is immutable, root-relative and exact. Anchor identifies a
// Verify row, witness or provenance record; a digest alone is not authority.
type EvidencePointer struct {
	Repository string `json:"repository"`
	Commit     string `json:"commit"`
	Path       string `json:"path"`
	Digest     string `json:"digest"`
	Anchor     string `json:"anchor"`
}

func (p EvidencePointer) Validate() error {
	if !repoRE.MatchString(p.Repository) || !objectRE.MatchString(p.Commit) || !digestRE.MatchString(p.Digest) || p.Path == "" || p.Path == "." || p.Path == ".." || path.IsAbs(p.Path) || path.Clean(p.Path) != p.Path || strings.HasPrefix(p.Path, "../") || strings.ContainsAny(p.Path, "\\\x00") {
		return refuse("milestone-pointer")
	}
	return nil
}
func ContentDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

type MilestoneSubject struct {
	Candidates    []Candidate `json:"candidates"`
	Artifacts     []string    `json:"artifacts"`
	Environment   string      `json:"environment"`
	Configuration string      `json:"configuration"`
	Interface     string      `json:"interface"`
	Profile       string      `json:"profile"`
}

func (s MilestoneSubject) validate() error {
	if s.Candidates == nil || s.Artifacts == nil || len(s.Candidates)+len(s.Artifacts) == 0 || !digestRE.MatchString(s.Environment) || !digestRE.MatchString(s.Configuration) || s.Interface == "" || s.Profile == "" {
		return refuse("milestone-subject")
	}
	seen := map[Candidate]bool{}
	for _, c := range s.Candidates {
		if e := c.Validate(); e != nil {
			return e
		}
		if seen[c] {
			return refuse("milestone-subject-duplicate")
		}
		seen[c] = true
	}
	for i, a := range s.Artifacts {
		if !digestRE.MatchString(a) || slices.Contains(s.Artifacts[:i], a) {
			return refuse("milestone-artifact")
		}
	}
	return nil
}

type MilestoneContributor struct {
	Brief    string            `json:"brief"`
	UUID     string            `json:"uuid"`
	Revision uint64            `json:"revision"`
	Source   EvidencePointer   `json:"source"`
	Evidence []EvidencePointer `json:"evidence"`
}
type MilestonePrerequisite struct {
	Milestone   string          `json:"milestone"`
	Manifest    string          `json:"manifest"`
	Decision    DecisionPointer `json:"decision"`
	Environment string          `json:"environment"`
	Interface   string          `json:"interface"`
	Profile     string          `json:"profile"`
}
type MilestoneCriterionResult struct {
	ID         string            `json:"id"`
	Result     string            `json:"result"`
	ObservedAt string            `json:"observed-at"`
	Verifier   Actor             `json:"verifier"`
	Provenance EvidencePointer   `json:"provenance"`
	Evidence   []EvidencePointer `json:"evidence"`
}
type MilestoneManifest struct {
	Schema        string                     `json:"schema"`
	Milestone     string                     `json:"milestone"`
	Contract      EvidencePointer            `json:"contract"`
	Subject       MilestoneSubject           `json:"subject"`
	Contributors  []MilestoneContributor     `json:"contributors"`
	Prerequisites []MilestonePrerequisite    `json:"prerequisites"`
	Criteria      []MilestoneCriterionResult `json:"criteria"`
	Authority     EvidencePointer            `json:"authority"`
	ObservedAt    string                     `json:"observed-at"`
	Evaluator     string                     `json:"evaluator"`
}

func (m MilestoneManifest) Validate() error {
	if m.Schema != MilestoneReceiptSchema {
		return unknown("milestone-schema")
	}
	if _, e := workref.Parse(m.Milestone, workref.TypedMilestone); e != nil {
		return refuse("milestone-identity")
	}
	if e := m.Subject.validate(); e != nil {
		return e
	}
	if m.Contributors == nil || m.Prerequisites == nil || m.Criteria == nil || len(m.Criteria) == 0 || !timestamp(m.ObservedAt) || m.Evaluator == "" {
		return refuse("milestone-manifest")
	}
	pointers := []EvidencePointer{m.Contract, m.Authority}
	seen := map[string]bool{}
	for _, c := range m.Contributors {
		r, e := workref.Parse(c.Brief, workref.TypedBrief)
		if e != nil || r.Cell == "" || r.Repo == "" || r.Revision != 0 || seen[c.Brief] || !uuidRE.MatchString(c.UUID) || c.Revision == 0 || len(c.Evidence) == 0 {
			return refuse("milestone-contributor")
		}
		seen[c.Brief] = true
		pointers = append(pointers, c.Source)
		pointers = append(pointers, c.Evidence...)
	}
	seen = map[string]bool{}
	for _, p := range m.Prerequisites {
		if _, e := workref.Parse(p.Milestone, workref.TypedMilestone); e != nil {
			return refuse("milestone-prerequisite")
		}
		if seen[p.Milestone] || !digestRE.MatchString(p.Manifest) || p.Decision.Validate() != nil || p.Environment == "" || p.Interface == "" || p.Profile == "" {
			return refuse("milestone-prerequisite")
		}
		seen[p.Milestone] = true
	}
	seen = map[string]bool{}
	for _, c := range m.Criteria {
		if !criterionRE.MatchString(c.ID) || seen[c.ID] || !timestamp(c.ObservedAt) || c.Verifier.validate() != nil || len(c.Evidence) == 0 || c.Provenance.Anchor == "" {
			return refuse("milestone-criterion")
		}
		seen[c.ID] = true
		if c.Result != "pass" && c.Result != "fail" && c.Result != "could-not-check" {
			return unknown("milestone-result")
		}
		pointers = append(pointers, c.Provenance)
		pointers = append(pointers, c.Evidence...)
	}
	for _, p := range pointers {
		if e := p.Validate(); e != nil {
			return e
		}
	}
	return nil
}

// Canonical writes v as JSON with sorted keys and no space. The order of a list counts.
func Canonical(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var plain any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(&plain); err != nil {
		return nil, err
	}
	return json.Marshal(plain)
}

// Canonical holds no pointer to a decision, so the comment that comes later can name its digest.
func (m MilestoneManifest) Canonical() ([]byte, error) {
	if e := m.Validate(); e != nil {
		return nil, e
	}
	return Canonical(m)
}

// Definition comes from the protected contract snapshot, never the producer's
// manifest. Contributor pins may omit a revision, but observations may not.
type MilestoneDefinition struct {
	Milestone             string
	Source                EvidencePointer
	Authority             EvidencePointer
	Contributors          []workref.Result
	Prerequisites         []string
	Criteria              []string
	CoverageKnown         bool
	CriterionContributors map[string][]string
}
type MilestoneAuthority struct {
	Schema           string          `json:"schema"`
	Source           EvidencePointer `json:"-"`
	Milestone        string          `json:"milestone"`
	DecisionIssue    int             `json:"decision-issue"`
	Humans           []string        `json:"humans"`
	Duty             DutyPolicy      `json:"duty"`
	SeparateAcceptor bool            `json:"separate-acceptor"`
}
type DecisionPointer struct {
	Repository string `json:"repository"`
	Issue      int    `json:"issue"`
	Comment    int64  `json:"comment"`
	Digest     string `json:"digest"`
}

func (p DecisionPointer) Validate() error {
	if !repoRE.MatchString(p.Repository) || p.Issue < 1 || p.Comment < 1 || !digestRE.MatchString(p.Digest) {
		return refuse("milestone-decision-pointer")
	}
	return nil
}

// DecisionPayload is the entire authenticated comment, not a prose match.
type MilestoneDecisionPayload struct {
	Schema      string           `json:"schema"`
	Milestone   string           `json:"milestone"`
	Contract    EvidencePointer  `json:"contract"`
	Manifest    string           `json:"manifest"`
	Disposition string           `json:"disposition"`
	Replaces    *DecisionPointer `json:"replaces,omitempty"`
}
type MilestoneDecision struct {
	Pointer       DecisionPointer
	Payload       MilestoneDecisionPayload
	Actor         Actor
	Authenticated bool
	// Lineage is selected by the existing trusted identity owner, never inferred
	// from the login, issuer, key or manifest. nil means could-not-check.
	Lineage []string
	// Unavailable means identity/content could not be observed, rather than an
	// observed unauthorized comment. The latter is quarantined, never a conflict.
	Unavailable bool
}
type MilestoneBriefObservation struct {
	Contributor MilestoneContributor
	Status      string
	Record      Record
	Assessment  Assessment
	Supported   bool // all its checks pass at the exact candidate, by the gate that judges briefs
	Claims      []Provenance
	Selector    Selector
}
type MilestoneEvidenceObservation struct {
	Pointer EvidencePointer
	State   Completeness
}
type MilestonePrereqObservation struct {
	Receipt    MilestonePrerequisite
	Historical bool
	State      string
}
type MilestoneInputs struct {
	Definition         MilestoneDefinition
	Policy             MilestoneAuthority
	Registry           workref.Registry
	Owner              workref.Context
	ContractProtected  Completeness
	AuthorityProtected Completeness
	Briefs             []MilestoneBriefObservation
	Prerequisites      []MilestonePrereqObservation
	Decisions          []MilestoneDecision
	DecisionsComplete  bool
	Evidence           []MilestoneEvidenceObservation
	CurrentContract    EvidencePointer
	CurrentMilestone   string
	CurrentSubject     MilestoneSubject
	ObservedAt         string
	ValidUntil         string // required explicit applicability bound; no default TTL
	Evaluator          string
	Requirements       readercaps.Requirements
	Reader             readercaps.Observation
}
type MilestoneHistory struct {
	Manifest   string
	Decision   DecisionPointer
	Revoked    bool
	Superseded bool
	// Unchecked: something this acceptance was judged by cannot be observed now or no longer holds.
	// It stays on record and proves nothing, neither here nor as another milestone's prerequisite.
	Unchecked bool
}
type MilestoneAssessment struct {
	History []MilestoneHistory
	State   string
	// AcceptanceOutstanding is false for an Unchecked entry too: alone it says nothing of support.
	AcceptanceOutstanding bool
	Blockers              []string
	Unknowns              []string
	Quarantined           []DecisionPointer
}

func newMilestoneAssessment() MilestoneAssessment {
	return MilestoneAssessment{History: []MilestoneHistory{}, State: "unknown", AcceptanceOutstanding: true, Blockers: []string{}, Unknowns: []string{}, Quarantined: []DecisionPointer{}}
}

// stable puts the reasons in one order, each once.
func (a *MilestoneAssessment) stable() {
	slices.Sort(a.Blockers)
	a.Blockers = slices.Compact(a.Blockers)
	slices.Sort(a.Unknowns)
	a.Unknowns = slices.Compact(a.Unknowns)
}

// sources holds the receipt, its contract and its policy against one another, and both files to the
// protected branch, whatever the adapter let through: one that is not merged sets no policy. It
// counts the reasons that say only that nobody could look, and is not ok if the rest means nothing.
func (a *MilestoneAssessment) sources(m MilestoneManifest, in MilestoneInputs) (present int, ok bool) {
	def := in.Definition
	resolved, e := workref.Resolve(m.Milestone, &in.Owner, in.Registry, workref.TypedMilestone)
	if e != nil || resolved.String()+"@"+strconv.FormatUint(resolved.Revision, 10) != def.Milestone || m.Milestone != def.Milestone {
		a.Blockers = append(a.Blockers, "contract-identity")
		return 0, false
	}
	if m.Authority.Repository != m.Contract.Repository || m.Contract != def.Source || m.Authority != def.Authority || m.Authority != in.Policy.Source {
		a.Blockers = append(a.Blockers, "contract-source")
		return 0, false
	}
	for name, state := range map[string]Completeness{"contract": in.ContractProtected, "authority": in.AuthorityProtected} {
		switch state {
		case Present:
		case Missing:
			a.Blockers = append(a.Blockers, name+"-unmerged")
		default:
			a.Unknowns = append(a.Unknowns, name+"-protected-source-unknown")
			present++
		}
	}
	if in.Policy.Schema != MilestoneAuthoritySchema || in.Policy.Milestone != def.Milestone || in.Policy.DecisionIssue < 1 || len(in.Policy.Humans) == 0 || !in.Policy.SeparateAcceptor {
		a.Unknowns = append(a.Unknowns, "authority-policy")
	}
	for _, human := range in.Policy.Humans {
		if !HumanPrincipal(human) {
			a.Blockers = append(a.Blockers, "authority-human")
		}
	}
	for _, c := range m.Criteria {
		if c.Result == "fail" {
			a.Blockers = append(a.Blockers, "criterion-failed")
		} else if c.Result != "pass" {
			a.Unknowns = append(a.Unknowns, "criterion-unknown")
		}
	}
	return present, true
}

// HumanPrincipal: a policy may name this one as a person who decides.
func HumanPrincipal(id string) bool { return principal(id) && strings.HasPrefix(id, "human:") }

func (a *MilestoneAssessment) problem(e error) {
	r, ok := e.(*Refusal)
	switch {
	case !ok:
		a.Blockers = append(a.Blockers, e.Error())
	case r.State == "could-not-check":
		a.Unknowns = append(a.Unknowns, r.Code)
	default:
		a.Blockers = append(a.Blockers, r.Code)
	}
}

// AssessMilestone consumes only trusted normalized observations. Authentication,
// selection and protected-branch proofs remain adapter responsibilities. No
// observation, supported result or historical receipt authorizes an effect.
// semantic: S-verification-domain
func AssessMilestone(m MilestoneManifest, in MilestoneInputs) MilestoneAssessment {
	raw, _ := m.Canonical()
	return RecordedMilestone(m, ContentDigest(raw), in, MilestoneLost{})
}

// MilestoneLost names the files that an acceptance was judged by and that cannot be read now.
// Selection: nobody can say which policy the contract selects or which files were there with it. Its
// own text is another matter, and counts if it was read.
type MilestoneLost struct{ Manifest, Contract, Authority, Selection bool }

// RecordedMilestone is AssessMilestone for a receipt with this digest of which files may be lost. A
// lost file hides what it says itself and no more: everything still known is judged, and what speaks
// against the receipt leaves no history. An acceptance that is left is unchecked and supports nothing.
// semantic: S-verification-domain
func RecordedMilestone(m MilestoneManifest, digest string, in MilestoneInputs, lost MilestoneLost) (out MilestoneAssessment) {
	// Normalize every return, including an early refusal, for stable reports.
	defer func() { out.stable() }()
	out = newMilestoneAssessment()
	block := func(why ...string) { out.Blockers = append(out.Blockers, why...) }
	doubt := func(why ...string) { out.Unknowns = append(out.Unknowns, why...) }
	if !lost.Manifest {
		if e := m.Validate(); e != nil {
			out.problem(e)
			return out
		}
	}
	def := in.Definition
	switch {
	case lost.Manifest: // nothing is left to hold the contract against
		def.Contributors, def.Prerequisites, def.Criteria = nil, nil, nil
	case lost.Contract: // the receipt is held to what it says of itself
		def.CoverageKnown, def.Contributors, def.Prerequisites, def.Criteria = true, nil, nil, nil
		def.CriterionContributors = map[string][]string{}
		var briefs []string
		for _, c := range m.Contributors {
			pin, e := workref.Resolve(c.Brief, &in.Owner, in.Registry, workref.TypedBrief)
			if e != nil {
				block("contributor-missing")
				continue
			}
			def.Contributors = append(def.Contributors, pin)
			briefs = append(briefs, c.Brief)
		}
		for _, p := range m.Prerequisites {
			def.Prerequisites = append(def.Prerequisites, p.Milestone)
		}
		for _, c := range m.Criteria {
			def.Criteria = append(def.Criteria, c.ID)
			def.CriterionContributors[c.ID] = briefs // whose it is to prove is not known
		}
	}
	// These reasons speak of the present only. Every other one speaks against the receipt itself.
	present, ok := out.sources(m, in)
	for name, gone := range map[string]bool{"receipt": lost.Manifest, "contract": lost.Contract || lost.Selection, "authority": lost.Authority} {
		if gone {
			doubt(name + "-unavailable")
			present++
		}
	}
	if !ok {
		return out
	}
	if !def.CoverageKnown {
		doubt("contract-coverage")
	}
	if len(m.Contributors) != len(def.Contributors) || len(m.Prerequisites) != len(def.Prerequisites) || len(m.Criteria) != len(def.Criteria) {
		block("contract-set")
	}
	unseen := map[string][]EvidencePointer{} // and what the receipt lists as its evidence
	lineages := map[string]bool{}
	selected := map[EvidencePointer]map[string]bool{}
	for _, pin := range def.Contributors {
		idx := slices.IndexFunc(m.Contributors, func(c MilestoneContributor) bool { return c.Brief == pin.String() })
		if idx < 0 {
			block("contributor-missing")
			continue
		}
		c := m.Contributors[idx]
		if pin.Revision != 0 && pin.Revision != c.Revision {
			block("contributor-revision")
		}
		idx = slices.IndexFunc(in.Briefs, func(o MilestoneBriefObservation) bool { return o.Contributor.Brief == c.Brief })
		if idx < 0 {
			doubt("contributor-unavailable")
			present++
			unseen[c.Brief] = c.Evidence
			continue
		}
		o := in.Briefs[idx]
		// Compare every selected pointer as well as revision: never substitute latest evidence.
		if !reflect.DeepEqual(o.Contributor, c) {
			block("contributor-binding")
			continue
		}
		if o.Status != "done" {
			present++
			if o.Status == "" {
				doubt("contributor-status")
			} else {
				block("work-remaining")
			}
		}
		if o.Record.Work.Brief != pin.Compatibility || !slices.Contains(m.Subject.Candidates, o.Record.Candidate) {
			block("brief-subject")
			continue
		}
		if !o.Supported {
			doubt("brief-evidence-support")
			present++
		}
		var duty DutyResult
		var err error
		if !lost.Authority {
			duty, err = EvaluateDuty(o.Record, o.Assessment, in.Policy.Duty, o.Selector, o.Claims)
		} else if err = o.Assessment.CheckCurrent(o.Record); err == nil {
			// Which duty is asked for is not known. The claims must still be of this record.
			_, err = claimsByDuty(o.Record, o.Selector, o.Claims)
			duty.State = "satisfied"
		}
		if err != nil {
			out.problem(err)
			continue
		}
		if duty.State == "held" {
			doubt(duty.Reasons...)
		} else if duty.State != "satisfied" {
			block(duty.Reasons...)
		}
		for _, claim := range o.Claims {
			p, err := Corroborate(claim, o.Selector)
			if err != nil {
				out.problem(err)
				continue
			}
			for l := range p.lineage() {
				lineages[l] = true
			}
			if lost.Authority || p.Duty == in.Policy.Duty.Duty {
				for _, criterion := range m.Criteria {
					if p.Evidence == criterion.Provenance.Digest && p.Executor == criterion.Verifier && p.Environment.ManifestDigest == m.Subject.Environment && p.Capture.ObservedAt == criterion.ObservedAt && slices.Contains(c.Evidence, criterion.Provenance) {
						if selected[criterion.Provenance] == nil {
							selected[criterion.Provenance] = map[string]bool{}
						}
						selected[criterion.Provenance][c.Brief] = true
					}
				}
			}
		}
	}
	for _, id := range def.Criteria {
		idx := slices.IndexFunc(m.Criteria, func(c MilestoneCriterionResult) bool { return c.ID == id })
		if idx < 0 {
			block("criterion-missing")
			continue
		}
		c := m.Criteria[idx]
		mapped := func(brief string) bool { return selected[c.Provenance][brief] }
		if listed := slices.Contains(c.Evidence, c.Provenance); !listed || !slices.ContainsFunc(def.CriterionContributors[c.ID], mapped) {
			doubt("criterion-provenance")
			if listed && slices.ContainsFunc(def.CriterionContributors[c.ID], func(brief string) bool { return slices.Contains(unseen[brief], c.Provenance) }) {
				present++ // one who may have proved it could not be observed
			}
		}
		observed, _ := time.Parse(time.RFC3339, c.ObservedAt)
		accepted, _ := time.Parse(time.RFC3339, m.ObservedAt)
		if observed.After(accepted) {
			block("criterion-after-receipt")
		}
	}
	for _, ref := range def.Prerequisites {
		idx := slices.IndexFunc(m.Prerequisites, func(p MilestonePrerequisite) bool { return p.Milestone == ref })
		if idx < 0 {
			block("prerequisite-missing")
			continue
		}
		p := m.Prerequisites[idx]
		if p.Environment != m.Subject.Environment || p.Interface != m.Subject.Interface || p.Profile != m.Subject.Profile {
			block("prerequisite-profile")
		}
		idx = slices.IndexFunc(in.Prerequisites, func(o MilestonePrereqObservation) bool { return o.Receipt == p })
		if idx < 0 || !in.Prerequisites[idx].Historical {
			doubt("prerequisite-receipt")
			if !slices.ContainsFunc(in.Prerequisites, func(o MilestonePrereqObservation) bool { return o.Receipt.Milestone == ref }) {
				present++
			}
		}
	}
	// Historical qualification precedes current applicability. Later unavailability,
	// expiry, revocation or a different subject never rewrites an accepted receipt.
	return out.decide(m, digest, in, lineages, len(out.Blockers)+len(out.Unknowns) == present, present > 0, lost.Authority)
}

// decide reads the decisions on a receipt and then its present state. An acceptance is history if
// nothing that was observed speaks against the receipt. Without the policy nobody can say who may take
// one back, so a successor is then an unknown.
func (out MilestoneAssessment) decide(m MilestoneManifest, digest string, in MilestoneInputs, lineages map[string]bool, historicalOK, unchecked, anybody bool) MilestoneAssessment {
	block := func(why string) { out.Blockers = append(out.Blockers, why) }
	doubt := func(why string) { out.Unknowns = append(out.Unknowns, why) }
	taken := block
	if anybody {
		taken = doubt
	}
	var accepted []MilestoneDecision
	var successors []MilestoneDecision
	var restrictedSuccessors []MilestoneDecision
	for _, d := range in.Decisions {
		authorized := d.Actor.Kind == "human" && slices.Contains(in.Policy.Humans, d.Actor.ID)
		if d.Authenticated && !authorized {
			out.Quarantined = append(out.Quarantined, d.Pointer)
			continue
		}
		if d.Unavailable {
			doubt("decision-unavailable")
			continue
		}
		if !d.Authenticated || !authorized {
			out.Quarantined = append(out.Quarantined, d.Pointer)
			continue
		}
		p := d.Payload
		if d.Pointer.Validate() != nil || d.Pointer.Repository != m.Contract.Repository || d.Pointer.Issue != in.Policy.DecisionIssue || p.Schema != MilestoneDecisionSchema {
			doubt("decision-binding")
			continue
		}
		if p.Milestone != m.Milestone || p.Contract != m.Contract || p.Manifest != digest {
			continue
		}
		if len(d.Lineage) == 0 {
			doubt("decision-lineage")
			continue
		}
		overlap := false
		for _, p := range d.Lineage {
			if !principal(p) {
				doubt("decision-lineage")
				overlap = true
			}
			if lineages[p] {
				overlap = true
			}
		}
		if overlap {
			if (p.Disposition == "revoke" || p.Disposition == "supersede") && p.Replaces != nil {
				restrictedSuccessors = append(restrictedSuccessors, d)
			} else {
				out.Quarantined = append(out.Quarantined, d.Pointer)
			}
			continue
		}

		switch p.Disposition {
		case "accept":
			if p.Replaces == nil {
				accepted = append(accepted, d)
			} else {
				successors = append(successors, d)
			}
		case "revoke", "supersede":
			if p.Replaces != nil {
				successors = append(successors, d)
			} else {
				doubt("decision-target")
			}
		case "reject", "hold": // An actor corroboration pass alone is not acceptance.
		default:
			doubt("decision-disposition")
		}
	}
	if historicalOK {
		for _, d := range accepted {
			out.History = append(out.History, MilestoneHistory{Manifest: digest, Decision: d.Pointer, Unchecked: unchecked})
		}
	}
	if len(out.History) > 0 {
		out.AcceptanceOutstanding = false
	}
	if len(accepted) > 1 {
		doubt("conflicting-acceptances")
	}
	for i := range out.History {
		for _, d := range restrictedSuccessors {
			if *d.Payload.Replaces == out.History[i].Decision {
				doubt("successor-lineage-conflict")
			}
		}
		var replacements []MilestoneDecision
		for _, d := range successors {
			if *d.Payload.Replaces == out.History[i].Decision {
				replacements = append(replacements, d)
			}
		}
		if len(replacements) > 1 {
			doubt("conflicting-successors")
		}
		for _, d := range replacements {
			if d.Payload.Disposition == "revoke" {
				out.History[i].Revoked = true
				taken("receipt-revoked")
			} else {
				out.History[i].Superseded = true
				taken("receipt-superseded")
			}
		}
	}
	if !in.DecisionsComplete {
		doubt("decision-coverage")
	}
	if caps := readercaps.Assess(in.Requirements, in.Reader); caps.State != readercaps.Supported {
		doubt("receipt-capability")
	}
	if in.CurrentMilestone != m.Milestone || in.CurrentContract != m.Contract || !reflect.DeepEqual(in.CurrentSubject, m.Subject) {
		doubt("current-subject")
	}
	now, err1 := time.Parse(time.RFC3339, in.ObservedAt)
	until, err2 := time.Parse(time.RFC3339, in.ValidUntil)
	at, _ := time.Parse(time.RFC3339, m.ObservedAt)
	if err1 != nil || err2 != nil || now.Before(at) || until.Before(at) || now.After(until) || in.Evaluator != m.Evaluator {
		doubt("current-applicability")
	}
	for _, p := range m.Prerequisites {
		idx := slices.IndexFunc(in.Prerequisites, func(o MilestonePrereqObservation) bool { return o.Receipt == p })
		if idx < 0 || in.Prerequisites[idx].State == "unknown" {
			doubt("prerequisite-current")
		} else if in.Prerequisites[idx].State != "supported" {
			block("prerequisite-unavailable")
		}
	}
	for _, p := range MilestoneEvidencePointers(m) {
		idx := slices.IndexFunc(in.Evidence, func(o MilestoneEvidenceObservation) bool { return o.Pointer == p })
		if idx < 0 || in.Evidence[idx].State != Present {
			doubt("evidence-unavailable")
		}
	}
	if out.AcceptanceOutstanding {
		doubt("acceptance-outstanding")
	}
	if len(out.Blockers) > 0 {
		out.State = "blocked"
	} else if len(out.Unknowns) == 0 && len(out.History) > 0 && !unchecked {
		out.State = "supported"
	}
	return out
}
func MilestoneEvidencePointers(m MilestoneManifest) []EvidencePointer {
	out := []EvidencePointer{m.Contract, m.Authority}
	for _, c := range m.Contributors {
		out = append(out, c.Source)
		out = append(out, c.Evidence...)
	}
	for _, c := range m.Criteria {
		out = append(out, c.Provenance)
		out = append(out, c.Evidence...)
	}
	return out
}
