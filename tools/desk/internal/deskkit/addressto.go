package deskkit

import (
	"strings"

	"github.com/medici-finance/assay/deskcore/issueflow"
)

// addressto.go — the `to:<role>` desk-inbox addressee stamp.
//
// WHAT THIS IS. A `raised-by:<role>` label answers "which desk NOTICED this"; a
// `to:<role>` label answers "which desk is this FOR". They are the two halves of the
// same provenance vocabulary — an issue can be raised by the worker desk and addressed
// to the verifier — and they DELIBERATELY share one resolver (boundRole, raisedby.go)
// so a role the roster does not bind can be neither stamped nor addressed. A second
// hand-maintained role list is the drift raisedby.go's derive-or-diff design exists to
// prevent, so there is none here either: the vocabulary is RaisedByRoles(), a pure
// projection of the roster, and `to:` is just a second prefix over it.
//
// WHY IT MATTERS. Before this label a desk could not be addressed at all: cross-desk
// coordination ran through the operator relaying a typed "tell the-desk…" by hand. A
// `to:<role>` item is a durable, forge-visible message TO a desk — its own desk's sweep
// leads with it (fanoutloop/issueboard), and a second, independent layer (issueboard's
// SLA arm) surfaces an unread one past the SLA without the addressee's cooperation.
//
// THE READER IS THREE-STATE, exactly as RaisedByOf is: an inbox that folds "no
// addressee" and "two conflicting addressees" into one answer routes work on a guess.
// AddressedToOf returns the same RaisedByState enum, reusing its Unknown / Stamped /
// Indeterminate meanings — see stampOf.

// AddressedToPrefix is the label prefix carrying the desk-inbox addressee stamp. Like
// RaisedByPrefix it is the ONE spelling of it: writers build the label through
// AddressedToLabel and readers match through AddressedToOf, so no consumer restates it.
const AddressedToPrefix = issueflow.AddressPrefix

// AddressedToLabel validates role against the roster's DERIVED desk vocabulary (the same
// boundRole resolver `--raised-by` uses — one resolver, two flags) and returns the
// `to:<role>` label to apply. An unbound role is REFUSED (exit 5) with the bound set
// named; everything else about the stamp degrades rather than blocks, exactly as the
// raised-by stamp does (deskfile's resolveAddressedToStamp).
func AddressedToLabel(role string) (string, error) {
	r, err := boundRole(role)
	if err != nil {
		return "", err
	}
	return AddressedToPrefix + r, nil
}

// AddressedToOf is the READER contract for the addressee stamp: given an issue's label
// names, answer which desk it is addressed to, in the three states RaisedByState
// enumerates. The role is returned lowercased and verbatim from the label and is NOT
// re-validated against the current roster (a stamp is a historical fact, same rule as
// RaisedByOf). role is "" for every state except RaisedByStamped.
//
// READER-SIDE LOOP FOLD. Writers never emit a loop name as an addressee (AddressedToLabel
// refuses `review-desk`), but a hand-applied `to:review-desk` or `to:pr-review-desk` label
// names the reviewer desk all the same. Before the stamp is read, a `to:` value that names a
// known loop is folded through the loop-name registry (CanonicalLoopName, then
// TokenRoleForLoop) onto that loop's App role, so `to:pr-review-desk` reads as `reviewer`
// and `to:reviewer` + `to:pr-review-desk` on one issue is ONE addressee. Two genuinely
// different roles stay Indeterminate.
func AddressedToOf(labels []string) (role string, state RaisedByState) {
	return stampOf(FoldAddressedToLoopNames(labels), AddressedToPrefix)
}

// FoldAddressedToLoopNames returns labels with every `to:<loop>` label whose value names a
// known loop rewritten to `to:<app-role>`. Every other label is returned unchanged. It is
// exported so a reader that hands labels to another addressee resolver (issueflow's
// candidate selection) applies the same fold.
func FoldAddressedToLoopNames(labels []string) []string {
	out := make([]string, len(labels))
	for i, label := range labels {
		out[i] = label
		name := strings.ToLower(strings.TrimSpace(label))
		if !strings.HasPrefix(name, AddressedToPrefix) {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(name, AddressedToPrefix))
		if r, ok := TokenRoleForLoop(value); ok {
			out[i] = AddressedToPrefix + r
		}
	}
	return out
}

// FoldAddressee maps one addressee value — a role (`reviewer`) or a loop name
// (`review-desk`, `pr-review-desk`) — onto the role a `to:` label is compared against,
// lowercased and trimmed. A value that names no known loop is returned as-is, so an inbox
// filter for a role the registry has never heard of still filters on exactly that role.
func FoldAddressee(value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	if r, ok := TokenRoleForLoop(v); ok {
		return r
	}
	return v
}
