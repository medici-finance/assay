package rules

import (
	"cmp"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/tree"
)

type kind uint8

const (
	str kind = iota
	whole
	flag
	yesNo
	strs
	ints
	obj
	objs
	free
)

// field is one row of a record schema.
type field struct {
	key  string
	kind kind
	must bool              // always required
	when func(m meta) bool // required when this holds
	fill bool              // may not be empty when it is there
	enum []string
	is   func(string) bool // shape of the value, or of each item of a list
	want string            // what a good value looks like
	sub  []field           // keys of a mapping; any other key is refused
	from string            // first schema version that gives the key a meaning
	most int               // letters of a wrong value that the message repeats, 0 for all of it
}

// checkFields holds one record against its schema.
func checkFields(m meta, fields []field, out say) {
	for _, f := range fields {
		if f.from > m.str("schema") {
			continue
		}
		v, present := m[f.key]
		if f.must || f.when != nil && f.when(m) {
			if s, scalar := text(v); !present || v == nil && f.kind != strs && f.kind != ints || scalar && strings.TrimSpace(s) == "" {
				out(f.key, "%s is missing: want %s.", f.key, f.wants())
				continue
			}
		}
		if present && v != nil {
			f.check(f.key, v, out)
		} else if present && f.fill {
			out(f.key, "%s is empty: want %s.", f.key, f.wants())
		}
	}
}

func (f field) wants() string {
	switch {
	case f.want != "":
		return f.want
	case f.enum != nil:
		return "one of " + quoteList(f.enum)
	}
	return [...]string{"text", "a whole number", "true or false", "yes or no", "a list of text", "a list of numbers", "a mapping", "a list of mappings", "a value"}[f.kind]
}

func (f field) check(at string, v any, out say) {
	bad := func(got any) { out(at, "%s is %v: want %s.", at, got, f.wants()) }
	item := func(it any) {
		s, ok := text(it)
		if !ok || f.enum != nil && !in(s, f.enum) || f.is != nil && !f.is(strings.TrimSpace(s)) {
			if r := []rune(s); f.most > 0 && len(r) > f.most {
				s = string(r[:f.most]) + "…"
			}
			bad(strconv.Quote(s))
		}
	}
	switch f.kind {
	case str:
		if s, ok := text(v); ok && strings.TrimSpace(s) == "" && !f.must && !f.fill {
			return
		}
		item(v)
	case whole:
		switch v.(type) {
		case int, int64, uint64:
			item(v)
		default:
			bad(v)
		}
	case flag:
		if _, ok := v.(bool); !ok {
			bad(v)
		}
	case yesNo:
		if _, ok := v.(bool); !ok && v != "yes" && v != "no" {
			bad(v)
		}
	case strs, ints:
		l, ok := list(v)
		if !ok {
			bad(v)
			return
		}
		if len(l) == 0 && f.fill {
			out(at, "%s is empty: want %s.", at, f.wants())
		}
		for _, it := range l {
			_, isInt := it.(int)
			_, isStr := it.(string)
			if f.kind == ints && !isInt || f.kind == strs && !isStr {
				bad(it)
				continue
			}
			item(it)
		}
	case obj:
		f.mapping(at, v, out)
	case objs:
		l, ok := list(v)
		if !ok {
			bad(v)
		}
		for i, it := range l {
			f.mapping(at+"["+strconv.Itoa(i+1)+"]", it, out)
		}
	}
}

func (f field) mapping(at string, v any, out say) {
	m, ok := v.(map[string]any)
	if !ok {
		out(at, "%s is not a mapping: want %s.", at, f.wants())
		return
	}
	within := func(key, format string, a ...any) { out(at+"."+key, at+": "+format, a...) }
	checkFields(m, f.sub, within)
	for k := range m {
		if !slices.ContainsFunc(f.sub, func(s field) bool { return s.key == k }) {
			within(k, "%s is not a known key here: remove it or correct its spelling.", k)
		}
	}
}

// ---- briefs

var edgeTypes = oneOf("build-dep", "ordering-gate", "behavioural-gate", "human-gate", "external-env", "external-repo")

var riskKeys = oneOf("regulatory", "customer", "irreversible", "sensitive-data")

func riskFields() []field {
	var out []field
	for _, k := range riskKeys {
		out = append(out, field{key: k, kind: yesNo, must: true})
	}
	return out
}

func anyRisk(m meta) bool {
	r, _ := m["risk"].(map[string]any)
	return slices.ContainsFunc(riskKeys, meta(r).yes)
}

