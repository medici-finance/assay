package cli

import (
	"encoding/json"

	"github.com/medici-finance/assay/statusgen/board"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/record"
	"github.com/medici-finance/assay/statusgen/tree"
)

// decision is everything decided about one brief. A brief that waits for nobody has no bucket.
type decision struct {
	ID           fact.ID           `json:"id"`
	Title        string            `json:"title"`
	Status       fact.Status       `json:"status"`
	Wave         int               `json:"wave"`
	Effort       string            `json:"effort"`
	Gate         string            `json:"gate"`
	Verified     string            `json:"verified"`
	Reviewed     string            `json:"reviewed"`
	Depends      []string          `json:"depends"`
	Schema       string            `json:"schema"`
	Value        string            `json:"value"`
	ExecTier     string            `json:"execTier"`
	HomedIn      string            `json:"homedIn"`
	Stale        string            `json:"stale"`
	StreamStatus string            `json:"streamStatus"`
	Age          string            `json:"age"`
	Eligibility  board.Eligibility `json:"eligibility"`
	PhantomHeld  string            `json:"phantomHeld"`
	RecordOwed   bool              `json:"recordOwed"`
	Unbacked     []string          `json:"unbacked,omitempty"`
	Bucket       string            `json:"bucket,omitempty"`
	Owner        string            `json:"owner,omitempty"`
	NextAct      string            `json:"nextAct,omitempty"`
	GateScore    *int              `json:"gateScore,omitempty"`
	BlockedCount *int              `json:"blockedCount,omitempty"`
	NextUp       int               `json:"nextUp"` // place in the queue, 0 when it is not offered
	NextUpScore  int               `json:"nextUpScore"`
	Offered      bool              `json:"offered"`
	CanStart     bool              `json:"canStart"` // nothing holds it but a cap of the queue
	Drive        string            `json:"drive,omitempty"`
	Boost        int               `json:"boost,omitempty"`
	Reasons      []board.Reason    `json:"reasons,omitempty"`
	OpenHolds    []tree.Hold       `json:"openHolds,omitempty"` // what a human must still rule on
	LastRun      *board.Against    `json:"lastRun,omitempty"`   // a run that failed or was held under a sign-off
}

// decisions prints one JSON object a line for each brief. It asks no remote for claims, so the
// same tree, forge file and time always give the same answer.
func decisions(c *Call) int {
	t, err := c.one(want{claims: c.Snapshot != "", merged: true})
	if err != nil {
		return c.fail("%v", err)
	}
	out := json.NewEncoder(c.Out)
	out.SetEscapeHTML(false)
	for _, r := range decisionsOf(t, c.board(t)) {
		if err := out.Encode(r); err != nil {
			return c.fail("%v", err)
		}
	}
	return Yes
}

func decisionsOf(t *tree.Tree, b *board.Board) []decision {
	out := []decision{}
	waiting, owed := map[fact.ID]*board.Wait{}, map[fact.ID]bool{}
	for i := range b.Waiting {
		waiting[b.Waiting[i].ID] = &b.Waiting[i]
	}
	for _, o := range b.Owed {
		owed[o.ID] = true
	}
	for _, d := range b.Decisions {
		br := t.ByID[d.ID]
		r := decision{ID: d.ID, Title: br.Title, Status: br.State.Status, Wave: br.Wave, Effort: br.Effort, Gate: br.Gate,
			Depends: append([]string{}, br.Depends...), Schema: br.Schema,
			Value: br.Value, ExecTier: br.ExecTier, HomedIn: br.HomedIn, StreamStatus: br.Stream.Status, Eligibility: b.Eligibility(d),
			RecordOwed: owed[d.ID], Unbacked: b.Marks(br).Unbacked, NextUp: d.Rank, NextUpScore: d.Score + d.Boost,
			Offered: d.Offered, CanStart: d.Eligible(), Drive: d.Drive, Boost: d.Boost, Reasons: d.Reasons, OpenHolds: d.Holds, LastRun: d.Against}
		r.Verified, r.Reviewed = record.Cells(br)
		for _, x := range d.Reasons {
			switch x.Code {
			case board.Finding:
				r.Stale = x.Ref
			case board.Unproven:
				r.PhantomHeld = x.Detail
			}
		}
		if w := waiting[d.ID]; w != nil {
			r.Bucket, r.Owner, r.NextAct, r.Age, r.GateScore, r.BlockedCount = string(w.Bucket), w.Owner, w.Act.String(), w.Age, &w.Score, &w.Blocked
		}
		out = append(out, r)
	}
	return out
}
