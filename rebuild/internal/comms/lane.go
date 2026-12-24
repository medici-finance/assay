package comms

import (
	"slices"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const Coordinator = "the-desk"

// Who may send what. Within a cell any desk may use a within verb to another desk; between cells only the coordinators talk.
var (
	desks       = []string{"intake-desk", "review-desk", Coordinator, "verify-desk", "worker-desk"}
	withinVerbs = []string{"ask", "handoff", "notify"}
	CrossVerbs  = []string{"focus-on", "help-offered", "metrics", "status"}
)

func in(s string, list []string) bool { return slices.Contains(list, s) }

func canonicalDesk(role string) string {
	if c, ok := kit.CanonicalLoopName(role); ok {
		return c
	}
	return role
}

// CrossPair reports whether two roles may talk across cells. The names must be canonical already.
func CrossPair(from, to string) bool { return from == Coordinator && to == Coordinator }

// Allowed answers the lane list for one message.
func Allowed(from SenderID, verb string, to Lane) bool {
	if in("", []string{from.Cell, from.Role, verb, to.Cell, to.Role}) {
		return false
	}
	f, t := canonicalDesk(from.Role), canonicalDesk(to.Role)
	if from.Cell != to.Cell {
		return CrossPair(f, t) && in(verb, CrossVerbs)
	}
	return f != t && in(f, desks) && in(t, desks) && in(verb, withinVerbs)
}
