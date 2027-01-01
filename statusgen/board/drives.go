package board

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

var intensityPoints = map[string]int{"focus": 800, "push": 1500, "surge": 2500}

const (
	maxDrives       = 2
	maxDriveDays    = 14
	maxDriveShare   = 0.40 // a drive over more of the board than this buys less per brief
	driveSlots      = 15   // of the queue, so other work is always offered
	driveWorkers    = 6    // of the briefs under way at once, for the same reason
	criticalUnlocks = 3
)

// Drive is a dated steer: its briefs score higher until it expires.
type Drive struct {
	Slug      string      `json:"slug"`
	Intensity string      `json:"intensity"`
	Starts    string      `json:"starts"`
	Expires   string      `json:"expires"`
	Why       string      `json:"why,omitempty"`
	Items     []DriveItem `json:"items"`
	Share     float64     `json:"share"` // of the eligible board
}

// DriveItem is one of: a stream, a brief, an issue, an operator act, a brief nobody has written.
type DriveItem struct {
	Kind  string `json:"kind"`
	Ref   string `json:"ref,omitempty"`
	Cap   int    `json:"cap,omitempty"`
	Since string `json:"since,omitempty"`
}

// DriveSet is what applies now and what was refused. One bad drive never stops the board.
type DriveSet struct {
	Active  []*Drive      `json:"active,omitempty"`
	Refused []string      `json:"refused,omitempty"` // "slug: why"
	Status  []DriveStatus `json:"status,omitempty"`
}

func (d *Drive) covers(id fact.ID) bool {
	return slices.ContainsFunc(d.Items, func(i DriveItem) bool {
		return i.Kind == "stream" && i.Ref == id.Stream() || i.Kind == "brief" && i.Ref == string(id)
	})
}

func (ds DriveSet) streamCap(name string) (n int) {
	for _, d := range ds.Active {
		for _, i := range d.Items {
			if i.Kind == "stream" && i.Ref == name && i.Cap > 0 && (n == 0 || i.Cap < n) {
				n = i.Cap
			}
		}
	}
	return n
}

func readDrives(t *tree.Tree) (ds DriveSet) {
	for _, r := range t.Reg.Drives {
		switch d, why := readDrive(t, r); {
		case why != "":
			ds.Refused = append(ds.Refused, r.ID+": "+why)
		case d != nil:
			ds.Active = append(ds.Active, d)
		}
	}
	if len(ds.Active) > maxDrives {
		for _, d := range ds.Active {
			ds.Refused = append(ds.Refused, fmt.Sprintf("%s: more than %d drives are active", d.Slug, maxDrives))
		}
		ds.Active = nil
	}
	return ds
}

// readDrive returns nil, "" for a drive that is deliberately not running.
func readDrive(t *tree.Tree, r tree.Record) (*Drive, string) {
	f := func(k string) string { return text(r.Fields[k]) }
	state := f("state")
	if state == "" {
		return nil, "it has no state"
	}
	if state != "active" {
		return nil, ""
	}
	d := &Drive{Slug: r.ID, Intensity: f("intensity"), Starts: f("starts"), Expires: f("expires"), Why: f("why")}
	starts, okS := day(d.Starts)
	expires, okE := day(d.Expires)
	today, _ := day(t.Now.UTC().Format(time.DateOnly))
	switch {
	case f("declared-by") == "":
		return nil, "nobody declared it"
	case intensityPoints[d.Intensity] == 0:
		return nil, "intensity must be focus, push or surge"
	case !okS || !okE || expires.Before(starts):
		return nil, "starts and expires must be dates in order"
	case expires.Sub(starts) > maxDriveDays*24*time.Hour:
		return nil, fmt.Sprintf("it runs longer than %d days", maxDriveDays)
	case today.After(expires):
		return nil, "it expired on " + d.Expires
	case today.Before(starts):
		return nil, ""
	}
	items, _ := r.Fields["items"].([]any)
	for n, x := range items {
		m, _ := x.(map[string]any)
		it, why := readItem(t, d, m)
		if why != "" {
			return nil, fmt.Sprintf("item %d %s", n+1, why)
		}
		d.Items = append(d.Items, it)
	}
	return d, ""
}

func readItem(t *tree.Tree, d *Drive, m map[string]any) (DriveItem, string) {
	f := func(k string) string { return text(m[k]) }
	switch {
	case f("stream") != "":
		it := DriveItem{Kind: "stream", Ref: f("stream")}
		if it.Cap, _ = m["drive-stream-cap"].(int); it.Cap < 0 {
			return it, "has a negative cap"
		}
		if !slices.ContainsFunc(t.Streams, func(s *tree.Stream) bool { return s.Name == it.Ref }) {
			return it, "names no stream on the board: " + it.Ref
		}
		return it, ""
	case f("brief") != "":
		it := DriveItem{Kind: "brief", Ref: f("brief")}
		if b := t.ByID[fact.ID(it.Ref)]; b == nil || b.Archived {
			return it, "names no brief on the board: " + it.Ref
		}
		return it, ""
	case f("issue") != "":
		it := DriveItem{Kind: "issue", Ref: f("issue")}
		if repo, _, _ := strings.Cut(it.Ref, "#"); !strings.Contains(repo, "/") || !issueRef(it.Ref) {
			return it, "must name its issue as owner/repo#N"
		}
		return it, ""
	case f("owner") == "operator":
		it := DriveItem{Kind: "operator-act", Ref: f("unblocks"), Since: f("since")}
		if it.Ref == "" {
			return it, "does not say what the operator's act unblocks"
		}
		if it.Since == "" {
			it.Since = d.Starts
		}
		if _, ok := day(it.Since); !ok {
			return it, "has a since that is not a date"
		}
		return it, ""
	case f("needs") == "brief":
		return DriveItem{Kind: "plan-gap"}, ""
	}
	return DriveItem{}, "is not a stream, brief, issue, operator act or missing brief"
}

