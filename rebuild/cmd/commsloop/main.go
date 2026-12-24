// commsloop delivers the messages that commsgw admitted, holds the ones a human must see, and sweeps the record of both.
package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/claim"
	"github.com/medici-finance/assay/rebuild/internal/comms"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

const (
	envQueue = "ASSAY_COMMS_QUEUE_DIR"
	envTrust = "ASSAY_COMMS_TRUST_STORE"
)

func main() {
	kit.Main(kit.Command{Name: "commsloop", NoStartup: true, NoGuard: true, Report: kit.PrintError, Run: func(args []string) error {
		if len(args) == 0 {
			return drain()
		}
		if args[0] == "sweep" {
			return sweep(args[1:])
		}
		return kit.Refusedf("commsloop: unknown subcommand %q (want: sweep, or no args for the drain loop)", args[0])
	}})
}

func env(key string) string { return strings.TrimSpace(os.Getenv(key)) }

func filer() comms.Filer {
	return comms.Filer(cmp.Or(env("ASSAY_COMMS_REPO"), "medici-finance/assay"))
}

type loop struct {
	queue  comms.Queue
	router router
	filer  comms.Filer
	claims claim.Dir
	parked map[string]bool // failed or handed to a human; not tried again in this run
	run    string
}

func drain() error {
	l := &loop{queue: comms.Queue(env(envQueue)), filer: filer(), parked: map[string]bool{}, run: "run-" + randomHex(12)}
	if l.queue == "" {
		return kit.Refusedf("commsloop: inert — %s is not set (config-off default: no queue root, no drain)", envQueue)
	}
	err := kit.Guard()
	if err != nil {
		return err
	}
	if _, err := kit.StateDir(); err != nil {
		return kit.Unverifiable("commsloop: cannot resolve the desk state dir (HOME missing?)", err)
	}
	if l.claims, err = claim.Default(); err != nil {
		return err
	}
	if l.router, err = newRouter(env("ASSAY_COMMS_CELL"), l.filer); err != nil {
		return err
	}
	if os.Getenv(kit.EnvLoop) == "" {
		_ = os.Setenv(kit.EnvLoop, "commsloop")
	}
	if err := kit.Guard(); err != nil && !kit.IsDisabled(err) {
		return err
	} else if err != nil {
		say("stop: %s — recovery skipped (kill switch armed before boot)", err)
		return nil
	}
	say(`recover: skipped — not the sole live conductor of lineage ""@"" (a live sibling holds it, or the lineage cannot be ` +
		`locked); a prior-run claim may be a LIVE sibling's, not a crashed run's`)
	for {
		if err := kit.Guard(); kit.IsDisabled(err) {
			say("stop: %s", err)
			return nil
		} else if err != nil {
			return err
		}
		delivered, err := l.pass()
		if err != nil {
			say("select-error: %v", err)
		}
		if !delivered {
			say("idle")
			time.Sleep(time.Minute)
		}
	}
}

func say(format string, a ...any) { fmt.Fprintf(os.Stderr, format+"\n", a...) }

type item struct {
	comms.Envelope
	id, class string
}

func (l *loop) waiting() (items []item, err error) {
	if err := kit.Guard(); err != nil {
		return nil, fmt.Errorf("commsloop: %w", err)
	}
	accepted, err := l.queue.Accepted()
	if err != nil {
		return nil, fmt.Errorf("commsloop: accepted-queue at %s is unreachable: %w", l.queue, err)
	}
	for _, a := range accepted {
		it := item{a.Envelope, "commsmsg/" + a.Envelope.ID, cmp.Or(a.Envelope.Class, "routine")}
		if len(it.Payload) > 0 { // the reader sees it compact
			if it.Payload, err = json.Marshal(it.Payload); err != nil {
				return nil, fmt.Errorf("commsloop: cannot carry accepted message %s as a drain item: %w", it.ID, err)
			}
		}
		items = append(items, it)
	}
	return items, nil
}

// pass handles messages until it has delivered one, so that the stop flags are read between any two deliveries.
func (l *loop) pass() (delivered bool, err error) {
	items, err := l.waiting()
	if err != nil {
		return false, err
	}
	for _, it := range items {
		if l.parked[it.id] {
			continue
		}
		tier, reason := l.route(it)
		if tier == human {
			say("routed-human: %s", it.id)
			l.landed(it, "ROUTE_HUMAN", l.hold(it, reason))
			l.parked[it.id] = true
			continue
		}
		if workref.Negotiated(it.id) {
			err = kit.Unverifiable("loopengine: negotiated work requires selected durable subject admission", nil)
		} else {
			say("claim: BOUND %s — evidence consulted is the claims dir ONLY (no WorkEvidence probe configured); "+
				"open/merged PRs and the board row were NOT checked", it.id)
			var g claim.Grant
			if g, err = l.claims.Acquire(claim.Claim{Kind: "dispatch", Item: it.id}); err == nil && !g.Acquired {
				continue
			}
		}
		if err != nil {
			say("claim-error: %s: %v", it.id, err)
			l.parked[it.id] = true
			continue
		}
		say("claimed: %s", it.id)
		l.journal("claim", kit.ResultOK, it, tier, "", "")
		if err := l.deliver(it); err != nil {
			l.undelivered(it, tier)
			continue
		}
		l.journal("dispatch", kit.ResultOK, it, tier, "", "")
		if !l.landed(it, "PASS", l.land(it, reason)) {
			l.parked[it.id] = true
		}
		return true, nil
	}
	return false, nil
}

