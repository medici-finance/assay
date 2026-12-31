package main

// readcost.go — what one board sweep spends against the forge's read quota, and the floor that
// stops it (#2421).
//
// An App installation's REST quota is 5000 calls an hour, and a watcher sweeps `actions` every few
// minutes. What keeps an unchanged board cheap is the shared read layer under every desk tool's
// GitHub backend (deskkit forgesharedreads.go, which took over the cache this file used to hold)
// and the per-PR skip (prfacts.go). Here are the two parts that are deskboard's own, both on the
// requests that layer sends to the forge:
//
//  1. sweepMeter — counts what the sweep sent: requests, how many came back 304, how many
//     per-PR reads were skipped (prfacts.go), by endpoint class, and the lowest
//     X-RateLimit-Remaining seen per rate-limit resource with its reset time. `actions`
//     reports it as Header.cost in the JSON and as one `deskboard: cost …` line on stderr.
//     An answer taken from another process of this host was not sent and is not counted.
//
//  2. the refuse-floor — while an `actions` sweep is running, a response reporting the
//     core or graphql quota below the floor (--rate-floor / DESKBOARD_RATE_FLOOR, default
//     500) stops the sweep: no further request is sent, and the verb exits 4 (rate-limited)
//     naming the reset time instead of printing a board. A sweep that stopped part-way never
//     prints, because a board missing the PRs it could not read would look complete.

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const (
	// defaultRateFloor is the remaining-quota level below which an `actions` sweep stops.
	// 500 is 10% of an App installation's hourly REST quota: enough headroom for the
	// writes a verdict or a flip still needs after the board is read.
	defaultRateFloor = 500
	// rateFloorEnv overrides the default; --rate-floor overrides both. 0 disables the floor.
	rateFloorEnv = "DESKBOARD_RATE_FLOOR"
	// factsMaxAge prunes the per-PR facts of repos not swept for this long.
	factsMaxAge = 7 * 24 * time.Hour
)

// rateFloor is the floor the next `actions` sweep enforces; run() sets it from the flag,
// the env var or the default on every invocation.
var rateFloor = defaultRateFloor

// boardCacheDir is the root the per-PR facts (prfacts.go) are kept under. An unresolvable state dir
// disables them; it is never an error. A package var so a test can point it elsewhere.
var boardCacheDir = deskkit.SharedReadDir

func init() {
	deskkit.SetGitHubTransport(func(base http.RoundTripper) http.RoundTripper {
		return &boardTransport{base: base}
	})
}

// ---------------------------------------------------------------------------
// meter
// ---------------------------------------------------------------------------

// classCost is one endpoint class's share of a sweep.
type classCost struct {
	Requests    int `json:"requests"`
	NotModified int `json:"notModified"`
}

// rateReading is the lowest remaining quota one rate-limit resource reported this sweep.
type rateReading struct {
	Resource  string `json:"resource"`
	Remaining int    `json:"remaining"`
	Limit     int    `json:"limit,omitempty"`
	Reset     string `json:"reset,omitempty"` // RFC3339 UTC; "" when the forge sent none
	reset     time.Time
}

// sweepCost is Header.cost on `actions`: what this sweep spent against the forge.
//
// Charged is the legacy Requests-minus-NotModified request-count proxy. It is
// neither measured GraphQL points nor an observed quota delta. Actual per-request
// cost belongs to the optional perf-v3 provider observations, with separate units
// and explicit coverage. Keep this operational count and floor/cache behavior.
// Skipped counts per-PR typed reads that were not sent at all because the PR's head, last
// update and check state matched the previous sweep (prfacts.go). Refused counts requests
// the floor stopped before they were sent. RateLimit is the lowest remaining quota each
// resource reported, with its reset time; FloorBreach names the resource that crossed the
// floor, and is set only when the sweep was stopped.
type sweepCost struct {
	Requests    int                  `json:"requests"`
	Charged     int                  `json:"charged"`
	NotModified int                  `json:"notModified"`
	Skipped     int                  `json:"skipped"`
	Refused     int                  `json:"refused,omitempty"`
	ByClass     map[string]classCost `json:"byClass"`
	RateLimit   []rateReading        `json:"rateLimit,omitempty"`
	Floor       int                  `json:"floor"`
	FloorBreach *rateReading         `json:"floorBreach,omitempty"`
}