func gated(m meta) bool { return with(m, "gate", "human") || anyRisk(m) }

func v4(m meta) bool         { return m.str("schema") == "brief-v4" }
func later(m meta) bool      { s := m.str("schema"); return s >= "brief-v2" }
func canEnd(m meta) bool     { s := m.str("schema"); return s >= "brief-v3" }
func revision(s string) bool { n, err := strconv.Atoi(s); return err == nil && n >= 1 }

func outcomeRef(s string) bool { return s == "none" || requirementRef(s) }

func revisionName(s string) bool { return word(strings.NewReplacer(".", "-", "_", "-").Replace(s)) }

var briefFields = []field{
	{key: "schema", must: true},
	{key: "brief", must: true, is: isLine},
	{key: "title", must: true},
	{key: "wave", kind: whole, must: true},
	{key: "depends", kind: strs, must: true},
	{key: "unblocks", kind: strs, must: true},
	{key: "effort", must: true, enum: oneOf("S", "M", "L")},
	{key: "gate", must: true, enum: oneOf("model", "human")},
	{key: "gate-why", when: gated, want: "one line on what makes this brief risky"},
	{key: "risk", kind: obj, must: true, sub: riskFields(), want: "yes or no for each of " + quoteList(riskKeys)},
	{key: "issues", kind: ints, must: true},
	{key: "authored", must: true, want: "YYYY-MM-DD and who wrote it"},
	{key: "sources", kind: strs, must: true, fill: true, want: "at least one source"},
	{key: "id", when: v4, is: uuid4, want: "a version 4 UUID"},
	{key: "version", kind: whole, when: v4, is: revision, want: "a whole number, 1 or more"},
	{key: "reader-requirements", kind: free, when: v4},
	{key: "requires-milestones", kind: strs, is: milestoneRef, want: "[<cell>:<repo>:]<stream>:m-<NN>@<version>"},
	{key: "value", enum: oneOf("low", "med", "high")},
	{key: "domain", enum: oneOf("clear", "complicated", "complex", "chaotic")},
	{key: "exec-tier", enum: oneOf("any", "strong")},
	{key: "exec-tier-why"},
	{key: "why"},
	{key: "blocked-by", enum: oneOf("env")},
	{key: "measures", fill: true, enum: oneOf("verification-debt")},
	{key: "homed-in", is: ownerRepo, want: "<owner>/<repo>"},
	{key: "deliverable_repo"},
	{key: "tracked-in", kind: strs},
	{key: "delivery", kind: objs, sub: []field{{key: "in"}, {key: "covers", enum: oneOf("full", "partial")}, {key: "note"}}},
	{key: "split-from", is: localBriefRef, want: "<stream>/<NN>"},
	{key: "parallel-streams", kind: objs, sub: []field{{key: "name", must: true}, {key: "files", kind: strs, must: true, fill: true}}},
	{key: "inputs", kind: strs},
	{key: "files", kind: strs},
	{key: "satisfies", kind: strs, is: requirementRef, want: "REQ-<slug>, or <alias>:REQ-<slug> for another repository"},
	{key: "outcome", is: outcomeRef, want: "REQ-<slug>, <alias>:REQ-<slug> or none"},
	{key: "outcome-revision", is: revisionName, want: "lower-case letters, digits, '.', '_' and '-'"},
	{key: "design", is: slug("DR"), want: "DR-<slug>"},
	{key: "budget", is: amount, want: `an amount with its unit, such as "400k tokens" or "25 USD"`},
	{key: "decision-issue", kind: whole},
	{key: "ruling"},
	{key: "independence-override"},
	{key: "holds", kind: objs, sub: []field{{key: "id", is: isLine, want: "a short name"}, {key: "state", enum: oneOf(tree.HoldOpen, tree.HoldUnchecked)},
		{key: "on-card", kind: flag}, {key: "typed", kind: flag}, {key: "why", must: true, want: "what must be ruled on first"},
		{key: "ask", is: isLine, want: "one plain question"}, {key: "ruling", is: threadURL, want: "the link to the comment that asked for the hold"}}},
	{key: "gates", kind: objs, sub: []field{{key: "on", must: true}, {key: "type", must: true, enum: edgeTypes}, {key: "reason", must: true}}},
	{key: "supersedes", kind: strs},
	{key: "handoffs", kind: objs, sub: []field{{key: "consumer", must: true}, {key: "needs", must: true, is: isLine, want: "one line"}, {key: "contract", must: true, want: "the id of a check of this brief"}}},
	{key: "verify", kind: objs, sub: []field{{key: "id"}, {key: "target"}}},
	{key: "withdrawn-date", from: "brief-v3", is: isDate, want: "YYYY-MM-DD"},
	{key: "withdrawn-reason", from: "brief-v3"},
	{key: "superseded-by", from: "brief-v3", kind: strs},
}

