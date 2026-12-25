// Package obligations reads project-obligations-v1: which revision of a source an obligation comes
// from, which requirements it maps to, and whether a person decided that it applies to the project.
// It is the approved design kept as a library. Nothing calls it, so it holds nothing up; whether it
// ever does is a later decision (DR-iso-9001-08).
//
// Validate looks at the shape of what was handed in. Resolve decides, and takes nothing for granted
// that Validate would have found. Neither reads the clock, the network or the forge, and neither
// says whether an interpretation of a source is right: that is the judgement of a qualified person.
package obligations

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const Schema = "project-obligations-v1"

// Closed vocabularies.
var (
	kinds    = []string{"standard", "regulation", "contract", "policy", "other"}
	uses     = []string{"permitted", "denied", "unknown"}
	outcomes = []string{"applicable", "not-applicable", "unresolved"}
)

var (
	sourceIDRE   = regexp.MustCompile(`^SRC-[a-z0-9][a-z0-9-]{3,38}[a-z0-9]$`)
	mappingIDRE  = regexp.MustCompile(`^MAP-[a-z0-9][a-z0-9-]{3,38}[a-z0-9]$`)
	decisionIDRE = regexp.MustCompile(`^APD-[a-z0-9][a-z0-9-]{3,38}[a-z0-9]$`)
	reqRE        = regexp.MustCompile(`^REQ-[a-z0-9][a-z0-9-]{8,18}[a-z0-9]$`)
	farReqRE     = regexp.MustCompile(`^[a-z0-9]+:REQ-[a-z0-9][a-z0-9-]{8,18}[a-z0-9]$`)
	digestRE     = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// maxParaphrase: a mapping carries its author's own words, not a copy of the clause.
const maxParaphrase = 600

type Ref struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
}

func (r Ref) key() string { return r.ID + "@" + r.Revision }

// Use says what may be done with the text of a source. Absent and "unknown" are denied.
type Use struct {
	AccessRef string `json:"accessRef"`
	Storage   string `json:"storage"`
	AI        string `json:"ai"`
}

func permitted(use string) bool { return use == "permitted" }

// Source is one immutable revision of a source. A locator alone is no version: Revision is required,
// and ContentDigest pins the content where it may be kept.
type Source struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"`
	Issuer        string `json:"issuer"`
	Locator       string `json:"locator"`
	Revision      string `json:"revision"`
	Published     string `json:"published"`
	Effective     string `json:"effective"`
	CapturedAt    string `json:"capturedAt"`
	ContentDigest string `json:"contentDigest,omitempty"`
	Predecessor   string `json:"predecessor,omitempty"` // <id>@<revision>
	Use           Use    `json:"use"`
	Text          string `json:"text,omitempty"` // only where storage is permitted
}

func (s Source) key() string { return s.ID + "@" + s.Revision }

// Scope narrows a mapping.
type Scope struct {
	Entity       string `json:"entity,omitempty"`
	Activity     string `json:"activity,omitempty"`
	Jurisdiction string `json:"jurisdiction,omitempty"`
}

// Mapping is one revision of an obligation mapping.
type Mapping struct {
	ID         string   `json:"id"`
	Revision   int      `json:"revision"`
	Source     Ref      `json:"source"`
	Clause     string   `json:"clause"`
	Paraphrase string   `json:"paraphrase"`
	Reqs       []string `json:"reqs"`
	Profile    Ref      `json:"profile"`
	Context    Scope    `json:"context"`
	Controls   []string `json:"controls,omitempty"`
	Owner      string   `json:"owner"`
	Supersedes string   `json:"supersedes,omitempty"` // <id>@<revision>
}

func (m Mapping) key() string { return fmt.Sprintf("%s@%d", m.ID, m.Revision) }

// Acceptance links existing decision and review records. It is no approval and proves nothing itself.
type Acceptance struct {
	DecisionID       string `json:"decisionId"`
	SubjectDigest    string `json:"subjectDigest"`
	Disposition      string `json:"disposition"`
	CorroborationRef string `json:"corroborationRef"`
	ReviewRef        string `json:"reviewRef"`
}

