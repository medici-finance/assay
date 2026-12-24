package main

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/ruling"
)

func changesCommand() *cobra.Command {
	var consumer, receipt string
	var remind time.Duration
	cmd := &cobra.Command{Use: "changes [owner/repo ...]", Short: "report changes to human actions since this consumer's last delivery",
		Long: "Print JSON with events and a receipt. After successful delivery, pass that receipt to --ack with the same consumer and repository set. An empty events array needs no acknowledgement. Withdrawn events cancel a previous request.\n\nAn issue or repository whose action state could not be checked is listed under could_not_check with its owner and the act that clears it, and is also reported on stderr. It yields no event and keeps its earlier delivery state, so it is never offered as ready and never withdrawn on a guess; the events that did verify are still delivered. Exit 6 means no repository could be read at all.",
		Args: cobra.ArbitraryArgs}
	cmd.Flags().StringVar(&consumer, "consumer", "default", "stable delivery destination or reader name")
	cmd.Flags().StringVar(&receipt, "ack", "", "accept this receipt after successful delivery")
	cmd.Flags().DurationVar(&remind, "remind-after", 0, "repeat an outstanding action after this much time since its last delivery (0 disables)")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		kit.PerfCommand(verbs, "changes")
		if cmd.Flags().Changed("ack") && receipt == "" {
			return refuse("deskinbox: --ack needs a delivery receipt")
		}
		if strings.TrimSpace(consumer) == "" || remind < 0 {
			return refuse("deskinbox: provide a nonempty --consumer and a nonnegative --remind-after")
		}
		if err := begin("changes"); err != nil {
			return err
		}
		if err := runChanges(args, consumer, receipt, remind); err != nil {
			say("deskinbox changes: %s", ruling.Clean(err.Error()))
			return kit.Exit(kit.ExitCodeOf(err))
		}
		return nil
	}
	return cmd
}

func runChanges(args []string, consumer, receipt string, remind time.Duration) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	repos, err := resolveRepos(args, cwd)
	if err != nil {
		return err
	}
	if len(repos) == 0 {
		return kit.Refused("no repositories resolved")
	}
	if err := checkRepos(repos); err != nil {
		return err
	}
	repos = slices.Compact(slices.Sorted(slices.Values(repos)))
	root, err := kit.StateDir()
	if err != nil {
		return err
	}
	scope := kit.Sha256Hex([]byte(consumer + "\x00" + strings.Join(repos, "\x00")))
	c, err := openCursor(filepath.Join(root, "inbox-changes", scope))
	if err != nil {
		return err
	}
	defer c.close()
	if receipt != "" {
		return c.acknowledge(receipt)
	}
	seen, err := observe(repos)
	if err != nil {
		return err
	}
	for _, u := range seen.unchecked {
		say("deskinbox changes: could-not-check %s (%s): %s", ruling.Clean(u.ID), ruling.Clean(u.Owner), ruling.Clean(u.Act))
	}
	return c.deliver(seen, remind)
}

type changeAction struct {
	at       item
	Title    string `json:"title,omitempty"`
	Owner    string `json:"owner"`
	Act      string `json:"act"`
	Verify   string `json:"verify,omitempty"`
	Evidence string `json:"evidence,omitempty"`
	URL      string `json:"url,omitempty"`
}

type uncheckedItem struct {
	ID    string `json:"id"`
	Owner string `json:"owner"`
	Act   string `json:"act"`
}

// observation is what waits for the human now, and what could not be told.
type observation struct {
	live      map[string]changeAction
	unchecked []uncheckedItem
}

// held reports that an issue, or its whole repository, could not be checked.
func (o observation) held(id string) bool {
	return slices.ContainsFunc(o.unchecked, func(u uncheckedItem) bool { return u.ID == id || strings.HasPrefix(id, u.ID+"#") })
}