func cleanPath(s string) bool {
	return s != "" && s[0] != '/' && path.Clean(s) == s && !strings.HasPrefix(s, "..")
}

// pair is a rule between two fields of one brief.
type pair struct {
	key string
	bad func(b *tree.Brief, m meta) bool
	msg string
}

var briefPairs = []pair{
	{"gate", func(_ *tree.Brief, m meta) bool { return anyRisk(m) && !with(m, "gate", "human") },
		"a risk answer is yes, so gate must be human."},
	{"outcome-revision", func(_ *tree.Brief, m meta) bool {
		return m.has("outcome-revision") && in(m.str("outcome"), oneOf("", "none"))
	}, "outcome-revision names no outcome: set outcome, or remove it."},
	{"requires-milestones", func(_ *tree.Brief, m meta) bool { return m.has("requires-milestones") && !v4(m) },
		"requires-milestones needs schema brief-v4: an older reader would drop it silently."},
	{"reader-requirements", func(_ *tree.Brief, m meta) bool {
		if !v4(m) || !m.has("reader-requirements") {
			return false
		}
		b, err := json.Marshal(m["reader-requirements"])
		if err != nil {
			return true
		}
		need, err := readercaps.DecodeRequirements(b)
		return err != nil || !slices.ContainsFunc(need.Required, func(o readercaps.Operation) bool {
			return o.Operation == "syntax" && slices.Contains(o.Schemas, "brief-v4")
		})
	}, "reader-requirements must ask for the syntax of brief-v4 under schema " + readercaps.RequirementsSchema + ", or an older reader takes this brief for one that it knows."},
	{"handoffs", func(_ *tree.Brief, m meta) bool { return m.has("handoffs") && !later(m) },
		"handoffs needs schema brief-v2 or later."},
	{"withdrawn-date", func(b *tree.Brief, m meta) bool { return withdrawn(b) && !m.has("withdrawn-date") },
		"a withdrawn brief needs withdrawn-date."},
	{"withdrawn-reason", func(b *tree.Brief, m meta) bool { return withdrawn(b) && m.str("withdrawn-reason") == "" },
		"a withdrawn brief needs withdrawn-reason: say why, and where any surviving work went."},
	{"withdrawn-reason", func(b *tree.Brief, m meta) bool {
		return b.State.Status != fact.Withdrawn && canEnd(m) &&
			(m.has("withdrawn-date") || m.has("withdrawn-reason") || m.has("superseded-by"))
	}, "it carries withdrawal fields but its state is not withdrawn: record the withdrawal, or remove them."},
	{"schema", func(b *tree.Brief, m meta) bool { return withdrawn(b) && !canEnd(m) },
		"a withdrawn brief needs schema brief-v3 or later."},
}

// withdrawn by the old hand-kept store carried its reason in the brief; a native one has it in the event.
func withdrawn(b *tree.Brief) bool {
	return b.State.Status == fact.Withdrawn && (b.Stream == nil || !b.Stream.Native)
}

// otherSchema is a file that says it is something other than a brief.
func otherSchema(m meta) bool { return !strings.HasPrefix(strings.ToLower(m.str("schema")), "brief-v") }

// Schemas are the brief schemas this build reads, and the first release that read each. An empty
// one has not been released yet.
var Schemas = []struct{ Name, Since string }{{"brief-v1", "v0.9.0"}, {"brief-v2", "v1.0.0"}, {"brief-v3", "v1.0.50"}, {"brief-v4", ""}}

// newer refuses a schema that this build does not know, and says which build may.
func newer(t *tree.Tree, schema string, out say) {
	var reads []string
	for _, s := range Schemas {
		if s.Name == schema {
			return
		}
		reads = append(reads, s.Name+" (since "+cmp.Or(s.Since, "no release yet")+")")
	}
	pin := "pins no statusgen"
	for _, p := range t.Reg.Pins {
		if p.Artifact == "statusgen" {
			pin = "pins statusgen " + p.Tag
		}
	}
	out("schema", "schema is %q, and this statusgen reads %s. Section 3.5 of spec/brief-v1.md lists the first release for each schema; .assay-versions %s.", schema, strings.Join(reads, ", "), pin)
}

