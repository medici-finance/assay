package perfrec

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"maps"
	"reflect"
	"regexp"
	"strings"
)

const (
	MaxV4LineBytes  = 1 << 20
	maxV4Extensions = 8
	maxV4Depth      = 32
)

var extensionName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// V4Data says which optional parts a perf-v4 line carried. The parts themselves are normalised into Record.V3.
type V4Data struct {
	Process, Attribution, Requests, Query bool
	// Unsupported counts parts this build cannot read; Fingerprint then keeps two such lines apart.
	Unsupported int
	Fingerprint string
}

type v4Core struct {
	Schema       string          `json:"schema"`
	TS           string          `json:"ts"`
	Tool         string          `json:"tool"`
	Verb         string          `json:"verb"`
	Role         string          `json:"role"`
	Boundary     string          `json:"boundary"`
	WallMs       int64           `json:"wallMs"`
	CPU          string          `json:"cpu"`
	CPUMs        *int64          `json:"cpuMs,omitempty"`
	Exit         int             `json:"exit"`
	Result       string          `json:"result"`
	SourceSHA    string          `json:"sourceSHA"`
	Install      string          `json:"install"`
	Profile      Profile         `json:"profile"`
	Kind         ObservationKind `json:"observationKind"`
	InvocationID string          `json:"invocationId"`
	Extensions   map[string]any  `json:"extensions"`
}

type v4Attribution struct {
	SessionID          string                    `json:"sessionId,omitempty"`
	AgentID            string                    `json:"agentId,omitempty"`
	ParentAgentID      string                    `json:"parentAgentId,omitempty"`
	ParentInvocationID string                    `json:"parentInvocationId,omitempty"`
	DeskRole           string                    `json:"deskRole,omitempty"`
	Role               string                    `json:"role,omitempty"`
	Work               []WorkRef                 `json:"work,omitempty"`
	Coverage           map[ContextField]Coverage `json:"coverage"`
}

type v4Requests struct {
	Requests        []RequestStats `json:"requests"`
	RequestDrops    int64          `json:"requestDrops"`
	RequestCoverage Coverage       `json:"requestCoverage"`
}

type v4Process struct {
	Phases       []PhaseStat       `json:"phases"`
	PhaseOverlap bool              `json:"phaseOverlap"`
	Counters     map[Counter]int64 `json:"counters"`
	Unavailable  []Counter         `json:"unavailable"`
}

type v4Query struct {
	Query *QueryObservation `json:"query,omitempty"`
}

