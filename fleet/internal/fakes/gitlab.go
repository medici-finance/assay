package fakes

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The GitLab face of the same server. Its answers were taken down from GitLab 18.7 CE, where they are other than one would think:
// opening a merge request for a branch that is not there works, an author may approve their own, a second approval is a 401, approvals
// stay after a push, and a merge request hears of a push only some time later.

// AsGitLab makes the server speak GitLab's API in place of GitHub's, and protects main as GitLab does by default: only the account that
// lands (a Maintainer) may push to it, and nobody by force. behind is how long a merge request takes to hear of a push.
func (f *Forge) AsGitLab(behind time.Duration) error {
	hooks := filepath.Join(f.dir, "hooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(hooks, "pre-receive"), []byte(protectMain), 0o755); err != nil {
		return err
	}
	f.gitlab, f.behind = true, behind
	return nil
}

const protectMain = `#!/bin/sh
while read -r old new ref; do
	[ "$ref" = refs/heads/main ] || continue
	case $old in *[!0]*) ;; *) continue ;; esac
	if [ "$FAKE_LOGIN" != fleet ]; then echo "GitLab: You are not allowed to push code to protected branches on this project."; exit 1; fi
	case $new in *[!0]*) ;; *) echo "GitLab: The default branch of a project cannot be deleted."; exit 1 ;; esac
	git merge-base --is-ancestor "$old" "$new" || { echo "GitLab: You are not allowed to force push code to a protected branch on this project."; exit 1; }
done
`

// Version is one state of a merge request's branch, as GitLab counts them.
type Version struct {
	ID  int       `json:"id"`
	SHA string    `json:"head_commit_sha"`
	At  time.Time `json:"created_at"`
}

// moved notes a push for the merge request; mu is held.
func (f *Forge) moved(pr *PR, sha string, at time.Time) {
	f.st.NextID++
	pr.Versions = append(pr.Versions, Version{f.st.NextID, sha, at.Add(f.behind)})
}

// known are the versions that GitLab has worked off by now, newest first.
func (p *PR) known() []Version {
	l := slices.DeleteFunc(slices.Clone(p.Versions), func(v Version) bool { return v.At.After(time.Now()) })
	slices.Reverse(l)
	return l
}

// tip is the commit that the merge request shows.
func (p *PR) tip() string {
	if l := p.known(); len(l) > 0 {
		return l[0].SHA
	}
	if len(p.Versions) > 0 {
		return p.Versions[0].SHA
	}
	return p.Head.SHA
}

func labUser(login string) map[string]any {
	id := 2
	for _, c := range strings.TrimSuffix(login, "[bot]") {
		id = (id*31 + int(c)) % 100000
	}
	return map[string]any{"id": id, "username": login, "name": login, "state": "active", "bot": false}
}

func (f *Forge) labMR(p *PR) map[string]any {
	state, title := map[string]string{"open": "opened", "closed": "closed"}[p.State], p.Title
	if p.Merged {
		state = "merged"
	}
	var sha any = p.tip()
	if sha == "" {
		sha = nil
	}
	from := 1
	if p.Head.Repo.Name != "" && p.Head.Repo.Name != p.Repo {
		from = 2 // a fork
	}
	return map[string]any{"id": 1000 + p.Number, "iid": p.Number, "title": title, "description": p.Body, "state": state,
		"draft": strings.HasPrefix(title, "Draft: "), "sha": sha, "source_branch": p.Head.Ref, "target_branch": p.Base.Ref,
		"source_project_id": from, "target_project_id": 1, "project_id": 1, "author": labUser(p.User.Login), "web_url": p.URL,
		"created_at": p.CreatedAt, "updated_at": p.CreatedAt, "merged_at": p.MergedAt, "closed_at": p.ClosedAt, "references": map[string]string{"full": p.Repo + "!" + strconv.Itoa(p.Number)}}
}

func (f *Forge) labApprovals(p *PR, login string) map[string]any {
	by, mine := []any{}, false
	for _, r := range p.Reviews {
		if r.State == "APPROVED" {
			by = append(by, map[string]any{"user": labUser(r.User.Login), "approved_at": r.At})
			mine = mine || r.User.Login == login
		}
	}
	return map[string]any{"approved": len(by) > 0, "user_has_approved": mine, "user_can_approve": !mine, "approved_by": by}
}