func briefSchema(t *tree.Tree, b *tree.Brief, out say) {
	m := meta(b.Meta)
	if otherSchema(m) {
		return
	}
	newer(t, m.str("schema"), out)
	checkFields(m, briefFields, out)
	for _, p := range briefPairs {
		if p.bad(b, m) {
			out(p.key, "%s", p.msg)
		}
	}
	holds(b, m, out)
	for _, k := range oneOf("consumers", "feathers") {
		if v, ok := m[k]; ok && v != nil {
			if _, isText := v.(string); isText && k == "consumers" {
				continue
			}
			if _, isList := list(v); !isList {
				out(k, "%s is not a list.", k)
			}
		}
	}
	feathers, _ := list(m["feathers"])
	for _, f := range feathers {
		switch e := f.(type) {
		case string:
		case map[string]any:
			field{sub: []field{{key: "ref", must: true}, {key: "type", enum: edgeTypes}, {key: "reason"}}}.mapping("feathers", e, out)
		default:
			out("feathers", "a feathers entry is a reference or a mapping with ref, type and reason.")
		}
	}
	for _, g := range splitProblems(b) {
		out("parallel-streams", "%s", g)
	}
}

// holds names the hold in each problem, so that a new one does not pass for the old one beside it.
func holds(b *tree.Brief, m meta, out say) {
	seen := map[string]bool{}
	for _, h := range b.Holds {
		id, name := strings.ToLower(h.ID), cmp.Or(h.ID, h.Why)
		if h.OnCard && b.Gate != "human" {
			out("holds", "hold %q is on-card, which needs gate: human, so that there is a card.", name)
		}
		if id != "" && seen[id] {
			out("holds", "another hold has the id %q, in capitals or not.", h.ID)
		}
		seen[id] = true
		if h.Typed && (!h.OnCard || !h.Answerable()) {
			out("holds", "hold %q is typed, so it is answered on the card by its id: it needs on-card, and an id of letters, digits and '-'.", name)
		}
	}
	l, _ := m["holds"].([]any)
	for _, x := range l {
		if h, _ := x.(map[string]any); h["on-card"] == true && h["id"] == nil {
			out("holds", "hold %q is on-card and needs an id, or the card cannot list it.", meta(h).str("why"))
		}
	}
}

// splitProblems: shards of one brief run at the same time, so they need names and disjoint files.
func splitProblems(b *tree.Brief) (bad []string) {
	shards, _ := list(b.Meta["parallel-streams"])
	names, owner := map[string]bool{}, map[string]string{}
	for _, s := range shards {
		m, _ := s.(map[string]any)
		n := meta(m).str("name")
		if names[n] {
			bad = append(bad, "two parallel streams are named "+n+".")
		}
		names[n] = true
		for _, f := range texts(m["files"]) {
			if o, taken := owner[f]; taken && o != n {
				bad = append(bad, "parallel streams "+o+" and "+n+" both own "+f+".")
			}
			owner[f] = n
		}
	}
	return bad
}

// ---- briefs as files

func briefIdentity(t *tree.Tree, b *tree.Brief, out say) {
	m := meta(b.Meta)
	if otherSchema(m) || b.Path == "" {
		return
	}
	stem, _ := strings.CutSuffix(path.Base(b.Path), ".md")
	num, _, _ := strings.Cut(strings.TrimPrefix(stem, "brief-"), "-")
	if !strings.HasPrefix(stem, "brief-") || !fact.BriefNum(num) {
		out("file", "the file name must be brief-<NN>[-slug].md.")
		return
	}
	want := path.Base(path.Dir(b.Path)) + "/" + num
	name := m.str("brief")
	if m.str("schema") == "brief-v1" {
		if name != want {
			out("brief", "brief is %q but the file name says %q.", name, want)
		}
		return
	}
	r, ok := tree.ParseRef(name)
	switch {
	case ok && v4(m) != strings.Contains(name, ":b-"):
		out("brief", "brief is %q: schema brief-v4 writes the number as b-<NN>, and no other schema does.", name)
	case !ok || r.Cell == "" || r.ID == "" || strings.Contains(name, "/") || r.Rev != 0:
		out("brief", "brief is %q: want <cell>:<repo>:<stream>:<NN>.", name)
	case string(r.ID) != want:
		out("brief", "brief is %q but the file name says %q.", name, want)
	case len(t.Reg.Aliases) == 0:
		out("brief", "docs/streams/graph-repos.yaml is missing: a %s brief needs the list of repositories.", m.str("schema"))
	case r.Cell != t.Reg.Cell:
		out("brief", "brief is in cell %q but this repository is in cell %q.", r.Cell, t.Reg.Cell)
	default:
		if _, known := t.Reg.Aliases[r.Repo]; !known {
			out("brief", "repository alias %q is not in docs/streams/graph-repos.yaml.", r.Repo)
		}
	}
}

