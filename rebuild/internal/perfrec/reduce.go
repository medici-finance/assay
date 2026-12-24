package perfrec

import (
	"encoding/json"
	"errors"
	"maps"
	"math"
	"slices"
	"strings"
)

type V3Filter struct {
	SessionID, AgentID, DeskRole, Role string
	Work                               *WorkRef
}

func (f V3Filter) Used() bool { return f != V3Filter{} }

func (f V3Filter) matches(v *V3Data) bool {
	d := v.Attribution
	return !f.Used() || v.Profile == ProfileWorkflow &&
		in(f.SessionID, "", d.SessionID) && in(f.AgentID, "", d.AgentID) &&
		in(f.DeskRole, "", d.DeskRole) && in(f.Role, "", d.Role) &&
		(f.Work == nil || slices.ContainsFunc(d.Work, func(w WorkRef) bool {
			w.Primary = f.Work.Primary
			return w == *f.Work
		}))
}

type V3Group struct {
	Key                 string `json:"key"`
	Records             int    `json:"records"`
	SumOwnProcessWallMs int64  `json:"sumOwnProcessWallMs"`
	CPURecords          int    `json:"cpuRecords"`
	SumOwnCPUMs         int64  `json:"sumOwnCpuMs"`
}

type V3RequestStats struct {
	Kind ObservationKind `json:"observationKind"`
	RequestStats
}

type V3Summary struct {
	Records                 int                                 `json:"records"`
	Duplicates              int                                 `json:"duplicates"`
	Conflicts               int                                 `json:"conflicts"`
	Invalid                 int                                 `json:"invalid"`
	Kinds                   map[ObservationKind]int             `json:"observationKinds"`
	Groups                  []V3Group                           `json:"groups"`
	Requests                []V3RequestStats                    `json:"requests"`
	RequestDrops            int64                               `json:"requestDrops"`
	RequestCoverage         map[Coverage]int64                  `json:"requestCoverage"`
	LogicalQueries          int64                               `json:"logicalQueries"`
	ServiceTransports       int64                               `json:"serviceTransportAttempts"`
	Handlers                int64                               `json:"handlers"`
	HandlerUpstreamCoverage map[Coverage]int64                  `json:"handlerUpstreamCoverage"`
	HandlerCoveredAttempts  int64                               `json:"handlerCoveredAttempts"`
	CacheSources            map[string]int64                    `json:"cacheSources"`
	Coalescing              map[string]int64                    `json:"coalescing"`
	ContextCoverage         map[ContextField]map[Coverage]int64 `json:"contextCoverage"`
}

type V4Summary struct {
	V3Summary
	UnsupportedExtensions  int `json:"unsupportedExtensions"`
	ProcessUnavailable     int `json:"processUnavailable"`
	AttributionUnavailable int `json:"attributionUnavailable"`
	RequestsUnavailable    int `json:"requestsUnavailable"`
	QueryUnavailable       int `json:"queryUnavailable"`
	QueryNotApplicable     int `json:"queryNotApplicable"`
}

type V3Selection struct {
	Duplicates, Conflicts, Invalid int
}

// sums adds non-negative numbers and remembers whether any addition was negative or overflowed.
type sums struct{ bad bool }

func (t *sums) add(dst *int64, n int64) {
	if n < 0 || *dst < 0 || *dst > math.MaxInt64-n {
		t.bad = true
		return
	}
	*dst += n
}

func addTo[K comparable](t *sums, m map[K]int64, k K, n int64) {
	v := m[k]
	t.add(&v, n)
	m[k] = v
}

var (
	errOverflow   = errors.New("perfrec: aggregate exceeds integer range")
	errPermission = errors.New("perfrec: workflow permission required")
)

func SelectV3(records []Record, permission Profile, f V3Filter) ([]Record, V3Selection, error) {
	return selectRecords(records, SchemaV3, permission, f)
}

func SelectV4(records []Record, permission Profile, f V3Filter) ([]Record, V3Selection, error) {
	return selectRecords(records, SchemaV4, permission, f)
}

