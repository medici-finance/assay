package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/statusgen/record"
	"github.com/medici-finance/assay/statusgen/tree"
)

const timingLog = "docs/streams/.dora-timing.jsonl"

// leadTimeSpan is how far back leadTimes looks, so that a run makes good what earlier ones missed.
const leadTimeSpan = 45 * 24 * time.Hour

// leadTime is a line of the log. The seconds run from the anchor, "first_commit" or "opened", to the merge.
type leadTime struct {
	Type     string     `json:"type"`
	At       time.Time  `json:"ts"`
	Repo     string     `json:"repo"`
	PR       int        `json:"pr"`
	MergeSHA string     `json:"merged_sha"`
	Began    *time.Time `json:"first_commit_at,omitempty"`
	Opened   time.Time  `json:"opened_at"`
	Merged   time.Time  `json:"merged_at"`
	Anchor   string     `json:"anchor"`
	Seconds  int64      `json:"lead_seconds"`
}

const leadTimeType = "pr_lead_time"

// leadTimes adds a line for each pull request that was merged into main and has none, in a repository
// that keeps the log. What could not be read is named and has no line, and stops nothing else.
func (c *Call) leadTimes(t *tree.Tree, w *record.Writer) error {
	raw, err := os.ReadFile(filepath.Join(t.Root, timingLog))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	unread := func(why string) { c.note("lead times: could-not-check: %s", why) }
	if !c.Forge || c.Offline || c.Snapshot != "" {
		unread("the forge was not asked")
		return nil
	}
	have, n := map[int]bool{}, 0
	for line := range bytes.Lines(raw) {
		if n++; len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var l struct {
			Type, Repo string
			PR         int
		}
		if err := json.Unmarshal(line, &l); err != nil {
			unread(fmt.Sprintf("line %d of %s: %v", n, timingLog, err))
			return nil
		}
		if l.Type == leadTimeType && strings.EqualFold(l.Repo, t.Repo) {
			have[l.PR] = true
		}
	}
	now := c.clock().UTC().Truncate(time.Second)
	landed, missing := forge.ReadLanded(c.Ctx, forge.Need{Repo: t.Repo, Workflow: c.Workflow}, "main", now.Add(-leadTimeSpan), func(pr int) bool { return have[pr] })
	for _, why := range missing {
		unread(why)
	}
	var lines bytes.Buffer
	enc := json.NewEncoder(&lines)
	enc.SetEscapeHTML(false)
	for _, p := range landed {
		l := leadTime{Type: leadTimeType, At: now, Repo: t.Repo, PR: p.Number, MergeSHA: p.Merge, Opened: p.Opened, Merged: p.Merged, Anchor: "opened"}
		from := p.Opened
		if !p.Began.IsZero() && !p.Began.After(p.Merged) { // the date of a commit is typed
			l.Anchor, l.Began, from = "first_commit", &p.Began, p.Began
		}
		l.Seconds = int64(p.Merged.Sub(from).Seconds())
		if err := enc.Encode(l); err != nil {
			return err
		}
	}
	if len(landed) > 0 {
		if err := w.Lines(timingLog, string(raw), lines.String()); err != nil {
			return err
		}
	}
	c.say("recorded the lead time of %d pull request(s)", len(landed))
	return nil
}
