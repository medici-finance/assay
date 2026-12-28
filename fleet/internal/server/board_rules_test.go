package server

import (
	"encoding/json"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/control"
)

// Work that is on main already waits for the owner only when its own last candidate passed: the board is told which work that is.
func TestBoardTellsWorkThatIsOnMain(t *testing.T) {
	f := setup(t, 5, "check", Config{OperatorToken: "op"})
	f.c.Cfg = control.Config{Repo: "own/repo", AttemptSecret: []byte("s")}
	f.exec(`UPDATE jobs SET state='ready', built=id<>4`)
	f.exec(`UPDATE jobs SET state='held' WHERE id=5`)
	f.exec(`INSERT INTO candidates (job_id,sha,parent_sha,head_sha,verdict) VALUES (1,'a','p','h','fail'),(1,'b','p','h','pass'),(1,'c','p','h','stale'),(2,'d','p','h','fail'),(4,'e','p','h','pass'),(5,'f','p','h','pass')`)
	_, b := f.do(t.Context(), "GET", "/api/state", "op", nil)
	var got struct {
		Repo string
		Jobs []struct {
			ID      int
			Built   bool
			Verdict string
		}
	}
	if err := json.Unmarshal([]byte(b), &got); err != nil || got.Repo != "own/repo" || len(got.Jobs) != 5 {
		t.Fatalf("%v: %s", err, b)
	}
	want := map[int]string{1: "pass", 2: "fail", 3: "", 4: "", 5: ""}
	for _, j := range got.Jobs {
		if j.Verdict != want[j.ID] || j.Built != (j.ID != 4) {
			t.Errorf("%+v, want %q", j, want[j.ID])
		}
	}
}
