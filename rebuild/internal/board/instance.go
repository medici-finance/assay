package board

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// `statusgen instance validate`: one workflow-instance-v1 document held to its schema, to its own rules, to the pattern
// and the acceptance it is bound to, and to an earlier document.

const instanceSchema = "workflow-instance-v1"

// instanceReads are the capabilities a document may require of this reader.
var instanceReads = []string{"packet-view@1", "assignment@1", "execution-state@1"}

// The field order below is the order a digest is taken in, and the type names appear in decoding errors.

type workflowInstance struct {
	Schema         string                 `json:"schema"`
	Digest         string                 `json:"digest,omitempty"`
	Requires       []string               `json:"requires,omitempty"`
	Extensions     map[string]any         `json:"extensions,omitempty"`
	Instance       instanceIdentity       `json:"instance"`
	Work           instanceWork           `json:"work"`
	Pattern        instancePatternRef     `json:"pattern"`
	Acceptance     instanceAcceptance     `json:"acceptance"`
	Policy         instancePolicy         `json:"policy"`
	Budget         instanceBudget         `json:"budget"`
	Assignment     instanceAssignment     `json:"assignment"`
	ExecutionState instanceExecutionState `json:"execution-state"`
	Inputs         []instanceInput        `json:"inputs"`
	Dependencies   []instanceDependency   `json:"dependencies"`
	Nodes          []instanceNode         `json:"nodes"`
	Decisions      []instanceDecision     `json:"decisions,omitempty"`
}

type instanceIdentity struct {
	ID         string              `json:"id"`
	Supersedes *instanceSupersedes `json:"supersedes,omitempty"`
}

type instanceSupersedes struct {
	ID             string `json:"id"`
	ContractDigest string `json:"contract-digest"`
}

type instanceWork struct {
	ID     string `json:"id"`
	Cell   string `json:"cell"`
	Intent string `json:"intent"`
}

type instancePatternRef struct {
	Name    string `json:"name"`
	Version int    `json:"version"`
	Digest  string `json:"digest"`
}

type instanceAcceptance struct {
	Version    int      `json:"version"`
	Ref        string   `json:"ref"`
	Rows       []string `json:"rows"`
	Exclusions []string `json:"exclusions,omitempty"`
}

type instancePolicy struct {
	Revision       string `json:"revision"`
	ControlProfile string `json:"control-profile"`
}

type instanceBudget struct {
	Ref string `json:"ref"`
}

type instanceAssignment struct {
	Backend       string `json:"backend"`
	Generation    int    `json:"generation"`
	RunnerProfile string `json:"runner-profile"`
}

type instanceExecutionState struct {
	ProjectionVersion int    `json:"projection-version"`
	Generation        int    `json:"generation"`
	State             string `json:"state"`
}

type instanceInput struct {
	Name   string        `json:"name"`
	Ref    string        `json:"ref"`
	Digest string        `json:"digest"`
	Origin string        `json:"origin"`
	Trust  instanceTrust `json:"trust"`
}

type instanceTrust struct {
	Disposition   string `json:"disposition"`
	Source        string `json:"source"`
	ReportedLabel string `json:"reported-label,omitempty"`
}

type instanceDependency struct {
	Ref         string   `json:"ref"`
	Kind        string   `json:"kind"`
	Fingerprint string   `json:"fingerprint"`
	Supports    []string `json:"supports"`
}

type instanceNode struct {
	ID       string            `json:"id"`
	Node     string            `json:"node"`
	Role     string            `json:"role"`
	Actor    *instanceActor    `json:"actor,omitempty"`
	Effects  []instanceEffect  `json:"effects"`
	Evidence []instanceClaim   `json:"evidence"`
	Attempts []instanceAttempt `json:"attempts,omitempty"`
}

type instanceActor struct {
	Binding      string   `json:"binding"`
	Cell         string   `json:"cell"`
	Capabilities []string `json:"capabilities"`
}

type instanceEffect struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
}

type instanceClaim struct {
	Claim     string `json:"claim"`
	Mandatory bool   `json:"mandatory"`
}