// ---- issue placeholders

var placeholderFields = []field{
	{key: "schema", enum: oneOf("placeholder-v1")},
	{key: "brief", must: true},
	{key: "issue", kind: whole, must: true},
	{key: "repo", must: true},
	{key: "wave", kind: whole},
	{key: "status", enum: oneOf("todo", "in-progress", "implemented", "verified", "done", "blocked")},
	{key: "labels", kind: strs},
	{key: "value", enum: oneOf("low", "med", "high")},
	{key: "effort", enum: oneOf("S", "M", "L")},
	{key: "gate", enum: oneOf("model", "human")},
	{key: "blocked", enum: oneOf("awaiting-issue-response")},
	{key: "blockedAt", when: func(m meta) bool { return m.str("blocked") != "" }, is: isTime, want: "an RFC 3339 time"},
	{key: "close-candidate", enum: oneOf("FIXED-NOT-CLOSED", "WONTFIX", "DUPLICATE", "STALE")},
}

func placeholderSchema(_ *tree.Tree, b *tree.Brief, out say) {
	m := meta(b.Meta)
	if m == nil {
		return
	}
	checkFields(m, placeholderFields, out)
	stem := strings.TrimSuffix(path.Base(b.Path), ".md")
	if i := strings.LastIndex(stem, "issue-"); i < 0 || m.str("issue") != stem[i+len("issue-"):] {
		out("issue", "issue is %s but the file is %s.md.", m.str("issue"), stem)
	}
	if want := b.ID.Stream() + "/" + stem; m.str("brief") != want {
		out("brief", "brief is %q but the file name says %q.", m.str("brief"), want)
	}
}

// ---- streams

const maxConcurrent = 4

var streamFields = []field{
	{key: "stream", must: true},
	{key: "status", must: true, enum: oneOf("active", "paused", "parked"), want: "active, paused or parked; a finished stream moves to docs/archive"},
	{key: "priority", when: func(m meta) bool { return with(m, "status", "active") }, enum: oneOf("P0", "P1", "P2")},
	{key: "track", enum: oneOf("product", "platform", "ecosystem")},
	{key: "repo", is: ownerRepo, want: "<owner>/<name>"},
	{key: "max-concurrent", kind: whole, is: func(s string) bool { n, _ := strconv.Atoi(s); return n >= 1 && n <= maxConcurrent }, want: "1 to 4"},
	{key: "mission", kind: obj, sub: []field{{key: "version", kind: whole, must: true, enum: oneOf("1"), want: "the number 1, without quotes"}, {key: "outcome", must: true}, {key: "commitments", kind: strs}, {key: "exclusions", kind: strs},
		{key: "success", kind: objs, sub: []field{{key: "criterion", must: true}, {key: "evidence", kind: free}}}}},
}

func streamSchema(_ *tree.Tree, s *tree.Stream, out say) {
	m := meta(s.Meta)
	if m == nil {
		return
	}
	checkFields(m, streamFields, out)
	if d := path.Base(strings.TrimSuffix(streamFile(s), "/README.md")); m.str("stream") != d {
		out("stream", "stream is %q but its directory is %q.", m.str("stream"), d)
	}
	if v, ok := m["tiering"]; ok && v != nil && m.str("tiering") == "" {
		out("tiering", "tiering is empty: give it a value or remove it.")
	}
}

// ---- checks

// serviceNeeds is the variable a known service hands its address over in.
var serviceNeeds = map[string]string{"disposable-postgres": "ASSAY_TEST_POSTGRES_DSN"}

// classEnv is where a check of each class may run. "" is a check that names no environment.
var classEnv = map[string][]string{
	"ci":      {"", "tree"},
	"host":    {"", "tree", "host", "service"},
	"service": {"host", "service"},
	"cluster": {"", "cluster"},
	"model":   {"", "tree", "host", "service", "cluster"},
	"human":   {"", "tree", "host", "service", "cluster"},
}

