package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	alive        = "ALIVE"
	neverStarted = "NEVER-STARTED"
	silent       = "HEARTBEAT-EXPIRED"
	overCap      = "OVER-WALL-CAP"
	notChecked   = "COULD-NOT-CHECK"
)

// policy is how long a run may take to start, to stay silent, and to go on. Zero means no limit.
type policy struct {
	start, silence time.Duration
	cap            map[string]time.Duration // by tier
}

// policyOverrideFile is liveness.json in the state directory.
type policyOverrideFile struct {
	ScheduleToStart string            `json:"scheduleToStart,omitempty"`
	StartToClose    map[string]string `json:"startToClose,omitempty"`
	HeartbeatGap    string            `json:"heartbeatGap,omitempty"`
}

func tierOf(s string) (string, error) {
	switch t := strings.ToLower(strings.TrimSpace(s)); t {
	case "local", "cheap", "session", "human":
		return t, nil
	}
	return "", fmt.Errorf("unrecognised tier %q (want one of: local, cheap, session, human)", s)
}

func loadPolicy() (policy, error) {
	p := policy{start: 10 * time.Minute, silence: 20 * time.Minute,
		cap: map[string]time.Duration{"local": 20 * time.Minute, "cheap": 90 * time.Minute, "session": 90 * time.Minute}}
	dir, err := kit.StateDir()
	if err != nil {
		return p, kit.Unverifiable("cannot resolve the desk-tools state directory for liveness.json", err)
	}
	path := filepath.Join(dir, "liveness.json")
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return p, nil
	} else if err != nil {
		return p, kit.Unverifiable("cannot read "+path, err)
	}
	var f policyOverrideFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return p, kit.Unverifiable("cannot parse "+path+" as liveness policy JSON", err)
	}
	read := func(into *time.Duration, name, s string) error {
		d, err := time.ParseDuration(s)
		if err != nil {
			return kit.Unverifiable(path+": "+name+" "+s+" is not a duration", err)
		}
		*into = d
		return nil
	}
	if f.ScheduleToStart != "" {
		if err := read(&p.start, "scheduleToStart", f.ScheduleToStart); err != nil {
			return p, err
		}
	}
	if f.HeartbeatGap != "" {
		if err := read(&p.silence, "heartbeatGap", f.HeartbeatGap); err != nil {
			return p, err
		}
	}
	for _, name := range kit.SortedKeys(f.StartToClose) {
		tier, err := tierOf(name)
		if err != nil {
			return p, kit.Unverifiable(path+": startToClose key "+name+": "+err.Error(), err)
		}
		var d time.Duration
		if err := read(&d, "startToClose["+name+"]", f.StartToClose[name]); err != nil {
			return p, err
		}
		p.cap[tier] = d
	}
	return p, nil
}

// sign is the last thing seen of a run; its time is zero when nothing was.
type sign struct {
	at   time.Time
	what string
}

func (p policy) judge(tier string, dispatched time.Time, s sign, now time.Time) string {
	since := func(t time.Time, limit time.Duration) bool { return limit > 0 && now.Sub(t) > limit }
	switch {
	case s.at.IsZero() && since(dispatched, p.start):
		return neverStarted
	case s.at.IsZero():
		return alive
	case since(s.at, p.cap[tier]):
		return overCap
	case since(s.at, p.silence):
		return silent
	}
	return alive
}

// look finds the last sign of a run since it was dispatched. unseen says why that could not be checked.
type look func(c claimRecord, dispatched time.Time) (s sign, unseen string, err error)

type observationRecord struct {
	CouldNotCheck bool   `json:"couldNotCheck,omitempty"`
	Error         string `json:"error,omitempty"`
	At            string `json:"at,omitempty"`
	Via           string `json:"via,omitempty"`
}

func fixtureLook(path string) (look, error) {
	var seen map[string]observationRecord
	if err := readFixture("observations", path, "object keyed by claim key", &seen); err != nil {
		return nil, err
	}
	return func(c claimRecord, _ time.Time) (sign, string, error) {
		o := seen[c.Key]
		if o.CouldNotCheck {
			return sign{}, or(strings.TrimSpace(o.Error), "could-not-check"), nil
		}
		if strings.TrimSpace(o.At) == "" {
			return sign{}, "", nil
		}
		at, err := time.Parse(time.RFC3339, o.At)
		if err != nil {
			return sign{}, "", fmt.Errorf("observation `at` %q is not RFC3339: %w", o.At, err)
		}
		return sign{at, o.Via}, "", nil
	}, nil
}

