package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const goDrive = "slug: go\nstate: active\ndeclared-by: human:ann\nintensity: surge\nstarts: %s\nexpires: %s\nitems:\n"

func (r repo) streams(priority map[string]string, briefs map[string][]string) {
	r.Helper()
	readme := strings.Replace(r.read("docs/streams/alpha/README.md"), "priority: P1", "priority: PX", 1)
	for s, bs := range briefs {
		r.write("docs/streams/"+s+"/README.md", strings.Replace(strings.ReplaceAll(readme, "alpha", s), "PX", priority[s], 1))
		for i, front := range bs {
			n := fmt.Sprintf("%02d", i+1)
			r.write("docs/streams/"+s+"/brief-"+n+"-x.md", strings.ReplaceAll(brief(n, front), "alpha", s))
		}
	}
}

// With one place left for a drive, the brief that three others wait for gets it, not one with more
// points. Every brief that may start is either offered or counted as held.
func TestTheLastPlaceOfADriveGoesToTheCriticalBrief(t *testing.T) {
	r := newRepo(t)
	none, waits := "depends: []\n", "depends: [fire/01]\n"
	r.streams(map[string]string{"drv": "P0", "fire": "P3", "blocked": "P2", "busy": "P1"}, map[string][]string{
		"drv": {none, none, none, none}, "fire": {none},
		"blocked": {waits, waits, waits}, "busy": {none, none, none, none, none}})
	const fire = "docs/streams/fire/brief-01-x.md"
	r.write(fire, strings.Replace(r.read(fire), "unblocks: []", "unblocks: [blocked/01, blocked/02, blocked/03]", 1))
	r.write("docs/roadmap/drives/go.yaml", fmt.Sprintf(goDrive, r.now.AddDate(0, 0, -1).Format("2006-01-02"), r.now.AddDate(0, 0, 5).Format("2006-01-02"))+"  - stream: drv\n  - stream: fire\n  - stream: busy\n")
	var heads []string
	for i := range 5 {
		heads = append(heads, fmt.Sprintf(`"refs/heads/feat/busy-%02d"`, i+1))
	}
	out, _ := r.asRole(fmt.Sprintf(`echo '{"schema":1,"repo":"acme/app","complete":true,"heads":[%s]}'`, strings.Join(heads, ",")))
	var q struct {
		Rows []struct{ Brief, DriveSlug, CriticalArm string }
		Eligible, Shown, HeldByStreamCap, HeldBySpan, HeldByDriveCap, HeldByDriveWorkerCap,
		DriveInFlight int
	}
	if err := json.Unmarshal([]byte(out), &q); err != nil {
		t.Fatal(err)
	}
	var driven []string
	for _, row := range q.Rows {
		if row.DriveSlug != "" {
			driven = append(driven, row.Brief)
		}
	}
	if len(driven) != 1 || driven[0] != "fire/01" || q.DriveInFlight != 5 || q.HeldByDriveWorkerCap != 4 {
		t.Errorf("offered of the drive: %v\n%s", driven, out)
	}
	if sum := q.Shown + q.HeldByStreamCap + q.HeldBySpan + q.HeldByDriveCap + q.HeldByDriveWorkerCap; sum != q.Eligible || q.Shown != len(q.Rows) {
		t.Errorf("%d of %d are accounted for\n%s", sum, q.Eligible, out)
	}
}

