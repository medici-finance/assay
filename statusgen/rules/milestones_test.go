package rules

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/report/milestone"
	"github.com/medici-finance/assay/statusgen/tree"
)

func TestMilestoneRecords(t *testing.T) {
	raw, err := os.ReadFile("../testdata/milestone-support/13/tree/docs/streams/stream-y/milestones/m-01-y-capability.md")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	dir := filepath.Join(root, "docs/streams/alpha/milestones")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for id, needs := range map[string]string{"m-01": "", "m-02": `"alpha:m-03@1"`, "m-03": `"alpha:m-02@1"`, "m-04": `"alpha:m-02@1"`} {
		page := strings.NewReplacer("assay:assay:stream-y:b-01", "alpha:b-04", "assay:assay:stream-y:m-01", "cell:here:alpha:"+id, "requires-milestones: []", "requires-milestones: ["+needs+"]").Replace(string(raw))
		if err := os.WriteFile(filepath.Join(dir, id+"-x.md"), []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	readme := alpha + " alpha:"
	circles := []string{readme + "m-02@1 milestone alpha:m-02@1 waits for itself", readme + "m-03@1 milestone alpha:m-03@1 waits for itself"}
	for name, c := range map[string]struct{ asks, want []string }{
		"a record":            {[]string{"alpha:m-01@1"}, nil},
		"one milestone twice": {[]string{"alpha:m-01@1", "here:alpha:m-01@1"}, []string{"alpha/01 here:alpha:m-01@1 requires-milestones: alpha:m-01@1 and here:alpha:m-01@1 are one milestone"}},
		"one in two versions": {[]string{"alpha:m-01@1", "here:alpha:m-01@2"}, []string{"alpha/01 here:alpha:m-01@2 requires-milestones: alpha:m-01@1 and here:alpha:m-01@2 are one milestone: name it once, in one version",
			"alpha/01 here:alpha:m-01@2 requires-milestones: here:alpha:m-01@2 can't be reached: there is no record of"}},
		"another version of it":   {[]string{"alpha:m-01@2"}, []string{"alpha/01 alpha:m-01@2 requires-milestones: alpha:m-01@2 can't be reached: there is no record of"}},
		"one that needs a circle": {[]string{"alpha:m-04@1"}, []string{"alpha/01 alpha:m-04@1 requires-milestones: alpha:m-04@1 can't be reached: alpha:m-02@1 waits for itself"}},
	} {
		tr := clean()
		tr.Root = root
		tr.Streams[0].Meta["reader-requirements"] = m{"schema": "reader-requirements-v1", "required": []any{m{"operation": "syntax", "schemas": []any{"milestone-v1"}, "semantics": []any{}}}}
		tr.ByID["alpha/01"].Milestones = c.asks
		var got []string
		milestones(tr, func(f tree.Finding) {
			at := string(f.Brief)
			if at == "" {
				at = f.Path
			}
			got = append(got, at+" "+f.Key+" "+f.Msg)
		})
		if want := append(slices.Clone(circles), c.want...); !slices.EqualFunc(got, want, strings.HasPrefix) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// A brief of another repository may have the same number.
func TestTheSameNumberNextDoor(t *testing.T) {
	tr := clean()
	there := newBrief(tr.Streams[0], "01", fact.Todo)
	there.Depends = []string{"alpha/01"}
	tr.Reg.Aliases["far"] = tree.Alias{Repo: "org/far", Cell: "cell", ByID: map[fact.ID]*tree.Brief{"alpha/01": there}}
	tr.ByID["alpha/01"].Depends = []string{"far:alpha/01"}
	noWaitingLoop(tr, func(f tree.Finding) { t.Errorf("%+v", f) })
}

// Whoever holds work back by milestones reads every brief that this build reads.
func TestMilestonesReadAllBriefs(t *testing.T) {
	for _, s := range Schemas {
		if strings.HasPrefix(s.Name, "brief-") && !slices.Contains(milestone.Reads.Operations[0].Schemas, s.Name) {
			t.Errorf("a stream that asks for %s and milestones is not read", s.Name)
		}
	}
}
