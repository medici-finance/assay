// Package width decides how many items one desk loop works on at once.
package width

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	// TTL is how long a width that was set stays in force.
	TTL = 60 * time.Minute

	EnvTokenTrip     = "ASSAY_TOKEN_CONCURRENCY_TRIP"
	defaultTokenTrip = 16
	tokenMargin      = 2
)

// Reserve holds slots back for continuation work, by class.
type Reserve map[string]int

var classes = []string{"resume", "rework"}

func (r Reserve) String() string {
	parts := make([]string, len(classes))
	for i, c := range classes {
		parts[i] = fmt.Sprintf("%s:%d", c, r[c])
	}
	return strings.Join(parts, ",")
}

type policy struct {
	width, declaredMax int
	tool               string // whose write budget landing an item draws on
	gate               kit.MeterGate
	perTarget          bool // each item lands on a target of its own
	hourly             int  // writes the gate admits
	perItem            int  // writes to land one item
	sharesToken        bool
	reserve            Reserve
}

var policies = map[string]policy{
	"worker-desk": {width: 8, declaredMax: 12, tool: "deskpr", gate: kit.GatePRCreate, hourly: kit.PerPRLimit, perItem: 1,
		reserve: Reserve{"resume": 2}},
	"review-desk": {width: 5, declaredMax: 10, tool: "deskpost", gate: kit.GateWriteAt, perTarget: true, hourly: kit.PerRepoLimit, perItem: 1,
		sharesToken: true},
	"verify-desk": {width: 6, declaredMax: 6, tool: "deskevidence", gate: kit.GateWriteAt, hourly: kit.EvidenceLimit, perItem: 2},
	"intake-desk": {width: 1, declaredMax: 1, tool: "deskpr", gate: kit.GatePRCreate, hourly: kit.PerPRLimit, perItem: 1}, // one scan branch
	"the-desk":    {width: 1, declaredMax: 1, tool: "deskpr", gate: kit.GatePRCreate, hourly: kit.PerPRLimit, perItem: 1}, // one coordinator
}

// Loops are the loops with a declared width.
func Loops() []string { return kit.SortedKeys(policies) }

// Pool is one loop's pool of slots.
type Pool struct {
	Loop string
	policy
}

// For finds a loop's pool by any of the loop's names.
func For(raw string) (Pool, error) {
	loop, known := kit.CanonicalLoopName(raw)
	if !known {
		return Pool{}, kit.Refusedf("refused: %q is not a loop name this roster recognises. Known loop names: %v", raw, kit.KnownLoopNames())
	}
	p, ok := policies[loop]
	if !ok {
		return Pool{}, kit.Refusedf("refused: loop %q has no declared pool width. Loops with a declared width: %v", loop, Loops())
	}
	return Pool{loop, p}, nil
}

func (p Pool) Default() int { return p.width }

// CheckReserve refuses a reservation that would leave no slot for new work.
func (p Pool) CheckReserve(r Reserve, width int) error {
	sum := 0
	for class, n := range r {
		if !slices.Contains(classes, class) {
			return kit.Refusedf("refused: %q is not a reservation class this roster recognises. Known classes: %v", class, classes)
		}
		if n < 0 {
			return kit.Refusedf("refused: --reserve %s=%d is negative; a reservation cannot hold a negative number of slots", class, n)
		}
		sum += n
	}
	if sum >= width {
		return kit.Refusedf("refused: a reservation summing to %d for %s would consume the whole width (%d) or more, "+
			"starving fresh dispatch even when nothing reserved is waiting — a reservation must never "+
			"idle a slot. The accepted maximum sum is %d.", sum, p.Loop, width, width-1)
	}
	return nil
}

// Max is the widest this pool may be, and what bounds it.
func (p Pool) Max() (limit int, why string, err error) {
	limit, why, err = p.bounds()
	if err == nil && limit < 1 {
		return 0, "", kit.Refusedf("refused: the computed maximum width for %s is %d — below one, so this loop could "+
			"not dispatch anything. That is a budget/ceiling misconfiguration, not a width to set.", p.Loop, limit)
	}
	return limit, why, err
}

func (p Pool) bounds() (limit int, why string, err error) {
	limit, why = p.declaredMax, p.Loop+"'s declared maximum"
	if p.perItem > 0 && p.hourly/p.perItem < limit {
		limit, why = p.hourly/p.perItem, fmt.Sprintf("%s's write budget: %d charged writes per rolling hour / %d per item", p.tool, p.hourly, p.perItem)
	}
	if !p.sharesToken {
		return limit, why, nil
	}
	trip, source := defaultTokenTrip, "shipped default (measured)"
	if raw := os.Getenv(EnvTokenTrip); raw != "" {
		if trip, err = strconv.Atoi(raw); err != nil || trip < tokenMargin {
			return 0, "", kit.Unverifiable(fmt.Sprintf("could-not-check: %s=%q is not an integer >= %d, so the token-concurrency ceiling "+
				"cannot be established. Refusing rather than falling back to the shipped default "+
				"(%d), which is WIDER than any value this override would have set.", EnvTokenTrip, raw, tokenMargin, defaultTokenTrip), nil)
		}
		source = EnvTokenTrip
	}
	if n := trip / tokenMargin; n < limit {
		limit, why = n, fmt.Sprintf("the shared App token's secondary-rate-limit trip (~%d concurrent ops, %s) halved for margin", trip, source)
	}
	return limit, why, nil
}