// Without a drive in force the board is, byte for byte, the board of a repository that never had one.
func TestNoDriveChangesNothing(t *testing.T) {
	r := newRepo(t)
	r.streams(map[string]string{"hot": "P0", "cool": "P2"}, map[string][]string{"hot": {"depends: []\n", "depends: []\n", "depends: []\n"}, "cool": {"depends: []\n", "depends: []\n"}})
	drives := filepath.Join(r.dir, "docs/roadmap/drives")
	page := func() string {
		t.Helper()
		if code, out, errs := r.run(); code != Yes {
			t.Fatalf("exit %d\n%s%s", code, out, errs)
		}
		code, out, errs := r.run("--next-up")
		if code != Yes {
			t.Fatalf("exit %d\n%s", code, errs)
		}
		return r.read("STATUS.md") + out + errs
	}
	was := page()
	if strings.Contains(was, "DRIVE ") || strings.Contains(was, "driveSlug") || strings.Contains(was, "driveWorkerCap") {
		t.Errorf("no drive, and the board speaks of one:\n%s", was)
	}
	if err := os.MkdirAll(drives, 0o755); err != nil {
		t.Fatal(err)
	}
	if now := page(); now != was {
		t.Errorf("an empty folder for drives changes the board\n%s\nto\n%s", was, now)
	}
	r.write("docs/roadmap/drives/go.yaml", fmt.Sprintf(goDrive, "2029-12-01", "2029-12-08")+"  - stream: hot\n")
	raw := r.read("docs/roadmap/drives/go.yaml")
	r.write("docs/roadmap/drives/go.yaml", strings.Replace(raw, "state: active", "state: ended", 1))
	if now := page(); now != was {
		t.Errorf("an ended drive changes the board\n%s\nto\n%s", was, now)
	}
	r.write("docs/roadmap/drives/go.yaml", strings.NewReplacer("2029-12-01", r.now.AddDate(0, 0, -1).Format("2006-01-02"), "2029-12-08", r.now.AddDate(0, 0, 5).Format("2006-01-02")).Replace(raw))
	if now := page(); now == was || !strings.Contains(now, "ACTIVE DRIVE") {
		t.Errorf("a drive in force is not on the board\n%s", now)
	}
}

// A page is compared by the region that names the drive asked for. A region of another drive is not
// it, not even one whose name only starts the same.
//
// regression: #10180
func TestDriveSnapshotRegion(t *testing.T) {
	r := newRepo(t)
	r.write("docs/roadmap/drives/go.yaml", fmt.Sprintf(goDrive, r.now.AddDate(0, 0, -1).Format("2006-01-02"), r.now.AddDate(0, 0, 5).Format("2006-01-02"))+"  - stream: alpha\n")
	code, section, errs := r.run("--drive-snapshot", "go")
	if code != Yes {
		t.Fatalf("exit %d\n%s", code, errs)
	}
	region := func(mark, text string) string {
		return "<!-- drive-snapshot:begin " + mark + "-->\n" + text + "\n<!-- drive-snapshot:end -->\n"
	}
	page := filepath.Join(t.TempDir(), "page.md")
	for name, c := range map[string]struct {
		page string
		want int
	}{
		"the same":                            {"# Plan\n" + region("go ", section) + "more\n", Yes},
		"the same, with a commit and a date":  {region("go abc1234 2030-01-02 ", section), Yes},
		"edited":                              {region("go ", section+"edited"), No},
		"no region":                           {"# Plan\n" + section, Unchecked},
		"only another drive's":                {region("other ", section), Unchecked},
		"only one whose name starts the same": {region("go-live ", section), Unchecked},
		"only one of no name":                 {region("", section), Unchecked},
		"another's, then an old one":          {region("other ", section) + region("go ", "old"), No},
		"another's, then the same":            {region("other ", "theirs") + region("go ", section), Yes},
		"never closed":                        {"<!-- drive-snapshot:begin go -->\n" + section, Unchecked},
		"the name is in another's mark":       {region("other go ", section), Unchecked},
		"closed only by the next region":      {"<!-- drive-snapshot:begin go -->\n" + section + region("other ", "theirs"), No},
	} {
		if err := os.WriteFile(page, []byte(c.page), 0o644); err != nil {
			t.Fatal(err)
		}
		code, out, errs := r.run("--drive-snapshot", "go", "--check", page)
		if code != c.want {
			t.Errorf("%s: exit %d, want %d\n%s%s", name, code, c.want, out, errs)
		}
		if c.want == Unchecked && !strings.Contains(errs, `drive "go"`) {
			t.Errorf("%s: the message does not name the drive: %s", name, errs)
		}
	}
}
