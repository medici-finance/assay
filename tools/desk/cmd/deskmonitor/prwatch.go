package main

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// prwatch.go — a cycle over a long queue (#6041).
//
// Up to prDetailPerCycle open PRs, a cycle reads everything of every PR. That read costs the forge
// over a tenth of a second for each PR, and desks poll often, so a longer queue is read in two
// parts. The light list holds every open PR, so what opened, moved, flipped or closed is known at
// once. Reviews, checks and merge state are read for prDetailPerCycle PRs, the ones where something
// is likely to be new. A check that is run again, or a merge state that changes because main moved,
// leaves no trace in the light list, so prTurnPerCycle of those reads always go to the PRs that
// were not read for longest: with n open PRs each one is read at least every n/prTurnPerCycle cycles.
const (
	prDetailPerCycle = 100
	prTurnPerCycle   = 25
)

// prMark is what is remembered of a PR from the cycle that last read it in full.
type prMark struct {
	head, updated string // "-": nothing
	cycle         int
	settled       bool // no check was still running, and the forge had worked out the merge state
}

func (m prMark) line(number int) string {
	return fmt.Sprintf("%d %s %s %d %t", number, cmp.Or(m.head, "-"), cmp.Or(m.updated, "-"), m.cycle, m.settled)
}

// prKnown is what the earlier cycles left: the marks, and the heads and merge states of the primary
// baseline.
type prKnown struct {
	marks      map[int]prMark
	head       map[int]string
	mergeState map[int]string
	cycle      int
}

const prWatchDir = "watch-v1"

// readKnown returns nothing where there is no baseline, or no whole set of marks: the next read is
// then a whole one, which costs more and knows more.
func readKnown(dir, repo string) prKnown {
	primary, err := readStateLines(statePath(dir, repo))
	if err != nil {
		return prKnown{}
	}
	lines, err := readStateLines(statePath(filepath.Join(dir, prWatchDir), repo))
	if err != nil {
		return prKnown{}
	}
	k := prKnown{marks: map[int]prMark{}, head: map[int]string{}, mergeState: map[int]string{}}
	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) != 5 {
			return prKnown{}
		}
		n, err1 := strconv.Atoi(f[0])
		cycle, err2 := strconv.Atoi(f[3])
		settled, err3 := strconv.ParseBool(f[4])
		if err1 != nil || err2 != nil || err3 != nil {
			return prKnown{}
		}
		k.marks[n] = prMark{head: f[1], updated: f[2], cycle: cycle, settled: settled}
		k.cycle = max(k.cycle, cycle)
	}
	for _, l := range primary {
		f := prFields(l)
		if n, err := strconv.Atoi(f[0]); err == nil {
			k.head[n], k.mergeState[n] = f[1], f[4]
		}
	}
	return k
}

// writeMarks follows the primary baseline. A cycle fed by --from-review has no marks and leaves
// the old ones: they only make a PR look changed.
func writeMarks(dir, repo string, snap prSnapshot) error {
	if snap.marks == nil {
		return nil
	}
	side := filepath.Join(dir, prWatchDir)
	err := os.MkdirAll(side, 0o700)
	if err == nil {
		err = writeState(side, repo, snap.marks)
	}
	if err != nil {
		return precondition("cannot write state file '%s': %v", statePath(side, repo), err)
	}
	return nil
}

func markOf(c deskkit.QueuedChange, cycle int) prMark {
	settled := c.MonitorChecksComplete && c.MergeStateStatus != "UNKNOWN"
	for _, r := range c.Rollup {
		switch {
		case r.Typename == "CheckRun" && !strings.EqualFold(r.Status, "COMPLETED"),
			r.Typename == "StatusContext" && (strings.EqualFold(r.State, "PENDING") || strings.EqualFold(r.State, "EXPECTED")):
			settled = false
		}
	}
	return prMark{head: c.HeadSHA, updated: c.UpdatedAt, cycle: cycle, settled: settled}
}

