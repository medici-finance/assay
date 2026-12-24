package main

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/admission"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/topology"
)

const address = "to:"

// addressed reads the to: labels: whether they name the worker, and whether they are malformed or disagree.
func addressed(labels []string) (worker, unknown bool) {
	named, role := false, ""
	for _, l := range labels {
		l = strings.ToLower(strings.TrimSpace(l))
		value, ok := strings.CutPrefix(l, address)
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if r, ok := cred.RoleForLoop(value); ok {
			value, l = r, address+r
		}
		named = named || l == address+"worker"
		unknown = unknown || value == "" || role != "" && role != value
		role = value
	}
	return !unknown && role == "worker" || unknown && named, unknown
}

// inbox are the open issues addressed to the worker desk that may be offered.
func (q *queue) inbox() (items []item) {
	if q.repo == "" {
		return nil
	}
	issues, err := q.addressedIssues()
	if err != nil {
		q.inboxHeld = fmt.Sprintf("could not read the addressed inbox (%v)", err)
		return nil
	}
	placeholders, unread := q.placeholders()
	for _, i := range issues {
		id := fmt.Sprintf("%s--issue-%d", kit.RepoShortLabel(q.repo), i.Number)
		why := i.hold
		if why == "" {
			if unread != nil {
				why = "placeholder could-not-check: " + unread.Error()
			} else if ph, ok := placeholders[strings.ToLower(q.repo)+"#"+strconv.Itoa(i.Number)]; ok {
				why = "issue-loop placeholder " + ph + " carries it; it dispatches through the board lane"
			} else {
				why = q.issueUnderWay(i.Number, id)
			}
		}
		if why != "" {
			q.inboxHolds = append(q.inboxHolds, fmt.Sprintf("%s#%d — %s", q.repo, i.Number, why))
			continue
		}
		items = append(items, item{id: id, kind: kindIssue, sha: q.sha, repo: q.repo, number: i.Number, title: i.Title})
	}
	return items
}

type inboxIssue struct {
	forge.IssueSummary
	hold string // why it is not offered, as far as the issue itself tells
}

func (q *queue) addressedIssues() (out []inboxIssue, err error) {
	if !kit.ValidRepoSlug(q.repo) {
		return nil, fmt.Errorf("the plan's repo %q is not owner/name", q.repo)
	}
	f, repo, err := connect(q.repo)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve a forge for %s: %w", q.repo, err)
	}
	issues, err := f.ListOpenIssues(repo)
	if err != nil {
		return nil, fmt.Errorf("cannot list open issues in %s: %w", q.repo, err)
	}
	for _, i := range issues {
		worker, unknown := addressed(i.Labels)
		if !worker {
			continue
		}
		hold := ""
		if i.Author.ID <= 0 || !kit.TrustedAuthorID(i.Author.Login, i.Author.ID) {
			if t, err := f.IssueTrustEvents(repo, i.Number); err != nil || t == nil {
				hold = fmt.Sprintf("trust could-not-check: cannot read trust events for %s#%d", q.repo, i.Number)
			} else if !t.Complete || !kit.Blessed(t.BodyEdited, t.Events) {
				hold = fmt.Sprintf("QUARANTINED: author %q is untrusted and the issue has no current blessing", i.Author.Login)
			}
		}
		if unknown {
			hold = "address could-not-check: its to: labels are malformed or conflicting"
		}
		if hold == "" {
			hold = parked(i.Labels)
		}
		same := func(o inboxIssue) bool { return o.Number == i.Number }
		if i.Number > 0 && !slices.ContainsFunc(out, same) {
			out = append(out, inboxIssue{i, hold})
		}
	}
	slices.SortStableFunc(out, func(a, b inboxIssue) int { return cmp.Compare(a.Number, b.Number) })
	return out, nil
}

