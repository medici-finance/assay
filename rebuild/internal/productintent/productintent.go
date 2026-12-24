// Package productintent reads the product-intent extension of a requirement: which direction and targets were decided.
package productintent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

const Schema = "product-intent-v1"

type Subject struct {
	Repository  string `json:"repository"`
	Requirement string `json:"requirement"`
}

type Reference struct {
	Repository string `json:"repository"`
	Kind       string `json:"kind"`
	ID         string `json:"id"`
	Revision   string `json:"revision"`
}

type Direction struct {
	Revision  string    `json:"revision"`
	Rationale string    `json:"rationale"`
	Owner     string    `json:"owner"`
	Decision  Reference `json:"decision"`
}

type Target struct {
	Revision          string    `json:"revision"`
	DirectionRevision string    `json:"direction-revision"`
	Condition         string    `json:"condition"`
	Measure           string    `json:"measure"`
	Unit              string    `json:"unit"`
	Window            string    `json:"window"`
	Confidence        string    `json:"confidence"`
	Basis             string    `json:"basis"`
	Decision          Reference `json:"decision"`
	Approved          *bool     `json:"approved,omitempty"`
}

type Observation struct {
	TargetRevision string    `json:"target-revision"`
	Assessment     Reference `json:"assessment"`
	Source         string    `json:"source"`
	AttributedTo   string    `json:"attributed-to"`
	Date           string    `json:"date"`
	Window         string    `json:"window"`
	Confidence     string    `json:"confidence"`
	Limitations    string    `json:"limitations"`
}

type Record struct {
	Schema                string        `json:"schema"`
	Mandatory             bool          `json:"mandatory,omitempty"`
	Subject               Subject       `json:"subject"`
	Kind                  string        `json:"kind"`
	Owner                 string        `json:"owner"`
	Status                string        `json:"status"`
	Directions            []Direction   `json:"directions"`
	Targets               []Target      `json:"targets"`
	Observed              []Observation `json:"observed,omitempty"`
	OperationalReferences []Reference   `json:"operational-references,omitempty"`
}

// Document is an extension of any version. Record is nil when this reader does not know the version.
type Document struct {
	Version   string
	Mandatory bool
	Record    *Record
}

// Read takes the extension as a YAML reader leaves it.
func Read(extension any) (d Document, err error) {
	if extension == nil {
		return d, errors.New("product-intent: expected an extension object")
	}
	data, err := json.Marshal(extension)
	if err != nil {
		return d, fmt.Errorf("product-intent: %w", err)
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(data, &envelope); err != nil {
		return d, err
	}
	if err := json.Unmarshal(envelope["schema"], &d.Version); err != nil {
		return Document{}, errors.New("product-intent: schema must be a string")
	}
	if raw, ok := envelope["mandatory"]; ok {
		if string(raw) == "null" {
			return Document{}, errors.New("product-intent: mandatory must be a boolean")
		}
		if err := json.Unmarshal(raw, &d.Mandatory); err != nil {
			return Document{}, err
		}
	}
	if d.Version == "" {
		return Document{}, errors.New("product-intent: schema is required")
	}
	if d.Version != Schema {
		return d, nil
	}
	var tree any
	if err := json.Unmarshal(data, &tree); err != nil {
		return Document{}, err
	}
	if hasNull(tree) {
		return Document{}, errors.New("product-intent: null is not a record value")
	}
	if name := unknownField(tree, reflect.TypeFor[Record]()); name != nil {
		return Document{}, fmt.Errorf("product-intent: unknown field %q", *name)
	}
	r := &Record{}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(r); err != nil {
		return Document{}, fmt.Errorf("product-intent: %w", err)
	}
	if field := r.fault(); field != "" {
		return Document{}, fmt.Errorf("product-intent: invalid or missing %s", field)
	}
	d.Record = r
	return d, nil
}

func hasNull(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case []any:
		return slices.ContainsFunc(v, hasNull)
	case map[string]any:
		for _, item := range v {
			if hasNull(item) {
				return true
			}
		}
	}
	return false
}

// unknownField finds a key that is not a field's name to the letter; the decoder itself would allow another case.
func unknownField(v any, t reflect.Type) *string {
	switch v := v.(type) {
	case []any:
		for _, item := range v {
			if t.Kind() == reflect.Slice {
				if name := unknownField(item, t.Elem()); name != nil {
					return name
				}
			}
		}
	case map[string]any:
		if t.Kind() != reflect.Struct {
			return nil
		}
		fields := map[string]reflect.Type{}
		for f := range t.Fields() {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			fields[name] = f.Type
		}
		for key, item := range v {
			field, ok := fields[key]
			if !ok {
				return &key
			}
			if name := unknownField(item, field); name != nil {
				return name
			}
		}
	}
	return nil
}

var (
	nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	repoRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*/[a-z0-9][a-z0-9._-]*$`)
	reqRe  = regexp.MustCompile(`^REQ-[a-z0-9][a-z0-9-]{8,18}[a-z0-9]$`)
	dateRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

func stated(texts ...string) bool {
	return !slices.ContainsFunc(texts, func(s string) bool { return strings.Trim(s, " \t\r\n") == "" })
}

func (r Reference) valid(kinds ...string) bool {
	return repoRe.MatchString(r.Repository) && nameRe.MatchString(r.ID) && nameRe.MatchString(r.Revision) && slices.Contains(kinds, r.Kind)
}

func confident(s string) bool {
	return slices.Contains([]string{"low", "medium", "high", "unknown"}, s)
}

// fault names the first part of the record that is wrong.
func (r *Record) fault() string {
	switch {
	case !repoRe.MatchString(r.Subject.Repository) || !reqRe.MatchString(r.Subject.Requirement):
		return "subject"
	case !slices.Contains([]string{"feature", "capability", "journey"}, r.Kind) || !stated(r.Owner) || r.Status != "active" && r.Status != "withdrawn":
		return "kind, owner or status"
	case len(r.Directions) == 0 || len(r.Targets) == 0:
		return "directions or targets"
	}
	directions, targets := map[string]bool{}, map[string]bool{}
	for _, d := range r.Directions {
		if !nameRe.MatchString(d.Revision) || directions[d.Revision] || !stated(d.Rationale, d.Owner) || !d.Decision.valid("decision") {
			return "direction revision, fields or decision"
		}
		directions[d.Revision] = true
	}
	for _, t := range r.Targets {
		if !nameRe.MatchString(t.Revision) || targets[t.Revision] || !directions[t.DirectionRevision] ||
			!stated(t.Condition, t.Measure, t.Unit, t.Window, t.Basis) || !confident(t.Confidence) || !t.Decision.valid("decision") {
			return "target revision, direction, fields or decision"
		}
		targets[t.Revision] = true
	}
	for _, o := range r.Observed {
		if !targets[o.TargetRevision] || !o.Assessment.valid("assessment") || !stated(o.Source, o.AttributedTo, o.Window, o.Limitations) ||
			!dateRe.MatchString(o.Date) || !confident(o.Confidence) {
			return "observed target, assessment or attribution"
		}
	}
	for _, ref := range r.OperationalReferences {
		if !ref.valid("journey", "operational-workflow", "practice") {
			return "operational reference kind or qualified identity"
		}
	}
	return ""
}
