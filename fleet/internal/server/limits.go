package server

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"

	"golang.org/x/sync/semaphore"

	"github.com/medici-finance/assay/fleet/internal/control"
)

// What all workers together may use of the controller, sized for a 2 GiB container. Bodies wait on disk; the memory
// budget covers only the moment one is parsed or stored.
const (
	memBudget   = 512 << 20
	diskBudget  = 1 << 30
	gitProcs    = 6
	slotWait    = 15 * time.Second // three waits in a row are shorter than a worker waits for an answer
	maxResult   = 96 << 20         // build results and checkpoints
	maxVerdict  = 16 << 20         // review and check results carry no bundle
	maxValues   = 200_000          // JSON values in a result
	maxGitBody  = 4 << 20
	gitTime     = 10 * time.Minute
	storeFactor = 5 // peak memory per body byte: the body, its decoded bundle, and the database driver's copies
	parseFactor = 4

	_ = uint(memBudget - maxResult*storeFactor) // the largest result fits, or it would wait for ever
)

// errBusy: a limit stayed full for the whole wait. The caller should try again.
var errBusy = errors.New("controller is busy")

type limits struct {
	mem, disk, git, spend          *semaphore.Weighted
	uploads, calls, reads, tunnels *gate
	beats, models, own, asks       *gate // see of
}

func newLimits() *limits {
	return &limits{mem: semaphore.NewWeighted(memBudget), disk: semaphore.NewWeighted(diskBudget), git: semaphore.NewWeighted(gitProcs), spend: semaphore.NewWeighted(1),
		uploads: newGate(1), calls: newGate(2), reads: newGate(2), tunnels: newGate(tunnels),
		beats: newGate(4), models: newGate(6), own: newGate(6), asks: newGate(4)}
}

// of is the gate that a request of an attempt passes before anything is done for it. Together they let one attempt have fewer requests at a
// time than the database has connections (store.Open). They are apart so that a heartbeat never waits for a slow upload or model call. asks is
// for tunnels that are being opened.
func (l *limits) of(rt route) *gate {
	switch {
	case rt.pattern == beatRoute:
		return l.beats
	case rt.caller == model:
		return l.models
	}
	return l.own
}

// take waits for n units of sem and returns how to give them back.
func take(ctx context.Context, sem *semaphore.Weighted, n int64, wait time.Duration) (func(), error) {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	if sem.Acquire(ctx, n) != nil {
		return nil, errBusy
	}
	return sync.OnceFunc(func() { sem.Release(n) }), nil
}

// gate limits what one attempt does at the same time.
type gate struct {
	n  int64
	mu sync.Mutex
	m  map[int64]*gateEntry
}

type gateEntry struct {
	sem  *semaphore.Weighted
	refs int
}

func newGate(n int64) *gate { return &gate{n: n, m: map[int64]*gateEntry{}} }

func (g *gate) take(ctx context.Context, attempt int64, wait time.Duration) (func(), error) {
	g.mu.Lock()
	e := g.m[attempt]
	if e == nil {
		e = &gateEntry{sem: semaphore.NewWeighted(g.n)}
		g.m[attempt] = e
	}
	e.refs++
	g.mu.Unlock()
	leave := func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if e.refs--; e.refs == 0 {
			delete(g.m, attempt)
		}
	}
	free, err := take(ctx, e.sem, 1, wait)
	if err != nil {
		leave()
		return nil, err
	}
	return func() { free(); leave() }, nil
}

// spooled is a request body on disk, in a file that has no name any more.
type spooled struct {
	*os.File
	size int64
	sum  string // sha256
	free func()
}

func (s *spooled) Close() { _ = s.File.Close(); s.free() }

var errTooLarge = errors.New("body is too large")

// spool takes a request body to disk. A sender that dawdles is cut off.
func (s *Server) spool(w http.ResponseWriter, r *http.Request, limit int64) (_ *spooled, err error) {
	if r.ContentLength > limit {
		return nil, errTooLarge
	}
	room := limit
	if r.ContentLength >= 0 {
		room = r.ContentLength
	}
	free, err := take(r.Context(), s.lim.disk, room, slotWait)
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp("", "body-*")
	if err != nil {
		free()
		return nil, err
	}
	_ = os.Remove(f.Name())
	sp := &spooled{File: f, free: free}
	defer func() {
		if err != nil {
			sp.Close()
		}
	}()
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(time.Minute + time.Duration(room>>20)*time.Second))
	h := sha256.New()
	sp.size, err = io.CopyBuffer(io.MultiWriter(f, h), http.MaxBytesReader(w, r.Body, limit), make([]byte, 128<<10))
	_ = rc.SetReadDeadline(time.Time{})
	var big *http.MaxBytesError
	if errors.As(err, &big) {
		return nil, errTooLarge
	}
	if err != nil {
		return nil, fmt.Errorf("reading a request body: %w", err)
	}
	sp.sum = hex.EncodeToString(h.Sum(nil))
	_, err = f.Seek(0, io.SeekStart)
	return sp, err
}

// tooManyValues reports whether the JSON on r has more than n values, without building any of them.
func tooManyValues(r io.Reader, n int) (bool, error) {
	br := bufio.NewReaderSize(r, 64<<10)
	var str, esc bool
	for {
		b, err := br.ReadByte()
		if err == io.EOF {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		switch {
		case esc:
			esc = false
		case str && b == '\\':
			esc = true
		case b == '"':
			str = !str
		case !str && (b == ',' || b == '[' || b == '{'):
			if n--; n < 0 {
				return true, nil
			}
		}
	}
}

// upload takes a result or a checkpoint. Who may send it is settled before a byte of it is read.
func (s *Server) upload(checkpoint bool) func(http.ResponseWriter, *http.Request, int64) error {
	return func(w http.ResponseWriter, r *http.Request, id int64) error {
		ctx := r.Context()
		a, err := s.who(ctx, id)
		if err != nil {
			return err
		}
		if !a.live && (checkpoint || a.accepted == "") || checkpoint && a.kind != "build" {
			return control.ErrGone
		}
		limit := int64(maxResult)
		if a.kind != "build" {
			limit = maxVerdict
		}
		done, err := s.lim.uploads.take(ctx, id, slotWait)
		if err != nil {
			return err
		}
		defer done()
		body, err := s.spool(w, r, limit)
		if err != nil {
			return err
		}
		defer body.Close()
		if !a.live { // only an exact repeat of what was accepted is fine
			if body.sum != a.accepted {
				return control.ErrGone
			}
			return nil
		}
		if !checkpoint {
			many, err := tooManyValues(body, maxValues)
			if err != nil {
				return err
			}
			if many {
				return fmt.Errorf("%w: more than %d values", control.ErrBad, maxValues)
			}
		}
		free, err := take(ctx, s.lim.mem, body.size*storeFactor, slotWait)
		if err != nil {
			return err
		}
		defer free()
		b := make([]byte, body.size)
		if _, err := body.ReadAt(b, 0); err != nil && err != io.EOF {
			return err
		}
		if checkpoint {
			return s.C.SaveCheckpoint(ctx, id, b)
		}
		return s.C.Accept(ctx, id, b)
	}
}

// NewHTTP is the server a controller listens with. Routes that take long set their own deadlines.
func NewHTTP(addr string, h http.Handler) *http.Server {
	return &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 32 << 10}
}
