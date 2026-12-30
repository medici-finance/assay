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

const (
	leadTimeSpan  = 14 * 24 * time.Hour // how far back leadTimes looks, so that a run makes good what earlier ones missed
	leadTimeGap   = 45 * 24 * time.Hour // the most it looks back when nothing was recorded for longer
	leadTimeRetry = 11 * 24 * time.Hour // the age of a merge from which commits that are not read are not waited for

	leadTimeType   = "pr_lead_time"
	leadTimeUnread = "lead times: could-not-check: %v"
)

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

// leadTimes adds a line for each pull request that was merged into main and has none, in a repository
// that keeps the log. What could not be read is named and has no line. Commits that are not read are
// tried again by later runs, and when these might no longer look back so far the line does without them.
func (c *Call) leadTimes(t *tree.Tree, w *record.Writer) error {
	raw, err := os.ReadFile(filepath.Join(t.Root, timingLog))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if !c.Forge || c.Offline || c.Snapshot != "" {
		return errors.New("the forge was not asked")
	}
	now := c.clock().UTC().Truncate(time.Second)
	have, last, n := map[int]bool{}, now.Add(-leadTimeGap), 0
	for line := range bytes.Lines(raw) {
		if n++; len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var l struct {
			Type, Repo string
			PR         int
			Merged     time.Time `json:"merged_at"`
		}
		if err := json.Unmarshal(line, &l); err != nil {
			return fmt.Errorf("line %d of %s: %w", n, timingLog, err)
		}
		if l.Type == leadTimeType && strings.EqualFold(l.Repo, t.Repo) {
			have[l.PR] = true
			if l.Merged.After(last) {
				last = l.Merged
			}
		}
	}
	if back := now.Add(-leadTimeSpan); back.Before(last) {
		last = back
	}
	landed, unread := forge.ReadLanded(c.Ctx, forge.Need{Repo: t.Repo, Workflow: c.Workflow}, "main", last, func(pr int) bool { return have[pr] })
	n = 0
	var lines bytes.Buffer
	enc := json.NewEncoder(&lines)
	enc.SetEscapeHTML(false)
	for _, p := range landed {
		if p.Why != "" && now.Sub(p.Merged) < leadTimeRetry {
			unread = append(unread, fmt.Sprintf("the commits of #%d: %s", p.Number, p.Why))
			continue
		}
		n++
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
	for _, why := range unread {
		c.note(leadTimeUnread, why)
	}
	if n > 0 {
		if err := w.Lines(timingLog, string(raw), lines.String()); err != nil {
			return err
		}
	}
	c.say("recorded the lead time of %d pull request(s)", n)
	return nil
}
