package web

import (
	"context"
	"fmt"
	"github.com/medici-finance/assay/deskd/internal/adapter"
	"github.com/medici-finance/assay/deskd/internal/domain"
	"github.com/medici-finance/assay/deskd/internal/index"
	"github.com/medici-finance/assay/deskd/internal/priority"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func localPriority(t *testing.T, db *index.DB, escs []domain.Escalation, raw map[domain.EscalationID]adapter.RawIssue) *priority.Feed {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	folder := filepath.Join(home, ".config/assay")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "roster.env"), []byte("ASSAY_BLESS_LOGIN=operator\nASSAY_TRUSTED_BOT_SLUGS=desk\n"), 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	res := adapter.FetchResult{Health: adapter.RepoHealth{CheckedAt: now, Repo: testRepo.String(), Assessment: domain.Clean(domain.Probe{})}}
	for _, e := range escs {
		if e.Kind != domain.KindNeedsDecision {
			continue
		}
		iss := raw[e.ID]
		iss.Body = e.Situation
		iss.Author = "desk"
		iss.AuthorBot = true
		iss.Labels = []string{"needs-decision"}
		iss.Title = e.Title
		iss.UpdatedAt = now
		iss.CreatedAt = e.FiledAt
		res.Issues = append(res.Issues, iss)
	}
	f := &priority.Feed{Source: previewPipeline{now}}
	f.Observe(testRepo.String(), res)
	if err := db.MarkPoll(now, now, "ok"); err != nil {
		t.Fatal(err)
	}
	return f
}
func samplePriority(i int, e *domain.Escalation) {
	if i < 3 {
		return
	}
	details := []string{
		"<!-- decision-gate: archive/01 -->\n\n## Options\n1. Migrate all archives\n2. Start with a sample",
		"<!-- decision-gate: inbox/11 -->\n## Options\n1. Show the approval date\n2. Mark older approvals for review",
		"## Why now\nThe release team needs a date before it can notify subscribers.\n\n## Options\n1. Publish on Monday\n2. Wait for the next release",
		"## Impact\nThe report goes to every project lead on Friday.\n\n## Options\n1. Include closed decisions\n2. Keep the view focused on open work",
		"## What needs a decision\nWho will run the checks during the next release cycle?\n\n## Options\n1. Keep existing owners\n2. Rotate each month",
		"## Options\n1. Keep the existing setting",
	}
	e.Situation = fmt.Sprintf("Review the proposal for issue %d.\n\n%s", 2462+i, details[i-3])
}

type previewPipeline struct{ when time.Time }

func (p previewPipeline) FetchEscalations(context.Context, adapter.Repo) adapter.FetchResult {
	return adapter.FetchResult{}
}
func (p previewPipeline) Delivery(ctx context.Context, repo adapter.Repo, numbers []int) (adapter.DeliverySnapshot, error) {
	d := adapter.DeliverySnapshot{Head: strings.Repeat("b", 40), Branch: "main", Decisions: map[int]adapter.DecisionState{}}
	for _, n := range numbers {
		d.Decisions[n] = adapter.DecisionState{State: "OPEN", UpdatedAt: p.when}
	}
	d.Pulls = []adapter.DeliveryPR{
		{Number: 725, State: "OPEN", Title: "Move the first set of archives", Body: "Brief: archive/01", BaseRefName: "main"},
		{Number: 726, State: "OPEN", Title: "Preserve older approvals in the inbox", Body: "Brief: inbox/11", BaseRefName: "main", IsDraft: true},
		{Number: 727, State: "OPEN", Title: "Set the release date in the public notes", Body: "Blocked by #2467", BaseRefName: "main", IsDraft: true},
	}
	return d, nil
}
func (previewPipeline) BoardFiles(ctx context.Context, r adapter.Repo, sha string, paths []string) (map[string]string, error) {
	files := map[string]string{
		"docs/streams/archive/README.md":         "---\nstream: archive\nstatus: active\n---\n| # | Brief | Status |\n| 01 | [A](brief-01-move.md) | in-progress |\n| 02 | [B](brief-02-clean.md) | todo |",
		"docs/streams/archive/brief-01-move.md":  "---\nbrief: archive/01\ntitle: Move archived work to cold storage\ngate: human\nunblocks: [archive/02]\n---",
		"docs/streams/archive/brief-02-clean.md": "---\nbrief: archive/02\ntitle: Retire the old storage bucket\ndepends: [archive/01]\n---",
		"docs/streams/inbox/README.md":           "---\nstream: inbox\nstatus: active\n---\n| # | Brief | Status |\n| 11 | [Labels](brief-11-labels.md) | implemented |",
		"docs/streams/inbox/brief-11-labels.md":  "---\nbrief: inbox/11\ntitle: Date approval labels\ngate: human\n---",
	}
	return files, nil
}

// A repository whose PR list was cut is named as such on the page, in plain words.
func TestPrioritySaysWhenTheQueueWasCut(t *testing.T) {
	tmpl, err := template.New("").Funcs(funcMap()).ParseFS(assets, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	for cut, want := range map[int]string{
		0: "",
		1: "1 repository has more than 1000 open PRs. Only the oldest 1000 were scanned.",
		2: "2 repositories have more than 1000 open PRs. Only the oldest 1000 were scanned.",
	} {
		var out strings.Builder
		vm := priorityVM{List: priority.List{Coverage: priority.Coverage{Enabled: true, Cut: cut}}}
		if err := tmpl.ExecuteTemplate(&out, "priority.html", vm); err != nil {
			t.Fatal(err)
		}
		if want == "" && strings.Contains(out.String(), "Only the oldest") || !strings.Contains(out.String(), want) {
			t.Errorf("%d cut: the page does not say %q", cut, want)
		}
	}
}
