package main

// decisionrules.go — register rules as data (registers-v1 §7.2, §7.3).
//
// A decision record MAY carry an OPTIONAL `rules:` list. Each rule has an id
// unique within its record, a one-line statement, an optional `supersedes:` list
// of earlier rules, and exactly one of `check:` (a named Go test or a command
// line) or `judged: prose` (the verifier judges it). A rule is referenced across
// the register as `<DR-id>/<rule-id>`.
//
// This file does three things, and only these:
//
//   - It SHAPE-VALIDATES every rule, as part of decisionRegisterProblems, so
//     `statusgen --lint` reports a malformed rule as a PROBLEM that names the
//     record file and the rule. A record with no `rules:` key is untouched.
//   - It INDEXES the rules of the whole register by their global reference
//     (decisionRules / buildDecisionRuleIndex), keeping a reference that more
//     than one rule answers to as ambiguous rather than picking one.
//   - It RESOLVES a `<DR-id>/<rule-id>` reference three ways — resolved,
//     malformed, or naming no unique rule — so a consumer can never read an
//     unknown or ambiguous reference as a rule in force.
//
// It does NOT decide whether a rule is in force (a record's status and ruling),
// and it does NOT derive when a rule took effect: registers-v1 §7.3 derives that
// from trunk history, and that history read belongs to the consumer that needs
// it. Nothing here reads the network or git.

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// decisionRule is one entry of a decision record's `rules:` list. Check and
// Judged are pointers so the lint can tell a key that is absent from a key that
// is present with an empty value: "exactly one of" is about which keys the
// author wrote.
//
// A rule is decoded by hand (UnmarshalYAML) so that a mistyped value never fails
// the whole record: a wrong YAML shape is kept in shape and reported by the lint
// as a PROBLEM on that rule, and the register stays readable. A key written with
// no value (`check:` or `check: ~`) is present with an empty value.
type decisionRule struct {
	ID         string
	Statement  string
	Supersedes []string
	Check      *string
	Judged     *string
	shape      []string // YAML shape errors, for the lint; empty for a well-formed rule
	shapeMore  int      // shape errors past ruleShapeMax, counted but not kept
	notMapping bool     // the entry is not a mapping, so it has no fields to check
}

// ruleShapeMax caps the shape errors kept per rule. A rule with more reports
// the first ruleShapeMax and a count of the rest, so one rule with many bad
// keys cannot turn into an unbounded number of PROBLEM lines.
const ruleShapeMax = 8

// addShape records one shape error, keeping at most ruleShapeMax.
func (r *decisionRule) addShape(msg string) {
	if len(r.shape) < ruleShapeMax {
		r.shape = append(r.shape, msg)
		return
	}
	r.shapeMore++
}

// decisionRuleList is a record's `rules:` value. notList is set when the key
// holds something other than a list; items is then empty.
type decisionRuleList struct {
	items   []decisionRule
	notList string
}

// UnmarshalYAML never fails: a value that is not a list is kept in notList.
//
// No node in the rules walk follows a YAML alias. An alias is a shape error
// where it stands: the rule text must be written out in the record, and a
// walk that followed aliases would skip yaml.v3's excessive-aliasing guard,
// which runs only in its own decoder, so a small record could expand to an
// unbounded amount of work.
func (l *decisionRuleList) UnmarshalYAML(n *yaml.Node) error {
	switch {
	case yamlIsNull(n):
		return nil
	case n.Kind != yaml.SequenceNode:
		l.notList = yamlKindName(n)
		return nil
	}
	l.items = make([]decisionRule, len(n.Content))
	for i, c := range n.Content {
		if err := l.items[i].UnmarshalYAML(c); err != nil {
			return err
		}
	}
	return nil
}

