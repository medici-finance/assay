package legacy

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Landing is a commit on the line the board's own job lands on. Its author is what the commit
// says; only the caller's choice of commits makes it worth reading.
type Landing struct {
	By            fact.Actor
	At            time.Time
	Subject, Body string
}

var (
	jobSubjectRe = regexp.MustCompile(`^chore\(board\): reconcile \d{4}-\d{2}-\d{2}$`)
	reportRe     = regexp.MustCompile(`^  (\S+) +(?:todo|in-progress) -> implemented(   \S+)?   \[PR ([\w.-]+/[\w.-]+)?#(\d+) \(merged ([0-9a-f]{7,64})\)\]$`)
	heldRe       = regexp.MustCompile(`^reconcile --apply: held (\d+) (?:(row)\(s\)(?: — .*)?|brief\(s\)(?:: (.*))?)$`)
	movedRe      = regexp.MustCompile(`^  (\S+) +\S+ -> \S+ `)
)

// JobSubject reports the exact subject of the scheduled job's commit.
func JobSubject(s string) bool { return jobSubjectRe.MatchString(s) }

// writer is who made the scheduled job's report, if one of its writers did.
func (l Landing) writer(writers []fact.Actor) (fact.Actor, bool) {
	i := slices.IndexFunc(writers, func(w fact.Actor) bool { return w.UID != 0 && w.UID == l.By.UID })
	if i < 0 || !JobSubject(l.Subject) {
		return fact.Actor{}, false
	}
	return writers[i], true
}

// saysHeld: the line says that something is held. A line set in belongs to a list, so there
// only the job's own words count.
func saysHeld(line string) bool {
	t := strings.ToLower(strings.TrimSpace(line))
	return strings.Contains(t, "held") && (!strings.HasPrefix(line, "  ") || strings.HasPrefix(t, "reconcile"))
}

// Held reads the briefs the scheduled job found delivered but could not record, from the newest
// report one of its writers made. They are inferred: enough to keep the work from being handed
// out again, and proof of nothing. A report may only name them; what delivered each one is then
// in the newest earlier report that lists it. Every brief a report holds is in out, or prob says
// why not, unless the records of its stream tell (recorded). landings come newest first; merge
// completes a shortened commit and dates it.
func Held(landings []Landing, writers []fact.Actor, own func(string) (fact.ID, bool), merge func(string) (string, time.Time), recorded func(fact.ID) bool) (out []fact.Event, prob []string) {
	bad := func(format string, a ...any) { prob = append(prob, "held-unreadable: "+fmt.Sprintf(format, a...)) }
	for i, l := range landings {
		by, ok := l.writer(writers)
		lines := strings.Split(l.Body, "\n")
		if !ok || !strings.Contains("\n"+l.Body, "\nreconcile --apply: ") && !slices.ContainsFunc(lines, saysHeld) {
			continue
		}
		count := func(said string, n int) {
			if want, err := strconv.Atoi(said); err != nil || want != n {
				bad("the job's report says it held %s and lists %d", said, n)
			}
		}
		var named []fact.ID
		said, rows := "", 0 // of the list being read
		for _, line := range append(lines, "") {
			if said != "" && !strings.HasPrefix(line, "  ") {
				count(said, rows)
				said = ""
			}
			switch m := heldRe.FindStringSubmatch(line); {
			case m != nil && m[2] == "row":
				said, rows = m[1], 0
			case m != nil:
				names := slices.DeleteFunc(strings.Split(m[3], ", "), func(s string) bool { return s == "" })
				count(m[1], len(names))
				for _, name := range names {
					id, ok := own(name)
					if !ok || slices.Contains(named, id) {
						bad("%q is not one brief of this repository", name)
						continue
					}
					named = append(named, id)
				}
			case said == "" && saysHeld(line):
				bad("a line about held briefs has another shape: %q", line[:min(len(line), 80)])
			case said != "" && !strings.HasPrefix(line, "      would add: "):
				rows++
				m := reportRe.FindStringSubmatch(line)
				if m == nil || m[2] != "" {
					bad("a line of the job's held list has another shape: %q", line[:min(len(line), 80)])
					continue
				}
				e, ok := l.delivery(m, by, own, merge)
				if e.Basis = fact.Inferred; !ok || slices.ContainsFunc(out, func(o fact.Event) bool { return o.Brief == e.Brief }) {
					bad("%s is not one brief of this repository", m[1])
					continue
				}
				out = append(out, e)
			}
		}
		earlier := listed(landings[i+1:], writers, named, own, merge)
		for _, id := range named {
			if e, ok := earlier[id]; ok {
				out = append(out, e)
			} else if !recorded(id) {
				bad("the job holds %s, and no earlier report says which change delivered it", id)
			}
		}
		return out, prob
	}
	return nil, nil
}

