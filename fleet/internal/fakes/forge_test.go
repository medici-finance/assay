package fakes

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func call(t *testing.T, h http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "token tok")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func sh(t *testing.T, dir, script string) {
	t.Helper()
	cmd := exec.Command("sh", "-ec", script)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func open(t *testing.T, dir string) *Forge {
	t.Helper()
	f, err := NewForge(dir, "tok")
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func seed(t *testing.T, dir, from, ref string, made bool) {
	t.Helper()
	if got, err := SeedRepo(dir, "acme/app", from, ref); err != nil || got != made {
		t.Fatal(got, err)
	}
}

func TestStateSurvivesRestart(t *testing.T) {
	dir, src := t.TempDir(), t.TempDir()
	sh(t, src, "git init -q -b main; git commit -q --allow-empty -m a; git bundle create -q x.bundle main")
	f := open(t, dir) // started before the seed
	seed(t, dir, src+"/x.bundle", "main", true)
	seed(t, dir, src, "HEAD", false)
	if code, _ := call(t, f, "GET", "/repos/acme/app/git/ref/heads/main", ""); code != 200 {
		t.Fatal("late seed not seen", code)
	}
	bare := f.repoDir("acme/app")
	// As if the process died after git took the pushes and before the state was saved.
	sh(t, src, "git checkout -q -b x; git commit -q --allow-empty -m b; git push -q '"+bare+"' x")
	f = open(t, dir)
	if code, pr := call(t, f, "POST", "/repos/acme/app/pulls", `{"title":"X","head":"x","base":"main","draft":true}`); code != 201 || pr["number"] != 1.0 {
		t.Fatal(code, pr)
	}
	sh(t, src, "git push -q '"+bare+"' x:main")
	f = open(t, dir)
	if len(f.st.PRs) != 1 || !f.st.PRs[0].Merged || len(f.st.Landings) != 1 || len(f.st.Writes) != 3 {
		t.Errorf("state %+v", f.st)
	}
	if f = open(t, dir); len(f.st.Landings) != 1 {
		t.Error("landing counted again")
	}
	sh(t, src, "git push -q -f '"+bare+"' main:main")
	if f = open(t, dir); len(f.st.Landings) != 2 || !f.st.Landings[1].Forced {
		t.Error("lost history not flagged")
	}
}

func TestReviewsAndCheckRuns(t *testing.T) {
	dir, src := t.TempDir(), t.TempDir()
	sh(t, src, "git init -q -b main; git commit -q --allow-empty -m a; git checkout -q -b x; git commit -q --allow-empty -m b")
	seed(t, dir, src, "main", true)
	f := open(t, dir)
	sh(t, src, "git push -q '"+f.repoDir("acme/app")+"' HEAD:refs/heads/x")
	if err := f.sync("acme/app"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		method, path, body string
		code               int
	}{
		{"POST", "/pulls", `{"title":"X","head":"acme:x","base":"main"}`, 201},
		{"POST", "/pulls", `{"title":"X","head":"x","base":"main"}`, 422},
		{"POST", "/pulls/1/reviews", `{"event":"APPROVE","body":"mine"}`, 422}, // nobody may approve their own
		{"POST", "/pulls/1/reviews", `{"event":"COMMENT","body":"fine"}`, 200},
		{"POST", "/pulls/1/reviews", `{"event":"NOPE"}`, 422},
		{"GET", "/pulls/1/reviews", "", 200},
		{"POST", "/check-runs", `{"name":"verify","head_sha":"abc","status":"completed","conclusion":"success"}`, 201},
		{"POST", "/check-runs", `{}`, 422},
		{"GET", "/pulls/9", "", 404},
		{"PATCH", "/pulls/1", `{"state":"closed"}`, 200},
		{"PATCH", "/pulls/1", `{"state":"closed"}`, 200},
	} {
		if code, out := call(t, f, c.method, "/repos/acme/app"+c.path, c.body); code != c.code {
			t.Errorf("%s %s: %d %v", c.method, c.path, code, out)
		}
	}
	if _, out := call(t, f, "GET", "/repos/acme/app/pulls/1", ""); !strings.Contains(fmt.Sprint(out["head"]), "full_name:acme/app") {
		t.Errorf("the branch's repository is not named: %v", out["head"])
	}
	if _, out := call(t, f, "GET", "/repos/acme/app/commits/abc/check-runs", ""); out["total_count"] != 1.0 {
		t.Error(out)
	}
}

func TestConcurrencyLimit(t *testing.T) {
	dir, src := t.TempDir(), t.TempDir()
	sh(t, src, "git init -q -b main; git commit -q --allow-empty -m a")
	seed(t, dir, src, "HEAD", true)
	f := open(t, dir)
	f.fault.LatencyMS = 500
	codes := make(chan int)
	for range 20 {
		go func() {
			code, _ := call(t, f, "GET", "/repos/acme/app", "")
			codes <- code
		}()
	}
	got := map[int]int{}
	for range 20 {
		select {
		case c := <-codes:
			got[c]++
		case <-time.After(10 * time.Second):
			t.Fatal("stuck")
		}
	}
	// A refused request leaves at once, so the highest count seen is anywhere from 17 to 20.
	if got[200] != 16 || got[403] != 4 || f.st.MaxConcurrency < 17 {
		t.Error(got, f.st.MaxConcurrency)
	}
}
