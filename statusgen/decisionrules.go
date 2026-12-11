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
)

// decisionRule is one entry of a decision record's `rules:` list. Check and
// Judged are pointers so the lint can tell a key that is absent from a key that
// is present with an empty value: "exactly one of" is about which keys the
// author wrote.
type decisionRule struct {
	ID         string   `yaml:"id"`
	Statement  string   `yaml:"statement"`
	Supersedes []string `yaml:"supersedes"`
	Check      *string  `yaml:"check"`
	Judged     *string  `yaml:"judged"`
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
		id := strings.TrimSpace(e.ID)
		if !decisionIDRe.MatchString(id) {
			continue
		}
		ix.records[id] = true
		for _, r := range e.Rules {
			rid := strings.TrimSpace(r.ID)
			if !ruleIDRe.MatchString(rid) {
				continue
			}
			ref := id + "/" + rid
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
		if len(e.Rules) == 0 {
			continue
		}
		p := label(e)
		record := strings.TrimSpace(e.ID)
		seen := map[string]bool{}
		for i, r := range e.Rules {
			add := func(format string, a ...any) {
				problems = append(problems, fmt.Sprintf("%s: %s: %s", p, ruleLabel(record, r.ID, i), fmt.Sprintf(format, a...)))
			}
			rid := strings.TrimSpace(r.ID)
			switch {
			case rid == "":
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
			case r.Judged != nil && strings.TrimSpace(*r.Judged) != ruleJudgedProse:
				add("judged: %q is not %q, the one value judged: takes (registers-v1 §7.3)", *r.Judged, ruleJudgedProse)
			}
			for _, ref := range r.Supersedes {
				if record != "" && rid != "" && strings.TrimSpace(ref) == record+"/"+rid {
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
		}
	}
	return problems
}

// ruleLabel names a rule in a PROBLEM: by its global reference when the record
// and rule ids are both present, else by its 1-based position in the list.
func ruleLabel(record, id string, i int) string {
	id = strings.TrimSpace(id)
	switch {
	case record != "" && id != "":
		return fmt.Sprintf("rule %s/%s", record, id)
	case id != "":
		return fmt.Sprintf("rule %q", id)
	}
	return fmt.Sprintf("rule #%d (no id)", i+1)
}
