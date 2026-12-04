package deskkit

import (
	"os"
	"strings"
	"unicode"
)

// CellMarker is the acting session's own cell marker (ASSAY_CELL), or "" when unset or not a
// single wire token.
func CellMarker() string {
	c := strings.TrimSpace(os.Getenv(CellMarkerEnv))
	if c == "" || strings.IndexFunc(c, unicode.IsSpace) >= 0 || strings.Contains(c, "=") {
		return ""
	}
	return c
}

// retiredReviewSessionMark is what every session name the review loop was given before the
// review-desk rename carries: `<cell>-pr-review`, `<cell>-pr-review-codex`, and the house form
// that appends the retired loop name's `-desk` and a `-<stamp>` (with or without `-codex`).
const retiredReviewSessionMark = "-pr-review"

// ForeignRetiredReviewSession reports whether name has the shape of a pre-rename review session
// that belongs to a cell other than cell. An occurrence of `-pr-review` counts only at a word
// boundary (end of name or a following `-`), so a cell name that merely contains the letters is
// not a retired shape. name is the acting cell's own session only when name is exactly cell,
// then `-pr-review`, then one of the session tails the review loop was ever given (see
// retiredReviewSessionTail); every other boundary occurrence makes it foreign.
//
// The rename makes this ambiguity real. A cell whose name ends in `-pr` (`acme-pr`) gives its
// renamed review session `acme-pr-review`, which is string for string the retired session of
// cell `acme`. The same holds with the `-codex` suffix. A session string alone therefore cannot
// say whose a legacy claim or worktree is; the acting session's own cell marker decides.
//
// A cell whose own name contains `-pr-review` still owns its own sessions, because ownership is
// read from the exact cell prefix and tail, never from whichever occurrence comes first. A name
// with an extra mark in its tail is not owned by the shorter cell: the tail must be a real
// session tail. With cell == "" every retired-shape name is foreign: with no marker there is no
// cell to bind the name to, and callers decide what an operator shell may do.
func ForeignRetiredReviewSession(name, cell string) bool {
	if cell != "" && strings.HasPrefix(name, cell+retiredReviewSessionMark) &&
		retiredReviewSessionTail(name[len(cell)+len(retiredReviewSessionMark):]) {
		return false
	}
	for i := 0; i < len(name); {
		j := strings.Index(name[i:], retiredReviewSessionMark)
		if j < 0 {
			return false
		}
		end := i + j + len(retiredReviewSessionMark)
		if end == len(name) || name[end] == '-' {
			return true
		}
		i = i + j + 1
	}
	return false
}

// retiredReviewSessionTail reports whether tail is what followed `<cell>-pr-review` in a session
// name the review loop was given: nothing, `-codex`, or `-desk-<UTC stamp>` with or without
// `-codex`. Anything else is not a session tail, so it never proves ownership.
func retiredReviewSessionTail(tail string) bool {
	tail = strings.TrimSuffix(tail, "-codex")
	if tail == "" {
		return true
	}
	stamp, ok := strings.CutPrefix(tail, "-desk-")
	if !ok || len(stamp) != len("20060102T150405Z") {
		return false
	}
	for k, r := range stamp {
		switch {
		case k == 8 && r == 'T', k == 15 && r == 'Z':
		case k != 8 && k != 15 && r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}
