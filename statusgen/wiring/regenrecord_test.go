package wiring

// Main's board writer records status history after regenerating the views, on
// the first attempt and on every retry on a newer main. The commit guard
// includes history-only changes, and the push trigger excludes the historian
// file, so that the job's own commit does not start it again.

import (
	"os"
	"strings"
	"testing"
)

const historyExclude = `      - "!docs/streams/.history.jsonl"`

// regenRecordProblems reports why a board workflow would not record and
// commit the status historian from its regen job, or nil when it would.
func regenRecordProblems(wf string) []string {
	var p []string
	job := jobBlock(wf, "  regen:")
	if job == "" {
		return []string{"no regen job"}
	}
	initial, retry, _ := strings.Cut(job, "git reset --hard origin/main\n")
	for i, call := range []string{`"${RUNNER_TEMP}/bin/statusgen" --root . --write-and-record --forge --ci-workflow-token` + "\n", "board --write-and-record\n"} {
		attempt := []string{initial, retry}[i]
		if strings.Count(attempt, call) != 1 || strings.Count(attempt, "--write-and-record") != 1 {
			p = append(p, "the first regeneration and the retry must each write and record once")
		}
	}
	if !strings.Contains(job, "then git add -- docs/streams/.history.jsonl; fi") {
		p = append(p, "the commit step does not add docs/streams/.history.jsonl")
	}
	if !strings.Contains(job, `git status --porcelain -- STATUS.md docs/streams/.history.jsonl "${tables}"`) {
		p = append(p, "the commit guard does not see a history-only change")
	}
	on := wf[:strings.Index(wf, "\njobs:")]
	push := on[strings.Index(on, "\n  push:"):]
	if k := strings.Index(push, "\n  schedule:"); k >= 0 {
		push = push[:k]
	}
	if !strings.Contains(push, `      - "docs/**"`+"\n") || !strings.Contains(push, historyExclude+"\n") ||
		strings.Index(push, historyExclude) < strings.Index(push, `      - "docs/**"`) {
		p = append(p, "the push trigger does not exclude docs/streams/.history.jsonl after docs/**, so the regen commit retriggers the workflow")
	}
	return p
}

func TestBoardRegenRecordsHistory(t *testing.T) {
	raw, err := os.ReadFile(reconcileJobWorkflow)
	if err != nil {
		t.Fatal(err)
	}
	wf := string(raw)
	for _, why := range regenRecordProblems(wf) {
		t.Error(why)
	}
	for name, m := range map[string][2]string{
		"first attempt without record": {"--root . --write-and-record --forge", "--root . --forge"},
		"retry without record":         {"board --write-and-record\n", "board\n"},
		"no history add":               {"then git add -- docs/streams/.history.jsonl; fi", "then :; fi"},
		"guard on STATUS.md":           {`-- STATUS.md docs/streams/.history.jsonl "${tables}")`, `-- STATUS.md "${tables}")`},
		"no push exclusion":            {historyExclude + "\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			if strings.Count(wf, m[0]) != 1 {
				t.Fatalf("%q occurs %d times", m[0], strings.Count(wf, m[0]))
			}
			if len(regenRecordProblems(strings.Replace(wf, m[0], m[1], 1))) == 0 {
				t.Error("nothing is wrong with it")
			}
		})
	}
}
