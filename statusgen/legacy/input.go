// Package legacy turns the hand-written markdown store into typed facts. It is the only code
// that reads prose, and it goes away with the last unconverted stream.
package legacy

import (
	"encoding/json"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Input is everything the old store says about one brief. Nothing here is validated.
type Input struct {
	ID   fact.ID
	Path string         // brief file relative to the root; "" when a table row has no file
	Meta map[string]any // frontmatter; nil when absent or unreadable
	Body string         // markdown after the frontmatter

	// Cells of the stream's README row, trimmed; dashes that mean "empty" are "".
	Status, Verified, Reviewed string

	Outcomes []Outcome    // file order: the shared log first, then per-run files by name
	History  []Transition // oldest first
	Now      time.Time

	Earlier []Version // the file as older commits left it, oldest first, so that an answer keeps the question it was given for
}

// Version is the file as one commit left it.
type Version struct {
	At     time.Time
	Commit string
	Body   string
}

// Outcome is one verify-outcome record as stored.
type Outcome struct {
	Src string // file, with ":<line>" when it is a line of a log
	Raw json.RawMessage
}

// Transition is one line of the board's status history.
type Transition struct {
	At       time.Time
	From, To string
	Commit   string
	Source   string // "backfill" when it was deduced from history afterwards
}
