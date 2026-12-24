package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const none = "n/a"

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return none
	}
	return s
}

// The types below are the document of schemas/desksupervise-status-v1.json.

type StatusTimers struct {
	ScheduleToStartRemaining string `json:"schedule_to_start_remaining"`
	HeartbeatRemaining       string `json:"heartbeat_remaining"`
	WallCapRemaining         string `json:"wall_cap_remaining"`
}

type StatusStop struct {
	ArmedAt string `json:"armed_at"`
	Reason  string `json:"reason"`
}

type StatusResource struct {
	Tokens            json.RawMessage `json:"tokens"`
	ContextPctUsed    json.RawMessage `json:"context_pct_used"`
	SessionAgeSeconds json.RawMessage `json:"session_age_seconds"`
	SubagentsSpawned  json.RawMessage `json:"subagents_spawned"`
	Model             json.RawMessage `json:"model"`
}

type StatusClaim struct {
	Key            string         `json:"key"`
	Repo           string         `json:"repo"`
	Item           string         `json:"item"`
	State          string         `json:"state"`
	Holder         string         `json:"holder"`
	ClaimedAt      string         `json:"claimed_at"`
	DispatchedAt   string         `json:"dispatched_at"`
	LastObservedAt string         `json:"last_observed_at"`
	ObservedVia    string         `json:"observed_via"`
	Liveness       string         `json:"liveness"`
	Timers         StatusTimers   `json:"timers"`
	Stop           *StatusStop    `json:"stop"`
	Resource       StatusResource `json:"resource"`
}

type StatusAggregates struct {
	ByLiveness   map[string]int `json:"by_liveness"`
	ByState      map[string]int `json:"by_state"`
	ArmedStops   int            `json:"armed_stops"`
	BlindSources []string       `json:"blind_sources"`
}

type StatusSnapshot struct {
	Schema     string           `json:"schema"`
	Now        string           `json:"now"`
	Claims     []StatusClaim    `json:"claims"`
	Aggregates StatusAggregates `json:"aggregates"`
}

func newSnapshot(now time.Time) *StatusSnapshot {
	return &StatusSnapshot{Schema: "desksupervise-status-v1", Now: stamp(now), Claims: []StatusClaim{},
		Aggregates: StatusAggregates{ByLiveness: map[string]int{}, ByState: map[string]int{}, BlindSources: []string{}}}
}

// add counts a claim, and shows it unless only is set and no stop is armed for it.
func (s *StatusSnapshot) add(c claimRecord, pol policy, now time.Time, seen seen, res StatusResource, stop *StatusStop, only bool) {
	row := StatusClaim{Key: c.Key, Repo: c.Repo, Item: c.Item, State: or(c.State, "dispatched"), Holder: orNone(c.Owner),
		ClaimedAt: orNone(c.ClaimedAt), DispatchedAt: c.DispatchedAt, Stop: stop, Resource: res, Liveness: seen.liveness,
		LastObservedAt: none, ObservedVia: none, Timers: StatusTimers{none, none, none}}
	if seen.unseen != "" {
		row.Liveness = notChecked
		s.Aggregates.BlindSources = append(s.Aggregates.BlindSources, fmt.Sprintf("%s (%s)", seen.unseen, c.Key))
	} else {
		row.Timers = pol.timers(seen, now)
		if !seen.at.IsZero() {
			row.LastObservedAt = stamp(seen.at)
		}
		row.ObservedVia = orNone(seen.what)
	}
	s.Aggregates.ByLiveness[row.Liveness]++
	s.Aggregates.ByState[row.State]++
	if stop != nil {
		s.Aggregates.ArmedStops++
	}
	if stop != nil || !only {
		s.Claims = append(s.Claims, row)
	}
}

// timers says what is left of each limit. Of the first it matters only until the run has started, of the others only then.
func (p policy) timers(s seen, now time.Time) StatusTimers {
	left := func(limit time.Duration, since time.Time) string {
		if limit <= 0 {
			return none
		}
		return (limit - now.Sub(since)).String()
	}
	if s.at.IsZero() {
		return StatusTimers{left(p.start, s.dispatched), none, none}
	}
	return StatusTimers{none, left(p.silence, s.at), left(p.cap[s.tier], s.at)}
}

func unknownResource() StatusResource {
	u := json.RawMessage(`"could-not-check"`)
	return StatusResource{u, u, u, u, u}
}

