package main

// rotatedtoken_test.go — a run that waits for the audit lock while its login changes under it.
//
// GitLab: `desktoken <role> --forge gitlab` ends the role's old token each time it makes a new one
// and puts the new one in the token file. GitHub: a new login leaves the old token valid.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// glServer is a GitLab instance that takes one token at a time. The run reaches it through the
// real GitLab backend, with the token read from the role's file.
type glServer struct {
	t         *testing.T
	tokenFile string
	approved  bool // the reviewer has approved the change at its head

	mu      sync.Mutex
	token   string
	flipped bool
	writes  []string
	denied  []string // requests with a token that is not the current one
	unknown []string
}

func newGLServer(t *testing.T) (*glServer, *bytes.Buffer) {
	t.Helper()
	errBuf := setupGitLabReview(t, newGLReviewFake())
	forgeForReviewer = func(r deskkit.ForgeRepo) (deskkit.Forge, error) { return deskkit.ForgeFor(r, "reviewer") }
	s := &glServer{t: t, tokenFile: filepath.Join(os.Getenv("HOME"), ".config", "assay", "gitlab-reviewer.token")}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	t.Setenv("GITLAB_API_BASE", srv.URL)
	// The reviewer is an account of this instance, so its approvals carry that account's name.
	roster := filepath.Join(filepath.Dir(s.tokenFile), "roster.env")
	text, err := os.ReadFile(roster)
	if err != nil {
		t.Fatal(err)
	}
	text = bytes.Replace(text, []byte("reviewer=assay-"), []byte("reviewer=gitlab:assay-"), 1)
	if err := os.WriteFile(roster, text, 0o600); err != nil {
		t.Fatal(err)
	}
	deskkit.ReloadConfig()
	s.rotate("first")
	return s, errBuf
}

// rotate ends the token in use and writes the new one to the role's file.
func (s *glServer) rotate(token string) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = token
	if err := os.WriteFile(s.tokenFile, []byte(token+"\n"), 0o600); err != nil {
		s.t.Fatal(err)
	}
}

