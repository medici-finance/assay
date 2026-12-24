package board

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A delivered row whose README still says todo would be written to implemented by the scheduled reconcile, unless that
// adds a lint problem. This file asks that question, and routes the rows it holds back.

const (
	flipClean = iota
	flipHeld
	flipUnchecked
)

type flipVerdict struct {
	problems  []string
	unchecked string
}

func (f *flipVerdict) state() int {
	switch {
	case f == nil:
		return flipClean
	case f.unchecked != "":
		return flipUnchecked
	case len(f.problems) > 0:
		return flipHeld
	}
	return flipClean
}

func (f *flipVerdict) label() string {
	if f.state() == flipUnchecked {
		return "flip hold could-not-check: " + f.unchecked
	}
	return "flip held: " + strings.Join(f.problems, "; ")
}

func (f *flipVerdict) remedy() string {
	if f.state() == flipUnchecked {
		return "the reconcile's lint hold could not evaluate this row, so whether reconciling clears it is unknown — run `statusgen reconcile --backfill` on a full checkout to see the verdict. Do not re-dispatch it"
	}
	return "the reconcile's lint hold refuses to write this row, so reconciling cannot clear it — clear the problem the hold names: cite the approved design-decision record in the brief's `design:` (lifecycle-v1 §4.4), or record the human ruling in `ruling:` (lifecycle-v1 §4.5); the next reconcile then writes the row. Do not re-dispatch it"
}

// statusRules are the lint rules whose problems turn on a row's status.
var statusRules = []func(*View) report{streamShape, briefFiles, placeholders, archivedPlaceholders, designProblemsOf, deployGate,
	attribution, verifyRowClasses, scopedClosure, danglingSatisfies, movedHold, drivePlans}

func designProblemsOf(v *View) report { return designProblems(v) }

const movedHoldKey = "decision hold of the moved board"

// movedHold is the decision-gate hold of a board whose rows are being moved; moved says when it is asked again.
func movedHold(v *View) report {
	return once(v, movedHoldKey, func() report { return decisionHold(v) })
}

// holdWatches is whether the decision-gate hold is asked again after a row moved: only for a brief that is gate: human
// or unreadable now, so the move of one just relabelled goes unseen, unless two streams or rows share a name.
func (v *View) holdWatches(s *Stream, num string) bool {
	return once(v, "rows share a name", v.rowsShareName) || slices.ContainsFunc([]string{filepath.Base(s.Dir), s.Name}, func(stream string) bool {
		g := once(v, "gates on disk", func() gateBoard { return v.gatesOnDisk("", nil) })[stream+"/"+briefNumKey(num)]
		return g != nil && (g.gate == "human" || g.unreadable != "" || g.garbled)
	})
}

func (v *View) rowsShareName() bool {
	owner := map[string]*Stream{}
	for _, s := range v.streams {
		for _, name := range []string{filepath.Base(s.Dir), s.Name} {
			if owner[name] != nil && owner[name] != s {
				return true
			}
			owner[name] = s
		}
		seen := map[string]bool{}
		for _, b := range s.Briefs {
			if seen[b.Num] {
				return true
			}
			seen[b.Num] = true
		}
	}
	return false
}

func (v *View) flips() map[string]*flipVerdict {
	return once(v, "flips", func() map[string]*flipVerdict { return map[string]*flipVerdict{} })
}

// flip judges each row not judged before, in order; a move that adds nothing stays in place for the next.
func (v *View) flip(ask map[string]int) {
	board, flips := v, v.flips()
	for _, key := range slices.Sorted(maps.Keys(ask)) {
		if flips[key] != nil {
			continue
		}
		verdict, next := board.tryFlip(key)
		if flips[key] = verdict; next != nil {
			board = next
		}
	}
}

func (v *View) tryFlip(key string) (*flipVerdict, *View) {
	dir, num, ok := briefKey(key)
	readme := filepath.Join(v.root, "docs", "streams", dir, "README.md")
	raw, err := v.read(readme)
	if ok && err != nil && !os.IsNotExist(err) {
		return &flipVerdict{unchecked: "the reconcile's hold evaluation failed (" + readme + ": " + err.Error() + ")"}, nil
	}
	edit, changed := writeStatus(string(raw), num, "implemented")
	if !ok || err != nil || !changed {
		stream, _, _ := strings.Cut(key, "/")
		return &flipVerdict{unchecked: "the reconcile found no todo row for " + key + " under docs/streams/" + stream + "/README.md to write"}, nil
	}
	added, next, found := v.tryMove(dir, num, map[string]string{readme: edit.content})
	switch {
	case !found:
		return &flipVerdict{unchecked: noModelRow(key)}, nil
	case len(added) == 0:
		return &flipVerdict{}, next
	}
	return &flipVerdict{problems: added}, nil
}

