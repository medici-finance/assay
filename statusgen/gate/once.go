package gate

// mark tells whether something about a brief was worked out.
type mark struct {
	known bool
	depth int // of what is being worked out now; 0: this is not
}

// turn is how deep a gate is in what it works out, and which of it was read before it was ready.
type turn struct{ depth, early int }

// early hears of what is read before it is ready. The tests let it stop them.
var early = func() {}

// once works something out when it is first asked for. Whoever asks for it on the way there reads what is
// there so far, so nothing that was worked out from that stays: it is worked out again the next time.
func (g *Gate) once(m *mark, work func()) {
	if m.known {
		return
	} else if m.depth > 0 {
		if early(); g.turn.early == 0 || m.depth < g.turn.early {
			g.turn.early = m.depth
		}
		return
	}
	before := g.turn.early
	g.turn.depth++
	g.turn.early, m.depth = 0, g.turn.depth
	work()
	if m.known = g.turn.early == 0 || g.turn.early >= m.depth; m.known || before > 0 && before < g.turn.early {
		g.turn.early = before
	}
	g.turn.depth--
	m.depth = 0
}
