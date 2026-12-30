package repin

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/gitcore/gittest"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest/attesttest"
)

const source = attesttest.Source

func TestLatestRefuses(t *testing.T) {
	page := func(asset, content string) func(*attesttest.Web, string) {
		return func(w *attesttest.Web, tag string) { w.Pages[attesttest.URL(tag, asset)] = content }
	}
	for name, c := range map[string]struct {
		r    attesttest.Release
		want string
	}{
		"changed checksums": {attesttest.Release{After: func(w *attesttest.Web, tag string) {
			w.Pages[attesttest.URL(tag, deskkit.ChecksumsAsset)] += attesttest.Hex("x") + "  extra\n"
		}}, "attestation does not verify"},
		"no attestation": {attesttest.Release{After: func(w *attesttest.Web, tag string) {
			delete(w.Pages, attesttest.URL(tag, deskkit.ChecksumsAsset+releaseattest.BundleAssetExt))
		}}, "attestation could not be read"},
		"no commit in it":           {attesttest.Release{Commit: "main"}, "which commit and run"},
		"a run elsewhere":           {attesttest.Release{Run: "https://github.com/example/fork/actions/runs/1/attempts/1"}, "which commit and run"},
		"changed list of images":    {attesttest.Release{After: page(recordAsset, "{}")}, "is not the file that checksums.txt names"},
		"another commit":            {attesttest.Release{Commit: strings.Repeat("a", 40)}, "not this tag and the signed commit"},
		"an asset twice":            {attesttest.Release{Assets: []string{"a", "a"}}, "an asset twice"},
		"an odd line":               {attesttest.Release{Sums: func(s string) string { return "hello\n" + s }}, "a line that is not"},
		"an image without a digest": {attesttest.Release{Images: map[string]string{"runner": "ghcr.io/medici-finance/runner:v1.0.1"}}, "not by tag and digest"},
		"an image of another tag":   {attesttest.Release{Images: map[string]string{"runner": "ghcr.io/medici-finance/runner:v1.0.0@sha256:" + attesttest.Hex("x")}}, "not by tag and digest"},
		"an image elsewhere":        {attesttest.Release{Images: map[string]string{"runner": "ghcr.io/other/runner:v1.0.1@sha256:" + attesttest.Hex("x")}}, "not by tag and digest"},
	} {
		t.Run(name, func(t *testing.T) {
			c.r.Tag = "v1.0.1"
			w := attesttest.Publish(t, c.r)
			if _, err := Latest(w.Get, w.Root); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %v, want %q", err, c.want)
			}
		})
	}
	w := attesttest.Publish(t, attesttest.Release{Tag: "v1.0.1"})
	if _, err := Latest(w.Get, releaseattest.Embedded()); err == nil {
		t.Error("a release that somebody else signed was taken")
	}
	w.Pages["https://api.github.com/repos/"+deskkit.DefaultReleaseHome+"/releases/latest"] = `{"tag_name": "../v1"}`
	if _, err := Latest(w.Get, w.Root); err == nil || !strings.Contains(err.Error(), "not a release tag") {
		t.Errorf("got %v", err)
	}
}

const testRules = `schema: assay-repin-v1
pinned: {path: pins, find: '(?m)^assay (v\S+)$'}
wait:
  - {path: stamp, find: '^{next}\n$'}
author: {name: "train[bot]", email: "train@example.test"}
record:
  branch: smoke/{commit12}
  status: smoke-record
  by: gate
  report: reports/*-{commit12}.md
  take: {pass: '(?m)^VERDICT: (PASS)$', body: '(?s)(## Results\n.*)$'}
  refuse: ['no baseline']
  same: [measure]
commits:
  - message: "pin {new}"
    edits:
      - path: pins
        replace:
          - {find: '(?m)^assay {old}$', with: 'assay {new}', count: 1}
          - {find: '(?m)^(tool-\S+) {old} [0-9a-f]{64}$', with: '$1 {new} {sha256:$1}', count: 2}
        append: "# {old} to {new}, run {run}\n"
      - {path: image, write: "{image:runner} {digest:runner}\n"}
      - {path: copy.sh, mirror: copy.sh}
      - {path: "notes/{new}.md", new: "{commit} {date}\n"}
  - message: "report of {new}"
    edits:
      - {path: "reports/2026-*.md", delete: true}
      - {path: runs/last, record: runs/last}
      - {path: "reports/{new_dashes}.md", new: "{record:pass} {first_commit} {record_report}\n{record:body}"}
pull: {title: "Pin {new}", body: "From {old} to {new}, checksums {sums_sha256}, record {record_commit}.\n"}
`

