package handoff

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

var (
	ownOutcome   = regexp.MustCompile(`^REQ-[a-z0-9][a-z0-9-]{8,18}[a-z0-9]$`)
	aliasOutcome = regexp.MustCompile(`^[a-z0-9]+:REQ-[a-z0-9][a-z0-9-]{8,18}[a-z0-9]$`)
)

const productLine = "product: "

// current is the approved revision of an outcome, and whether an approval is missing or could not be read.
func (ix *index) current(outcome string) (now *string, coverage string) {
	coverage = "target-unknown"
	for _, t := range ix.Product.Targets {
		switch {
		case t.Outcome != outcome:
		case t.Approval == approved:
			now, coverage = &t.Revision, "covered"
		case t.Approval == "unavailable":
			coverage = "approval-unavailable"
		}
	}
	return now, coverage
}

func (ix *index) binding(id string) ProductBinding {
	b := ix.briefs[id]
	as := func(state, why string) ProductBinding {
		return ProductBinding{Subject: id, State: state, Locator: b.file, Reason: why}
	}
	const unclear = "could-not-check"
	if b == nil {
		b = &brief{file: id}
		if ix.unavailable(id) {
			return as(unclear, "its source is unavailable: could-not-check")
		}
		return as(unclear, "no brief with this identity is enumerated in the snapshot: could-not-check")
	}
	value, isText := b.keys["outcome"].(string)
	value = strings.TrimSpace(value)
	switch {
	case b.keys == nil:
		return as(unclear, "the frontmatter could not be read: could-not-check")
	case b.keys["outcome"] == nil:
		return as("unbound", "no outcome declared: product alignment unchecked, not aligned")
	case !isText:
		return as(unclear, "outcome is not a string: could-not-check")
	case value == "none":
		return as("none", "outcome none: the brief moves no product outcome")
	case ownOutcome.MatchString(value):
		value = b.in.Cell + ":" + b.in.Repo + ":" + value
	case is("outcome", value):
	case aliasOutcome.MatchString(value):
		return as(unclear, "outcome names another repository's register through an alias the snapshot cannot resolve: could-not-check")
	default:
		return as(unclear, "outcome is not a requirement reference: could-not-check")
	}
	revision, isText := b.keys["outcome-revision"].(string)
	p := as("bound", "declared by the brief's outcome and outcome-revision keys")
	if b.keys["outcome-revision"] == nil {
		p = as("unbound", "outcome declared without an outcome-revision: unbound, not aligned")
	} else if !isText || !is("version", revision) {
		p = as(unclear, "outcome-revision is not a revision name: could-not-check")
	} else {
		p.Declared, p.Selected = &revision, &revision
	}
	p.Outcome = &value
	return p
}

func (ix *index) assess(b ProductBinding) ProductAssessment {
	a := ProductAssessment{Subject: b.Subject, Outcome: b.Outcome, Relation: "primary", Bound: b.Declared, Result: "unknown"}
	switch b.State {
	case "none":
		a.Result, a.Coverage, a.Reason = "not-applicable", "covered", "outcome none"
		return a
	case "could-not-check":
		a.Coverage, a.Reason = b.State, b.Reason
		return a
	}
	if b.Outcome != nil {
		a.Current, a.Coverage = ix.current(*b.Outcome)
	}
	switch {
	case b.State == "unbound":
		a.Coverage, a.Reason = "unbound", "no product binding: unchecked, not aligned"
	case a.Coverage == "approval-unavailable":
		a.Reason = "a product approval for this outcome is unavailable to this run: could-not-check"
	case a.Coverage == "target-unknown":
		a.Reason = "the snapshot supplies no approved product target for this outcome"
	case *a.Bound == *a.Current:
		a.Result, a.Reason = "aligned", "bound to the current approved product target"
	default:
		a.Result, a.Reason = "mismatch", "bound to "+*a.Bound+"; the current approved product target is "+*a.Current
	}
	return a
}

func (ix *index) product(impacts []Impact) *Product {
	subjects := map[string]bool{ix.by: true}
	for _, im := range impacts {
		subjects[im.Subject] = true
	}
	for _, rel := range ix.Product.Relationships {
		subjects[rel.Subject] = true
	}
	p, bound := &Product{}, map[string]string{}
	for _, t := range ix.Product.Targets {
		p.Targets = append(p.Targets, ProductTarget(t))
	}
	for _, id := range kit.SortedKeys(subjects) {
		b := ix.binding(id)
		bound[id] = text(b.Outcome)
		p.Bindings = append(p.Bindings, b)
		p.Assessments = append(p.Assessments, ix.assess(b))
	}
	for _, rel := range ix.Product.Relationships {
		if bound[rel.Subject] == rel.Outcome {
			continue
		}
		now, _ := ix.current(rel.Outcome)
		p.Assessments = append(p.Assessments, ProductAssessment{
			Subject: rel.Subject, Outcome: &rel.Outcome, Relation: "secondary", Current: now, Result: "unknown", Coverage: "undiscovered",
			Reason: "a declared secondary relationship the work's own binding does not name: undiscovered, not aligned",
		})
	}
	sort.SliceStable(p.Assessments, func(i, j int) bool {
		key := func(a ProductAssessment) []string { return []string{a.Subject, a.Relation, text(a.Outcome)} }
		return slices.Compare(key(p.Assessments[i]), key(p.Assessments[j])) < 0
	})
	return p
}

