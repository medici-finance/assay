package cli

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/report"
	"github.com/medici-finance/assay/statusgen/tree"
)

// export is the whole repository as one JSON document.
func export(c *Call) int {
	x, err := c.export()
	if err != nil {
		return c.fail("%v", err)
	}
	return c.json(x)
}

func (c *Call) export() (*report.Export, error) {
	if len(c.Roots) > 1 {
		return nil, errors.New("a report covers one --root at a time")
	}
	t, err := c.tree(c.Roots[0], want{merged: true, open: true, labelled: true})
	if err != nil {
		return nil, err
	}
	src := report.Sources{Queues: map[fact.ID]report.Queue{}}
	if src.Timing, err = os.ReadFile(filepath.Join(t.Root, timingLog)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if t.Forge != nil {
		src.Delivered = gate.Deliveries(t)
	}
	for _, w := range c.board(t).Waiting {
		src.Queues[w.ID] = report.Queue{Bucket: string(w.Bucket), Owner: w.Owner, Act: w.Act.Kind}
	}
	return report.Of(t, src), nil
}

// intakeExits prints a record per line and then their count, as spec/intake-exit-v1.md has it.
func intakeExits(c *Call) int {
	if !c.JSON {
		return answers("intake-exits")(c)
	}
	x, err := c.export()
	if err != nil {
		return c.fail("%v", err)
	}
	records, n, why := x.IntakeExits()
	if why != "" {
		c.warn("statusgen --intake-exits: could-not-check: %s\n", why)
		return 6 // the exit that the document promises for a register nobody could read
	}
	for _, r := range records {
		if code := c.json(r); code != Yes {
			return code
		}
	}
	return c.json(n)
}

// intakeHandoffs prints a line for every idea, as spec/intake-handoff-v1.md has it.
func intakeHandoffs(c *Call) int {
	x, err := c.export()
	if err != nil {
		return c.fail("%v", err)
	}
	lines, unread := x.IntakeHandoffs()
	for _, l := range lines {
		if code := c.json(l); code != Yes {
			return code
		}
	}
	for _, why := range unread {
		c.warn("statusgen --intake-handoffs: could-not-check: %s\n", why)
	}
	if len(unread) > 0 {
		return Unchecked
	}
	return Yes
}

// answers runs one report of the table.
func answers(name string) func(*Call) int {
	return func(c *Call) int {
		r := report.Find(name)
		if r == nil {
			return c.fail("there is no report %q", name)
		}
		q, err := c.window()
		if err != nil {
			return c.fail("%v", err)
		}
		unit := map[string]string{"weekly": "week", "monthly": "month"}[c.Cadence]
		if c.Cadence != "" && unit == "" {
			return c.fail("--cadence is weekly or monthly, not %q", c.Cadence)
		}
		if q.Files, err = c.gateFiles(name); err != nil {
			return c.fail("%v", err)
		}
		if q.Files != nil { // its root is the folder of one window, not a repository
			q.Export = &report.Export{Now: c.clock()}
		} else if q.Export, err = c.export(); err != nil {
			return c.fail("%v", err)
		}
		period := ""
		if unit != "" {
			q.Since, q.Until, period = report.ClosedPeriod(q.Now, unit)
		}
		o, text := r.Ask(q)
		switch {
		case c.JSON || name == "dora-json":
			if code := c.pretty(o); code != Yes {
				return code
			}
		case name == "roadmap":
			if slices.ContainsFunc(c.trees, func(t *tree.Tree) bool { return t.Broken() != nil }) { // Do says how
				return Unchecked
			}
			return c.page(filepath.ToSlash(filepath.Join("docs/reports", roadmapDir(c.Cadence, period), "index.html")), text)
		default:
			c.say("%s", text)
		}
		if name == "gate-telemetry" { // its job acts on the answer
			for _, f := range o {
				if f.Key == "state" && f.Val == "could-not-check" {
					return Unchecked
				}
			}
		}
		return Yes
	}
}

func roadmapDir(cadence, period string) string {
	if cadence == "" {
		return "roadmap"
	}
	return cadence + "/" + period
}

func (c *Call) page(rel, text string) int {
	if c.DryRun {
		c.say("would write %s", rel)
		return Yes
	}
	if _, err := write(c.Roots[0], rel, text); err != nil {
		return c.fail("%v", err)
	}
	c.say("wrote %s", filepath.Join(c.Roots[0], rel))
	return Yes
}

func (c *Call) window() (q report.Q, err error) {
	if c.Format != "" && c.Format != "dot" && c.Format != "jsonl" {
		return q, errors.New("--graph is dot or jsonl, not " + c.Format)
	}
	q = report.Q{Dot: c.Format == "dot", Limit: c.Limit, Standing: c.Standing, Flood: c.Flood}
	if c.Weekly {
		q.Period = "week"
	}
	if c.Daily {
		q.Period = "day"
	}
	for _, d := range []struct {
		text string
		to   *time.Time
	}{{c.Since, &q.Since}, {c.Until, &q.Until}} {
		if d.text == "" {
			continue
		}
		if *d.to, err = time.Parse(time.DateOnly, d.text); err != nil {
			if *d.to, err = time.Parse(time.RFC3339, d.text); err != nil {
				return q, errors.New("a date is YYYY-MM-DD, not " + d.text)
			}
		}
	}
	return q, nil
}

// gateFiles reads the window of gate telemetry, which lies in the root itself. A file that is
// not there stays out, and the report calls its part unknown.
func (c *Call) gateFiles(name string) (map[string][]byte, error) {
	if name != "gate-telemetry" {
		return nil, nil
	}
	out := map[string][]byte{}
	for _, f := range report.GateFiles {
		b, err := os.ReadFile(filepath.Join(c.Roots[0], f))
		if err == nil {
			out[f] = b
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return out, nil
}

// pretty prints a document that people read too.
func (c *Call) pretty(v any) int {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return c.fail("%v", err)
	}
	c.say("%s", raw)
	return Yes
}