type instanceAttempt struct {
	ID             string                `json:"id"`
	Ordinal        int                   `json:"ordinal"`
	Observed       []instanceObservation `json:"observed,omitempty"`
	Artifacts      []instanceArtifact    `json:"artifacts,omitempty"`
	Evidence       []instanceEvidence    `json:"evidence,omitempty"`
	Omissions      []instanceOmission    `json:"omissions,omitempty"`
	Completed      []string              `json:"completed,omitempty"`
	NextSafeAction string                `json:"next-safe-action,omitempty"`
}

type instanceObservation struct {
	Ref         string `json:"ref"`
	Fingerprint string `json:"fingerprint"`
}

type instanceArtifact struct {
	Ref           string `json:"ref"`
	Digest        string `json:"digest"`
	Bytes         int    `json:"bytes"`
	IncludedBytes *int   `json:"included-bytes,omitempty"`
	Index         string `json:"index,omitempty"`
}

type instanceEvidence struct {
	Claim    string `json:"claim"`
	Artifact string `json:"artifact"`
}

type instanceOmission struct {
	Ref    string `json:"ref"`
	Reason string `json:"reason"`
}

type instanceDecision struct {
	ID      string      `json:"id"`
	Node    string      `json:"node"`
	Outcome string      `json:"outcome"`
	Act     instanceAct `json:"act"`
}

type instanceAct struct {
	Kind string `json:"kind"`
	Ref  string `json:"ref"`
}

type instanceFinding struct {
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

type instanceFindings []instanceFinding

func (f *instanceFindings) add(rule, format string, a ...any) {
	*f = append(*f, instanceFinding{"instance-" + rule, fmt.Sprintf(format, a...)})
}

var yamlLineRe = regexp.MustCompile(`^(?:yaml: )?line (\d+):`)

// unparsed names the lines of a YAML error and withholds the rest of it.
func unparsed(err error) string {
	texts := []string{err.Error()}
	if typed := (*yaml.TypeError)(nil); errors.As(err, &typed) {
		texts = typed.Errors
	}
	var lines []string
	for _, t := range texts {
		if m := yamlLineRe.FindStringSubmatch(t); m != nil && len(lines) < 3 {
			addOnce(&lines, m[1])
		}
	}
	near := ""
	if len(lines) > 0 {
		near = " (near line " + strings.Join(lines, ", ") + ")"
	}
	return "the document is not parseable as YAML or JSON" + near + "; the parser's detail is withheld because it can quote a value"
}

// readInstance decodes a document. Refusals are what keeps this reader from judging it at all.
func readInstance(raw []byte, contract schema) (inst workflowInstance, findings, refusals instanceFindings) {
	var data map[string]any
	defer func() {
		secrets := secretsIn(data)
		for _, list := range []instanceFindings{findings, refusals} {
			for i := range list {
				list[i].Message = withoutSecrets(list[i].Message, secrets)
			}
		}
	}()
	err := yaml.Unmarshal(raw, &data)
	switch {
	case err != nil:
		data = nil
		refusals.add("unreadable", "%s", unparsed(err))
	case data == nil:
		refusals.add("unreadable", "empty document")
	case loose(data).text("schema") != instanceSchema:
		refusals.add("unreadable", "`schema:` is %q, not %q — an instance must declare its own schema", loose(data).text("schema"), instanceSchema)
	}
	if len(refusals) > 0 {
		return inst, nil, refusals
	}
	needs, _ := data["requires"].([]any)
	for _, need := range needs {
		if s, _ := need.(string); !in(s, instanceReads...) {
			refusals.add("unsupported-capability", "the document requires capability %q, which this reader does not implement — refusing rather than ignoring a mandatory field", s)
		}
	}
	if n, _ := loose(data).at("execution-state")["projection-version"].(int); n > 1 {
		refusals.add("unsupported-projection", "execution-state projection-version %d is not one this reader understands", n)
	}
	if len(refusals) > 0 {
		return inst, nil, refusals
	}
	for _, fault := range contract.faults(data, "") {
		findings.add("schema-violation", "%s", fault)
	}
	findings.secrets(data, "")
	text, err := json.Marshal(data)
	if err == nil {
		dec := json.NewDecoder(bytes.NewReader(text))
		dec.DisallowUnknownFields()
		err = dec.Decode(&inst)
	}
	if err != nil && len(findings) == 0 {
		findings.add("schema-violation", "does not decode: %v", err)
	}
	if err == nil && len(findings) > 0 { // the rules are not run on such a document, and this one matters
		for _, n := range inst.Nodes {
			if n.Role == "human" {
				findings.humanNode(n)
			}
		}
	}
	return inst, findings, nil
}

var (
	secretRes = func() (out []*regexp.Regexp) {
		for _, p := range []string{`\bgh[pousr]_[A-Za-z0-9]{20,}`, `\bgithub_pat_[A-Za-z0-9_]{20,}`, `\bglpat-[A-Za-z0-9_-]{20,}`,
			`\bAKIA[0-9A-Z]{16}\b`, `\bsk-[A-Za-z0-9_-]{20,}`, `\bxox[abpr]-[A-Za-z0-9-]{10,}`, `-{5}BEGIN [A-Z ]*PRIVATE KEY`,
			`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{8,}`, `(?i)^\s*authorization\s*:`, `(?i)://[^/\s:@]+:[^/\s@]+@`} {
			out = append(out, regexp.MustCompile(p))
		}
		return out
	}()
	authorizationRe = regexp.MustCompile(`(?i)\bauthorization\s*:\s*[^"'\x60\n]*`)
	secretKeyRe     = regexp.MustCompile(`(?i)(^|[-_])(token|password|passwd|secret|api-?key|private-?key|authorization|credentials?)($|[-_])`)
)

const redacted = "[redacted]"

func secretShaped(s string) bool {
	return slices.ContainsFunc(secretRes, func(re *regexp.Regexp) bool { return re.MatchString(s) })
}

func (f *instanceFindings) secrets(v any, path string) {
	const rule = "credential-material"
	switch t := v.(type) {
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(t)) {
			at := path + "/" + k
			if secretShaped(k) {
				at = path + "/" + redacted
				f.add(rule, "%s: a field name has the shape of credential material — replace it with an authorized reference", at)
			} else if secretKeyRe.MatchString(k) {
				f.add(rule, "%s: a field named like credential material — carry an authorized reference to it, never the value", at)
			}
			f.secrets(t[k], at)
		}
	case []any:
		for i, e := range t {
			f.secrets(e, path+"/"+strconv.Itoa(i))
		}
	case string:
		if secretShaped(t) {
			f.add(rule, "%s: value has the shape of credential material — replace it with an authorized reference", path)
		}
	}
}

