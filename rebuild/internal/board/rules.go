package board

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// The standing rules a decision record sets, each named <record>/<rule>.

const (
	ruleRefForm    = "<DR-id>/<rule-id>"
	ruleShapeShown = 8
	cycleShown     = 4
	ruleCheckLimit = 200
)

// Rule is one rule as it was written; shape is what its YAML gets wrong.
type Rule struct {
	ID, Statement string
	Supersedes    []string
	Check, Judged *string
	shape         []string
	noMapping     bool // the entry has no fields to look at
}

type ruleList struct {
	items   []Rule
	notList string // the kind of node that stands where the list should
}

func yamlNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.Tag == "!!null" }

func yamlKind(n *yaml.Node) string {
	names := map[yaml.Kind]string{yaml.SequenceNode: "list", yaml.MappingNode: "mapping", yaml.ScalarNode: "string", yaml.AliasNode: "YAML alias"}
	if name := names[n.Kind]; name != "" {
		return name
	}
	return "non-scalar value"
}

func (l *ruleList) UnmarshalYAML(n *yaml.Node) error {
	switch {
	case yamlNull(n):
	case n.Kind != yaml.SequenceNode:
		l.notList = yamlKind(n)
	default:
		for _, item := range n.Content {
			l.items = append(l.items, readRule(item))
		}
	}
	return nil
}

func readRule(n *yaml.Node) (r Rule) {
	bad := func(format string, a ...any) { r.shape = append(r.shape, fmt.Sprintf(format, a...)) }
	if n.Kind != yaml.MappingNode {
		r.noMapping = true
		kind := "a " + yamlKind(n)
		if yamlNull(n) {
			kind = "an empty entry"
		}
		bad("is %s; a rule must be a mapping with id:, statement: and one of check: or judged:", kind)
		return r
	}
	text := func(key string, n *yaml.Node) *string {
		s := ""
		if n.Kind != yaml.ScalarNode {
			bad("%s: must be a string, not a %s", key, yamlKind(n))
			return nil
		}
		if !yamlNull(n) {
			s = n.Value
		}
		return &s
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, val := n.Content[i], n.Content[i+1]
		key := k.Value
		switch {
		case k.Kind != yaml.ScalarNode:
			bad("has a %s as a key; rule keys are plain strings", yamlKind(k))
			continue
		case k.Tag == "!!merge" || key == "<<":
			bad("%s", "uses a YAML merge key (<<); write each rule key out in the rule itself")
			continue
		case !in(key, "id", "statement", "supersedes", "check", "judged"):
			bad("has unknown key %q; a rule's keys are id:, statement:, supersedes:, check: and judged:", key)
			continue
		case seen[key]:
			bad("%s: appears more than once; a rule key may appear once", key)
			continue
		}
		seen[key] = true
		switch key {
		case "id", "statement":
			if s := text(key, val); s != nil && key == "id" {
				r.ID = *s
			} else if s != nil {
				r.Statement = *s
			}
		case "check":
			r.Check = text(key, val)
		case "judged":
			r.Judged = text(key, val)
		case "supersedes":
			if val.Kind != yaml.SequenceNode && !yamlNull(val) {
				bad("supersedes: must be a list of %s references, not a %s", ruleRefForm, yamlKind(val))
			}
			if val.Kind == yaml.SequenceNode {
				for _, item := range val.Content {
					if s := text("supersedes: item", item); s != nil {
						r.Supersedes = append(r.Supersedes, *s)
					}
				}
			}
		}
	}
	return r
}

// indirection finds what a record's own keys leave to YAML: an aliased rules list, aliased keys and merge keys.
func indirection(front string) (aliasedRules bool, faults []string) {
	var doc yaml.Node
	if yaml.Unmarshal([]byte(front), &doc) != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return false, nil
	}
	top := doc.Content[0].Content
	for i := 0; i+1 < len(top); i += 2 {
		switch k := top[i]; {
		case k.Kind == yaml.AliasNode:
			faults = append(faults, "a YAML alias is used as a top-level key")
		case k.Tag == "!!merge" || k.Kind == yaml.ScalarNode && k.Value == "<<":
			faults = append(faults, "a YAML merge key (<<) is used at the top level")
		case k.Kind == yaml.ScalarNode && k.Value == "rules" && top[i+1].Kind == yaml.AliasNode:
			aliasedRules = true
		}
	}
	return aliasedRules, faults
}