// addRead adds a PR that was read in full. c is how the list shows it.
func (s *prSnapshot) addRead(c deskkit.OpenChange, q deskkit.QueuedChange, known prKnown, reviewer string) {
	if s.feedback == nil {
		s.feedback, s.late, s.merge = map[int]deskkit.MonitorFeedback{}, map[int]bool{}, map[string]string{}
	}
	s.feedback[c.Number] = q.MonitorFeedback(reviewer)
	s.rows = append(s.rows, prRowOf(c, q.MergeStateStatus))
	s.marks = append(s.marks, markOf(q, known.cycle+1).line(c.Number))

	m, seen := known.marks[c.Number]
	if !seen {
		return
	}
	s.late[c.Number] = c.HeadSHA != "" && known.head[c.Number] == c.HeadSHA && m.head != c.HeadSHA
	// The state of a PR never read before was unknown to this monitor, which is no news of the PR.
	// What asks for work is.
	if m.head == "-" && known.mergeState[c.Number] == "UNKNOWN" && q.MergeStateStatus != "DIRTY" && q.MergeStateStatus != "BEHIND" {
		s.merge[strconv.Itoa(c.Number)] = q.MergeStateStatus
	}
}

// learnt is the baseline with the merge states in it that need no line.
func (s prSnapshot) learnt(baseline []string) []string {
	out := slices.Clone(baseline)
	for i, l := range out {
		f := prFields(l)
		if state, ok := s.merge[f[0]]; ok {
			f[4] = state
			out[i] = strings.Join(f[:], " ")
		}
	}
	return out
}

// choosePRs picks the PRs to read in full this cycle.
func choosePRs(rows []deskkit.OpenChange, marks map[int]prMark) []deskkit.OpenChange {
	if len(rows) <= prDetailPerCycle {
		return rows
	}
	urgency := func(c deskkit.OpenChange) int {
		m, seen := marks[c.Number]
		switch {
		case !seen || m.head != cmp.Or(c.HeadSHA, "-") || m.updated != cmp.Or(c.UpdatedAt, "-"):
			return 0
		case !m.settled:
			return 1
		}
		return 2
	}
	longest := func(a, b deskkit.OpenChange) int {
		return cmp.Or(cmp.Compare(marks[a.Number].cycle, marks[b.Number].cycle), cmp.Compare(a.Number, b.Number))
	}
	rest := slices.Clone(rows)
	slices.SortFunc(rest, func(a, b deskkit.OpenChange) int {
		return cmp.Or(cmp.Compare(urgency(a), urgency(b)), longest(a, b))
	})
	urgent := prDetailPerCycle - prTurnPerCycle
	slices.SortFunc(rest[urgent:], longest)
	return rest[:prDetailPerCycle]
}

func watchPRs(f deskkit.Forge, fr deskkit.ForgeRepo, known prKnown, limit int) (prSnapshot, error) {
	list, err := deskkit.OpenChangeRows(f, fr)
	if err != nil {
		return prSnapshot{}, err
	}
	resolution, err := deskkit.ForgeKindFor(fr)
	if err != nil {
		return prSnapshot{}, err
	}
	snap := prSnapshot{source: string(resolution.Kind)}
	if list.TruncatedAtCap {
		snap.forgeCapAt = list.Cap
	}
	var got deskkit.ChosenChanges
	chosen := map[int]bool{}
	if !list.TruncatedAtCap && (len(list.Changes) < limit || limit >= list.Cap) { // else the cycle takes nothing from this read
		pick := choosePRs(list.Changes, known.marks)
		for _, c := range pick {
			chosen[c.Number] = true
		}
		got, err = deskkit.QueuedChanges(f, fr, pick)
		switch {
		case isRateLimited(err):
			return prSnapshot{}, err
		case err != nil:
			snap.unread = fmt.Sprintf("%d PR(s) could not be read (forge: %s)", len(pick), diagnostic(err))
		case len(got.Unread) > 0:
			slices.Sort(got.Unread)
			snap.unread = strings.ReplaceAll("#"+strings.Trim(fmt.Sprint(got.Unread), "[]"), " ", ", #") + " could not be read"
		}
	}
	reviewer, _ := deskkit.RoleAppLogin("reviewer")
	for _, c := range list.Changes {
		if q, ok := got.Read[c.Number]; ok && q.HeadSHA == c.HeadSHA {
			snap.addRead(c, q, known, reviewer)
			continue
		}
		mergeState, seen := known.mergeState[c.Number]
		if !seen && resolution.Kind == deskkit.ForgeGitHub {
			mergeState = "UNKNOWN" // the forge's own word until it is worked out
		}
		snap.rows = append(snap.rows, prRowOf(c, mergeState))
		m := known.marks[c.Number]
		if chosen[c.Number] {
			// It had its turn, and it is still to be read.
			m = prMark{head: m.head, cycle: known.cycle + 1}
		}
		snap.marks = append(snap.marks, m.line(c.Number))
	}
	return snap, nil
}