// UnmarshalYAML never fails: each mistyped value is recorded in r.shape.
func (r *decisionRule) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		r.notMapping = true
		kind := "a " + yamlKindName(n)
		if yamlIsNull(n) {
			kind = "an empty entry"
		}
		r.addShape(fmt.Sprintf("is %s; a rule must be a mapping with id:, statement: and one of check: or judged:", kind))
		return nil
	}
	str := func(key string, v *yaml.Node) (string, bool) {
		switch {
		case yamlIsNull(v):
			return "", true
		case v.Kind == yaml.ScalarNode:
			return v.Value, true
		}
		r.addShape(fmt.Sprintf("%s: must be a string, not a %s", key, yamlKindName(v)))
		return "", false
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		key := k.Value
		// yaml.v3 checks repeated keys and expands merge keys only in its own
		// mapping decoder, which this walk replaces. Each fails closed here: a
		// repeat keeps its first value, a merge key adds nothing, and both are
		// reported, so the lint never reads a key a reader of the record did not.
		switch {
		case k.Kind != yaml.ScalarNode:
			r.addShape(fmt.Sprintf("has a %s as a key; rule keys are plain strings", yamlKindName(k)))
			continue
		case k.Tag == "!!merge" || key == "<<":
			r.addShape("uses a YAML merge key (<<); write each rule key out in the rule itself")
			continue
		case !ruleKeys[key]:
			r.addShape(fmt.Sprintf("has unknown key %q; a rule's keys are %s", key, ruleKeyList))
			continue
		case seen[key]:
			r.addShape(fmt.Sprintf("%s: appears more than once; a rule key may appear once", key))
			continue
		}
		seen[key] = true
		switch key {
		case "id":
			r.ID, _ = str(key, v)
		case "statement":
			r.Statement, _ = str(key, v)
		case "check":
			if s, ok := str(key, v); ok {
				r.Check = &s
			}
		case "judged":
			if s, ok := str(key, v); ok {
				r.Judged = &s
			}
		case "supersedes":
			r.Supersedes = nil
			switch {
			case yamlIsNull(v):
			case v.Kind != yaml.SequenceNode:
				r.addShape(fmt.Sprintf("supersedes: must be a list of %s references, not a %s", ruleRefGrammar, yamlKindName(v)))
			default:
				for _, c := range v.Content {
					if s, ok := str("supersedes: item", c); ok {
						r.Supersedes = append(r.Supersedes, s)
					}
				}
			}
		}
	}
	return nil
}

// ruleKeys are the keys a rule mapping may carry; ruleKeyList names them for
// a PROBLEM message.
var ruleKeys = map[string]bool{"id": true, "statement": true, "supersedes": true, "check": true, "judged": true}

const ruleKeyList = "id:, statement:, supersedes:, check: and judged:"

// rulesAliased reports whether a record's frontmatter writes its rules: value
// as a YAML alias. yaml.v3 resolves an alias in a struct field, under its own
// aliasing guard, before decisionRuleList.UnmarshalYAML sees the value, so this
// case is found on the frontmatter's node tree instead, which keeps aliases as
// nodes.
func rulesAliased(fm string) bool {
	var doc yaml.Node
	if yaml.Unmarshal([]byte(fm), &doc) != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return false
	}
	m := doc.Content[0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		if k := m.Content[i]; k.Kind == yaml.ScalarNode && k.Value == "rules" && m.Content[i+1].Kind == yaml.AliasNode {
			return true
		}
	}
	return false
}

// yamlIsNull reports an empty or `~` value.
func yamlIsNull(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}

// yamlKindName names a node's shape for a PROBLEM message.
func yamlKindName(n *yaml.Node) string {
	switch n.Kind {
	case yaml.SequenceNode:
		return "list"
	case yaml.MappingNode:
		return "mapping"
	case yaml.ScalarNode:
		return "string"
	case yaml.AliasNode:
		return "YAML alias"
	}
	return "non-scalar value"
}

// ruleJudgedProse is the one value `judged:` accepts.
const ruleJudgedProse = "prose"