// liveResource reads what the holder's own beacon says it has used.
func liveResource(holder string) StatusResource {
	if strings.TrimSpace(holder) == "" || holder == none {
		return unknownResource()
	}
	beacon, err := kit.ReadBeacon(holder)
	var r *StatusResource
	if err != nil || json.Unmarshal(beacon["resource"], &r) != nil || r == nil {
		return unknownResource()
	}
	return *r
}

func (s *StatusSnapshot) print() {
	rule := strings.Repeat("-", 72)
	fmt.Printf("runtime snapshot @ %s (schema %s)\n%s\n", s.Now, s.Schema, rule)
	for _, c := range s.Claims {
		fmt.Printf("%s  [%s]  %s\n", c.Key, c.State, c.Liveness)
		fmt.Printf("  item=%s holder=%s\n", c.Item, c.Holder)
		fmt.Printf("  dispatched_at=%s last_observed_at=%s via=%s\n", c.DispatchedAt, c.LastObservedAt, c.ObservedVia)
		fmt.Printf("  timers: schedule_to_start=%s heartbeat=%s wall_cap=%s\n",
			c.Timers.ScheduleToStartRemaining, c.Timers.HeartbeatRemaining, c.Timers.WallCapRemaining)
		fmt.Printf("  resource: tokens=%s context_pct_used=%s session_age_seconds=%s subagents_spawned=%s model=%s\n",
			c.Resource.Tokens, c.Resource.ContextPctUsed, c.Resource.SessionAgeSeconds, c.Resource.SubagentsSpawned, c.Resource.Model)
		if c.Stop != nil {
			fmt.Printf("  STOP armed_at=%s reason=%s\n", c.Stop.ArmedAt, c.Stop.Reason)
		}
	}
	fmt.Println(rule)
	fmt.Printf("by_liveness: %s\nby_state: %s\narmed_stops: %d\n",
		counts(s.Aggregates.ByLiveness), counts(s.Aggregates.ByState), s.Aggregates.ArmedStops)
	if blind := s.Aggregates.BlindSources; len(blind) > 0 {
		fmt.Printf("blind_sources (COULD-NOT-CHECK this tick): %s\n", strings.Join(blind, "; "))
	} else {
		fmt.Println("blind_sources: none")
	}
}

func counts(m map[string]int) string {
	var parts []string
	for _, k := range kit.SortedKeys(m) {
		parts = append(parts, fmt.Sprintf("%s=%d", k, m[k]))
	}
	return or(strings.Join(parts, " "), "(none)")
}

func status(o *options) (string, error) {
	asJSON := o.Bool("json", false, "emit the JSON document instead of the human table")
	only := o.Bool("stops", false, "render only claims carrying an armed stop")
	stopsFile := o.String("stops-fixture", "", "JSON object keyed by claim key")
	beaconsFile := o.String("beacons-fixture", "", "JSON object keyed by session name")
	err := o.parse("status")
	if err == nil {
		err = o.readClock()
	}
	if err != nil {
		return "", err
	}
	pol, err := loadPolicy()
	if err != nil {
		return "", err
	}
	var claims []claimRecord
	var look look
	if o.claims != "" {
		if claims, err = loadClaims(o.claims); err == nil {
			look, err = fixtureLook(o.seen)
		}
	} else {
		look = newProbes().look
		claims, err = o.everyClaim()
	}
	if err != nil {
		return "", err
	}
	resource := liveResource
	if *beaconsFile != "" {
		var by map[string]StatusResource
		if err := readFixture("beacons", *beaconsFile, "object keyed by session name", &by); err != nil {
			return "", err
		}
		resource = func(holder string) StatusResource {
			if r, ok := by[holder]; ok {
				return r
			}
			return unknownResource()
		}
	}
	stops, err := armedStops(*stopsFile, o.claims == "")
	if err != nil {
		return "", err
	}
	snap := newSnapshot(o.now)
	for _, c := range claims {
		usable := look
		if why := c.unusable(o.now); why != "" {
			usable = func(claimRecord, time.Time) (sign, string, error) { return sign{}, why, nil }
		}
		s, err := c.check(pol, usable, o.now)
		if f, ok := err.(lookFailed); ok {
			return "", kit.Unverifiable("claim "+c.Key+": "+f.Error(), f.error)
		} else if err != nil {
			return "", err
		}
		if s.at.IsZero() {
			s.what = ""
		}
		snap.add(c, pol, o.now, s, resource(c.Owner), stops[c.Key], *only)
	}
	slices.Sort(snap.Aggregates.BlindSources)
	if *asJSON {
		doc, err := json.MarshalIndent(snap, "", "  ")
		if err != nil {
			return "", kit.Unverifiable("cannot write the status JSON", kit.Unverifiable("cannot marshal the status snapshot", err))
		}
		if _, err := fmt.Println(string(doc)); err != nil {
			return "", kit.Unverifiable("cannot write the status JSON", err)
		}
	} else {
		snap.print()
	}
	o.idle = len(claims) == 0
	if n := len(snap.Aggregates.BlindSources); n > 0 {
		return "", kit.Unverifiable(fmt.Sprintf("%d claim(s) were COULD-NOT-CHECK this tick — the snapshot rendered, the reading is incomplete", n), nil)
	}
	return fmt.Sprintf("%d claim(s) rendered, blind=false, stops-only=%t, json=%t", len(snap.Claims), *only, *asJSON), nil
}