// labRepo splits "/api/v4/projects/group%2Fname/rest".
func labRepo(r *http.Request) (repo, rest string) {
	p, ok := strings.CutPrefix(r.URL.EscapedPath(), "/api/v4/projects/")
	if !ok {
		return "", ""
	}
	id, rest, _ := strings.Cut(p, "/")
	repo, _ = url.PathUnescape(id)
	return repo, rest
}

func (f *Forge) labAPI(w http.ResponseWriter, r *http.Request) {
	repo, rest := labRepo(r)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.denied(repo, r.URL.EscapedPath()) {
		fail(w, 403, "403 Forbidden")
		return
	}
	login := f.login(r)
	part := strings.Split(rest, "/")
	get, post := r.Method == http.MethodGet, r.Method == http.MethodPost
	switch {
	case get && rest == "":
		reply(w, 200, map[string]any{"id": 1, "name": filepath.Base(repo), "path_with_namespace": repo, "default_branch": "main",
			"only_allow_merge_if_pipeline_succeeds": f.st.Checks[repo].Pipeline, "allow_merge_on_skipped_pipeline": f.st.Checks[repo].Skipped})
	case get && len(part) == 3 && part[0] == "repository" && part[1] == "branches":
		name, _ := url.PathUnescape(part[2])
		if sha := f.branch(repo, name); sha != "" {
			reply(w, 200, map[string]any{"name": name, "protected": name == "main", "commit": map[string]string{"id": sha}})
			return
		}
		fail(w, 404, "404 Branch Not Found")
	case rest == "merge_requests" && get:
		f.labList(w, r, repo)
	case rest == "merge_requests" && post:
		f.labOpen(w, r, repo, login)
	case part[0] == "merge_requests" && len(part) <= 3:
		n, _ := strconv.Atoi(part[1])
		i := slices.IndexFunc(f.st.PRs, func(p *PR) bool { return p.Repo == repo && p.Number == n })
		if i < 0 {
			fail(w, 404, "404 Not found")
			return
		}
		what := ""
		if len(part) == 3 {
			what = part[2]
		}
		f.labOne(w, r, f.st.PRs[i], r.Method+" "+what, login)
	default:
		fail(w, 404, "404 Not Found")
	}
}

func (f *Forge) labOne(w http.ResponseWriter, r *http.Request, p *PR, what, login string) {
	target := strconv.Itoa(p.Number)
	mine := func(rev Review) bool { return rev.State == "APPROVED" && rev.User.Login == login }
	switch what {
	case "GET ":
		m := f.labMR(p)
		m["head_pipeline"] = f.pipelineOf(p) // a list does not have it
		reply(w, 200, m)
	case "PUT ":
		var in struct {
			Event string `json:"state_event"`
			Title *string
			Body  *string `json:"description"`
		}
		if !read(w, r, &in) {
			return
		}
		if in.Event == "close" && p.State == "open" { // one that is closed or merged stays as it is, and that is no error
			now := time.Now().UTC()
			p.State, p.ClosedAt = "closed", &now
		}
		if in.Title != nil {
			p.Title = *in.Title
		}
		if in.Body != nil {
			p.Body = *in.Body
		}
		f.applied(w, 200, f.labMR(p), "edit_pr", p.Repo, target, p.State)
	case "GET versions":
		reply(w, 200, append([]Version{}, p.known()...))
	case "GET approvals":
		reply(w, 200, f.labApprovals(p, login))
	case "POST approve":
		var in struct{ SHA string }
		if r.ContentLength > 0 && !read(w, r, &in) {
			return
		}
		if in.SHA != "" && in.SHA != p.tip() {
			fail(w, 409, "SHA does not match HEAD of source branch: "+p.tip())
			return
		}
		if p.State != "open" && p.Merged || slices.ContainsFunc(p.Reviews, mine) {
			fail(w, 401, "401 Unauthorized")
			return
		}
		f.st.NextID++
		p.Reviews = append(p.Reviews, Review{ID: f.st.NextID, State: "APPROVED", CommitID: p.tip(), User: User{login}, At: time.Now().UTC()})
		f.applied(w, 201, f.labApprovals(p, login), "review", p.Repo, target, "APPROVED")
	case "POST unapprove":
		if !slices.ContainsFunc(p.Reviews, mine) || p.Merged {
			fail(w, 404, "404 Not Found")
			return
		}
		p.Reviews = slices.DeleteFunc(p.Reviews, mine)
		f.applied(w, 201, f.labApprovals(p, login), "unreview", p.Repo, target, "")
	case "GET notes":
		notes := []any{}
		for _, r := range p.Reviews {
			if r.State == "COMMENTED" {
				notes = append(notes, map[string]any{"id": r.ID, "body": r.Body, "author": labUser(r.User.Login), "created_at": r.At, "system": false})
			}
		}
		slices.Reverse(notes)
		page(w, r, notes)
	case "POST notes":
		var in struct{ Body string }
		if !read(w, r, &in) {
			return
		}
		if strings.TrimSpace(in.Body) == "" {
			fail(w, 400, "body is missing")
			return
		}
		f.st.NextID++
		n := Review{ID: f.st.NextID, State: "COMMENTED", Body: in.Body, CommitID: p.tip(), User: User{login}, At: time.Now().UTC()}
		p.Reviews = append(p.Reviews, n)
		f.applied(w, 201, map[string]any{"id": n.ID, "body": n.Body, "author": labUser(login), "created_at": n.At, "system": false}, "note", p.Repo, target, "")
	default:
		fail(w, 404, "404 Not Found")
	}
}