// selectRecords keeps one record per invocation, drops every invocation seen with two different contents, and
// returns the ones the filter matches in identity order.
func selectRecords(records []Record, schema string, permission Profile, f V3Filter) ([]Record, V3Selection, error) {
	var sel V3Selection
	if f.Used() && permission != ProfileWorkflow {
		return nil, sel, errPermission
	}
	if f.Work != nil && !validWork([]WorkRef{*f.Work}) {
		return nil, sel, errors.New("perfrec: invalid work filter")
	}
	type seen struct {
		r         Record
		signature string
		conflict  bool
	}
	unique := map[string]*seen{}
	for _, r := range records {
		if r.Schema != schema {
			continue
		}
		if !IDValid(r.Install) {
			sel.Invalid++
			continue
		}
		b, _ := json.Marshal([]any{wire(r), r.V3, r.V4})
		old := unique[r.identity()]
		switch {
		case old == nil:
			unique[r.identity()] = &seen{r: r, signature: string(b)}
		case old.signature == string(b):
			sel.Duplicates++
		case !old.conflict:
			old.conflict = true
			sel.Conflicts++
		}
	}
	var kept []Record
	for _, k := range slices.Sorted(maps.Keys(unique)) {
		if s := unique[k]; !s.conflict && (s.r.V4 == nil || !f.Used() || s.r.V4.Attribution) && f.matches(s.r.V3) {
			kept = append(kept, s.r)
		}
	}
	return kept, sel, nil
}

func (r Record) identity() string { return r.Install + ":" + r.V3.Attribution.InvocationID }

// ExcludeMixedSchemaIdentities drops every invocation recorded both as v3 and as v4 and counts them.
func ExcludeMixedSchemaIdentities(records []Record) ([]Record, int) {
	schemas := map[string]string{}
	mixed := map[string]bool{}
	for _, r := range records {
		if r.V3 == nil || !IDValid(r.Install) {
			continue
		}
		if s, ok := schemas[r.identity()]; ok && s != r.Schema {
			mixed[r.identity()] = true
		}
		schemas[r.identity()] = r.Schema
	}
	if len(mixed) == 0 {
		return records, 0
	}
	return slices.DeleteFunc(slices.Clone(records), func(r Record) bool { return r.V3 != nil && mixed[r.identity()] }), len(mixed)
}

func ReduceV3(records []Record, permission Profile, dimension string, f V3Filter) (V3Summary, error) {
	s, err := reduce(records, SchemaV3, permission, dimension, f)
	return s.V3Summary, err
}

func ReduceV4(records []Record, permission Profile, dimension string, f V3Filter) (V4Summary, error) {
	return reduce(records, SchemaV4, permission, dimension, f)
}

func groupKey(r Record, dimension string) string {
	d := r.V3.Attribution
	key := r.Tool
	switch dimension {
	case "session":
		key = d.SessionID
	case "agent":
		key = d.AgentID
	case "deskRole":
		key = d.DeskRole
	case "role":
		key = d.Role
	case "work":
		key = ""
		if len(d.Work) > 0 {
			b, _ := json.Marshal(d.Work)
			key = string(b)
		}
	}
	if key == "" {
		return "unavailable"
	}
	return key
}