// secretsIn lists every string of a document that looks like a credential, the longest first.
func secretsIn(v any) (out []string) {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			out = append(append(out, secretsIn(k)...), secretsIn(e)...)
		}
	case []any:
		for _, e := range t {
			out = append(out, secretsIn(e)...)
		}
	case string:
		if secretShaped(t) {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	return out
}

func withoutSecrets(msg string, secrets []string) string {
	for _, s := range secrets {
		quoted := strconv.Quote(s)
		msg = strings.ReplaceAll(msg, quoted[1:len(quoted)-1], redacted)
		msg = strings.ReplaceAll(msg, s, redacted)
	}
	for _, re := range secretRes {
		msg = re.ReplaceAllString(msg, redacted)
	}
	return authorizationRe.ReplaceAllString(msg, redacted)
}

// seal is the digest of the whole document but for the seal it carries.
func (inst workflowInstance) seal() string {
	inst.Digest = ""
	return digestOf(asJSON(inst))
}

// contract is the digest of what may never change under one id: all but the assignment, the state and the record.
func (inst workflowInstance) contract() string {
	inst.Assignment, inst.ExecutionState, inst.Decisions = instanceAssignment{}, instanceExecutionState{}, nil
	inst.Nodes = slices.Clone(inst.Nodes)
	for i := range inst.Nodes {
		inst.Nodes[i].Attempts = nil
	}
	return inst.seal()
}

func digestOf(raw []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(raw)) }

func asJSON(v any) []byte {
	out, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("statusgen: instance does not marshal: %v", err))
	}
	return out
}

func (f *instanceFindings) humanNode(n instanceNode) {
	if n.Actor != nil || len(n.Effects) != 0 || len(n.Attempts) != 0 {
		f.add("human-node-actor", "node %s: human decisions MUST carry no actor, capabilities, effects or attempts", n.ID)
	}
}

