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
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Store only content digests and delivery times; read current action text from
// the forge on every poll. Pending represents what may already have been shown,
// so stale offers can be withdrawn even when their acknowledgement was lost.
type deliveredAction struct {
	Digest string
	At     time.Time
}

// Held marks an entry carried from an earlier offer while this observation
// could not check it. The batch did not send it, so its acknowledgement must
// neither confirm the offer nor apply the withdrawal.
type pendingChange struct {
	Kind   string
	Digest string
	Held   bool `json:",omitempty"`
}

type changeState struct {
	Version   int
	Delivered map[string]deliveredAction
	Pending   map[string]pendingChange
	Receipt   string
	LastAck   string
}

// offered lists every issue that a consumer was, or may have been, told of.
func (s *changeState) offered() []string {
	ids := slices.Collect(maps.Keys(s.Delivered))
	for id := range s.Pending {
		if _, ok := s.Delivered[id]; !ok {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

type changeEvent struct {
	ID     string        `json:"id"`
	Kind   string        `json:"kind"`
	Action *changeAction `json:"action,omitempty"`
}

type changeBatch struct {
	Receipt       string          `json:"receipt,omitempty"`
	Events        []changeEvent   `json:"events"`
	CouldNotCheck []uncheckedItem `json:"could_not_check,omitempty"`
}

func withChangesState(dir string, fn func(string, *changeState) error) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// An existing scope directory is judged as found, never trusted for having been
	// created by an earlier run of this tool. Its parent is judged the same way: whoever
	// can write the parent can swap the scope directory between this check and the open.
	for _, d := range []string{filepath.Dir(dir), dir} {
		if err := checkStateDir(d); err != nil {
			return err
		}
	}
	lock, err := openStateFile(filepath.Join(dir, "lock"), true)
	if err != nil {
		return err
	}
	// The lock file carries no data, and closing it releases the lock, so
	// neither the unlock nor the close has an error the caller could act on.
	defer func() { _ = lock.Close() }()
	if err := deskkit.TryLockExclusive(lock); err != nil {
		return fmt.Errorf("cannot acquire inbox cursor lock: %w", err)
	}
	defer func() { _ = deskkit.UnlockFile(lock) }()
	path := filepath.Join(dir, "cursor.json")
	s := changeState{Version: 1, Delivered: make(map[string]deliveredAction)}
	raw, err := readStateFile(path)
	if err == nil {
		var saved changeState
		if err := json.Unmarshal(raw, &saved); err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		if saved.Version != 1 || saved.Delivered == nil || (saved.Receipt != "") != (len(saved.Pending) > 0) {
			return fmt.Errorf("invalid inbox cursor %s", path)
		}
		s = saved
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return fn(path, &s)
}

func readStateFile(path string) ([]byte, error) {
	f, err := openStateFile(path, false)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(f)
}

func saveChanges(path string, state *changeState) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".cursor-*")
	if err != nil {
		return err
	}
	// After a successful rename the temporary name no longer exists, so this
	// cleanup fails by design on the success path.
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err = json.NewEncoder(tmp).Encode(state); err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	// Flush the directory entry as well on filesystems that support it.
	if dir, err := os.Open(filepath.Dir(path)); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}

func acknowledgeChanges(path string, state *changeState, receipt string, now time.Time) error {
	if receipt != "" && receipt == state.LastAck {
		return nil
	}
	if receipt == "" || receipt != state.Receipt {
		return deskkit.Refused("unknown or superseded delivery receipt; read changes again")
	}
	for id, change := range state.Pending {
		if change.Held {
			// The offer may have been shown by an earlier batch, but this receipt
			// never carried it. An empty digest matches no observation, so the act
			// is offered again (or withdrawn) once a later poll can check it.
			if prior, ok := state.Delivered[id]; !ok || change.Kind != "withdrawn" {
				state.Delivered[id] = deliveredAction{At: cmp.Or(prior.At, now.UTC())}
			}
			continue
		}
		if change.Kind == "withdrawn" {
			delete(state.Delivered, id)
		} else {
			state.Delivered[id] = deliveredAction{Digest: change.Digest, At: now.UTC()}
		}
	}
	state.LastAck, state.Receipt, state.Pending = receipt, "", nil
	return saveChanges(path, state)
}

// calculatePending compares against both the last successful delivery and the
// unacknowledged offer. A retry reproduces the same event. A superseding
// observation replaces it, including when an earlier change has since reverted.
// A held ID (its issue or repository could not be checked) is neither offered
// nor withdrawn: its delivered baseline stays and an earlier offer is carried.
func calculatePending(s *changeState, snap changeSnapshot, now time.Time, remindAfter time.Duration) map[string]pendingChange {
	live := snap.live
	next := make(map[string]pendingChange)
	for id, action := range live {
		// The title is context for a human, outside the delivery identity.
		action.Title = ""
		raw, _ := json.Marshal(action)
		sum := digest(string(raw))
		pending, offered := s.Pending[id]
		acked, delivered := s.Delivered[id]
		var kind string
		switch {
		case offered && sum == pending.Digest:
			kind = pending.Kind
		case offered:
			kind = "changed"
		case !delivered:
			kind = "ready"
		case sum != acked.Digest:
			kind = "changed"
		case remindAfter > 0 && now.Sub(acked.At) >= remindAfter:
			kind = "reminder"
		default:
			continue
		}
		next[id] = pendingChange{Kind: kind, Digest: sum}
	}
	for id := range s.Delivered {
		if _, ok := live[id]; !ok && !snap.held(id) {
			next[id] = pendingChange{Kind: "withdrawn"}
		}
	}
	for id, pending := range s.Pending {
		if _, ok := live[id]; ok {
			continue
		}
		if snap.held(id) {
			pending.Held = true
			next[id] = pending
		} else {
			next[id] = pendingChange{Kind: "withdrawn"}
		}
	}
	return next
}

func deliverChanges(out io.Writer, path string, s *changeState, snap changeSnapshot, now time.Time, remindAfter time.Duration) error {
	live := snap.live
	next := calculatePending(s, snap, now, remindAfter)
	if !maps.Equal(next, s.Pending) {
		var nonce [16]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return err
		}
		s.Receipt, s.Pending = hex.EncodeToString(nonce[:]), next
		// Stage before output. A crash or broken pipe can re-offer this exact
		// receipt; only explicit acknowledgement advances the delivery baseline.
		if err := saveChanges(path, s); err != nil {
			return err
		}
	}
	result := changeBatch{Receipt: s.Receipt, Events: make([]changeEvent, 0, len(next)), CouldNotCheck: snap.unchecked}
	// Withdraw stale instructions first, then present live acts in the inbox's
	// urgency/age order. A stable ID breaks ties across repositories.
	ids := slices.Collect(maps.Keys(next))
	slices.SortFunc(ids, func(x, y string) int {
		a, xLive := live[x]
		b, yLive := live[y]
		switch {
		case xLive && !yLive:
			return 1
		case !xLive && yLive:
			return -1
		default:
			return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(a.createdAt, b.createdAt), cmp.Compare(x, y))
		}
	})
	for _, id := range ids {
		if snap.held(id) {
			// Never re-present an offer this observation could not verify.
			continue
		}
		e := changeEvent{ID: id, Kind: next[id].Kind}
		if action, ok := live[id]; ok {
			e.Action = &action
		}
		result.Events = append(result.Events, e)
	}
	return json.NewEncoder(out).Encode(result)
}
