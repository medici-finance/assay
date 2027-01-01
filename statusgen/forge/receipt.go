package forge

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
)

// Receipt keeps what every read of one load was answered, so that somebody can ask later whether
// the forge still says the same without judging anything again. It holds digests, never the text.
type Receipt struct {
	mu    sync.Mutex
	reads []Read
	stray []string // programs whose answer it cannot compare
}

// Read is one read of the forge and its answer. A failed read is an answer too: whoever judged saw
// that it failed and why, and no more.
type Read struct {
	Args   []string `json:"args"`
	Digest string   `json:"digest"`
	Failed bool     `json:"failed,omitempty"`
}

func (r *Receipt) add(ctx context.Context, name string, args []string, raw []byte, err error) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if name != "deskread" || len(args) == 0 || ctx.Err() != nil {
		r.stray = append(r.stray, name)
		return
	}
	r.reads = append(r.reads, Read{slices.Clone(args), digestOf(args[0], raw, err), err != nil})
}

// Reads is every read of the load. It is an error if one of them cannot be compared later.
func (r *Receipt) Reads() ([]Read, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.stray) > 0 {
		return nil, errors.New("a read by " + strings.Join(slices.Compact(slices.Sorted(slices.Values(r.stray))), ", ") + " cannot be compared later")
	}
	return slices.Clone(r.reads), nil
}

// atOnce is how many reads Differ makes side by side.
const atOnce = 4

// Differ makes the same reads again. changed are the kinds of those that are answered otherwise
// now, unread those that nobody can tell about: the read failed, or gave only a part. by is Run of
// Need.
func Differ(ctx context.Context, was []Read, by func(ctx context.Context, name string, args ...string) ([]byte, error)) (changed, unread []string) {
	if by == nil {
		by = run
	}
	var mu sync.Mutex
	var wait sync.WaitGroup
	slots := make(chan struct{}, atOnce)
	for _, w := range was {
		wait.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			if len(w.Args) == 0 || w.Digest == "" {
				mu.Lock()
				unread = append(unread, "a read that the record does not name")
				mu.Unlock()
				return
			}
			raw, err := by(ctx, "deskread", w.Args...)
			same := ctx.Err() == nil && digestOf(w.Args[0], raw, err) == w.Digest && (err != nil) == w.Failed
			if same {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			if ctx.Err() != nil || err != nil || partial(raw) {
				unread = append(unread, w.Args[0])
			} else {
				changed = append(changed, w.Args[0])
			}
		})
	}
	wait.Wait()
	slices.Sort(changed)
	slices.Sort(unread)
	return slices.Compact(changed), slices.Compact(unread)
}

func partial(raw []byte) bool {
	var env struct {
		Partial []json.RawMessage `json:"partial"`
	}
	return json.Unmarshal(raw, &env) != nil || len(env.Partial) > 0
}

// digestOf is the digest of an answer without what differs between two reads of the same state:
// what the read cost and, of the pull requests in a list, when anything about each last moved, which
// no gate asks, and their order, which follows from that. An answer that is not JSON is compared as it is.
func digestOf(kind string, raw []byte, err error) string {
	sum := func(what string, b []byte) string {
		h := sha256.Sum256(append([]byte(what+"\x00"), b...))
		return hex.EncodeToString(h[:])
	}
	if err != nil {
		return sum("failed", []byte(err.Error()))
	}
	var env map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&env) != nil || dec.More() {
		return sum("raw", raw)
	}
	delete(env, "usage")
	if kind == "changes" {
		repos, _ := env["repos"].([]any)
		for _, r := range repos {
			repo, _ := r.(map[string]any)
			list, _ := repo["changes"].([]any)
			for _, c := range list {
				if change, ok := c.(map[string]any); ok {
					delete(change, "updatedAt")
				}
			}
			slices.SortStableFunc(list, func(a, b any) int { return cmp.Compare(numberIn(a), numberIn(b)) })
		}
	}
	b, err := json.Marshal(env)
	if err != nil {
		return sum("raw", raw)
	}
	return sum("json", b)
}

func numberIn(change any) int64 {
	c, _ := change.(map[string]any)
	n, _ := c["number"].(json.Number)
	i, _ := n.Int64()
	return i
}
