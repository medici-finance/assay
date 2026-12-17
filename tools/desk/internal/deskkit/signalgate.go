package deskkit

// signalgate.go — the runtime gate for signal patterns.
//
// A signal pattern (spec/workflow-pattern-v1.md §4.3) states which runs a class admits, which
// nodes each class runs and how a dead source is detected. The pattern lint checks what a
// pattern DECLARES; it sees no run. This file is the one check an activating caller makes
// before a node of a signal pattern runs: it refuses a run that fails its class's admission,
// leaves its class's route or reads an unexpected revision of the pattern, and holds a run
// whose source is dead or unchecked.
//
// It is deliberately independent of the lint: it has its own decoder and imports nothing
// from statusgen, so one parser bug cannot defeat both layers. It is stateless: no cache, no
// queue, no retry and no persisted run state. Each call decides from its own inputs, and the
// caller is trusted for every one of them (the spec's §4.3 states what the caller binds).

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Signal gate verdicts. Only SignalAdmit lets a caller proceed.
const (
	SignalAdmit  = "admit"
	SignalRefuse = "refuse"
	SignalHold   = "hold"
)

// Signal gate reason tags: a closed set. The first eight refuse; the last three hold.
const (
	SignalReasonPatternRevision   = "pattern-revision"
	SignalReasonPatternInvalid    = "pattern-invalid"
	SignalReasonClassUnknown      = "class-unknown"
	SignalReasonAdmissionMissing  = "admission-missing"
	SignalReasonAdmissionTrigger  = "admission-trigger"
	SignalReasonAdmissionRef      = "admission-ref"
	SignalReasonAdmissionFloor    = "admission-floor"
	SignalReasonRouteOff          = "route-off"
	SignalReasonLivenessDead      = "liveness-dead"
	SignalReasonLivenessUnchecked = "liveness-could-not-check"
	SignalReasonPatternUnreadable = "pattern-unreadable"
)

// signalMainRef is the one ref the compiled admission floor lets a `push` run name.
const signalMainRef = "refs/heads/main"

// The closed key lists of the three objects whose unknown keys the loader refuses.
// A key the schema adds to one of them later is refused here until it is listed.
var (
	signalClassKeys     = []string{"id", "exit", "admission", "culprit-record", "mechanical-exit", "judgement-exit", "remedies", "refused-paths", "limits"}
	signalAdmissionKeys = []string{"triggers", "push-refs"}
	signalInputKeys     = []string{"source", "liveness-check", "classes"}
)

// SignalGateError is a load failure carrying its reason tag. It wraps a *DeskError, so
// ExitCodeOf maps it to ExitRefused or ExitUnverifiable.
type SignalGateError struct {
	Reason string
	err    *DeskError
}

func (e *SignalGateError) Error() string { return e.Reason + ": " + e.err.Error() }

// Unwrap exposes the *DeskError for errors.As and ExitCodeOf.
func (e *SignalGateError) Unwrap() error { return e.err }

func signalRefused(reason, format string, a ...any) error {
	return &SignalGateError{Reason: reason, err: Refused("signal gate: " + fmt.Sprintf(format, a...))}
}

func signalUnreadable(msg string, cause error) error {
	return &SignalGateError{Reason: SignalReasonPatternUnreadable, err: Unverifiable("signal gate: "+msg, cause)}
}

// signalClass is one decoded signal class, after the loader's checks.
type signalClass struct {
	id             string
	exit           string
	mechanicalExit string
	judgementExit  string
	hasAdmission   bool
	triggers       []string
	pushRefs       []string
}

// SignalPattern is a signal pattern as the gate reads it. Its fields are unexported, so a
// SignalPattern exists only as LoadSignalPattern's result: every one has passed the loader's
// checks, the compiled admission floor included.
type SignalPattern struct {
	pattern      string
	version      int
	digest       string
	source       string
	inputNode    string
	inputClasses []string
	classes      map[string]signalClass
	nodes        map[string]bool
	succ         map[string][]string
	pred         map[string][]string
}

// Pattern is the file's `pattern:` name.
func (p SignalPattern) Pattern() string { return p.pattern }

// Version is the file's `version:`.
func (p SignalPattern) Version() int { return p.version }

// Digest is the lower-case hex sha256 of the bytes the pattern was decoded from.
func (p SignalPattern) Digest() string { return p.digest }