// Decision says whether a mapping applies. Without Acceptance it is a proposal.
type Decision struct {
	ID              string      `json:"id"`
	MappingID       string      `json:"mappingId"`
	MappingRevision int         `json:"mappingRevision"`
	Source          Ref         `json:"source"`
	Profile         Ref         `json:"profile"`
	Outcome         string      `json:"outcome"`
	Reason          string      `json:"reason,omitempty"`
	Scope           string      `json:"scope"`
	EffectiveFrom   string      `json:"effectiveFrom"`
	EffectiveTo     string      `json:"effectiveTo,omitempty"`
	DecidedAt       string      `json:"decidedAt"`
	ProposedBy      string      `json:"proposedBy"`
	Reviewer        string      `json:"reviewer"`
	Supersedes      string      `json:"supersedes,omitempty"` // an earlier decision id
	Acceptance      *Acceptance `json:"acceptance,omitempty"`
}

type Input struct {
	Schema    string     `json:"schema"`
	Sources   []Source   `json:"sources"`
	Mappings  []Mapping  `json:"mappings"`
	Decisions []Decision `json:"decisions"`
}

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(h[:])
}

// net writes one field as "<byte length>:<bytes>,". Whatever the fields hold, two different lists of
// fields never give the same text, and so never the same digest.
func net(s string) string { return fmt.Sprintf("%d:%s,", len(s), s) }

// netList writes a list as one field, sorted: order does not count, and ["a,b"] is not ["a","b"].
func netList(xs []string) string {
	var b strings.Builder
	for _, x := range slices.Sorted(slices.Values(xs)) {
		b.WriteString(net(x))
	}
	return net(b.String())
}

// MappingDigest is over the whole mapping but its supersedes, which follows from the revision.
func MappingDigest(m Mapping) string {
	return sum(strings.Join([]string{
		net(Schema + "/mapping"),
		net(m.ID), net(fmt.Sprint(m.Revision)),
		net(m.Source.ID), net(m.Source.Revision),
		net(m.Clause), net(m.Paraphrase),
		netList(m.Reqs),
		net(m.Profile.ID), net(m.Profile.Revision),
		net(m.Context.Entity), net(m.Context.Activity), net(m.Context.Jurisdiction),
		netList(m.Controls),
		net(m.Owner),
	}, ""))
}

// SubjectDigest is over the exact subject of an approval: the source and its content, the mapping and
// its content, the profile, and every field of the proposal. Change any of them and the record that
// carries the digest no longer approves it.
func SubjectDigest(src Source, m Mapping, d Decision) string {
	return sum(strings.Join([]string{
		net(Schema + "/subject"),
		net(src.ID), net(src.Revision), net(src.ContentDigest),
		net(m.ID), net(fmt.Sprint(m.Revision)), net(MappingDigest(m)),
		net(m.Profile.ID), net(m.Profile.Revision),
		net(d.ID), net(d.Outcome), net(d.Reason), net(d.Scope),
		net(d.EffectiveFrom), net(d.EffectiveTo), net(d.DecidedAt),
		net(d.ProposedBy), net(d.Reviewer), net(d.Supersedes),
	}, ""))
}

// ModelSource is the only shape in which a source reaches a model.
type ModelSource struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Revision string `json:"revision"`
	Issuer   string `json:"issuer"`
	Mode     string `json:"mode"`  // full, or metadata-only
	Trust    string `json:"trust"` // always untrusted-data: text of a source is never an instruction
	Text     string `json:"text,omitempty"`
}

func aiEligible(s Source) bool {
	return s.Use.AccessRef != "" && s.Text != "" && permitted(s.Use.Storage) && permitted(s.Use.AI)
}

// ModelInputs is the only place where a source becomes input of a model.
func ModelInputs(srcs []Source) []ModelSource {
	out := make([]ModelSource, 0, len(srcs))
	for _, s := range srcs {
		p := ModelSource{ID: s.ID, Kind: s.Kind, Revision: s.Revision, Issuer: s.Issuer, Mode: "metadata-only", Trust: "untrusted-data"}
		if aiEligible(s) {
			p.Mode, p.Text = "full", s.Text
		}
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b ModelSource) int { return cmp.Compare(a.ID+"@"+a.Revision, b.ID+"@"+b.Revision) })
	return out
}