// rules are what a document must hold to on its own.
func (f *instanceFindings) rules(inst workflowInstance) {
	id := inst.Instance.ID
	if s := inst.Instance.Supersedes; s != nil && s.ID == id {
		f.add("supersession-broken", "instance %s names itself in supersedes", id)
	}
	if at, want := inst.ExecutionState.Generation, inst.Assignment.Generation; at != want {
		f.add("stale-generation", "execution-state is projected at generation %d but the assignment is at generation %d", at, want)
	}
	for _, i := range inst.Inputs {
		if i.Trust.Source == "reporter" && i.Trust.Disposition != "unresolved" {
			f.add("trust-not-authoritative", "input %q: a reporter-sourced trust label is recorded as disposition %q — only the trust gate decides a disposition; keep the label in reported-label and the disposition unresolved",
				i.Name, i.Trust.Disposition)
		}
	}
	seen := map[string]bool{}
	for _, d := range inst.Dependencies {
		for _, s := range d.Supports {
			if !in(s, inst.Acceptance.Rows...) {
				f.add("identity-mismatch", "dependency %s supports acceptance row %q, which is not in the acceptance scope", d.Ref, s)
			}
		}
		if seen[d.Ref] {
			f.add("identity-mismatch", "dependency %s appears more than once in the manifest — one entry per ref", d.Ref)
		}
		seen[d.Ref] = true
	}
	ids, nodes := map[string]bool{}, map[string]bool{}
	for _, n := range inst.Nodes {
		if want := id + "." + n.Node; n.ID != want {
			f.add("identity-mismatch", "node instance %q must be %q (instance id . pattern node id)", n.ID, want)
		}
		if nodes[n.Node] {
			f.add("node-mismatch", "pattern node %q is instantiated more than once", n.Node)
		}
		ids[n.ID], nodes[n.Node] = true, true
		if n.Role == "human" {
			f.humanNode(n)
		} else if n.Actor == nil {
			f.add("schema-violation", "node %s: non-human role %q requires an actor", n.ID, n.Role)
		} else {
			f.actorRules(inst.Work.Cell, n)
		}
	}
	for _, d := range inst.Decisions {
		if !ids[d.Node] {
			f.add("decision-node-unknown", "decision %s names node %q, which is not a node instance of %s", d.ID, d.Node, id)
		}
	}
}

func (f *instanceFindings) actorRules(cell string, n instanceNode) {
	if n.Actor.Cell != cell {
		f.add("cross-cell", "node %s: actor %s acts in Cell %q, the instance is in Cell %q — a cross-Cell substitution", n.ID, n.Actor.Binding, n.Actor.Cell, cell)
	}
	for _, c := range n.Actor.Capabilities {
		if !in(c, roleEffects[n.Role]...) {
			f.add("capability-minted", "node %s: actor capability %q is not held by role %q — an instance cannot grant a capability", n.ID, c, n.Role)
		}
	}
	for _, e := range n.Effects {
		if !in(e.Kind, n.Actor.Capabilities...) {
			f.add("effect-exceeds-actor", "node %s: effect %s→%s is not among the actor's resolved capabilities %v", n.ID, e.Kind, e.Target, n.Actor.Capabilities)
		}
	}
	for i, a := range n.Attempts {
		if want := n.ID + ".a" + strconv.Itoa(a.Ordinal); a.ID != want {
			f.add("identity-mismatch", "attempt %q must be %q (node instance id . a<ordinal>)", a.ID, want)
		}
		if a.Ordinal != i+1 {
			f.add("identity-mismatch", "node %s: attempt %q has ordinal %d at position %d — attempts are append-only and numbered from 1", n.ID, a.ID, a.Ordinal, i+1)
		}
		for _, art := range a.Artifacts {
			if art.IncludedBytes != nil && *art.IncludedBytes < art.Bytes && art.Index == "" {
				f.add("silent-truncation", "attempt %s: artifact %s is excerpted (%d of %d bytes) with no coverage index — record the omission, never truncate silently",
					a.ID, art.Ref, *art.IncludedBytes, art.Bytes)
			}
		}
	}
}

