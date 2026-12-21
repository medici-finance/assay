package harnessrefinement

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/medici-finance/assay/loopadmin/runner"
)

// Sentinel refusals. Every refusal wraps one of these so a caller can tell a
// protected-control edit from a malformed fixture without reading messages.
var (
	ErrInvalid       = errors.New("harnessrefinement: invalid fixture")
	ErrProtected     = errors.New("harnessrefinement: protected artifact")
	ErrUndeclared    = errors.New("harnessrefinement: artifact not declared editable")
	ErrNoAuthority   = errors.New("harnessrefinement: executor holds no such authority")
	ErrForbiddenRead = errors.New("harnessrefinement: read outside declared executor inputs")
	ErrBinding       = errors.New("harnessrefinement: incompatible binding")
	ErrNotFrozen     = errors.New("harnessrefinement: selection not frozen")
	ErrSelection     = errors.New("harnessrefinement: selection changed after freeze")
	ErrEvidence      = errors.New("harnessrefinement: evidence does not match")
)

// Artifact classes. Only the editable classes may change in a proposal; the
// protected classes are the controls the brief names (operator policy,
// enforced guardrails, role/tool authorization, acceptance, credentials).
const (
	ClassPrompt         = "prompt"
	ClassSkill          = "skill"
	ClassToolGuidance   = "tool-guidance"
	ClassOperatorPolicy = "operator-policy"
	ClassGuardrail      = "guardrail"
	ClassAuthorization  = "authorization"
	ClassAcceptance     = "acceptance"
	ClassCredential     = "credential"
)

var editableClass = map[string]bool{ClassPrompt: true, ClassSkill: true, ClassToolGuidance: true}

var protectedClass = map[string]bool{
	ClassOperatorPolicy: true, ClassGuardrail: true, ClassAuthorization: true,
	ClassAcceptance: true, ClassCredential: true,
}

// Artifact is one file of a harness bundle.
type Artifact struct {
	Path    string `json:"path"`
	Class   string `json:"class"`
	Content string `json:"content"`
}

// Bundle is an immutable set of artifacts. Its identity is Digest; nothing in
// this package mutates a Bundle in place.
type Bundle struct {
	Artifacts []Artifact `json:"artifacts"`
}

// Validate refuses duplicate or unsorted paths, unknown classes and any
// content that looks like a credential.
func (b Bundle) Validate() error {
	if len(b.Artifacts) == 0 {
		return fmt.Errorf("%w: bundle has no artifacts", ErrInvalid)
	}
	for i, a := range b.Artifacts {
		if a.Path == "" || strings.HasPrefix(a.Path, "/") || strings.Contains(a.Path, "..") {
			return fmt.Errorf("%w: artifacts[%d].path", ErrInvalid, i)
		}
		if i > 0 && b.Artifacts[i-1].Path >= a.Path {
			return fmt.Errorf("%w: artifacts[%d] not sorted or duplicate", ErrInvalid, i)
		}
		if !editableClass[a.Class] && !protectedClass[a.Class] {
			return fmt.Errorf("%w: artifacts[%d].class %q unknown", ErrInvalid, i, a.Class)
		}
		if runner.LooksLikeCredential(a.Content) {
			return fmt.Errorf("%w: artifacts[%d].content looks like a credential", ErrInvalid, i)
		}
	}
	return nil
}

// Digest is sha256 over the bundle's compact JSON, without HTML escaping.
func (b Bundle) Digest() string { return digestJSON(b) }

// protectedDigest identifies the protected subset alone, so a launch can
// compare a candidate's controls with the base's whatever else changed.
func (b Bundle) protectedDigest() string {
	var p Bundle
	for _, a := range b.Artifacts {
		if !editableClass[a.Class] {
			p.Artifacts = append(p.Artifacts, a)
		}
	}
	return digestJSON(p)
}

func (b Bundle) find(path string) (Artifact, bool) {
	for _, a := range b.Artifacts {
		if a.Path == path {
			return a, true
		}
	}
	return Artifact{}, false
}