func reduce(records []Record, schema string, permission Profile, dimension string, f V3Filter) (V4Summary, error) {
	workflow := in(dimension, "session", "agent", "work", "deskRole", "role")
	if !workflow && !in(dimension, "", "tool") {
		return V4Summary{}, errors.New("perfrec: unknown grouping dimension")
	}
	if workflow && permission != ProfileWorkflow {
		return V4Summary{}, errPermission
	}
	kept, sel, err := selectRecords(records, schema, permission, f)
	if err != nil {
		return V4Summary{}, err
	}
	var s V4Summary
	s.Duplicates, s.Conflicts, s.Invalid = sel.Duplicates, sel.Conflicts, sel.Invalid
	s.Kinds, s.RequestCoverage = map[ObservationKind]int{}, map[Coverage]int64{}
	s.HandlerUpstreamCoverage, s.ContextCoverage = map[Coverage]int64{}, map[ContextField]map[Coverage]int64{}
	s.CacheSources, s.Coalescing = map[string]int64{}, map[string]int64{}
	var t sums
	groups := map[string]*V3Group{}
	for _, r := range kept {
		v := r.V3
		if r.V4 != nil {
			s.countUnavailable(*r.V4, v)
		}
		key := groupKey(r, dimension)
		if groups[key] == nil {
			groups[key] = &V3Group{Key: key}
		}
		g := groups[key]
		g.Records++
		s.Records++
		s.Kinds[v.Kind]++
		if v.Kind == ObservationProcess {
			t.add(&g.SumOwnProcessWallMs, r.WallMs)
			if r.CPU == CPUMeasured {
				g.CPURecords++
				t.add(&g.SumOwnCPUMs, *r.CPUMs)
			}
		}
		for field, cov := range v.Attribution.Coverage {
			if s.ContextCoverage[field] == nil {
				s.ContextCoverage[field] = map[Coverage]int64{}
			}
			s.ContextCoverage[field][cov]++
		}
		t.add(&s.RequestDrops, v.RequestDrops)
		s.RequestCoverage[v.RequestCoverage]++
		for _, x := range v.Requests {
			i := slices.IndexFunc(s.Requests, func(a V3RequestStats) bool { return a.Kind == v.Kind && a.key() == x.key() })
			if i >= 0 {
				s.Requests[i].merge(x, &t)
				continue
			}
			x.DurationCoverage = maps.Clone(x.DurationCoverage)
			if x.Points.Value != nil {
				n := *x.Points.Value
				x.Points.Value = &n
			}
			s.Requests = append(s.Requests, V3RequestStats{v.Kind, x})
		}
		if q := v.Query; q != nil && v.Kind == observationClient {
			t.add(&s.LogicalQueries, q.LogicalCalls)
			t.add(&s.ServiceTransports, q.TransportAttempts)
		} else if q != nil {
			s.Handlers++
			s.HandlerUpstreamCoverage[q.ProviderCoverage]++
			if q.ProviderAttempts != nil {
				t.add(&s.HandlerCoveredAttempts, *q.ProviderAttempts)
			}
			s.CacheSources[q.Source]++
			s.Coalescing[q.Coalescing]++
		}
	}
	if t.bad {
		return V4Summary{}, errOverflow
	}
	for _, k := range slices.Sorted(maps.Keys(groups)) {
		s.Groups = append(s.Groups, *groups[k])
	}
	slices.SortFunc(s.Requests, func(a, b V3RequestStats) int {
		x, _ := json.Marshal(a)
		y, _ := json.Marshal(b)
		return strings.Compare(string(x), string(y))
	})
	return s, nil
}

func (s *V4Summary) countUnavailable(v V4Data, o *V3Data) {
	s.UnsupportedExtensions += v.Unsupported
	for _, c := range []struct {
		missing bool
		n       *int
	}{{!v.Process, &s.ProcessUnavailable}, {!v.Attribution, &s.AttributionUnavailable}, {!v.Requests, &s.RequestsUnavailable}} {
		if c.missing {
			*c.n++
		}
	}
	if in(o.Kind, ObservationProcess, observationProvider) {
		s.QueryNotApplicable++
	} else if o.Query == nil {
		s.QueryUnavailable++
	}
}

// EstimateDurationPercentile reads the k-th percentile out of a power-of-two histogram, spreading each bin's
// samples evenly. The open last bin answers its lower bound.
func EstimateDurationPercentile(bins [32]int64, k float64) (ms int64, ok bool) {
	var total int64
	for _, n := range bins {
		if n < 0 {
			return 0, false
		}
		total += n
	}
	if k <= 0 || k > 100 || total == 0 {
		return 0, false
	}
	rank := max(int64(math.Ceil(k/100*float64(total))), 1)
	for i, n := range bins {
		if n < rank {
			rank -= n
			continue
		}
		if i <= 1 {
			return int64(i), true
		}
		lo := int64(1) << (i - 1)
		if i == 31 {
			return lo, true
		}
		ms = int64(math.Round(float64(lo) + float64(lo)*(float64(rank-1)+0.5)/float64(n)))
		return min(max(ms, lo), 2*lo-1), true
	}
	return 0, false
}