func readDecision(front string) (d Decision, err error) {
	if err = yaml.Unmarshal([]byte(front), &d); err != nil {
		return Decision{}, err
	}
	aliased := false
	if aliased, d.indirect = indirection(front); aliased {
		d.Rules = ruleList{notList: yamlKind(&yaml.Node{Kind: yaml.AliasNode})}
	}
	return d, nil
}

// ruleIndex finds rules by reference. A reference with more than one rule behind it names none.
type ruleIndex struct {
	rules   map[string]foundRule
	twice   map[string]bool
	records map[string]bool
	cycles  map[string]*ruleCycle
}

type foundRule struct {
	Rule
	record, file string
}

// ruleCycle is a set of rules that supersede one another, with one way round it.
type ruleCycle struct {
	size  int
	shown string
}

func indexRules(all []Decision) *ruleIndex {
	ix := &ruleIndex{map[string]foundRule{}, map[string]bool{}, map[string]bool{}, map[string]*ruleCycle{}}
	for _, d := range all {
		if !decisionIDRe.MatchString(d.ID) {
			continue
		}
		ix.records[d.ID] = true
		for _, r := range d.Rules.items {
			ref := d.ID + "/" + r.ID
			_, dup := ix.rules[ref]
			switch {
			case !ruleIDRe.MatchString(r.ID) || ix.twice[ref]:
			case dup:
				delete(ix.rules, ref)
				ix.twice[ref] = true
			default:
				ix.rules[ref] = foundRule{r, d.ID, d.file}
			}
		}
	}
	for _, ref := range slices.Sorted(maps.Keys(ix.rules)) {
		if ix.cycles[ref] != nil {
			continue
		}
		members := map[string]bool{}
		for next := range ix.after(ref) {
			if ix.after(next)[ref] {
				members[next] = true
			}
		}
		if len(members) < 2 {
			continue
		}
		c := &ruleCycle{len(members), ix.around(ref, members)}
		for m := range members {
			ix.cycles[m] = c
		}
	}
	return ix
}

// older are the rules a rule supersedes that exist, itself left out.
func (ix *ruleIndex) older(ref string) (out []string) {
	for _, old := range ix.rules[ref].Supersedes {
		if _, ok := ix.rules[old]; ok && old != ref {
			out = append(out, old)
		}
	}
	return out
}

// after is everything a rule supersedes, directly or through others.
func (ix *ruleIndex) after(ref string) map[string]bool {
	seen, queue := map[string]bool{}, ix.older(ref)
	for len(queue) > 0 {
		next := queue[0]
		if queue = queue[1:]; !seen[next] {
			seen[next] = true
			queue = append(queue, ix.older(next)...)
		}
	}
	return seen
}

// around is a shortest way from the first member of a cycle back to it.
func (ix *ruleIndex) around(start string, members map[string]bool) string {
	from, queue := map[string]string{start: ""}, []string{start}
	last := ""
	for last == "" {
		at := queue[0]
		queue = queue[1:]
		for _, next := range ix.older(at) {
			if next == start {
				last = at
				break
			}
			if _, seen := from[next]; !seen && members[next] {
				from[next] = at
				queue = append(queue, next)
			}
		}
	}
	var way []string
	for at := last; at != ""; at = from[at] {
		way = append(way, at)
	}
	slices.Reverse(way)
	if len(way) <= cycleShown {
		return strings.Join(append(way, start), " → ")
	}
	return fmt.Sprintf("%s → … → %s, %d steps", strings.Join(way[:cycleShown], " → "), start, len(way))
}

type ruleFault int

const (
	ruleFound ruleFault = iota
	ruleMalformed
	ruleNoRecord
	ruleNoRule
	ruleAmbiguous
)

func (ix *ruleIndex) resolve(ref string) (foundRule, ruleFault) {
	record, id, _ := strings.Cut(ref, "/")
	r, ok := ix.rules[ref]
	switch {
	case !decisionIDRe.MatchString(record) || !ruleIDRe.MatchString(id):
		return r, ruleMalformed
	case ix.twice[ref]:
		return r, ruleAmbiguous
	case ok:
		return r, ruleFound
	case !ix.records[record]:
		return r, ruleNoRecord
	}
	return r, ruleNoRule
}

// readRuleCheck splits a check into its package directory and test.
func readRuleCheck(check string) (pkg, test string, ok bool) {
	m := ruleCheckRe.FindStringSubmatch(check)
	if m == nil || len(check) > ruleCheckLimit {
		return "", "", false
	}
	return m[1], m[2], true
}