// town is a repository that pins v1.0.0, a forge that holds it, and a release v1.0.1.
type town struct {
	*attesttest.Web
	site      *Site
	forge     *gittest.Fixture
	state, by string
}

func put(t *testing.T, f *gittest.Fixture, files map[string]string, msg string) string {
	t.Helper()
	for p, c := range files {
		full := filepath.Join(f.Dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, f, "add", "--", p)
	}
	git(t, f, "commit", "-q", "-m", msg)
	return git(t, f, "rev-parse", "HEAD")
}

func git(t *testing.T, f *gittest.Fixture, args ...string) string {
	t.Helper()
	out, err := f.Git(args...)
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(out)
}

func newTown(t *testing.T, change func(files, record map[string]string)) *town {
	t.Helper()
	files := map[string]string{
		RulesPath: testRules, "stamp": "1.0.2\n", "image": "old\n", "copy.sh": "echo v1.0.0\n", "measure": "set\n", "other": "1\n",
		"pins":              "assay v1.0.0\ntool-linux v1.0.0 " + attesttest.Hex("1") + "\ntool-darwin v1.0.0 " + attesttest.Hex("2") + "\n",
		"reports/2026-1.md": "old report\n",
	}
	record := map[string]string{"reports/x-" + source[:12] + ".md": "VERDICT: PASS\n## Results\nall good\n", "runs/last/1": "one\n"}
	if change != nil {
		change(files, record)
	}
	tw := &town{Web: attesttest.Publish(t, attesttest.Release{Tag: "v1.0.1"}), forge: gittest.NewFixture(t), state: "success", by: "gate"}
	git(t, tw.forge, "branch", "-M", "main")
	put(t, tw.forge, files, "base")
	git(t, tw.forge, "checkout", "-q", "-b", "smoke/"+source[:12])
	put(t, tw.forge, record, "record")
	git(t, tw.forge, "checkout", "-q", "main")

	clone := gittest.NewFixture(t)
	r, err := gitcore.Open(clone.Dir)
	if err != nil {
		t.Fatal(err)
	}
	tw.site = &Site{Repo: r, Main: "main", Get: tw.Get, Root: tw.Root,
		Fetch:  func(specs ...string) error { return r.Fetch(gitcore.FetchOpts{URL: tw.forge.Dir, RefSpecs: specs}) },
		Status: func(_, context string) (string, string, error) { return tw.state, tw.by, nil }}
	return tw
}

func (tw *town) release(t *testing.T) Release {
	t.Helper()
	rel, err := Latest(tw.Get, tw.Root)
	if err != nil {
		t.Fatal(err)
	}
	return rel
}

// open puts a commit of the clone on the forge as the head of pull request 5.
func (tw *town) open(t *testing.T, commit string) {
	t.Helper()
	if err := tw.site.Repo.Push(gitcore.PushOpts{URL: tw.forge.Dir, RefSpecs: []string{commit + ":refs/pull/5/head", commit + ":refs/heads/" + Branch}, Force: true}); err != nil {
		t.Fatal(err)
	}
}

