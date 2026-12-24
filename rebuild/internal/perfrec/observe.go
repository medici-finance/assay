package perfrec

import (
	"math/bits"
	"time"
)

type (
	ObservationKind string
	RequestClass    string
	Origin          string
	PointUnit       string
)

const (
	ObservationProcess  ObservationKind = "process-summary"
	observationClient   ObservationKind = "service-client"
	observationHandler  ObservationKind = "service-handler"
	observationProvider ObservationKind = "provider-work"

	RequestProvider       RequestClass = "provider"
	RequestAuthentication RequestClass = "authentication"

	OriginDirect  Origin = "direct"
	OriginUnknown Origin = "unknown"

	UnitGitHubPoints     PointUnit = "github-points"
	UnitGitLabComplexity PointUnit = "gitlab-complexity"
	UnitNone             PointUnit = "none"

	maxRequestGroups = 64
)

type Points struct {
	Coverage Coverage  `json:"coverage"`
	Unit     PointUnit `json:"unit"`
	Value    *int64    `json:"value,omitempty"`
	Method   string    `json:"method,omitempty"`
	Version  string    `json:"version,omitempty"`
}

// RequestObservation is one HTTP attempt.
type RequestObservation struct {
	Class                       RequestClass
	Origin                      Origin
	Protocol, Resource, Outcome string
	DurationMs                  *int64
	DurationCoverage            Coverage
	Bytes                       *int64
	Points                      Points
}

// RequestStats is every attempt that shares the same labels.
type RequestStats struct {
	Class            RequestClass       `json:"class"`
	Origin           Origin             `json:"origin"`
	Protocol         string             `json:"protocol"`
	Resource         string             `json:"resource"`
	Outcome          string             `json:"outcome"`
	Attempts         int64              `json:"attempts"`
	DurationCoverage map[Coverage]int64 `json:"durationCoverage"`
	DurationBins     [32]int64          `json:"durationBins"`
	DurationSumMs    int64              `json:"durationSumMs"`
	DurationMaxMs    int64              `json:"durationMaxMs"`
	Bytes            int64              `json:"bytes"`
	BytesSamples     int64              `json:"bytesSamples"`
	Points           Points             `json:"points"`
	PointSamples     int64              `json:"pointSamples"`
}

type QueryObservation struct {
	Operation          string   `json:"operation"`
	LogicalCalls       int64    `json:"logicalCalls"`
	TransportAttempts  int64    `json:"transportAttempts"`
	ProviderAttempts   *int64   `json:"providerAttempts,omitempty"`
	ProviderCoverage   Coverage `json:"providerCoverage"`
	Source             string   `json:"source"`
	Coalescing         string   `json:"coalescing"`
	Result             string   `json:"result"`
	DiagnosticID       string   `json:"diagnosticId,omitempty"`
	ParentDiagnosticID string   `json:"parentDiagnosticId,omitempty"`
}

type V3Data struct {
	Profile         Profile           `json:"profile"`
	Attribution     Attribution       `json:"attribution"`
	Kind            ObservationKind   `json:"observationKind"`
	Requests        []RequestStats    `json:"requests"`
	RequestDrops    int64             `json:"requestDrops"`
	RequestCoverage Coverage          `json:"requestCoverage"`
	Query           *QueryObservation `json:"query,omitempty"`
}

type requestKey struct {
	class                       RequestClass
	origin                      Origin
	protocol, resource, outcome string
	points                      Points
}

func (s RequestStats) key() requestKey {
	p := s.Points
	p.Value = nil
	return requestKey{s.Class, s.Origin, s.Protocol, s.Resource, s.Outcome, p}
}

