// Package reviewprofile owns the review-assessment-v1 contract: the versioned
// envelope a performance or architecture review profile emits, the context
// manifest it was produced against, and the offline replay kit that checks a
// candidate assessment against frozen fixtures and independently written
// expected results.
//
// The package is pure: it reads bytes or an fs.FS handed to it and never reaches
// a forge, a model, the network or the clock. It does not decide anything a
// reviewer verdict decides. An assessment is advisory; a missing, refused or
// unsupported assessment is never an approval. Finding identities are
// references to review-finding-v1 records by (lane, id); this package does not
// clone that contract or the run record.
package reviewprofile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"github.com/medici-finance/assay/deskcore/verdict"
)

// Wire schema names. A reader of this version refuses any other value with
// ErrUnsupported instead of guessing at a newer or older shape.
const (
	AssessmentSchema = "review-assessment-v1"
	PacketSchema     = "review-assessment-packet-v1"
	ExpectedSchema   = "review-assessment-expected-v1"
	KitSchema        = "review-assessment-kit-v1"
)

// Profile identities this reader supports, each at exactly one version.
const (
	ProfilePerformance  = "performance"
	ProfileArchitecture = "architecture"
	ProfileVersionV1    = "1"
)

// Authority is the only disposition authority a v1 assessment may carry.
const AuthorityAdvisory = "advisory"

// Assessment is one review-assessment-v1 envelope.
type Assessment struct {
	Schema        string        `json:"schema"`
	AssessmentID  string        `json:"assessmentId"`
	Profile       Profile       `json:"profile"`
	Subject       Subject       `json:"subject"`
	Context       Context       `json:"context"`
	Run           Run           `json:"run"`
	Applicability Applicability `json:"applicability"`
	Conclusion    Conclusion    `json:"conclusion"`
	Observations  []Observation `json:"observations"`
	Findings      []FindingRef  `json:"findings"`
	Coverage      Coverage      `json:"coverage"`
	// Resources is optional usage accounting, kept apart from findings and
	// evidence. Its absence says nothing about the conclusion.
	Resources *Resources `json:"resources,omitempty"`
	Authority string     `json:"authority"`
}

// Profile names one review profile at one version.
type Profile struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}

// Subject is the exact change under assessment.
type Subject struct {
	Repository string `json:"repository"`
	Base       string `json:"base"`
	Head       string `json:"head"`
}

// Context is the context manifest the assessment was produced against.
type Context struct {
	Trigger              string   `json:"trigger"`
	ContractRevision     string   `json:"contractRevision"`
	ArchitectureRevision string   `json:"architectureRevision"`
	MigrationStage       string   `json:"migrationStage"`
	ManifestDigest       string   `json:"manifestDigest"`
	Sources              []Source `json:"sources"`
	Unavailable          []string `json:"unavailable"`
}

// Source is one input the reviewer read, at an exact revision.
type Source struct {
	Path      string `json:"path"`
	Revision  string `json:"revision"`
	Scope     string `json:"scope"`
	Freshness string `json:"freshness"`
}

// Run pins what produced the assessment. Every field is required; a value the
// producer did not have is written as "none", never left empty.
type Run struct {
	Model        string `json:"model"`
	Provider     string `json:"provider"`
	ModelVersion string `json:"modelVersion"`
	Effort       string `json:"effort"`
	Harness      string `json:"harness"`
	Prompt       string `json:"prompt"`
	Policy       string `json:"policy"`
	Router       string `json:"router"`
	Workload     string `json:"workload"`
	Pricing      string `json:"pricing"`
}

// Applicability records whether the profile applied and why it was routed.
type Applicability struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

// Conclusion is the profile's direction (architecture) or efficiency
// (performance) conclusion with its reasons.
type Conclusion struct {
	Value   string   `json:"value"`
	Reasons []string `json:"reasons"`
}

// Observation is one evidence-bearing statement. Kind decides which of the
// optional detail records must be present.
type Observation struct {
	ID          string        `json:"id"`
	Kind        string        `json:"kind"`
	Statement   string        `json:"statement"`
	Evidence    []EvidenceRef `json:"evidence"`
	Missing     []string      `json:"missing"`
	Alternative *Alternative  `json:"alternative,omitempty"`
	Budget      *Budget       `json:"budget,omitempty"`
	Transition  *Transition   `json:"transition,omitempty"`
}

// EvidenceRef points at evidence at an exact revision.
type EvidenceRef struct {
	Ref      string `json:"ref"`
	Revision string `json:"revision"`
}