// decided is the last decision on the drift that an assessment shows.
func (p *Product) decided(a ProductAssessment) *ProductDisposition {
	if a.Current != nil {
		for _, d := range slices.Backward(p.Dispositions) {
			if d.Subject == a.Subject && d.Outcome == text(a.Outcome) && d.ExpectedRevision == *a.Current {
				return &d
			}
		}
	}
	return nil
}

// scope says what a receipt with this product part covers, and what its assessments leave to do.
func (p *Product) scope() []string {
	if p == nil {
		return []string{ArchitectureOnly}
	}
	out := []string{ProductAssessed}
	for _, a := range p.Assessments {
		outcome := text(a.Outcome)
		if outcome == "" {
			outcome = "(no outcome)"
		}
		d := p.decided(a)
		switch {
		case a.Result == "mismatch":
			line := a.Subject + " " + outcome + " bound " + *a.Bound + ", current " + *a.Current
			if d != nil {
				out = append(out, productLine+d.Decision+": "+line+" (decided by "+d.DecidedBy+")")
			} else {
				out = append(out, productLine+"mismatch: "+line+": needs a continue, adapt or stop disposition")
			}
		case a.Result != "unknown":
		case d != nil && (a.Coverage == "unbound" || a.Coverage == "undiscovered"):
			out = append(out, productLine+d.Decision+": "+a.Subject+" "+outcome+" ("+a.Relation+", "+a.Coverage+") current "+*a.Current+
				" (decided by "+d.DecidedBy+")")
		default:
			out = append(out, productLine+"unknown: "+a.Subject+" "+outcome+" ("+a.Relation+"): "+a.Coverage)
		}
	}
	return out
}

// rescope puts the scope and product lines, freshly made, in front of the other prerequisites.
func (p *Product) rescope(rest []string) []string {
	return append(p.scope(), slices.DeleteFunc(slices.Clone(rest), isScope)...)
}

func isScope(line string) bool {
	return line == ArchitectureOnly || line == ProductAssessed || strings.HasPrefix(line, productLine)
}

func (c *comparison) compareProduct() {
	fresh, prior := c.fresh.Product, c.prior.Product
	if fresh == nil {
		return
	}
	if prior == nil {
		prior = &Product{}
	}
	was, now, assessed := map[string]ProductTarget{}, map[string]ProductTarget{}, map[string]ProductAssessment{}
	for _, t := range prior.Targets {
		was[t.Outcome+"@"+t.Revision] = t
	}
	for _, t := range fresh.Targets {
		now[t.Outcome+"@"+t.Revision] = t
	}
	for _, k := range union(was, now) {
		p, inPrior := was[k]
		f, inFresh := now[k]
		if inPrior && inFresh && p == f {
			continue
		}
		if !inFresh {
			f = p
		}
		switch k = "product-target:" + k; f.Approval {
		case "unapproved":
			c.add(k, Ignored, "an unapproved rival product target cannot stale approved work")
		case "unavailable":
			c.add(k, Assess, "the product approval is unavailable to this run: could-not-check; the architecture baseline is unchanged")
		default:
			c.add(k, Assess, "the approved product target changed; the architecture baseline is unchanged: assess each bound work item")
		}
	}
	for _, a := range prior.Assessments {
		assessed[a.key()] = a
	}
	for _, a := range fresh.Assessments {
		p, ok := assessed[a.key()]
		if ok && p.Result == a.Result && p.Coverage == a.Coverage && same(p.Bound, a.Bound) && same(p.Current, a.Current) {
			continue
		}
		outcome := text(a.Outcome)
		if outcome == "" {
			outcome = "(no outcome)"
		}
		c.add("product:"+a.Subject+":"+outcome, Assess, a.Result+" ("+a.Coverage+"): "+a.Reason)
	}
}

// mergeProduct keeps the prior receipt's decisions, and its first selection for a binding whose outcome is the same.
func (c *comparison) mergeProduct() *Product {
	if c.fresh.Product == nil {
		return nil
	}
	out := *c.fresh.Product
	out.Bindings = slices.Clone(out.Bindings)
	if prior := c.prior.Product; prior != nil {
		was := map[string]ProductBinding{}
		for _, b := range prior.Bindings {
			was[b.Subject] = b
		}
		for i, b := range out.Bindings {
			if p, ok := was[b.Subject]; ok && b.State == "bound" && p.Selected != nil && same(p.Outcome, b.Outcome) {
				out.Bindings[i].Selected = p.Selected
			}
		}
		out.Dispositions = slices.Clone(prior.Dispositions)
	}
	return &out
}