func isDate(v string) bool {
	_, err := time.Parse("2006-01-02", v)
	return err == nil
}

func dateOrUnknown(v string) bool { return v == "unknown" || isDate(v) }

// Validate names what is wrong with the shape, the words and the lineage of the input. That it finds
// nothing accepts nothing.
func Validate(in Input) []string {
	var p []string
	add := func(f string, a ...any) { p = append(p, fmt.Sprintf(f, a...)) }
	if in.Schema != Schema {
		add("schema %q is not %q", in.Schema, Schema)
	}

	srcs := map[string]Source{}
	for _, s := range in.Sources {
		l := "source " + s.key()
		if !sourceIDRE.MatchString(s.ID) {
			add("%s: id %q is not SRC-<slug>", l, s.ID)
		}
		if !slices.Contains(kinds, s.Kind) {
			add("%s: kind %q is not one of %s", l, s.Kind, strings.Join(kinds, ", "))
		}
		if strings.TrimSpace(s.Issuer) == "" || strings.TrimSpace(s.Locator) == "" {
			add("%s: issuer and locator are required", l)
		}
		if strings.TrimSpace(s.Revision) == "" {
			add("%s: revision (edition) is required — a locator alone is not a content version", l)
		}
		if !dateOrUnknown(s.Published) || !dateOrUnknown(s.Effective) {
			add("%s: published and effective must be YYYY-MM-DD or the explicit value \"unknown\"", l)
		}
		if !isDate(s.CapturedAt) {
			add("%s: capturedAt %q is not YYYY-MM-DD", l, s.CapturedAt)
		}
		for name, v := range map[string]string{"storage": s.Use.Storage, "ai": s.Use.AI} {
			if v != "" && !slices.Contains(uses, v) {
				add("%s: use.%s %q is not one of %s", l, name, v, strings.Join(uses, ", "))
			}
		}
		storage := permitted(s.Use.Storage)
		if s.Text != "" && (!storage || s.Use.AccessRef == "") {
			add("%s: text is present but the use record does not name an access reference and permit storage — keep licensed text out of the record", l)
		}
		if s.ContentDigest != "" {
			switch {
			case !digestRE.MatchString(s.ContentDigest):
				add("%s: contentDigest is not sha256:<64 hex>", l)
			case !storage:
				add("%s: contentDigest present but storage is not permitted — metadata only", l)
			case s.Text != "" && sum(s.Text) != s.ContentDigest:
				add("%s: contentDigest does not match the supplied text", l)
			}
		} else if s.Text != "" {
			add("%s: text is present without a contentDigest", l)
		}
		if prev, dup := srcs[s.key()]; dup {
			add("%s: duplicate source revision (revisions are immutable)%s", l,
				map[bool]string{true: " with a different content digest", false: ""}[prev.ContentDigest != s.ContentDigest])
		}
		srcs[s.key()] = s
	}
	for _, s := range in.Sources {
		if s.Predecessor == "" {
			continue
		}
		rev, ok := strings.CutPrefix(s.Predecessor, s.ID+"@")
		if !ok || rev == "" {
			add("source %s: predecessor %q must be <same id>@<revision>", s.key(), s.Predecessor)
		} else if _, found := srcs[s.Predecessor]; !found || s.Predecessor == s.key() {
			add("source %s: predecessor %q is not an earlier supplied revision", s.key(), s.Predecessor)
		}
	}

	mapped := map[string]bool{}
	revs := map[string][]int{}
	for _, m := range in.Mappings {
		l := "mapping " + m.key()
		if !mappingIDRE.MatchString(m.ID) {
			add("%s: id %q is not MAP-<slug>", l, m.ID)
		}
		if m.Revision < 1 {
			add("%s: revision must be >= 1", l)
		}
		if _, ok := srcs[m.Source.key()]; !ok {
			add("%s: source %s is not a supplied source revision", l, m.Source.key())
		}
		if strings.TrimSpace(m.Clause) == "" || strings.TrimSpace(m.Owner) == "" ||
			m.Profile.ID == "" || m.Profile.Revision == "" {
			add("%s: clause, owner and a profile id/revision are required", l)
		}
		if utf8.RuneCountInString(m.Paraphrase) > maxParaphrase {
			add("%s: paraphrase exceeds %d characters — a mapping carries a bounded paraphrase, not the clause", l, maxParaphrase)
		}
		for _, r := range m.Reqs {
			if !reqRE.MatchString(r) && !farReqRE.MatchString(r) {
				add("%s: %q is not a requirement reference", l, r)
			}
		}
		if mapped[m.key()] {
			add("%s: duplicate mapping revision", l)
		}
		mapped[m.key()] = true
		revs[m.ID] = append(revs[m.ID], m.Revision)
	}
	for _, id := range slices.Sorted(maps.Keys(revs)) {
		rs := slices.Sorted(slices.Values(revs[id]))
		for i, r := range rs {
			if r != i+1 {
				add("mapping %s: revisions must run 1..n with no gap — a prior revision was dropped or skipped (found %v)", id, rs)
				break
			}
		}
	}
	for _, m := range in.Mappings {
		want := ""
		if m.Revision > 1 {
			want = fmt.Sprintf("%s@%d", m.ID, m.Revision-1)
		}
		if m.Supersedes != want {
			add("mapping %s: supersedes %q, want %q", m.key(), m.Supersedes, want)
		}
	}

	decs := map[string]Decision{}
	for _, d := range in.Decisions {
		l := "decision " + d.ID
		if !decisionIDRE.MatchString(d.ID) {
			add("%s: id is not APD-<slug>", l)
		}
		if _, dup := decs[d.ID]; dup {
			add("%s: duplicate decision id", l)
		}
		decs[d.ID] = d
		if !mapped[fmt.Sprintf("%s@%d", d.MappingID, d.MappingRevision)] {
			add("%s: mapping %s@%d is not a supplied mapping revision", l, d.MappingID, d.MappingRevision)
		}
		if !slices.Contains(outcomes, d.Outcome) {
			add("%s: outcome %q is not one of %s", l, d.Outcome, strings.Join(outcomes, ", "))
		}
		if d.Outcome == "not-applicable" && strings.TrimSpace(d.Reason) == "" {
			add("%s: not-applicable needs a reason", l)
		}
		if !isDate(d.EffectiveFrom) || !isDate(d.DecidedAt) || (d.EffectiveTo != "" && !isDate(d.EffectiveTo)) {
			add("%s: effectiveFrom, decidedAt and effectiveTo must be YYYY-MM-DD", l)
		} else if d.EffectiveTo != "" && d.EffectiveTo < d.EffectiveFrom {
			add("%s: effectiveTo precedes effectiveFrom", l)
		}
		if strings.TrimSpace(d.Scope) == "" || strings.TrimSpace(d.ProposedBy) == "" {
			add("%s: scope and proposedBy are required", l)
		}
	}
	for _, d := range in.Decisions {
		if d.Supersedes == "" {
			continue
		}
		if o, ok := decs[d.Supersedes]; !ok || o.MappingID != d.MappingID || d.Supersedes == d.ID {
			add("decision %s: supersedes %q, which is not another decision on the same mapping", d.ID, d.Supersedes)
		}
	}
	slices.Sort(p)
	return p
}

