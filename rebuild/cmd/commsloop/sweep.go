package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/comms"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// record is any line of the journal that is JSON.
type record struct {
	Time        time.Time        `json:"time"`
	Kind        string           `json:"kind"`
	ID          string           `json:"id"`
	Cell        string           `json:"cell"`
	From        comms.SenderID   `json:"from"`
	To          comms.Lane       `json:"to"`
	Verb        string           `json:"verb"`
	Class       string           `json:"class"`
	Assertion   *comms.Assertion `json:"assertion"`
	Action      string           `json:"action"`
	AssignClass string           `json:"assignClass"`
	AssignRisk  bool             `json:"assignRisk"`
	MsgID       string           `json:"msgId"`
	SessionID   string           `json:"sessionId"`
	Refusal     string           `json:"refusal"`
}

type finding struct{ kind, id, detail string }

type report struct {
	cell      string
	since     time.Time
	trust     comms.Trust
	threshold int

	checked, refused int
	findings         []finding
	unchecked        []string
	seen             map[string]bool // ids of the messages in this window
	refusals         [2]tally        // by sender, by lane
}

// tally counts refusals by name and then by kind.
type tally map[string]map[string]int

func (t tally) add(cell, role, kind string) {
	key := cell + "/" + role
	if key == "/" {
		key = "(unattributed)"
	}
	if t[key] == nil {
		t[key] = map[string]int{}
	}
	t[key][kind]++
}

func sweep(args []string) error {
	fs := flag.NewFlagSet("commsloop sweep", flag.ContinueOnError)
	cell := fs.String("cell", "", "the cell slug to sweep (required)")
	since := fs.Duration("since", 0, "only reconcile records/held items newer than this duration ago (0 = no floor)")
	threshold := fs.Int("refusal-threshold", 10, "gateway refusals from one sender, or on one lane pair, within the window "+
		"at which a refusal-threshold finding is reported (negative disables)")
	if err := fs.Parse(args); err != nil {
		return kit.Refused("commsloop sweep: " + err.Error())
	}
	queue := comms.Queue(env(envQueue))
	if strings.TrimSpace(*cell) == "" {
		return kit.Refused("commsloop sweep: --cell is required")
	} else if queue == "" {
		return kit.Refusedf("commsloop sweep: %s is not set — no queue root to sweep", envQueue)
	}
	r := &report{cell: *cell, threshold: *threshold, seen: map[string]bool{}, refusals: [2]tally{{}, {}}}
	if r.threshold == 0 {
		r.threshold = 10
	}
	if path := env(envTrust); path != "" {
		var err error
		if r.trust, err = comms.LoadTrust("commsloop sweep", path); err != nil {
			return err
		}
	}
	if *since > 0 {
		r.since = time.Now().UTC().Add(-*since)
	}
	r.read(queue)

	state := "checked-clean"
	if len(r.unchecked) > 0 {
		state = "could-not-check"
	} else if len(r.findings) > 0 {
		state = "checked-failed"
	}
	fmt.Printf("commsloop sweep: cell=%s state=%s checked=%d refused=%d findings=%d could-not-check=%d\n",
		r.cell, state, r.checked, r.refused, len(r.findings), len(r.unchecked))
	for _, f := range r.findings {
		fmt.Printf("  FINDING %s id=%s: %s\n", f.kind, f.id, f.detail)
	}
	for _, c := range r.unchecked {
		fmt.Printf("  COULD-NOT-CHECK: %s\n", c)
	}
	for _, f := range r.findings {
		err := filer().File(fmt.Sprintf("lane-violation sweep: %s (cell %s, id %s)", f.kind, r.cell, f.id),
			fmt.Sprintf("The daily lane-violation sweep found a %s.", f.kind), "cell: "+r.cell, "id: "+f.id, "detail: "+f.detail)
		if err != nil {
			fmt.Fprintf(os.Stderr, "commsloop sweep: could not file issue for %s finding %s: %v\n", f.kind, f.id, err)
		}
	}
	if len(r.unchecked) > 0 {
		return kit.Unverifiable(fmt.Sprintf("commsloop sweep: cell %s: could not check — %s", r.cell, strings.Join(r.unchecked, "; ")), nil)
	} else if len(r.findings) > 0 {
		return kit.Refusedf("commsloop sweep: cell %s: %d finding(s) — see filed issues", r.cell, len(r.findings))
	}
	return nil
}

func (r *report) blind(format string, a ...any) {
	r.unchecked = append(r.unchecked, fmt.Sprintf(format, a...))
}

func (r *report) find(kind, id, format string, a ...any) {
	r.findings = append(r.findings, finding{kind, id, fmt.Sprintf(format, a...)})
}

func (r *report) ours(cells ...string) bool {
	for _, c := range cells {
		if c == r.cell {
			return true
		}
	}
	return false
}

func (r *report) old(t time.Time) bool { return !r.since.IsZero() && t.Before(r.since) }

