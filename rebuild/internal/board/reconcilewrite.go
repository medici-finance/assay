package board

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// appliedRow is a row written, or that --apply would write.
type appliedRow struct {
	ID        string         `json:"id"`
	From      string         `json:"from"`
	To        string         `json:"to"`
	Path      string         `json:"readme"`
	Witness   string         `json:"witness"`
	RowBefore string         `json:"rowBefore"`
	RowAfter  string         `json:"rowAfter"`
	Generated []drivenRegion `json:"generated,omitempty"`
}

// keptRow is a row not written because of the lint problems that would add.
type keptRow struct {
	ID       string   `json:"id"`
	From     string   `json:"from"`
	To       string   `json:"to"`
	Path     string   `json:"readme"`
	Witness  string   `json:"witness"`
	Problems []string `json:"problems"`
}

type drivenRegion struct {
	Path   string `json:"path"`
	Drive  string `json:"drive"`
	Before string `json:"regionBefore"`
	After  string `json:"regionAfter"`
}

func (c lifecycleCell) delivered() bool {
	if c.Source == sourceRun {
		return c.MergedPR != ""
	}
	return c.Cell == cellImplemented && in(c.Source, sourcePull, sourceBackfill)
}

// write moves the delivered rows on, or says what --apply would write, or that it would refuse.
func (r *reconciler) write(refusal string) error {
	if !r.backfill && !r.apply {
		return nil
	}
	if refusal != "" {
		r.WouldRefuse = refusal
		r.say("reconcile --backfill: could-not-check — %s; --apply would exit 3 and write nothing", refusal)
		return nil
	}
	if !r.onBoard {
		return nil
	}
	rows, err := r.writeRows()
	if err != nil {
		return err
	}
	if r.apply {
		r.Applied = rows
	} else {
		r.WouldApply = &rows
	}
	return nil
}

func (r *reconciler) writeRows() (rows []appliedRow, err error) {
	const every = 25
	cells := slices.DeleteFunc(slices.Clone(r.Briefs), func(c lifecycleCell) bool { return !c.delivered() })
	seen, start, rows := 0, time.Now(), []appliedRow{}
	took := func() time.Duration { return time.Since(start).Round(time.Millisecond) }
	defer func() {
		r.say("reconcile: lint hold: %d witnessed cell(s) checked, %d row(s) admitted, %d held (%s)", seen, len(rows), len(r.Held), took())
	}()
	board := r.v
	for _, c := range cells {
		if seen++; seen%every == 0 && seen < len(cells) {
			r.say("reconcile: lint hold: at witnessed cell %d/%d, %d admitted, %d held so far (%s)", seen, len(cells), len(rows), len(r.Held), took())
		}
		stream, num, ok := briefKey(c.ID)
		if !ok {
			continue
		}
		path := board.path("docs/streams/" + stream + "/README.md")
		raw, err := board.read(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return rows, fmt.Errorf("%s: %w", path, err)
		}
		edit, changed := writeStatus(string(raw), num, cellImplemented)
		if !changed {
			continue
		}
		if board == r.v {
			if board, err = r.v.holdBoard(); err != nil {
				return rows, fmt.Errorf("loading the board for the lint hold: %w", err)
			}
		}
		witness := cmp.Or(c.MergedPR, c.Witness)
		files := map[string]string{path: edit.content}
		added, next, found := board.tryMove(stream, num, files)
		var regions []drivenRegion
		if r.regenerate && found && len(added) > 0 {
			if drifted := next.driftedPlans(added); len(drifted) > 0 {
				regions = next.renderPlans(drifted, files)
				added, next, _ = board.tryMove(stream, num, files)
			}
		}
		if !found {
			added = []string{noModelRow(c.ID)}
		}
		if len(added) > 0 {
			r.Held = append(r.Held, keptRow{c.ID, edit.from, cellImplemented, path, witness, added})
			continue
		}
		if r.apply {
			if err := os.WriteFile(path, []byte(edit.content), 0o644); err != nil {
				return rows, fmt.Errorf("%s: %w", path, err)
			}
			if err := next.writePlans(regions, files); err != nil {
				return rows, err
			}
		}
		board = next
		rows = append(rows, appliedRow{c.ID, edit.from, cellImplemented, path, witness, edit.before, edit.after, regions})
	}
	return rows, nil
}

// holdBoard is the board as the lint sees it.
func (v *View) holdBoard() (*View, error) {
	hold := NewView(v.root, v.cfg, v.Options)
	if err := hold.open(false); err != nil {
		return nil, err
	}
	hold.attachPlaceholders()
	hold.loadArchive() // one that cannot be read only leaves fewer edges resolved
	return hold, nil
}

// driftedPlans are the drives whose plan the move left out of date.
func (v *View) driftedPlans(added []string) (slugs []string) {
	files, _ := v.readDir(v.path(driveDir))
	for _, f := range files {
		if slug, ok := strings.CutSuffix(f.Name(), ".md"); ok && !f.IsDir() && slices.Contains(added, regionDrift(slug)) {
			slugs = append(slugs, slug)
		}
	}
	return slugs
}

// renderPlans renders the section of each plan again and puts the new files among the others.
func (v *View) renderPlans(slugs []string, files map[string]string) (regions []drivenRegion) {
	for _, slug := range slugs {
		path := v.path(driveDir + "/" + slug + ".md")
		raw, err := v.read(path)
		if err != nil || v.planEscapes(path, slug+".md") != "" {
			continue
		}
		before, ok := driveRegion(string(raw), slug)
		fresh, _ := v.expectedRegion(slug, "")
		if !ok || fresh == "" {
			continue
		}
		start, end := regionBounds(string(raw), slug)
		files[path] = string(raw[:start]) + fresh + string(raw[end:])
		regions = append(regions, drivenRegion{path, slug, before, fresh})
	}
	return regions
}

func (v *View) writePlans(regions []drivenRegion, files map[string]string) error {
	for _, g := range regions {
		if v.planEscapes(g.Path, filepath.Base(g.Path)) != "" {
			return fmt.Errorf("%s: refusing to write a generated region outside the tree", g.Path)
		}
		if err := os.WriteFile(g.Path, []byte(files[g.Path]), 0o644); err != nil {
			return fmt.Errorf("%s: %w", g.Path, err)
		}
	}
	return nil
}