func (r RequestObservation) stats() RequestStats {
	s := RequestStats{Class: r.Class, Origin: r.Origin, Protocol: r.Protocol, Resource: r.Resource, Outcome: r.Outcome,
		Attempts: 1, PointSamples: 1, DurationCoverage: map[Coverage]int64{r.DurationCoverage: 1}, Points: r.Points}
	if r.DurationMs != nil {
		s.DurationSumMs, s.DurationMaxMs = *r.DurationMs, *r.DurationMs
		s.DurationBins[durationBin(*r.DurationMs)] = 1
	}
	if r.Bytes != nil {
		s.Bytes, s.BytesSamples = *r.Bytes, 1
	}
	if r.Points.Value != nil {
		v := *r.Points.Value
		s.Points.Value = &v
	}
	return s
}

// merge adds b, which has the same key, into s.
func (s *RequestStats) merge(b RequestStats, t *sums) {
	t.add(&s.Attempts, b.Attempts)
	t.add(&s.PointSamples, b.PointSamples)
	t.add(&s.DurationSumMs, b.DurationSumMs)
	s.DurationMaxMs = max(s.DurationMaxMs, b.DurationMaxMs)
	for i, n := range b.DurationBins {
		t.add(&s.DurationBins[i], n)
	}
	for c, n := range b.DurationCoverage {
		addTo(t, s.DurationCoverage, c, n)
	}
	t.add(&s.Bytes, b.Bytes)
	t.add(&s.BytesSamples, b.BytesSamples)
	if b.Points.Value != nil {
		t.add(s.Points.Value, *b.Points.Value)
	}
}

func validPoints(p Points) bool {
	if !in(p.Unit, UnitNone, UnitGitHubPoints, UnitGitLabComplexity) {
		return false
	}
	labelled := p.Method != "" || p.Version != ""
	switch p.Coverage {
	case CoverageMeasured, CoverageEstimated:
		if p.Coverage == CoverageMeasured && labelled || Label(p.Method) != p.Method && p.Coverage == CoverageEstimated ||
			Label(p.Version) != p.Version && p.Coverage == CoverageEstimated {
			return false
		}
		return p.Unit != UnitNone && p.Value != nil && *p.Value >= 0
	case CoverageUnknown, CoverageUnsupported, CoverageFailed, CoverageMissing:
		return p.Value == nil && !labelled
	}
	return false
}

func validKey(k requestKey, p Points) bool {
	return in(k.class, RequestProvider, RequestAuthentication, "service") &&
		in(k.origin, OriginDirect, "service-passthrough", "refresh", "poll", "repair", OriginUnknown) &&
		in(k.protocol, "rest", "graphql", "http", "local") &&
		in(k.resource, "core", "search", "graphql", "complexity", "authentication", "service", "unknown") &&
		in(k.outcome, "2xx", "3xx", "304", "4xx", "5xx", "error", "cancelled", "timeout") &&
		validPoints(p) &&
		(k.class == RequestProvider || p.Value == nil && p.Unit == UnitNone) &&
		(p.Unit != UnitGitHubPoints || k.protocol == "graphql" && k.resource == "graphql") &&
		(p.Unit != UnitGitLabComplexity || k.protocol == "graphql" && k.resource == "complexity")
}

func durationCoverage(c Coverage) bool {
	return in(c, CoverageMeasured, CoverageMissing, CoverageFailed, CoverageUnsupported)
}

func validRequest(r RequestObservation) bool {
	return validKey(r.stats().key(), r.Points) && durationCoverage(r.DurationCoverage) &&
		(r.DurationMs != nil) == (r.DurationCoverage == CoverageMeasured) &&
		(r.DurationMs == nil || *r.DurationMs >= 0) && (r.Bytes == nil || *r.Bytes >= 0)
}