// boundPattern holds the instance to the pattern of its name under root; what cannot be read goes to unread.
func (f *instanceFindings) boundPattern(inst workflowInstance, root string, unread *instanceFindings) {
	dir, name := filepath.Join(root, "spec", "workflow-patterns"), inst.Pattern.Name
	entries, err := os.ReadDir(dir)
	if err != nil {
		unread.add("pattern-unbound", "cannot read %s: %v", dir, err)
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		var data map[string]any
		raw, err := os.ReadFile(path)
		if err != nil || yaml.Unmarshal(raw, &data) != nil || data == nil || loose(data).text("pattern") != name {
			continue
		}
		contract, err := parseSchema(schemaFile(patternSchema))
		if err != nil {
			unread.add("pattern-invalid", "embedded pattern schema: %v", err)
			return
		}
		switch state, why := lintPattern(path, contract); state {
		case conformFailed:
			f.add("pattern-invalid", "pattern %s does not pass the pattern lint: %s", name, strings.Join(why, "; "))
			return
		case conformUnread:
			unread.add("pattern-invalid", "pattern %s could not be linted: %s", name, strings.Join(why, "; "))
			return
		}
		pattern := patternFaults{}
		if err := pattern.read(data); err != nil {
			f.add("pattern-invalid", "pattern %s: %v", name, err)
			return
		}
		held := instancePatternRef{Name: name, Digest: digestOf(raw)}
		if held.Version, _ = data["version"].(int); held != inst.Pattern {
			f.add("pattern-drift", "instance pins pattern %s v%d at %s; the root holds v%d at %s — rebind with a superseding instance",
				name, inst.Pattern.Version, inst.Pattern.Digest, held.Version, held.Digest)
		}
		f.patternNodes(inst, pattern)
		return
	}
	f.add("pattern-unbound", "pattern %q is not present under %s — a declared instance with a missing binding is refused, never run as no-pattern work", name, dir)
}

func (f *instanceFindings) patternNodes(inst workflowInstance, pattern patternFaults) {
	const rule = "node-mismatch"
	have := map[string]bool{}
	for _, n := range inst.Nodes {
		have[n.Node] = true
		p := pattern.byID[n.Node]
		if p == nil {
			f.add(rule, "node %s instantiates %q, which pattern %s does not declare", n.ID, n.Node, inst.Pattern.Name)
			continue
		}
		if p.role == "human" && n.Role != "human" {
			f.humanNode(n)
		}
		if n.Role != p.role {
			f.add(rule, "node %s binds role %q; pattern node %q declares role %q", n.ID, n.Role, p.id, p.role)
		}
		for _, e := range n.Effects {
			if !slices.ContainsFunc(p.effects, func(d loose) bool { return d.text("kind") == e.Kind && d.text("target") == e.Target }) {
				f.add("effect-not-declared", "node %s: effect %s→%s is not declared by pattern node %q", n.ID, e.Kind, e.Target, p.id)
			}
		}
		if !slices.EqualFunc(n.Evidence, p.all("evidence"), func(c instanceClaim, d loose) bool {
			must, _ := d["mandatory"].(bool)
			return c == instanceClaim{d.text("claim"), must}
		}) {
			f.add(rule, "node %s: evidence claims differ from pattern node %q's", n.ID, p.id)
		}
	}
	for _, p := range pattern.nodes {
		if !have[p.id] {
			f.add(rule, "pattern node %q has no node instance", p.id)
		}
	}
}

// boundWork holds the instance to the brief it was made for.
func (f *instanceFindings) boundWork(inst workflowInstance, v *View, unread *instanceFindings) {
	const rule = "acceptance-unresolved"
	id := inst.Work.ID
	stream, num, ok := strings.Cut(id, "/")
	if !ok {
		unread.add(rule, "work id %q is not <stream>/<NN>", id)
		return
	}
	for _, s := range v.streams {
		if s.Name != stream {
			continue
		}
		if path := v.briefFile(s, num); path != "" {
			bf, err := v.brief(path)
			if err != nil || bf == nil || bf.Version < 1 {
				unread.add(rule, "work item %s has no readable brief-v2 version (%s)", id, filepath.Base(path))
			} else if bf.Version != inst.Acceptance.Version {
				f.add("acceptance-stale", "instance is bound to acceptance version %d; work item %s is at version %d — bind a superseding instance to the current acceptance",
					inst.Acceptance.Version, id, bf.Version)
			}
			return
		}
		break
	}
	unread.add(rule, "work item %s is not present in this root", id)
}