func (p Pool) Check(n int) error {
	if n < 1 {
		return kit.Refusedf("refused: --width %d is not a pool width; the narrowest a running loop can be is 1. "+
			"To halt a loop use its stop flag (STOP.<name>), which is the control that exists "+
			"for stopping and the one a human can see armed.", n)
	}
	limit, why, err := p.Max()
	if err == nil && n > limit {
		err = kit.Refusedf("refused: --width %d exceeds what %s can carry. The accepted maximum is %d, bound by %s. "+
			"Widening is not a way to buy budget: every meter in the rate limiter applies to the "+
			"wider pool unchanged, so a pool above this number spends the hour's budget early and "+
			"fails the board closed instead of draining it faster.", n, p.Loop, limit, why)
	}
	return err
}

// Entry is a width somebody set, as stored under the state directory.
type Entry struct {
	Loop    string  `json:"loop"`
	Width   int     `json:"width"`
	Reserve Reserve `json:"reserve,omitempty"`
	SetBy   string  `json:"set_by,omitempty"`
	Updated string  `json:"updated"`
}

func (e Entry) source() string { return "set by " + e.SetBy + " at " + e.Updated }

func stateDir() (string, error) {
	dir, err := kit.StateDir()
	if err != nil {
		return "", kit.Unverifiable("cannot resolve the width store path", err)
	}
	return dir, nil
}

func fileOf(state, loop string) string { return filepath.Join(state, "roster", "width", loop+".json") }

// Load returns the width that is set for a loop, nil when none is in force.
func Load(loop string, now time.Time) (*Entry, error) {
	state, err := stateDir()
	if err != nil {
		return nil, err
	}
	return load(state, loop, now)
}

func load(state, loop string, now time.Time) (*Entry, error) {
	known, ok := kit.CanonicalLoopName(loop)
	if !ok {
		return nil, kit.Refusedf("refused: %q is not a loop this roster recognises. Known loop names: %v", loop, kit.KnownLoopNames())
	}
	loop = known
	path := fileOf(state, loop)
	if _, err := os.Stat(path); err != nil {
		names, _ := kit.LoopFlagNames(loop) // a retired name may still hold the file
		for _, name := range names {
			if _, err := os.Stat(fileOf(state, name)); err == nil {
				path = fileOf(state, name)
				break
			}
		}
	}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, kit.Unverifiable("cannot read "+path, err)
	}
	var e Entry
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, kit.Unverifiable("malformed width entry at "+path+" — refusing rather than treating a corrupt file as 'no width set'", oldTypes(err))
	}
	updated, err := time.Parse(time.RFC3339, e.Updated)
	if err != nil {
		return nil, kit.Unverifiable("unparseable `updated` in "+path, err)
	}
	if now.Sub(updated) > TTL {
		return nil, nil
	}
	return &e, nil
}

// oldTypes gives JSON errors the type name operators have always seen in them.
func oldTypes(err error) error {
	return kit.OldNames(err, "Go struct field Entry.", "Go struct field WidthEntry.", "type width.Entry", "type deskkit.WidthEntry")
}

func Save(e Entry) error {
	loop, known := kit.CanonicalLoopName(e.Loop)
	if !known {
		return kit.Refusedf("refused: %q is not a loop this roster recognises", e.Loop)
	}
	e.Loop = loop
	state, err := stateDir()
	if err != nil {
		return err
	}
	path := fileOf(state, e.Loop)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return kit.Unverifiable("cannot create "+filepath.Dir(path), err)
	}
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return kit.Unverifiable("cannot encode the width entry", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		return kit.Unverifiable("cannot write "+path, err)
	}
	return nil
}

// Current is the width in force, and where it came from.
func (p Pool) Current(now time.Time) (int, string, error) {
	e, err := Load(p.Loop, now)
	if err != nil {
		return 0, "", err
	}
	return p.effective(e)
}

// CurrentIn is Current for another user's state directory.
func (p Pool) CurrentIn(state string, now time.Time) (int, string, error) {
	if !filepath.IsAbs(state) {
		return 0, "", kit.Unverifiable("width state directory must be absolute", nil)
	}
	e, err := load(state, p.Loop, now)
	if err != nil {
		return 0, "", err
	}
	return p.effective(e)
}

// Effective is the width that a request comes to: none asks for the default, and none passes the ceiling. An open
// circuit breaker, or a ceiling that cannot be read, holds the pool at what is in flight.
func (p Pool) Effective(requested, inFlight int, breakerOpen bool) (int, error) {
	if breakerOpen {
		return inFlight, nil
	}
	limit, _, err := p.Max()
	if err != nil {
		return inFlight, err
	}
	if requested < 1 {
		requested = p.width
	}
	return min(requested, limit), nil
}

func (p Pool) effective(e *Entry) (int, string, error) {
	if e == nil {
		n, err := p.Effective(0, 0, false)
		return n, "shipped default", err
	}
	n, err := p.Effective(e.Width, 0, false)
	source := e.source()
	if n != e.Width {
		source += fmt.Sprintf(" (stored %d, clamped to the current ceiling)", e.Width)
	}
	return n, source, err
}

// CurrentReserve is the reservation in force, and where it came from.
func (p Pool) CurrentReserve(now time.Time) (Reserve, string, error) {
	e, err := Load(p.Loop, now)
	if err != nil {
		return nil, "", err
	}
	if e != nil && e.Reserve != nil {
		return e.Reserve, e.source(), nil
	}
	return p.reserve, "shipped default", nil
}

// Total counts the slots held back.
func (r Reserve) Total() (n int) {
	for _, c := range classes {
		n += r[c]
	}
	return n
}
