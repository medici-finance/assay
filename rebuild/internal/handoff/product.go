package handoff

import (
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const productPrefix = "product: "

var (
	localOutcomeRe = regexp.MustCompile(`^REQ-[a-z0-9][a-z0-9-]{8,18}[a-z0-9]$`)
	aliasOutcomeRe = regexp.MustCompile(`^[a-z0-9]+:REQ-[a-z0-9][a-z0-9-]{8,18}[a-z0-9]$`)
)

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (a ProductAssessment) key() string {
	return a.Subject + "\x00" + deref(a.Outcome) + "\x00" + a.Relation
}

func (a ProductAssessment) outcome() string {
	if a.Outcome == nil {
		return "(no outcome)"
	}
	return *a.Outcome
}

// currentTarget is the last approved target of an outcome. An approval that could not be read after it hides whether
// it is still the last.
func (ix *index) currentTarget(outcome string) (current *string, coverage string) {
	coverage = "target-unknown"
	for _, t := range ix.Product.Targets {
		switch {
		case t.Outcome != outcome:
		case t.Approval == "approved":
			current, coverage = &t.Revision, "covered"
		case t.Approval == "unavailable":
			coverage = "approval-unavailable"
		}
	}
	return current, coverage
}

// binding reads which product outcome a brief says it moves, and at which revision.
func (ix *index) binding(id string) ProductBinding {
	b := ix.briefs[id]
	pb := ProductBinding{Subject: id, State: "could-not-check", Locator: id}
	is := func(state, reason string) ProductBinding {
		pb.State, pb.Reason = state, reason
		return pb
	}
	if b == nil && ix.unavailable(id) {
		return is(pb.State, "its source is unavailable: could-not-check")
	}
	if b == nil {
		return is(pb.State, "no brief with this identity is enumerated in the snapshot: could-not-check")
	}
	pb.Locator = b.locator("")
	outcome, isText := b.outcome.(string)
	outcome = strings.TrimSpace(outcome)
	switch {
	case !b.readable:
		return is(pb.State, "the frontmatter could not be read: could-not-check")
	case b.outcome == nil:
		return is("unbound", "no outcome declared: product alignment unchecked, not aligned")
	case !isText:
		return is(pb.State, "outcome is not a string: could-not-check")
	case outcome == "none":
		return is("none", "outcome none: the brief moves no product outcome")
	case localOutcomeRe.MatchString(outcome):
		outcome = b.src.Cell + ":" + b.src.Repo + ":" + outcome
	case outcomeRe.MatchString(outcome):
	case aliasOutcomeRe.MatchString(outcome):
		return is(pb.State, "outcome names another repository's register through an alias the snapshot cannot resolve: could-not-check")
	default:
		return is(pb.State, "outcome is not a requirement reference: could-not-check")
	}
	pb.Outcome = &outcome
	if b.outcomeAt == nil {
		return is("unbound", "outcome declared without an outcome-revision: unbound, not aligned")
	}
	rev, isText := b.outcomeAt.(string)
	if !isText || !nameRe.MatchString(rev) {
		return is(pb.State, "outcome-revision is not a revision name: could-not-check")
	}
	pb.Declared, pb.Selected = &rev, &rev
	return is("bound", "declared by the brief's outcome and outcome-revision keys")
}

func (ix *index) assess(pb ProductBinding) ProductAssessment {
	a := ProductAssessment{Subject: pb.Subject, Outcome: pb.Outcome, Relation: "primary", Bound: pb.Declared}
	is := func(result, coverage, reason string) ProductAssessment {
		a.Result, a.Coverage, a.Reason = result, coverage, reason
		return a
	}
	switch pb.State {
	case "none":
		return is("not-applicable", "covered", "outcome none")
	case "could-not-check":
		return is("unknown", "could-not-check", pb.Reason)
	}
	coverage := ""
	if pb.Outcome != nil {
		a.Current, coverage = ix.currentTarget(*pb.Outcome)
	}
	switch {
	case pb.State == "unbound":
		return is("unknown", "unbound", "no product binding: unchecked, not aligned")
	case coverage == "approval-unavailable":
		return is("unknown", coverage, "a product approval for this outcome is unavailable to this run: could-not-check")
	case coverage == "target-unknown":
		return is("unknown", coverage, "the snapshot supplies no approved product target for this outcome")
	case *a.Bound == *a.Current:
		return is("aligned", coverage, "bound to the current approved product target")
	}
	return is("mismatch", coverage, "bound to "+*a.Bound+"; the current approved product target is "+*a.Current)
}

// product assesses the declaring brief, every impact, and every brief the snapshot relates to an outcome.
func (ix *index) product(impacts []Impact) *Product {
	if ix.Product == nil {
		return nil
	}
	pr := &Product{[]ProductTarget{}, []ProductBinding{}, []ProductAssessment{}, []Disposition{}}
	for _, t := range ix.Product.Targets {
		pr.Targets = append(pr.Targets, ProductTarget(t))
	}
	subjects := []string{ix.DeclaredBy}
	for _, im := range impacts {
		subjects = append(subjects, im.Subject)
	}
	for _, r := range ix.Product.Relationships {
		subjects = append(subjects, r.Subject)
	}
	bound := map[string]string{}
	for _, id := range sortedSet(subjects) {
		pb := ix.binding(id)
		bound[id] = deref(pb.Outcome)
		pr.Bindings = append(pr.Bindings, pb)
		pr.Assessments = append(pr.Assessments, ix.assess(pb))
	}
	for _, r := range ix.Product.Relationships {
		if bound[r.Subject] != r.Outcome {
			current, _ := ix.currentTarget(r.Outcome)
			pr.Assessments = append(pr.Assessments, ProductAssessment{Subject: r.Subject, Outcome: &r.Outcome, Relation: "secondary",
				Current: current, Result: "unknown", Coverage: "undiscovered",
				Reason: "a declared secondary relationship the work's own binding does not name: undiscovered, not aligned"})
		}
	}
	slices.SortStableFunc(pr.Assessments, func(a, b ProductAssessment) int {
		order := func(a ProductAssessment) []string { return []string{a.Subject, a.Relation, deref(a.Outcome)} }
		return slices.Compare(order(a), order(b))
	})
	return pr
}

// decided is the last disposition of an assessment made against the target that is current now.
func (pr *Product) decided(a ProductAssessment) *Disposition {
	if a.Outcome == nil || a.Current == nil {
		return nil
	}
	for i := len(pr.Dispositions) - 1; i >= 0; i-- {
		if d := &pr.Dispositions[i]; d.Subject == a.Subject && d.Outcome == *a.Outcome && d.ExpectedRevision == *a.Current {
			return d
		}
	}
	return nil
}

// withProductScope puts the scope and product lines, freshly made, in front of the other prerequisites.
func withProductScope(rest []string, pr *Product) []string {
	out := []string{ArchitectureOnly}
	if pr != nil {
		out = []string{ProductAssessed}
		for _, a := range pr.Assessments {
			d, what := pr.decided(a), a.Subject+" "+a.outcome()
			gap := what + " (" + a.Relation
			switch {
			case a.Result == "mismatch" && d != nil:
				out = append(out, productPrefix+d.Decision+": "+what+" bound "+*a.Bound+", current "+*a.Current+" (decided by "+d.DecidedBy+")")
			case a.Result == "mismatch":
				out = append(out, productPrefix+"mismatch: "+what+" bound "+*a.Bound+", current "+*a.Current+": needs a continue, adapt or stop disposition")
			case a.Result == "unknown" && d != nil && (a.Coverage == "unbound" || a.Coverage == "undiscovered"):
				out = append(out, productPrefix+d.Decision+": "+gap+", "+a.Coverage+") current "+*a.Current+" (decided by "+d.DecidedBy+")")
			case a.Result == "unknown":
				out = append(out, productPrefix+"unknown: "+gap+"): "+a.Coverage)
			}
		}
	}
	return append(out, slices.DeleteFunc(slices.Clone(rest), isScope)...)
}

func isScope(line string) bool {
	return line == ArchitectureOnly || line == ProductAssessed || strings.HasPrefix(line, productPrefix)
}

func (c *comparison) compareProduct() {
	fresh, prior := c.fresh.Product, c.prior.Product
	if fresh == nil {
		return
	}
	if prior == nil {
		prior = &Product{}
	}
	was, is := map[string]ProductTarget{}, map[string]ProductTarget{}
	for _, t := range prior.Targets {
		was[t.Outcome+"@"+t.Revision] = t
	}
	for _, t := range fresh.Targets {
		is[t.Outcome+"@"+t.Revision] = t
	}
	for _, k := range unionKeys(was, is) {
		t, ok := is[k]
		if ok && was[k] == t {
			continue
		}
		if !ok {
			t = was[k]
		}
		switch t.Approval {
		case "unapproved":
			c.add("product-target:"+k, "ignored", "an unapproved rival product target cannot stale approved work")
		case "unavailable":
			c.add("product-target:"+k, "assess", "the product approval is unavailable to this run: could-not-check; the architecture baseline is unchanged")
		default:
			c.add("product-target:"+k, "assess",
				"the approved product target changed; the architecture baseline is unchanged: assess each bound work item")
		}
	}
	before := map[string]ProductAssessment{}
	for _, a := range prior.Assessments {
		before[a.key()] = a
	}
	for _, a := range fresh.Assessments {
		p, ok := before[a.key()]
		p.Reason = a.Reason
		if !ok || !reflect.DeepEqual(p, a) {
			c.add("product:"+a.Subject+":"+a.outcome(), "assess", a.Result+" ("+a.Coverage+"): "+a.Reason)
		}
	}
}

// mergeProduct keeps from the prior receipt the decisions, and the revision each unchanged binding first selected.
func (c *comparison) mergeProduct() *Product {
	fresh, prior := c.fresh.Product, c.prior.Product
	if fresh == nil || prior == nil {
		return fresh
	}
	out := *fresh
	out.Bindings, out.Dispositions = slices.Clone(fresh.Bindings), prior.Dispositions
	for i, b := range out.Bindings {
		for _, p := range prior.Bindings {
			if p.Subject == b.Subject && b.State == "bound" && p.Selected != nil && reflect.DeepEqual(p.Outcome, b.Outcome) {
				out.Bindings[i].Selected = p.Selected
			}
		}
	}
	return &out
}

// Dispose records a decision on a drift the receipt shows. One made on another receipt or target is refused.
func Dispose(h *Handoff, d Disposition) (*Handoff, error) {
	const p = "$.product.dispositions"
	if h.Product == nil {
		return nil, refuse("disposition-scope", "$.product", "the receipt carries no product binding to decide")
	}
	if want := h.Digest(); d.Basis != want {
		return nil, refuse("stale-disposition", p+".basis",
			"the disposition was prepared on receipt %s, but the receipt is now %s: re-read it and decide again", d.Basis, want)
	}
	id, _, err := fullID(d.Subject, nil)
	if err != nil {
		return nil, refuse("qualified-id", p+".subject", "%v", err)
	}
	d.Subject = id
	i := slices.IndexFunc(h.Product.Assessments, func(a ProductAssessment) bool { return a.Subject == id && deref(a.Outcome) == d.Outcome })
	if i < 0 {
		return nil, refuse("disposition-scope", p+".subject", "%s has no product assessment for %s", id, d.Outcome)
	}
	switch a := h.Product.Assessments[i]; {
	case a.Current == nil:
		return nil, refuse("disposition-scope", p+".expected_revision",
			"%s has no current approved product target (%s): nothing to decide against", d.Outcome, a.Coverage)
	case a.Result != "mismatch" && a.Coverage != "unbound" && a.Coverage != "undiscovered":
		return nil, refuse("disposition-scope", p+".decision", "%s is %s (%s) for %s: there is no drift to decide", id, a.Result, a.Coverage, d.Outcome)
	case d.ExpectedRevision != *a.Current:
		return nil, refuse("stale-disposition", p+".expected_revision",
			"the disposition expects product target %s, but the current approved target is %s: a stale rebinding", d.ExpectedRevision, *a.Current)
	case d.DecidedBy != h.Readiness.DecidingRole:
		return nil, refuse("disposition-scope", p+".decided_by", "%q is not the receipt's deciding role %q", d.DecidedBy, h.Readiness.DecidingRole)
	}
	c, err := DecodeHandoff(h.Canonical())
	if err != nil {
		return nil, err
	}
	c.Product.Dispositions = append(c.Product.Dispositions, d)
	c.Readiness.Prerequisites = withProductScope(c.Readiness.Prerequisites, c.Product)
	raw := c.Canonical()
	return DecodeHandoff(raw) // refuses a malformed decision, rationale or role name
}

func unionKeys[A, B any](a map[string]A, b map[string]B) []string {
	return sortedSet(append(kit.SortedKeys(a), kit.SortedKeys(b)...))
}