// probes look for signs of a run in the audit log, on its branch and on its change.
type probes struct{ heads map[string]string }

func newProbes() probes { return probes{map[string]string{}} }

func (p probes) look(c claimRecord, since time.Time) (best sign, unseen string, _ error) {
	var first error
	for _, probe := range []func(claimRecord, time.Time) (sign, error){auditSign, p.branchSign, changeSign} {
		s, err := probe(c, since)
		if err != nil && first == nil {
			first = err
		} else if err == nil && s.at.After(best.at) {
			best = s
		}
	}
	if best.at.IsZero() && first != nil {
		unseen = "liveness: no observable event and a probe could not check " + c.Item + ": " + first.Error()
	}
	return best, unseen, nil
}

func auditSign(c claimRecord, since time.Time) (best sign, err error) {
	session, repo := strings.TrimSpace(c.Owner), strings.TrimSpace(c.Repo)
	if session == "" && (repo == "" || c.PR <= 0) {
		return best, nil
	}
	entries, err := kit.LoadEntries()
	if err != nil {
		return best, kit.Unverifiable("AuditProbe: cannot read the audit trail for "+c.Item, err)
	}
	for _, e := range entries {
		at, err := time.Parse(time.RFC3339, e.TS)
		mine := session != "" && e.SessionTag == session || repo != "" && c.PR > 0 && e.Repo == repo && e.PR != nil && *e.PR == c.PR
		if err == nil && mine && at.After(since) && at.After(best.at) {
			best = sign{at, "audit line"}
		}
	}
	return best, nil
}

// branchSign counts a branch seen for the first time as moved just now.
func (p probes) branchSign(c claimRecord, _ time.Time) (none sign, err error) {
	branch, repo := strings.TrimSpace(c.Branch), strings.TrimSpace(c.Repo)
	if branch == "" || repo == "" {
		return none, nil
	}
	remote, err := branchRemote(repo)
	if err != nil {
		return none, kit.Unverifiable("BranchProbe: cannot list "+repo+" for branch "+branch, err)
	}
	refs, err := remote.Refs()
	if err != nil {
		return none, kit.Unverifiable("BranchProbe: cannot list "+repo+" for branch "+branch, err)
	}
	head := ""
	for _, r := range refs {
		if r.Name().String() == "refs/heads/"+branch {
			head = r.Hash().String()
		}
	}
	if head == "" || p.heads[c.Item] == head {
		return none, nil
	}
	p.heads[c.Item] = head
	return sign{time.Now().UTC(), "branch sha moved"}, nil
}

func changeSign(c claimRecord, since time.Time) (none sign, err error) {
	repo := strings.TrimSpace(c.Repo)
	if repo == "" || c.PR <= 0 {
		return none, nil
	}
	at, err := changeUpdated(repo, c.PR)
	if err != nil {
		return none, kit.Unverifiable("PRProbe: cannot read "+repo+" PR "+strconv.Itoa(c.PR), err)
	}
	if !at.After(since) {
		return none, nil
	}
	return sign{at, "PR updated"}, nil
}

// changeUpdated is zero for a change that does not exist or has no time.
func changeUpdated(slug string, number int) (at time.Time, err error) {
	f, repo, err := openForge(slug)
	if errors.Is(err, errNoSlug) {
		return at, kit.Unverifiable("housePRReader: "+slug+" is not owner/name", nil)
	} else if err != nil {
		return at, err
	}
	pr, err := f.GetPullRequest(repo, number)
	if forge.NotFound(err) {
		return at, nil
	} else if err != nil || pr.UpdatedAt == "" {
		return at, err
	}
	if at, err = time.Parse(time.RFC3339, pr.UpdatedAt); err != nil {
		return at, kit.Unverifiable("housePRReader: unparseable updated_at "+pr.UpdatedAt, err)
	}
	return at, nil
}
