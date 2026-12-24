package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/loop"
	"github.com/medici-finance/assay/rebuild/internal/preflight"
)

const healthy = "healthy"

// document is the whole plan. Text and JSON are both printed from it.
type document struct {
	Observation *observation `json:"candidateObservation,omitempty"`
	Version     int          `json:"version"`
	Multi       bool         `json:"multiRoot"`
	BaseQueue   string       `json:"baseQueue"`
	Roots       []planRoot   `json:"roots"`
	Items       []planItem   `json:"items"`
	Counts      counts       `json:"counts"`
	Skipped     int          `json:"skippedRoots"`
	Complete    bool         `json:"complete"`
	Gaps        []string     `json:"gaps"`
}

type planRoot struct {
	Repo        string `json:"repo,omitempty"`
	Path        string `json:"path,omitempty"`
	State       string `json:"state"` // healthy, skipped or unreadable
	Reason      string `json:"reason,omitempty"`
	Queue       string `json:"queue"`
	QueueReason string `json:"queueReason,omitempty"`
}

type planBase struct {
	Class   string `json:"class"`
	Bucket  string `json:"bucket,omitempty"`
	Owner   string `json:"owner,omitempty"`
	NextAct string `json:"nextAct,omitempty"`
	Note    string `json:"note,omitempty"`
}

type planItem struct {
	ID          string    `json:"id"`
	Repo        string    `json:"repo,omitempty"`
	Root        string    `json:"root,omitempty"`
	Kind        string    `json:"kind"`
	Disposition string    `json:"disposition,omitempty"`
	Reason      string    `json:"reason,omitempty"`
	Tier        string    `json:"tier,omitempty"`
	Authority   string    `json:"authority"`
	Wake        string    `json:"wake,omitempty"`
	Prompt      string    `json:"prompt,omitempty"`
	Invocation  string    `json:"invocation,omitempty"`
	Overlay     string    `json:"overlay,omitempty"`
	Base        *planBase `json:"base,omitempty"`
	shown       string    // the prompt as text shows it
}

type counts struct {
	Awaiting      int `json:"awaiting"`
	Dispatchable  int `json:"dispatchable"`
	ForEvidence   int `json:"forEvidence"`
	Bucketed      int `json:"bucketed"`
	Wait          int `json:"wait"`
	CouldNotCheck int `json:"couldNotCheck"`
}

func field(s string) string { return loop.PlanField(s) }

// document reads every root and decides on every item.
func (p *planner) document(all, withBase bool) (*document, error) {
	d := &document{Version: 1, Multi: all, BaseQueue: "off", Complete: true, Gaps: []string{}}
	if withBase {
		d.BaseQueue = "on"
	}
	if all {
		if strings.TrimSpace(p.sha) != "" {
			return nil, kit.Refused("refused: --sha names ONE merged-main SHA but the plan spans every " + kit.EnvRoots +
				" root, each with its own main — pass --root to narrow to one")
		}
		roots, err := kit.Roots()
		if err != nil {
			return nil, err
		}
		for _, r := range roots {
			d.Roots = append(d.Roots, p.examine(r))
		}
	} else {
		d.Roots = []planRoot{{Repo: p.home, Path: p.root, State: healthy, Queue: "off"}}
	}
	gap := func(format string, a ...any) { d.Gaps = append(d.Gaps, fmt.Sprintf(format, a...)) }
	queues := map[string]*baseQueue{}
	usable := 0
	for i := range d.Roots {
		r := &d.Roots[i]
		if r.State != healthy {
			d.Skipped++
			gap("root %s %s: %s — its queue is NOT in this plan", cmp.Or(r.Repo, r.Path), r.State, r.Reason)
			if withBase {
				r.Queue, r.QueueReason = "unreadable", "root not read: "+r.State
			}
			continue
		}
		if usable++; withBase {
			stop := p.session.Phase("base-queue")
			q := readBase(r.Path)
			stop()
			q.pin(r.Repo, r.Path)
			queues[r.Path], r.Queue, r.QueueReason = &q, q.state, q.reason
		}
	}
	for _, r := range d.Roots {
		if withBase && r.State == healthy && r.Queue != "canonical" {
			gap("canonical queue for %s is %s: %s", cmp.Or(r.Repo, r.Path), r.Queue, r.QueueReason)
		}
	}
	d.Complete = len(d.Gaps) == 0
	var items []*item
	if usable > 0 {
		var err error
		if items, err = p.queue(d); err != nil {
			return nil, kit.Unverifiable("cannot read the Awaiting queue", err)
		}
	}
	d.Counts.Awaiting = len(items)
	stop := p.session.Phase("classify")
	defer stop()
	for _, it := range items {
		var q *baseQueue
		if withBase {
			if q = queues[cmp.Or(it.root, p.root)]; q == nil {
				q = &baseQueue{reason: "root not read"}
			}
		}
		one, err := p.decide(it, q)
		if err != nil {
			return nil, err
		}
		d.Items = append(d.Items, one)
		switch one.Kind {
		case toDispatch:
			d.Counts.Dispatchable++
		case forEvidence:
			d.Counts.ForEvidence++
		case bucketed:
			d.Counts.Bucketed++
		}
	}
	d.Counts.Wait, d.Counts.CouldNotCheck = len(d.in(waiting)), len(d.in(unchecked))
	if withBase {
		d.Observation = p.observe(d, items, queues)
	}
	return d, nil
}