// The typed shapes the loader decodes. Only what the gate reads is decoded; the closed-list
// objects capture any other key in Extra so the loader can refuse it.
type sgDoc struct {
	Schema  string    `yaml:"schema"`
	Pattern string    `yaml:"pattern"`
	Version int       `yaml:"version"`
	Classes []sgClass `yaml:"signal-classes"`
	Nodes   []sgNode  `yaml:"nodes"`
	Edges   []sgEdge  `yaml:"edges"`
}

type sgClass struct {
	ID             string         `yaml:"id"`
	Exit           string         `yaml:"exit"`
	Admission      *sgAdmission   `yaml:"admission"`
	CulpritRecord  yaml.Node      `yaml:"culprit-record"`
	MechanicalExit string         `yaml:"mechanical-exit"`
	JudgementExit  string         `yaml:"judgement-exit"`
	Remedies       yaml.Node      `yaml:"remedies"`
	RefusedPaths   yaml.Node      `yaml:"refused-paths"`
	Limits         yaml.Node      `yaml:"limits"`
	Extra          map[string]any `yaml:",inline"`
}

type sgAdmission struct {
	Triggers []string       `yaml:"triggers"`
	PushRefs []string       `yaml:"push-refs"`
	Extra    map[string]any `yaml:",inline"`
}

type sgNode struct {
	ID     string    `yaml:"id"`
	Inputs []sgInput `yaml:"inputs"`
}

type sgInput struct {
	Signal *sgSignal `yaml:"signal"`
}

type sgSignal struct {
	Source        string         `yaml:"source"`
	LivenessCheck string         `yaml:"liveness-check"`
	Classes       []string       `yaml:"classes"`
	Extra         map[string]any `yaml:",inline"`
}

type sgEdge struct {
	From string `yaml:"from"`
	To   string `yaml:"to"`
}

