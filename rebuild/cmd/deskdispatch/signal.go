package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// The signal gate decides, from a workflow pattern of one exact digest, whether one node of a run that a signal
// started may go ahead.

const maxPattern = 1 << 20

type signalOrigin struct {
	Trigger string `json:"trigger"`
	Ref     string `json:"ref"`
}

// signalRun is what the caller says about the run and its node.
type signalRun struct {
	pattern, digest                         string
	class, node, culprit, liveSource, state string
	origin                                  signalOrigin
}

type signalVerdict struct {
	Pattern string       `json:"pattern"`
	Version int          `json:"version"`
	Digest  string       `json:"digest"`
	Class   string       `json:"class"`
	Origin  signalOrigin `json:"origin"`
	Node    string       `json:"node"`
	Exit    string       `json:"exit"`
	Verdict string       `json:"verdict"`
	Reason  string       `json:"reason,omitempty"`
	Detail  string       `json:"detail,omitempty"`
}

func (v signalVerdict) err() error {
	msg := fmt.Sprintf("signal gate: %s (%s): %s", v.Verdict, v.Reason, v.Detail)
	switch v.Verdict {
	case "admit":
		return nil
	case "refuse":
		return kit.Refused(msg)
	}
	return kit.Unverifiable(msg, nil)
}

func (v *signalVerdict) refuse(reason, format string, a ...any) bool {
	v.Verdict, v.Reason, v.Detail = "refuse", reason, fmt.Sprintf(format, a...)
	return false
}

func (v *signalVerdict) hold(reason, format string, a ...any) {
	v.Verdict, v.Reason, v.Detail = "hold", reason, fmt.Sprintf(format, a...)
}

// invalid and unreadable are verdicts about the pattern file itself.
func (v *signalVerdict) bad(reason, format string, a ...any) bool {
	return v.refuse(reason, "%s: signal gate: %s", reason, fmt.Sprintf(format, a...))
}

func (v *signalVerdict) invalid(format string, a ...any) bool {
	return v.bad("pattern-invalid", format, a...)
}

func (v *signalVerdict) unreadable(path string, err error) bool {
	v.hold("pattern-unreadable", "pattern-unreadable: %s", kit.Unverifiable("signal gate: cannot read signal pattern "+path, err))
	return false
}

// The decoder names these types in its errors.
type sgAdmission struct {
	Triggers []string       `yaml:"triggers"`
	PushRefs []string       `yaml:"push-refs"`
	Extra    map[string]any `yaml:",inline"`
}

type sgClass struct {
	ID             string         `yaml:"id"`
	Exit           string         `yaml:"exit"`
	Admission      *sgAdmission   `yaml:"admission"`
	Culprit        yaml.Node      `yaml:"culprit-record"`
	MechanicalExit string         `yaml:"mechanical-exit"`
	JudgementExit  string         `yaml:"judgement-exit"`
	Remedies       yaml.Node      `yaml:"remedies"`
	RefusedPaths   yaml.Node      `yaml:"refused-paths"`
	Limits         yaml.Node      `yaml:"limits"`
	Extra          map[string]any `yaml:",inline"`
}

type sgSignal struct {
	Source   string         `yaml:"source"`
	Liveness string         `yaml:"liveness-check"`
	Classes  []string       `yaml:"classes"`
	Extra    map[string]any `yaml:",inline"`
}

type sgInput struct {
	Signal *sgSignal `yaml:"signal"`
}

type sgNode struct {
	ID     string    `yaml:"id"`
	Inputs []sgInput `yaml:"inputs"`
}

type sgEdge struct {
	From string `yaml:"from"`
	To   string `yaml:"to"`
}

type sgDoc struct {
	Schema  string    `yaml:"schema"`
	Pattern string    `yaml:"pattern"`
	Version int       `yaml:"version"`
	Classes []sgClass `yaml:"signal-classes"`
	Nodes   []sgNode  `yaml:"nodes"`
	Edges   []sgEdge  `yaml:"edges"`

	input     sgSignal
	inputNode string
	nodes     map[string]bool
}

var lowerDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