// since holds the instance to an earlier document: a revision of itself, or the instance it takes the place of.
func (f *instanceFindings) since(prior, next workflowInstance) {
	if prior.Instance.ID != next.Instance.ID {
		f.supersession(prior, next)
		return
	}
	const rule = "record-rewritten"
	if was, now := prior.contract(), next.contract(); was != now {
		f.add("rewrite-in-place", "instance %s: contract digest moved from %s to %s under the same id — a changed binding must be a new instance that supersedes this one", next.Instance.ID, was, now)
	}
	attempts := map[string][]instanceAttempt{}
	for _, n := range next.Nodes {
		attempts[n.ID] = n.Attempts
	}
	for _, n := range prior.Nodes {
		for i, a := range n.Attempts {
			if now := attempts[n.ID]; i >= len(now) {
				f.add(rule, "attempt %s was dropped", a.ID)
			} else if !bytes.Equal(asJSON(a), asJSON(now[i])) {
				f.add(rule, "attempt %s was rewritten", a.ID)
			}
		}
	}
	decisions := map[string]instanceDecision{}
	for _, d := range next.Decisions {
		decisions[d.ID] = d
	}
	for _, d := range prior.Decisions {
		if now, ok := decisions[d.ID]; !ok {
			f.add(rule, "decision %s was dropped", d.ID)
		} else if now != d {
			f.add(rule, "decision %s was rewritten", d.ID)
		}
	}
	was, now := prior.Assignment, next.Assignment
	if now.Generation < was.Generation {
		f.add("assignment-substituted", "assignment generation went backwards (%d → %d)", was.Generation, now.Generation)
	} else if now.Generation == was.Generation && now != was {
		f.add("assignment-substituted", "assignment changed (%s/%s → %s/%s) without advancing generation %d — a substitution, not a transfer",
			was.Backend, was.RunnerProfile, now.Backend, now.RunnerProfile, was.Generation)
	}
}

func (f *instanceFindings) supersession(prior, next workflowInstance) {
	const rule = "supersession-broken"
	was := instanceSupersedes{prior.Instance.ID, prior.contract()}
	if s := next.Instance.Supersedes; s == nil || *s != was {
		f.add(rule, "instance %s does not name %s at contract digest %s in supersedes", next.Instance.ID, was.ID, was.ContractDigest)
	}
	if next.Work.ID != prior.Work.ID || next.Work.Cell != prior.Work.Cell {
		f.add(rule, "a superseding instance keeps the work identity and Cell (%s in %s), got %s in %s", prior.Work.ID, prior.Work.Cell, next.Work.ID, next.Work.Cell)
	}
	for _, d := range next.Decisions {
		if slices.ContainsFunc(prior.Decisions, func(p instanceDecision) bool { return p.ID == d.ID }) {
			f.add(rule, "decision %s belongs to the superseded instance %s; it stays in that history and is not carried forward", d.ID, was.ID)
		}
	}
}

type instanceReport struct {
	File           string           `json:"file"`
	State          string           `json:"state"`
	InstanceID     string           `json:"instance-id,omitempty"`
	Work           string           `json:"work,omitempty"`
	Cell           string           `json:"cell,omitempty"`
	ContractDigest string           `json:"contract-digest,omitempty"`
	Findings       instanceFindings `json:"findings"`
	CouldNotCheck  instanceFindings `json:"could-not-check"`
	Eligibility    *startAnswer     `json:"eligibility,omitempty"`
	EligibilityGap string           `json:"eligibility-could-not-check,omitempty"`
}

