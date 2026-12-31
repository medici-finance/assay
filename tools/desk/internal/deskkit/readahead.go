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
//     shares one App token is held to (width.go), over all commands of the host (hostreads.go).
//   - A read whose bound cannot be established, or whose backend is not safe to share between
//     goroutines, is made on demand, one at a time, exactly as before.
//   - Nothing here retries, caches between commands, or decides anything.
//
// A final re-read before a write is a new read: make it only after Wait.
//
// Reads sent together are answered in any order. When one read says whether another can still be
// believed (an edit history and the text it vouches for), the second must be sent only after the
// first has been answered.

import "sync"

// ForgeReadWidth is how many requests may be in flight on the shared App token: the measured
// secondary-limit trip point with its margin, as for a token-bound pool. A trip point that is set
// but unreadable gives 1, never the wider default.
func ForgeReadWidth() int {
	trip, _, err := tokenConcurrencyTrip()
	if err != nil {
		return 1
	}
	return max(trip/tokenConcurrencyMargin, 1)
}

// ReadAhead holds one command's reads. Make one with NewReadAhead, and Stop it.
type ReadAhead struct {
	forge  Forge
	inTurn bool // every read is made on demand
	wg     sync.WaitGroup

	mu       sync.Mutex
	slots    *readSlots
	first    bool // the request a command may always send is in flight
	inFlight int
	waiting  []chan readPermit // in the order the reads were handed over
	stopped  bool
}

// readPermit lets one request be in flight: the one every command may send, or a host lock.
type readPermit struct {
	ok, first bool
	slot      int
}

// NewReadAhead returns the reads of one command against f.
func NewReadAhead(f Forge) *ReadAhead {
	r := &ReadAhead{forge: f, inTurn: true}
	width := ForgeReadWidth()
	if width == 1 {
		return r
	}
	together, ok := readsTogether(f, r)
	if !ok {
		return r
	}
	slots, err := openReadSlots(width)
	if err != nil {
		return r
	}
	slots.takeHome()
	r.forge, r.slots, r.inTurn = together, slots, false
	return r
}

// Forge is the forge the reads should go through. On a backend that is read one request at a time
// it is the one NewReadAhead was given.
func (r *ReadAhead) Forge() Forge { return r.forge }

// Ahead hands over a read and returns the getter of its answer. The read is made once however
// often the getter is called.
func Ahead[T any](r *ReadAhead, read func() (T, error)) func() (T, error) {
	once := sync.OnceValues(read)
	if r.inTurn {
		return once
	}
	start := r.queue()
	done := make(chan struct{})
	r.wg.Go(func() {
		defer close(done)
		if permit := <-start; permit.ok {
			defer r.release(permit)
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
		read: Ahead(r, func() (string, error) { return inner.RepoVisibility(repo) })}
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
// answer, and gives the host its locks back once those in flight have finished. It does not wait
// for them.
func (r *ReadAhead) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopped = true
	for _, start := range r.waiting {
		start <- readPermit{}
	}
	r.waiting = nil
	r.leave()
}

func (r *ReadAhead) queue() <-chan readPermit {
	start := make(chan readPermit, 1)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		start <- readPermit{}
		return start
	}
	r.waiting = append(r.waiting, start)
	r.admit()
	return start
}

func (r *ReadAhead) release(p readPermit) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.inFlight--
	if p.first {
		r.first = false
	} else {
		r.slots.give(p.slot)
	}
	r.admit()
	r.leave()
}

// leave closes the locks once nothing is in flight and nothing more will be. Callers hold mu.
func (r *ReadAhead) leave() {
	if r.stopped && r.inFlight == 0 && r.slots != nil {
		r.slots.close()
		r.slots = nil
	}
}

// admit starts the reads there is room for, first come first served. Callers hold mu.
func (r *ReadAhead) admit() {
	for len(r.waiting) > 0 {
		p := r.permit()
		if !p.ok {
			return
		}
		r.waiting[0] <- p
		r.waiting = r.waiting[1:]
	}
}

// permit takes room for one request, if there is any. Callers hold mu.
func (r *ReadAhead) permit() readPermit {
	p := readPermit{first: !r.first, ok: !r.first}
	if p.first {
		r.first = true
	} else if r.slots != nil {
		p.slot, p.ok = r.slots.takeExtra()
	}
	if p.ok {
		r.inFlight++
	}
	return p
}

// extra takes room for up to n requests beside one that is already being made. That one may have been
// started without a permit (a command calling a read of Forge directly), so the request a command may
// always send counts as spent on it, and each one here needs a lock of the host.
func (r *ReadAhead) extra(n int) []readPermit {
	r.mu.Lock()
	defer r.mu.Unlock()
	var got []readPermit
	for len(got) < n && !r.stopped {
		slot, ok := r.slots.takeExtra()
		if !ok {
			break
		}
		r.inFlight++
		got = append(got, readPermit{ok: true, slot: slot})
	}
	return got
}

// readsTogether returns f over a copy of its GitHub backend that sends the independent requests of
// one read together, within r's limit, and false for a backend that is not one (GitLab's keeps what it learned about
// accounts in plain maps, so its reads stay one at a time). The client is built here, before any
// goroutine can race to build it.
func readsTogether(f Forge, r *ReadAhead) (Forge, bool) {
	copied := func(g *GitHubForge) *GitHubForge {
		cp := *g
		cp.together = r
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

// startTogether runs the parts of one read that do not need each other, as many at a time as there
// is room for, and returns when all have finished. With room for one, or a backend that was not set
// up for it (readsTogether), it does nothing, and each part runs when it is asked for.
func (g *GitHubForge) startTogether(parts ...func()) {
	if g.together == nil {
		return
	}
	permits := g.together.extra(len(parts) - 1)
	if len(permits) == 0 {
		return
	}
	next := make(chan func(), len(parts))
	for _, part := range parts {
		next <- part
	}
	close(next)
	run := func() {
		for part := range next {
			part()
		}
	}
	var wg sync.WaitGroup
	for _, p := range permits {
		wg.Go(func() {
			defer g.together.release(p)
			run()
		})
	}
	run()
	wg.Wait()
}

// recordReads is a forge that reads each fact one attestation record is checked against once: the
// issue, then its edit history and its label history together.
//
// The histories are sent only when the first of them is asked for, which is after the issue has been
// answered and its text judged. A history served before the text would vouch for an edit it never saw.
type recordReads struct {
	Forge
	repo   ForgeRepo
	number int
	issue  func() (*Issue, error)
	trust  func() (*TrustPayload, error)
	labels func() ([]LabelEvent, error)
}

// withRecordReads returns f with record number's facts each read once, when f's backend was set up
// to read together (readsTogether). Otherwise it returns f.
func withRecordReads(f Forge, repo ForgeRepo, number int) Forge {
	g, ok := backendOf(f).(*GitHubForge)
	if !ok || g.together == nil {
		return f
	}
	trust := sync.OnceValues(func() (*TrustPayload, error) { return f.IssueTrustEvents(repo, number) })
	labels := sync.OnceValues(func() ([]LabelEvent, error) { return f.ListIssueLabelEvents(repo, number) })
	return recordReads{Forge: f, repo: repo, number: number,
		issue: sync.OnceValues(func() (*Issue, error) { return f.GetIssueTyped(repo, number, TargetIssue) }),
		trust: func() (*TrustPayload, error) {
			g.startTogether(func() { _, _ = trust() }, func() { _, _ = labels() })
			return trust()
		},
		labels: labels,
	}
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