func (r *report) read(queue comms.Queue) {
	held, err := queue.Held()
	if err != nil {
		r.blind("cannot read held mailbox: %v", err)
	}
	for _, h := range held {
		if e := h.Envelope; !r.old(h.HeldAt) && r.ours(e.From.Cell, e.To.Cell) {
			r.message(e.ID, e.From, e.To, e.Verb, &e.Sig)
		}
	}
	plain, records := r.journal(queue.Journal())
	for _, p := range plain {
		if !r.old(p.Time) && r.ours(p.From.Cell, p.To.Cell) {
			r.message(p.ID, p.From, p.To, p.Verb, nil)
		}
	}
	var spawns []record
	for _, rec := range records {
		if !rec.Time.IsZero() && r.old(rec.Time) {
			continue
		}
		switch rec.Kind {
		case "landed", "quarantined":
			if r.ours(rec.From.Cell, rec.To.Cell) {
				r.message(rec.ID, rec.From, rec.To, rec.Verb, rec.Assertion)
			}
		case "spawn":
			if r.ours(rec.Cell) {
				spawns = append(spawns, rec)
			}
		case comms.JournalRefused:
			if !r.ours(rec.Cell, rec.From.Cell, rec.To.Cell) {
				continue
			}
			if !comms.KnownRefusal(rec.Refusal) {
				r.blind("journal.log: refusal record %s carries unrecognised refusal kind %q", rec.ID, rec.Refusal)
				continue
			}
			r.checked++
			r.refused++
			r.refusals[0].add(rec.From.Cell, rec.From.Role, rec.Refusal)
			r.refusals[1].add(rec.To.Cell, rec.To.Role, rec.Refusal)
		default:
			r.blind("journal.log: record %s carries unrecognised kind %q", rec.ID, rec.Kind)
		}
	}
	for _, s := range spawns {
		r.spawn(s)
	}
	if r.threshold > 0 {
		r.breaches("sender", r.refusals[0])
		r.breaches("lane", r.refusals[1])
	}
}

// message checks a message against today's lanes and, when its record holds the assertion, against today's keys.
func (r *report) message(id string, from comms.SenderID, to comms.Lane, verb string, sig *comms.Assertion) {
	r.seen[id] = true
	r.checked++
	if !comms.Allowed(from, verb, to) {
		r.find("lane-violation", id, "(%s/%s -> %s/%s) verb %q is not permitted by the CURRENT compiled lane ACL",
			from.Cell, from.Role, to.Cell, to.Role, verb)
	}
	if sig == nil || sig.Cell == "" {
		return
	}
	if r.trust == nil {
		r.blind("message %s: cannot re-verify its recorded assertion — no trust store configured (%s)", id, envTrust)
	} else if err := r.trust.VerifyIdentity(*sig); err != nil {
		r.find("invalid-assertion", id, "recorded assertion for cell %q no longer verifies: %v", sig.Cell, err)
	}
}

// spawn checks that a session came from a message of this window, by an action the table allows.
func (r *report) spawn(s record) {
	r.checked++
	var reasons []string
	say := func(format string, a ...any) { reasons = append(reasons, fmt.Sprintf(format, a...)) }
	if s.MsgID == "" || !r.seen[s.MsgID] {
		say("traces to no landed/quarantined message id %q seen in this sweep's window", s.MsgID)
	}
	class := s.AssignClass
	if class == "" {
		class = routine
	}
	if _, known := tiers[s.Action]; !known {
		say("action %q is not in the closed action vocabulary", s.Action)
	} else if _, err := assign(s.Action, class, s.AssignRisk); err != nil {
		say("no legal assign-table row for (action=%s class=%s risk=%v): %v", s.Action, class, s.AssignRisk, err)
	}
	if len(reasons) == 0 {
		return
	}
	id := s.SessionID
	if id == "" {
		id = s.ID
	}
	r.find("orphan-spawn", id, "spawned session %s (msgId=%q): %s", id, s.MsgID, strings.Join(reasons, "; "))
}

func (r *report) breaches(axis string, t tally) {
	for _, who := range kit.SortedKeys(t) {
		total, parts := 0, []string(nil)
		for _, kind := range kit.SortedKeys(t[who]) {
			total += t[who][kind]
			parts = append(parts, fmt.Sprintf("%s=%d", kind, t[who][kind]))
		}
		if total >= r.threshold {
			r.find("refusal-threshold", axis+":"+who, "%d gateway refusal(s) for %s %s in the sweep window (threshold %d): %s",
				total, axis, who, r.threshold, strings.Join(parts, ", "))
		}
	}
}

var landedLine = regexp.MustCompile(`^(\S+) landed id=(\S+) from=([^/\s]+)/(\S+) to=([^/\s]+)/(\S+) verb=(\S+)\b`)

// journal reads both kinds of line: what commsloop writes on delivery, and JSON.
func (r *report) journal(path string) (plain, records []record) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		r.blind("cannot open %s: %v", path, err)
		return nil, nil
	}
	defer f.Close()
	var corrupt []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		bad := func(format string, a ...any) {
			corrupt = append(corrupt, fmt.Sprintf("%s:%d: %s", filepath.Base(path), n, fmt.Sprintf(format, a...)))
		}
		if line == "" {
			continue
		}
		if line[0] == '{' {
			var rec record
			if json.Unmarshal([]byte(line), &rec) != nil || rec.Kind == "" || rec.ID == "" {
				bad("does not parse as a structured sweep record")
				continue
			}
			records = append(records, rec)
			continue
		}
		m := landedLine.FindStringSubmatch(line)
		if m == nil {
			bad("unrecognised line shape")
			continue
		}
		t, err := time.Parse(time.RFC3339, m[1])
		if err != nil {
			bad("bad timestamp %q: %v", m[1], err)
			continue
		}
		plain = append(plain, record{Time: t, ID: m[2], From: comms.SenderID{Cell: m[3], Role: m[4]},
			To: comms.Lane{Cell: m[5], Role: m[6]}, Verb: m[7]})
	}
	if err := sc.Err(); err != nil {
		r.blind("truncated/unreadable read of %s: %v", path, err)
	}
	r.unchecked = append(r.unchecked, corrupt...)
	return plain, records
}
