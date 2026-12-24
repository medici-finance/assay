package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/verifier"
)

// Row is a brief as statusgen's own verification queue classes it.
type Row struct {
	Brief        string `json:"brief"`
	Score        int    `json:"score"`
	Blocked      int    `json:"blockedCount"`
	Stream       string `json:"stream"`
	Status       string `json:"status"`
	Repo         string `json:"repo,omitempty"`
	Version      int    `json:"queueVersion"`
	Class        string `json:"queueClass"`
	Bucket       string `json:"queueBucket,omitempty"`
	Owner        string `json:"queueOwner,omitempty"`
	NextAct      string `json:"queueNextAct,omitempty"`
	Gate         string `json:"queueGate,omitempty"`
	Risk         bool   `json:"queueRisk"`
	Irreversible bool   `json:"queueIrreversible"`
	Valid        bool   `json:"queueValid"`
	Why          string `json:"queueWhy,omitempty"`
}

const queueVersion = 1

func (r Row) supported() bool {
	switch r.Class {
	case "judgment-dispatch", "runnable-offline", "continuation", "human-action", "dispatch-for-evidence", "unreadable", "paused", "parked":
		return r.Version == queueVersion
	}
	return false
}

// baseQueue is that queue for one root.
type baseQueue struct {
	state, reason string // off, canonical, partial, unsupported or unreadable
	rows          map[string]Row
	revision      string // the root's fetched main, when it is at it
}

func readBase(root string) (q baseQueue) {
	rows, err := gateScores(root)
	if err != nil {
		q = baseQueue{state: "unreadable", reason: err.Error()}
	} else {
		q = baseQueue{state: "canonical", rows: map[string]Row{}}
		old := 0
		for _, r := range rows {
			if r.supported() {
				q.rows[r.Brief] = r
			} else {
				old++
			}
		}
		if old > 0 {
			q.state, q.reason = "partial", fmt.Sprintf("%d row(s) carry no supported queueVersion", old)
			if len(q.rows) == 0 {
				q.state = "unsupported"
				q.reason += fmt.Sprintf(" (statusgen predates the queue contract v%d)", queueVersion)
			}
		}
	}
	return q
}

func (q *baseQueue) pin(repo, root string) {
	if at, sha, err := verifier.Snapshot(root); err == nil && (repo == "" || strings.EqualFold(at, repo)) {
		q.revision = sha
	}
}

func gateScores(root string) (rows []Row, err error) {
	bin, err := exec.LookPath(cmp.Or(strings.TrimSpace(os.Getenv("STATUSGEN_BIN")), "statusgen"))
	if err != nil {
		return nil, fmt.Errorf("statusgen is not available (%v)", err)
	}
	cmd := exec.Command(bin, "--gate-scores", "--root", root)
	cmd.Env = verifier.LaunchEnv()
	out, err := kit.OutputProcess(cmd)
	if err != nil {
		return nil, fmt.Errorf("statusgen --gate-scores failed for %s: %v", root, err)
	}
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, fmt.Errorf("cannot parse statusgen --gate-scores output for %s: %v", root, kit.OldNames(err, "main.", "verifyqueue."))
	}
	return rows, nil
}

// under holds an item back when the queue does not class it as work for a judge. It never releases one.
func (q *baseQueue) under(key, name, why string) (string, string, *planBase) {
	r, ok := q.rows[key]
	free := name == toDispatch || name == forEvidence
	switch {
	case !ok && !free:
		return name, why, nil
	case !ok:
		why = "canonical queue: no supported canonical classification for " + key
		if q.reason != "" {
			why += " (" + q.reason + ")"
		}
		return unchecked, why, &planBase{Class: "unclassified", Note: q.reason}
	}
	base := &planBase{Class: r.Class, Bucket: r.Bucket, Owner: r.Owner, NextAct: r.NextAct, Note: r.Why}
	switch {
	case !free:
	case !r.Valid || r.Class == "unreadable":
		return unchecked, "canonical queue: unreadable — " + cmp.Or(r.Why, r.NextAct), base
	case r.Class != "judgment-dispatch" && (r.Class != "human-action" || name != forEvidence):
		return queueHeld, fmt.Sprintf("canonical queue: %s (%s, owner %s): %s",
			r.Class, cmp.Or(r.Bucket, "-"), cmp.Or(r.Owner, "-"), r.NextAct), base
	}
	return name, why, base
}

// observation is what a separate planner may choose from: every item with its class, and what was not looked at.
type observation struct {
	Schema     string      `json:"schema"`
	Evaluator  string      `json:"evaluator"`
	Revision   string      `json:"revision"` // a digest of everything here but the time
	Provenance string      `json:"provenance"`
	Collected  time.Time   `json:"collected"`
	Requested  []string    `json:"requested"`
	WholeScope bool        `json:"wholeScope"`
	Coverage   []coverage  `json:"coverage"`
	Candidates []candidate `json:"candidates"`
}

type subject struct {
	Repository string `json:"repository"`
	Brief      string `json:"brief"`
	Revision   string `json:"revision"`
}

type coverage struct {
	Repository string `json:"repository"`
	Lane       string `json:"lane"`
	State      string `json:"state"`
	Reason     string `json:"reason,omitempty"`
}

type candidate struct {
	Subject subject  `json:"subject"`
	Aliases []string `json:"aliases"`
	Sources []string `json:"sources"`
	Base    Row      `json:"base"`
	Overlay string   `json:"overlay"`
	Reason  string   `json:"reason,omitempty"`
	Order   int      `json:"order"`
}

func (p *planner) observe(d *document, items []*item, queues map[string]*baseQueue) *observation {
	const awaiting = "awaiting"
	o := &observation{Schema: "verify-observation-v1", Evaluator: "verify-selection-v1",
		Provenance: "verifyloop canonical queue and overlay observation", WholeScope: d.Multi,
		Requested: []string{}, Coverage: []coverage{}, Candidates: []candidate{}}
	repos := map[string]string{}
	for i, r := range d.Roots {
		id := cmp.Or(r.Repo, r.Path, fmt.Sprintf("unresolved-root-%d", i+1))
		repos[r.Path] = id
		state := "complete"
		if r.State != healthy || r.Queue != "canonical" {
			state = "unknown"
		}
		o.Requested = append(o.Requested, id)
		o.Coverage = append(o.Coverage, coverage{id, awaiting, state, r.Reason + r.QueueReason},
			coverage{id, "evidence-repair", "unknown", "Evidence repair discovery has not been collected"})
	}
	for i, it := range items {
		root := cmp.Or(it.root, p.root)
		q := queues[root]
		if q == nil {
			q = &baseQueue{}
		}
		first := d.Items[0]
		for _, first = range d.Items {
			if first.ID == it.id {
				break
			}
		}
		o.Candidates = append(o.Candidates, candidate{
			Subject: subject{cmp.Or(it.repo, p.home, repos[root]), it.key, cmp.Or(it.sha, q.revision)},
			Aliases: []string{it.id}, Sources: []string{awaiting}, Base: q.rows[it.key],
			Overlay: cmp.Or(first.Overlay, first.Disposition, first.Kind), Reason: first.Reason, Order: i})
	}
	raw, _ := json.Marshal(o)
	o.Revision, o.Collected = "sha256:"+kit.Sha256Hex(raw), time.Now().UTC()
	return o
}