func (s *glServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := r.URL.EscapedPath()
	if r.Header.Get("PRIVATE-TOKEN") != s.token {
		s.denied = append(s.denied, r.Method+" "+path)
		http.Error(w, `{"message":"401 Unauthorized"}`, http.StatusUnauthorized)
		return
	}
	type obj = map[string]any
	const project, change = "/projects/gl-group%2Fgl-repo", "/projects/gl-group%2Fgl-repo/merge_requests/1"
	const at = "2026-08-30T10:00:00Z"
	mr := obj{"iid": 1, "id": 1, "sha": testHead, "state": "opened", "draft": !s.flipped, "title": "Draft: a change",
		"changes_count": "1", "detailed_merge_status": "mergeable", "author": obj{"id": 2002, "username": "shared-agent"}}
	approvedBy := []obj{}
	if s.approved {
		approvedBy = append(approvedBy, obj{"user": obj{"id": 300000004, "username": "assay-reviewer-app"}, "approved_at": "2026-08-30T11:00:00Z"})
	}
	var answer any
	switch _, rest, _ := strings.Cut(path, "/api/v4"); {
	case r.Method != http.MethodGet:
		s.writes = append(s.writes, r.Method+" "+strings.TrimPrefix(rest, project))
		answer = obj{"id": 9, "username": "assay-reviewer-app"}
		if rest == change {
			s.flipped, mr["draft"] = true, false
			answer = mr
		}
		if rest == change+"/discussions/hold" {
			answer = obj{"id": "hold"}
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
		}
	case rest == change:
		answer = mr
	case rest == project:
		answer = obj{"id": 5, "visibility": "private"}
	case rest == "/us"+"ers/2002":
		answer = obj{"id": 2002, "username": "shared-agent"}
	case rest == "/user":
		answer = obj{"id": 300000004, "username": "assay-reviewer-app"}
	case rest == project+"/approvals":
		answer = obj{"reset_approvals_on_push": true}
	case rest == change+"/approvals":
		answer = obj{"approved_by": approvedBy}
	case rest == change+"/versions":
		answer = []obj{{"id": 3, "head_commit_sha": testHead, "created_at": at}}
	case rest == change+"/diffs":
		answer = []obj{{"new_path": "docs/a.md", "old_path": "docs/a.md", "diff": "+x"}}
	case rest == change+"/discussions":
		answer = []obj{{"id": "hold", "notes": []obj{{"id": 2, "resolvable": true,
			"body": "assay-merge-hold: review pending — released by the reviewer's approve verdict at the current head"}}}}
	case rest == change+"/notes", rest == change+"/resource_label_events":
		answer = []obj{}
	case rest == project+"/repository/commits/"+testHead:
		answer = obj{"id": testHead, "committed_date": at, "status": "success",
			"last_pipeline": obj{"id": 7, "sha": testHead, "status": "success"}}
	case rest == project+"/repository/commits/"+testHead+"/statuses":
		answer = []obj{{"name": "test", "status": "success", "sha": testHead}}
	case rest == project+"/pipelines/7/jobs":
		answer = []obj{{"id": 8, "name": "test", "status": "success"}}
	default:
		s.unknown = append(s.unknown, r.Method+" "+rest)
		http.Error(w, `{"message":"404 Not Found"}`, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(answer)
}

// A GitLab token replaced while the run waits is dead. The run reads the new one and lands with
// it. It used to read with the new token and write with the old one: a 401, no verdict, and a row
// that spent write budget.
func TestQueuedGitLabRunWritesWithTheNewToken(t *testing.T) {
	const notes, change = "POST /merge_requests/1/notes", "PUT /merge_requests/1"
	for _, tc := range []struct {
		name     string
		approved bool
		args     func(t *testing.T) []string
		write    string
	}{
		{"security pass", false, func(t *testing.T) []string {
			return secReviewArgs(glReviewRepo, "1", "pass", testHead, writeBody(t, "s.md", okSecurityBody))
		}, notes},
		{"review", false, func(t *testing.T) []string {
			return reviewArgs(glReviewRepo, "1", "approve", testHead, writeBody(t, "r.md", okReviewBody))
		}, notes},
		{"ready", true, func(t *testing.T) []string { return readyArgs(glReviewRepo) }, change},
		{"comment", false, func(t *testing.T) []string {
			return []string{"comment", glReviewRepo, "1", "--body-file", writeBody(t, "c.md", "a note\n")}
		}, notes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, errBuf := newGLServer(t)
			s.approved = tc.approved
			code := runQueued(t, tc.args(t), func() { s.rotate("second") })
			if code != deskkit.ExitOK {
				t.Errorf("exit = %d, want 0: %s", code, errBuf)
			}
			if len(s.denied) != 0 {
				t.Errorf("sent with the dead token: %v", s.denied)
			}
			if indexOf(s.writes, tc.write) < 0 {
				t.Errorf("writes = %v, want %s among them", s.writes, tc.write)
			}
			if rows := auditEntries(t); len(rows) != 1 || rows[0].Result != deskkit.ResultOK {
				t.Errorf("audit rows = %+v, want one %q", rows, deskkit.ResultOK)
			}
			if t.Failed() {
				t.Logf("requests the server does not know: %v", s.unknown)
			}
		})
	}
}

// A GitLab token taken away while the run waits is not used again, though the run still holds it.
func TestQueuedGitLabRunStopsWhenItsTokenIsGone(t *testing.T) {
	s, errBuf := newGLServer(t)
	args := reviewArgs(glReviewRepo, "1", "approve", testHead, writeBody(t, "r.md", okReviewBody))
	code := runQueued(t, args, func() {
		if err := os.Remove(s.tokenFile); err != nil {
			t.Fatal(err)
		}
	})
	if code != deskkit.ExitRefused || !strings.Contains(errBuf.String(), "gitlab token file not found") {
		t.Errorf("exit = %d, want %d naming the token file: %s", code, deskkit.ExitRefused, errBuf)
	}
	if len(s.writes) != 0 {
		t.Errorf("wrote without a token on file: %v", s.writes)
	}
	if rows := auditEntries(t); len(rows) != 1 || rows[0].Result == deskkit.ResultOK || rows[0].Result == deskkit.ResultUnverifiable {
		t.Errorf("audit rows = %+v, want one that spends no write budget", rows)
	}
}

// A GitHub run that is logged in when it starts to wait keeps that login: it asks for no other
// one, so a login that is down by the time it has the lock does not stop it.
func TestQueuedGitHubRunKeepsItsLogin(t *testing.T) {
	for _, tc := range loginCases() {
		if !strings.HasPrefix(tc.name, "github") {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			var l flakyLogin
			args, errBuf, writes := tc.setup(t, &l)
			if code := runQueued(t, args, func() { l.down.Store(true) }); code != deskkit.ExitOK {
				t.Errorf("exit = %d, want 0: %s", code, errBuf)
			}
			if n := l.tries.Load(); n != 1 {
				t.Errorf("%d logins, want 1", n)
			}
			if n := writes(); n != 1 {
				t.Errorf("%d writes, want 1", n)
			}
		})
	}
}
