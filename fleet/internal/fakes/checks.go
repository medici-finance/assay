package fakes

import (
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Checks is what a repository demands of a commit before it is merged, and how that stands. A test sets it as a whole, with SetChecks or
// by a POST to /_fake/checks?repo=OWNER/NAME.
type Checks struct {
	Needs    []Need      `json:"needs"`
	Rules    []string    `json:"rules"` // kinds of further rules, each a rule of its own
	Runs     []CheckRun  `json:"runs"`
	Statuses []Status    `json:"statuses"`
	Deny     []string    `json:"deny"`     // whatever ends in one of these is answered with 403
	Pipeline bool        `json:"pipeline"` // GitLab: pipelines must succeed
	Skipped  bool        `json:"skipped"`  // GitLab: and a skipped one has
	Heads    []*Pipeline `json:"heads"`    // GitLab: the last that fits a commit is the one of the merge request
}

// Need is one required check.
type Need struct {
	Context string `json:"context"`
	App     int    `json:"app"`     // 0 is any
	Classic bool   `json:"classic"` // by the protection of the branch, not by a ruleset
	Off     bool   `json:"off"`     // the protection names it and does not enforce it
}

// Status is a commit status. As with the runs, no SHA stands for every commit.
type Status struct {
	ID      int    `json:"id"`
	SHA     string `json:"sha"`
	Context string `json:"context"`
	State   string `json:"state"`
	URL     string `json:"target_url"`
	App     int    `json:"app"` // 0 is a person
}

// Pipeline is one of GitLab's.
type Pipeline struct {
	SHA    string `json:"sha"`
	Status string `json:"status"`
	URL    string `json:"web_url"`
}

// SetChecks replaces what a repository demands.
func (f *Forge) SetChecks(repo string, c Checks) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.st.Checks == nil {
		f.st.Checks = map[string]Checks{}
	}
	f.st.Checks[repo] = c
}

var (
	rulesPath    = regexp.MustCompile(`^/rules/branches/([^/]+)$`)
	branchPath   = regexp.MustCompile(`^/branches/([^/]+)$`)
	statusesPath = regexp.MustCompile(`^/commits/([^/]+)/statuses$`)
)

func (f *Forge) denied(repo, path string) bool {
	return slices.ContainsFunc(f.st.Checks[repo].Deny, func(d string) bool { return strings.HasSuffix(path, d) })
}

// checksAPI answers what a branch requires, and how it stands with a commit; mu is held.
func (f *Forge) checksAPI(w http.ResponseWriter, r *http.Request, repo, rest string) bool {
	c := f.st.Checks[repo]
	if r.Method != http.MethodGet {
		return false
	}
	if m := rulesPath.FindStringSubmatch(rest); m != nil {
		rules := []any{}
		add := func(kind string, with any) {
			rules = append(rules, map[string]any{"type": kind, "parameters": with, "ruleset_source_type": "Repository", "ruleset_source": repo, "ruleset_id": 1})
		}
		if m[1] == "main" {
			for _, k := range c.Rules {
				add(k, map[string]any{})
			}
			for _, n := range c.Needs {
				if !n.Classic {
					one := map[string]any{"context": n.Context}
					if n.App != 0 {
						one["integration_id"] = n.App
					}
					add("required_status_checks", map[string]any{"strict_required_status_checks_policy": false, "required_status_checks": []any{one}})
				}
			}
		}
		page(w, r, rules)
		return true
	}
	if m := branchPath.FindStringSubmatch(rest); m != nil {
		sha := f.branch(repo, m[1])
		if sha == "" {
			fail(w, 404, "Branch not found")
			return true
		}
		level, contexts, checks := "off", []string{}, []any{}
		if m[1] == "main" {
			for _, n := range c.Needs {
				if n.Classic {
					var app any
					if n.App != 0 {
						app = n.App
					}
					contexts, checks = append(contexts, n.Context), append(checks, map[string]any{"context": n.Context, "app_id": app})
					if !n.Off {
						level = "non_admins"
					}
				}
			}
		}
		reply(w, 200, map[string]any{"name": m[1], "commit": map[string]string{"sha": sha}, "protected": len(c.Needs)+len(c.Rules) > 0,
			"protection": map[string]any{"enabled": len(checks) > 0, "required_status_checks": map[string]any{"enforcement_level": level, "contexts": contexts, "checks": checks}}})
		return true
	}
	if m := statusesPath.FindStringSubmatch(rest); m != nil {
		list := []any{}
		for _, s := range slices.Backward(c.Statuses) { // newest first
			if s.SHA != "" && s.SHA != m[1] {
				continue
			}
			by := map[string]any{"login": "someone", "type": "User", "avatar_url": "https://avatars.invalid/u/7?v=4"}
			if s.App != 0 { // the picture is all that tells which App it was
				by = map[string]any{"login": "app[bot]", "type": "Bot", "avatar_url": "https://avatars.invalid/in/" + strconv.Itoa(s.App) + "?v=4"}
			}
			list = append(list, map[string]any{"id": s.ID, "context": s.Context, "state": s.State, "target_url": s.URL, "creator": by, "created_at": time.Now().UTC()})
		}
		page(w, r, list)
		return true
	}
	if m := runsPath.FindStringSubmatch(rest); m != nil {
		runs := []any{}
		for _, run := range slices.Concat(f.st.CheckRuns, c.Runs) {
			if run.Repo != "" && run.Repo != repo || run.HeadSHA != "" && run.HeadSHA != m[1] {
				continue
			}
			var end any
			if run.Conclusion != "" {
				end = run.Conclusion
			}
			runs = append(runs, map[string]any{"id": run.ID, "name": run.Name, "head_sha": m[1], "status": run.Status, "conclusion": end, "html_url": run.URL, "app": map[string]any{"id": run.App}})
		}
		size, n := 30, 1
		if v, err := strconv.Atoi(r.URL.Query().Get("per_page")); err == nil && v > 0 {
			size = min(v, 100)
		}
		if v, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && v > 0 {
			n = v
		}
		from := min((n-1)*size, len(runs))
		reply(w, 200, map[string]any{"total_count": len(runs), "check_runs": runs[from:min(from+size, len(runs))]})
		return true
	}
	return false
}

// pipelineOf is the head pipeline of a merge request, or nothing.
func (f *Forge) pipelineOf(p *PR) any {
	for _, l := range slices.Backward(f.st.Checks[p.Repo].Heads) {
		if l.SHA == "" || l.SHA == p.tip() {
			own := *l
			if own.SHA == "" {
				own.SHA = p.tip()
			}
			return own
		}
	}
	return nil
}