var (
	checkTags = oneOf("mutation", "flow", "dereference", "neighbour", "risk-bearing")
	shells    = oneOf("shell:cmd", "shell:pwsh")
)

func checkSchema(t *tree.Tree, b *tree.Brief, out say) {
	for _, c := range b.Checks {
		if places, known := classEnv[c.Class]; !known {
			out(c.ID, "check %s has class %q: want ci, host, service, cluster, model or human.", c.ID, c.Class)
		} else if e, ok := fact.ParseEnv(c.Env); !ok {
			out(c.ID, "check %s has environment %q: want tree, host, host:<name>, service:<name> or cluster:<name>.", c.ID, c.Env)
		} else if !in(e.Kind, places) {
			out(c.ID, "check %s is class %s but its environment is %q.", c.ID, c.Class, c.Env)
		} else {
			envInputs(c, e, out)
		}
		for _, r := range c.Repos {
			if _, _, ok := fact.ParseRepo(r); !ok {
				out(c.ID, "check %s reads %q beside this repository: want the name of a repository or owner/name, and @<full commit> after it if need be.", c.ID, r)
			} else if t.InPlaceOf(r) {
				out(c.ID, "check %s names with its owner a repository that would stand where this one does: leave the entry out, a check sees its own repository anyway.", c.ID)
			} else if slug := fact.RepoSlug(r); slug != "" && t.Hides(slug) { // the message does not repeat what may be private
				out(c.ID, "check %s names the owner of a repository that is not known to be public, and this one may be public: leave it out, or state who may see both in %s of the roster.", c.ID, tree.ReposKey)
			}
		}
		if c.In != "" && !slices.ContainsFunc(c.Repos, func(r string) bool { name, _, _ := fact.ParseRepo(r); return name == c.In }) {
			out(c.ID, "check %s starts in %q, which is not one of its repos.", c.ID, c.In)
		}
		if c.Waits != "" && (!isLine(c.Waits) || strings.TrimSpace(c.Waits) == "") {
			out(c.ID, "check %s says under waits something that is not one line: say what a builder has to do before it can run.", c.ID)
		}
		for _, n := range c.Needs {
			if _, ok := needs.Name(n); !ok {
				out(c.ID, "check %s needs %q: want one of %s.", c.ID, n, quoteList(needs.Things()))
			}
		}
		for _, g := range c.Tags {
			if !in(g, checkTags) && !in(g, shells) {
				out(c.ID, "check %s has tag %q: want one of %s.", c.ID, g, quoteList(checkTags))
			}
		}
	}
	for _, g := range groupBy(b.Checks, func(c fact.Check) string { return c.ID }) {
		for range g.items[1:] {
			out(g.key, "another check has the id %s: a result is filed under the id, so each needs its own.", g.key)
		}
	}
}

// serviceAddress: the address of a known service reaches a check only in a variable its environment names.
func serviceAddress(_ *tree.Tree, b *tree.Brief, out say) {
	for _, c := range b.Checks {
		e, _ := fact.ParseEnv(c.Env)
		if need := serviceNeeds[e.Name]; e.Kind == "service" && need != "" && !in(need, e.Inputs) {
			out(c.ID, "check %s uses %s without its address: write service:%s:%s.", c.ID, e.Name, e.Name, need)
		}
	}
}

// envInputs: a service hands over its own variables; the runner sets the delivery itself; and a host
// may open a folder, which only the operator's call says where to find.
func envInputs(c fact.Check, e fact.Env, out say) {
	seen := map[string]bool{}
	for _, entry := range e.Inputs {
		name, _, typed := strings.Cut(entry, "=")
		why := needs.Refused(name)
		_, kind, folder := needs.Folder(entry)
		switch {
		case why != "":
		case folder && (c.Class != "host" || e.Kind != "host" || kind != "dir" && kind != "map"):
			why = "want host:<name>:" + name + "=dir, or =map, on a check of class host"
		case seen[name]:
			why = "it is there twice"
		case folder:
		case typed || e.Kind != "service" && !needs.Delivery(name):
			why = "want service:<name>:<NAME>"
		}
		if why != "" {
			out(c.ID, "check %s asks for %q: %s.", c.ID, entry, why)
		}
		seen[name] = true
	}
}

// ---- advice: optional fields somebody will miss later

