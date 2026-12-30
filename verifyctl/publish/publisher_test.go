package publish

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/verifyctl/token/githubtest"
)

func newPublisher(t *testing.T) (*Publisher, *bed, *hub) {
	b, h := newBed(t), newHub(t)
	return &Publisher{Records: b.r, Checks: h.c, Budget: h.c.Budget, Interval: time.Millisecond, Now: func() time.Time { return h.now },
		Named: func(context.Context) (map[string]string, error) { return map[string]string{}, nil }}, b, h
}

func TestCheckRunFollowsTheRecord(t *testing.T) {
	p, b, h := newPublisher(t)
	b.add(1)
	b.hook("pre-receive", "exit 1")
	if err := p.cycle(ctx); err == nil || len(h.Runs) != 0 {
		t.Fatalf("a Check Run links to a record that is not published: %v", err)
	}
	b.unhook("pre-receive")
	h.Repos["r"] = append(h.Repos["r"], strings.Repeat("a", 40))
	if err := p.cycle(ctx); err != nil {
		t.Fatal(err)
	}
	h.one("completed", "success", "PASS")
	b.holds(1)
}

func TestReadiness(t *testing.T) {
	p, b, h := newPublisher(t)
	if err := p.Ready(nil); err != nil {
		t.Fatal(err)
	}
	b.add(1)
	run := func() {
		c, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		defer cancel()
		_ = p.Start(c)
	}
	run()
	if err := p.Ready(nil); err != nil {
		t.Fatalf("after a good pass: %v", err)
	}
	remote := filepath.Join(b.dir, "remote.git")
	_ = os.Rename(remote, remote+".down")
	p.note(p.cycle(ctx))
	if err := p.Ready(nil); err != nil {
		t.Errorf("a short outage: %v", err)
	}
	h.now = h.now.Add(patience + time.Second)
	p.note(p.cycle(ctx))
	if err := p.Ready(nil); err == nil {
		t.Error("a long outage goes unnoticed")
	}
	_ = os.Rename(remote+".down", remote)
	p.note(p.cycle(ctx))
	if err := p.Ready(nil); err != nil {
		t.Error(err)
	}
	b.git(remote, "update-ref", "refs/heads/main", "main~1")
	p.note(p.cycle(ctx))
	if err := p.Ready(nil); !errors.Is(err, ErrStore) {
		t.Errorf("a removed record: %v", err)
	}
}

// After its volume was replaced the store is short of records until the first good look.
func TestComparedOnlyAfterTheRecordsCameBack(t *testing.T) {
	p, b, _ := newPublisher(t)
	d := b.add(1)[0]
	if err := p.cycle(ctx); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(string(b.r.Out), strings.TrimPrefix(d, "sha256:")+".json")); err != nil {
		t.Fatal(err)
	}
	again := &Publisher{Records: p.Records, Budget: p.Budget, Now: p.Now, Named: p.Named}
	remote := filepath.Join(b.dir, "remote.git")
	_ = os.Rename(remote, remote+".down")
	if err := again.cycle(ctx); err == nil || again.Compared() == nil {
		t.Errorf("compared with a repository that is down: %v", err)
	}
	_ = os.Rename(remote+".down", remote)
	if err := again.cycle(ctx); err != nil || again.Compared() != nil {
		t.Fatalf("%v, %v", err, again.Compared())
	}
	if _, err := b.r.Out.Read(d); err != nil {
		t.Error(err)
	}
}

func TestRecordThatNobodyHasIsReported(t *testing.T) {
	p, b, _ := newPublisher(t)
	d := b.add(1)
	lost := "sha256:" + strings.Repeat("e", 64)
	p.Named = func(context.Context) (map[string]string, error) {
		return map[string]string{d[0]: "vr-1", lost: "vr-2"}, nil
	}
	err := p.cycle(ctx)
	if !errors.Is(err, ErrStore) || !strings.Contains(err.Error(), "vr-2") || strings.Contains(err.Error(), "vr-1") {
		t.Errorf("lost record: %v", err)
	}
	b.holds(1) // the others go out all the same
}

func TestRateLimitHoldsEverything(t *testing.T) {
	p, b, h := newPublisher(t)
	b.add(1)
	h.Force = func(*http.Request) *githubtest.Reply {
		return &githubtest.Reply{Status: 429, Message: "Too many requests", Header: map[string]string{"Retry-After": "300"}}
	}
	_ = p.cycle(ctx)
	asked := len(h.Log)
	h.Force = nil
	if err := p.cycle(ctx); !errors.Is(err, ErrBudget) || len(h.Log) != asked {
		t.Errorf("sent %d more requests: %v", len(h.Log)-asked, err)
	}
	h.now = h.now.Add(301 * time.Second)
	if err := p.cycle(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestTokensAreCachedUntilTheyAreOld(t *testing.T) {
	h := newHub(t)
	get := func() string {
		tok, err := h.c.Token(ctx, "O/r")
		if err != nil {
			t.Fatal(err)
		}
		return tok.Value
	}
	first := get()
	h.now = h.now.Add(49 * time.Minute)
	if get() != first {
		t.Error("minted again too early")
	}
	h.now = h.now.Add(2 * time.Minute)
	if get() == first {
		t.Error("a token about to expire was handed out")
	}
}