// parkedLabels keep an issue from the workers, in the order they are looked for.
var parkedLabels = []struct {
	names []string
	why   string
}{
	{topology.DecisionLabels, "decision gate: carries %q; a decision-owed issue is never offered"},
	{[]string{"help wanted"}, "carries %q; it waits on a human, not a worker"},
	{topology.StateLabels, "carries system-state label %q; it is not work"},
}

func parked(labels []string) string {
	for _, p := range parkedLabels {
		for _, l := range labels {
			if in(l, p.names) {
				return fmt.Sprintf(p.why, strings.TrimSpace(l))
			}
		}
	}
	return ""
}

// issueUnderWay asks the forge whether the issue is taken already or was parked before.
func (q *queue) issueUnderWay(number int, id string) string {
	if _, _, why, err := q.issues.Check(admission.Issue{Repo: q.repo, Number: number}); err != nil {
		return "issue PR could-not-check: " + err.Error()
	} else if why != "" {
		return why
	}
	f, repo, err := connect(q.repo)
	if err != nil {
		return "label history could-not-check: " + err.Error()
	}
	history, err := f.IssueLabelHistory(repo, number)
	if err != nil {
		return "label history could-not-check: " + err.Error()
	}
	if why := onceParked(history); why != "" {
		return why
	}
	if f, repo, err = connect(q.repo); err != nil {
		return "dispatch claim could-not-check: " + err.Error()
	}
	for _, prefix := range []string{"refs/dispatch/" + id, "refs/heads/dispatch/" + id} {
		refs, err := f.MatchingRefs(repo, prefix)
		if err != nil {
			return "dispatch claim could-not-check: " + err.Error()
		}
		for _, ref := range refs {
			if ref = strings.TrimSpace(ref); ref == prefix || strings.HasPrefix(ref, prefix+"--") {
				return "live dispatch claim " + id + " is held"
			}
		}
	}
	return ""
}

func onceParked(h *forge.LabelHistory) string {
	if h == nil || !h.Complete {
		return "label history could-not-check: the forge's history is incomplete; an issue whose park " +
			"may have been removed is never offered on its current labels"
	}
	for _, e := range h.Events {
		if strings.TrimSpace(e.Name) == "" {
			return "label-removal hold: the label history holds an event for a label the forge no longer names"
		}
		if parked([]string{e.Name}) != "" {
			verb := "applied"
			if e.Removed {
				verb = "removed"
			}
			return fmt.Sprintf("label-removal hold: the label history holds an event for %q (%s); an issue once parked is never offered "+
				"on its current labels, the scanner's label-removal hold decides it", e.Name, verb)
		}
	}
	return ""
}

// placeholders are the briefs, in this checkout and the configured ones, that stand for an issue: by "repo#number".
func (q *queue) placeholders() (map[string]string, error) {
	out := map[string]string{}
	if strings.TrimSpace(q.root) != "" {
		if err := addPlaceholders(out, q.root, ""); err != nil {
			return nil, err
		}
	}
	roots, err := kit.Roots()
	if err != nil {
		return nil, fmt.Errorf("cannot read the configured roots to check their placeholders: %w", err)
	}
	for _, r := range roots {
		at, err := r.Resolve()
		if err != nil {
			return nil, err
		}
		if err := addPlaceholders(out, at, r.Repo+":"); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func addPlaceholders(out map[string]string, root, prefix string) error {
	files, err := filepath.Glob(filepath.Join(root, "docs", "streams", "*", "*issue-*.md"))
	if err != nil {
		return err
	}
	here := map[string]string{}
	for _, file := range files {
		id := filepath.Base(filepath.Dir(file)) + "/" + strings.TrimSuffix(filepath.Base(file), ".md")
		issue, err := admission.Carried(root, id)
		if err != nil {
			return err
		}
		if issue.Number > 0 {
			here[strings.ToLower(issue.Repo)+"#"+strconv.Itoa(issue.Number)] = prefix + id
		}
	}
	for key, id := range here {
		if out[key] == "" {
			out[key] = id
		}
	}
	return nil
}