// outcomeFrom: briefs written before the field existed are not asked for it.
var outcomeFrom = time.Date(2026, 9, 24, 0, 0, 0, 0, time.UTC)

func briefAdvice(_ *tree.Tree, b *tree.Brief, out say) {
	m := meta(b.Meta)
	if otherSchema(m) {
		return
	}
	if m.str("why") == "" {
		out("why", "why is missing: say in one to three lines what makes this worth doing.")
	}
	if !m.has("outcome") && !b.Authored.Before(outcomeFrom) {
		out("outcome", "outcome is missing: name the requirement this should move, or none.")
	}
	if parts, _ := list(m["parallel-streams"]); b.Effort == "S" && len(parts) > 0 {
		out("parallel-streams", "a brief of effort S is split into parallel streams: the split costs more than it saves.")
	}
}

var ruleRowRe = regexp.MustCompile("(?i)^[`*_ ]*holds rule[`*_ ]+[^` ]+/[^` ]+[`*_ ]*$")

// ended names what the brief schemas had once and nobody reads now, so that nobody relies on it.
func ended(_ *tree.Tree, b *tree.Brief, out say) {
	if meta(b.Meta).has("withdrawal-context") {
		out("withdrawal-context", "withdrawal-context is not read any more: withdrawn-reason and superseded-by say where the work went.")
	}
	for _, c := range b.Checks {
		if asked := c.Class == "model" || c.Class == "human"; open(b) && !asked && !c.Typed() && ruleRowRe.MatchString(c.Text) {
			out(c.ID, "check %s: nothing carries out a `holds rule` row any more, so it never passes: give the Go test of the rule as its command, or ask a model.", c.ID)
		}
	}
}

// ---- identity across files

func uniqueIDs(t *tree.Tree, report emit) {
	var all []*tree.Brief
	var first *tree.Stream
	for _, s := range slices.Concat(t.Streams, t.Archived) {
		all = append(all, s.Briefs...)
		switch {
		case s.Repo == "":
		case first == nil:
			first = s
		case s.Repo != first.Repo:
			onPath(streamFile(s), about(files(streamFile(s), streamFile(first)), report))("repo", "repo is %s but other streams here say %s.", s.Repo, first.Repo)
		}
	}
	for _, g := range groupBy(all, func(b *tree.Brief) string { return numKey(b.ID) }) {
		for _, b := range g.items[1:] {
			onBrief(b, about(briefs(g.items...), report))("number", "%s is also %s: renumber the one that is not on main yet.", g.key, g.items[0].Path)
		}
	}
	for _, g := range groupBy(all, func(b *tree.Brief) string { return b.UUID }) {
		for _, b := range g.items[1:] {
			onBrief(b, about(briefs(g.items...), report))("id", "id %s already belongs to %s: a brief id is minted once.", g.key, g.items[0].Path)
		}
	}
}

// numKey makes 7, 07 and 007 the same number.
func numKey(id fact.ID) string { return id.Stream() + "/" + strings.TrimLeft(id.Num(), "0") }

// unreadable: without these files the board itself would be wrong.
func unreadable(t *tree.Tree, report emit) {
	for _, g := range t.Gaps {
		if g.Blocks {
			onPath(g.Path, about(g.About(), report))(g.Why, "it could not be read: %s.", g.Why)
		}
	}
}

// notChecked says what this run could not see. What a brief's old records leave unclear is one line
// per kind for the whole board: package gate asks again when such a brief is to be closed.
func notChecked(t *tree.Tree, report emit) {
	briefs := map[string]bool{}
	for _, b := range t.ByID {
		briefs[b.Path] = true
	}
	n, first := map[string]int{}, map[string]string{}
	for _, g := range t.Gaps {
		class, detail, ok := strings.Cut(g.Why, ": ")
		switch {
		case g.Blocks:
		case !ok || !briefs[g.Path]:
			report(tree.Finding{Path: g.Path, Key: g.Why, Msg: "it was not checked: " + g.Why + ".", Unknown: true})
		default:
			if n[class]++; n[class] == 1 {
				first[class] = g.Path + " (" + detail + ")"
			}
		}
	}
	for class, count := range n {
		report(tree.Finding{Path: "docs/streams", Key: class, Unknown: true,
			Msg: plural(count, "old record") + " could not be read in full (" + class + "), the first in " + first[class] + "."})
	}
}