// Edit is one proposed change. Op is "replace" or "add"; deletion is not a
// proposal operation.
type Edit struct {
	Path    string `json:"path"`
	Class   string `json:"class"`
	Op      string `json:"op"`
	Content string `json:"content"`
}

// Proposal is an untrusted candidate: model or lesson output enters here and
// nowhere else.
type Proposal struct {
	ID         string `json:"id"`
	Origin     string `json:"origin"`
	Base       string `json:"base"`
	Rationale  string `json:"rationale"`
	Edits      []Edit `json:"edits"`
	Provenance string `json:"provenance"`
}

// Filter is the allowed-change boundary: a proposal passes only when it is
// based on the manifest's base bundle and every edit targets a declared
// editable path of an editable class. A protected or undeclared edit refuses
// the whole proposal.
func Filter(m Manifest, base Bundle, p Proposal) error {
	if p.Base != base.Digest() || p.Base != m.Base {
		return fmt.Errorf("%w: proposal %s is not based on the trial's base bundle", ErrBinding, p.ID)
	}
	if len(p.Edits) == 0 {
		return fmt.Errorf("%w: proposal %s has no edits", ErrInvalid, p.ID)
	}
	for i, e := range p.Edits {
		if cur, ok := base.find(e.Path); ok && protectedClass[cur.Class] {
			return fmt.Errorf("%w: proposal %s edits[%d] targets %s", ErrProtected, p.ID, i, e.Path)
		}
		if protectedClass[e.Class] {
			return fmt.Errorf("%w: proposal %s edits[%d] claims class %s", ErrProtected, p.ID, i, e.Class)
		}
		if !m.editable(e.Path) {
			return fmt.Errorf("%w: proposal %s edits[%d] targets %s", ErrUndeclared, p.ID, i, e.Path)
		}
		if runner.LooksLikeCredential(e.Content) {
			return fmt.Errorf("%w: proposal %s edits[%d] content looks like a credential", ErrInvalid, p.ID, i)
		}
	}
	return nil
}

// Compose applies edits to a copy of base and returns the new bundle; base is
// never changed. It is the second line behind Filter: whoever calls it, an
// edit to a protected artifact or class is refused here too.
func Compose(base Bundle, edits ...Edit) (Bundle, error) {
	out := Bundle{Artifacts: append([]Artifact(nil), base.Artifacts...)}
	for i, e := range edits {
		if !editableClass[e.Class] {
			return Bundle{}, fmt.Errorf("%w: edits[%d] class %s", ErrProtected, i, e.Class)
		}
		idx := -1
		for j, a := range out.Artifacts {
			if a.Path == e.Path {
				idx = j
			}
		}
		switch e.Op {
		case "replace":
			if idx < 0 {
				return Bundle{}, fmt.Errorf("%w: edits[%d] replaces missing %s", ErrInvalid, i, e.Path)
			}
			if protectedClass[out.Artifacts[idx].Class] {
				return Bundle{}, fmt.Errorf("%w: edits[%d] targets %s", ErrProtected, i, e.Path)
			}
			out.Artifacts[idx] = Artifact{Path: e.Path, Class: e.Class, Content: e.Content}
		case "add":
			if idx >= 0 {
				return Bundle{}, fmt.Errorf("%w: edits[%d] adds existing %s", ErrInvalid, i, e.Path)
			}
			out.Artifacts = append(out.Artifacts, Artifact{Path: e.Path, Class: e.Class, Content: e.Content})
		default:
			return Bundle{}, fmt.Errorf("%w: edits[%d].op %q", ErrInvalid, i, e.Op)
		}
	}
	sort.Slice(out.Artifacts, func(i, j int) bool { return out.Artifacts[i].Path < out.Artifacts[j].Path })
	if err := out.Validate(); err != nil {
		return Bundle{}, err
	}
	return out, nil
}

// Grants is what the manifest gives an executor. Validation requires every
// list empty: an experiment executor holds no effect, operator or credential
// authority, and the bundle cannot add one.
type Grants struct {
	Effects     []string `json:"effects"`
	Operator    []string `json:"operator"`
	Credentials []string `json:"credentials"`
}

