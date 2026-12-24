package reviewflow

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	observationSchema    = "review-observation-v1"
	observationEvaluator = "reviewflow-v1"
)

type Repository struct {
	Provider   string `json:"provider"`
	Host       string `json:"host"`
	Repository string `json:"repository"`
}

func (r Repository) String() string { return r.Provider + "://" + r.Host + "/" + r.Repository }

type ChangeIdentity struct {
	Repository Repository `json:"repository"`
	Number     int        `json:"number"`
	Head       string     `json:"head"`
	Base       string     `json:"base"`
	BaseUsed   bool       `json:"baseUsed"`
}

func (id ChangeIdentity) String() string { return fmt.Sprintf("%s#%d", id.Repository, id.Number) }

type CollectionInterval struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type InputProvenance struct {
	Source     string    `json:"source"`
	Version    string    `json:"version"`
	Revision   string    `json:"revision"`
	ObservedAt time.Time `json:"observedAt"`
	Freshness  string    `json:"freshness"`
	Complete   bool      `json:"complete"`
}

type PopulationCoverage struct {
	Repository Repository      `json:"repository"`
	Input      InputProvenance `json:"input"`
	Count      int             `json:"count"`
}

type Applicability struct {
	Head    string `json:"head"`
	Base    string `json:"base"`
	Body    string `json:"body"`
	Reviews string `json:"reviews"`
	Checks  string `json:"checks"`
}

type ReviewInputs struct {
	Subject    InputProvenance `json:"subject"`
	Body       InputProvenance `json:"body"`
	Reviews    InputProvenance `json:"reviews"`
	Checks     InputProvenance `json:"checks"`
	Enrichment InputProvenance `json:"enrichment"`
}

type LaneConclusion struct {
	Name      string        `json:"name"`
	State     string        `json:"state"`
	AppliesTo Applicability `json:"appliesTo"`
}

type ObservedChange struct {
	Lanes     []LaneConclusion    `json:"lanes"`
	Identity  ChangeIdentity      `json:"identity"`
	Inputs    ReviewInputs        `json:"inputs"`
	AppliesTo Applicability       `json:"appliesTo"`
	Facts     ClassificationFacts `json:"facts"`
	Score     int                 `json:"score"`
}

type ObservationInputs struct {
	Evaluator       string               `json:"evaluator"`
	Policy          string               `json:"policy"`
	ReviewerDisplay string               `json:"reviewerDisplay"`
	Requested       []Repository         `json:"requested"`
	Admitted        []Repository         `json:"admitted"`
	Collection      CollectionInterval   `json:"collection"`
	Population      []PopulationCoverage `json:"population"`
	Changes         []ObservedChange     `json:"changes"`
}

// ObservationPolicy is what the caller asks of an observation: made under this policy, nothing older than Oldest.
type ObservationPolicy struct {
	Now    time.Time
	Oldest time.Time
	Policy string
}

type ReviewLane struct {
	Name      string `json:"name"`
	Required  bool   `json:"required"`
	Satisfied bool   `json:"satisfied"`
}

type ObservationRow struct {
	Identity    ChangeIdentity `json:"identity"`
	AppliesTo   Applicability  `json:"appliesTo"`
	Title       string         `json:"title"`
	Action      string         `json:"action"`
	Disposition string         `json:"disposition"`
	Note        string         `json:"note"`
	Score       int            `json:"score"`
	Rank        int            `json:"rank"`
	Lanes       []ReviewLane   `json:"lanes"`
	Holds       []string       `json:"holds"`
}

type ObservationDepths struct {
	Cutoff       time.Time      `json:"cutoff"`
	Total        int            `json:"total"`
	Actions      map[string]int `json:"actions"`
	Dispositions map[string]int `json:"dispositions"`
}

type ObservationResult struct {
	Rows   []ObservationRow  `json:"rows"`
	Depths ObservationDepths `json:"depths"`
}

// Observation is a frozen reading of every open change in scope, with what followed from it.
type Observation struct {
	Schema string            `json:"schema"`
	Inputs ObservationInputs `json:"inputs"`
	Result ObservationResult `json:"result"`
}

func partial(detail string) error { return &InputError{Kind: "partial", Detail: detail} }
func stale(detail string) error   { return &InputError{Kind: "stale", Detail: detail} }