func pins(t *tree.Tree, report emit) {
	first := ""
	for _, p := range t.Reg.Pins {
		switch {
		case p.Exempt || p.Artifact == "assay": // the umbrella line names a set, not an artifact
		case first == "":
			first = p.Tag
		case p.Tag != first:
			onPath(".assay-versions", report)(p.Artifact, "%s is pinned at %s but others are at %s: pin one release, or mark the line exempt.", p.Artifact, p.Tag, first)
		}
	}
}

// private: the -private suffix is a promise that the stream is never published.
func private(t *tree.Tree, s *tree.Stream, out say) {
	if !strings.HasSuffix(s.Name, "-private") || t.Reg.Publication == nil {
		return
	}
	dir, best := path.Dir(streamFile(s))+"/", tree.Publication{}
	for _, p := range t.Reg.Publication {
		if (p.Path == dir || strings.HasSuffix(p.Path, "/") && strings.HasPrefix(dir, p.Path)) && len(p.Path) > len(best.Path) {
			best = p
		}
	}
	if best.Disposition != "do-not-copy" {
		out("publication", "the publication manifest says %q for this stream: a -private stream must be do-not-copy.", best.Disposition)
	}
}

func notEmpty(t *tree.Tree, report emit) {
	if len(t.Streams) == 0 && opt(t, optEmpty) == "" {
		onPath("docs/streams", about(tree.Subject{}, report))("streams", "no stream was found here: check the root, or pass allow-empty-root.")
	}
}

// optedOut names the directories of examples kept word for word: what is left out has to be seen.
func optedOut(t *tree.Tree, report emit) {
	for p := range t.Paths {
		dir, name := path.Split(p)
		if name != tree.ExamplesFile || strings.Count(dir, "/") < 3 || !strings.HasPrefix(dir, "docs/streams/") {
			continue
		}
		n := 0
		for f, kind := range t.Paths {
			if kind != tree.Dir && strings.HasSuffix(f, ".md") && strings.HasPrefix(f, dir) {
				n++
			}
		}
		onPath(strings.TrimSuffix(dir, "/"), report)(name, "%s are left out of the checks of documents, because this directory has a %s.", plural(n, "document"), name)
	}
}

var schemaRules = []tree.Rule{
	{ID: "unreadable", Sev: tree.Problem, Doc: "The board is not built from files that could not be read.", Check: unreadable},
	{ID: "not-checked", Sev: tree.Notice, Doc: "Says what this run could not look at.", Check: notChecked},
	{ID: "empty-root", Sev: tree.Problem, Doc: "A lint of the wrong directory does not pass.", Check: notEmpty},
	{ID: "examples-left-out", Sev: tree.Notice, Doc: "Directories of examples that opted out of the checks of documents are named.", Check: optedOut},
	{ID: "brief-schema", Sev: tree.Problem, Doc: "Every field of a brief is present, typed and in range.", Check: eachBrief(typed, briefSchema)},
	{ID: "brief-identity", Sev: tree.Problem, Doc: "A brief's id, file name and stream agree.", Check: eachBrief(typed, briefIdentity)},
	{ID: "brief-advice", Sev: tree.Notice, Doc: "Optional fields that are missed later.", Check: eachBrief(open, briefAdvice)},
	{ID: "ended-form", Sev: tree.Notice, Doc: "What nobody reads any more is named.", Check: eachBrief(typed, ended)},
	{ID: "placeholder-schema", Sev: tree.Problem, Doc: "An issue placeholder matches its file and issue.", Check: eachBrief(isPlaceholder, placeholderSchema)},
	{ID: "stream-schema", Sev: tree.Problem, Doc: "Stream frontmatter is complete and in range.", Check: eachStream(streamSchema)},
	{ID: "check-schema", Sev: tree.Problem, Doc: "The runner can tell where a check runs and what decides it.", Check: eachBrief(typed, checkSchema)},
	{ID: "check-address", Sev: tree.Notice, Doc: "A check that uses a known service says where it gets its address.", Check: eachBrief(open, serviceAddress)},
	{ID: "check-address-new", Sev: tree.Problem, Doc: "The same, for every check a change adds.", Check: added(eachBrief(open, serviceAddress)), Change: true},
	{ID: "unique-id", Sev: tree.Problem, Doc: "One id names one brief, and one root is one repository.", Check: uniqueIDs},
	{ID: "pins", Sev: tree.Problem, Doc: "The pinned tools come from one release.", Check: pins},
	{ID: "private-stream", Sev: tree.Problem, Doc: "A private stream is never published.", Check: eachStream(private)},
}
