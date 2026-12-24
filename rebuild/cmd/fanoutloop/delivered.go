package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/admission"
	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// carrier is a pull request that names a brief. unknown says why it is not known whether there is one.
type carrier struct {
	number  int
	merged  bool
	unknown string
}

// recentChanges lists the open and merged pull requests, as many as the forge shows at once.
func (q *queue) recentChanges(slug string) (*forge.ChangeList, error) {
	if owner, name, _ := strings.Cut(slug, "/"); owner == "" || name == "" {
		return nil, fmt.Errorf("represented-PR read: target repo %q is not owner/name", slug)
	}
	f, repo, err := connect(slug)
	if err != nil {
		return nil, err
	}
	list, err := f.ListChanges(repo, forge.ChangeStates{Open: true, Merged: true})
	if err == nil && list.Incomplete {
		note("NOTICE — %s has more open+merged changes than the represented-PR read's recent-window ceiling; candidates the window "+
			"did not represent are looked up by their `Brief:` trailer", slug)
	}
	return list, err
}

func searchChanges(slug, id string) ([]forge.IssueSearchResult, error) {
	f, repo, err := connect(slug)
	if err != nil {
		return nil, err
	}
	search := forge.ChangesByBrief(f)
	if search == nil {
		return nil, errors.New("this forge backend has no `Brief:` trailer search")
	}
	return search(repo, id)
}

// carriers are the pull requests that name each brief.
type carriers map[string][]carrier

func (c carriers) add(number int, state, body string) {
	state = strings.ToUpper(strings.TrimSpace(state))
	trailers, err := workref.ParseTrailers(body)
	if err != nil || state != "OPEN" && state != "MERGED" {
		return
	}
	for _, t := range trailers {
		if id := workref.CanonicalBriefID(t.Value); t.Kind == workref.TrailerBrief && id != "" {
			c[id] = append(c[id], carrier{number: number, merged: state == "MERGED"})
		}
	}
}

// underWay finds the pull request that carries each brief on the board. One that only wrote the brief, or that the brief
// declares to be a part of its work, does not count.
func (q *queue) underWay() (map[string]carrier, error) {
	list, err := q.recentChanges(q.repo)
	if err != nil {
		return nil, err
	}
	q.issues.Fill(q.repo, list, nil)
	all := carriers{}
	for _, c := range list.Changes {
		all.add(c.Number, c.State, c.Body)
	}
	partial := q.declaredPartials()
	for _, id := range kit.SortedKeys(partial) {
		q.dropPartials(all, id, partial[id])
	}
	wanted, err := q.candidates()
	if err != nil {
		return nil, err
	}
	out := q.delivering(all, wanted)
	if list.Incomplete {
		q.searchRest(out, wanted, partial)
	}
	return out, nil
}

// both reads the fresh rows and the rework rows.
func (q *queue) both() (fresh, rework []row, err error) {
	if fresh, err = q.rows(nextUp); err == nil {
		rework, err = q.rows(awaitingRework)
	}
	return fresh, rework, err
}

// declaredPartials are the pull requests that each brief says did a part of its work only.
func (q *queue) declaredPartials() map[string]map[int]bool {
	out := map[string]map[int]bool{}
	fresh, rework, err := q.both()
	if err != nil {
		return nil
	}
	for _, r := range append(fresh, rework...) {
		id := strings.ToLower(r.id())
		if out[id] != nil || r.brief.path == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(q.root, r.brief.path))
		if err != nil {
			continue
		}
		partial, err := admission.Partial(q.root, string(raw), id, q.repo)
		if err != nil {
			note("NOTICE — %s's delivery: list could not be read with certainty (%v); no merged PR is set aside as a partial delivery "+
				"for it (could-not-check, not a pass)", id, err)
		} else if len(partial) > 0 {
			out[id] = partial
		}
	}
	return out
}

func (q *queue) dropPartials(all carriers, id string, partial map[int]bool) {
	if len(partial) == 0 || all[id] == nil {
		return
	}
	all[id] = slices.DeleteFunc(all[id], func(c carrier) bool {
		drop := c.merged && partial[c.number]
		if drop {
			note("NOTICE — %s#%d names %s in its `Brief:` trailer, but the brief's delivery: list declares it a partial delivery, "+
				"so it is work in progress, not the brief's delivery (#6751)", q.repo, c.number, id)
		}
		return drop
	})
	if len(all[id]) == 0 {
		delete(all, id)
	}
}

