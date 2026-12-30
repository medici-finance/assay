package milestone

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/convert"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/streamview"
	"github.com/medici-finance/assay/statusgen/tree"
)

const (
	fixture  = "../../testdata/milestone-support/13"
	recordAt = "docs/streams/build/milestones/m-03-build-less-brittle.md"
	selected = "assay:assay:build:m-03@1"
)

var (
	now   = time.Date(2026, 7, 24, 12, 0, 0, 0, time.UTC)
	reads = readercaps.Advertisement{Schema: readercaps.AdvertisementSchema, Provider: "statusgen", Version: "test",
		Operations: []readercaps.Operation{{Operation: "syntax", Schemas: []string{"brief-v4", schema}, Semantics: []string{}}}}
)

func commit(t *testing.T, root, date, msg string, files map[string]string) {
	t.Helper()
	for p, text := range files {
		p = filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", msg}} {
		c := exec.Command("git", append([]string{"-C", root, "-c", "commit.gpgsign=false"}, args...)...)
		c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid",
			"GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// repo builds the fixture repository: a milestone recorded, widened, broken and restored.
func repo(t *testing.T, edit func(name, text string) string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixture+"/tree")); err != nil {
		t.Fatal(err)
	}
	v1 := read(t, filepath.Join(root, recordAt))
	v2 := strings.Replace(v1, `"assay:assay:build:b-12@2"]`, `"assay:assay:build:b-12@2", "assay:assay:build:b-13"]`, 1)
	v2 = strings.Replace(v2, "`assay:assay:build:b-12` |", "`assay:assay:build:b-12`, `assay:assay:build:b-13` |", 1)
	if err := os.Remove(filepath.Join(root, recordAt)); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		for _, s := range []string{"build", "stream-y"} {
			p := filepath.Join(root, "docs/streams", s, "README.md")
			if err := os.WriteFile(p, []byte(edit(s, read(t, p))), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if out, err := exec.Command("git", "init", "-q", "-b", "main", root).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	commit(t, root, "2026-07-01T12:00:00Z", "tree", nil)
	commit(t, root, "2026-07-05T10:00:00Z", "record", map[string]string{recordAt: v1})
	commit(t, root, "2026-07-20T10:00:00Z", "add brief 13", map[string]string{recordAt: v2})
	commit(t, root, "2026-07-22T08:00:00Z", "break", map[string]string{recordAt: "not a milestone record\n"})
	commit(t, root, "2026-07-23T08:00:00Z", "restore", map[string]string{recordAt: v2})
	return root
}

func report(t *testing.T, root string, q Request) (*streamview.MilestoneReport, error) {
	t.Helper()
	tr, err := tree.Load(context.Background(), tree.Options{Root: root, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if q.Milestone == "" {
		q.Milestone = selected
	}
	if q.Zone == "" {
		q.Zone = "UTC"
	}
	if q.AsOf.IsZero() {
		q.AsOf = now
	}
	return Report(context.Background(), tr, q)
}

func acceptances(ref map[string]string) map[string]Acceptance {
	out := map[string]Acceptance{}
	for k, state := range ref {
		a := Acceptance{State: state}
		if state != streamview.AcceptanceAccepted {
			a.Blockers = []string{"no receipt accepts the current subject"}
		}
		out[k] = a
	}
	return out
}

func finished(_, text string) string {
	for _, s := range []string{"todo", "in-progress", "implemented"} {
		text = strings.ReplaceAll(text, "| "+s+" | — | — |", "| done | 2026-07-02 | 2026-07-03 |")
	}
	return text
}

func TestReport(t *testing.T) {
	const y, z = "assay:assay:stream-y:m-01@1", "assay:assay:stream-z:m-02@1"
	for _, c := range []struct {
		golden string
		edit   func(name, text string) string
		q      Request
	}{
		{"live", nil, Request{Milestone: "build:m-03"}},
		{"known", nil, Request{Accepted: acceptances(map[string]string{selected: "outstanding", y: "outstanding", z: "accepted"})}},
		{"outstanding", finished, Request{Accepted: acceptances(map[string]string{selected: "outstanding", y: "accepted", z: "accepted"})}},
	} {
		t.Run(c.golden, func(t *testing.T) {
			c.q.Reads = reads
			got, err := report(t, repo(t, c.edit), c.q)
			if err != nil {
				t.Fatal(err)
			}
			want, err := streamview.DecodeMilestoneReport([]byte(read(t, fixture+"/"+c.golden+".json")))
			if err != nil {
				t.Fatal(err)
			}
			if c.golden != "live" { // those two were written without the briefs' paths
				for _, ns := range [][]streamview.ReportNode{got.Unfinished, got.Completed} {
					for i := range ns {
						ns[i].Evidence = nil
					}
				}
			}
			a, _ := streamview.EncodeMilestoneReport(got)
			b, _ := streamview.EncodeMilestoneReport(want)
			if string(a) != string(b) {
				t.Errorf("report differs from %s.json:\n%s", c.golden, a)
			}
		})
	}
}

// Moving a stream's facts from markdown to records does not change what its past was.
func TestReportAfterConversion(t *testing.T) {
	root := repo(t, nil)
	before, err := report(t, root, Request{Reads: reads})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := convert.Run(context.Background(), root, convert.Options{}); err != nil {
		t.Fatal(err)
	}
	commit(t, root, "2026-07-24T09:00:00Z", "convert", nil)
	after, err := report(t, root, Request{Reads: reads})
	if err != nil {
		t.Fatal(err)
	}
	after.Provenance.Sources = before.Provenance.Sources
	a, _ := streamview.EncodeMilestoneReport(after)
	b, _ := streamview.EncodeMilestoneReport(before)
	if string(a) != string(b) {
		t.Errorf("the report changed:\n%s\nwas\n%s", a, b)
	}
}