func (f *Forge) labList(w http.ResponseWriter, r *http.Request, repo string) {
	q, list := r.URL.Query(), []any{}
	for _, p := range slices.Backward(f.st.PRs) {
		m := f.labMR(p)
		if p.Repo != repo || q.Get("state") != "" && q.Get("state") != "all" && q.Get("state") != m["state"] ||
			q.Get("source_branch") != "" && q.Get("source_branch") != p.Head.Ref || q.Get("target_branch") != "" && q.Get("target_branch") != p.Base.Ref {
			continue
		}
		list = append(list, m)
	}
	page(w, r, list)
}

// page answers with one page of a list, and says in the headers which one it is.
func page(w http.ResponseWriter, r *http.Request, list []any) {
	size, n := 20, 1
	if v, err := strconv.Atoi(r.URL.Query().Get("per_page")); err == nil && v > 0 {
		size = min(v, 100)
	}
	if v, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && v > 0 {
		n = v
	}
	pages, next := max(1, (len(list)+size-1)/size), ""
	if n < pages {
		next = strconv.Itoa(n + 1)
		u := *r.URL
		q := u.Query()
		q.Set("page", next)
		u.RawQuery = q.Encode()
		w.Header().Set("Link", "<http://"+r.Host+u.RequestURI()+">; rel=\"next\"")
	}
	for k, v := range map[string]string{"X-Page": strconv.Itoa(n), "X-Per-Page": strconv.Itoa(size), "X-Next-Page": next, "X-Total": strconv.Itoa(len(list)), "X-Total-Pages": strconv.Itoa(pages)} {
		w.Header().Set(k, v)
	}
	from := min((n-1)*size, len(list))
	reply(w, 200, list[from:min(from+size, len(list))])
}

func (f *Forge) labOpen(w http.ResponseWriter, r *http.Request, repo, login string) {
	var in struct {
		Title, Description string
		Source             string `json:"source_branch"`
		Target             string `json:"target_branch"`
	}
	if !read(w, r, &in) {
		return
	}
	if in.Title == "" || in.Source == "" || in.Target == "" {
		fail(w, 400, "title, source_branch, target_branch are missing")
		return
	}
	last := 0
	for _, p := range f.st.PRs {
		if p.Repo != repo {
			continue
		}
		last = max(last, p.Number)
		if p.State == "open" && p.Head.Ref == in.Source && p.Base.Ref == in.Target {
			reply(w, 409, map[string]any{"message": []string{"Another open merge request already exists for this source branch: !" + strconv.Itoa(p.Number)}})
			return
		}
	}
	now, sha := time.Now().UTC(), f.branch(repo, in.Source)
	p := &PR{Repo: repo, Number: last + 1, State: "open", Draft: strings.HasPrefix(in.Title, "Draft: "), Title: in.Title, Body: in.Description,
		Head: gitRef{Ref: in.Source, SHA: sha}, Base: gitRef{Ref: in.Target, SHA: f.branch(repo, in.Target)},
		URL: "https://fake.invalid/" + repo + "/-/merge_requests/" + strconv.Itoa(last+1), CreatedAt: now, User: User{login}}
	if sha != "" {
		f.moved(p, sha, now)
	}
	f.st.PRs = append(f.st.PRs, p)
	f.applied(w, 201, f.labMR(p), "open_pr", repo, in.Source, strconv.Itoa(p.Number))
}