func TestMakeThenCheck(t *testing.T) {
	tw := newTown(t, nil)
	rel := tw.release(t)
	c, err := tw.site.Make(rel, "")
	if err != nil {
		t.Fatal(err)
	}
	recordAt := git(t, tw.forge, "rev-parse", "smoke/"+source[:12])
	for p, want := range map[string]string{
		"pins":              "assay v1.0.1\ntool-linux v1.0.1 " + attesttest.Hex("tool-linuxv1.0.1") + "\ntool-darwin v1.0.1 " + attesttest.Hex("tool-darwinv1.0.1") + "\n# v1.0.0 to v1.0.1, run 4711\n",
		"image":             "ghcr.io/medici-finance/runner:v1.0.1@sha256:" + attesttest.Hex("runnerv1.0.1") + " sha256:" + attesttest.Hex("runnerv1.0.1") + "\n",
		"copy.sh":           "echo v1.0.1\n",
		"notes/v1.0.1.md":   source + " " + rel.Time.Format("2006-01-02") + "\n",
		"runs/last/1":       "one\n",
		"reports/v1-0-1.md": "PASS " + c.Commits[0] + " x-" + source[:12] + ".md\n## Results\nall good\n",
		"other":             "1\n",
	} {
		if got, err := tw.site.Repo.FileAt(c.Head, p); err != nil || got != want {
			t.Errorf("%s is %q, %v; want %q", p, got, err, want)
		}
	}
	if _, err := tw.site.Repo.FileAt(c.Head, "reports/2026-1.md"); err == nil {
		t.Error("the old report is still there")
	}
	if c.Title != "Pin v1.0.1" || c.Body != "From v1.0.0 to v1.0.1, checksums "+rel.SumsSHA+", record "+recordAt+".\n" || c.Old != "v1.0.0" {
		t.Errorf("title %q, body %q, old %q", c.Title, c.Body, c.Old)
	}
	tw.open(t, c.Head)

	if _, err := tw.site.Check(5, c.Head); err != nil {
		t.Fatalf("its own work: %v", err)
	}
	// Somebody pushed meanwhile: the right commit is not the one that would be merged.
	git(t, tw.forge, "update-ref", "refs/pull/5/head", "main")
	if _, err := tw.site.Check(5, c.Head); !errors.Is(err, ErrDiffers) {
		t.Errorf("when the pull request is at another commit: %v", err)
	}
	tw.open(t, c.Head)
	// main goes on, but not where the change lies: the pull request stays as it is.
	put(t, tw.forge, map[string]string{"other": "2\n"}, "other")
	if _, err := tw.site.Check(5, c.Head); err != nil {
		t.Errorf("after an unrelated change: %v", err)
	}
	if again, err := tw.site.Make(rel, c.Head); err != nil || again.Head != c.Head {
		t.Errorf("made again needlessly: %v, %v", again.Head, err)
	}
	// What could not be read is no answer: the pull request is not made again for it.
	fetch, get, state := tw.site.Fetch, tw.site.Get, tw.site.Status
	for name, spoil := range map[string]func(){
		"the branch": func() {
			tw.site.Fetch = func(specs ...string) error {
				if strings.Contains(specs[0], Branch) {
					return errors.New("no answer")
				}
				return fetch(specs...)
			}
		},
		"a file of the release": func() {
			tw.site.Get = func(string) ([]byte, error) { return nil, errors.New("no answer") }
		},
		"the status of the record": func() {
			tw.site.Status = func(_, _ string) (string, string, error) { return "", "", errors.New("no answer") }
		},
	} {
		spoil()
		if got, err := tw.site.Make(rel, c.Head); !errors.Is(err, ErrUnread) || got.Head != "" {
			t.Errorf("without %s: %v, %v", name, got.Head, err)
		}
		tw.site.Fetch, tw.site.Get, tw.site.Status = fetch, get, state
	}
	// A history of its own is an answer: not this one.
	alone := git(t, tw.forge, "commit-tree", "-m", "alone", "main^{tree}")
	git(t, tw.forge, "update-ref", "refs/heads/"+Branch, alone)
	if got, err := tw.site.Make(rel, alone); err != nil || got.Head == "" || got.Head == alone {
		t.Errorf("with a history of its own: %v, %v", got.Head, err)
	}
	git(t, tw.forge, "update-ref", "refs/heads/"+Branch, "main")
	if got, err := tw.site.Make(rel, c.Head); !errors.Is(err, ErrUnread) || got.Head != "" {
		t.Errorf("when the branch has moved: %v, %v", got.Head, err)
	}
	tw.open(t, c.Head)
	// main changes a file that the change touches: it is made again.
	put(t, tw.forge, map[string]string{"copy.sh": "echo other\n"}, "copy")
	if _, err := tw.site.Check(5, c.Head); !errors.Is(err, ErrDiffers) || !strings.Contains(err.Error(), "copy.sh has changed on main") {
		t.Errorf("after a change to the same file: %v", err)
	}
	again, err := tw.site.Make(rel, c.Head)
	if err != nil || again.Head == c.Head {
		t.Fatalf("not made again: %v, %v", again.Head, err)
	}
	tw.open(t, again.Head)
	if _, err := tw.site.Check(5, again.Head); err != nil {
		t.Errorf("the new one: %v", err)
	}
	if _, err := tw.site.Check(5, c.Head); !errors.Is(err, ErrDiffers) {
		t.Errorf("the old head, when the pull request has moved on: %v", err)
	}
	// A new report that main got meanwhile would survive the change: made again too.
	put(t, tw.forge, map[string]string{"reports/2026-2.md": "x\n"}, "report")
	if _, err := tw.site.Check(5, again.Head); !errors.Is(err, ErrDiffers) || !strings.Contains(err.Error(), "other files match") {
		t.Errorf("after a new file that the change would delete: %v", err)
	}
	// Once it is merged there is nothing left to do.
	git(t, tw.forge, "merge", "-q", "--no-ff", "-m", "merge", Branch)
	if got, err := tw.site.Make(rel, ""); !errors.Is(err, ErrDone) || got.Author != c.Author {
		t.Errorf("after the merge: %v", err)
	}
}