// Alternative is the bounded alternative a design opportunity proposes.
type Alternative struct {
	Description    string   `json:"description"`
	CostModel      string   `json:"costModel"`
	Assumptions    []string `json:"assumptions"`
	ValidationPlan string   `json:"validationPlan"`
}

// Budget is an explicit, referenced budget and the observed value that broke it.
type Budget struct {
	Ref      string `json:"ref"`
	Unit     string `json:"unit"`
	Limit    int64  `json:"limit"`
	Observed int64  `json:"observed"`
}

// Transition is an accepted transitional compromise.
type Transition struct {
	Owner            string `json:"owner"`
	RemovalCondition string `json:"removalCondition"`
	Decision         string `json:"decision"`
}

// FindingRef references a review-finding-v1 finding by its (lane, id) identity
// and names the observation that carries its evidence.
type FindingRef struct {
	Lane        string `json:"lane"`
	ID          string `json:"id"`
	Observation string `json:"observation"`
}

// Coverage states what the assessment covered.
type Coverage struct {
	Complete bool     `json:"complete"`
	Gaps     []string `json:"gaps"`
}

// Resources is optional usage accounting.
type Resources struct {
	Tokens     Measure `json:"tokens"`
	WallMillis Measure `json:"wallMillis"`
	CostMicros Measure `json:"costMicros"`
}

// Measure is one three-state usage value. Unknown stays unknown: Value is
// present exactly when State is "observed".
type Measure struct {
	State  string `json:"state"`
	Value  *int64 `json:"value,omitempty"`
	Source string `json:"source"`
}

// Packet is the reviewer-facing replay input. It carries the subject and the
// context only; labels, expected results and later repairs are not fields, so
// a strict decode refuses a packet that leaks them.
type Packet struct {
	Schema   string  `json:"schema"`
	CaseID   string  `json:"caseId"`
	Profile  Profile `json:"profile"`
	Subject  Subject `json:"subject"`
	Context  Context `json:"context"`
	Workload string  `json:"workload"`
}

// Expected is the independently written expected result for one case. It is
// never part of a Packet.
type Expected struct {
	Schema           string   `json:"schema"`
	CaseID           string   `json:"caseId"`
	Class            string   `json:"class"`
	Profile          Profile  `json:"profile"`
	Conclusion       string   `json:"conclusion"`
	ObservationKinds []string `json:"observationKinds"`
	RepairHead       *string  `json:"repairHead,omitempty"`
}

// Kit is the frozen offline replay kit.
type Kit struct {
	Schema     string      `json:"schema"`
	Benchmarks []Benchmark `json:"benchmarks"`
	Cases      []KitCase   `json:"cases"`
}

// Benchmark is one trusted workload definition.
type Benchmark struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	Workload    string `json:"workload"`
	Metric      string `json:"metric"`
	Unit        string `json:"unit"`
	Samples     int    `json:"samples"`
	Materiality string `json:"materiality"`
}

// KitCase names one case's three files inside the kit's file system.
type KitCase struct {
	ID         string `json:"id"`
	Class      string `json:"class"`
	Packet     string `json:"packet"`
	Expected   string `json:"expected"`
	Assessment string `json:"assessment"`
}

// ErrorKind classifies a refusal.
type ErrorKind string

const (
	// ErrMalformed: not one closed JSON value of the declared shape.
	ErrMalformed ErrorKind = "malformed"
	// ErrUnsupported: a schema or profile version this reader does not support.
	ErrUnsupported ErrorKind = "unsupported"
	// ErrInvalid: well-formed but breaks a v1 rule.
	ErrInvalid ErrorKind = "invalid"
	// ErrBinding: the assessment is not for the packet, kit or expected result it
	// is replayed against (missing or wrong candidate, contract, scope or profile).
	ErrBinding ErrorKind = "binding"
)

// Error is a typed refusal.
type Error struct {
	Kind ErrorKind
	Path string
	Msg  string
}

func (e *Error) Error() string {
	if e.Path == "" {
		return fmt.Sprintf("review assessment %s: %s", e.Kind, e.Msg)
	}
	return fmt.Sprintf("review assessment %s: %s: %s", e.Kind, e.Path, e.Msg)
}

func refuse(kind ErrorKind, path, format string, args ...any) error {
	return &Error{Kind: kind, Path: path, Msg: fmt.Sprintf(format, args...)}
}

// KindOf returns the refusal kind of err, or "" when err is not an *Error.
func KindOf(err error) ErrorKind {
	if e, ok := err.(*Error); ok {
		return e.Kind
	}
	return ""
}