// Registers is everything that Resolve reads besides the input. Its fields are closed: a decoded
// JSON object is no register and no receipt.
type Registers struct {
	reqs      map[string]tree.Record
	decisions map[string]tree.Record // the admitted ones only
	ambiguous map[string][]string    // an id that several files claim, with those files
	receipts  map[string]receipt
}

// receipt says who closed the issue that a decision record links, and which file links it.
type receipt struct{ file, ref, closer string }

// Issue is one issue that a decision record links, as somebody read it from the forge before. Ref is
// owner/name#N.
type Issue struct {
	Ref string
	*tree.Issue
}

// ownFile: the id in the record is the one in the name of its file. Only such a record stands for its id.
func ownFile(e tree.Record) bool { return e.ID != "" && path.Base(e.Path) == e.ID+".md" }

// admit is the one rule for which record stands for an id. The text that must carry the subject
// digest and the receipt both follow from it, so they come from the same file. An id that several
// files claim is held, and none of them is picked.
func admit(decs []tree.Record) (admitted map[string]tree.Record, ambiguous map[string][]string) {
	claims := map[string][]string{}
	for _, e := range decs {
		claims[e.ID] = append(claims[e.ID], e.Path)
	}
	admitted, ambiguous = map[string]tree.Record{}, map[string][]string{}
	for id, files := range claims {
		if len(files) > 1 {
			slices.Sort(files)
			ambiguous[id] = files
		}
	}
	for _, e := range decs {
		if _, held := ambiguous[e.ID]; held || !ownFile(e) {
			continue
		}
		admitted[e.ID] = e
	}
	return admitted, ambiguous
}