func observe(repos []string) (observation, error) {
	q := readQueue(repos, func(labels []string) bool { return escalated(labels) || hasLabel(labels, kit.VerifyGateLabel) })
	if len(q.failed) >= len(repos) {
		return observation{}, kit.Unverifiable("incomplete discovery for "+q.failed[0].repo, q.failed[0].err)
	}
	o := observation{live: map[string]changeAction{}}
	hold := func(id, what string, err error) {
		o.unchecked = append(o.unchecked, uncheckedItem{id, "reader", "Retry the read; " + what + " failed: " + firstRunes(ruling.Clean(err.Error()), 200)})
	}
	for _, f := range q.failed {
		hold(f.repo, "listing the open issues", f.err)
	}
	for _, it := range q.items {
		a, err := readAction(it.repo, it.Number)
		if err != nil {
			hold(it.id(), "the issue observation", err)
			continue
		}
		switch a.state {
		case "ready":
			if a.owner == "human" {
				o.live[it.id()] = changeAction{it, a.title, a.owner, a.act, a.verify, a.evidence, a.url}
			}
		case "prepare", "stale", "closed", "screened":
		default:
			o.unchecked = append(o.unchecked, uncheckedItem{it.id(), a.owner, a.act})
		}
	}
	slices.SortFunc(o.unchecked, func(a, b uncheckedItem) int { return strings.Compare(a.ID, b.ID) })
	return o, nil
}

type deliveredAction struct {
	Digest string
	At     time.Time
}

type pendingChange struct {
	Kind   string
	Digest string
	Held   bool `json:",omitempty"`
}

// changeState is the cursor file of one consumer and one set of repositories.
type changeState struct {
	Version   int
	Delivered map[string]deliveredAction
	Pending   map[string]pendingChange
	Receipt   string
	LastAck   string
}

type cursor struct {
	changeState
	path string
	lock *os.File
}

func (c *cursor) close() {
	_ = kit.UnlockFile(c.lock)
	_ = c.lock.Close()
}

// openState is kit.OpenRegular with this file's name in what it refuses.
func openState(path string, create bool) (*os.File, error) {
	f, err := kit.OpenRegular(path, create)
	if at := (*os.PathError)(nil); errors.As(err, &at) && strings.HasPrefix(at.Op, "open ") {
		at.Op = "open inbox cursor state"
	} else if err != nil && strings.HasSuffix(err.Error(), "must be regular") {
		err = fmt.Errorf("inbox cursor state %s is not a regular file", path)
	} else if err != nil && strings.HasSuffix(err.Error(), "a reparse point") {
		err = fmt.Errorf("inbox cursor state %s must not be a reparse point", path)
	}
	return f, err
}

func checkStateDir(dir string) error {
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("inbox cursor scope %s is not a directory", dir)
	}
	return checkPrivate(dir, st)
}

