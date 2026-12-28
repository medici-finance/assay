package main

// recordedrulingreal_test.go — #9820. The decision gate told statusgen which brief a recorded
// ruling must rule on by the brief's PATH, a form statusgen does not take, and the stand-in for
// statusgen in recordedruling_test.go could not notice. These tests run the statusgen of this
// tree. Only the forge is canned: statusgen starts `deskread` from its own install folder, so a
// script of that name beside the built binary answers for it.

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitquiet/goquiet"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// rgIssue is a decision issue: whose brief it is marked for, and the ruling comment on it.
func rgIssue(number, marked, comment, said string) string {
	return `{"repo":"` + rgRepo + `","number":` + number + `,"issue":{"state":"open","body":"<!-- decision-gate: ` + marked + ` -->"},` +
		`"trust":{"bodyHistoryKnown":true},"labelEvents":{"complete":true,"events":[]},` +
		`"comments":[{"authorLogin":"ada","authorId":2001,"authorType":"User","createdAt":"2026-09-30T10:00:00Z",` +
		`"updatedAt":"2026-09-30T10:00:00Z","body":"` + said + `","databaseId":` + comment + `}]}`
}

const rgRepo = "example-org/tracker"

const rgRepos = "schema: graph-repos-v1\ncell: example\nrepos:\n  tracker: {cell: example, repo: " + rgRepo + "}\n"

// rgLink links the ruling comment on issue.
func rgLink(issue, comment string) string {
	return "https://github.com/" + rgRepo + "/issues/" + issue + "#issuecomment-" + comment
}

// rgBrief is a human-gated brief that cites design and records the ruling at link, and whose
// Ruling line links DR-example-rec.
func rgBrief(num, design, issue, link string) string {
	return `---
schema: brief-v2
brief: example/` + num + `
title: Part ` + num + `
authored: 2026-09-01
wave: 1
effort: S
gate: human
gate-why: "it may hurt"
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
risk-why: nothing here can hurt
exec-tier: any
value: med
issues: []
depends: []
unblocks: []
outcome: none
sources: ["spec.md"]
design: ` + design + `
decision-issue: ` + issue + `
ruling: "` + link + `"
checks:
  - {id: c1, class: ci, run: "true", expect: [{kind: exit, value: "0"}]}
---
# Part ` + num + `

` + rrGoodLine + "\n"
}

func rgReadme(stream string) string {
	return "---\nstream: " + stream + "\ntitle: Example\nserves: tracker\nstatus: active\npriority: P1\nrepo: " + rgRepo +
		"\nboard: generated\n---\n# Example\n\n<!-- statusgen:briefs:begin -->\n<!-- statusgen:briefs:end -->\n"
}

func rgRecord(id, link string) string {
	return "---\nid: " + id + "\ndate: \"2026-09-30\"\ntitle: One\nconsequence: minor\ndecided-by: \"human:alex\"\nruling: \"" + link +
		"\"\nalternatives: [\"none\"]\naccepted: [\"it stays\"]\n---\n\nText.\n"
}

// buildStatusgen builds this tree's statusgen into a folder of its own, with the canned forge
// beside it. Call it before stub.install, which moves HOME.
func buildStatusgen(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the canned forge is a POSIX script")
	}
	bin := filepath.Join(t.TempDir(), statusgenBinary)
	build := exec.Command("go", "build", "-o", bin, "github.com/medici-finance/assay/statusgen")
	if out, err := goquiet.Cmd(build).CombinedOutput(); err != nil {
		t.Fatalf("build statusgen: %v %s", err, out)
	}
	// It answers for the issues it is asked about and no other, as the real one does.
	files := map[string]string{
		"41": rgIssue("41", "example/01", "401", "example/01, DR-example-rec: option 1."),
		"43": strings.ReplaceAll(rgIssue("43", "example/01", "403", `example/01, DR-example-rec: option 1.\nRuling-Subject: tracker:example:01@1 card=none`),
			"2026-09-30", "2026-12-02"),
		"42": rgIssue("42", "example/03", "402", "example/01: option 1."),
		"deskread": `#!/bin/sh
[ "$2" = --issue ] || { echo "could-not-check: the canned forge does not answer $1 $2" >&2; exit 6; }
printf '{"schema":1,"items":['
sep=
for a; do
	case "$a" in *"#"*) printf '%s' "$sep"; cat "$(dirname "$0")/${a##*#}"; sep=, ;; esac
done
printf ']}'
`}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(filepath.Dir(bin), name), []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