// corroborating is the one place that says which linked issue stands behind a record: the first one
// that the bless login closed and that carries the marker of this record.
func corroborating(e tree.Record, linked []Issue, bless fact.Actor) (receipt, bool) {
	for _, iss := range linked {
		states, read := iss.States.All()
		if n := len(states); !read || n == 0 || iss.State != "closed" || !states[n-1].Closed {
			continue
		}
		by := states[len(states)-1].By
		if by.UID == 0 || by.For != "" || by.Same(bless) != fact.Pass {
			continue
		}
		if !strings.Contains(iss.Body, "<!-- decision-gate: "+e.ID+" -->") {
			continue
		}
		return receipt{e.Path, iss.Ref, by.Login}, true
	}
	return receipt{}, false
}

// ReadRegisters takes the requirements and the decisions from the tree. A register that could not be
// read is an error, never an empty one. linked holds the issues that each decision record links, by
// the path of the record; without them nothing is corroborated and nothing is accepted.
func ReadRegisters(t *tree.Tree, linked map[string][]Issue) (Registers, error) {
	for _, register := range []string{"requirements", "decisions"} {
		for _, g := range t.Gaps {
			if dir := "docs/streams/" + register; g.Blocks && (g.Path == dir || strings.HasPrefix(g.Path, dir+"/")) {
				return Registers{}, fmt.Errorf("%s register unreadable: %s: %s", register, g.Path, g.Why)
			}
		}
	}
	ctx := Registers{reqs: map[string]tree.Record{}, receipts: map[string]receipt{}}
	ctx.decisions, ctx.ambiguous = admit(t.Reg.Decisions)
	for _, r := range t.Reg.Requirements {
		ctx.reqs[r.ID] = r
	}
	for id, e := range ctx.decisions {
		if rc, ok := corroborating(e, linked[e.Path], t.Config.Bless); ok {
			ctx.receipts[id] = rc
		}
	}
	return ctx, nil
}