func (p *planner) examine(r kit.Root) planRoot {
	out := planRoot{Repo: r.Repo, State: healthy, Queue: "off"}
	path, err := r.Resolve()
	if err != nil {
		out.State, out.Reason = "unreadable", err.Error()
		return out
	}
	out.Path = path
	stop := p.session.Phase("preflight")
	err = p.admit(path)
	stop()
	if err != nil {
		out.State, out.Reason = "skipped", err.Error()
	}
	return out
}

// queue reads the items of every healthy root, and settles which of them may not be dispatched as things are now.
func (p *planner) queue(d *document) (items []*item, err error) {
	p.now = time.Now().UTC()
	stop := p.session.Phase("queue-scan")
	for _, r := range d.Roots {
		if r.State != healthy {
			continue
		}
		repo := r.Repo
		if !d.Multi {
			repo = ""
		}
		var more []*item
		if more, err = p.readRoot(repo, r.Path); err != nil {
			if d.Multi {
				err = fmt.Errorf("root %s (%s): %w", r.Repo, r.Path, err)
			}
			break
		}
		items = append(items, more...)
	}
	stop()
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(items, func(a, b *item) int { return a.class() - b.class() })
	if p.reads != nil {
		p.reads.targets = map[string][]*item{}
		for _, it := range items {
			if it.unread == "" {
				slug := cmp.Or(it.repo, p.home)
				p.reads.targets[slug] = append(p.reads.targets[slug], it)
			}
		}
	}
	for _, it := range items {
		if it.unread != "" {
			continue
		}
		err := errOffline
		if p.reads != nil {
			it.awaiting, err = p.reads.pendingEvidence(it, cmp.Or(it.root, p.root), cmp.Or(it.repo, p.home), p.now)
		}
		if err != nil {
			it.unread = "pending Evidence: " + firstLine(err)
		}
	}
	for _, it := range items {
		if it.unread == "" && it.awaiting == "" {
			it.unread = p.environment(it)
		}
	}
	return items, nil
}

// environment says what of the things an item's run needs is missing here.
func (p *planner) environment(it *item) string {
	root := cmp.Or(it.root, p.root)
	base := p.worlds[abs(root)]
	if base == nil {
		return "environment could-not-check: no admitted prerequisite record for root " + abs(root)
	}
	raw, err := os.ReadFile(filepath.Join(root, it.brief))
	if err != nil || it.brief == "" {
		if it.brief == "" {
			err = errors.New("item " + it.id + " names no brief to read prerequisites from")
		} else {
			err = fmt.Errorf("cannot read the brief's prerequisites: %w", err)
		}
		return "environment could-not-check: " + firstLine(err)
	}
	var commands []string
	for _, r := range verifyRows(plainSection(string(raw))) {
		if r.byRunner() && r.refused() == "" {
			commands = append(commands, r.command())
		}
	}
	spec := preflight.SpecFromBrief(root, string(raw), commands)
	spec.Repo, spec.Base = cmp.Or(it.repo, p.home), base
	if abs(root) == abs(p.root) && kit.IsFullSHA(p.sha) {
		spec.Source = p.sha
	}
	if admission := preflight.Admit(spec); !admission.Ready() {
		return admission.Reason()
	}
	return ""
}

const bucketed = "bucketed"

func (p *planner) decide(it *item, q *baseQueue) (planItem, error) {
	out := planItem{ID: it.id, Repo: it.repo, Root: it.root, Authority: "none"}
	if p.runner != "" && it.implementer != "" && implementedBy(it.implementer, p.runner, func(a, b string) bool { return a == b }) {
		out.Kind = "refused"
		out.Reason = fmt.Sprintf("refused: author == runner for %s — %q implemented it and may not verify it (brief %s)", it.id, p.runner, it.brief)
		return out, nil
	}
	name, why := it.place()
	overlay := name
	if q != nil {
		if name, why, out.Base = q.under(it.key, name, why); name != overlay {
			out.Overlay = overlay
		}
	}
	out.Disposition, out.Reason, out.Kind, out.Tier = name, why, name, "local"
	switch name {
	case forEvidence:
		out.Authority, out.Prompt, out.shown = "evidence-only", it.evidencePrompt(why, false), it.evidencePrompt(field(why), true)
	case toDispatch:
		out.Authority, out.Wake = "flip", strings.TrimSpace(it.wake.reason)
		out.Prompt, out.shown = it.prompt(false), it.prompt(true)
	default:
		if out.Kind = bucketed; it.human {
			out.Tier = "human"
		}
		return out, nil
	}
	out.Invocation = it.invocation()
	return out, checkIsolation(out.Prompt)
}