// realGate dispatches brief (a file name in the stream example, or a path from the root) over a checkout that holds files
// besides the usual ones, with the real statusgen at the decision gate. A text of the form
// "link:<target>" makes a symbolic link.
func realGate(t *testing.T, bin, brief string, files map[string]string) (int, string, *stub) {
	t.Helper()
	// A dispatch runs on a desk, not in a forge's job. In a job statusgen refuses unless every forge
	// read answers, reads its roster from elsewhere, and judges the job's own change too.
	for _, job := range []string{"GITHUB_ACTIONS", "GITHUB_EVENT_NAME", "CI_MERGE_REQUEST_IID"} {
		t.Setenv(job, "")
	}
	s := &stub{}
	_, root := s.install(t)
	plantScripts(t, root)
	all := map[string]string{
		"docs/streams/graph-repos.yaml":                rgRepos,
		"docs/streams/example/README.md":               rgReadme("example"),
		"docs/streams/example/records/01/import.jsonl": "",
		rrBriefRel:  rgBrief("01", "DR-example-rec", "41", rgLink("41", "401")),
		rrRecordRel: rgRecord("DR-example-rec", rgLink("41", "401")),
	}
	for name, text := range files {
		all[name] = text
	}
	for name, text := range all {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if target, ok := strings.CutPrefix(text, "link:"); ok {
			if err := os.Symlink(target, p); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	crossDispatchGit(t, root, "init", "-q", "-b", "main")
	crossDispatchGit(t, root, "remote", "add", "origin", "https://github.com/"+rgRepo+".git")
	crossDispatchGit(t, root, "add", ".")
	crossDispatchGit(t, root, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "fixture")
	crossDispatchGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")

	s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
	stubbed := execCommand // stub.install restores the original
	execCommand = func(name string, args ...string) *exec.Cmd {
		if name != bin {
			return stubbed(name, args...)
		}
		s.calls = append(s.calls, append([]string{name}, args...))
		return exec.Command(name, args...)
	}
	lookPath = func(name string) (string, error) {
		if name == statusgenBinary {
			return bin, nil
		}
		return "", exec.ErrNotFound
	}
	if !strings.Contains(brief, "/") {
		brief = "docs/streams/example/" + brief
	}
	rc, stderr := runCapturingStderr(t, []string{"item-1", "--root", root, "--repo", allowedRepo, "--gate-human",
		"--brief", brief, "--prompt-file", filepath.Join(t.TempDir(), "p.md")})
	return rc, stderr, s
}

// The real statusgen passes a brief with its own corroborated ruling, and refuses one that rests
// on a ruling made for another brief, however it is borrowed.
// regression: #9820
func TestRecordedRulingReal(t *testing.T) {
	bin := buildStatusgen(t)
	const two = "docs/streams/example/brief-02-other.md"
	for name, c := range map[string]struct {
		brief string
		files map[string]string
		rc    int
		says  string
	}{
		"own-ruling": {brief: "brief-01-example.md", rc: deskkit.ExitOK},
		"another-design": {
			brief: "brief-02-other.md",
			files: map[string]string{
				two: rgBrief("02", "DR-example-two", "41", rgLink("41", "401")),
				"docs/streams/decisions/DR-example-two.md": rgRecord("DR-example-two", rgLink("41", "401")),
			},
			rc: deskkit.ExitRefused, says: "example/02 does not name it as its design",
		},
		"another-issue": {
			brief: "brief-02-other.md",
			files: map[string]string{two: rgBrief("02", "DR-example-rec", "41", rgLink("41", "401"))},
			rc:    deskkit.ExitRefused, says: "not marked as the decision issue of this brief",
		},
		"another-comment": {
			brief: "brief-03-third.md",
			files: map[string]string{"docs/streams/example/brief-03-third.md": rgBrief("03", "DR-example-rec", "42", rgLink("42", "402"))},
			rc:    deskkit.ExitRefused, says: "the ruling comment does not name this brief",
		},
		"another-number": { // frontmatter that claims the ruled brief's id
			brief: "brief-02-other.md",
			files: map[string]string{two: rgBrief("01", "DR-example-two", "41", rgLink("41", "401"))},
			rc:    deskkit.ExitRefused, says: "its place makes it example/02, but its frontmatter says `brief: example/01`",
		},
		"another-record": { // its own id, and a Ruling line that links a record it does not name
			brief: "brief-02-other.md",
			files: map[string]string{two: rgBrief("02", "DR-example-two", "41", rgLink("41", "401"))},
			rc:    deskkit.ExitRefused, says: "example/02 does not name it as its design",
		},
		"shared-number": { // a second file with the ruled brief's number
			brief: "brief-01-second.md",
			files: map[string]string{"docs/streams/example/brief-01-second.md": rgBrief("01", "DR-example-two", "41", rgLink("41", "401"))},
			rc:    deskkit.ExitRefused, says: "Nothing was claimed",
		},
	} {
		t.Run(name, func(t *testing.T) {
			rc, stderr, s := realGate(t, bin, c.brief, c.files)
			if rc != c.rc || !strings.Contains(stderr, c.says) {
				t.Fatalf("rc = %d, want %d saying %q:\n%s", rc, c.rc, c.says, stderr)
			}
			if s.ran("decision-issue.sh") {
				t.Fatalf("the gate fell back to the decision script: %v", s.calls)
			}
			if c.rc == deskkit.ExitOK && !s.ran("--corroborate") {
				t.Fatalf("the ruling was not corroborated: %v", s.calls)
			}
		})
	}
}

// The brief that is dispatched must be the one its id names, by its number, its place and its
// frontmatter alike. Each case runs on a ruling from before the subject line and on one that has it.
// regression: #9820
func TestRecordedRulingOwnID(t *testing.T) {
	bin := buildStatusgen(t)
	for form, link := range map[string]string{"plain": rgLink("41", "401"), "subject": rgLink("43", "403")} {
		issue := link[strings.LastIndex(link, "/")+1 : strings.Index(link, "#")]
		text := func(id string) string {
			b := strings.Replace(rgBrief("01", "DR-example-rec", issue, link), "brief: example/01\n", "brief: "+id+"\nversion: 1\n", 1)
			return b + "\nText of " + id + ".\n"
		}
		ruled := map[string]string{rrBriefRel: text("example/01"), rrRecordRel: rgRecord("DR-example-rec", link)}
		for name, c := range map[string]struct {
			at, text, says string // no says: the gate passes
		}{
			"own-id":       {at: rrBriefRel, text: text("example/01")},
			"repo-id":      {at: rrBriefRel, text: text("tracker:example:01")},
			"long-number":  {at: "docs/streams/example/brief-001-other.md", text: text("example/001") + "Other.\n", says: "also the id of"},
			"next-number":  {at: "docs/streams/example/brief-02-other.md", text: text("example/01") + "Other.\n", says: "its frontmatter says"},
			"next-stream":  {at: "docs/streams/second/brief-07-x.md", text: text("example/01") + "Other.\n", says: "its frontmatter says"},
			"link":         {at: "docs/streams/example/brief-02-link.md", text: "link:brief-01-example.md", says: "not a regular file"},
			"spaced-name":  {at: "docs/streams/ example/brief-01-example.md", text: text("example/01") + "Other.\n", says: "not the name of a stream"},
			"colon-name":   {at: "docs/streams/tracker:example/brief-01-example.md", text: text("example/01") + "Other.\n", says: "not the name of a stream"},
			"colons-name":  {at: "docs/streams/example:tracker:example/brief-01-example.md", text: text("example/01") + "Other.\n", says: "not the name of a stream"},
			"inner-tree":   {at: "docs/streams/example/docs/streams/example/brief-01-x.md", text: text("example/01") + "Other.\n", says: "neither --root nor the root of a checkout"},
			"spaced-match": {at: "docs/streams/ example/brief-01-example.md", text: text(`" example/01"`), says: "not the name of a stream"},
		} {
			t.Run(form+"/"+name, func(t *testing.T) {
				files := maps.Clone(ruled)
				files["docs/streams/second/README.md"] = rgReadme("second")
				const inner = "docs/streams/example/docs/streams/"
				files[inner+"decisions/DR-example-rec.md"] = files[rrRecordRel]
				files[inner+"example/README.md"], files[inner+"graph-repos.yaml"] = rgReadme("example"), rgRepos
				files[c.at] = c.text
				rc, stderr, s := realGate(t, bin, c.at, files)
				if c.says == "" {
					if rc != deskkit.ExitOK || !s.ran("--corroborate") {
						t.Fatalf("rc = %d, want a corroborated pass:\n%s", rc, stderr)
					}
					return
				}
				if rc != deskkit.ExitRefused || !strings.Contains(stderr, c.says) {
					t.Fatalf("rc = %d, want a refusal saying %q:\n%s", rc, c.says, stderr)
				}
			})
		}
	}
}