func decodeV4(line []byte) (Record, error) {
	d := json.NewDecoder(bytes.NewReader(line))
	d.UseNumber()
	x, ok := boundedJSON(d, 0)
	m, isObject := x.(map[string]any)
	if _, err := d.Token(); !ok || !isObject || err != io.EOF || len(line)+1 >= MaxV4LineBytes {
		return Record{}, ErrInvalid
	}
	extensions, ok := m["extensions"].(map[string]any)
	core := maps.Clone(m)
	core["extensions"] = map[string]any{}
	var w v4Core
	if !ok || len(extensions) > maxV4Extensions || !typed(core, &w) || !IDValid(w.Install) {
		return Record{}, ErrInvalid
	}
	var (
		has V4Data
		p   v4Process
		a   v4Attribution
		q   v4Requests
		qu  v4Query
	)
	for name, x := range extensions {
		ext, _ := x.(map[string]any)
		num, _ := ext["version"].(json.Number)
		version, err := num.Int64()
		data, isObject := ext["data"].(map[string]any)
		if !extensionName.MatchString(name) || len(ext) != 2 || err != nil || version < 1 || version > 2147483647 || !isObject {
			return Record{}, ErrInvalid
		}
		part, known := map[string]struct {
			has *bool
			out any
		}{"process": {&has.Process, &p}, "attribution": {&has.Attribution, &a}, "requests": {&has.Requests, &q},
			"query": {&has.Query, &qu}}[name]
		if version != 1 || !known {
			has.Unsupported++
			continue
		}
		if *part.has = typed(data, part.out); !*part.has {
			return Record{}, ErrInvalid
		}
	}
	if has.Unsupported > 0 {
		canonical, _ := json.Marshal(m)
		sum := sha256.Sum256(canonical)
		has.Fingerprint = hex.EncodeToString(sum[:])
	}
	if !has.Attribution {
		a.Coverage = uniformCoverage(CoverageMissing)
		if w.Profile == ProfileTool {
			a.Coverage = uniformCoverage(CoverageUnsupported)
		}
	}
	if !has.Requests {
		q = v4Requests{Requests: []RequestStats{}, RequestCoverage: CoverageMissing}
	}
	r := Record{Schema: SchemaV4, TS: w.TS, Tool: w.Tool, Verb: w.Verb, Role: a.Role, Boundary: w.Boundary, WallMs: w.WallMs,
		CPU: w.CPU, CPUMs: w.CPUMs, Exit: w.Exit, Result: w.Result, SourceSHA: w.SourceSHA, Install: w.Install,
		Phases: p.Phases, PhaseOverlap: p.PhaseOverlap, Counters: p.Counters, Unavailable: p.Unavailable, V4: &has,
		V3: &V3Data{Profile: w.Profile, Kind: w.Kind, Requests: q.Requests, RequestDrops: q.RequestDrops,
			RequestCoverage: q.RequestCoverage, Query: qu.Query,
			Attribution: Attribution{w.InvocationID, a.SessionID, a.AgentID, a.ParentAgentID, a.ParentInvocationID, a.DeskRole,
				a.Role, a.Work, a.Coverage}}}
	if r.Role == "" {
		r.Role = RoleNone
	}
	if !has.Process {
		r.Phases, r.Counters, r.Unavailable = []PhaseStat{}, map[Counter]int64{}, Counters
	}
	if w.Role != r.Role && (has.Attribution || w.Profile == ProfileTool || !roleValid(w.Role)) ||
		w.Profile == ProfileTool && has.Attribution || !validV3(r) || !validInterval(r) {
		return Record{}, ErrInvalid
	}
	r.Role = w.Role
	return r, nil
}

// boundedJSON reads one value, refusing duplicate keys and deep nesting.
func boundedJSON(d *json.Decoder, depth int) (any, bool) {
	t, err := d.Token()
	delim, nested := t.(json.Delim)
	if err != nil || !nested {
		return t, err == nil
	}
	if depth >= maxV4Depth {
		return nil, false
	}
	object, list := map[string]any{}, []any{}
	for d.More() {
		var key string
		if delim == '{' {
			k, err := d.Token()
			key, _ = k.(string)
			if _, dup := object[key]; err != nil || dup {
				return nil, false
			}
		}
		x, ok := boundedJSON(d, depth+1)
		if !ok {
			return nil, false
		}
		object[key] = x
		list = append(list, x)
	}
	if _, err := d.Token(); err != nil {
		return nil, false
	}
	if delim == '{' {
		return object, true
	}
	return list, true
}

// typed decodes x into out when it has exactly out's fields: no unknown, missing, null or differently-cased key.
func typed(x any, out any) bool {
	b, err := json.Marshal(x)
	return err == nil && exactShape(x, reflect.TypeOf(out)) && strictJSON(b, out)
}

func exactShape(x any, t reflect.Type) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	m, isObject := x.(map[string]any)
	list, isList := x.([]any)
	switch t.Kind() {
	case reflect.Struct:
		fields := map[string]reflect.Type{}
		for f := range t.Fields() {
			name, option, _ := strings.Cut(f.Tag.Get("json"), ",")
			fields[name] = f.Type
			if _, ok := m[name]; !ok && option != "omitempty" {
				return false
			}
		}
		for k, v := range m {
			if ft, ok := fields[k]; !ok || !exactShape(v, ft) {
				return false
			}
		}
		return isObject
	case reflect.Map:
		for _, v := range m {
			if !exactShape(v, t.Elem()) {
				return false
			}
		}
		return isObject
	case reflect.Slice, reflect.Array:
		for _, v := range list {
			if !exactShape(v, t.Elem()) {
				return false
			}
		}
		return isList && (t.Kind() == reflect.Slice || len(list) == t.Len())
	}
	return x != nil
}