// invocation is the command that dispatches a verifier into another repository than the brief's.
func (it *item) invocation() string {
	if it.source == "" || it.sourceRoot == "" || it.root == "" || it.brief == "" {
		return ""
	}
	return fmt.Sprintf("deskdispatch %s --kit verifier --repo %s --root %s --claim-root %s --brief %s --model <actual-model> --tier <selected-tier>",
		word(it.key), word(it.source), word(it.sourceRoot), word(it.root), word(filepath.Join(it.root, it.brief)))
}

const plainLetters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/-_.:+@"

func word(w string) string {
	if w != "" && strings.Trim(w, plainLetters) == "" {
		return w
	}
	return kit.ShellSingleQuote(w)
}

func (d *document) in(name string) (out []planItem) {
	for _, it := range d.Items {
		if it.Kind == bucketed && it.Disposition == name {
			out = append(out, it)
		}
	}
	return out
}

const evidenceOnly = "Evidence-only (never flip-eligible)"

func (d *document) print() {
	usable := 0
	if d.Multi {
		fmt.Printf("verify-desk plan: %d configured root(s) (%s)\n", len(d.Roots), kit.EnvRoots)
	}
	for _, r := range d.Roots {
		repo, path, reason := field(r.Repo), field(r.Path), field(r.Reason)
		if r.State == healthy {
			usable++
		}
		switch {
		case !d.Multi:
		case r.State == "unreadable":
			fmt.Printf("-- root %s: could-not-check — skipped: %s\n", repo, reason)
		case r.State != healthy:
			fmt.Printf("-- root %s (%s): PREFLIGHT RED — skipped: %s\n", repo, path, reason)
		default:
			fmt.Printf("-- root %s (%s): preflight green\n", repo, path)
		}
	}
	for _, r := range d.Roots {
		if d.BaseQueue == "on" && r.State == healthy && r.Queue != "canonical" {
			fmt.Printf("-- canonical queue %s (%s): %s — %s\n", field(cmp.Or(r.Repo, r.Path)), field(r.Path), r.Queue, field(r.QueueReason))
		}
	}
	across := ""
	if d.Multi && usable > 0 {
		across = fmt.Sprintf(" across %d root(s)", usable)
	}
	fmt.Printf("verify-desk plan: %d brief(s) awaiting%s (tier-1 first, oldest-first within class)\n", d.Counts.Awaiting, across)
	for _, it := range d.Items {
		switch it.Kind {
		case "refused":
			fmt.Printf("\n-- %s: REFUSED (%s) — needs a different runner\n", field(it.ID), field(it.Reason))
		case toDispatch:
			fmt.Printf("\n=== DISPATCH %s ===\n%s\n", it.heading(), it.body())
			if it.Wake != "" {
				fmt.Printf("wake: %s\n", field(it.Wake))
			}
		}
	}
	for _, it := range d.Items {
		if it.Kind == forEvidence {
			fmt.Printf("\n=== DISPATCH-FOR-EVIDENCE %s — ROUTE-HUMAN: %s — %s ===\n%s\n", it.heading(), field(it.Reason), evidenceOnly, it.body())
		}
	}
	if d.Counts.ForEvidence > 0 {
		fmt.Printf("\nverify-desk plan: %d dispatch-for-evidence (Evidence rows + outcome sidecar only; flip never)\n", d.Counts.ForEvidence)
	}
	fmt.Printf("\nverify-desk plan: %d dispatchable, %d deferred/bucketed (not offline-convertible this run)\n", d.Counts.Dispatchable, d.Counts.Bucketed)
	for _, b := range buckets {
		members := d.in(b.name)
		if len(members) == 0 {
			continue
		}
		heading, before, after := b.name, "", ""
		switch b.name {
		case forHuman:
			heading, after = heading+" / ROUTE-HUMAN", " — "+evidenceOnly
		case waiting:
			before = "WAIT "
		}
		fmt.Printf("\n-- %s (%d): %s\n", heading, len(members), b.why)
		for _, m := range members {
			if m.Reason != "" || b.name == waiting {
				fmt.Printf("   %s%s — %s%s\n", before, field(m.ID), field(m.Reason), after)
			} else {
				fmt.Printf("   %s\n", field(m.ID))
			}
		}
	}
	fmt.Printf("\nverify-desk plan: wait=%d dispatchable=%d could-not-check=%d\n",
		d.Counts.Wait+len(d.in(merging)), d.Counts.Dispatchable, d.Counts.CouldNotCheck)
}

func (it planItem) heading() string {
	h := field(it.ID) + " (tier=" + it.Tier + ")"
	if it.Root != "" {
		h += " root=" + field(it.Root)
	}
	return h
}

func (it planItem) body() string {
	if it.Invocation == "" {
		return it.shown
	}
	return "cross-repository dispatch (claims and lands in " + field(it.Repo) + "; verifies the deliverable): " + field(it.Invocation) + "\n" + it.shown
}
