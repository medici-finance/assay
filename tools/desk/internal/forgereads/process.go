package forgereads

import (
	"sync"
	"time"
)

const (
	// maxShareAge bounds how old a joined answer may be. A command is done long before; it is
	// for a process that stays up.
	maxShareAge = 10 * time.Minute
	// waitMax bounds a wait whose caller set no deadline.
	waitMax = 15 * time.Second
	// outageHold is how long an outage, or an answer that is not shared, is kept for those who
	// waited for it. rateHold is the same for a rate limit, never past its own reset time.
	outageHold = 2 * time.Second
	rateHold   = 30 * time.Second
)

// Counters are what this layer did in one process. Every Lookup ends in one of Hit, Miss,
// WaitFailed or, when its caller gave up while it waited, WaitAbandon alone.
type Counters struct {
	Lookup  int64 // reads this layer could have answered
	Hit     int64 // answered with a stored answer and no request
	Miss    int64 // sent to the forge, with a validator or without
	Refresh int64 // answers stored from a full 200
	// Of the reads that found another's request for the same answer under way:
	WaitShared  int64 // took its answer (also counted in Hit)
	WaitFailed  int64 // took a recorded failure instead of asking
	WaitAbandon int64 // stopped waiting, and read for themselves (also in Miss) or gave up
}

// Process is what one process may still take from others. A program has one (Current); a test
// makes several to stand for several programs.
type Process struct {
	now  func() (int64, bool)
	boot string
	born int64
	ok   bool // the host clock and the boot are known

	mu     sync.Mutex
	shared bool
	wrote  bool
	asked  map[string]bool   // questions this process has an answer to
	failed map[string]string // question -> the last recorded failure it was given
	floors map[string]int64  // scope -> start of the youngest answer taken in it
	count  Counters
}

// Current is this program's process, born when the program's packages initialised.
var Current = NewProcess()

// NewProcess starts a process now.
func NewProcess() *Process {
	p := &Process{now: hostNow, boot: bootID(), asked: map[string]bool{}, failed: map[string]string{}, floors: map[string]int64{}}
	p.born, p.ok = p.now()
	p.ok = p.ok && p.boot != ""
	return p
}

// SetShared says whether this process may take answers other processes fetched. The default is
// no: every read is asked of the forge. It returns what it was.
func (p *Process) SetShared(on bool) (was bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	was, p.shared = p.shared, on
	return was
}

// Counters returns the counts so far, and ResetCounters starts them over.
func (p *Process) Counters() Counters {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.count
}

func (p *Process) ResetCounters() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.count = Counters{}
}

func (p *Process) add(f func(*Counters)) {
	p.mu.Lock()
	f(&p.count)
	p.mu.Unlock()
}

// The scopes of floors. Anything in a repository is held to how the repository stood when this
// process last read a listing or snapshot of it, and one item's reads are held to each other. What
// says how the repository stands is held to everything read in it.
const everywhere = "*"

func (p *Process) floor(q question) int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case q.repo == "":
		return max(p.born, p.floors[everywhere])
	case q.item == "":
		return max(p.born, p.floors[""], p.floors[q.repo+" "+everywhere])
	default:
		return max(p.born, p.floors[""], p.floors[q.repo], p.floors[q.repo+" "+q.item])
	}
}

// took records that this process has the answer to key, fetched at started.
func (p *Process) took(key string, q question, started int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked[key] = true
	delete(p.failed, key)
	raise := func(scope string) { p.floors[scope] = max(p.floors[scope], started) }
	raise(everywhere)
	switch {
	case q.repo == "":
		raise("")
	case q.item == "":
		raise(q.repo)
		raise(q.repo + " " + everywhere)
	default:
		raise(q.repo + " " + q.item)
		raise(q.repo + " " + everywhere)
	}
}

// mayJoin says whether this read may take another process's answer.
func (p *Process) mayJoin(key string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ok && p.shared && !p.wrote && !p.asked[key]
}

func (p *Process) sawFailure(key, id string) {
	p.mu.Lock()
	p.failed[key] = id
	p.mu.Unlock()
}

func (p *Process) knowsFailure(key, id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.failed[key] == id
}

func (p *Process) sentWrite() {
	p.mu.Lock()
	p.wrote = true
	p.mu.Unlock()
}