var (
	// ruleIDRe is a rule id: 1-40 chars of [a-z0-9-], starting and ending
	// alphanumeric. Unique within its record, not across the register.
	ruleIDRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,38}[a-z0-9])?$`)
	// ruleRefRe is a global rule reference, `<DR-id>/<rule-id>`, with the record
	// id in the decisionIDRe grammar. Group 1 = record id, group 2 = rule id.
	ruleRefRe = regexp.MustCompile(`^(DR-[a-z0-9][a-z0-9-]{8,18}[a-z0-9])/([a-z0-9](?:[a-z0-9-]{0,38}[a-z0-9])?)$`)
)

// ruleRefGrammar is the reference shape quoted in PROBLEM messages.
const ruleRefGrammar = "<DR-id>/<rule-id>"

// parseRuleRef splits a `<DR-id>/<rule-id>` reference. ok is false for any
// other shape, surrounding whitespace included.
func parseRuleRef(ref string) (record, rule string, ok bool) {
	m := ruleRefRe.FindStringSubmatch(ref)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// registeredRule is a rule as the register holds it: the rule plus the record
// it belongs to.
type registeredRule struct {
	Record string // the record's DR- id
	File   string // the record's file basename
	Rule   decisionRule
}

// Ref is the rule's global reference.
func (r registeredRule) Ref() string { return r.Record + "/" + r.Rule.ID }

// decisionRuleIndex is every rule of the register keyed by its global
// reference. A reference that more than one rule answers to (two records
// sharing an id, or one record repeating a rule id) is kept in ambiguous and
// absent from rules: neither is a register the lint passes, and a consumer must
// not pick one of them.
type decisionRuleIndex struct {
	rules     map[string]registeredRule
	ambiguous map[string]bool
	records   map[string]bool // every valid record id, rules or not
}

// buildDecisionRuleIndex indexes the rules of parsed records. Records whose id
// is not a valid DR- id, and rules whose id is not a valid rule id, cannot be
// named by a reference and are left out; the lint reports both.
func buildDecisionRuleIndex(entries []decisionEntry) decisionRuleIndex {
	ix := decisionRuleIndex{
		rules:     map[string]registeredRule{},
		ambiguous: map[string]bool{},
		records:   map[string]bool{},
	}
	for _, e := range entries {
		id := e.ID
		if !decisionIDRe.MatchString(id) {
			continue
		}
		ix.records[id] = true
		for _, r := range e.Rules.items {
			if !ruleIDRe.MatchString(r.ID) {
				continue
			}
			ref := id + "/" + r.ID
			if ix.ambiguous[ref] {
				continue
			}
			if _, dup := ix.rules[ref]; dup {
				delete(ix.rules, ref)
				ix.ambiguous[ref] = true
				continue
			}
			ix.rules[ref] = registeredRule{Record: id, File: e.File, Rule: r}
		}
	}
	return ix
}

// decisionRules is the accessor for the register's rules at root. It reads the
// register with parseDecisionsDir's three-state contract: an absent register is
// an empty index and a nil error; an unreadable one is a non-nil error, never an
// empty index.
func decisionRules(root string) (decisionRuleIndex, error) {
	entries, err := parseDecisionsDir(root)
	if err != nil {
		return decisionRuleIndex{}, err
	}
	return buildDecisionRuleIndex(entries), nil
}

// all returns every indexed rule, sorted by reference.
func (ix decisionRuleIndex) all() []registeredRule {
	out := make([]registeredRule, 0, len(ix.rules))
	for _, r := range ix.rules {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Ref() < out[j].Ref() })
	return out
}

// ruleRefState is the outcome of resolving a rule reference. Only
// ruleRefResolved names a rule.
type ruleRefState int

const (
	ruleRefResolved      ruleRefState = iota
	ruleRefMalformed                  // not `<DR-id>/<rule-id>`
	ruleRefUnknownRecord              // no record in the register has that id
	ruleRefUnknownRule                // the record exists but has no rule with that id
	ruleRefAmbiguous                  // more than one rule answers to the reference
)

func (s ruleRefState) String() string {
	switch s {
	case ruleRefResolved:
		return "resolved"
	case ruleRefMalformed:
		return "malformed"
	case ruleRefUnknownRecord:
		return "unknown-record"
	case ruleRefUnknownRule:
		return "unknown-rule"
	case ruleRefAmbiguous:
		return "ambiguous"
	}
	return "unknown-state"
}

// resolve looks a `<DR-id>/<rule-id>` reference up. The rule is returned only
// when the state is ruleRefResolved.
func (ix decisionRuleIndex) resolve(ref string) (registeredRule, ruleRefState) {
	record, rule, ok := parseRuleRef(ref)
	if !ok {
		return registeredRule{}, ruleRefMalformed
	}
	key := record + "/" + rule
	if ix.ambiguous[key] {
		return registeredRule{}, ruleRefAmbiguous
	}
	if r, found := ix.rules[key]; found {
		return r, ruleRefResolved
	}
	if !ix.records[record] {
		return registeredRule{}, ruleRefUnknownRecord
	}
	return registeredRule{}, ruleRefUnknownRule
}

// decisionRuleProblems shape-validates the `rules:` list of every record and
// resolves every `supersedes:` reference against the whole register. label
// renders a record's file for the message, as decisionRegisterProblems does.
func decisionRuleProblems(entries []decisionEntry, label func(decisionEntry) string) []string {
	ix := buildDecisionRuleIndex(entries)
	var problems []string
	for _, e := range entries {
		if e.Rules.notList != "" {
			problems = append(problems, fmt.Sprintf("%s: rules: must be a list of rules, not a %s (registers-v1 §7.3)", label(e), e.Rules.notList))
			continue
		}
		if len(e.Rules.items) == 0 {
			continue
		}
		p := label(e)
		record := e.ID
		seen := map[string]bool{}
		for i, r := range e.Rules.items {
			add := func(format string, a ...any) {
				problems = append(problems, fmt.Sprintf("%s: %s: %s", p, ruleLabel(record, r.ID, i), fmt.Sprintf(format, a...)))
			}
			for _, msg := range r.shape {
				add("%s (registers-v1 §7.3)", msg)
			}
			if r.shapeMore > 0 {
				add("and %d more shape problems, not listed (registers-v1 §7.3)", r.shapeMore)
			}
			if r.notMapping {
				continue
			}
			rid := r.ID
			switch {
			case strings.TrimSpace(rid) == "":
				add("id is required — a rule is referenced as %s, so it needs an id unique within its record (registers-v1 §7.3)", ruleRefGrammar)
			case !ruleIDRe.MatchString(rid):
				add("invalid id %q — a rule id is 1-40 chars of [a-z0-9-], starting and ending alphanumeric (registers-v1 §7.3)", r.ID)
			case seen[rid]:
				add("id %q is used by an earlier rule in this record — a rule id MUST be unique within its record (registers-v1 §7.3)", rid)
			default:
				seen[rid] = true
			}
			stmt := strings.TrimSpace(r.Statement)
			switch {
			case stmt == "":
				add("statement is required — a rule with no statement binds nothing (registers-v1 §7.3)")
			case strings.ContainsAny(stmt, "\r\n"):
				add("statement must be one line (registers-v1 §7.3)")
			}
			switch {
			case r.Check != nil && r.Judged != nil:
				add("carries both check: and judged: — a rule names exactly one of them (registers-v1 §7.3)")
			case r.Check == nil && r.Judged == nil:
				add("carries neither check: nor judged: — a rule names exactly one of them; a rule no tool checks yet is `judged: prose` (registers-v1 §7.3)")
			case r.Check != nil && strings.TrimSpace(*r.Check) == "":
				add("check: is empty — name a Go test as pkg/path:TestName or a command line (registers-v1 §7.3)")
			case r.Check != nil && strings.ContainsAny(strings.TrimSpace(*r.Check), "\r\n"):
				add("check: must be one line — a Go test as pkg/path:TestName or one command line (registers-v1 §7.3)")
			case r.Judged != nil && strings.TrimSpace(*r.Judged) != ruleJudgedProse:
				add("judged: %q is not %q, the one value judged: takes (registers-v1 §7.3)", *r.Judged, ruleJudgedProse)
			}
			for _, ref := range r.Supersedes {
				if decisionIDRe.MatchString(record) && ruleIDRe.MatchString(rid) && ref == record+"/"+rid {
					add("supersedes %q, itself (registers-v1 §7.3)", ref)
					continue
				}
				switch _, st := ix.resolve(ref); st {
				case ruleRefResolved:
				case ruleRefMalformed:
					add("supersedes %q is not a rule reference of the form %s (registers-v1 §7.3)", ref, ruleRefGrammar)
				case ruleRefUnknownRecord:
					add("supersedes %q names no record in docs/streams/%s/ (registers-v1 §7.3)", ref, decisionsDirName)
				case ruleRefUnknownRule:
					add("supersedes %q names a record with no rule of that id (registers-v1 §7.3)", ref)
				default:
					add("supersedes %q does not name one rule: more than one rule answers to it (registers-v1 §7.3)", ref)
				}
			}
			if ref := record + "/" + rid; len(r.Supersedes) > 0 && ruleIDRe.MatchString(rid) && ix.rules[ref].Rule.ID == rid {
				if cyc := ix.supersedesCycle(ref); cyc != nil {
					add("is in a supersedes cycle (%s) — no rule in it can be the later one (registers-v1 §7.3)", strings.Join(cyc, " → "))
				}
			}
		}
	}
	return problems
}

// ruleLabel names a rule in a PROBLEM: by its global reference when the record
// and rule ids both match their grammars, else by the id quoted, else by its
// 1-based position in the list. Record data is written raw only when it matches
// a grammar that admits no control character; anything else goes through %q, so
// a record cannot start a new output line or a terminal escape in lint output.
func ruleLabel(record, id string, i int) string {
	switch {
	case decisionIDRe.MatchString(record) && ruleIDRe.MatchString(id):
		return fmt.Sprintf("rule %s/%s", record, id)
	case strings.TrimSpace(id) != "":
		return fmt.Sprintf("rule %q", id)
	}
	return fmt.Sprintf("rule #%d (no id)", i+1)
}

// supersedesCycle returns a supersedes cycle through the indexed rule start, as
// the references from start back to start, or nil when there is none. Only
// references that resolve are followed; a rule naming itself is flagged on its
// own and skipped here.
func (ix decisionRuleIndex) supersedesCycle(start string) []string {
	seen := map[string]bool{start: true}
	path := []string{start}
	var walk func(ref string) bool
	walk = func(ref string) bool {
		for _, next := range ix.rules[ref].Rule.Supersedes {
			if next == ref {
				continue
			}
			if next == start {
				path = append(path, next)
				return true
			}
			if _, ok := ix.rules[next]; !ok || seen[next] {
				continue
			}
			seen[next] = true
			path = append(path, next)
			if walk(next) {
				return true
			}
			path = path[:len(path)-1]
		}
		return false
	}
	if walk(start) {
		return path
	}
	return nil
}
