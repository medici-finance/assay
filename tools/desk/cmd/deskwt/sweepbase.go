package main

// sweepbase.go — what a sweep asks of a checkout base's own config, asked once.
//
// The answers below depend on the base alone, yet every review checkout and every dispatched
// home needs one, and each costs several parses of the config all worktrees share. That file
// keeps a section for every branch that ever had an upstream, so it grows with the repository.
//
// An answer, an error included, is good until the sweep ends or something the sweep itself ran
// may have changed the file (forgetBases). The last check before a removal reads anew.

// baseOrigin holds the answers for one checkout base. A nil one has not been asked yet.
type baseOrigin struct {
	origin    *originAnswer
	transport *transportAnswer
}

type originAnswer struct {
	url, slug string
	err       error
}

type transportAnswer struct {
	want provisionedTransport
	err  error
}

// readOrigin is where a sweep parses a base's config: a variable so that a test can count it.
var readOrigin = currentOrigin

func (sc *sweepCtx) base(dir string) *baseOrigin {
	b := sc.bases[dir]
	if b == nil {
		b = &baseOrigin{}
		if sc.bases == nil {
			sc.bases = map[string]*baseOrigin{}
		}
		sc.bases[dir] = b
	}
	return b
}

// originOf is currentOrigin, the URL of dir's origin and the owner/name it names.
func (sc *sweepCtx) originOf(dir string) (url, slug string, err error) {
	b := sc.base(dir)
	if b.origin == nil {
		url, slug, err := readOrigin(dir)
		b.origin = &originAnswer{url, slug, err}
	}
	return b.origin.url, b.origin.slug, b.origin.err
}

// roleTransport is expectedRoleTransport. The caller only reads the maps in it.
func (sc *sweepCtx) roleTransport(dir string) (provisionedTransport, error) {
	b := sc.base(dir)
	if b.transport == nil {
		want, err := expectedRoleTransport(sc, dir)
		b.transport = &transportAnswer{want, err}
	}
	return b.transport.want, b.transport.err
}

// forgetBases drops every answer. It is called after the sweep runs something that may write
// the shared config (an operator's hook, `git branch -d`), and before a removal's last check.
func (sc *sweepCtx) forgetBases() { sc.bases = nil }