// candidates are the briefs that may be offered: the rework, then the fresh ones, then those for the review desk.
func (q *queue) candidates() (ids []string, err error) {
	fresh, rework, err := q.both()
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(fresh, func(a, b row) int {
		if isReviewRequest(a) == isReviewRequest(b) {
			return 0
		} else if isReviewRequest(a) {
			return 1
		}
		return -1
	})
	for _, r := range append(rework, fresh...) {
		if id := strings.ToLower(r.id()); !withheld(r) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// delivering picks the first pull request of each brief. The candidates' are read, a round at a time, to pass over those that
// only wrote the brief.
func (q *queue) delivering(all carriers, wanted []string) map[string]carrier {
	out, left := map[string]carrier{}, carriers{}
	for id, prs := range all {
		if slices.Contains(wanted, id) {
			left[id] = prs
		} else {
			out[id] = prs[0]
		}
	}
	for len(left) > 0 {
		ids := kit.SortedKeys(left)
		var numbers []int
		for _, id := range ids {
			numbers = append(numbers, left[id][0].number)
		}
		read := q.readFiles(numbers)
		for _, id := range ids {
			first := left[id][0]
			if !q.onlyWrote(id, first.number, read[first.number]) {
				out[id] = first
				delete(left, id)
			} else if left[id] = left[id][1:]; len(left[id]) == 0 {
				delete(left, id)
			}
		}
	}
	return out
}

// readFiles reads what each pull request changes. A list that is not provably whole is an error.
func (q *queue) readFiles(numbers []int) map[int]forge.Pending {
	out := map[int]forge.Pending{}
	f, repo, err := connect(q.repo)
	if err != nil {
		for _, n := range numbers {
			out[n] = forge.Pending{Err: err}
		}
		return out
	}
	batch := forge.PendingChanges(f)
	if batch == nil {
		for _, n := range numbers {
			out[n] = readWhole(f, repo, n)
		}
		return out
	}
	read := batch(repo, numbers)
	for _, n := range numbers {
		p, ok := read[n]
		if !ok {
			p.Err = errors.New("complete changed-file observation absent")
		} else if p.Err == nil && (p.PR == nil || p.PR.Number != n || len(p.Files) != p.PR.ChangedFiles) {
			p.Err = errors.New("incomplete changed-file observation")
		}
		movedFrom := func(f forge.ChangedFile) bool {
			return (f.Status == "renamed" || f.Status == "copied") && f.PreviousFilename == ""
		}
		if p.Err == nil && slices.ContainsFunc(p.Files, movedFrom) {
			whole := readWhole(f, repo, n)
			if whole.Err == nil && (whole.PR.HeadSHA != p.PR.HeadSHA || whole.PR.ChangedFiles != p.PR.ChangedFiles) {
				whole.Err = errors.New("pending change moved during ancestry fallback")
			}
			p = whole
		}
		out[n] = p
	}
	return out
}

func readWhole(f forge.Forge, repo forge.Repo, number int) forge.Pending {
	pr, files, err := forge.CompleteFiles(f, repo, number)
	return forge.Pending{PR: pr, Files: files, Err: err}
}

// onlyWrote says whether a pull request wrote the brief and did none of its work. One that cannot be read counts as work.
func (q *queue) onlyWrote(id string, number int, p forge.Pending) bool {
	if p.Err != nil {
		note("NOTICE — could not read %s#%d's changed files to tell whether it DELIVERED %s or only AUTHORED it (%v); counting it as "+
			"the brief's representing PR, the answer before the authoring exemption (could-not-check, not a pass)", q.repo, number, id, p.Err)
		return false
	}
	if !change.AuthoringOnly(id, p.Files) {
		return false
	}
	note("NOTICE — %s#%d names %s in its `Brief:` trailer but only AUTHORED it (it adds the brief's file and touches only stream board "+
		"READMEs, brief files and changelog fragments), so it does not represent the brief", q.repo, number, id)
	return true
}

// searchRest searches for the candidates that the recent pull requests did not name.
func (q *queue) searchRest(out map[string]carrier, wanted []string, partial map[string]map[int]bool) {
	var limited error
	for _, id := range wanted {
		if _, ok := out[id]; ok || admission.PlaceholderNumber(id[strings.LastIndex(id, "/")+1:]) != 0 {
			continue
		}
		if limited != nil {
			out[id] = carrier{unknown: fmt.Sprintf("the PR list is a bounded window and the `Brief:` lookup was not run: "+
				"an earlier lookup this run was rate-limited (%v)", limited)}
			continue
		}
		hits, err := searchChanges(q.repo, id)
		if err != nil {
			out[id] = carrier{unknown: fmt.Sprintf("the PR list is a bounded window and the `Brief:` lookup failed (%v)", err)}
			if forge.RateLimited(err) {
				limited = err
			}
			continue
		}
		found := carriers{}
		for _, h := range slices.Backward(hits) { // the newest first
			found.add(h.Number, h.State, h.Body)
		}
		q.dropPartials(found, id, partial[id])
		for _, c := range found[id] {
			pr := readOne(q.repo, c.number)
			if !q.onlyWrote(id, c.number, pr) {
				out[id] = c
				break
			}
		}
	}
}

func readOne(slug string, number int) forge.Pending {
	f, repo, err := connect(slug)
	if err != nil {
		return forge.Pending{Err: err}
	}
	return readWhole(f, repo, number)
}