// validSignalDigest reports whether s is a 64-character lower-case hex sha256.
func validSignalDigest(s string) bool {
	if len(s) != sha256.Size*2 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// LoadSignalPattern reads the signal pattern at path once, refuses it unless its sha256 is
// expectedSHA256, and decodes only what the gate reads from those same bytes. An empty or
// malformed expected digest is refused before any read; a read failure is unverifiable (a
// hold); every bad document is refused, whatever the lint said about it.
func LoadSignalPattern(path, expectedSHA256 string) (SignalPattern, error) {
	if !validSignalDigest(expectedSHA256) {
		return SignalPattern{}, signalRefused(SignalReasonPatternRevision, "expected pattern digest %q is not a lower-case hex sha256", expectedSHA256)
	}
	f, err := os.Open(path)
	if err != nil {
		return SignalPattern{}, signalUnreadable("cannot read signal pattern "+path, err)
	}
	b, err := io.ReadAll(io.LimitReader(f, admissionMaxPatternLen+1))
	_ = f.Close()
	if err != nil {
		return SignalPattern{}, signalUnreadable("cannot read signal pattern "+path, err)
	}
	if len(b) > admissionMaxPatternLen {
		// Only the first bound+1 bytes were read, so no digest of the whole file exists.
		return SignalPattern{}, signalRefused(SignalReasonPatternInvalid, "%s is over the %d-byte bound", path, admissionMaxPatternLen)
	}
	sum := sha256.Sum256(b)
	digest := hex.EncodeToString(sum[:])
	if digest != expectedSHA256 {
		return SignalPattern{digest: digest}, signalRefused(SignalReasonPatternRevision, "%s has digest %s, not the expected %s", path, digest, expectedSHA256)
	}
	p, err := decodeSignalPattern(b)
	p.digest = digest
	if err != nil {
		return p, err
	}
	return p, nil
}

// decodeSignalPattern applies every load-time check to the pinned bytes.
func decodeSignalPattern(b []byte) (SignalPattern, error) {
	dec := yaml.NewDecoder(bytes.NewReader(b))
	var root yaml.Node
	if err := dec.Decode(&root); err != nil {
		return SignalPattern{}, signalRefused(SignalReasonPatternInvalid, "not one YAML document: %v", err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return SignalPattern{}, signalRefused(SignalReasonPatternInvalid, "the file holds a second YAML document")
	}
	// A typed decode applies a merge key silently, so the whole tree is walked for one
	// first. Aliases are not followed: every anchored node is defined somewhere in the tree,
	// so the walk visits it there, and a self-containing anchor cannot loop it.
	if line, ok := findMergeKey(&root); ok {
		return SignalPattern{}, signalRefused(SignalReasonPatternInvalid, "a merge key (<<) at line %d", line)
	}
	var doc sgDoc
	// yaml.v3 refuses a duplicate key in every mapping a typed decode visits.
	if err := root.Decode(&doc); err != nil {
		return SignalPattern{}, signalRefused(SignalReasonPatternInvalid, "%v", err)
	}
	p := SignalPattern{pattern: doc.Pattern, version: doc.Version}
	if doc.Schema != "workflow-pattern-v1" {
		return p, signalRefused(SignalReasonPatternInvalid, "schema %q is not workflow-pattern-v1", doc.Schema)
	}
	p.nodes = map[string]bool{}
	var signals []*sgSignal
	for _, n := range doc.Nodes {
		if p.nodes[n.ID] {
			return p, signalRefused(SignalReasonPatternInvalid, "node id %q is declared twice", n.ID)
		}
		p.nodes[n.ID] = true
		for _, in := range n.Inputs {
			if in.Signal != nil {
				signals = append(signals, in.Signal)
				p.inputNode = n.ID
			}
		}
	}
	if len(signals) != 1 {
		return p, signalRefused(SignalReasonPatternInvalid, "the pattern has %d signal inputs; a signal pattern has exactly one", len(signals))
	}
	sig := signals[0]
	if k := firstUnknownKey(sig.Extra, signalInputKeys); k != "" {
		return p, signalRefused(SignalReasonPatternInvalid, "the signal input carries unknown key %q", k)
	}
	if strings.TrimSpace(sig.Source) == "" {
		return p, signalRefused(SignalReasonPatternInvalid, "the signal input's source is empty")
	}
	p.source = sig.Source
	p.inputClasses = append([]string(nil), sig.Classes...)
	p.classes = map[string]signalClass{}
	for _, c := range doc.Classes {
		if _, dup := p.classes[c.ID]; dup {
			return p, signalRefused(SignalReasonPatternInvalid, "signal class %q is declared twice", c.ID)
		}
		if k := firstUnknownKey(c.Extra, signalClassKeys); k != "" {
			return p, signalRefused(SignalReasonPatternInvalid, "signal class %q carries unknown key %q", c.ID, k)
		}
		// With no `exit`, a class needs both halves of the pair: neither is no exit, and one alone
		// leaves some culprit class nowhere to go.
		if c.Exit == "" && (c.MechanicalExit == "" || c.JudgementExit == "") {
			return p, signalRefused(SignalReasonPatternInvalid, "signal class %q names no exit, or one of mechanical-exit and judgement-exit without the other", c.ID)
		}
		// `exit` stands alone, as the lint requires: beside either half of the pair it would win for
		// every culprit class and leave the half unread.
		if c.Exit != "" && (c.MechanicalExit != "" || c.JudgementExit != "") {
			return p, signalRefused(SignalReasonPatternInvalid, "signal class %q names exit together with mechanical-exit or judgement-exit; exit stands alone", c.ID)
		}
		for _, e := range []string{c.Exit, c.MechanicalExit, c.JudgementExit} {
			if e != "" && !p.nodes[e] {
				return p, signalRefused(SignalReasonPatternInvalid, "signal class %q names exit %q, which is not a node", c.ID, e)
			}
		}
		sc := signalClass{id: c.ID, exit: c.Exit, mechanicalExit: c.MechanicalExit, judgementExit: c.JudgementExit}
		if c.Admission != nil {
			if k := firstUnknownKey(c.Admission.Extra, signalAdmissionKeys); k != "" {
				return p, signalRefused(SignalReasonPatternInvalid, "signal class %q admission carries unknown key %q", c.ID, k)
			}
			if err := signalAdmissionFloor(c.ID, c.Admission); err != nil {
				return p, err
			}
			sc.hasAdmission = true
			sc.triggers = append([]string(nil), c.Admission.Triggers...)
			sc.pushRefs = append([]string(nil), c.Admission.PushRefs...)
		}
		p.classes[c.ID] = sc
	}
	p.succ, p.pred = map[string][]string{}, map[string][]string{}
	for _, e := range doc.Edges {
		p.succ[e.From] = append(p.succ[e.From], e.To)
		p.pred[e.To] = append(p.pred[e.To], e.From)
	}
	return p, nil
}

// signalAdmissionFloor is the compiled admission floor: a trigger is `schedule` or `push`,
// and a `push` admits only `refs/heads/main`, exactly. A pattern that widens its own
// predicate cannot widen the gate.
func signalAdmissionFloor(class string, a *sgAdmission) error {
	push := false
	for _, t := range a.Triggers {
		switch t {
		case "schedule":
		case "push":
			push = true
		default:
			return signalRefused(SignalReasonAdmissionFloor, "signal class %q admits trigger %q; the floor admits only schedule and push", class, t)
		}
	}
	if push && (len(a.PushRefs) != 1 || a.PushRefs[0] != signalMainRef) {
		return signalRefused(SignalReasonAdmissionFloor, "signal class %q admits push to %q; the floor admits exactly [%s]", class, a.PushRefs, signalMainRef)
	}
	return nil
}

func firstUnknownKey(extra map[string]any, known []string) string {
	for k := range extra {
		if !sgContains(known, k) {
			return k
		}
	}
	return ""
}

func sgContains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// findMergeKey walks every node of the parsed tree, without following aliases, and reports
// the line of the first mapping key whose tag is !!merge.
func findMergeKey(n *yaml.Node) (int, bool) {
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].ShortTag() == "!!merge" {
				return n.Content[i].Line, true
			}
		}
	}
	for _, c := range n.Content {
		if line, ok := findMergeKey(c); ok {
			return line, true
		}
	}
	return 0, false
}