// What stands in the old file is text, also when it looks like a value or a group.
func TestMakeKeepsBracesOfTheOldFile(t *testing.T) {
	tw := newTown(t, func(files, _ map[string]string) {
		files["pins"] += "note v1.0.0 {new} {password} $1 ${1}\n"
		files[RulesPath] = strings.Replace(testRules, "        append:", "          - {find: '(?m)^note {old} (.*)$', with: 'note {new} ${1} $$1 {sha256:tool-linux}', count: 1}\n        append:", 1)
	})
	c, err := tw.site.Make(tw.release(t), "")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := tw.site.Repo.FileAt(c.Head, "pins"); err != nil || !strings.Contains(got, "\nnote v1.0.1 {new} {password} $1 ${1} $1 "+attesttest.Hex("tool-linuxv1.0.1")+"\n") {
		t.Errorf("%q, %v", got, err)
	}
}

// Whatever somebody changes in the pull request, Check notices.
func TestCheckRefusesEveryChange(t *testing.T) {
	type edit func(t *testing.T, tw *town)
	add := func(files map[string]string) edit {
		return func(t *testing.T, tw *town) { put(t, tw.forge, files, "report of v1.0.1") }
	}
	run := func(args ...string) edit {
		return func(t *testing.T, tw *town) { git(t, tw.forge, args...) }
	}
	for name, e := range map[string]edit{
		"one more file":       add(map[string]string{"evil.sh": "x\n"}),
		"another digest":      add(map[string]string{"image": "ghcr.io/medici-finance/runner:v1.0.1@sha256:" + attesttest.Hex("evil") + "\n"}),
		"other rules":         add(map[string]string{RulesPath: strings.Replace(testRules, "count: 2", "count: 3", 1)}),
		"another message":     run("commit", "-q", "--amend", "-m", "other"),
		"another author":      run("commit", "-q", "--amend", "--no-edit", "--author", "a <a@example.test>"),
		"an empty commit":     run("commit", "-q", "--allow-empty", "-m", "x"),
		"main merged into it": run("merge", "-q", "--no-ff", "-m", "m", "newer"),
		"an executable bit": func(t *testing.T, tw *town) {
			git(t, tw.forge, "update-index", "--chmod=+x", "copy.sh")
			git(t, tw.forge, "commit", "-q", "-m", "x")
		},
	} {
		t.Run(name, func(t *testing.T) {
			tw := newTown(t, nil)
			c, err := tw.site.Make(tw.release(t), "")
			if err != nil {
				t.Fatal(err)
			}
			tw.open(t, c.Head)
			put(t, tw.forge, map[string]string{"other": "2\n"}, "other")
			git(t, tw.forge, "branch", "newer")
			git(t, tw.forge, "checkout", "-q", "-f", Branch)
			e(t, tw)
			head := git(t, tw.forge, "rev-parse", "HEAD")
			git(t, tw.forge, "update-ref", "refs/pull/5/head", head)
			if head == c.Head {
				t.Fatal("the case changes nothing")
			}
			if _, err := tw.site.Check(5, head); !errors.Is(err, ErrDiffers) {
				t.Errorf("got %v", err)
			}
		})
	}
	t.Run("a release that is not the latest any more", func(t *testing.T) {
		tw := newTown(t, nil)
		c, err := tw.site.Make(tw.release(t), "")
		if err != nil {
			t.Fatal(err)
		}
		tw.open(t, c.Head)
		tw.Web = attesttest.Publish(t, attesttest.Release{Tag: "v1.0.2"})
		tw.site.Get, tw.site.Root = tw.Get, tw.Root
		if _, err := tw.site.Check(5, c.Head); err == nil {
			t.Error("it was still taken")
		}
	})
}