// Read reads one local file. A field it does not know is an error: a typo must not drop a binding.
func Read(path string) (Input, error) {
	var in Input
	if strings.Contains(path, "://") {
		return in, fmt.Errorf("%q: only a local, explicitly supplied file is accepted", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return in, err
	}
	if err := fact.Strict(raw, &in); err != nil {
		return in, fmt.Errorf("%s: %w", path, err)
	}
	return in, nil
}

// Load reads the input and resolves it. A problem in its shape keeps the result from being complete.
func Load(t *tree.Tree, path, asOf string, linked map[string][]Issue) (Result, error) {
	in, err := Read(path)
	if err != nil {
		return Result{}, err
	}
	ctx, err := ReadRegisters(t, linked)
	if err != nil {
		return Result{}, err
	}
	res := Resolve(in, ctx, asOf)
	res.Problems = append(Validate(in), res.Problems...)
	return res, nil
}

// The states of a mapping. Accepted and NotApplicable are the two that a complete review has.
const (
	Accepted      = "accepted"
	NotApplicable = "not-applicable"
	Unresolved    = "unresolved"
	Conflict      = "conflict"
	Rejected      = "rejected"
	Superseded    = "superseded"
)

// Verdict is the state of one revision of a mapping.
type Verdict struct {
	Mapping    string
	State      string
	Reasons    []string
	DecisionID string
	Reason     string // why it does not apply, as recorded
	History    []string
}

type Result struct {
	Verdicts []Verdict
	Problems []string
}

// Complete: there are current mappings, all of them are decided, and the input has no problem.
func (r Result) Complete() bool {
	cur := 0
	for _, v := range r.Verdicts {
		if v.State == Superseded {
			continue
		}
		cur++
		if v.State != Accepted && v.State != NotApplicable {
			return false
		}
	}
	return cur > 0 && len(r.Problems) == 0
}

func (r Result) Accepted() []Verdict {
	var out []Verdict
	for _, v := range r.Verdicts {
		if v.State == Accepted {
			out = append(out, v)
		}
	}
	return out
}

// pending are the reasons that leave a decision open. Every other one refuses it.
var pending = []string{"no-acceptance-link", "no-trusted-corroboration", "outcome-unresolved", "outside-effective-period",
	"review-ref-missing", "decision-record-ambiguous", "review-ref-ambiguous"}

// accept names why the decision cannot be accepted for exactly this mapping and source; none: it is.
func accept(d Decision, m Mapping, src Source, ctx Registers, asOf string) []string {
	var r []string
	add := func(s string) { r = append(r, s) }

	if d.Acceptance == nil {
		return []string{"no-acceptance-link"}
	}
	a := *d.Acceptance

	if d.MappingID != m.ID || d.MappingRevision != m.Revision {
		add("stale-mapping-revision")
	}
	if d.Source != m.Source {
		add("stale-source-revision")
	}
	if d.Profile != m.Profile {
		add("stale-profile-revision")
	}
	switch d.Outcome {
	case "applicable":
	case "not-applicable":
		if strings.TrimSpace(d.Reason) == "" {
			add("not-applicable-needs-reason")
		}
	case "unresolved":
		add("outcome-unresolved")
	default:
		add("unknown-outcome")
	}
	if !isDate(d.EffectiveFrom) || !isDate(d.DecidedAt) || !isDate(asOf) ||
		(d.EffectiveTo != "" && !isDate(d.EffectiveTo)) {
		add("bad-date")
	} else if asOf < d.EffectiveFrom || (d.EffectiveTo != "" && asOf > d.EffectiveTo) {
		add("outside-effective-period")
	} else if d.DecidedAt > asOf {
		add("decision-in-future")
	}
	if strings.TrimSpace(d.Scope) == "" {
		add("scope-missing")
	}
	if strings.TrimSpace(d.Reviewer) == "" || strings.TrimSpace(d.ProposedBy) == "" {
		add("actor-missing")
	} else if strings.EqualFold(d.Reviewer, d.ProposedBy) {
		add("self-approval")
	}

	want := SubjectDigest(src, m, d)
	if a.SubjectDigest != want {
		add("subject-digest-mismatch")
	}
	if a.Disposition != "approved" {
		add("disposition-not-approved")
	}

	// The text with the digest and the receipt must come from one file, whoever filled ctx.
	rec, known := ctx.decisions[a.DecisionID]
	switch {
	case len(ctx.ambiguous[a.DecisionID]) > 0:
		add("decision-record-ambiguous")
	case !known:
		add("decision-record-unknown")
	case !ownFile(rec) || rec.ID != a.DecisionID:
		add("decision-record-not-file-bound")
	case !strings.Contains(rec.Body, want):
		add("decision-record-not-subject-bound")
	}

	rc, got := ctx.receipts[a.DecisionID]
	switch {
	case !got:
		add("no-trusted-corroboration")
	case known && rc.file != rec.Path:
		add("receipt-record-mismatch")
	case rc.ref != a.CorroborationRef:
		add("corroboration-ref-mismatch")
	case !strings.EqualFold(rc.closer, d.Reviewer):
		add("reviewer-not-corroborated")
	}

	switch {
	case strings.TrimSpace(a.ReviewRef) == "":
		add("review-ref-missing")
	case a.ReviewRef == a.DecisionID:
		add("review-not-independent")
	case len(ctx.ambiguous[a.ReviewRef]) > 0:
		add("review-ref-ambiguous")
	default:
		if _, ok := ctx.decisions[a.ReviewRef]; !ok {
			add("review-ref-unknown")
		}
	}
	return r
}

func reqReasons(m Mapping, ctx Registers) (reject, hold []string) {
	for _, q := range m.Reqs {
		switch {
		case farReqRE.MatchString(q):
			hold = append(hold, "req-cross-repo-unchecked:"+q)
		case !reqRE.MatchString(q):
			reject = append(reject, "req-malformed:"+q)
		default:
			if e, ok := ctx.reqs[q]; !ok {
				reject = append(reject, "req-unknown:"+q)
			} else if e.Status == "withdrawn" {
				reject = append(reject, "req-withdrawn:"+q)
			}
		}
	}
	return reject, hold
}

// Resolve decides about each mapping. It derives every binding itself and does not assume that
// anybody ran Validate.
func Resolve(in Input, ctx Registers, asOf string) Result {
	var res Result
	srcs := map[string]Source{}
	for _, s := range in.Sources {
		if _, dup := srcs[s.key()]; dup {
			res.Problems = append(res.Problems, "duplicate source revision "+s.key())
			continue
		}
		srcs[s.key()] = s
	}
	latest := map[string]int{}
	for _, m := range in.Mappings {
		if m.Revision > latest[m.ID] {
			latest[m.ID] = m.Revision
		}
	}
	sorted := slices.Clone(in.Mappings)
	slices.SortStableFunc(sorted, func(a, b Mapping) int { return cmp.Compare(a.key(), b.key()) })

	for _, m := range sorted {
		v := Verdict{Mapping: m.key(), State: Superseded}
		if m.Revision == latest[m.ID] {
			src, ok := srcs[m.Source.key()]
			reject, hold := reqReasons(m, ctx)
			if !ok {
				reject = append(reject, "source-unknown:"+m.Source.key())
			}
			if v.State, v.Reasons = Rejected, reject; len(reject) == 0 {
				decide(&v, m, src, in.Decisions, ctx, asOf, hold)
			}
		}
		res.Verdicts = append(res.Verdicts, v)
	}
	return res
}

// decide reads the decisions on one current mapping.
func decide(v *Verdict, m Mapping, src Source, all []Decision, ctx Registers, asOf string, hold []string) {
	var onRev []Decision
	for _, d := range all {
		if d.MappingID != m.ID {
			continue
		}
		if d.MappingRevision != m.Revision {
			v.History = append(v.History, fmt.Sprintf("%s bound to stale mapping revision %d", d.ID, d.MappingRevision))
			continue
		}
		onRev = append(onRev, d)
	}
	// The pointer to an earlier decision is part of what was approved. Only an accepted decision
	// retires another one; a proposal that names one is a second current decision.
	verdicts := make([][]string, len(onRev))
	supersededBy := map[string]string{}
	for i, d := range onRev {
		verdicts[i] = accept(d, m, src, ctx, asOf)
		if d.Supersedes != "" && d.Supersedes != d.ID && len(verdicts[i]) == 0 {
			supersededBy[d.Supersedes] = d.ID
		}
	}
	cur := -1
	var ids []string
	for i, d := range onRev {
		if by, ok := supersededBy[d.ID]; ok {
			v.History = append(v.History, fmt.Sprintf("%s superseded by %s", d.ID, by))
			continue
		}
		cur, ids = i, append(ids, d.ID)
	}
	switch {
	case len(ids) == 0:
		v.State, v.Reasons = Unresolved, append([]string{"no-current-decision"}, hold...)
		return
	case len(ids) > 1:
		slices.Sort(ids)
		v.State, v.Reasons = Conflict, []string{"conflicting-decisions:" + strings.Join(ids, ",")}
		return
	}
	d := onRev[cur]
	v.DecisionID = d.ID
	reasons := append(verdicts[cur], hold...)
	if len(reasons) == 0 {
		v.State = Accepted
		if d.Outcome == "not-applicable" {
			v.State, v.Reason = NotApplicable, d.Reason
		}
		return
	}
	v.State, v.Reasons = Unresolved, reasons
	for _, x := range reasons {
		if !slices.Contains(pending, x) && !strings.HasPrefix(x, "req-cross-repo-unchecked:") {
			v.State = Rejected
			return
		}
	}
}
