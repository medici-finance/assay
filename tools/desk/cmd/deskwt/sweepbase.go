package main

// sweepbase.go — the transport a review checkout is compared with, worked out once per sweep.
//
// It depends on the checkout base alone, yet every review checkout needs it, and it costs a git
// process and several parses of the config all worktrees share. That file keeps a section for
// every branch that ever had an upstream, so it grows with the repository.
//
// An answer, an error included, is good until the sweep ends or a hook the sweep ran may have
// changed the file. It may hold a checkout, or let one through to the checks that follow; each
// check after the hook of a removal, and the last one before the removal, works it out anew.

type transportAnswer struct {
	want provisionedTransport
	err  error
}

// readOrigin is where a sweep parses a base's config: a variable so that a test can count it.
var readOrigin = currentOrigin

// roleTransport is expectedRoleTransport. The caller only reads the maps in it.
func (sc *sweepCtx) roleTransport(dir string) (provisionedTransport, error) {
	a := sc.transports[dir]
	if a == nil {
		want, err := expectedRoleTransport(dir)
		a = &transportAnswer{want, err}
		if sc.transports == nil {
			sc.transports = map[string]*transportAnswer{}
		}
		sc.transports[dir] = a
	}
	return a.want, a.err
}

// forgetTransports drops every answer.
func (sc *sweepCtx) forgetTransports() { sc.transports = nil }
