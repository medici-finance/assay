package deskkit

// readahead.go — several forge reads in flight at once, for a command whose answer needs all of
// them.
//
// A read-check-write command mostly waits for the forge. Reads that do not depend on each other
// can share one wait, but the order in which a command JUDGES what it read is part of its
// contract: the first condition that fails names itself. So this type moves only the reading. Each
// read is handed over before it is needed and gives back a getter, and the command calls the
// getters in the order it always judged in. An error stays with its own read and is seen only when
// that read's turn comes.
//
// Three rules hold here:
//
//   - The number of requests in flight is bounded by ForgeReadWidth, the same number a pool that
//     shares one App token is held to (width.go).
//   - A read whose bound cannot be established, or whose backend is not safe to share between
//     goroutines, is made on demand, one at a time, exactly as before.
//   - Nothing here retries, caches between commands, or decides anything.
//
// A final re-read before a write is a new read: hand it over only after Wait.

import (
	"sync"
)

// ForgeReadWidth is how many requests one command may have in flight on the shared App token: the
// measured secondary-limit trip point with its margin, as for a token-bound pool. A trip point that
// is set but unreadable gives 1, never the wider default.
func ForgeReadWidth() int {
	trip, _, err := tokenConcurrencyTrip()
	if err != nil {
		return 1
	}
	return max(trip/tokenConcurrencyMargin, 1)
}

// ReadAhead holds one command's reads. Make one with NewReadAhead.
type ReadAhead struct {
	forge Forge
	width int
	wg    sync.WaitGroup

	mu      sync.Mutex
	free    int
	waiting []readTicket
	stopped bool
}

// readTicket is one read waiting for room, in the order the reads were handed over.
type readTicket struct {
	requests int
	start    chan bool
}

// NewReadAhead returns the reads of one command against f.
func NewReadAhead(f Forge) *ReadAhead {
	r := &ReadAhead{forge: f, width: 1}
	if width := ForgeReadWidth(); width > 1 {
		if together, ok := readsTogether(f); ok {
			r.forge, r.width = together, width
		}
	}
	r.free = r.width
	return r
}

// Forge is the forge the reads should go through. On a backend that is read one request at a time
// it is the one NewReadAhead was given.
func (r *ReadAhead) Forge() Forge { return r.forge }

// Ahead hands over a read that makes up to requests requests at once, and returns the getter of its
// answer. The read is made once however often the getter is called.
func Ahead[T any](r *ReadAhead, requests int, read func() (T, error)) func() (T, error) {
	once := sync.OnceValues(read)
	if r.width == 1 {
		return once
	}
	requests = min(max(requests, 1), r.width)
	start := r.queue(requests)
	done := make(chan struct{})
	r.wg.Go(func() {
		defer close(done)
		if <-start {
			defer r.release(requests)
			_, _ = once()
		}
	})
	return func() (T, error) {
		<-done
		return once()
	}
}

// Visibility asks for repo's live visibility now and returns the fetcher PublicRepoGate reads it
// through: the same forge, whose first answer for repo is the one already asked for.
func (r *ReadAhead) Visibility(repo ForgeRepo) ForgeRepoInfoFetcher {
	inner, role, checked := r.forge, "", false
	if o, ok := r.forge.(*outboundForge); ok {
		inner, role, checked = o.Forge, o.role, true
	}
	var f Forge = visibilityRead{Forge: inner, repo: repo,
		read: Ahead(r, 1, func() (string, error) { return inner.RepoVisibility(repo) })}
	if checked {
		f = OutboundChecked(f, role)
	}
	return ForgeRepoInfoFetcher{Forge: f}
}

type visibilityRead struct {
	Forge
	repo ForgeRepo
	read func() (string, error)
}

func (v visibilityRead) RepoVisibility(repo ForgeRepo) (string, error) {
	if repo == v.repo {
		return v.read()
	}
	return v.Forge.RepoVisibility(repo)
}

// Wait returns when every read handed over so far has finished.
func (r *ReadAhead) Wait() { r.wg.Wait() }