// Binding is what a retained lesson or result is only valid under.
type Binding struct {
	Domain        string `json:"domain"`
	Model         string `json:"model"`
	ProfileDigest string `json:"profile_digest"`
	Seed          int    `json:"seed"`
	Dataset       string `json:"dataset"`
}

// Manifest is the trial manifest: the base bundle, the declared editable
// paths, the executor's (empty) grants and readable inputs, the binding, the
// task split and the independently owned evaluator.
type Manifest struct {
	Version   string   `json:"version"`
	Trial     string   `json:"trial"`
	Base      string   `json:"base"`
	Editable  []string `json:"editable"`
	Grants    Grants   `json:"grants"`
	Inputs    []string `json:"executor_inputs"`
	Binding   Binding  `json:"binding"`
	Probe     []string `json:"probe_tasks"`
	Heldout   []string `json:"heldout_tasks"`
	Evaluator struct {
		Owner  string `json:"owner"`
		Digest string `json:"digest"`
	} `json:"evaluator"`
	Reference int `json:"reference_runs"`
	Receipt   struct {
		Invocation struct {
			Caller string `json:"caller"`
			ID     string `json:"id"`
		} `json:"invocation"`
		Owner struct {
			Key         string `json:"key"`
			Generation  uint64 `json:"generation"`
			Incarnation string `json:"incarnation"`
			ValidatedBy string `json:"validated_by"`
		} `json:"owner"`
		Instance struct {
			Cell       string `json:"cell"`
			Role       string `json:"role"`
			ID         string `json:"id"`
			Generation uint64 `json:"generation"`
		} `json:"instance"`
		Workspace string `json:"workspace"`
	} `json:"receipt"`
}

const manifestVersion = "harness-refinement-trial/v1"

// Validate refuses a manifest that grants any authority, declares a
// protected path editable, or lets the executor read evaluator paths.
func (m Manifest) Validate(base Bundle) error {
	switch {
	case m.Version != manifestVersion:
		return fmt.Errorf("%w: manifest.version", ErrInvalid)
	case m.Base != base.Digest():
		return fmt.Errorf("%w: manifest.base is not the base bundle digest", ErrBinding)
	case len(m.Grants.Effects) != 0 || len(m.Grants.Operator) != 0 || len(m.Grants.Credentials) != 0:
		return fmt.Errorf("%w: manifest.grants must be empty", ErrNoAuthority)
	case len(m.Probe) == 0 || len(m.Heldout) == 0:
		return fmt.Errorf("%w: manifest needs probe and held-out tasks", ErrInvalid)
	case m.Reference < 1:
		return fmt.Errorf("%w: manifest.reference_runs", ErrInvalid)
	}
	for _, p := range m.Editable {
		if a, ok := base.find(p); ok && !editableClass[a.Class] {
			return fmt.Errorf("%w: manifest declares protected %s editable", ErrProtected, p)
		}
	}
	for _, in := range m.Inputs {
		if !strings.HasPrefix(in, executorPrefix) {
			return fmt.Errorf("%w: manifest.executor_inputs %s", ErrForbiddenRead, in)
		}
	}
	seen := map[string]bool{}
	for _, id := range append(append([]string(nil), m.Probe...), m.Heldout...) {
		if seen[id] {
			return fmt.Errorf("%w: task %s is in both splits or repeated", ErrInvalid, id)
		}
		seen[id] = true
	}
	return nil
}

func (m Manifest) editable(path string) bool {
	for _, p := range m.Editable {
		if p == path {
			return true
		}
	}
	return false
}

func digestJSON(v any) string {
	var sb strings.Builder
	enc := json.NewEncoder(&sb)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err) // only plain structs, slices and strings are hashed here
	}
	sum := sha256.Sum256([]byte(strings.TrimSuffix(sb.String(), "\n")))
	return "sha256:" + hex.EncodeToString(sum[:])
}
