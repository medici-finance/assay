package forge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// need is one check that a branch of GitHub requires.
type need struct {
	context string
	app     int64 // who has to have run it; 0 is anybody
}

// cannotTell are rules of GitHub about how checks and deployments turned out whose state the fleet does not read. A push by an App that may pass the rules
// by would not meet them, so with one of these nothing lands. The other kinds are about how main is written to, not about the work.
var cannotTell = []string{"workflows", "code_scanning", "code_quality", "code_coverage", "required_deployments"}

// Required follows GitHub's own rule: success, neutral and skipped are passed, and a name that is both a check run and a commit status has
// to pass as both.
func (g *gitHub) Required(ctx context.Context, repo, branch, sha string, _ int) (Checks, error) {
	c := Checks{By: "GitHub"}
	if err := g.one(repo); err != nil {
		return c, err
	}
	needs, others, err := g.needs(ctx, branch)
	if err != nil {
		return c, fmt.Errorf("what %s requires: %w", branch, err)
	}
	for _, r := range others {
		c.Waits = append(c.Waits, "the rule "+r+" (the fleet cannot tell whether it is met)")
	}
	if len(needs) == 0 {
		return c, nil
	}
	all, err := g.results(ctx, sha)
	if err == nil {
		all, err = g.standing(ctx, sha, needs, all)
	}
	if err != nil {
		return c, fmt.Errorf("the checks of %s: %w", sha, err)
	}
	for _, n := range needs {
		name, seen, other := short(n.context), false, false
		waits, failed := "", ""
		for _, r := range all {
			if r.name != n.context {
				continue
			}
			if n.app != 0 && r.app != n.app {
				other = true
				continue
			}
			if n.app == 0 && r.old {
				continue
			}
			seen = true
			switch {
			case r.passed():
			case r.word == "failure" || r.word == "timed_out":
				failed = cmp.Or(failed, name+": "+r.word+link(r.link))
			case r.word == "": // it runs, or will
				waits = cmp.Or(waits, name)
			default:
				waits = cmp.Or(waits, name+" ("+short(r.word)+")")
			}
		}
		switch {
		case !seen && other:
			waits = name + " (only from another App than GitHub asks for)"
		case !seen:
			waits = name + " (not started)"
		}
		if failed != "" {
			c.Failed = append(c.Failed, failed)
		} else if waits != "" {
			c.Waits = append(c.Waits, waits)
		}
	}
	return c, nil
}

// needs asks both places in which GitHub keeps required checks: the rulesets, also those of the organization, and the protection of the
// branch. The latter is read where everybody who sees the code may read it, since its own address wants to be asked by an administrator.
func (g *gitHub) needs(ctx context.Context, branch string) (needs []need, others []string, err error) {
	add := func(name string, app *int64) error {
		if name == "" {
			return errors.New("the forge requires a check without a name")
		}
		n := need{context: name}
		if app != nil && *app > 0 {
			n.app = *app
		}
		if !slices.Contains(needs, n) {
			needs = append(needs, n)
		}
		return nil
	}
	type rule struct {
		Type       string `json:"type"`
		Parameters *struct {
			Checks []struct {
				Context string `json:"context"`
				App     *int64 `json:"integration_id"`
			} `json:"required_status_checks"`
		} `json:"parameters"`
	}
	rules, err := pages[rule](ctx, g, "/repos/"+g.repo+"/rules/branches/"+url.PathEscape(branch))
	var no *apiError
	if errors.As(err, &no) && no.status == http.StatusForbidden && strings.Contains(no.text, "Upgrade to GitHub") && strings.Contains(no.text, "to enable this feature") {
		err = nil // a private repository without a paid plan cannot have rules
	}
	if err != nil {
		return nil, nil, err
	}
	for _, r := range rules {
		switch {
		case r.Type == "":
			return nil, nil, errors.New("the forge named a rule without its kind")
		case slices.Contains(cannotTell, r.Type):
			if !slices.Contains(others, r.Type) {
				others = append(others, r.Type)
			}
		case r.Type == "required_status_checks" && r.Parameters == nil:
			return nil, nil, errors.New("the forge did not say which checks a rule requires")
		case r.Type == "required_status_checks":
			for _, k := range r.Parameters.Checks {
				if err := add(k.Context, k.App); err != nil {
					return nil, nil, err
				}
			}
		}
	}
	var b struct {
		Protected  *bool `json:"protected"`
		Protection *struct {
			Checks struct {
				Level    string   `json:"enforcement_level"`
				Contexts []string `json:"contexts"`
				Checks   []struct {
					Context string `json:"context"`
					App     *int64 `json:"app_id"`
				} `json:"checks"`
			} `json:"required_status_checks"`
		} `json:"protection"`
	}
	if err := g.ask(ctx, "/repos/"+g.repo+"/branches/"+url.PathEscape(branch), &b); err != nil {
		return nil, nil, err
	}
	if b.Protected == nil || *b.Protected && b.Protection == nil {
		return nil, nil, errors.New("the forge did not say how the branch is protected")
	}
	if b.Protection == nil || b.Protection.Checks.Level == "off" {
		return needs, others, nil
	}
	named := map[string]bool{}
	for _, k := range b.Protection.Checks.Checks {
		named[k.Context] = true
		if err := add(k.Context, k.App); err != nil {
			return nil, nil, err
		}
	}
	for _, name := range b.Protection.Checks.Contexts {
		if !named[name] { // the older of the two lists, which does not know of Apps
			if err := add(name, nil); err != nil {
				return nil, nil, err
			}
		}
	}
	return needs, others, nil
}