// everyClaim reads the claims of --repo, or of every repository in the roster.
func (o *options) everyClaim() (claims []claimRecord, err error) {
	if _, err := o.dir(); err != nil {
		return nil, err
	}
	repos := []string{strings.TrimSpace(o.repo)}
	if repos[0] == "" {
		if err := kit.BoardScopeError(); err != nil {
			return nil, kit.RefusedWithCause("refused: status needs --repo OWNER/NAME when the roster names no repo to read", err)
		}
		repos = kit.AllowedRepos()
	}
	for _, repo := range repos {
		some, _, err := liveClaims(repo, 0, "")
		if err != nil {
			return nil, err
		}
		claims = append(claims, some...)
	}
	return claims, nil
}

func armedStops(file string, live bool) (map[string]*StatusStop, error) {
	stops := map[string]*StatusStop{}
	if file != "" {
		var raw map[string]struct {
			ArmedAt string `json:"armed_at"`
			Reason  string `json:"reason"`
		}
		if err := readFixture("stops", file, "object keyed by claim key", &raw); err != nil {
			return nil, err
		}
		for key, s := range raw {
			stops[key] = &StatusStop{orNone(s.ArmedAt), s.Reason}
		}
	} else if live {
		armed, err := kit.ListRunStops()
		if err != nil {
			return nil, kit.Unverifiable("could not list the live per-run stops", err)
		}
		for _, s := range armed {
			stops[s.Key] = &StatusStop{stamp(s.ArmedAt), s.Reason}
		}
	}
	return stops, nil
}

// save writes this pass as a snapshot for local readers.
func (p *pass) save(part bool) error {
	dir, err := kit.StateDir()
	if err != nil {
		return fmt.Errorf("could not resolve the status.json path: %v", err)
	}
	snap := newSnapshot(p.now)
	for _, r := range append(slices.Clone(p.swept), p.reconciled...) {
		s := seen{sign: r.last, liveness: r.liveness}
		if r.blind {
			s.unseen = "could-not-check"
		} else if r.liveness == "" {
			continue // stopped, so no longer running
		} else {
			s.tier, _ = tierOf(r.claim.Tier)
			s.dispatched, _ = time.Parse(time.RFC3339, r.claim.DispatchedAt)
		}
		snap.add(r.claim, p.policy, p.now, s, liveResource(r.claim.Owner), nil, false)
	}
	slices.Sort(snap.Aggregates.BlindSources)
	if part {
		snap.Aggregates.BlindSources = append(snap.Aggregates.BlindSources, "partial claim page; other claims not measured this interval")
	}
	path := filepath.Join(dir, "supervise", "status.json")
	if err := writeSnapshot(path, snap); err != nil {
		return fmt.Errorf("could not write %s: %v", path, err)
	}
	return nil
}

func writeSnapshot(path string, snap *StatusSnapshot) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("cannot create %s: %w", dir, err)
	}
	doc, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return fmt.Errorf("cannot marshal status snapshot: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".status-*.json.tmp")
	if err != nil {
		return fmt.Errorf("cannot create a temp file in %s: %w", dir, err)
	}
	defer os.Remove(tmp.Name()) // gone already once it is renamed
	if _, err := tmp.Write(append(doc, '\n')); err != nil {
		tmp.Close()
		return fmt.Errorf("cannot write %s: %w", tmp.Name(), err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("cannot close %s: %w", tmp.Name(), err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("cannot rename %s to %s: %w", tmp.Name(), path, err)
	}
	return nil
}