// SignalOrigin is where a run came from: the trigger that started it and, for a push, its ref.
type SignalOrigin struct {
	Trigger string `json:"trigger"`
	Ref     string `json:"ref"`
}

// SignalLiveness is a liveness result for a signal source. An empty State is no result.
type SignalLiveness struct {
	Source string
	State  string
}

// SignalRun is one node's question to the gate. The caller binds every field.
type SignalRun struct {
	Class        string
	Origin       SignalOrigin
	Node         string
	CulpritClass string
	Liveness     SignalLiveness
}

// SignalVerdict is the gate's record of one decision.
type SignalVerdict struct {
	Pattern string       `json:"pattern"`
	Version int          `json:"version"`
	Digest  string       `json:"digest"`
	Class   string       `json:"class"`
	Origin  SignalOrigin `json:"origin"`
	Node    string       `json:"node"`
	Exit    string       `json:"exit"`
	Verdict string       `json:"verdict"`
	Reason  string       `json:"reason,omitempty"`
	Detail  string       `json:"detail,omitempty"`
}

// Err maps the verdict to the desk exit contract: nil only for an admit, ExitRefused for a
// refusal, and ExitUnverifiable for a hold or anything else.
func (v SignalVerdict) Err() error {
	msg := fmt.Sprintf("signal gate: %s (%s): %s", v.Verdict, v.Reason, v.Detail)
	switch v.Verdict {
	case SignalAdmit:
		return nil
	case SignalRefuse:
		return Refused(msg)
	default:
		return Unverifiable(msg, nil)
	}
}

func (v SignalVerdict) with(verdict, reason, detail string) SignalVerdict {
	v.Verdict, v.Reason, v.Detail = verdict, reason, detail
	return v
}

// EvaluateSignalGate decides one run against a loaded pattern, in this order: admission,
// route, liveness. A refusal therefore beats a hold.
func EvaluateSignalGate(p SignalPattern, r SignalRun) SignalVerdict {
	v := SignalVerdict{Pattern: p.pattern, Version: p.version, Digest: p.digest, Class: r.Class, Origin: r.Origin, Node: r.Node}

	// Admission. A refused run has no lower-confidence path.
	c, ok := p.classes[r.Class]
	if !ok || !sgContains(p.inputClasses, r.Class) {
		return v.with(SignalRefuse, SignalReasonClassUnknown, fmt.Sprintf("class %q is not declared and listed by the signal input", r.Class))
	}
	if !c.hasAdmission {
		return v.with(SignalRefuse, SignalReasonAdmissionMissing, fmt.Sprintf("class %q declares no admission", r.Class))
	}
	if !sgContains(c.triggers, r.Origin.Trigger) {
		return v.with(SignalRefuse, SignalReasonAdmissionTrigger, fmt.Sprintf("class %q does not admit trigger %q", r.Class, r.Origin.Trigger))
	}
	if r.Origin.Trigger == "push" && !sgContains(c.pushRefs, r.Origin.Ref) {
		return v.with(SignalRefuse, SignalReasonAdmissionRef, fmt.Sprintf("class %q does not admit a push to %q", r.Class, r.Origin.Ref))
	}

	// Exit selection, then route.
	v.Exit = c.exit
	if v.Exit == "" {
		v.Exit = c.judgementExit
		if r.CulpritClass == "mechanical" {
			v.Exit = c.mechanicalExit
		}
	}
	if !p.onRoute(v.Exit, r.Node) {
		return v.with(SignalRefuse, SignalReasonRouteOff, fmt.Sprintf("node %q is off class %q's route to %q", r.Node, r.Class, v.Exit))
	}

	// Liveness. Only `live` for the pattern's own source continues.
	switch {
	case r.Liveness.Source != p.source:
		return v.with(SignalHold, SignalReasonLivenessUnchecked, fmt.Sprintf("no liveness result for source %q", p.source))
	case r.Liveness.State == "dead":
		return v.with(SignalHold, SignalReasonLivenessDead, fmt.Sprintf("source %q is dead", p.source))
	case r.Liveness.State != "live":
		return v.with(SignalHold, SignalReasonLivenessUnchecked, fmt.Sprintf("liveness state %q for source %q is not live", r.Liveness.State, p.source))
	}
	return v.with(SignalAdmit, "", "")
}