func signalGate(root string, r signalRun) signalVerdict {
	v := signalVerdict{Pattern: r.pattern, Class: r.class, Origin: r.origin, Node: r.node}
	if !lowerDigest.MatchString(r.digest) {
		v.refuse("pattern-revision", "expected pattern digest %q is not a lower-case hex sha256", r.digest)
		return v
	}
	if r.pattern == "" || strings.ContainsAny(r.pattern, `/\`) {
		v.refuse("pattern-invalid", "pattern name %q is empty or holds a path separator", r.pattern)
		return v
	}
	path := filepath.Join(root, "spec", "workflow-patterns", r.pattern+"-v1.yaml")
	v.Pattern = ""
	var p sgDoc
	if p.load(path, r.digest, &v) {
		if p.Pattern != r.pattern {
			v.Pattern = r.pattern
			v.refuse("pattern-invalid", "%s declares pattern %q, not %q", path, p.Pattern, r.pattern)
		} else if p.decide(r, &v) {
			v.Verdict = "admit"
		}
	}
	return v
}

// load reads the pattern, and reports false with the verdict set when it cannot be used.
func (p *sgDoc) load(path, digest string, v *signalVerdict) bool {
	f, err := os.Open(path)
	if err != nil {
		return v.unreadable(path, err)
	}
	b, err := io.ReadAll(io.LimitReader(f, maxPattern+1))
	_ = f.Close()
	if err != nil {
		return v.unreadable(path, err)
	}
	if len(b) > maxPattern {
		return v.invalid("%s is over the %d-byte bound", path, maxPattern)
	}
	if v.Digest = kit.Sha256Hex(b); v.Digest != digest {
		return v.bad("pattern-revision", "%s has digest %s, not the expected %s", path, v.Digest, digest)
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	var doc, extra yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return v.invalid("not one YAML document: %v", err)
	}
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return v.invalid("the file holds a second YAML document")
	}
	if line := mergeKey(&doc); line > 0 {
		return v.invalid("a merge key (<<) at line %d", line)
	}
	if err := doc.Decode(p); err != nil {
		return v.invalid("%v", kit.OldNames(err, "main.sg", "deskkit.sg"))
	}
	v.Pattern, v.Version = p.Pattern, p.Version
	if p.Schema != "workflow-pattern-v1" {
		return v.invalid("schema %q is not workflow-pattern-v1", p.Schema)
	}
	p.nodes = map[string]bool{}
	inputs := 0
	for _, n := range p.Nodes {
		if p.nodes[n.ID] {
			return v.invalid("node id %q is declared twice", n.ID)
		}
		p.nodes[n.ID] = true
		for _, in := range n.Inputs {
			if in.Signal != nil {
				inputs++
				p.input, p.inputNode = *in.Signal, n.ID
			}
		}
	}
	if inputs != 1 {
		return v.invalid("the pattern has %d signal inputs; a signal pattern has exactly one", inputs)
	}
	for _, k := range kit.SortedKeys(p.input.Extra) {
		return v.invalid("the signal input carries unknown key %q", k)
	}
	if strings.TrimSpace(p.input.Source) == "" {
		return v.invalid("the signal input's source is empty")
	}
	return p.checkClasses(v)
}

func mergeKey(n *yaml.Node) int {
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].ShortTag() == "!!merge" {
				return n.Content[i].Line
			}
		}
	}
	for _, c := range n.Content {
		if line := mergeKey(c); line > 0 {
			return line
		}
	}
	return 0
}

func (p *sgDoc) checkClasses(v *signalVerdict) bool {
	seen := map[string]bool{}
	for _, c := range p.Classes {
		bad := func(format string, a ...any) bool {
			return v.invalid("signal class %q "+format, append([]any{c.ID}, a...)...)
		}
		if seen[c.ID] {
			return bad("is declared twice")
		}
		seen[c.ID] = true
		for _, k := range kit.SortedKeys(c.Extra) {
			return bad("carries unknown key %q", k)
		}
		if c.Exit == "" && (c.MechanicalExit == "" || c.JudgementExit == "") {
			return bad("names no exit, or one of mechanical-exit and judgement-exit without the other")
		}
		if c.Exit != "" && c.MechanicalExit+c.JudgementExit != "" {
			return bad("names exit together with mechanical-exit or judgement-exit; exit stands alone")
		}
		for _, e := range []string{c.Exit, c.MechanicalExit, c.JudgementExit} {
			if e != "" && !p.nodes[e] {
				return bad("names exit %q, which is not a node", e)
			}
		}
		if c.Admission == nil {
			continue
		}
		for _, k := range kit.SortedKeys(c.Admission.Extra) {
			return bad("admission carries unknown key %q", k)
		}
		const mainRef = "refs/heads/main"
		for _, t := range c.Admission.Triggers {
			if t != "schedule" && t != "push" {
				return v.bad("admission-floor", "signal class %q admits trigger %q; the floor admits only schedule and push", c.ID, t)
			}
		}
		if refs := c.Admission.PushRefs; slices.Contains(c.Admission.Triggers, "push") && !slices.Equal(refs, []string{mainRef}) {
			return v.bad("admission-floor", "signal class %q admits push to %q; the floor admits exactly [%s]", c.ID, refs, mainRef)
		}
	}
	return true
}

func (p *sgDoc) decide(r signalRun, v *signalVerdict) bool {
	at := slices.IndexFunc(p.Classes, func(c sgClass) bool { return c.ID == r.class })
	if at < 0 || !slices.Contains(p.input.Classes, r.class) {
		return v.refuse("class-unknown", "class %q is not declared and listed by the signal input", r.class)
	}
	c := p.Classes[at]
	switch {
	case c.Admission == nil:
		return v.refuse("admission-missing", "class %q declares no admission", r.class)
	case !slices.Contains(c.Admission.Triggers, r.origin.Trigger):
		return v.refuse("admission-trigger", "class %q does not admit trigger %q", r.class, r.origin.Trigger)
	case r.origin.Trigger == "push" && !slices.Contains(c.Admission.PushRefs, r.origin.Ref):
		return v.refuse("admission-ref", "class %q does not admit a push to %q", r.class, r.origin.Ref)
	}
	if v.Exit = c.Exit; v.Exit == "" {
		v.Exit = c.JudgementExit
		if r.culprit == "mechanical" {
			v.Exit = c.MechanicalExit
		}
	}
	// A node is on the route when it lies between the signal and the exit, or after the exit.
	after := func(from string) map[string]bool { return p.reach(from, true) }
	if !p.nodes[r.node] || !after(v.Exit)[r.node] && !(after(p.inputNode)[r.node] && p.reach(v.Exit, false)[r.node]) {
		return v.refuse("route-off", "node %q is off class %q's route to %q", r.node, r.class, v.Exit)
	}
	source := p.input.Source
	switch {
	case r.liveSource != source:
		v.hold("liveness-could-not-check", "no liveness result for source %q", source)
	case r.state == "dead":
		v.hold("liveness-dead", "source %q is dead", source)
	case r.state != "live":
		v.hold("liveness-could-not-check", "liveness state %q for source %q is not live", r.state, source)
	default:
		return true
	}
	return false
}

func (p *sgDoc) reach(start string, forward bool) map[string]bool {
	seen := map[string]bool{start: true}
	for grew := true; grew; {
		grew = false
		for _, e := range p.Edges {
			from, to := e.From, e.To
			if !forward {
				from, to = to, from
			}
			if seen[from] && !seen[to] {
				seen[to], grew = true, true
			}
		}
	}
	return seen
}

// signalMode answers the gate for one node and prints the verdict as its record.
func signalMode(v *cli.Values) error {
	got := signalGate(v.String("root"), signalRun{pattern: v.String("pattern"), digest: v.String("pattern-sha256"),
		class: v.String("class"), node: v.String("node"), culprit: v.String("culprit-class"),
		liveSource: v.String("liveness-source"), state: v.String("liveness"),
		origin: signalOrigin{Trigger: v.String("trigger"), Ref: v.String("ref")}})
	line := fmt.Sprintf("signal-gate: %s reason=%s pattern=%s version=%d digest=%s class=%s trigger=%s ref=%s node=%s exit=%s",
		got.Verdict, got.Reason, got.Pattern, got.Version, got.Digest, got.Class, got.Origin.Trigger, got.Origin.Ref, got.Node, got.Exit)
	if v.Bool("json") {
		raw, err := json.Marshal(got)
		if err != nil {
			return kit.Unverifiable("signal gate: cannot encode the verdict", err)
		}
		line = string(raw)
	}
	if _, err := fmt.Println(line); err != nil {
		return kit.Unverifiable("signal gate: cannot write the verdict record", err)
	}
	return got.err()
}
