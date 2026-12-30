package main

import (
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitlabtest"
)

// gitlabbatch_test.go — a round on a GitLab project, through the real GitLab adapter: what the batch
// asks of the forge must be something that GitLab answers.

const glVerifier = 41987969 // the verifier of gitlabVerifierRoster

// glRepo is gitlabtest's project with branches and files, and with the writes of a landing.
type glRepo struct {
	*gitlabtest.Server
	trees    map[string]map[string]string // branch or commit -> path -> content
	messages map[string]string            // commit -> message
	commits  []map[string]any             // the bodies of the commit requests
	holds    int
	lost     []string
}

func newGLRepo(t *testing.T) *glRepo {
	t.Helper()
	s := &glRepo{Server: gitlabtest.New(t, "example-org/tracker"), trees: map[string]map[string]string{"main": {}}, messages: map[string]string{}}
	s.Users = []gitlabtest.User{{ID: glVerifier, Username: "example-verifier-bot", Email: "verifier@example.test", Bot: true}}
	s.Tokens["fixture-token"] = glVerifier
	return s
}

func (s *glRepo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	esc := r.URL.EscapedPath()
	rest := esc[strings.Index(esc, "/tracker")+len("/tracker"):]
	if i := strings.Index(esc, "%2Ftracker"); i >= 0 {
		rest = esc[i+len("%2Ftracker"):]
	}
	part := func(prefix string) (string, bool) {
		v, ok := strings.CutPrefix(rest, prefix)
		v, _ = url.PathUnescape(v)
		return v, ok
	}
	send := func(status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	absent := func() { send(http.StatusNotFound, map[string]any{"message": "404 Not Found"}) }
	ref := r.URL.Query().Get("ref")
	if r.Method == http.MethodPost {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		switch {
		case rest == "/repository/commits":
			s.commit(in, send)
		case rest == "/merge_requests":
			iid, branch := 31+len(s.Changes), in["source_branch"].(string)
			title := in["title"].(string)
			c := &gitlabtest.Change{Issue: gitlabtest.Issue{IID: iid, Author: glVerifier, Title: title, Body: in["description"].(string), State: "opened", Created: nowFn(), Updated: nowFn()},
				Source: branch, Target: in["target_branch"].(string), SHA: s.trees[branch]["head"], Draft: strings.HasPrefix(title, "Draft: ")}
			for _, p := range slices.Sorted(maps.Keys(s.trees[branch])) {
				if _, old := s.trees["main"][p]; !old && p != "head" {
					c.Files = append(c.Files, gitlabtest.File{Old: p, New: p, Added: true, Diff: "@@ -0,0 +1 @@\n+x\n"})
				}
			}
			s.Changes[iid] = c
			send(http.StatusCreated, map[string]any{"iid": iid, "title": title, "draft": c.Draft, "web_url": s.URL + "/mr"})
		case strings.HasSuffix(rest, "/discussions"):
			s.holds++
			send(http.StatusCreated, map[string]any{"id": "d1", "notes": []any{map[string]any{"id": 1, "resolvable": true}}})
		default:
			s.lost = append(s.lost, "POST "+rest)
			absent()
		}
		return
	}
	if p, ok := part("/repository/files/"); ok {
		text, ok := s.trees[ref][p]
		if !ok {
			absent()
			return
		}
		send(http.StatusOK, map[string]any{"file_name": path.Base(p), "file_path": p, "size": len(text), "encoding": "base64", "ref": ref,
			"content": base64.StdEncoding.EncodeToString([]byte(text)), "blob_id": glBlobID(text), "last_commit_id": strings.Repeat("9", 40), "execute_filemode": false})
	} else if _, ok := part("/repository/tree"); ok {
		var out []any
		for p, text := range s.trees[ref] {
			if path.Dir(p) == r.URL.Query().Get("path") {
				out = append(out, map[string]any{"id": glBlobID(text), "name": path.Base(p), "type": "blob", "path": p, "mode": "100644"})
			}
		}
		send(http.StatusOK, out)
	} else if b, ok := part("/repository/branches/"); ok {
		if s.trees[b] == nil {
			absent()
			return
		}
		send(http.StatusOK, map[string]any{"name": b})
	} else if sha, ok := part("/repository/commits/"); ok && s.messages[sha] != "" {
		send(http.StatusOK, map[string]any{"id": sha, "message": s.messages[sha], "author_name": "a name", "author_email": "verifier@example.test", "committer_email": "verifier@example.test"})
	} else {
		s.Config.Handler.ServeHTTP(w, r)
	}
}

// commit takes all the actions of a commit, or none.
func (s *glRepo) commit(in map[string]any, send func(int, any)) {
	refuse := func(why string) { send(http.StatusBadRequest, map[string]any{"message": why}) }
	branch, _ := in["branch"].(string)
	start, _ := in["start_branch"].(string)
	if s.trees[branch] != nil && start != "" {
		refuse("A branch called '" + branch + "' already exists.")
		return
	} else if s.trees[branch] == nil && s.trees[start] == nil {
		refuse("You can only create or edit files when you are on a branch")
		return
	}
	tree := maps.Clone(s.trees[firstOf(start, branch)])
	for _, a := range in["actions"].([]any) {
		a := a.(map[string]any)
		text, err := base64.StdEncoding.DecodeString(a["content"].(string))
		p := a["file_path"].(string)
		if _, there := tree[p]; there || err != nil || a["action"] != "create" {
			refuse("A file with this name already exists")
			return
		}
		tree[p] = string(text)
	}
	s.commits = append(s.commits, in)
	sha := strings.Repeat(string(rune('b'+len(s.commits))), 40)
	tree["head"] = sha
	s.trees[branch], s.trees[sha], s.messages[sha] = tree, tree, in["commit_message"].(string)
	send(http.StatusCreated, map[string]any{"id": sha})
}

func TestBatchOnGitLab(t *testing.T) {
	r := newRound(t, "14", "15")
	home := t.TempDir()
	t.Setenv("HOME", home)
	plantGitLabVerifierRoster(t, home)
	homes := r.entries
	r.entries, r.targets = nil, nil
	r.add(homes[0].Root, "14", nil)
	r.add(homes[1].Root, "15", nil)
	s := newGLRepo(t)
	front := httptest.NewServer(s)
	t.Cleanup(front.Close)
	gl := &deskkit.GitLabForge{Token: "fixture-token", BaseURL: front.URL}
	forgeForFn = func(owner, name string) (deskkit.Forge, deskkit.ForgeRepo, error) {
		return deskkit.OutboundChecked(gl, "verifier"), deskkit.ForgeRepo{Owner: owner, Name: name}, nil
	}
	forgeKindFn = func(string, string) (deskkit.ForgeKind, error) { return deskkit.ForgeGitLab, nil }
	onGitLab()

	r.land(deskkit.ExitOK)
	r.says("landed "+r.targets[0], "landed "+r.targets[1], "author=example-verifier-bot")
	c := s.Changes[31]
	if len(s.commits) != 1 || len(s.Changes) != 1 || c == nil || !c.Draft || c.Source != batchNow || c.Target != "main" || s.holds != 1 || len(c.Files) != 2 {
		t.Fatalf("%d commits, %d holds, changes %+v; want one commit, and one held draft with both records", len(s.commits), s.holds, s.Changes)
	}
	for i, e := range r.entries {
		if raw := s.trees[batchNow][r.targets[i]]; raw == "" || s.trees["main"][r.targets[i]] != "" {
			t.Errorf("the record of %s is not on the branch alone", e.RunRecord)
		}
	}
	// What the verify desk reads while the change is open.
	head, err := gl.GetCommit(deskkit.ForgeRepo{Owner: "example-org", Name: "tracker"}, c.SHA)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(deskkit.VerifierEvidenceBindings([]byte("## Evidence\n" + head.Message))); n != 2 {
		t.Errorf("the head commit binds %d runs, want 2:\n%s", n, head.Message)
	}

	r.land(deskkit.ExitRefused) // the same window
	r.says("#31 already")
	now := nowFn()
	nowFn = func() time.Time { return now.Add(15 * time.Minute) }
	r.land(deskkit.ExitOK)
	r.says("already landed "+r.targets[0], "already landed "+r.targets[1], "open change #31 carries it")
	c.State, c.Merged, s.trees["main"] = "merged", now, s.trees[batchNow]
	r.land(deskkit.ExitOK)
	r.says("already landed "+r.targets[0], "it is on main")
	r.run(deskkit.ExitRefused, "--drop", "example-stream/15", "--branch", batchNow)
	r.says("which GitLab does not offer")
	if len(s.commits) != 1 || len(s.Changes) != 1 || len(s.lost)+len(s.Unknown) != 0 {
		t.Errorf("%d commits and %d changes after the later rounds, want one of each; not served: %v %v", len(s.commits), len(s.Changes), s.lost, s.Unknown)
	}
}
