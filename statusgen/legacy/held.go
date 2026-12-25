package legacy

import (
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
)

// JobSubject reports the exact subject of the scheduled job's commit.
func JobSubject(s string) bool { return jobSubjectRe.MatchString(s) }

// Held reads the briefs the scheduled job found delivered but could not record, from the newest
// report one of its writers made. They are inferred: enough to keep the work from being handed
// out again, and proof of nothing. landings come newest first; merge completes a shortened
// commit and dates it.
func Held(landings []Landing, writers []fact.Actor, own func(string) (fact.ID, bool), merge func(string) (string, time.Time)) (out []fact.Event, prob []string) {
	for _, l := range landings {
		by := slices.IndexFunc(writers, func(w fact.Actor) bool { return w.UID != 0 && w.UID == l.By.UID })
		if by < 0 || !JobSubject(l.Subject) || !strings.Contains("\n"+l.Body, "\nreconcile --apply: ") {
			continue
		}
		held := false
		for _, line := range strings.Split(l.Body, "\n") {
			switch {
			case strings.HasPrefix(line, "reconcile --apply: held "):
				held = true
				continue
			case !strings.HasPrefix(line, "  "):
				held = false
			}
			if !held || strings.HasPrefix(line, "      would add: ") {
				continue
			}
			m := reportRe.FindStringSubmatch(line)
			if m == nil || m[2] != "" {
				prob = append(prob, "held-unreadable: a line of the job's held list has another shape: "+strconv.Quote(line[:min(len(line), 80)]))
				continue
			}
			e, ok := l.delivery(m, writers[by], own, merge)
			if e.Basis = fact.Inferred; !ok || slices.ContainsFunc(out, func(o fact.Event) bool { return o.Brief == e.Brief }) {
				prob = append(prob, "held-unreadable: "+m[1]+" is not one brief of this repository")
				continue
			}
			out = append(out, e)
		}
		return out, prob
	}
	return nil, nil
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

// Wrote reads the briefs the job did move to implemented, from every report one of its writers
// made, with the change it found each one delivered by.
func Wrote(landings []Landing, writers []fact.Actor, own func(string) (fact.ID, bool), merge func(string) (string, time.Time)) (out []fact.Event) {
	for _, l := range landings {
		by := slices.IndexFunc(writers, func(w fact.Actor) bool { return w.UID != 0 && w.UID == l.By.UID })
		if by < 0 || !JobSubject(l.Subject) {
			continue
		}
		_, rows, _ := strings.Cut("\n"+l.Body, "\nreconcile --apply: wrote ")
		_, rows, _ = strings.Cut(rows, "\n")
		for line := range strings.SplitSeq(rows, "\n") {
			m := reportRe.FindStringSubmatch(line)
			if m == nil || m[2] == "" {
				break
			}
			if e, ok := l.delivery(m, writers[by], own, merge); ok {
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