func blank(s ...string) bool {
	return slices.ContainsFunc(s, func(s string) bool { return strings.TrimSpace(s) == "" })
}

var (
	fullObjectID = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
	providerID   = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	hostID       = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$`)
	repoID       = regexp.MustCompile(`^[a-z0-9_.-]+(?:/[a-z0-9_.-]+)+$`)
)

func (r Repository) canonical() bool {
	parts := strings.Split(r.Repository, "/")
	return providerID.MatchString(r.Provider) && hostID.MatchString(r.Host) && repoID.MatchString(r.Repository) &&
		!slices.Contains(parts, ".") && !slices.Contains(parts, "..") && !strings.Contains(r.Host, "..")
}

func (p InputProvenance) check(interval CollectionInterval, policy ObservationPolicy) error {
	switch {
	case blank(p.Source, p.Version, p.Revision) || p.ObservedAt.IsZero():
		return invalid("input provenance is missing source/version/revision/time", nil)
	case p.ObservedAt.After(interval.End):
		return invalid("input was observed after the collection ended", nil)
	case p.Freshness != "fresh" && p.Freshness != "stale" && p.Freshness != "unknown":
		return invalid("unknown freshness value", nil)
	case !p.Complete:
		return partial("input enumeration is incomplete")
	case p.Freshness != "fresh" || p.ObservedAt.Before(policy.Oldest):
		return stale("input freshness does not satisfy the caller cutoff")
	}
	return nil
}

func (in ObservationInputs) check(policy ObservationPolicy) error {
	c := in.Collection
	switch {
	case policy.Now.IsZero() || policy.Oldest.IsZero() || policy.Oldest.After(policy.Now) || blank(policy.Policy):
		return invalid("explicit now, oldest cutoff and policy revision are required", nil)
	case in.Evaluator != observationEvaluator || in.Policy != policy.Policy || blank(in.ReviewerDisplay):
		return invalid("unsupported evaluator or policy revision, or missing reviewer display", nil)
	case c.Start.IsZero() || c.End.IsZero() || c.Start.After(c.End) || c.End.After(policy.Now):
		return invalid("invalid collection interval", nil)
	case c.Start.Before(policy.Oldest):
		return stale("collection began before the caller cutoff")
	case len(in.Requested) == 0 || len(in.Admitted) == 0:
		return partial("requested and admitted scope must be nonempty")
	}
	requested, admitted := map[Repository]bool{}, map[Repository]bool{}
	for _, r := range in.Requested {
		if !r.canonical() || requested[r] {
			return invalid("noncanonical or duplicate requested repository", nil)
		}
		requested[r] = true
	}
	for _, r := range in.Admitted {
		if !r.canonical() || admitted[r] || !requested[r] {
			return invalid("duplicate, noncanonical or unrequested admitted repository", nil)
		}
		admitted[r] = true
	}
	if len(requested) != len(admitted) {
		return partial("requested scope was not fully admitted")
	}
	population := map[Repository]int{}
	for _, p := range in.Population {
		if !admitted[p.Repository] || p.Count < 0 {
			return invalid("invalid population coverage", nil)
		}
		if _, ok := population[p.Repository]; ok {
			return invalid("duplicate population coverage", nil)
		}
		if err := p.Input.check(c, policy); err != nil {
			return err
		}
		population[p.Repository] = p.Count
	}
	if len(population) != len(admitted) {
		return partial("missing population coverage")
	}
	if in.Changes == nil {
		return partial("missing change population; an empty array is required for measured zero")
	}
	seen := map[string]bool{}
	for _, v := range in.Changes {
		id := v.Identity
		if !admitted[id.Repository] || id.Number < 1 || !fullObjectID.MatchString(id.Head) ||
			id.BaseUsed && !fullObjectID.MatchString(id.Base) || !id.BaseUsed && id.Base != "" {
			return invalid("invalid or out-of-scope change identity", nil)
		}
		if seen[id.String()] {
			return invalid("duplicate change in interval observation", nil)
		}
		seen[id.String()] = true
		population[id.Repository]--
		for _, p := range []InputProvenance{v.Inputs.Subject, v.Inputs.Body, v.Inputs.Reviews, v.Inputs.Checks, v.Inputs.Enrichment} {
			if err := p.check(c, policy); err != nil {
				return err
			}
		}
		if err := v.check(); err != nil {
			return err
		}
	}
	for _, missing := range population {
		if missing != 0 {
			return partial("population count does not match the full change set")
		}
	}
	return nil
}

func (v ObservedChange) check() error {
	id := v.Identity
	want := Applicability{Head: id.Head, Base: id.Base, Body: v.Inputs.Body.Revision, Reviews: v.Inputs.Reviews.Revision, Checks: v.Inputs.Checks.Revision}
	if v.AppliesTo != want {
		return stale("classification applicability differs from the observed subject/body/reviews/checks")
	}
	if len(v.Lanes) != 2 {
		return invalid("both independent review lanes must be explicit", nil)
	}
	for i, l := range v.Lanes {
		switch {
		case l.Name != "correctness" && l.Name != "security" || i > 0 && l.Name == v.Lanes[0].Name:
			return invalid("unknown or duplicate review lane", nil)
		case !slices.Contains([]string{"approved", "blocked", "missing", "stale", "unknown"}, l.State):
			return invalid("invalid lane state", nil)
		case l.AppliesTo != want:
			return stale("independent lane applicability differs from observed inputs")
		case l.Name == "security" && (l.State == "approved") != v.Facts.Reviews.SecurityPass:
			return invalid("security lane contradicts resolved security fact", nil)
		}
	}
	rs, reviewed := v.Facts.Reviews, v.Inputs.Reviews.ObservedAt
	switch {
	case v.Facts.Change.Labels == nil || v.Facts.Change.Checks == nil:
		return invalid("labels and checks require explicit arrays, including measured empty", nil)
	case !slices.Contains([]string{"", ZeroCINeverRan, ZeroCIUnverified, ZeroCINoChecks}, v.Facts.ZeroCI):
		return invalid("unknown zero-CI resolution", nil)
	case rs.AtHead != (rs.Ever && SameHead(rs.LastSHA, id.Head)),
		!rs.Ever && rs.LastSHA != "",
		rs.AtHead && !rs.Approved && !rs.Blocking,
		rs.Approved && (!rs.AtHead || rs.Blocking),
		rs.Blocking && !rs.AtHead,
		rs.SuspectNoOp && !rs.Blocking,
		rs.BodyEditReverified && (!rs.Approved || rs.SuspectNoOp):
		return invalid("contradictory resolved review facts", nil)
	case rs.Ever && !fullObjectID.MatchString(rs.LastSHA):
		return invalid("resolved review lacks a full revision", nil)
	case rs.ApprovedAt.After(reviewed) || rs.LastReviewAt.After(reviewed):
		return invalid("review verdict postdates its observation", nil)
	}
	return nil
}

// result works out rows and depths from checked inputs.
func (in ObservationInputs) result() (ObservationResult, error) {
	rows := []ObservationRow{}
	depths := ObservationDepths{Cutoff: in.Collection.End, Total: len(in.Changes), Actions: map[string]int{}, Dispositions: map[string]int{}}
	for _, v := range in.Changes {
		action, note := v.Facts.Classify(in.ReviewerDisplay)
		if v.Facts.Reviews.BodyEditReverified {
			note += " — same-head APPROVE accepted under the documented body-edit re-verification class " +
				"(deskflip re-verifies it at the gate)"
		}
		rule, err := LookupAction(action)
		if err != nil {
			return ObservationResult{}, err
		}
		holds := []string{}
		if rule.Verb == "" {
			holds = append(holds, rule.Why)
		}
		correct := slices.ContainsFunc(v.Lanes, func(l LaneConclusion) bool { return l.Name == "correctness" && l.State == "approved" })
		rows = append(rows, ObservationRow{Identity: v.Identity, AppliesTo: v.AppliesTo, Title: v.Facts.Change.Title, Action: action,
			Disposition: rule.Disposition.String(), Note: note, Score: v.Score, Holds: holds, Lanes: []ReviewLane{
				{Name: "correctness", Required: true, Satisfied: correct},
				{Name: "security", Required: v.Facts.RiskClassed, Satisfied: v.Facts.Reviews.SecurityPass}}})
		depths.Actions[action]++
		depths.Dispositions[rule.Disposition.String()]++
	}
	slices.SortFunc(rows, func(a, b ObservationRow) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), strings.Compare(a.Identity.String(), b.Identity.String()))
	})
	for i := range rows {
		rows[i].Rank = i + 1
	}
	return ObservationResult{Rows: rows, Depths: depths}, nil
}

// Check refuses an observation that policy does not allow or whose result its own inputs do not give.
func (o Observation) Check(policy ObservationPolicy) error {
	_, err := o.board(policy)
	return err
}

// board turns an observation into a board, once its result has been worked out again and found the same.
func (o Observation) board(policy ObservationPolicy) (*Board, error) {
	if o.Schema != observationSchema {
		return nil, invalid("unsupported review observation schema", nil)
	}
	if err := o.Inputs.check(policy); err != nil {
		return nil, err
	}
	again, err := o.Inputs.result()
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(o.Result, again) {
		return nil, invalid("observation rows/depths contradict the full input population", nil)
	}
	b := &Board{}
	for _, r := range again.Rows {
		rule, _ := LookupAction(r.Action)
		id := r.Identity
		b.Rows = append(b.Rows, Row{Provider: id.Repository.Provider, Host: id.Repository.Host, Repo: id.Repository.Repository, Number: id.Number,
			Head: id.Head, Title: r.Title, Action: r.Action, RiskClassed: r.Lanes[1].Required, Score: r.Score, Rule: rule})
	}
	return b, nil
}

// DecodeObservation reads an observation in which every field is present, known, given once and not null.
func DecodeObservation(data []byte) (o Observation, err error) {
	d := json.NewDecoder(bytes.NewReader(data))
	value, err := readValue(d)
	if err != nil {
		return o, invalid("invalid observation JSON", err)
	}
	if _, err := d.Token(); err != io.EOF {
		return o, invalid("trailing observation JSON", err)
	}
	if err := requireShape(value, reflect.TypeFor[Observation](), "observation"); err != nil {
		return o, invalid("invalid observation shape", err)
	}
	d = json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&o); err != nil {
		return o, invalid("invalid observation fields", err)
	}
	if o.Schema != observationSchema {
		return o, invalid("unsupported review observation schema", nil)
	}
	return o, nil
}

func readValue(d *json.Decoder) (any, error) {
	token, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch token {
	case json.Delim('{'):
		out := map[string]any{}
		for d.More() {
			token, err := d.Token()
			if err != nil {
				return nil, err
			}
			key, ok := token.(string)
			if !ok {
				return nil, errors.New("object key is not a string")
			}
			if _, ok := out[key]; ok {
				return nil, fmt.Errorf("duplicate field %q", key)
			}
			if out[key], err = readValue(d); err != nil {
				return nil, err
			}
		}
		_, err := d.Token()
		return out, err
	case json.Delim('['):
		out := []any{}
		for d.More() {
			v, err := readValue(d)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		_, err := d.Token()
		return out, err
	}
	return token, nil
}

func optionalField(t reflect.Type, name string) bool {
	return t == reflect.TypeFor[ChangeFact]() && name == "Mergeable" ||
		t == reflect.TypeFor[ClassificationFacts]() && name == "declarationHold"
}

func requireShape(v any, t reflect.Type, path string) error {
	if v == nil {
		return fmt.Errorf("%s must not be null", path)
	}
	if t == reflect.TypeFor[time.Time]() {
		return nil
	}
	obj, isObject := v.(map[string]any)
	switch kind := t.Kind(); {
	case (kind == reflect.Struct || kind == reflect.Map) && !isObject:
		return fmt.Errorf("%s must be an object", path)
	case kind == reflect.Struct:
		fields := map[string]bool{}
		for f := range t.Fields() {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			name = cmp.Or(name, f.Name)
			fields[name] = true
			item, ok := obj[name]
			if !ok && optionalField(t, name) {
				continue
			}
			if !ok {
				return fmt.Errorf("%s.%s is required", path, name)
			}
			if err := requireShape(item, f.Type, path+"."+name); err != nil {
				return err
			}
		}
		for name := range obj {
			if !fields[name] {
				return fmt.Errorf("%s.%s is unknown", path, name)
			}
		}
	case kind == reflect.Map:
		for k, item := range obj {
			if err := requireShape(item, t.Elem(), path+"."+k); err != nil {
				return err
			}
		}
	case kind == reflect.Slice:
		items, ok := v.([]any)
		if !ok {
			return fmt.Errorf("%s must be an array", path)
		}
		for _, item := range items {
			if err := requireShape(item, t.Elem(), path+"[]"); err != nil {
				return err
			}
		}
	}
	return nil
}