func noModelRow(key string) string {
	return fmt.Sprintf("could-not-check: %s has a README row but no row in the lint's stream model, so the write cannot be evaluated against the lint", key)
}

// tryMove is the board with one row implemented and the given files in place, and the problems that adds.
func (v *View) tryMove(dir, num string, files map[string]string) (added []string, next *View, found bool) {
	at := slices.IndexFunc(v.streams, func(s *Stream) bool { return (filepath.Base(s.Dir) == dir || s.Name == dir) && s.row(num) != nil })
	if at < 0 {
		return nil, nil, false
	}
	was := map[string]int{}
	for _, p := range v.statusProblems(at) {
		was[p]++
	}
	next = v.moved(at, num, files) // after, to share what the board read
	for _, p := range next.statusProblems(at) {
		if was[p]--; was[p] < 0 {
			added = append(added, p)
		}
	}
	return added, next, true
}

// statusProblems runs the status rules with one stream in scope: a move changes no other stream's.
func (v *View) statusProblems(at int) []string {
	only := *v
	only.checked = v.streams[at : at+1]
	return once(v, "status problems "+strconv.Itoa(at), func() (out []string) {
		for _, rule := range statusRules {
			out = append(out, rule(&only).P...)
		}
		return out
	})
}

// moved is the same repository with one row's status rewritten.
func (v *View) moved(at int, num string, files map[string]string) *View {
	again := v.holdWatches(v.streams[at], num)
	next := *v
	next.files = maps.Clone(v.files)
	for path, content := range files {
		next.files[path] = fileRead{data: []byte(content)}
	}
	s := *v.streams[at]
	s.Briefs = slices.Clone(s.Briefs)
	s.row(num).Status = "implemented"
	swap := func(all []*Stream) []*Stream {
		all = slices.Clone(all)
		if i := slices.Index(all, v.streams[at]); i >= 0 {
			all[i] = &s
		}
		return all
	}
	next.universe, next.checked = swap(v.universe), swap(v.checked)
	next.streams = swap(v.streams)
	next.memo = maps.Clone(v.memo)
	for key := range next.memo {
		if strings.HasPrefix(key, "status problems ") || in(key, "eligibility", "witnessed "+s.Name) || again && key == movedHoldKey {
			delete(next.memo, key)
		}
	}
	return &next
}

type statusEdit struct{ content, from, before, after string }

// writeStatus rewrites the Status cell of an open row.
func writeStatus(content, num, status string) (edit statusEdit, changed bool) {
	lines := strings.Split(content, "\n")
	column, width := -1, -1
	for i, line := range lines {
		if !isTableRow(line) {
			column = -1
			continue
		}
		cells := splitRow(line)
		if at := statusColumn(cells); at >= 0 {
			column, width = at, len(cells)
			continue
		}
		row := strings.TrimSpace(cells[0])
		if column < 0 || len(cells) != width || in(row, "", "#") || strings.HasPrefix(row, "---") || row != num {
			continue
		}
		cell := cells[column]
		was := strings.TrimSpace(cell)
		if !in(lower(was), "todo", "in-progress") {
			return edit, false
		}
		cells[column] = strings.Replace(cell, was, status, 1)
		lines[i] = "|" + strings.Join(cells, "|") + "|"
		return statusEdit{strings.Join(lines, "\n"), lower(was), line, lines[i]}, true
	}
	return edit, false
}

// statusColumn finds the Status column of a briefs-table header, -1 for any other row.
func statusColumn(cells []string) int {
	status, brief := -1, false
	for i, c := range cells {
		switch lower(strings.TrimSpace(c)) {
		case "brief":
			brief = true
		case "status":
			status = i
		}
	}
	if !brief {
		return -1
	}
	return status
}