func validStats(s RequestStats) bool {
	if !validKey(s.key(), s.Points) || s.Attempts < 1 || s.PointSamples != s.Attempts || s.DurationSumMs < 0 ||
		s.DurationMaxMs < 0 || s.Bytes < 0 || s.BytesSamples < 0 || s.BytesSamples > s.Attempts {
		return false
	}
	var t sums
	var covered, binned int64
	for c, n := range s.DurationCoverage {
		if !durationCoverage(c) {
			return false
		}
		t.add(&covered, n)
	}
	for _, n := range s.DurationBins {
		t.add(&binned, n)
	}
	measured := s.DurationCoverage[CoverageMeasured]
	if t.bad || covered != s.Attempts || binned != measured || s.DurationMaxMs > s.DurationSumMs ||
		(measured == 0 || s.DurationMaxMs == 0) && s.DurationSumMs != 0 {
		return false
	}
	if s.DurationMaxMs == 0 {
		return true
	}
	// The sum cannot exceed the count times the maximum; divided to stay inside int64.
	q, rem := s.DurationSumMs/s.DurationMaxMs, s.DurationSumMs%s.DurationMaxMs
	return q < measured || q == measured && rem == 0
}

func validQuery(p Profile, k ObservationKind, q *QueryObservation) bool {
	if q == nil {
		return true
	}
	switch k {
	case observationHandler:
		if q.LogicalCalls != 0 || q.TransportAttempts != 0 {
			return false
		}
	case observationClient:
		if q.ProviderAttempts != nil || q.ProviderCoverage == CoverageMeasured {
			return false
		}
	default:
		return false
	}
	return q.LogicalCalls >= 0 && q.TransportAttempts >= 0 &&
		in(q.Operation, "query", "source-query", "mirror-read", "refresh", "poll", "repair", "other") &&
		in(q.ProviderCoverage, CoverageMeasured, CoverageMissing, CoverageUnknown, CoverageUnsupported, CoverageFailed) &&
		(q.ProviderAttempts != nil) == (q.ProviderCoverage == CoverageMeasured) &&
		(q.ProviderAttempts == nil || *q.ProviderAttempts >= 0) &&
		in(q.Source, "hit", "miss", "stale", "bypass", "unavailable") &&
		in(q.Coalescing, "none", "leader", "waiter", "failed", "abandoned", "unavailable") &&
		in(q.Result, "ok", "partial", "stale", "denied", "error", "cancelled", "timeout", "unknown") &&
		(p == ProfileWorkflow || q.DiagnosticID == "" && q.ParentDiagnosticID == "") &&
		(q.DiagnosticID == "" || IDValid(q.DiagnosticID)) && (q.ParentDiagnosticID == "" || IDValid(q.ParentDiagnosticID))
}

func validV3(r Record) bool {
	v := r.V3
	_, tsErr := time.Parse(time.RFC3339, r.TS)
	if v == nil || tsErr != nil || Label(r.Tool) != r.Tool || Label(r.Verb) != r.Verb ||
		SourceSHA(r.SourceSHA) != r.SourceSHA || r.Result != ResultForExit(r.Exit) || !validAttribution(v.Profile, v.Attribution) {
		return false
	}
	role := v.Attribution.Role
	if r.Role != role && (r.Role != RoleNone || role != "") {
		return false
	}
	if !in(v.Kind, ObservationProcess, observationClient, observationHandler, observationProvider) ||
		v.Kind != ObservationProcess && (r.CPU != CPUUnsupported || r.CPUMs != nil || r.Boundary != BoundaryCaller) {
		return false
	}
	if !durationCoverage(v.RequestCoverage) || len(v.Requests) > maxRequestGroups || v.RequestDrops < 0 ||
		v.RequestDrops > 0 && v.RequestCoverage != CoverageFailed || !validQuery(v.Profile, v.Kind, v.Query) {
		return false
	}
	seen := map[requestKey]bool{}
	for _, s := range v.Requests {
		if seen[s.key()] || !validStats(s) {
			return false
		}
		seen[s.key()] = true
	}
	return true
}

// durationBin is 0 for 0 ms, then one bin per power of two, the last one open.
func durationBin(ms int64) int { return min(bits.Len64(uint64(ms)), 31) }