func TestMakeRefuses(t *testing.T) {
	type change = func(files, record map[string]string)
	rules := func(old, new string) change {
		return func(files, _ map[string]string) {
			if !strings.Contains(testRules, old) {
				panic(old)
			}
			files[RulesPath] = strings.Replace(testRules, old, new, 1)
		}
	}
	file := func(p, c string) change {
		return func(files, _ map[string]string) { files[p] = c }
	}
	inRecord := func(p, c string) change {
		return func(_, record map[string]string) { record[p] = c }
	}
	report := "reports/x-" + source[:12] + ".md"
	for name, c := range map[string]struct {
		change change
		spoil  func(*town)
		want   string
		is     error
	}{
		"not stamped yet":          {change: file("stamp", "1.0.1\n"), is: ErrNotYet, want: "stamp"},
		"a newer pin":              {change: file("pins", "assay v1.0.10\n"), is: ErrDone},
		"no pin":                   {change: file("pins", "nothing\n"), want: "nowhere instead of once"},
		"two pins":                 {change: file("pins", "assay v1.0.0\nassay v1.0.0\n"), want: "more than once"},
		"one line fewer":           {change: file("pins", "assay v1.0.0\ntool-linux v1.0.0 "+attesttest.Hex("1")+"\n"), want: "stands there 1 times instead of 2"},
		"an unknown asset":         {change: file("pins", "assay v1.0.0\ntool-linux v1.0.0 "+attesttest.Hex("1")+"\ntool-plan9 v1.0.0 "+attesttest.Hex("2")+"\n"), want: `has no asset "tool-plan9"`},
		"a new file that is there": {change: file("notes/v1.0.1.md", "x\n"), want: "is there already"},
		"no record": {spoil: func(tw *town) {
			if _, err := tw.forge.Git("branch", "-D", "smoke/"+source[:12]); err != nil {
				panic(err)
			}
		}, is: ErrNotYet, want: "no branch smoke/"},
		"nobody vouches":           {spoil: func(tw *town) { tw.state, tw.by = "", "" }, want: `not success from "gate"`},
		"the smoke test failed":    {spoil: func(tw *town) { tw.state = "failure" }, want: `not success from "gate"`},
		"somebody else vouches":    {spoil: func(tw *town) { tw.by = "desk" }, want: `from "desk"`},
		"a report that fails":      {change: inRecord(report, "VERDICT: FAIL\n## Results\n"), want: "nowhere instead of once"},
		"a first measurement":      {change: inRecord(report, "VERDICT: PASS\n## Results\nno baseline\n"), want: "which needs a person"},
		"another set was measured": {change: inRecord("measure", "other\n"), want: "measure has changed since"},
		"two reports":              {change: inRecord("reports/y-"+source[:12]+".md", "x\n"), want: "2 files match"},
		"an unknown key":           {change: rules("schema:", "shell: x\nschema:"), want: "not found in type"},
		"another schema":           {change: rules("assay-repin-v1", "assay-repin-v2"), want: "schema is"},
		"no count":                 {change: rules(", count: 2", ""), want: "needs its count"},
		"two kinds in one":         {change: rules(`write: "`, `new: "x", write: "`), want: "exactly one kind"},
		"an unknown value":         {change: rules("{commit} {date}", "{password}"), want: "no such value"},
		"a way out of the tree":    {change: rules("notes/{new}.md", "../{new}.md"), want: "../v1.0.1.md"},
		"into .git":                {change: rules("notes/{new}.md", ".git/{new}"), want: ".git/v1.0.1"},
		"nobody to vouch":          {change: rules("  by: gate\n", ""), want: "record needs"},
		"a folder for a file":      {change: func(files, _ map[string]string) { delete(files, "pins"); files["pins/x"] = "x\n" }, want: "is not a file"},
		"no rules":                 {change: func(files, _ map[string]string) { delete(files, RulesPath) }, want: RulesPath},
	} {
		t.Run(name, func(t *testing.T) {
			tw := newTown(t, c.change)
			if c.spoil != nil {
				c.spoil(tw)
			}
			got, err := tw.site.Make(tw.release(t), "")
			if err == nil || !strings.Contains(err.Error(), c.want) || c.is != nil && !errors.Is(err, c.is) || got.Head != "" {
				t.Errorf("got %q, %v; want %q (%v)", got.Head, err, c.want, c.is)
			}
			if c.is == nil && (errors.Is(err, ErrNotYet) || errors.Is(err, ErrDone) || errors.Is(err, ErrUnread)) {
				t.Errorf("%v reads like patience, and it needs a person", err)
			}
		})
	}
}