// ruleFaults says what is wrong with the rules of each record.
func ruleFaults(r *report, all []Decision) {
	ix := indexRules(all)
	for _, d := range all {
		for _, f := range d.indirect {
			r.prob("%s: %s; write each frontmatter key out in the record (registers-v1 §7.3)", d.file, f)
		}
		if d.Rules.notList != "" {
			r.prob("%s: rules: must be a list of rules, not a %s (registers-v1 §7.3)", d.file, d.Rules.notList)
			continue
		}
		seen := map[string]bool{}
		for i, rule := range d.Rules.items {
			name := fmt.Sprintf("rule #%d (no id)", i+1)
			if decisionIDRe.MatchString(d.ID) && ruleIDRe.MatchString(rule.ID) {
				name = "rule " + d.ID + "/" + rule.ID
			} else if strings.TrimSpace(rule.ID) != "" {
				name = "rule " + strconv.Quote(rule.ID)
			}
			bad := func(format string, a ...any) {
				r.prob("%s: %s: "+format+" (registers-v1 §7.3)", append([]any{d.file, name}, a...)...)
			}
			for _, f := range rule.shape[:min(len(rule.shape), ruleShapeShown)] {
				bad("%s", f)
			}
			if more := len(rule.shape) - ruleShapeShown; more == 1 {
				bad("and 1 more shape problem, not listed")
			} else if more > 1 {
				bad("and %d more shape problems, not listed", more)
			}
			if !rule.noMapping {
				rule.faults(bad, seen)
				ix.supersession(bad, d.ID, rule)
			}
		}
	}
}

func (r Rule) faults(bad func(string, ...any), seen map[string]bool) {
	switch {
	case strings.TrimSpace(r.ID) == "":
		bad("id is required — a rule is referenced as %s, so it needs an id unique within its record", ruleRefForm)
	case !ruleIDRe.MatchString(r.ID):
		bad("invalid id %q — a rule id is 1-40 chars of [a-z0-9-], starting and ending alphanumeric", r.ID)
	case seen[r.ID]:
		bad("id %q is used by an earlier rule in this record — a rule id MUST be unique within its record", r.ID)
	}
	seen[r.ID] = true
	if says := strings.TrimSpace(r.Statement); says == "" {
		bad("statement is required — a rule with no statement binds nothing")
	} else if strings.ContainsAny(says, "\r\n") {
		bad("statement must be one line")
	}
	switch {
	case r.Check != nil && r.Judged != nil:
		bad("carries both check: and judged: — a rule names exactly one of them")
	case r.Check == nil && r.Judged == nil:
		bad("carries neither check: nor judged: — a rule names exactly one of them; a rule no tool checks yet is `judged: prose`")
	case r.Judged != nil:
		if strings.TrimSpace(*r.Judged) != "prose" {
			bad("judged: %q is not %q, the one value judged: takes", *r.Judged, "prose")
		}
	default:
		check := strings.TrimSpace(*r.Check)
		quoted := strconv.Quote(check)
		if len(check) > ruleCheckLimit {
			quoted = fmt.Sprintf("(%d bytes)", len(check))
		}
		if _, _, ok := readRuleCheck(check); check == "" {
			bad("check: is empty — name a Go test as pkg/path:TestName")
		} else if strings.ContainsAny(check, "\r\n") {
			bad("check: must be one line — a Go test as pkg/path:TestName")
		} else if !ok {
			bad("check: %s is not a Go test of the form pkg/path:TestName, the one form a check may name; a rule no Go test checks is `judged: prose`", quoted)
		}
	}
}

func (ix *ruleIndex) supersession(bad func(string, ...any), record string, r Rule) {
	own := record + "/" + r.ID
	for _, ref := range r.Supersedes {
		_, fault := ix.resolve(ref)
		switch {
		case ref == own && fault != ruleMalformed:
			bad("supersedes %q, itself", ref)
		case fault == ruleMalformed:
			bad("supersedes %q is not a rule reference of the form %s", ref, ruleRefForm)
		case fault == ruleNoRecord:
			bad("supersedes %q names no record in docs/streams/decisions/", ref)
		case fault == ruleNoRule:
			bad("supersedes %q names a record with no rule of that id", ref)
		case fault == ruleAmbiguous:
			bad("supersedes %q does not name one rule: more than one rule answers to it", ref)
		}
	}
	if c := ix.cycles[own]; c != nil && len(r.Supersedes) > 0 {
		bad("is in a supersedes cycle among %d rules (one cycle: %s) — no rule in it can be the later one", c.size, c.shown)
	}
}