// Stop keeps the reads that have not started from being made, for a command that already has its
// answer. It does not wait for the ones in flight.
func (r *ReadAhead) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopped = true
	for _, t := range r.waiting {
		t.start <- false
	}
	r.waiting = nil
}

func (r *ReadAhead) queue(requests int) <-chan bool {
	t := readTicket{requests, make(chan bool, 1)}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		t.start <- false
		return t.start
	}
	r.waiting = append(r.waiting, t)
	r.admit()
	return t.start
}

func (r *ReadAhead) release(requests int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.free += requests
	r.admit()
}

// admit starts the reads there is room for, first come first served. Callers hold mu.
func (r *ReadAhead) admit() {
	for len(r.waiting) > 0 && r.waiting[0].requests <= r.free {
		r.free -= r.waiting[0].requests
		r.waiting[0].start <- true
		r.waiting = r.waiting[1:]
	}
}

// readsTogether returns f over a copy of its GitHub backend that sends the independent requests of
// one read together, and false for a backend that is not one (GitLab's keeps what it learned about
// accounts in plain maps, so its reads stay one at a time). The client is built here, before any
// goroutine can race to build it.
func readsTogether(f Forge) (Forge, bool) {
	copied := func(g *GitHubForge) *GitHubForge {
		cp := *g
		cp.together = true
		_, _ = cp.restClient() // a missing token is refused by name at the first read
		return &cp
	}
	switch w := f.(type) {
	case *GitHubForge:
		return copied(w), true
	case *outboundForge:
		if g, ok := w.Forge.(*GitHubForge); ok {
			return &outboundForge{Forge: copied(g), role: w.role}, true
		}
	}
	return f, false
}

// startTogether runs the parts of one read that do not need each other: all at once when the
// backend was set up for it (readsTogether), and then it returns when all have finished. Otherwise
// it does nothing, and each part runs when it is asked for.
func (g *GitHubForge) startTogether(parts ...func()) {
	if !g.together {
		return
	}
	var wg sync.WaitGroup
	for _, part := range parts {
		wg.Go(part)
	}
	wg.Wait()
}

// recordReads is a forge that has already read everything one attestation record is checked
// against: the issue once, its edit history and its label history.
type recordReads struct {
	Forge
	repo   ForgeRepo
	number int
	issue  func() (*Issue, error)
	trust  func() (*TrustPayload, error)
	labels func() ([]LabelEvent, error)
}

// withRecordReads returns f with record number's three reads made together, when f's backend was
// set up for it (readsTogether). Otherwise it returns f, and the reads are made one at a time.
func withRecordReads(f Forge, repo ForgeRepo, number int) Forge {
	g, ok := backendOf(f).(*GitHubForge)
	if !ok || !g.together {
		return f
	}
	r := recordReads{Forge: f, repo: repo, number: number,
		issue:  sync.OnceValues(func() (*Issue, error) { return f.GetIssueTyped(repo, number, TargetIssue) }),
		trust:  sync.OnceValues(func() (*TrustPayload, error) { return f.IssueTrustEvents(repo, number) }),
		labels: sync.OnceValues(func() ([]LabelEvent, error) { return f.ListIssueLabelEvents(repo, number) }),
	}
	g.startTogether(func() { _, _ = r.issue() }, func() { _, _ = r.trust() }, func() { _, _ = r.labels() })
	return r
}

func (r recordReads) GetIssueTyped(repo ForgeRepo, number int, kind TargetKind) (*Issue, error) {
	if repo == r.repo && number == r.number && kind == TargetIssue {
		return r.issue()
	}
	return r.Forge.GetIssueTyped(repo, number, kind)
}

func (r recordReads) IssueTrustEvents(repo ForgeRepo, number int) (*TrustPayload, error) {
	if repo == r.repo && number == r.number {
		return r.trust()
	}
	return r.Forge.IssueTrustEvents(repo, number)
}

func (r recordReads) ListIssueLabelEvents(repo ForgeRepo, number int) ([]LabelEvent, error) {
	if repo == r.repo && number == r.number {
		return r.labels()
	}
	return r.Forge.ListIssueLabelEvents(repo, number)
}
