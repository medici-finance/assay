package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Each thing the owner can do through the API does just that to the job it names, says so, and is in the history as the owner's.
func TestOwnersActionsAreDoneAndRecorded(t *testing.T) {
	f := setup(t, 4, "build", Config{OperatorToken: "op"})
	pods := &countedPods{}
	f.c.Pods = pods
	sha := strings.Repeat("a", 40)
	f.exec(`UPDATE attempts SET live=false, outcome='ok' WHERE id<>3`)
	f.exec(`UPDATE jobs SET state='ready', head_sha=$1 WHERE id=1`, sha)
	f.exec(`UPDATE jobs SET repo=''`) // the one that this controller works on
	f.exec(`UPDATE jobs SET state='held', tries=2 WHERE id IN (2,4)`)
	f.exec(`UPDATE jobs SET head_sha=$1 WHERE id=4`, sha)
	jobs := `[{"key":"k1","title":"t","brief":"b"},{"key":"new","title":"t","brief":"b"},{"key":"newer","title":"t","brief":"b"}]`
	for _, c := range []struct{ path, body, answer, event string }{
		{"/api/jobs/1/approve", `{"head":"` + sha + `"}`, `{"ok":true}`, "1 approved"},
		{"/api/jobs/2/release", "", `{"ok":true}`, "2 released"},
		{"/api/jobs/4/sendback", `{"head":"` + sha + `","text":"no"}`, `{"ok":true}`, "4 sent-back,4 state"},
		{"/api/jobs/3/cancel", "", `{"ok":true}`, "3 state"},
		{"/api/jobs", jobs, `{"added":2,"already_there":1}`, ""},
		{"/api/stop", "", `{"stopped":true}`, "0 stop"},
		{"/api/resume", "", `{"stopped":false}`, "0 resume"},
		{"/api/settings", `{"max_workers":7}`, "", "0 settings"},
	} {
		before := f.text(`SELECT coalesce(max(id),0)::text FROM events`)
		q, _ := http.NewRequest("POST", f.url+c.path, strings.NewReader(c.body))
		q.Header.Set("Authorization", "Bearer op")
		r, err := http.DefaultClient.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		if r.StatusCode != 200 || r.Header.Get("Content-Type") != "application/json" || c.answer != "" && strings.TrimSpace(string(b)) != c.answer {
			t.Errorf("%s: %d %s", c.path, r.StatusCode, b)
		}
		if got := f.text(`SELECT string_agg(DISTINCT actor,',') FROM events WHERE id>$1::bigint`, before); got != "owner" {
			t.Errorf("%s was done by %q", c.path, got)
		}
		if got := f.text(`SELECT coalesce(string_agg(coalesce(job_id,0)||' '||kind,',' ORDER BY id),'') FROM events WHERE id>$1::bigint`, before); !strings.Contains(got, c.event) {
			t.Errorf("%s left %q in the history", c.path, got)
		}
	}
	if got := f.text(`SELECT string_agg(id||state||tries||(approved_sha<>'')||approved_by,' ' ORDER BY id) FROM jobs WHERE id<5`); got != "1ready0trueowner 2queued0false 3cancelled0false 4queued0false" {
		t.Error("the jobs are now", got)
	}
	if got := f.text(`SELECT count(*)||' '||(SELECT max_workers||' '||stopped FROM control) FROM jobs`); got != "6 7 false" {
		t.Error("jobs, workers, stopped:", got)
	}
	if code, _ := f.do(context.Background(), "GET", "/attempt", f.c.Token(3), nil); code != 410 {
		t.Errorf("the worker of a cancelled job: %d", code)
	}
}

// What cannot be done is refused and changes nothing; what could not be written is not said to be done.
func TestOwnersActionsThatFail(t *testing.T) {
	f := setup(t, 1, "build", Config{OperatorToken: "op"})
	f.c.Pods = &countedPods{}
	f.exec(`UPDATE attempts SET live=false, outcome='ok'`)
	f.exec(`UPDATE jobs SET state='cancelled'`)
	try := func(want int) {
		t.Helper()
		for path, body := range map[string]string{"/api/jobs/1/approve": `{"head":"x"}`, "/api/jobs/1/sendback": `{"head":"x","text":"y"}`, "/api/jobs/1/release": "", "/api/jobs/1/cancel": "", "/api/jobs": `[{"key":""}]`} {
			if code, b := f.do(context.Background(), "POST", path, "op", strings.NewReader(body)); code != want {
				t.Errorf("%s: %d %s, want %d", path, code, b, want)
			}
		}
	}
	try(409)
	f.exec(`UPDATE control SET stopped=true`)
	f.exec(`ALTER TABLE events RENAME TO elsewhere`)
	for path, body := range map[string]string{"/api/resume": "", "/api/jobs": `[{"key":"n","brief":"b"}]`, "/api/settings": `{"max_workers":3}`} {
		if code, b := f.do(context.Background(), "POST", path, "op", strings.NewReader(body)); code != 503 || strings.TrimSpace(b) != "temporary failure" {
			t.Errorf("%s without a history: %d %s", path, code, b)
		}
	}
	if got := f.text(`SELECT stopped||' '||max_workers||' '||(SELECT count(*) FROM jobs) FROM control`); got != "true 60 1" {
		t.Error("done without a history:", got)
	}
}

// A long fetch request comes compressed, and is understood.
func TestGitTakesACompressedRequest(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	main := seed(t, f, "refs/heads/main", "main")
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	_, _ = io.WriteString(z, "0032want "+main+"\n00000009done\n")
	_ = z.Close()
	q, _ := http.NewRequest("POST", f.url+"/git/repo/git-upload-pack", &b)
	q.Header.Set("Authorization", "Bearer "+f.c.Token(1))
	q.Header.Set("Content-Type", "application/x-git-upload-pack-request")
	q.Header.Set("Content-Encoding", "gzip")
	r, err := http.DefaultClient.Do(q)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(r.Body)
	_ = r.Body.Close()
	if r.StatusCode != 200 || !bytes.Contains(got, []byte("PACK")) {
		t.Errorf("%d %.200q", r.StatusCode, got)
	}
}

// "Busy" says when to come back.
func TestBusySaysWhenToComeBack(t *testing.T) {
	w := httptest.NewRecorder()
	(&Server{}).fail(w, errBusy)
	if w.Code != 503 || w.Header().Get("Retry-After") != "5" {
		t.Error(w.Code, w.Header())
	}
}