var (
	reconcileSubjectRe = regexp.MustCompile(`^chore\(board\): reconcile [0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	reconcileHeldRe    = regexp.MustCompile(`^  (\S+)\s+(?:todo|in-progress) -> implemented\s+\[PR #([0-9]+)(?: \(merged ([0-9a-f]{7,64})\))?\]\s*$`)
	rulingOnRe         = regexp.MustCompile(`decision issue #([0-9]+) has no recorded ruling`)
)

// heldRow is a row some pull request delivered and the reconcile did not write.
type heldRow struct {
	key    string
	number int
	sha    string // "" when unknown
	repo   string
}

// reconcileHeld is the held list the last reconcile on this branch recorded in its commit message.
func (v *View) reconcileHeld() []heldRow {
	if v.hasNoGitDir() {
		return nil
	}
	return once(v, "reconcile held", func() []heldRow {
		l := v.merges()
		for _, c := range l.line {
			subject, body := c.subject()
			if m := mergeSubjectRe.FindStringSubmatch(subject); m != nil && m[2] == "board/reconcile" && len(c.parents) == 2 {
				if tip := l.commits[c.parents[1]]; tip != nil {
					subject, body = tip.subject()
				}
			}
			if !reconcileSubjectRe.MatchString(subject) || !strings.Contains("\n"+body, "\nreconcile --apply:") {
				continue
			}
			return l.heldRows(body)
		}
		return nil
	})
}

func (l *landedRead) heldRows(body string) (rows []heldRow) {
	held := false
	for line := range strings.SplitSeq(body, "\n") {
		if !strings.HasPrefix(line, " ") {
			held = strings.HasPrefix(line, "reconcile --apply: held ")
			continue
		}
		m := reconcileHeldRe.FindStringSubmatch(line)
		if !held || m == nil {
			continue
		}
		stream, num, ok := briefKey(m[1])
		number, err := strconv.Atoi(m[2])
		if !ok || err != nil || number <= 0 {
			continue
		}
		full := ""
		for _, c := range l.line {
			if m[3] != "" && strings.HasPrefix(c.sha, m[3]) {
				if full != "" {
					full = ""
					break
				}
				full = c.sha
			}
		}
		rows = append(rows, heldRow{key: stream + "/" + num, number: number, sha: full})
	}
	return rows
}

// recordOwed says what record a delivered row waits for, and from whom.
type recordOwed struct {
	PR, NextAct, Owner, Doubt string
	Missing                   []string
	Blocking                  bool
}

// applyHolds marks the rows Next-up must hold back: phantoms, and delivered rows that owe a record.
func (v *View) applyHolds(dispatch bool) {
	finds, _ := v.phantoms(v.streams)
	owed := map[string]heldRow{}
	for _, f := range finds {
		if f.hold == "" {
			continue
		}
		f.row.PhantomHeld, f.row.PhantomFlip = f.hold, f.flip.state()
		if f.flip.state() == flipHeld {
			key := filepath.Base(f.stream.Dir) + "/" + f.row.Num
			owed[key] = heldRow{key, f.pr.number, f.pr.sha, f.pr.repo}
		}
	}
	unjudged := map[string]bool{} // a dispatch holds what the reconcile lists without judging it again
	for _, c := range v.reconcileHeld() {
		if _, ok := owed[c.key]; !ok {
			owed[c.key] = c
			unjudged[c.key] = dispatch
		}
	}
	status, waits := map[string]string{}, map[string][]string{}
	for _, s := range v.streams {
		for _, b := range s.Briefs {
			id := s.Name + "/" + b.Num
			status[id] = b.Status
			for _, dep := range b.Depends {
				waits[dep] = append(waits[dep], id)
			}
		}
	}
	for c := range v.owing(owed) {
		if unjudged[c.key] {
			c.row.RecordOwed = &recordOwed{}
			continue
		}
		held, flip := owed[c.key], v.flips()[c.key]
		if flip.state() != flipHeld {
			continue
		}
		dependents := append(slices.Clone(waits[c.id]), c.row.Unblocks...)
		if c.file != nil {
			dependents = append(dependents, c.file.Unblocks...)
		}
		blocking := slices.ContainsFunc(dependents, func(d string) bool {
			return status[d] != "" && d != c.id && status[d] != "done" && !isWithdrawn(status[d])
		})
		c.row.RecordOwed = owedRecord(c.id, held, flip.problems, c.file, v.deliveryDoubt(held), blocking)
	}
}

type owingRow struct {
	key, id string
	row     *Brief
	file    *BriefFile
}

func (v *View) owing(owed map[string]heldRow) func(func(owingRow) bool) {
	return func(yield func(owingRow) bool) {
		for _, s := range v.streams {
			for i := range s.Briefs {
				b := &s.Briefs[i]
				key := filepath.Base(s.Dir) + "/" + b.Num
				if _, ok := owed[key]; !ok || !in(b.Status, "todo", "in-progress") {
					continue
				}
				o := owingRow{key: key, id: s.Name + "/" + b.Num, row: b}
				if a := v.artifacts(s, b.Num); a != nil {
					o.file, _ = v.brief(a.path)
				}
				if !yield(o) {
					return
				}
			}
		}
	}
}

// deliveryDoubt questions a delivery whose commit touched only documents.
func (v *View) deliveryDoubt(h heldRow) string {
	if alteredGit() != "" {
		return ""
	}
	if h.sha == "" || h.repo != "" {
		return ""
	}
	out, err := v.git.run("diff-tree", "--no-commit-id", "--name-only", "-r", "--no-renames", "-z", h.sha+"^1", h.sha)
	files := strings.Split(strings.TrimRight(out, "\x00"), "\x00")
	if err != nil || files[0] == "" {
		return ""
	}
	for _, f := range files {
		if !strings.HasPrefix(f, "docs/") && !strings.HasPrefix(f, "changelog/") && (strings.Contains(f, "/") || !strings.HasSuffix(f, ".md")) {
			return ""
		}
	}
	return fmt.Sprintf("PR #%d changed only docs or changelog files", h.number)
}

func owedRecord(id string, h heldRow, problems []string, bf *BriefFile, doubt string, blocking bool) *recordOwed {
	var design, noIssue, noRuling bool
	issue := 0
	for _, p := range problems {
		switch {
		case strings.Contains(p, "has no design: record"), strings.Contains(p, "is not a valid design-decision reference"),
			strings.Contains(p, "a dangling design reference"):
			design = true
		case strings.Contains(p, "no decision issue is recorded"):
			noIssue = true
		case strings.Contains(p, "has no recorded ruling"):
			noRuling = true
		}
		if m := rulingOnRe.FindStringSubmatch(p); m != nil && issue == 0 {
			issue, _ = strconv.Atoi(m[1])
		}
	}
	if issue == 0 && bf != nil {
		issue = bf.DecisionIssue
	}
	on := "the decision issue"
	if issue > 0 {
		on = fmt.Sprintf("#%d", issue)
	}
	record := "DR-<slug>"
	if bf != nil && decisionIDRe.MatchString(bf.Design) {
		record = bf.Design
	} else if dr := "DR-" + strings.ReplaceAll(id, "/", "-"); decisionIDRe.MatchString(dr) {
		record = dr
	}
	ro := &recordOwed{PR: fmt.Sprintf("PR %s#%d", h.repo, h.number), Doubt: doubt, Blocking: blocking, Owner: "driver"}
	if design {
		ro.Missing = append(ro.Missing, "design record")
	}
	if noIssue {
		ro.Missing = append(ro.Missing, "decision issue")
	}
	if noRuling {
		ro.Missing = append(ro.Missing, "ruling on decision issue "+on)
	}
	switch {
	case !blocking:
		ro.Owner, ro.NextAct = "—", "held: not blocking (per #5145)"
	case doubt != "":
		ro.Owner, ro.NextAct = "brief owner", fmt.Sprintf("confirm %s delivered %s (%s), or record what did", ro.PR, id, doubt)
	case noIssue:
		ro.Owner, ro.NextAct = "desk", fmt.Sprintf("file the decision issue for %s and record it in decision-issue:; the driver then rules", id)
		if design {
			ro.NextAct += fmt.Sprintf(" in a comment naming %s", record)
		}
	case noRuling && design:
		ro.NextAct = fmt.Sprintf("rule on %s in one comment naming %s and %s; the desk then lands the record, design: and ruling: in one push", on, id, record)
	case noRuling:
		ro.NextAct = fmt.Sprintf("rule on %s in a comment naming %s; the desk then links it in ruling:", on, id)
	case design && issue == 0:
		ro.Owner = "desk"
		ro.NextAct = fmt.Sprintf("file the decision issue for %s and record it in decision-issue:; the driver then rules in a comment naming %s", id, record)
	case design:
		ro.NextAct = fmt.Sprintf("post a comment on %s naming %s (registers-v1 §7.5 condition 5: a ruling that names only the brief does not corroborate the record); the desk then lands design: and ruling: in one push", on, record)
	default:
		ro.Owner, ro.NextAct = "brief owner", "clear the hold's lint PROBLEM: "+strings.Join(problems, "; ")
	}
	return ro
}