// boost adds the strongest drive to each eligible brief and lifts the few that others wait on.
func (b *Board) boost(eligible []*Decision) {
	if len(b.Drives.Active) == 0 || len(eligible) == 0 {
		return
	}
	for _, d := range b.Drives.Active {
		n := 0
		for _, e := range eligible {
			if d.covers(e.ID) {
				n++
			}
		}
		d.Share = float64(n) / float64(len(eligible))
		points := intensityPoints[d.Intensity]
		if d.Share > maxDriveShare {
			points = int(float64(points) * maxDriveShare / d.Share)
		}
		for _, e := range eligible {
			if points > e.Boost && d.covers(e.ID) {
				e.Boost, e.Drive = points, d.Slug
			}
		}
	}
	agreed := map[fact.ID][]fact.ID{} // edges both ends declare
	for _, d := range b.Decisions {
		for _, dep := range d.brief.Depends {
			if p := b.byID[fact.ID(dep)]; p != nil && p != d && slices.Contains(p.brief.Unblocks, string(d.ID)) {
				agreed[p.ID] = append(agreed[p.ID], d.ID)
			}
		}
	}
	for _, e := range eligible {
		e.critical = b.countWaiting(agreed, e.ID) >= criticalUnlocks || b.controls(e.ID)
	}
}

// DriveRoom is how many more briefs of drives may be started, given those under way. all is 0 while no
// drive is in force. Claims that were not read leave no room, since nobody knows what is under way.
func (b *Board) DriveRoom() (all, underWay, room int) {
	if len(b.Drives.Active) == 0 {
		return 0, 0, 0
	}
	for id := range b.Claims.Branch {
		if slices.ContainsFunc(b.Drives.Active, func(d *Drive) bool { return d.covers(id) }) {
			underWay++
		}
	}
	if !b.Claims.Known {
		return driveWorkers, underWay, 0
	}
	return driveWorkers, underWay, max(0, driveWorkers-underWay)
}

// controls: an open finding names this brief as the work that will fix it.
func (b *Board) controls(id fact.ID) bool {
	return slices.ContainsFunc(b.t.Reg.Findings, func(f tree.Record) bool {
		return !resolved(f) && strings.Replace(text(f.Fields["control"]), "/brief-", "/", 1) == string(id)
	})
}

// DriveStatus is where a drive stands.
type DriveStatus struct {
	Slug     string              `json:"slug"`
	State    string              `json:"state"`
	Progress [2]int              `json:"progress"` // done, total
	Briefs   map[string][]string `json:"briefs"`   // by stage
	Acts     []DriveItem         `json:"acts,omitempty"`
}

const (
	stDone     = "done"
	stInFlight = "in-flight"
	stReview   = "review"
	stBlocked  = "blocked"
	stReady    = "ready"
)

func (b *Board) stage(d *Decision) string {
	switch d.brief.State.Status {
	case fact.Done, fact.Verified, fact.Withdrawn:
		return stDone
	case fact.Implemented:
		return stReview
	case fact.InProgress:
		return stInFlight
	case fact.Blocked:
		return stBlocked
	}
	if d.has(Claimed) != nil {
		return stInFlight
	}
	if !d.Eligible() {
		return stBlocked
	}
	return stReady
}

func driveStatus(b *Board) []DriveStatus {
	var out []DriveStatus
	for _, dr := range b.Drives.Active {
		st := DriveStatus{Slug: dr.Slug, Briefs: map[string][]string{}}
		gap := false
		for _, it := range dr.Items {
			gap = gap || it.Kind == "plan-gap"
			if it.Kind == "operator-act" {
				st.Acts = append(st.Acts, it)
			}
			for _, d := range b.Decisions {
				if it.Kind == "stream" && it.Ref == d.ID.Stream() || it.Kind == "brief" && it.Ref == string(d.ID) {
					s := b.stage(d)
					st.Briefs[s] = append(st.Briefs[s], string(d.ID))
					st.Progress[1]++
				}
			}
		}
		slices.SortStableFunc(st.Acts, func(x, y DriveItem) int { return strings.Compare(x.Since, y.Since) }) // oldest first
		st.Progress[0] = len(st.Briefs[stDone])
		switch {
		case gap || len(st.Briefs[stReady])+len(st.Briefs[stInFlight]) > 0:
			st.State = "ROLLING"
		case len(st.Acts) > 0:
			st.State = "WAITING-ON-OPERATOR"
		case len(st.Briefs[stReview]) > 0:
			st.State = "WAITING-ON-REVIEW"
		case len(st.Briefs[stBlocked]) > 0:
			st.State = "STUCK"
		default:
			st.State = "ROLLING"
		}
		out = append(out, st)
	}
	return out
}