// result is how one check stands. word is "" while there is no end to it.
type result struct {
	name, word, link string
	app              int64
	id, suite        int64 // of a check run. Each run of a workflow has a suite of its own, and running it once more by hand keeps the suite
	old              bool  // a commit status that somebody else has set anew since: there is one for each name, whoever sets it
}

func (r result) passed() bool {
	return r.word == "success" || r.word == "neutral" || r.word == "skipped"
}

// standing leaves out the older check runs of one name and App that do not count any more. An event such as an edit of the pull request starts
// a workflow again in a new suite, and then the newest run counts. Another workflow may have a job of the same name, and that has to pass too.
// Only GitHub's list of workflow runs tells the two apart, so it is read when the newest has passed and an older one has not.
func (g *gitHub) standing(ctx context.Context, sha string, needs []need, all []result) (out []result, err error) {
	type key struct {
		name string
		app  int64
	}
	newest := map[key]result{}
	for _, r := range all {
		if k := (key{r.name, r.app}); r.suite != 0 && r.id > newest[k].id {
			newest[k] = r
		}
	}
	var flows map[int64]int64 // the workflow of a suite
	var closed *apiError
	for _, r := range all {
		last := newest[key{r.name, r.app}]
		if r.suite == 0 || r.id == last.id {
			out = append(out, r)
			continue
		}
		if r.passed() || !last.passed() || !slices.ContainsFunc(needs, func(n need) bool { return n.context == r.name && (n.app == 0 || n.app == r.app) }) {
			continue // it makes no difference
		}
		if flows == nil && closed == nil {
			if flows, err = g.workflows(ctx, sha); err != nil && !errors.As(err, &closed) {
				return nil, err
			}
		}
		if closed != nil {
			r.word = "an older run has not passed; to see whether it still counts the App needs Actions: Read-only"
		} else if w := flows[r.suite]; w != 0 && slices.ContainsFunc(all, func(o result) bool { return o.name == r.name && o.app == r.app && o.id > r.id && flows[o.suite] == w }) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// workflows says which workflow each suite of GitHub Actions for a commit belongs to. The suites of other Apps are not in it.
func (g *gitHub) workflows(ctx context.Context, sha string) (map[int64]int64, error) {
	of := map[int64]int64{}
	for page := 1; page <= maxPages; page++ {
		var got struct {
			Runs []struct {
				Suite    int64 `json:"check_suite_id"`
				Workflow int64 `json:"workflow_id"`
			} `json:"workflow_runs"`
		}
		if err := g.ask(ctx, fmt.Sprintf("/repos/%s/actions/runs?head_sha=%s&per_page=100&page=%d", g.repo, url.QueryEscape(sha), page), &got); err != nil {
			return nil, err
		}
		if got.Runs == nil {
			return nil, errors.New("the forge answered without a list of workflow runs")
		}
		for _, r := range got.Runs {
			of[r.Suite] = r.Workflow
		}
		if len(got.Runs) < 100 {
			return of, nil
		}
	}
	return nil, errors.New("a list of the forge has no end")
}

// avatarApp: a commit status does not say which App set it. The picture of an App's account does, and only GitHub writes that.
var avatarApp = regexp.MustCompile(`/in/([0-9]+)(\?|$)`)

// results are the newest check runs, one for each name, App and suite, and the newest commit statuses, one for each name and App. The higher number is the newer:
// one that waits to start has no time yet.
func (g *gitHub) results(ctx context.Context, sha string) ([]result, error) {
	at := "/repos/" + g.repo + "/commits/" + url.PathEscape(sha)
	type key struct {
		name       string
		app, suite int64
	}
	var all []result
	newest := func() func(id, app int64, r result) {
		ids, place := map[key]int64{}, map[key]int{}
		return func(id, app int64, r result) {
			k := key{r.name, app, r.suite}
			i, ok := place[k]
			if !ok {
				i = len(all)
				place[k], all = i, append(all, r)
			}
			if r.app = app; !ok || id > ids[k] {
				ids[k], all[i] = id, r
			}
		}
	}

	runs := map[int64]bool{}
	take := newest()
	for page, total := 1, 1; len(runs) < total; page++ {
		var got struct {
			Total *int `json:"total_count"`
			Runs  []struct {
				ID         int64   `json:"id"`
				Name       string  `json:"name"`
				SHA        string  `json:"head_sha"`
				Status     string  `json:"status"`
				Conclusion *string `json:"conclusion"`
				Link       string  `json:"html_url"`
				App        *struct {
					ID int64 `json:"id"`
				} `json:"app"`
				Suite struct {
					ID int64 `json:"id"`
				} `json:"check_suite"`
			} `json:"check_runs"`
		}
		if err := g.ask(ctx, fmt.Sprintf("%s/check-runs?per_page=100&page=%d", at, page), &got); err != nil {
			return nil, err
		}
		if got.Total == nil {
			return nil, errors.New("the forge did not say how many check runs there are")
		}
		if total = *got.Total; len(got.Runs) == 0 && len(runs) < total || page > maxPages {
			return nil, fmt.Errorf("the forge showed %d of %d check runs", len(runs), total)
		}
		for _, r := range got.Runs {
			runs[r.ID] = true
			if r.SHA != sha {
				continue
			}
			one := result{name: r.Name, link: r.Link, id: r.ID, suite: r.Suite.ID}
			if r.Status == "completed" {
				if one.word = "no result"; r.Conclusion != nil && *r.Conclusion != "" {
					one.word = *r.Conclusion
				}
			}
			var app int64
			if r.App != nil {
				app = r.App.ID
			}
			take(r.ID, app, one)
		}
	}

	type status struct {
		ID      int64  `json:"id"`
		Context string `json:"context"`
		State   string `json:"state"`
		Link    string `json:"target_url"`
		By      *struct {
			Type    string `json:"type"`
			Picture string `json:"avatar_url"`
		} `json:"creator"`
	}
	list, err := pages[status](ctx, g, at+"/statuses")
	if err != nil {
		return nil, err
	}
	take = newest()
	last := map[string]int64{}
	for _, s := range list {
		last[s.Context] = max(last[s.Context], s.ID)
	}
	for _, s := range list {
		one := result{name: s.Context, word: cmp.Or(s.State, "no result"), link: s.Link, old: s.ID < last[s.Context]}
		if s.State == "pending" {
			one.word = ""
		}
		var app int64
		if s.By != nil && s.By.Type == "Bot" {
			if m := avatarApp.FindStringSubmatch(s.By.Picture); m != nil {
				app, _ = strconv.ParseInt(m[1], 10, 64) // digits; one that is too long is no App's
			}
		}
		take(s.ID, app, one)
	}
	return all, nil
}

const maxPages = 50

// pages reads a list to its end.
func pages[T any](ctx context.Context, g *gitHub, path string) (all []T, err error) {
	for page := 1; page <= maxPages; page++ {
		var got []T
		if err := g.ask(ctx, fmt.Sprintf("%s?per_page=100&page=%d", path, page), &got); err != nil {
			return nil, err
		}
		if got == nil {
			return nil, errors.New("the forge answered without a list")
		}
		if all = append(all, got...); len(got) < 100 {
			return all, nil
		}
	}
	return nil, errors.New("a list of the forge has no end")
}

// short makes one line of a word that others chose.
func short(s string) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if r := []rune(s); len(r) > 100 {
		s = string(r[:100]) + "…"
	}
	return s
}

func link(to string) string {
	if u, err := url.Parse(to); err != nil || u.Scheme != "https" && u.Scheme != "http" || len(to) > 500 {
		return ""
	}
	return ", " + to
}

// Required of GitLab: a project may demand that the pipeline of a merge request succeeds. That is its only rule about results that every
// edition has.
func (g *gitLab) Required(ctx context.Context, repo, _, sha string, n int) (Checks, error) {
	c := Checks{By: "GitLab"}
	if err := g.one(repo); err != nil {
		return c, err
	}
	at := "/api/v4/projects/" + url.PathEscape(g.repo)
	var project struct {
		Must    *bool `json:"only_allow_merge_if_pipeline_succeeds"`
		Skipped *bool `json:"allow_merge_on_skipped_pipeline"`
	}
	if err := g.ask(ctx, at, &project); err != nil {
		return c, fmt.Errorf("whether a pipeline must succeed: %w", err)
	}
	if project.Must == nil {
		return c, errors.New("the forge did not say whether a pipeline must succeed")
	}
	if !*project.Must {
		return c, nil
	}
	if n == 0 {
		return c, errors.New("the job has no merge request, whose pipeline must succeed")
	}
	var mr struct {
		Pipeline *struct {
			SHA    string `json:"sha"`
			Status string `json:"status"`
			Link   string `json:"web_url"`
		} `json:"head_pipeline"`
	}
	if err := g.ask(ctx, fmt.Sprintf("%s/merge_requests/%d", at, n), &mr); err != nil {
		return c, fmt.Errorf("the pipeline of merge request %d: %w", n, err)
	}
	const name = "the pipeline"
	switch p := mr.Pipeline; {
	case p == nil:
		c.Waits = []string{name + " (not started)"}
	case p.SHA != sha:
		c.Waits = []string{name + " (the last one ran for another commit)"}
	case p.Status == "success", p.Status == "skipped" && project.Skipped != nil && *project.Skipped:
	case p.Status == "failed":
		c.Failed = []string{name + ": failed" + link(p.Link)}
	default:
		c.Waits = []string{name + " (" + short(cmp.Or(p.Status, "no result")) + ")"}
	}
	return c, nil
}
