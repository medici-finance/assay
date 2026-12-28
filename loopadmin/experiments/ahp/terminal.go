package ahp

// TermRing is a MODEL of the deskd terminal ring (deskd/internal/terminal
// ring.go): a bounded byte window addressed by a cumulative byte cursor. It
// keeps whole lines when it evicts and reports reset=true when a cursor is
// older than the window or beyond the total, which is when the deskd SSE
// stream sends one "resync" event and then the whole window. The real ring
// is tested by the deskd module; this model exists only so the two arms can
// be compared on the same fixture.
type TermRing struct {
	cap  int
	base uint64
	buf  []byte
}

// NewTermRing returns a ring holding at most capBytes.
func NewTermRing(capBytes int) *TermRing { return &TermRing{cap: capBytes} }

// Write appends output, evicting whole lines from the front past capacity.
func (r *TermRing) Write(p []byte) {
	r.buf = append(r.buf, p...)
	for len(r.buf) > r.cap {
		cut := len(r.buf) - r.cap
		for cut < len(r.buf) && r.buf[cut-1] != '\n' {
			cut++
		}
		r.base += uint64(cut)
		r.buf = append([]byte(nil), r.buf[cut:]...)
	}
}

// Total is the cumulative byte count written: the cursor after the last byte.
func (r *TermRing) Total() uint64 { return r.base + uint64(len(r.buf)) }

// ReadFrom returns the bytes from cursor to the end. An unhonourable cursor
// returns the whole window, its start, and reset=true.
func (r *TermRing) ReadFrom(cursor uint64) (out []byte, start uint64, reset bool) {
	if cursor < r.base || cursor > r.Total() {
		return append([]byte(nil), r.buf...), r.base, true
	}
	return append([]byte(nil), r.buf[cursor-r.base:]...), cursor, false
}

// CursorAt is the byte cursor a terminal viewer holds when it disconnects at
// serverSeq seq: the bytes of every terminal action published up to and
// including seq. It pairs each terminal recovery with the AHP viewer that
// disconnected at the same point.
func CursorAt(f *Fixture, seq uint64) uint64 {
	var n uint64
	for _, a := range f.Actions {
		if a.Type == "terminal/data" && a.Seq <= seq {
			n += uint64(len(a.Data))
		}
	}
	return n
}

// TermViewer is the baseline read-only viewer: bytes and a cursor, nothing
// else. It can show that a desk is waiting only if the agent printed so.
type TermViewer struct {
	Cursor         uint64
	Screen         []byte
	Resyncs        int
	RecoveredBytes int
}

// Recover resumes from the viewer's cursor, as a Last-Event-ID reconnect.
func (t *TermViewer) Recover(r *TermRing) {
	out, _, reset := r.ReadFrom(t.Cursor)
	if reset {
		t.Resyncs++
		t.Screen = nil
	}
	t.Screen = append(t.Screen, out...)
	t.RecoveredBytes += len(out)
	t.Cursor = r.Total()
}