// listed finds each brief in the newest report that holds it with the change that delivered it.
// A report that moved a brief on ends the search: what the brief is held for now came after it.
func listed(landings []Landing, writers []fact.Actor, ids []fact.ID, own func(string) (fact.ID, bool), merge func(string) (string, time.Time)) map[fact.ID]fact.Event {
	open, out := slices.Clone(ids), map[fact.ID]fact.Event{}
	for _, l := range landings {
		if len(open) == 0 {
			break
		}
		by, ok := l.writer(writers)
		if !ok {
			continue
		}
		found := map[fact.ID][]string{} // nil: it moved on, or is there twice
		head := ""
		for line := range strings.SplitSeq(l.Body, "\n") {
			if !strings.HasPrefix(line, "  ") {
				head = line
				continue
			}
			var ref string
			row := reportRe.FindStringSubmatch(line)
			if heldRe.MatchString(head) && row != nil && row[2] == "" {
				ref = row[1]
			} else if m := movedRe.FindStringSubmatch(line); strings.HasPrefix(head, "reconcile --apply: wrote ") && m != nil {
				ref, row = m[1], nil
			} else {
				continue
			}
			if id, ok := own(ref); ok && slices.Contains(open, id) {
				if _, twice := found[id]; twice {
					row = nil
				}
				found[id] = row
			}
		}
		for id, row := range found {
			open = slices.DeleteFunc(open, func(o fact.ID) bool { return o == id })
			if row == nil {
				continue
			}
			if e, ok := l.delivery(row, by, own, merge); ok {
				e.Basis = fact.Inferred
				out[id] = e
			}
		}
	}
	return out
}

// delivery is what one line of the job's report says.
func (l Landing) delivery(m []string, by fact.Actor, own func(string) (fact.ID, bool), merge func(string) (string, time.Time)) (fact.Event, bool) {
	id, ok := own(m[1])
	pr, err := strconv.Atoi(m[4])
	if !ok || err != nil {
		return fact.Event{}, false
	}
	hash, at := merge(m[5])
	if at.IsZero() {
		at = l.At
	}
	return fact.Event{V: 1, Kind: fact.KDelivery, Brief: id, At: at.UTC(), By: by, Commit: hash, Delivery: &fact.Delivery{Repo: m[3], PR: pr, Merge: hash}}, true
}

// writtenRe is a row of the job's report since it names the merge in full. It doesn't name the
// repository, so only a merge that is on this one's line says which change it was.
var writtenRe = regexp.MustCompile(`^  (\S+) (?:todo|in-progress) -> implemented   \[#(\d+) @ ([0-9a-f]{40,64})\]$`)

// written matches a row in either layout, with the groups of reportRe.
func written(line string) []string {
	if m := writtenRe.FindStringSubmatch(line); m != nil {
		return []string{m[0], m[1], m[0], "", m[2], m[3]}
	}
	return reportRe.FindStringSubmatch(line)
}

// Wrote reads the briefs the job did move to implemented, from every report one of its writers
// made, with the change it found each one delivered by.
func Wrote(landings []Landing, writers []fact.Actor, own func(string) (fact.ID, bool), merge func(string) (string, time.Time)) (out []fact.Event) {
	for _, l := range landings {
		by, ok := l.writer(writers)
		if !ok {
			continue
		}
		_, rows, _ := strings.Cut("\n"+l.Body, "\nreconcile --apply: wrote ")
		_, rows, _ = strings.Cut(rows, "\n")
		for line := range strings.SplitSeq(rows, "\n") {
			m := written(line)
			if m == nil && strings.HasPrefix(line, "  ") { // another move
				continue
			}
			if m == nil || m[2] == "" {
				break
			}
			if e, ok := l.delivery(m, by, own, merge); ok {
				e.Basis, e.Note = fact.Imported, "job"
				out = append(out, e)
			}
		}
	}
	return out
}

var rowNumberRe = regexp.MustCompile(`^\d+[a-z]?$`)

// BoardRow reads the number and the status out of one row of a stream's table, whatever its
// columns: "" when the row has no number or no status word.
func BoardRow(line string) (number string, s fact.Status) {
	cells := fact.Cells(line)
	if len(cells) == 0 || !rowNumberRe.MatchString(strings.Trim(cells[0], "`*_ ")) {
		return "", ""
	}
	for _, c := range cells[1:] {
		if s = fact.Status(strings.Trim(c, "`*_ ")); s.Valid() {
			return strings.Trim(cells[0], "`*_ "), s
		}
	}
	return "", ""
}