// onRoute reports whether node is on the route to exit: (reachable from the signal-input
// node ∩ can reach exit) ∪ reachable from exit. Visited sets make a cycle terminate.
func (p SignalPattern) onRoute(exit, node string) bool {
	if !p.nodes[node] {
		return false
	}
	if reach(p.succ, exit)[node] {
		return true
	}
	return reach(p.succ, p.inputNode)[node] && reach(p.pred, exit)[node]
}

// reach returns every node reachable from start along adj, start included.
func reach(adj map[string][]string, start string) map[string]bool {
	seen := map[string]bool{start: true}
	stack := []string{start}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, m := range adj[n] {
			if !seen[m] {
				seen[m] = true
				stack = append(stack, m)
			}
		}
	}
	return seen
}

// SignalGate loads the pattern at path pinned to expectedSHA256 and evaluates one run. A
// load failure becomes the verdict its reason tag names: a refusal, or a hold when the
// pattern could not be read.
func SignalGate(path, expectedSHA256 string, r SignalRun) SignalVerdict {
	p, err := LoadSignalPattern(path, expectedSHA256)
	if err != nil {
		return signalLoadVerdict(p, r, err)
	}
	return EvaluateSignalGate(p, r)
}

// SignalGateNamed is the CLI's entry: it resolves name to
// <root>/spec/workflow-patterns/<name>-v1.yaml, refuses a name holding a path separator and a
// file whose `pattern:` is not name, and otherwise is SignalGate.
func SignalGateNamed(root, name, expectedSHA256 string, r SignalRun) SignalVerdict {
	v := SignalVerdict{Pattern: name, Class: r.Class, Origin: r.Origin, Node: r.Node}
	if !validSignalDigest(expectedSHA256) {
		return v.with(SignalRefuse, SignalReasonPatternRevision, fmt.Sprintf("expected pattern digest %q is not a lower-case hex sha256", expectedSHA256))
	}
	if name == "" || strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, filepath.Separator) {
		return v.with(SignalRefuse, SignalReasonPatternInvalid, fmt.Sprintf("pattern name %q is empty or holds a path separator", name))
	}
	path := filepath.Join(root, "spec", "workflow-patterns", name+"-v1.yaml")
	p, err := LoadSignalPattern(path, expectedSHA256)
	if err != nil {
		return signalLoadVerdict(p, r, err)
	}
	if p.pattern != name {
		v.Version, v.Digest = p.version, p.digest
		return v.with(SignalRefuse, SignalReasonPatternInvalid, fmt.Sprintf("%s declares pattern %q, not %q", path, p.pattern, name))
	}
	return EvaluateSignalGate(p, r)
}

func signalLoadVerdict(p SignalPattern, r SignalRun, err error) SignalVerdict {
	v := SignalVerdict{Pattern: p.pattern, Version: p.version, Digest: p.digest, Class: r.Class, Origin: r.Origin, Node: r.Node}
	var ge *SignalGateError
	if errors.As(err, &ge) {
		if ExitCodeOf(err) == ExitRefused {
			return v.with(SignalRefuse, ge.Reason, err.Error())
		}
		return v.with(SignalHold, ge.Reason, err.Error())
	}
	return v.with(SignalHold, SignalReasonPatternUnreadable, err.Error())
}
