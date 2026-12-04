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
// `<cell>-pr-review-desk-<stamp>` (with or without `-codex`).
const retiredReviewSessionMark = "-pr-review"

// ForeignRetiredReviewSession reports whether name has the shape of a pre-rename review session
// that belongs to a cell other than cell. It does when name carries `-pr-review` and no
// occurrence of it is preceded by exactly cell.
//
// The rename makes this ambiguity real. A cell whose name ends in `-pr` (`acme-pr`) gives its
// renamed review session `acme-pr-review`, which is string for string the retired session of
// cell `acme`. The same holds with the `-codex` suffix. A session string alone therefore cannot
// say whose a legacy claim or worktree is; the acting session's own cell marker decides.
//
// It reads every occurrence, so a cell whose own name contains `-pr-review` still owns its own
// sessions. With cell == "" every retired-shape name is foreign: with no marker there is no
// cell to bind the name to, and callers decide what an operator shell may do.
func ForeignRetiredReviewSession(name, cell string) bool {
	found := false
	for i := 0; i < len(name); {
		j := strings.Index(name[i:], retiredReviewSessionMark)
		if j < 0 {
			break
		}
		j += i
		found = true
		if cell != "" && name[:j] == cell {
			return false
		}
		i = j + 1
	}
	return found
}
