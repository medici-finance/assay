package board

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Workflow patterns: spec/workflow-patterns/*.yaml, each held to its schema and to the rules a schema cannot state.

const (
	patternSchema  = "workflow-pattern-v1"
	replayFixture  = "replay-fixture"
	admittedPush   = "refs/heads/main"
	gateConfigPath = ".github/"
)

var (
	humanArtifacts    = []string{"merge-commit", "release", "deployment"}
	riskVerdicts      = []string{"low", "standard", "elevated", "human"}
	admissionTriggers = []string{"schedule", "push"}
	remedySet         = []string{"gofmt", "stray-file-deletion", "exact-stale-string-replace"}
	containmentSet    = []string{"quarantine", "rollback", "secondary-auth", "stop", "none-needed"}
	culpritFields     = []string{"check", "file", "line", "problem", "class", "origin"}

	roleEffects = map[string][]string{
		"worker":   {"push", "pr-open", "comment"},
		"reviewer": {"review", "comment"},
		"verifier": {"evidence-commit", "comment"},
		"desk":     {"file-issue", "comment", "dispatch"},
	}
)

// Patterns is `statusgen patterns --lint`.
func Patterns(args []string, stdout, stderr io.Writer) int {
	flags := verbFlags("patterns", stderr)
	var roots rootList
	flags.Var(&roots, "root", `repository root to scan (repeatable; default ".")`)
	lint := flags.Bool("lint", false, "validate every spec/workflow-patterns/*.yaml file against the schema and MUST rules")
	if flags.Parse(args) != nil {
		return 2
	}
	if !*lint {
		fmt.Fprintln(stderr, "statusgen patterns: no verb given (want --lint)")
		return 2
	}
	if err := roots.distinct(); err != nil {
		fmt.Fprintln(stderr, "patterns:", err)
		return 2
	}
	contract, err := parseSchema(schemaFile(patternSchema))
	if err != nil {
		fmt.Fprintf(stderr, "patterns: embedded schema is not valid JSON: %v\n", err)
		return 2
	}
	count, scanned := map[string]int{}, 0
	tell := func(state string, lines ...string) {
		count[state]++
		for _, l := range lines {
			fmt.Fprintf(stdout, "%s: %s\n", state, l)
		}
	}
	for _, root := range roots {
		dir := filepath.Join(root, "spec", "workflow-patterns")
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			tell(conformUnread, fmt.Sprintf("%s: no spec/workflow-patterns directory to scan (%v)", root, err))
			continue
		}
		files, err := os.ReadDir(dir)
		if err != nil {
			tell(conformUnread, fmt.Sprintf("%s: %v", dir, err))
			continue
		}
		for _, f := range files {
			if !f.IsDir() && strings.HasSuffix(f.Name(), ".yaml") {
				scanned++
				state, why := lintPattern(filepath.Join(dir, f.Name()), contract)
				tell(state, why...)
			}
		}
	}
	fmt.Fprintf(stdout, "patterns: %d checked-clean, %d checked-failed, %d could-not-check (%d file(s) scanned)\n",
		count[conformClean], count[conformFailed], count[conformUnread], scanned)
	switch {
	case count[conformFailed] > 0:
		return 1
	case count[conformUnread] > 0:
		return 2
	}
	return 0
}

func lintPattern(path string, contract schema) (state string, why []string) {
	raw, err := os.ReadFile(path)
	var data map[string]any
	if err == nil {
		err = yaml.Unmarshal(raw, &data)
	}
	switch marker, _ := data["schema"].(string); {
	case err != nil:
		return conformUnread, []string{fmt.Sprintf("%s: %v", path, err)}
	case data == nil:
		return conformUnread, []string{path + ": empty document"}
	case marker != patternSchema:
		return conformUnread, []string{fmt.Sprintf("%s: `schema:` is %q, not %q — a pattern file in spec/workflow-patterns/ MUST declare its own schema to be validated against one", path, marker, patternSchema)}
	}
	p := patternFaults{path: path}
	for _, f := range contract.faults(data, "") {
		p.add("schema-violation", "%s", f)
	}
	if err := p.read(data); err != nil {
		p.out = append(p.out, fmt.Sprintf("%s: %v", path, err))
	} else {
		p.nodeRules()
		p.signalRules()
		p.containment()
	}
	if len(p.out) == 0 {
		return conformClean, nil
	}
	slices.Sort(p.out)
	return conformFailed, p.out
}

// loose is a mapping read without trusting the types of its values: a wrong one reads as absent.
type loose map[string]any

func (l loose) has(key string) bool { return has(l, key) }

func (l loose) text(key string) string {
	s, _ := l[key].(string)
	return s
}

func (l loose) texts(key string) (out []string) {
	list, _ := l[key].([]any)
	for _, e := range list {
		out = append(out, fmt.Sprint(e))
	}
	return out
}

func (l loose) all(key string) (out []loose) {
	list, _ := l[key].([]any)
	for _, e := range list {
		if m, ok := e.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func (l loose) at(key string) loose {
	m, _ := l[key].(map[string]any)
	return m
}

type patternNode struct {
	loose
	id, label, kind, role string
	outputs               []string
	effects               []loose
}

func (n *patternNode) decides() bool { return n.kind == "decision" && n.role == "human" }

type patternFaults struct {
	loose
	path  string
	nodes []*patternNode
	byID  map[string]*patternNode
	acts  string // the first node with effects
	out   []string
}

func (p *patternFaults) add(rule, format string, a ...any) {
	p.out = append(p.out, fmt.Sprintf("%s [pattern-%s]: ", p.path, rule)+fmt.Sprintf(format, a...))
}

func (p *patternFaults) read(data map[string]any) error {
	p.loose, p.byID = data, map[string]*patternNode{}
	list, _ := data["nodes"].([]any)
	for i, e := range list {
		m, ok := e.(map[string]any)
		if !ok {
			return fmt.Errorf("nodes[%d]: not a mapping", i)
		}
		l := loose(m)
		n := &patternNode{loose: l, id: l.text("id"), kind: l.text("kind"), role: l.text("role"), effects: l.all("effects")}
		outputs, _ := m["outputs"].([]any)
		for _, o := range outputs {
			if s, ok := o.(string); ok {
				n.outputs = append(n.outputs, s)
			}
		}
		if n.label = n.id; n.id == "" {
			n.label = "(unnamed node)"
		} else {
			p.byID[n.id] = n
		}
		if p.acts == "" && len(n.effects) > 0 {
			p.acts = n.label
		}
		p.nodes = append(p.nodes, n)
	}
	return nil
}

func (p *patternFaults) nodeRules() {
	var unmapped []string
	for _, v := range riskVerdicts {
		if !p.at("risk-input").has(v) {
			unmapped = append(unmapped, v)
		}
	}
	if len(unmapped) > 0 {
		p.add("risk-input-missing-verdict", "risk-input is missing verdict(s) %s — every one of %s MUST be mapped",
			strings.Join(unmapped, ", "), strings.Join(riskVerdicts, "/"))
	}
	join := p.text("join")
	if n := p.byID[join]; join == "" {
		p.add("join-not-check", "join is empty — a pattern MUST name its integration-check node")
	} else if n == nil {
		p.add("join-not-check", "join names %q, which is not a node in this pattern", join)
	} else if n.kind != "check" {
		p.add("join-not-check", "join names %q, whose kind is %q, not %q — the integration check MUST be a check-kind node", join, n.kind, "check")
	}
	for _, n := range p.nodes {
		if n.role == "human" && (n.kind != "decision" || len(n.effects) != 0) {
			p.add("human-role-not-decision", "node %q with role human MUST be an effect-free decision", n.label)
		}
		for _, o := range n.outputs {
			if in(o, humanArtifacts...) && !n.decides() {
				p.add("human-floor-output", "node %q outputs %q and MUST be a human decision", n.label, o)
			}
		}
		for _, e := range n.effects {
			kind, target := e.text("kind"), e.text("target")
			if in(target, humanArtifacts...) {
				p.add("human-floor-output", "node %q declares effect %q targeting human-floor artifact %q", n.label, kind, target)
			}
			if n.kind != "effect" && target != "" && !in(target, n.outputs...) {
				p.add("effect-target-not-owned", "node %q (kind %q) declares an effect targeting %q, which is not among its own outputs %v",
					n.label, n.kind, target, n.outputs)
			}
			if kind != "" && !in(kind, roleEffects[n.role]...) {
				p.add("effect-exceeds-role", "node %q has role %q, which is not permitted to perform effect kind %q", n.label, n.role, kind)
			}
		}
		if slices.ContainsFunc(n.all("evidence"), func(e loose) bool { return e.text("kind") == "review" }) {
			p.selfReview(n)
		}
	}
}

func (p *patternFaults) selfReview(n *patternNode) {
	for _, item := range n.all("inputs") {
		artifact := item.text("artifact")
		by := slices.IndexFunc(p.nodes, func(m *patternNode) bool { return m.id != n.id && in(artifact, m.outputs...) })
		if artifact != "" && by >= 0 && p.nodes[by].role == n.role {
			p.add("review-same-role", "review node %q has role %q, the same role as %q, which produced its input %q — a review node MUST NOT share the role of whoever it is reviewing",
				n.label, n.role, p.nodes[by].id, artifact)
		}
	}
}

func countOf(names []string) map[string]int {
	n := map[string]int{}
	for _, name := range names {
		n[name]++
	}
	return n
}

func (p *patternFaults) signalRules() {
	const rule = "signal-input"
	edges, incoming := map[string][]string{}, map[string]bool{}
	for _, e := range p.all("edges") {
		edges[e.text("from")] = append(edges[e.text("from")], e.text("to"))
		incoming[e.text("to")] = true
	}
	var entries []string
	var signals []loose
	for _, n := range p.nodes {
		for _, item := range n.all("inputs") {
			signalled := item.has("signal")
			if item.has("artifact") == signalled {
				p.add(rule, "node %q has an input item naming %s of artifact/signal — it MUST name exactly one", n.label,
					map[bool]string{true: "both", false: "neither"}[signalled])
			}
			if !signalled {
				continue
			}
			sig := item.at("signal")
			entries, signals = append(entries, n.id), append(signals, sig)
			if incoming[n.id] {
				p.add(rule, "node %q carries a signal input but an edge points at it — a signal input MUST sit on an entry node", n.label)
			}
			if strings.TrimSpace(sig.text("source")) == "" {
				p.add(rule, "node %q has a signal input with an empty source", n.label)
			}
			if strings.TrimSpace(sig.text("liveness-check")) == "" {
				p.add(rule, "node %q has a signal input with an empty liveness-check — it MUST state how a dead source is detected", n.label)
			}
		}
	}
	list, _ := p.loose["signal-classes"].([]any)
	var classes []loose
	var ids []string
	for _, e := range list {
		m, _ := e.(map[string]any)
		classes, ids = append(classes, m), append(ids, loose(m).text("id"))
	}
	declared := countOf(ids)
	for _, id := range slices.Sorted(maps.Keys(declared)) {
		if declared[id] > 1 {
			p.add(rule, "signal class %q is declared %d times — each class id MUST be declared once", id, declared[id])
		}
	}
	if len(signals) > 0 && len(classes) == 0 {
		p.add(rule, "the pattern has a signal input but declares no signal-classes")
	}
	if len(classes) > 0 && len(signals) != 1 {
		p.add(rule, "the pattern declares signal-classes and has %d signal input(s) — it MUST have exactly one", len(signals))
	}
	for _, sig := range signals {
		listed := countOf(sig.texts("classes"))
		for _, name := range slices.Sorted(maps.Keys(listed)) {
			if listed[name] > 1 {
				p.add(rule, "the signal input lists class %q %d times — each class MUST be listed once", name, listed[name])
			}
			if declared[name] == 0 {
				p.add(rule, "the signal input lists class %q, which no signal-classes entry declares", name)
			}
		}
		for _, id := range ids {
			if listed[id] == 0 {
				p.add(rule, "signal class %q is declared but the signal input does not list it — every declared class MUST be listed", id)
			}
		}
	}
	if len(signals) > 0 {
		p.replayed()
		reached := map[string]bool{}
		for queue := entries; len(queue) > 0; queue = queue[1:] {
			if id := queue[0]; !reached[id] {
				reached[id] = true
				queue = append(queue, edges[id]...)
			}
		}
		for _, n := range p.nodes {
			if !reached[n.id] {
				p.add(rule, "node %q is not reachable along edges from the signal-input node — a signal pattern MUST have no disconnected node", n.label)
			}
		}
		if n := len(p.containers()); n != 1 {
			p.add("containment-set", "the pattern has a signal input and %d containment node(s) — it MUST have exactly one", n)
		}
	}
	for _, c := range classes {
		p.class(c)
	}
}

// replayed wants a node that proves the signal's failure can be replayed.
func (p *patternFaults) replayed() {
	const rule = "replay-not-mandatory"
	found := false
	for _, n := range p.nodes {
		if !in(replayFixture, n.outputs...) {
			continue
		}
		found = true
		if !slices.ContainsFunc(n.all("evidence"), func(e loose) bool { return e.text("kind") == "command" && e["mandatory"] == true }) {
			p.add(rule, "node %q outputs %s but carries no kind: command evidence with mandatory: true", n.label, replayFixture)
		}
	}
	if !found {
		p.add(rule, "the pattern has a signal input but no node outputs the reserved artifact %s", replayFixture)
	}
}

// class holds one signal class to what may be fixed without a person: how it is let in, what it may do, and who judges the rest.
func (p *patternFaults) class(c loose) {
	const rule = "signal-input"
	id := either(c.text("id"), "(unnamed class)")
	exit, machine, person := c.text("exit"), c.text("mechanical-exit"), c.text("judgement-exit")
	for _, key := range []string{"exit", "mechanical-exit", "judgement-exit"} {
		if to := c.text(key); to != "" && p.byID[to] == nil {
			p.add(rule, "signal class %q names %s %q, which is not a node in this pattern", id, key, to)
		}
	}
	if exit != "" && machine+person != "" || exit == "" && (machine == "" || person == "") {
		p.add(rule, "signal class %q MUST name either exit alone, or both mechanical-exit and judgement-exit", id)
	}
	if (machine != "") != c.has("culprit-record") {
		p.add(rule, "signal class %q: mechanical-exit and culprit-record MUST appear together", id)
	}
	if machine != "" || c.has("culprit-record") {
		var omitted []string
		if person == "" {
			omitted = append(omitted, "judgement-exit")
		}
		for _, key := range []string{"admission", "remedies", "refused-paths"} {
			if !c.has(key) {
				omitted = append(omitted, key)
			}
		}
		if len(omitted) > 0 {
			p.add(rule, "signal class %q carries a mechanical exit or culprit record but omits %s", id, strings.Join(omitted, ", "))
		}
	}
	p.admission(id, c)
	remedies, refused := c.texts("remedies"), c.texts("refused-paths")
	for _, r := range remedies {
		if !in(r, remedySet...) {
			p.add("remedy-set-open", "signal class %q lists remedy %q — remedies MUST be a subset of %s", id, r, strings.Join(remedySet, ", "))
		}
	}
	if machine != "" {
		if len(remedies) == 0 {
			p.add("remedy-set-open", "signal class %q names a mechanical-exit with no remedies — remedies MUST be a non-empty subset of %s", id, strings.Join(remedySet, ", "))
		}
		if n := p.byID[machine]; n != nil && n.kind != "effect" {
			p.add("remedy-set-open", "signal class %q: mechanical-exit %q is kind %q — it MUST be kind effect", id, machine, n.kind)
		}
	}
	if p.acts != "" && !in(gateConfigPath, refused...) {
		p.add("remedy-set-open", "signal class %q refused-paths %v omits the gate-configuration floor %s, and node %q declares effects — every class MUST refuse it once any node is effect-bearing", id, refused, gateConfigPath, p.acts)
	}
	if n := p.byID[person]; n != nil {
		options := n.texts("options")
		if !n.decides() {
			p.add("judgement-no-default", "signal class %q: judgement-exit %q is kind %q role %q — it MUST be a human decision", id, person, n.kind, n.role)
		}
		if len(options) == 0 {
			p.add("judgement-no-default", "signal class %q: judgement-exit %q declares no options", id, person)
		}
		if !n.has("default") || !in(n.text("default"), options...) {
			p.add("judgement-no-default", "signal class %q: judgement-exit %q MUST declare a default that is one of its options", id, person)
		}
	}
	if c.has("culprit-record") {
		p.culprit(id, c.at("culprit-record"))
	}
}

func (p *patternFaults) admission(id string, c loose) {
	const rule = "signal-admission-open"
	a := c.at("admission")
	triggers, refs := a.texts("triggers"), a.texts("push-refs")
	for _, t := range triggers {
		if !in(t, admissionTriggers...) {
			p.add(rule, "signal class %q admits trigger %q — triggers MUST be a subset of %s", id, t, strings.Join(admissionTriggers, ", "))
		}
	}
	if in("push", triggers...) && !slices.Equal(refs, []string{admittedPush}) {
		p.add(rule, "signal class %q admits push with push-refs %v — push-refs MUST be exactly [%s]", id, refs, admittedPush)
	}
	if p.acts != "" && !c.has("admission") {
		p.add(rule, "signal class %q declares no admission, and node %q declares effects — every class MUST declare admission once any node is effect-bearing", id, p.acts)
	}
}

func (p *patternFaults) culprit(id string, r loose) {
	const rule = "culprit-record"
	if fields := r.texts("fields"); !sameSet(fields, culpritFields) {
		p.add(rule, "signal class %q: culprit-record fields %v MUST be exactly %s, each once", id, fields, strings.Join(culpritFields, ", "))
	}
	if class := r.text("default-class"); class != "judgement" {
		p.add(rule, "signal class %q: culprit-record default-class is %q — it MUST be judgement", id, class)
	}
	withheld := r.at("withheld")
	if class := withheld.text("class"); class != "judgement" {
		p.add(rule, "signal class %q: culprit-record withheld.class is %q — it MUST be judgement", id, class)
	}
	if !withheld.has("file") || withheld["file"] != nil {
		p.add(rule, "signal class %q: culprit-record withheld.file MUST be YAML null", id)
	}
}

func (p *patternFaults) containers() []*patternNode {
	return slices.DeleteFunc(slices.Clone(p.nodes), func(n *patternNode) bool { return !n.has("containment") })
}

func (p *patternFaults) containment() {
	const options, contain = "decision-options", "containment-set"
	for _, n := range p.nodes {
		if (n.has("options") || n.has("default") || n.has("containment")) && n.kind != "decision" {
			p.add(options, "node %q is kind %q — options, default and containment MUST appear only on decision nodes", n.label, n.kind)
		}
		choices, chosen := n.texts("options"), n.text("default")
		if n.has("default") && !in(chosen, choices...) {
			p.add(options, "node %q default %q is not one of its options %v", n.label, chosen, choices)
		}
		for i, o := range choices {
			if in(o, choices[:i]...) {
				p.add(options, "node %q lists option %q more than once", n.label, o)
			}
		}
	}
	for _, n := range p.containers() {
		if set := n.texts("containment"); !sameSet(set, containmentSet) {
			p.add(contain, "node %q containment %v MUST be exactly %s, each once", n.label, set, strings.Join(containmentSet, ", "))
		}
		if !n.decides() || len(n.effects) != 0 {
			p.add(contain, "node %q carries containment and MUST be an effect-free human decision (kind %q, role %q, %d effect(s))", n.label, n.kind, n.role, len(n.effects))
		}
		if n.has("default") {
			p.add(contain, "node %q carries containment and a default %q — no containment outcome may be pre-selected", n.label, n.text("default"))
		}
	}
}

func sameSet(got, want []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want)))
}
