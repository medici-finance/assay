package board

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// What the main branch's CI records: each brief's change of status, how long changes took to land, and how long main was red.

// record appends to both logs. Only a failure of the first fails the run.
func (v *View) record() int {
	moves, err := v.statusMoves()
	last := map[string]string{}
	for _, e := range moves {
		last[e.Brief] = e.To
	}
	var fresh []any
	for _, s := range v.streams {
		for _, b := range s.Briefs {
			id := s.Name + "/" + b.Num
			if from, seen := last[id]; !seen || from != b.Status {
				fresh = append(fresh, historyEvent{TS: v.now.UTC().Format(time.RFC3339), Brief: id, From: from, To: b.Status, SHA: v.git.line("rev-parse", "HEAD")})
			}
		}
	}
	at := v.path(historyFile)
	if err == nil {
		err = appendLines(at, fresh)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "statusgen: history:", err)
		return 1
	}
	if len(fresh) == 0 {
		fmt.Println("history: no status changes — nothing appended")
	} else {
		fmt.Printf("history: appended %d transition(s) to %s\n", len(fresh), at)
	}
	v.recordTimings()
	return 0
}

func appendLines(at string, records []any) error {
	if len(records) == 0 {
		return nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	for _, r := range records {
		if err := enc.Encode(r); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(at, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(buf.Bytes())
	return err
}

type restoreEpisode struct {
	Type           string `json:"type"`
	TS             string `json:"ts"`
	Workflow       string `json:"workflow"`
	FailedRun      int64  `json:"failed_run_id"`
	FailedAt       string `json:"failed_at"`
	FailedSHA      string `json:"failed_sha"`
	RestoredRun    int64  `json:"restored_run_id"`
	RestoredAt     string `json:"restored_at"`
	RestoredSHA    string `json:"restored_sha"`
	RestoreSeconds int64  `json:"restore_seconds"`
}

type changeTime struct {
	Type          string `json:"type"`
	TS            string `json:"ts"`
	Repo          string `json:"repo"`
	PR            int    `json:"pr"`
	MergedSHA     string `json:"merged_sha"`
	FirstCommitAt string `json:"first_commit_at,omitempty"`
	OpenedAt      string `json:"opened_at"`
	MergedAt      string `json:"merged_at"`
	Anchor        string `json:"anchor"`
	LeadSeconds   int64  `json:"lead_seconds"`
}

func (v *View) recordTimings() {
	repo := v.targetRepo()
	if repo == "" {
		fmt.Println("dora-timing: could-not-check — no target repo ($GITHUB_REPOSITORY / git remote origin both empty); nothing recorded")
		return
	}
	workflow := strings.TrimSpace(os.Getenv("STATUSGEN_DORA_WORKFLOW"))
	if workflow == "" {
		workflow = "*"
	}
	fmt.Printf("dora-timing: recording for %s (workflow=%s)\n", repo, workflow)
	existing, err := v.timings()
	if err != nil {
		fmt.Fprintln(os.Stderr, "statusgen: dora-timing:", err)
		return
	}
	c := newRest(tokenIn(dotcomTokens))
	episodes, errRed := v.restores(c, repo, workflow, existing)
	if errRed != nil {
		fmt.Printf("dora-timing: could-not-check restore episodes for %s — %v; none recorded\n", repo, errRed)
	}
	changes, errLead := v.changeTimes(c, repo, existing)
	if errLead != nil {
		fmt.Printf("dora-timing: could-not-check lead times for %s — %v; none recorded\n", repo, errLead)
	}
	fresh := append(episodes, changes...)
	if err := appendLines(v.path(timingLog), fresh); err != nil {
		fmt.Fprintln(os.Stderr, "statusgen: dora-timing:", err)
		return
	}
	which, why := "", ""
	switch {
	case errRed != nil && errLead != nil:
		which, why = "both restore-episode and lead-time reads", fmt.Sprintf("restore-episode read: %v; lead-time read: %v", errRed, errLead)
	case errRed != nil:
		which, why = "the restore-episode read", fmt.Sprintf("restore-episode read: %v", errRed)
	case errLead != nil:
		which, why = "the lead-time read", fmt.Sprintf("lead-time read: %v", errLead)
	}
	if which != "" {
		fmt.Fprintf(os.Stderr, "dora-timing: DEGRADED — %s could-not-check for %s this run (%s); the DORA-timing substrate (%s) did not accrue. This is fail-open (the record job is NOT failed and no interval is fabricated), but a PERSISTENT occurrence means DORA timing is silently not being recorded — investigate GitHub REST reachability and the token the record job exports (%s).\n", which, repo, why, timingLog, strings.Join(dotcomTokens, " / "))
	}
	if len(fresh) > 0 {
		fmt.Printf("dora-timing: appended %d record(s) to %s\n", len(fresh), v.path(timingLog))
	} else if which == "" {
		fmt.Println("dora-timing: no new episodes or lead times — nothing appended")
	}
}

func tokenIn(names []string) string {
	for _, n := range names {
		if t := strings.TrimSpace(os.Getenv(n)); t != "" {
			return t
		}
	}
	return ""
}

type workflowRun struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	HeadSHA    string `json:"head_sha"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	UpdatedAt  string `json:"updated_at"`
}

func (r workflowRun) at() time.Time {
	t, _ := time.Parse(time.RFC3339, r.UpdatedAt)
	return t.UTC()
}

// restores are the times main went red and then green again. A commit is red when the last run of any workflow on it failed.
func (v *View) restores(c *restClient, repo, workflow string, known []timingRecord) (out []any, err error) {
	latest := map[[2]string]workflowRun{}
	for page := 1; page <= 3; page++ {
		var got struct {
			Runs []workflowRun `json:"workflow_runs"`
		}
		ask := fmt.Sprintf("/repos/%s/actions/runs?branch=main&status=completed&per_page=100&page=%d", repo, page)
		if err := c.into(fmt.Sprintf("actions/runs page %d", page), ask, &got); err != nil {
			return nil, err
		}
		for _, r := range got.Runs {
			file := path.Base(r.Path)
			key := [2]string{r.HeadSHA, r.Name}
			if r.Name == "" {
				key[1] = file
			}
			was, seen := latest[key]
			if r.Status == "completed" && in(workflow, "*", r.Name, file) && (!seen || r.at().After(was.at())) {
				latest[key] = r
			}
		}
		if len(got.Runs) < 100 {
			break
		}
	}
	type verdict struct {
		workflowRun
		red bool
	}
	heads := map[string]verdict{}
	for _, r := range latest {
		red := in(r.Conclusion, "failure", "timed_out", "startup_failure")
		was, seen := heads[r.HeadSHA]
		switch {
		case !red && (r.Conclusion != "success" || was.red):
		case !seen, red && !was.red, red && r.at().Before(was.at()), !red && r.at().After(was.at()):
			heads[r.HeadSHA] = verdict{r, red}
		}
	}
	order := make([]verdict, 0, len(heads))
	for _, h := range heads {
		order = append(order, h)
	}
	slices.SortFunc(order, func(a, b verdict) int {
		if d := a.at().Compare(b.at()); d != 0 {
			return d
		}
		return strings.Compare(a.HeadSHA, b.HeadSHA)
	})
	var broke *verdict
	for i, h := range order {
		if h.red {
			if broke == nil {
				broke = &order[i]
			}
			continue
		}
		if broke == nil {
			continue
		}
		if !slices.ContainsFunc(known, func(r timingRecord) bool {
			return r.Type == restoreRecord && r.FailedRun != 0 && r.FailedRun == broke.ID
		}) {
			out = append(out, restoreEpisode{restoreRecord, stampUTC(v.now), workflow, broke.ID, stampUTC(broke.at()), broke.HeadSHA,
				h.ID, stampUTC(h.at()), h.HeadSHA, int64(h.at().Sub(broke.at()).Seconds())})
			known = append(known, timingRecord{Type: restoreRecord, FailedRun: broke.ID})
		}
		broke = nil
	}
	return out, nil
}

// changeTimes are how long each recently merged change took from its first commit, or from being opened when that cannot be read.
func (v *View) changeTimes(c *restClient, repo string, known []timingRecord) (out []any, err error) {
	var pulls []struct {
		Number    int    `json:"number"`
		CreatedAt string `json:"created_at"`
		MergedAt  string `json:"merged_at"`
		MergedSHA string `json:"merge_commit_sha"`
	}
	if err := c.into("pulls", "/repos/"+repo+"/pulls?state=closed&base=main&sort=updated&direction=desc&per_page=100", &pulls); err != nil {
		return nil, err
	}
	for _, p := range pulls {
		merged, err := time.Parse(time.RFC3339, p.MergedAt)
		if err != nil || merged.Before(v.now.AddDate(0, 0, -45)) ||
			slices.ContainsFunc(known, func(r timingRecord) bool { return r.Type == leadRecord && r.Repo == repo && r.PR == p.Number }) {
			continue
		}
		known = append(known, timingRecord{Type: leadRecord, Repo: repo, PR: p.Number})
		rec := changeTime{Type: leadRecord, TS: stampUTC(v.now), Repo: repo, PR: p.Number, MergedSHA: p.MergedSHA, OpenedAt: p.CreatedAt,
			MergedAt: p.MergedAt, Anchor: "first_commit"}
		start := firstCommit(c, repo, p.Number)
		if start.IsZero() {
			rec.Anchor = "opened"
			if start, err = time.Parse(time.RFC3339, p.CreatedAt); err != nil {
				continue
			}
		} else {
			rec.FirstCommitAt = stampUTC(start)
		}
		rec.LeadSeconds = max(int64(merged.Sub(start).Seconds()), 0)
		out = append(out, rec)
	}
	return out, nil
}

func firstCommit(c *restClient, repo string, pr int) (first time.Time) {
	var commits []struct {
		Commit struct {
			Author struct {
				Date string `json:"date"`
			} `json:"author"`
		} `json:"commit"`
	}
	if c.into("commits", fmt.Sprintf("/repos/%s/pulls/%d/commits?per_page=100", repo, pr), &commits) != nil {
		return first
	}
	for _, x := range commits {
		if at, err := time.Parse(time.RFC3339, x.Commit.Author.Date); err == nil && (first.IsZero() || at.Before(first)) {
			first = at
		}
	}
	return first
}