func openCursor(dir string) (*cursor, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	for _, d := range []string{filepath.Dir(dir), dir} {
		if err := checkStateDir(d); err != nil {
			return nil, err
		}
	}
	lock, err := openState(filepath.Join(dir, "lock"), true)
	if err != nil {
		return nil, err
	}
	if err := kit.TryLockExclusive(lock); err != nil {
		_ = lock.Close()
		return nil, fmt.Errorf("cannot acquire inbox cursor lock: %w", err)
	}
	c := &cursor{changeState{Version: 1, Delivered: map[string]deliveredAction{}}, filepath.Join(dir, "cursor.json"), lock}
	if err := c.load(); err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

func (c *cursor) load() error {
	f, err := openState(c.path, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	var saved changeState
	if err := json.Unmarshal(raw, &saved); err != nil {
		return fmt.Errorf("read %s: %w", c.path, err)
	}
	if saved.Version != 1 || saved.Delivered == nil || (saved.Receipt != "") != (len(saved.Pending) > 0) {
		return fmt.Errorf("invalid inbox cursor %s", c.path)
	}
	c.changeState = saved
	return nil
}

func (c *cursor) save() error {
	dir := filepath.Dir(c.path)
	tmp, err := os.CreateTemp(dir, ".cursor-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err = json.NewEncoder(tmp).Encode(c.changeState); err == nil {
		err = tmp.Sync()
	}
	if err := cmp.Or(err, tmp.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), c.path); err != nil {
		return err
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func (c *cursor) acknowledge(receipt string) error {
	if receipt == c.LastAck {
		return nil
	}
	if receipt != c.Receipt {
		return kit.Refused("unknown or superseded delivery receipt; read changes again")
	}
	for id, change := range c.Pending {
		prior, known := c.Delivered[id]
		switch {
		case change.Held && known && change.Kind == "withdrawn": // still delivered, as far as anyone knows
		case change.Held:
			at := prior.At
			if at.IsZero() {
				at = started.UTC()
			}
			c.Delivered[id] = deliveredAction{At: at}
		case change.Kind == "withdrawn":
			delete(c.Delivered, id)
		default:
			c.Delivered[id] = deliveredAction{change.Digest, started.UTC()}
		}
	}
	c.LastAck, c.Receipt, c.Pending = receipt, "", nil
	return c.save()
}

// pending compares what is live with what was delivered and what is offered but not acknowledged.
func (c *cursor) pending(seen observation, remind time.Duration) map[string]pendingChange {
	next := map[string]pendingChange{}
	for id, action := range seen.live {
		action.Title = "" // a new title is no new request
		raw, _ := json.Marshal(action)
		digest := kit.Sha256Hex(raw)
		offered, isOffered := c.Pending[id]
		acked, isAcked := c.Delivered[id]
		kind := ""
		switch {
		case isOffered && digest == offered.Digest:
			kind = offered.Kind
		case isOffered:
			kind = "changed"
		case !isAcked:
			kind = "ready"
		case digest != acked.Digest:
			kind = "changed"
		case remind > 0 && started.Sub(acked.At) >= remind:
			kind = "reminder"
		default:
			continue
		}
		next[id] = pendingChange{Kind: kind, Digest: digest}
	}
	gone := func(id string) bool { _, live := seen.live[id]; return !live }
	for id := range c.Delivered {
		if gone(id) && !seen.held(id) {
			next[id] = pendingChange{Kind: "withdrawn"}
		}
	}
	for id, p := range c.Pending {
		if gone(id) && seen.held(id) {
			p.Held = true
			next[id] = p
		} else if gone(id) {
			next[id] = pendingChange{Kind: "withdrawn"}
		}
	}
	return next
}

type changeEvent struct {
	ID     string        `json:"id"`
	Kind   string        `json:"kind"`
	Action *changeAction `json:"action,omitempty"`
}

func (c *cursor) deliver(seen observation, remind time.Duration) error {
	next := c.pending(seen, remind)
	if !maps.Equal(next, c.Pending) {
		var nonce [16]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return err
		}
		c.Receipt, c.Pending = hex.EncodeToString(nonce[:]), next
		if err := c.save(); err != nil {
			return err
		}
	}
	result := struct {
		Receipt       string          `json:"receipt,omitempty"`
		Events        []changeEvent   `json:"events"`
		CouldNotCheck []uncheckedItem `json:"could_not_check,omitempty"`
	}{c.Receipt, []changeEvent{}, seen.unchecked}
	for id, change := range next {
		if seen.held(id) {
			continue
		}
		e := changeEvent{ID: id, Kind: change.Kind}
		if a, live := seen.live[id]; live {
			e.Action = &a
		}
		result.Events = append(result.Events, e)
	}
	slices.SortFunc(result.Events, func(a, b changeEvent) int {
		if a.Action == nil || b.Action == nil { // what is withdrawn comes first
			live := map[bool]int{true: 1}
			return cmp.Or(cmp.Compare(live[a.Action != nil], live[b.Action != nil]), strings.Compare(a.ID, b.ID))
		}
		x, y := a.Action.at, b.Action.at
		return cmp.Or(cmp.Compare(x.rank, y.rank), strings.Compare(x.CreatedAt, y.CreatedAt), strings.Compare(a.ID, b.ID))
	})
	return json.NewEncoder(os.Stdout).Encode(result)
}
