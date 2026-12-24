// Package readercaps lets a record say what its reader must understand, and refuses a reader that does not.
package readers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/strict"
)

const (
	advertisementSchema = "reader-capabilities-v1"
	RequirementsSchema  = "reader-requirements-v1"
)

// Operation is something a reader can do, with the schemas and meanings it knows for it.
type Operation struct {
	Operation string   `json:"operation"`
	Schemas   []string `json:"schemas"`
	Semantics []string `json:"semantics"`
}

type Advertisement struct {
	Schema     string      `json:"schema"`
	Provider   string      `json:"provider"`
	Version    string      `json:"version"`
	Operations []Operation `json:"operations"`
}

func NewAdvertisement(provider, version string, ops ...Operation) Advertisement {
	return Advertisement{advertisementSchema, provider, version, ops}
}

type Requirements struct {
	Schema   string      `json:"schema"`
	Required []Operation `json:"required"`
}

func Require(ops ...Operation) Requirements { return Requirements{RequirementsSchema, ops} }

type State string

const (
	Supported     State = "supported"
	Unsupported   State = "unsupported"
	CouldNotCheck State = "could-not-check"
)

type Result struct {
	State  State  `json:"state"`
	Reason string `json:"reason,omitempty"`
}

func couldNotCheck(err error) Result { return Result{CouldNotCheck, Diagnostic(err.Error())} }

func filled(s string) bool { return s != "" && strings.TrimSpace(s) == s }

func validate(ops []Operation) error {
	if ops == nil {
		return errors.New("operation list must be explicit")
	}
	seen := map[string]bool{}
	for _, op := range ops {
		if !filled(op.Operation) || seen[op.Operation] || op.Schemas == nil || op.Semantics == nil {
			return fmt.Errorf("invalid or duplicate operation %q", op.Operation)
		}
		seen[op.Operation] = true
		for _, list := range [][]string{op.Schemas, op.Semantics} {
			for i, feature := range list {
				if !filled(feature) || slices.Contains(list[:i], feature) {
					return fmt.Errorf("invalid or duplicate feature %q", feature)
				}
			}
		}
	}
	return nil
}

func (a Advertisement) Validate() error {
	if a.Schema != advertisementSchema || !filled(a.Provider) || !filled(a.Version) {
		return errors.New("unknown advertisement schema or missing provider/version")
	}
	return validate(a.Operations)
}

func (r Requirements) Validate() error {
	if r.Schema != RequirementsSchema {
		return fmt.Errorf("unknown requirements schema %q", r.Schema)
	}
	return validate(r.Required)
}

// decode reads exactly one JSON value whose keys are lower-case letters, known, and not repeated.
func decode(raw []byte, target interface{ Validate() error }) error {
	check := json.NewDecoder(bytes.NewReader(raw))
	if err := checkKeys(check); err != nil {
		return err
	}
	if _, err := check.Token(); err != io.EOF {
		return errors.New("expected exactly one JSON envelope")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return strict.Named(err, strings.NewReplacer("readers.", "readercaps."))
	}
	return target.Validate()
}

func checkKeys(d *json.Decoder) error {
	t, err := d.Token()
	if err != nil {
		return err
	}
	open, nested := t.(json.Delim)
	if !nested {
		return nil
	}
	seen := map[string]bool{}
	for d.More() {
		if open == '{' {
			key, err := d.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok || seen[name] {
				return fmt.Errorf("duplicate or invalid JSON key %q", key)
			}
			if name == "" || strings.Trim(name, "abcdefghijklmnopqrstuvwxyz") != "" {
				return fmt.Errorf("noncanonical JSON key %q", name)
			}
			seen[name] = true
		}
		if err := checkKeys(d); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}

func DecodeAdvertisement(raw []byte) (a Advertisement, err error) {
	err = decode(raw, &a)
	return a, err
}

func DecodeRequirements(raw []byte) (r Requirements, err error) {
	err = decode(raw, &r)
	return r, err
}

// How a peer's advertisement was come by; only a current one counts.
const (
	Current    = "current"
	Missing    = "missing"
	Unreadable = "unreadable"
	Malformed  = "malformed"
	Stale      = "stale"
)

type Observation struct {
	State         string
	Advertisement Advertisement
}

// AssessObserved is Assess for an advertisement read from somewhere.
func AssessObserved(need Requirements, peer Observation) Result {
	if peer.State != Current && need.Validate() == nil && len(need.Required) > 0 {
		return couldNotCheck(errors.New("peer advertisement is not current: " + peer.State))
	}
	return Assess(need, peer.Advertisement)
}

// Assess says whether a reader that advertises have may read what asks for need.
func Assess(need Requirements, have Advertisement) Result {
	if err := need.Validate(); err != nil {
		return couldNotCheck(err)
	}
	if len(need.Required) == 0 {
		return Result{State: Supported}
	}
	if err := have.Validate(); err != nil {
		return couldNotCheck(err)
	}
	for _, op := range need.Required {
		i := slices.IndexFunc(have.Operations, func(o Operation) bool { return o.Operation == op.Operation })
		if i < 0 {
			return Result{Unsupported, Diagnostic("unsupported required operation: " + op.Operation)}
		}
		known := have.Operations[i]
		for _, pair := range [][2][]string{{op.Schemas, known.Schemas}, {op.Semantics, known.Semantics}} {
			for _, feature := range pair[0] {
				if !slices.Contains(pair[1], feature) {
					return Result{Unsupported, Diagnostic("unsupported required feature for " + op.Operation + ": " + feature)}
				}
			}
		}
	}
	return Result{State: Supported}
}

// Diagnostic keeps a message to one bounded line of printable ASCII.
func Diagnostic(raw string) string {
	const cut, limit = "... [truncated]", 2048
	var out strings.Builder
	for _, r := range raw {
		part := string(r)
		if r < 0x20 || r > 0x7e {
			part = strings.Trim(fmt.Sprintf("%+q", r), "'")
		}
		if out.Len()+len(part) > limit-len(cut) {
			return out.String() + cut
		}
		out.WriteString(part)
	}
	return out.String()
}

// DecodeAnyAdvertisement also takes the answer of --version --json, which holds one.
func DecodeAnyAdvertisement(raw []byte) (Advertisement, error) {
	a, err := DecodeAdvertisement(raw)
	if err == nil {
		return a, nil
	}
	var answer struct {
		Reads json.RawMessage `json:"readerCapabilities"`
	}
	if json.Unmarshal(raw, &answer) != nil || len(answer.Reads) == 0 {
		return Advertisement{}, err
	}
	return DecodeAdvertisement(answer.Reads)
}