// sweepMeter accumulates one sweep's cost. Requests arrive from the concurrent per-repo and
// per-PR workers, so every method takes the lock.
type sweepMeter struct {
	mu       sync.Mutex
	cost     sweepCost
	readings map[string]rateReading
	armed    bool // the floor is enforced only while an actions sweep runs
	breach   *rateReading
}

var boardMeter = &sweepMeter{}

// begin resets the meter and arms the floor for one sweep.
func (m *sweepMeter) begin(floor int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cost = sweepCost{ByClass: map[string]classCost{}, Floor: floor}
	m.readings = map[string]rateReading{}
	m.breach = nil
	m.armed = floor > 0
}

// end disarms the floor; the counts stay readable until the next begin.
func (m *sweepMeter) end() {
	m.mu.Lock()
	m.armed = false
	m.mu.Unlock()
}

func (m *sweepMeter) count(class string, notModified bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cost.ByClass == nil {
		m.cost.ByClass = map[string]classCost{}
	}
	c := m.cost.ByClass[class]
	c.Requests++
	m.cost.Requests++
	if notModified {
		c.NotModified++
		m.cost.NotModified++
	}
	m.cost.ByClass[class] = c
}

func (m *sweepMeter) skip(n int) {
	m.mu.Lock()
	m.cost.Skipped += n
	m.mu.Unlock()
}

// refusal returns the error a request gets once the floor is breached, counting it.
func (m *sweepMeter) refusal() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.armed || m.breach == nil {
		return nil
	}
	m.cost.Refused++
	return fmt.Errorf("deskboard: request not sent — %s quota is below the --rate-floor (%d < %d)",
		m.breach.Resource, m.breach.Remaining, m.cost.Floor)
}