var (
	hexRevision = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
	localID     = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	digestForm  = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// Lanes is the closed review-finding-v1 lane set a finding reference may name.
var Lanes = []string{"correctness", "security", "fact-check", "fail-first"}

var (
	triggers     = set("spec-design", "pr", "operations", "periodic")
	scopes       = set("changed", "context", "contract", "architecture")
	freshness    = set("current", "stale")
	applicable   = set("applicable", "not-applicable", "unsupported")
	measureState = set("observed", "unknown", "not-collected")
	classes      = set("positive", "negative", "transition")
	conclusions  = map[string]map[string]bool{
		ProfilePerformance:  set("opportunities-found", "no-justified-alternative", "cannot-assess", "not-assessed"),
		ProfileArchitecture: set("advances", "preserves", "moves-away", "cannot-assess", "not-assessed"),
	}
	observationKinds = map[string]map[string]bool{
		ProfilePerformance:  set("measured-regression", "measured-improvement", "budget-violation", "design-opportunity", "unknown"),
		ProfileArchitecture: set("advances", "preserves", "moves-away", "transition", "unknown"),
	}
)

func set(v ...string) map[string]bool {
	m := map[string]bool{}
	for _, s := range v {
		m[s] = true
	}
	return m
}

// DecodeAssessment decodes one closed review-assessment-v1 value and validates it.
func DecodeAssessment(data []byte) (Assessment, error) {
	var a Assessment
	if err := decodeClosed(data, &a, "assessment"); err != nil {
		return Assessment{}, err
	}
	if a.Schema != AssessmentSchema {
		return Assessment{}, refuse(ErrUnsupported, "assessment.schema", "%q is not %s", a.Schema, AssessmentSchema)
	}
	if err := a.Validate(); err != nil {
		return Assessment{}, err
	}
	return a, nil
}

// DecodePacket decodes one closed replay packet.
func DecodePacket(data []byte) (Packet, error) {
	var p Packet
	if err := decodeClosed(data, &p, "packet"); err != nil {
		return Packet{}, err
	}
	if p.Schema != PacketSchema {
		return Packet{}, refuse(ErrUnsupported, "packet.schema", "%q is not %s", p.Schema, PacketSchema)
	}
	if err := checkID(p.CaseID, "packet.caseId"); err != nil {
		return Packet{}, err
	}
	if err := checkProfile(p.Profile, "packet.profile"); err != nil {
		return Packet{}, err
	}
	if err := checkSubject(p.Subject, "packet.subject"); err != nil {
		return Packet{}, err
	}
	if err := checkContext(p.Context, p.Profile.ID, "packet.context"); err != nil {
		return Packet{}, err
	}
	if strings.TrimSpace(p.Workload) == "" {
		return Packet{}, refuse(ErrInvalid, "packet.workload", "required; write none when the case has no workload")
	}
	return p, nil
}

// DecodeExpected decodes one closed expected result.
func DecodeExpected(data []byte) (Expected, error) {
	var e Expected
	if err := decodeClosed(data, &e, "expected"); err != nil {
		return Expected{}, err
	}
	if e.Schema != ExpectedSchema {
		return Expected{}, refuse(ErrUnsupported, "expected.schema", "%q is not %s", e.Schema, ExpectedSchema)
	}
	if err := checkID(e.CaseID, "expected.caseId"); err != nil {
		return Expected{}, err
	}
	if !classes[e.Class] {
		return Expected{}, refuse(ErrInvalid, "expected.class", "%q is not positive, negative or transition", e.Class)
	}
	if err := checkProfile(e.Profile, "expected.profile"); err != nil {
		return Expected{}, err
	}
	if !conclusions[e.Profile.ID][e.Conclusion] {
		return Expected{}, refuse(ErrInvalid, "expected.conclusion", "%q is not a %s conclusion", e.Conclusion, e.Profile.ID)
	}
	for i, k := range e.ObservationKinds {
		if !observationKinds[e.Profile.ID][k] {
			return Expected{}, refuse(ErrInvalid, fmt.Sprintf("expected.observationKinds[%d]", i), "%q is not a %s observation kind", k, e.Profile.ID)
		}
	}
	if e.RepairHead != nil && !hexRevision.MatchString(*e.RepairHead) {
		return Expected{}, refuse(ErrInvalid, "expected.repairHead", "not a full lowercase revision")
	}
	return e, nil
}

// DecodeKit decodes one closed kit index.
func DecodeKit(data []byte) (Kit, error) {
	var k Kit
	if err := decodeClosed(data, &k, "kit"); err != nil {
		return Kit{}, err
	}
	if k.Schema != KitSchema {
		return Kit{}, refuse(ErrUnsupported, "kit.schema", "%q is not %s", k.Schema, KitSchema)
	}
	seen := map[string]bool{}
	for i, b := range k.Benchmarks {
		p := fmt.Sprintf("kit.benchmarks[%d]", i)
		if err := checkID(b.ID, p+".id"); err != nil {
			return Kit{}, err
		}
		if b.Version == "" || b.Workload == "" || b.Metric == "" || b.Unit == "" || b.Materiality == "" {
			return Kit{}, refuse(ErrInvalid, p, "version, workload, metric, unit and materiality are required")
		}
		if b.Samples < 1 {
			return Kit{}, refuse(ErrInvalid, p+".samples", "a benchmark needs at least one sample")
		}
		ref := b.Ref()
		if seen[ref] {
			return Kit{}, refuse(ErrInvalid, p, "duplicate benchmark %s", ref)
		}
		seen[ref] = true
	}
	if len(k.Cases) == 0 {
		return Kit{}, refuse(ErrInvalid, "kit.cases", "a kit needs at least one case")
	}
	ids := map[string]bool{}
	for i, c := range k.Cases {
		p := fmt.Sprintf("kit.cases[%d]", i)
		if err := checkID(c.ID, p+".id"); err != nil {
			return Kit{}, err
		}
		if ids[c.ID] {
			return Kit{}, refuse(ErrInvalid, p+".id", "duplicate case %q", c.ID)
		}
		ids[c.ID] = true
		if !classes[c.Class] {
			return Kit{}, refuse(ErrInvalid, p+".class", "%q is not positive, negative or transition", c.Class)
		}
		for _, f := range []struct{ name, v string }{{"packet", c.Packet}, {"expected", c.Expected}, {"assessment", c.Assessment}} {
			if err := checkRelPath(f.v, p+"."+f.name); err != nil {
				return Kit{}, err
			}
		}
	}
	return k, nil
}

// Ref is the workload reference an assessment's run.workload names: id@version.
func (b Benchmark) Ref() string { return b.ID + "@" + b.Version }

// Validate applies every v1 rule that needs no packet, kit or expected result.
func (a Assessment) Validate() error {
	if a.Schema != AssessmentSchema {
		return refuse(ErrUnsupported, "assessment.schema", "%q is not %s", a.Schema, AssessmentSchema)
	}
	if err := checkID(a.AssessmentID, "assessment.assessmentId"); err != nil {
		return err
	}
	if err := checkProfile(a.Profile, "assessment.profile"); err != nil {
		return err
	}
	if err := checkSubject(a.Subject, "assessment.subject"); err != nil {
		return err
	}
	if err := checkContext(a.Context, a.Profile.ID, "assessment.context"); err != nil {
		return err
	}
	if err := checkRun(a.Run); err != nil {
		return err
	}
	if a.Authority != AuthorityAdvisory {
		return refuse(ErrInvalid, "assessment.authority", "%q: a v1 assessment is advisory only", a.Authority)
	}
	if !applicable[a.Applicability.Status] {
		return refuse(ErrInvalid, "assessment.applicability.status", "%q is not applicable, not-applicable or unsupported", a.Applicability.Status)
	}
	if strings.TrimSpace(a.Applicability.Reason) == "" {
		return refuse(ErrInvalid, "assessment.applicability.reason", "the routing reason is required")
	}
	if err := checkCoverage(a); err != nil {
		return err
	}
	byID, err := checkObservations(a)
	if err != nil {
		return err
	}
	if err := checkConclusion(a); err != nil {
		return err
	}
	if err := checkFindings(a.Findings, byID); err != nil {
		return err
	}
	if a.Resources != nil {
		r := a.Resources
		for _, m := range []struct {
			name string
			m    Measure
		}{{"tokens", r.Tokens}, {"wallMillis", r.WallMillis}, {"costMicros", r.CostMicros}} {
			if err := checkMeasure(m.m, "assessment.resources."+m.name); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkID(id, path string) error {
	if !localID.MatchString(id) {
		return refuse(ErrInvalid, path, "%q is not a lowercase identifier of at most 64 characters", id)
	}
	return nil
}

func checkRelPath(p, path string) error {
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, "\\") {
		return refuse(ErrInvalid, path, "%q is not a relative slash path", p)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return refuse(ErrInvalid, path, "%q is not a clean relative path", p)
		}
	}
	return nil
}

func checkProfile(p Profile, path string) error {
	if _, ok := conclusions[p.ID]; !ok {
		return refuse(ErrUnsupported, path+".id", "profile %q is not supported", p.ID)
	}
	if p.Version != ProfileVersionV1 {
		return refuse(ErrUnsupported, path+".version", "%s profile version %q is not supported", p.ID, p.Version)
	}
	return nil
}

func checkSubject(s Subject, path string) error {
	if strings.TrimSpace(s.Repository) == "" {
		return refuse(ErrInvalid, path+".repository", "required")
	}
	if !hexRevision.MatchString(s.Base) {
		return refuse(ErrInvalid, path+".base", "not a full lowercase revision")
	}
	if !hexRevision.MatchString(s.Head) {
		return refuse(ErrInvalid, path+".head", "not a full lowercase revision")
	}
	if s.Base == s.Head {
		return refuse(ErrInvalid, path, "base and head are the same revision")
	}
	return nil
}

func checkContext(c Context, profile, path string) error {
	if !triggers[c.Trigger] {
		return refuse(ErrInvalid, path+".trigger", "%q is not spec-design, pr, operations or periodic", c.Trigger)
	}
	if !hexRevision.MatchString(c.ContractRevision) {
		return refuse(ErrInvalid, path+".contractRevision", "not a full lowercase revision")
	}
	if !hexRevision.MatchString(c.ArchitectureRevision) {
		return refuse(ErrInvalid, path+".architectureRevision", "not a full lowercase revision")
	}
	if strings.TrimSpace(c.MigrationStage) == "" {
		return refuse(ErrInvalid, path+".migrationStage", "required; write none when no migration is in flight")
	}
	if len(c.Sources) == 0 {
		return refuse(ErrInvalid, path+".sources", "at least one source is required")
	}
	paths := map[string]bool{}
	var architecture bool
	for i, s := range c.Sources {
		p := fmt.Sprintf("%s.sources[%d]", path, i)
		if err := checkRelPath(s.Path, p+".path"); err != nil {
			return err
		}
		if paths[s.Path] {
			return refuse(ErrInvalid, p+".path", "duplicate source %q", s.Path)
		}
		paths[s.Path] = true
		if !hexRevision.MatchString(s.Revision) {
			return refuse(ErrInvalid, p+".revision", "not a full lowercase revision")
		}
		if !scopes[s.Scope] {
			return refuse(ErrInvalid, p+".scope", "%q is not changed, context, contract or architecture", s.Scope)
		}
		if !freshness[s.Freshness] {
			return refuse(ErrInvalid, p+".freshness", "%q is not current or stale", s.Freshness)
		}
		if s.Scope == "contract" && s.Revision != c.ContractRevision {
			return refuse(ErrInvalid, p+".revision", "a contract source must be read at contractRevision")
		}
		if s.Scope == "architecture" {
			if s.Revision != c.ArchitectureRevision {
				return refuse(ErrInvalid, p+".revision", "an architecture source must be read at architectureRevision")
			}
			architecture = true
		}
	}
	if profile == ProfileArchitecture && !architecture {
		return refuse(ErrInvalid, path+".sources", "the architecture profile needs the approved architecture as a source")
	}
	for i, u := range c.Unavailable {
		if strings.TrimSpace(u) == "" {
			return refuse(ErrInvalid, fmt.Sprintf("%s.unavailable[%d]", path, i), "empty")
		}
	}
	if !digestForm.MatchString(c.ManifestDigest) {
		return refuse(ErrInvalid, path+".manifestDigest", "not sha256:<64 lowercase hex>")
	}
	if want := ManifestDigest(c); c.ManifestDigest != want {
		return refuse(ErrInvalid, path+".manifestDigest", "does not match the manifest (want %s)", want)
	}
	return nil
}

// ManifestDigest is the canonical digest of a context manifest: SHA-256 over
// the RFC 8785 (JCS) canonical JSON of its fields other than the digest
// itself, with sources ordered by path and unavailable entries sorted, both
// byte-wise. The canonicaliser is the repository's one JCS writer,
// verdict.CanonicalizeJSON; it equals RFC 8785 here because every member name
// is fixed ASCII and the manifest carries no numbers. Inside strings JCS
// escapes only the quote, the reverse solidus and U+0000..U+001F, so <, >, &,
// U+2028 and U+2029 are hashed as their literal UTF-8 bytes
// (spec/review-assessment-v1.md section 3 carries a worked vector).
func ManifestDigest(c Context) string {
	sources := append([]Source(nil), c.Sources...)
	sort.Slice(sources, func(i, j int) bool { return sources[i].Path < sources[j].Path })
	unavailable := append([]string{}, c.Unavailable...)
	sort.Strings(unavailable)
	if sources == nil {
		sources = []Source{}
	}
	raw, err := json.Marshal(struct {
		Trigger              string   `json:"trigger"`
		ContractRevision     string   `json:"contractRevision"`
		ArchitectureRevision string   `json:"architectureRevision"`
		MigrationStage       string   `json:"migrationStage"`
		Sources              []Source `json:"sources"`
		Unavailable          []string `json:"unavailable"`
	}{c.Trigger, c.ContractRevision, c.ArchitectureRevision, c.MigrationStage, sources, unavailable})
	if err != nil {
		return ""
	}
	canonical, err := verdict.CanonicalizeJSON(raw)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(canonical)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func checkRun(r Run) error {
	v := reflect.ValueOf(r)
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		if strings.TrimSpace(v.Field(i).String()) == "" {
			name := strings.Split(t.Field(i).Tag.Get("json"), ",")[0]
			return refuse(ErrInvalid, "assessment.run."+name, "required; write none when the run had no such input")
		}
	}
	return nil
}

func checkCoverage(a Assessment) error {
	for i, g := range a.Coverage.Gaps {
		if strings.TrimSpace(g) == "" {
			return refuse(ErrInvalid, fmt.Sprintf("assessment.coverage.gaps[%d]", i), "empty")
		}
	}
	if a.Coverage.Complete && (len(a.Coverage.Gaps) > 0 || len(a.Context.Unavailable) > 0) {
		return refuse(ErrInvalid, "assessment.coverage.complete", "complete coverage cannot list gaps or unavailable context")
	}
	for _, s := range a.Context.Sources {
		if s.Freshness == "stale" && a.Coverage.Complete {
			return refuse(ErrInvalid, "assessment.coverage.complete", "complete coverage cannot rest on stale source %q", s.Path)
		}
	}
	return nil
}

func checkObservations(a Assessment) (map[string]Observation, error) {
	byID := map[string]Observation{}
	kinds := observationKinds[a.Profile.ID]
	for i, o := range a.Observations {
		p := fmt.Sprintf("assessment.observations[%d]", i)
		if err := checkID(o.ID, p+".id"); err != nil {
			return nil, err
		}
		if _, dup := byID[o.ID]; dup {
			return nil, refuse(ErrInvalid, p+".id", "duplicate observation %q", o.ID)
		}
		byID[o.ID] = o
		if !kinds[o.Kind] {
			return nil, refuse(ErrInvalid, p+".kind", "%q is not a %s observation kind", o.Kind, a.Profile.ID)
		}
		if strings.TrimSpace(o.Statement) == "" {
			return nil, refuse(ErrInvalid, p+".statement", "required")
		}
		for j, e := range o.Evidence {
			if strings.TrimSpace(e.Ref) == "" {
				return nil, refuse(ErrInvalid, fmt.Sprintf("%s.evidence[%d].ref", p, j), "required")
			}
			if !hexRevision.MatchString(e.Revision) {
				return nil, refuse(ErrInvalid, fmt.Sprintf("%s.evidence[%d].revision", p, j), "not a full lowercase revision")
			}
		}
		unknown := o.Kind == "unknown"
		if unknown != (len(o.Missing) > 0) {
			return nil, refuse(ErrInvalid, p+".missing", "an unknown observation names what is missing; no other kind may")
		}
		if !unknown && len(o.Evidence) == 0 {
			return nil, refuse(ErrInvalid, p+".evidence", "a %s observation needs evidence", o.Kind)
		}
		if (o.Alternative != nil) != (o.Kind == "design-opportunity") {
			return nil, refuse(ErrInvalid, p+".alternative", "present exactly on a design-opportunity")
		}
		if (o.Budget != nil) != (o.Kind == "budget-violation") {
			return nil, refuse(ErrInvalid, p+".budget", "present exactly on a budget-violation")
		}
		if (o.Transition != nil) != (o.Kind == "transition") {
			return nil, refuse(ErrInvalid, p+".transition", "present exactly on a transition")
		}
		switch o.Kind {
		case "measured-regression", "measured-improvement", "budget-violation":
			if a.Run.Workload == "none" {
				return nil, refuse(ErrInvalid, p, "a %s needs a named benchmark workload in run.workload", o.Kind)
			}
			for j, e := range o.Evidence {
				if e.Revision != a.Subject.Base && e.Revision != a.Subject.Head {
					return nil, refuse(ErrInvalid, fmt.Sprintf("%s.evidence[%d].revision", p, j), "a measurement must be taken at the subject base or head")
				}
			}
		case "design-opportunity":
			alt := o.Alternative
			if strings.TrimSpace(alt.Description) == "" || strings.TrimSpace(alt.CostModel) == "" || strings.TrimSpace(alt.ValidationPlan) == "" || len(alt.Assumptions) == 0 {
				return nil, refuse(ErrInvalid, p+".alternative", "description, costModel, assumptions and validationPlan are required")
			}
		case "transition":
			tr := o.Transition
			if strings.TrimSpace(tr.Owner) == "" || strings.TrimSpace(tr.RemovalCondition) == "" || strings.TrimSpace(tr.Decision) == "" {
				return nil, refuse(ErrInvalid, p+".transition", "owner, removalCondition and decision are required")
			}
		}
		if o.Budget != nil {
			b := o.Budget
			if strings.TrimSpace(b.Ref) == "" || strings.TrimSpace(b.Unit) == "" {
				return nil, refuse(ErrInvalid, p+".budget", "an explicit budget names its ref and unit")
			}
			if b.Observed <= b.Limit {
				return nil, refuse(ErrInvalid, p+".budget", "observed %d does not exceed limit %d", b.Observed, b.Limit)
			}
		}
	}
	return byID, nil
}

func checkConclusion(a Assessment) error {
	c := a.Conclusion
	if !conclusions[a.Profile.ID][c.Value] {
		return refuse(ErrInvalid, "assessment.conclusion.value", "%q is not a %s conclusion", c.Value, a.Profile.ID)
	}
	if len(c.Reasons) == 0 {
		return refuse(ErrInvalid, "assessment.conclusion.reasons", "a conclusion states its reasons")
	}
	for i, r := range c.Reasons {
		if strings.TrimSpace(r) == "" {
			return refuse(ErrInvalid, fmt.Sprintf("assessment.conclusion.reasons[%d]", i), "empty")
		}
	}
	notAssessed := a.Applicability.Status != "applicable"
	if notAssessed != (c.Value == "not-assessed") {
		return refuse(ErrInvalid, "assessment.conclusion.value", "not-assessed is the conclusion exactly when the profile was not applicable or unsupported")
	}
	if notAssessed && (len(a.Observations) > 0 || len(a.Findings) > 0) {
		return refuse(ErrInvalid, "assessment.observations", "an unassessed change carries no observations or findings")
	}
	count := map[string]int{}
	for _, o := range a.Observations {
		count[o.Kind]++
	}
	switch c.Value {
	case "cannot-assess":
		if a.Coverage.Complete {
			return refuse(ErrInvalid, "assessment.coverage", "cannot-assess needs incomplete coverage")
		}
		if len(a.Coverage.Gaps) == 0 && len(a.Context.Unavailable) == 0 {
			return refuse(ErrInvalid, "assessment.coverage.gaps", "cannot-assess names the gap or unavailable context")
		}
	case "advances", "preserves", "moves-away":
		if count[c.Value] == 0 {
			return refuse(ErrInvalid, "assessment.conclusion.value", "%s needs at least one %s observation", c.Value, c.Value)
		}
	case "opportunities-found":
		if count["design-opportunity"]+count["measured-regression"]+count["budget-violation"] == 0 {
			return refuse(ErrInvalid, "assessment.conclusion.value", "opportunities-found needs a design-opportunity, measured-regression or budget-violation")
		}
	case "no-justified-alternative":
		if count["design-opportunity"]+count["measured-regression"]+count["budget-violation"] > 0 {
			return refuse(ErrInvalid, "assessment.conclusion.value", "no-justified-alternative contradicts a recorded opportunity, regression or budget violation")
		}
	}
	return nil
}

func checkFindings(findings []FindingRef, byID map[string]Observation) error {
	lanes := set(Lanes...)
	seen := map[string]bool{}
	for i, f := range findings {
		p := fmt.Sprintf("assessment.findings[%d]", i)
		if !lanes[f.Lane] {
			return refuse(ErrInvalid, p+".lane", "%q is not a review-finding-v1 lane", f.Lane)
		}
		if strings.TrimSpace(f.ID) == "" || strings.Contains(f.ID, "/") {
			return refuse(ErrInvalid, p+".id", "a review-finding-v1 id is non-empty and has no slash")
		}
		key := f.Lane + "/" + f.ID
		if seen[key] {
			return refuse(ErrInvalid, p, "duplicate finding %s", key)
		}
		seen[key] = true
		if _, ok := byID[f.Observation]; !ok {
			return refuse(ErrInvalid, p+".observation", "%q names no observation in this assessment", f.Observation)
		}
	}
	return nil
}

func checkMeasure(m Measure, path string) error {
	if !measureState[m.State] {
		return refuse(ErrInvalid, path+".state", "%q is not observed, unknown or not-collected", m.State)
	}
	observed := m.State == "observed"
	if observed != (m.Value != nil) {
		return refuse(ErrInvalid, path+".value", "a value is present exactly when observed; unknown is never zero")
	}
	if observed && *m.Value < 0 {
		return refuse(ErrInvalid, path+".value", "negative")
	}
	if observed != (strings.TrimSpace(m.Source) != "") {
		return refuse(ErrInvalid, path+".source", "an observed value names its source; an unobserved one names none")
	}
	return nil
}

// decodeClosed decodes exactly one JSON value into out. Duplicate keys, null,
// missing required fields, unknown fields and trailing values are refused.
// Pointer fields are the only optional fields.
func decodeClosed(data []byte, out any, name string) error {
	d := json.NewDecoder(bytes.NewReader(data))
	value, err := readJSONValue(d)
	if err != nil {
		return refuse(ErrMalformed, name, "%v", err)
	}
	if _, err = d.Token(); err != io.EOF {
		return refuse(ErrMalformed, name, "trailing data after the JSON value")
	}
	if obj, ok := value.(map[string]any); ok {
		if s, ok := obj["schema"].(string); ok && s != schemaOf(out) {
			return refuse(ErrUnsupported, name+".schema", "%q is not %s", s, schemaOf(out))
		}
	}
	if err = requiredShape(value, reflect.TypeOf(out).Elem(), name); err != nil {
		return refuse(ErrMalformed, name, "%v", err)
	}
	d = json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err = d.Decode(out); err != nil {
		return refuse(ErrMalformed, name, "%v", err)
	}
	return nil
}

// schemaOf lets an unsupported schema version be named as unsupported before
// the shape check reports it as malformed.
func schemaOf(out any) string {
	switch out.(type) {
	case *Assessment:
		return AssessmentSchema
	case *Packet:
		return PacketSchema
	case *Expected:
		return ExpectedSchema
	case *Kit:
		return KitSchema
	}
	return ""
}

func readJSONValue(d *json.Decoder) (any, error) {
	token, err := d.Token()
	if err != nil {
		return nil, err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return token, nil
	}
	switch delim {
	case '{':
		out := map[string]any{}
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return nil, err
			}
			key, ok := k.(string)
			if !ok {
				return nil, fmt.Errorf("object key is not a string")
			}
			if _, ok = out[key]; ok {
				return nil, fmt.Errorf("duplicate field %q", key)
			}
			v, err := readJSONValue(d)
			if err != nil {
				return nil, err
			}
			out[key] = v
		}
		_, err := d.Token()
		return out, err
	case '[':
		out := []any{}
		for d.More() {
			v, err := readJSONValue(d)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		_, err := d.Token()
		return out, err
	default:
		return nil, fmt.Errorf("unexpected delimiter")
	}
}

func requiredShape(v any, t reflect.Type, path string) error {
	if v == nil {
		return fmt.Errorf("%s must not be null", path)
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct:
		obj, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("%s must be an object", path)
		}
		fields := map[string]bool{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			name := strings.Split(f.Tag.Get("json"), ",")[0]
			fields[name] = true
			item, ok := obj[name]
			if !ok {
				if f.Type.Kind() == reflect.Pointer {
					continue
				}
				return fmt.Errorf("%s.%s is required", path, name)
			}
			if err := requiredShape(item, f.Type, path+"."+name); err != nil {
				return err
			}
		}
		unknown := make([]string, 0, len(obj))
		for name := range obj {
			if !fields[name] {
				unknown = append(unknown, name)
			}
		}
		if len(unknown) > 0 {
			sort.Strings(unknown)
			return fmt.Errorf("%s.%s is unknown", path, unknown[0])
		}
	case reflect.Slice:
		items, ok := v.([]any)
		if !ok {
			return fmt.Errorf("%s must be an array", path)
		}
		for _, item := range items {
			if err := requiredShape(item, t.Elem(), path+"[]"); err != nil {
				return err
			}
		}
	case reflect.String:
		if _, ok := v.(string); !ok {
			return fmt.Errorf("%s must be a string", path)
		}
	case reflect.Bool:
		if _, ok := v.(bool); !ok {
			return fmt.Errorf("%s must be a boolean", path)
		}
	case reflect.Int, reflect.Int64:
		if _, ok := v.(json.Number); !ok {
			if _, ok := v.(float64); !ok {
				return fmt.Errorf("%s must be a number", path)
			}
		}
	}
	return nil
}