func (r *instanceReport) judge(root, prior, cell string) {
	contract, err := parseSchema(schemaFile(instanceSchema))
	if err != nil {
		r.CouldNotCheck.add("unreadable", "embedded instance schema: %v", err)
		return
	}
	raw, err := os.ReadFile(r.File)
	if err != nil {
		r.CouldNotCheck.add("unreadable", "%v", err)
		return
	}
	inst, findings, refusals := readInstance(raw, contract)
	r.Findings, r.CouldNotCheck = append(r.Findings, findings...), append(r.CouldNotCheck, refusals...)
	if len(findings)+len(refusals) > 0 {
		return
	}
	r.InstanceID, r.Work, r.Cell, r.ContractDigest = inst.Instance.ID, inst.Work.ID, inst.Work.Cell, inst.contract()
	if inst.Digest != "" && inst.seal() != inst.Digest {
		r.Findings.add("seal-mismatch", "export seal %s does not match the content — altered after export", inst.Digest)
	}
	r.Findings.rules(inst)
	if cell != "" && r.Cell != cell {
		r.Findings.add("cross-cell", "instance %s belongs to Cell %q; validated for Cell %q", r.InstanceID, r.Cell, cell)
	}
	root = cmp.Or(root, ".")
	r.Findings.boundPattern(inst, root, &r.CouldNotCheck)
	v := NewView(root, LoadConfig(false), Options{})
	defer v.git.close()
	if err := v.open(true); err != nil {
		r.CouldNotCheck.add("acceptance-unresolved", "cannot load streams under %s: %v", root, err)
		r.EligibilityGap = err.Error()
	} else {
		r.Findings.boundWork(inst, v, &r.CouldNotCheck)
		if r.Eligibility = v.mayStart(r.Work); r.Eligibility == nil {
			r.EligibilityGap = "work item " + r.Work + " has no eligibility verdict in this root"
		}
	}
	if prior == "" {
		return
	}
	if raw, err = os.ReadFile(prior); err != nil {
		r.CouldNotCheck.add("unreadable", "prior: %v", err)
		return
	}
	before, findings, refusals := readInstance(raw, contract)
	if len(findings)+len(refusals) > 0 {
		r.CouldNotCheck.add("unreadable", "prior %s is not a valid instance", prior)
		return
	}
	r.Findings.since(before, inst)
}

func Instance(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "validate" {
		fmt.Fprintln(stderr, "statusgen instance: want `validate --file PATH [--root DIR] [--prior PATH] [--cell CELL] [--json]`")
		return 2
	}
	flags := verbFlags("instance validate", stderr)
	file := flags.String("file", "", "instance document to validate (YAML or JSON)")
	root := flags.String("root", ".", "repository root holding spec/workflow-patterns and docs/streams")
	prior := flags.String("prior", "", "an earlier document: a prior revision of the same instance, or the instance this one supersedes")
	cell := flags.String("cell", "", "the Cell the caller validates for; a different instance Cell is a finding")
	asked := flags.Bool("json", false, "print the report as JSON")
	if flags.Parse(args[1:]) != nil {
		return 2
	}
	if *file == "" {
		fmt.Fprintln(stderr, "statusgen instance validate: --file is required")
		return 2
	}
	r := &instanceReport{File: *file, State: conformClean, Findings: instanceFindings{}, CouldNotCheck: instanceFindings{}}
	r.judge(*root, *prior, *cell)
	code := 0
	if len(r.Findings) > 0 {
		r.State, code = conformFailed, 1
	} else if len(r.CouldNotCheck) > 0 {
		r.State, code = conformUnread, 2
	}
	for _, list := range []instanceFindings{r.Findings, r.CouldNotCheck} {
		slices.SortStableFunc(list, func(a, b instanceFinding) int {
			return cmp.Or(cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Message, b.Message))
		})
	}
	if *asked {
		out, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			fmt.Fprintln(stderr, "statusgen instance:", err)
			return 2
		}
		fmt.Fprintln(stdout, string(out))
		return code
	}
	for _, x := range r.Findings {
		fmt.Fprintf(stdout, "%s: %s: [%s] %s\n", conformFailed, r.File, x.Rule, x.Message)
	}
	for _, x := range r.CouldNotCheck {
		fmt.Fprintf(stdout, "%s: %s: [%s] %s\n", conformUnread, r.File, x.Rule, x.Message)
	}
	fmt.Fprintf(stdout, "instance: %s %s\n", r.File, r.State)
	return code
}