// observe records a response's X-RateLimit-* headers and trips the floor when the core or
// graphql resource reports less remaining than the floor.
func (m *sweepMeter) observe(h http.Header) {
	rem, err := strconv.Atoi(strings.TrimSpace(h.Get("X-RateLimit-Remaining")))
	if err != nil {
		return
	}
	r := rateReading{Resource: strings.TrimSpace(h.Get("X-RateLimit-Resource")), Remaining: rem}
	if r.Resource == "" {
		r.Resource = "core"
	}
	if lim, lerr := strconv.Atoi(strings.TrimSpace(h.Get("X-RateLimit-Limit"))); lerr == nil {
		r.Limit = lim
	}
	if sec, serr := strconv.ParseInt(strings.TrimSpace(h.Get("X-RateLimit-Reset")), 10, 64); serr == nil && sec > 0 {
		r.reset = time.Unix(sec, 0).UTC()
		r.Reset = r.reset.Format(time.RFC3339)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.readings == nil {
		m.readings = map[string]rateReading{}
	}
	if prev, ok := m.readings[r.Resource]; !ok || r.Remaining < prev.Remaining {
		m.readings[r.Resource] = r
	}
	if m.armed && m.breach == nil && m.cost.Floor > 0 && r.Remaining < m.cost.Floor &&
		(r.Resource == "core" || r.Resource == "graphql") {
		b := r
		m.breach = &b
	}
}

// snapshot returns a copy of the sweep's cost so far.
func (m *sweepMeter) snapshot() sweepCost {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.cost
	c.Charged = c.Requests - c.NotModified
	c.ByClass = make(map[string]classCost, len(m.cost.ByClass))
	for k, v := range m.cost.ByClass {
		c.ByClass[k] = v
	}
	c.RateLimit = nil
	for _, r := range m.readings {
		c.RateLimit = append(c.RateLimit, r)
	}
	sort.Slice(c.RateLimit, func(i, j int) bool { return c.RateLimit[i].Resource < c.RateLimit[j].Resource })
	if m.breach != nil {
		b := *m.breach
		c.FloorBreach = &b
	}
	return c
}

// line renders the one-line stderr summary.
func (c sweepCost) line() string {
	var b strings.Builder
	fmt.Fprintf(&b, "deskboard: cost requests=%d charged=%d notModified=%d skipped=%d",
		c.Requests, c.Charged, c.NotModified, c.Skipped)
	if c.Refused > 0 {
		fmt.Fprintf(&b, " refused=%d", c.Refused)
	}
	classes := make([]string, 0, len(c.ByClass))
	for k := range c.ByClass {
		classes = append(classes, k)
	}
	sort.Strings(classes)
	parts := make([]string, 0, len(classes))
	for _, k := range classes {
		v := c.ByClass[k]
		parts = append(parts, fmt.Sprintf("%s:%d/%d", k, v.Requests, v.NotModified))
	}
	fmt.Fprintf(&b, " byClass[requests/304]=%s", strings.Join(parts, ","))
	for _, r := range c.RateLimit {
		reset := r.Reset
		if reset == "" {
			reset = "unknown"
		}
		fmt.Fprintf(&b, " %s.remaining=%d reset=%s", r.Resource, r.Remaining, reset)
	}
	fmt.Fprintf(&b, " floor=%d", c.Floor)
	return b.String()
}

// floorError is the exit-4 refusal for a sweep the floor stopped. It names the resource,
// the reading, and the reset time, and carries the wait until reset as RetryAfter.
func (c sweepCost) floorError(now time.Time) error {
	b := c.FloorBreach
	reset := "an unknown time (the forge sent no X-RateLimit-Reset)"
	var wait time.Duration
	if b.Reset != "" {
		reset = b.Reset
		if t, err := time.Parse(time.RFC3339, b.Reset); err == nil && t.After(now) {
			wait = t.Sub(now)
		}
	}
	return deskkit.RateLimitedAfter(fmt.Sprintf(
		"deskboard: actions sweep STOPPED — the forge reported %d %s requests remaining, below the "+
			"refuse-floor of %d (--rate-floor / %s). No board is printed: a sweep that stopped "+
			"part-way would read as complete. The quota resets at %s; re-run after that.",
		b.Remaining, b.Resource, c.Floor, rateFloorEnv, reset), wait)
}

// endpointClass names the endpoint family a request path belongs to, for ByClass:
// "graphql", "repo", "pulls", "pulls.files", "commits", "commits.check-runs", "issues.events", …
func endpointClass(path string) string {
	segs := strings.Split(strings.Trim(path, "/"), "/")
	for i, s := range segs {
		if s == "graphql" {
			return "graphql"
		}
		if s == "repos" && len(segs) >= i+3 {
			rest := segs[i+3:]
			if len(rest) == 0 {
				return "repo"
			}
			class := rest[0]
			// pulls/<n>/files, issues/<n>/events, commits/<sha>/check-runs, …: the
			// family plus the sub-resource; a bare id adds nothing.
			if len(rest) >= 3 {
				class += "." + rest[2]
			}
			return class
		}
	}
	if len(segs) > 0 && segs[0] != "" {
		return segs[0]
	}
	return "other"
}

// boardTransport counts what goes to the forge and stops it at the floor.
type boardTransport struct{ base http.RoundTripper }

func (t *boardTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := boardMeter.refusal(); err != nil {
		return nil, err
	}
	resp, err := t.base.RoundTrip(req)
	boardMeter.count(endpointClass(req.URL.Path), err == nil && resp.StatusCode == http.StatusNotModified)
	if err == nil {
		boardMeter.observe(resp.Header)
	}
	return resp, err
}

// safeName keeps a path segment to a filename-safe alphabet.
func safeName(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '_'
	}, s)
}

// pruneFacts removes facts files not written for factsMaxAge. Best effort: a failure leaves files
// behind, which only costs disk.
func pruneFacts(now time.Time) {
	root, err := boardCacheDir()
	if err != nil || root == "" {
		return
	}
	files, _ := filepath.Glob(filepath.Join(root, "prfacts", "*"))
	for _, p := range files {
		if info, err := os.Stat(p); err == nil && now.Sub(info.ModTime()) > factsMaxAge {
			_ = os.Remove(p)
		}
	}
}