// deliver puts the notice in the addressee's mailbox, unless they have acknowledged it already.
func (l *loop) deliver(it item) error {
	failed := func(note string, err error) error {
		return kit.Unverifiable(fmt.Sprintf("commsloop: could-not-deliver %s to %s/%s mailbox%s", it.ID, it.To.Cell, it.To.Role, note), err)
	}
	acked, err := l.queue.IsAcked(it.To, it.ID)
	if err != nil {
		return failed("", fmt.Errorf("comms/server: addressee mailbox acknowledgement could not be read: %v", err))
	}
	if acked {
		return nil
	}
	n := comms.Notice{ID: it.ID, From: it.From, Verb: it.Verb, Class: it.class, Payload: it.Payload, Sent: it.Sent}
	if err := l.queue.Deliver(it.To, n); err != nil {
		return failed(" (item stays queued, nothing landed)", fmt.Errorf("comms/server: addressee mailbox write failed: %v", err))
	}
	return nil
}

func (l *loop) land(it item, reason string) error {
	if err := l.queue.AppendJournal(fmt.Sprintf("%s landed id=%s from=%s/%s to=%s/%s verb=%s (%s, no session fired)",
		time.Now().UTC().Format(time.RFC3339), it.ID, it.From.Cell, it.From.Role, it.To.Cell, it.To.Role, it.Verb, reason)); err != nil {
		return err
	}
	return l.queue.RemoveAccepted(it.ID)
}

func (l *loop) hold(it item, reason string) error {
	if err := l.queue.Hold(it.Envelope, reason, time.Now().UTC(), l.filer); err != nil {
		return err
	}
	return l.queue.RemoveAccepted(it.ID)
}

// landed records how a message ended.
func (l *loop) landed(it item, verdict string, err error) bool {
	if err != nil {
		say("filed-and-continued: %s (%v)", it.id, err)
		l.journal("land", kit.ResultRefused, it, "", verdict, fmt.Sprintf("land failed: %v — filed and continued", err))
		return false
	}
	say("landed: %s (%s)", it.id, verdict)
	l.journal("land", kit.ResultOK, it, "", verdict, "")
	return true
}

// undelivered gives the claim back and leaves the message in the queue. A mailbox that cannot be read or written is
// never retried: nothing shows that a second write would be safe.
func (l *loop) undelivered(it item, t tier) {
	const why = "exit 6 a precondition could not be positively verified — fail closed; the engine does not re-attempt a write it could not prove safe"
	say("retry-stop: %s attempt 1 — class=refusal NOT retryable — %s", it.id, why)
	summary := it.id + ": dispatch failed after 1 attempt(s) (waited 0s) — class=refusal stop=non-retryable — " + why
	_ = kit.Log(kit.Entry{Tool: "loopengine", Verb: "retry", Result: kit.ResultRefused, Detail: summary})
	say("dispatch-error: %s: %s", it.id, summary)
	l.landed(it, "BLOCKED", fmt.Errorf("commsloop: unexpected verdict %q for message %s", "BLOCKED", it.ID))
	_ = l.claims.Release(it.id)
	l.journal("release", kit.ResultOK, it, t, "", "dispatch failed — claim released")
	l.parked[it.id] = true
}

func (l *loop) journal(event, result string, it item, t tier, outcome, note string) {
	detail, _ := json.Marshal(struct {
		Loop    string `json:"loop"`
		Item    string `json:"item"`
		RunID   string `json:"runID"`
		Tier    tier   `json:"tier,omitempty"`
		Outcome string `json:"outcome,omitempty"`
		Note    string `json:"note,omitempty"`
	}{"commsloop", it.id, l.run, t, outcome, note})
	_ = kit.Log(kit.Entry{Tool: "loopengine", Verb: event, Result: result, Detail: string(detail)})
}

var errLane = errors.New("commsloop: lane ACL denies this message at the routing boundary")

// lane checks the message again, in case something other than commsgw wrote it to the queue.
func lane(e comms.Envelope) error {
	from, to := e.From.Role, e.To.Role
	switch {
	case e.From.Cell == e.To.Cell:
		if !comms.Allowed(e.From, e.Verb, e.To) {
			return fmt.Errorf("%w: within-cell (%s -> %s) verb %q", errLane, from, to, e.Verb)
		}
	case !comms.CrossPair(from, to):
		return fmt.Errorf("%w: cross-cell pair (%s -> %s) is not permitted", errLane, from, to)
	case !slices.Contains(comms.CrossVerbs, e.Verb):
		return fmt.Errorf("%w: cross-cell verb %q is not in the allow-set", errLane, e.Verb)
	}
	return nil
}