// Every kind of edit is refused for the rules file: when the rules are read, or, when a value gives the
// path, when the change is made.
func TestNoRuleChangesTheRules(t *testing.T) {
	const pins = "      - path: pins\n"
	record := "reports/x-" + source[:12] + ".md"
	for name, kind := range map[string]string{
		"replace": "replace: [{find: '\\Aschema', with: 'other', count: 1}]",
		"append":  `append: "# more\n"`,
		"write":   `write: "schema: x\n"`,
		"mirror":  "mirror: copy.sh",
		"record":  "record: " + record,
		"delete":  "delete: true",
		"new":     `new: "x\n"`,
	} {
		for _, p := range []string{".assay-repin.yaml", "./x/../.assay-repin.yaml", ".assay-*.yaml", "{record:where}.yaml", "{record:where}.y*ml"} {
			if strings.Contains(p, "*") && name != "delete" {
				continue
			}
			rules := strings.Replace(testRules, pins, "      - {path: '"+p+"', "+kind+"}\n"+pins, 1)
			rules = strings.Replace(rules, "take: {", `take: {where: '(?m)^WHERE: (\S+)$', `, 1)
			_, early := ParseRules([]byte(rules))
			if value := strings.Contains(p, "{"); (early == nil) != value || !value && !strings.Contains(early.Error(), "changed by a person only") {
				t.Errorf("%s of %s: the reader of the rules says %v", name, p, early)
			}
			tw := newTown(t, func(files, inRecord map[string]string) {
				files[RulesPath] = rules
				inRecord[record] = "WHERE: .assay-repin\nVERDICT: PASS\n## Results\nall good\n"
			})
			want := "changed by a person only"
			if name == "new" && early == nil {
				want = "is there already"
			}
			if c, err := tw.site.Make(tw.release(t), ""); err == nil || !strings.Contains(err.Error(), want) || c.Head != "" {
				t.Errorf("%s of %s: made %q, %v", name, p, c.Head, err)
			}
		}
	}
}

// This repository's own rules must fit its own files at every commit. Else the pairing after
// the next release would fail.
func TestOwnRulesFit(t *testing.T) {
	read := func(p string) string {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	rules, err := ParseRules([]byte(read(RulesPath)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{RulesPath: read(RulesPath), rules.Pinned.Path: read(rules.Pinned.Path)}
	for _, c := range rules.Commits {
		for _, e := range c.Edits {
			if e.New == "" {
				files[e.Path] = read(e.Path)
			}
		}
	}
	pinned := regexp.MustCompile(rules.Pinned.Find).FindStringSubmatch(files[rules.Pinned.Path])
	if pinned == nil {
		t.Fatal("no pin")
	}
	next := "v" + nextVersion(pinned[1])
	images, assets := map[string]string{}, []string{}
	all := strings.Join(slices.Collect(maps.Values(files)), "\n")
	for _, m := range regexp.MustCompile(`ghcr\.io/medici-finance/((?:assay/)?([a-z-]+)):v`).FindAllStringSubmatch(all, -1) {
		images[m[2]] = "ghcr.io/medici-finance/" + m[1] + ":" + next + "@sha256:" + attesttest.Hex(m[2])
	}
	for _, m := range regexp.MustCompile(`(?m)^    [a-z0-9-]+: +(\S+) +v\S+ +[0-9a-f]{64}$`).FindAllStringSubmatch(files[rules.Pinned.Path], -1) {
		assets = append(assets, m[1])
	}
	w := attesttest.Publish(t, attesttest.Release{Tag: next, Images: images, Assets: assets})
	rel, err := Latest(w.Get, w.Root)
	if err != nil {
		t.Fatal(err)
	}
	files["plugins/assay/.claude-plugin/plugin.json"] = `{"version": "` + nextVersion(next) + `"}`
	f := gittest.NewFixture(t)
	base := put(t, f, files, "base")
	repo, err := gitcore.Open(f.Dir)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Build(Input{Repo: repo, Base: base, Release: rel})
	if err != nil {
		t.Fatalf("%s does not fit the files of this commit any more: %v", RulesPath, err)
	}
	for p := range files {
		if p == RulesPath {
			continue
		}
		if text, err := repo.FileAt(c.Head, p); err != nil || strings.Contains(text, pinned[1]) {
			t.Errorf("%s still names %s (%v)", p, pinned[1], err)
		}
	}
}
