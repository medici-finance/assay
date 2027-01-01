package wiring

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Each job of the staged board and sign-off workflows, run from its first step to its last with the
// real statusgen, a bare origin and a forge that answers, refuses or runs dry. A job may only end
// well when it could read what it asked for: one whose every answer is "could not check" must be red.

// toolPackage is where the released command is built from.
const toolPackage = "."

const (
	jobRepo   = "acme/app"
	jobRoster = "reviewer=judge:13,verifier=checker:22,worker=worker:11,board-writer=board:33"

	// What github.token is in a job that may write something. deskread must never get it.
	writingJobToken = "JOB-WRITE-SENTINEL"
)

// boardForge is what the forge stand-in knows, kept in a file.
type boardForge struct {
	Log    string
	Down   string   // the kind of read that is refused; "every" for all, "records" for those that answer several kinds, "limit" for no answer about anything, "cut off" for no answer about the last item of each read
	May    []string // what the job's own token was given
	Day    string   // when all of it happened
	Merged map[int]string
	Bodies map[int]string
	Scopes []string // what the App token that was minted last may write
	Cards  []card
	Said   []string // comments, as "<login>: <text>"
}

type card struct {
	Number      int
	Title, Body string
	Author      account
	Labels      []string
	State       string
	Events      []cardEvent
}

type cardEvent struct {
	Kind      string  `json:"kind"`
	Actor     account `json:"actor"`
	CreatedAt string  `json:"createdAt"`
	Reason    string  `json:"reason"`
	Via       string  `json:"via"`
}

type account struct {
	Login string `json:"login"`
	ID    int    `json:"id"`
	Type  string `json:"type"`
}

func app(login string, id int) account { return account{login + "[bot]", id, "Bot"} }

// forgeFile names that file; a test binary that finds it set is the forge stand-in.
const forgeFile = "ASSAY_TEST_BOARD_FORGE"

// downNow sets Down for the reads of one step only.
const downNow = "ASSAY_TEST_BOARD_DOWN"

// limitTitle opens the annotation about a used-up limit.
const limitTitle = "\n::error title=could-not-check, the read limit is used up::"

func readForge(path string) (f boardForge, err error) {
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, &f)
	}
	return f, err
}

func writeForge(path string, f boardForge) error {
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

// answerAsForge speaks for deskread, as strict about its token as the real one, and for gh.
func answerAsForge(args []string) int {
	path := os.Getenv(forgeFile)
	f, err := readForge(path)
	refuse := func(why any) int { fmt.Fprintln(os.Stderr, args[0]+": refused:", why); return 5 }
	if err != nil {
		return refuse(err)
	}
	if args[0] == "gh" {
		if err = f.gh(args[1:]); err == nil {
			err = writeForge(path, f)
		}
		if err != nil {
			return refuse(err)
		}
		return 0
	}
	config, _ := exec.Command("git", "config", "--get-regexp", ".").Output()
	switch seen := strings.Join(os.Environ(), "\n") + string(config); {
	case strings.Contains(seen, writeTokenSentinel), strings.Contains(seen, writingJobToken):
		return refuse("a token that can write is in reach")
	case os.Getenv("DESKREAD_CI_WORKFLOW_TOKEN") != readTokenSentinel || !slices.Contains(args, "--ci-workflow-token"):
		return refuse("no token of the job")
	}
	f.Down = cmp.Or(os.Getenv(downNow), f.Down)
	return f.deskread(args[1:], refuse)
}

// gh acts as whoever holds the token in GH_TOKEN.
func (f *boardForge) gh(args []string) error {
	who := account{}
	switch os.Getenv("GH_TOKEN") {
	case writeTokenSentinel:
		if slices.Contains(f.Scopes, "issues") {
			who = app("board", 33)
		}
	case writingJobToken:
		who = app("github-actions", 41898282)
	}
	value := func(flag string) string {
		if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
			return args[i+1]
		}
		return ""
	}
	verb := strings.Join(args[:min(2, len(args))], " ")
	if verb == "pr view" {
		fmt.Println("main")
		return nil
	}
	if who.ID == 0 {
		return fmt.Errorf("%s: HTTP 403: this token may not write issues", verb)
	}
	text := ""
	if at := value("--body-file"); at != "" {
		raw, err := os.ReadFile(at)
		if err != nil {
			return err
		}
		text = string(raw)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	switch verb {
	case "issue create":
		f.Cards = append(f.Cards, card{Number: 100 + len(f.Cards), Title: value("--title"), Body: text, Author: who,
			Labels: strings.Split(value("--label"), ","), State: "open"})
	case "issue reopen":
		for i := range f.Cards {
			if c := &f.Cards[i]; strconv.Itoa(c.Number) == args[2] {
				c.State, c.Events = "open", append(c.Events, cardEvent{Kind: "reopened", Actor: who, CreatedAt: now})
			}
		}
	case "issue comment":
		f.Said = append(f.Said, who.Login+": "+cmp.Or(text, value("--body")))
	default:
		return fmt.Errorf("gh %q: not expected", args)
	}
	return nil
}

// jobRecords are the reads that answer several kinds at once.
var jobRecords = map[string][]string{
	"issue-record":  {"issue", "comments", "issue-states", "trust", "label-events"},
	"change-record": {"change", "comments", "reviews", "change-trust"},
}

func (f *boardForge) deskread(args []string, refuse func(any) int) int {
	kind := args[0]
	log, err := os.OpenFile(f.Log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		_, err = fmt.Fprintln(log, kind)
		err = errors.Join(err, log.Close())
	}
	if err != nil {
		return refuse(err)
	}
	if f.Down == kind || f.Down == "every" || f.Down == "records" && jobRecords[kind] != nil {
		return refuse("the " + kind + " kind is not served here")
	}
	needs := []string{"issues"}
	switch {
	case kind == "commit": // the commit, and the pull requests that hold it
		needs = []string{"contents", "pull-requests"}
	case strings.HasPrefix(kind, "change") || kind == "reviews":
		needs = []string{"pull-requests"}
	}
	for _, grant := range needs {
		if !slices.Contains(f.May, grant) {
			return refuse(kind + ": HTTP 403: Resource not accessible by integration (" + grant + ": read)")
		}
	}
	if kind == "commit" {
		return f.commit(args, refuse)
	}
	day := f.Day
	change := func(n int) map[string]any {
		return map[string]any{"number": n, "state": "closed", "title": "work", "headSha": f.Merged[n], "mergeCommitSha": f.Merged[n],
			"mergedAt": day, "body": f.Bodies[n], "author": app("worker", 11)}
	}
	var items, partial []any
	for i := 1; i < len(args); i++ {
		if args[i] != "--issue" && args[i] != "--change" {
			continue
		}
		n, err := strconv.Atoi(strings.TrimPrefix(args[i+1], jobRepo+"#"))
		if err != nil {
			return refuse(err)
		}
		about := card{Title: "a question", Body: "which way?\n\n" + map[int]string{5: "<!-- decision-gate: alpha/03 -->", 6: "<!-- decision-gate: alpha/04 -->", 8: "<!-- decision-gate: alpha/05 -->"}[n], Author: app("worker", 11), State: "open", Labels: []string{}, Events: []cardEvent{}}
		if j := slices.IndexFunc(f.Cards, func(c card) bool { return c.Number == n }); j >= 0 {
			about = f.Cards[j]
		}
		said := []any{}
		if n == 8 { // the person who may decide has approved the design of 05
			said = append(said, map[string]any{"authorLogin": "ada", "authorId": 1, "authorType": "User", "createdAt": day, "updatedAt": day, "databaseId": 80, "body": "approve alpha/05 design\nRuling-Subject: acme:app:alpha:b-05@1 card=none"})
		}
		answers := map[string]any{
			"issue":          map[string]any{"state": about.State, "title": about.Title, "body": about.Body, "labels": about.Labels, "author": about.Author},
			"comments":       said,
			"change":         change(n),
			"reviews":        []any{map[string]any{"authorLogin": "judge[bot]", "authorId": 13, "state": "APPROVED", "commitId": f.Merged[n], "submittedAt": day}},
			"trust":          map[string]any{"bodyHistoryKnown": true},
			"change-trust":   map[string]any{"bodyHistoryKnown": true},
			"label-events":   map[string]any{"complete": true, "events": []any{}},
			"issue-states":   map[string]any{"complete": true, "events": about.Events},
			"change-commits": map[string]any{"complete": true, "shas": []string{partOf(n)}, "commits": []any{signedBy(app("worker", 11), partOf(n))}},
		}
		it, failed := map[string]any{"repo": jobRepo, "number": n}, map[string]string{}
		for _, k := range strings.Fields(cmp.Or(strings.Join(jobRecords[kind], " "), kind)) {
			field := cmp.Or(map[string]string{"change-trust": "trust", "label-events": "labelEvents", "issue-states": "issueStates", "change-commits": "changeCommits"}[k], k)
			if f.Down == k {
				failed[k] = "the " + k + " kind is not served here"
				continue
			}
			it[field], it["failed"] = answers[k], failed
		}
		if f.Down == "limit" || f.Down == "cut off" && i+2 >= len(args)-1 {
			it["reason"] = "API rate limit exceeded"
			if f.Down == "cut off" {
				it["reason"] = "could-not-check: the forge's rate limit is used up"
			}
			partial = append(partial, it)
		} else {
			items = append(items, it)
		}
	}
	out := map[string]any{"schema": 1, "items": items, "partial": partial, "usage": map[string]int{"requests": 2, "remaining": 900}}
	if items == nil && partial == nil {
		issues, changes := []any{}, []any{}
		if kind == "changes" {
			for _, n := range slices.Sorted(maps.Keys(f.Merged)) {
				changes = append(changes, change(n))
			}
		}
		for _, c := range f.Cards {
			if kind == "issue-list" && slices.Contains(c.Labels, args[slices.Index(args, "--label")+1]) {
				issues = append(issues, map[string]any{"number": c.Number, "title": c.Title, "state": c.State, "labels": c.Labels, "createdAt": day})
			}
		}
		if out["repos"] = []any{map[string]any{"repo": jobRepo, "issues": issues, "changes": changes}}; f.Down == "limit" {
			out["repos"], out["partial"] = []any{}, []any{map[string]any{"repo": jobRepo, "reason": "API rate limit exceeded"}}
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		return refuse(err)
	}
	return 0
}

// partOf is the one commit that pull request n was before it was squashed.
func partOf(n int) string { return fmt.Sprintf("%040x", n) }

func signedBy(who account, sha string) map[string]any {
	return map[string]any{"sha": sha, "verified": true, "author": who, "committer": account{"web-flow", 19864447, "User"}}
}

// commit answers for commits that the forge signed: the squash of a pull request and the commit in it
// are the worker's, and every other one was made on main by the checker's own app.
func (f *boardForge) commit(args []string, refuse func(any) int) int {
	commits, partial := []any{}, []any{}
	for i, a := range args {
		if a != "--sha" {
			continue
		}
		if f.Down == "limit" {
			partial = append(partial, map[string]any{"repo": jobRepo, "sha": args[i+1], "reason": "API rate limit exceeded"})
			continue
		}
		it := signedBy(app("checker", 22), args[i+1])
		it["repo"], it["changes"] = jobRepo, []any{}
		for n, merge := range f.Merged {
			if args[i+1] == merge || args[i+1] == partOf(n) {
				it["author"] = app("worker", 11)
				it["changes"] = []any{map[string]any{"number": n, "mergeCommitSha": merge, "author": app("worker", 11)}}
			}
		}
		commits = append(commits, it)
	}
	if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"schema": 1, "commits": commits, "partial": partial, "usage": map[string]int{"requests": 1, "remaining": 900}}); err != nil {
		return refuse(err)
	}
	return 0
}

func jobBrief(num, gate, risk, extra string) string {
	return `---
schema: brief-v2
brief: acme:app:alpha:` + num + `
title: Part ` + num + `
authored: 2026-01-02
wave: ` + strings.TrimPrefix(num, "0") + `
effort: S
gate: ` + gate + `
risk: {regulatory: no, customer: no, irreversible: ` + risk + `, sensitive-data: no}
risk-why: stated
exec-tier: any
value: med
issues: []
depends: []
unblocks: []
outcome: none
sources: ["docs/spec.md"]
checks:
  - {id: c1, class: ci, run: "test -f ` + map[bool]string{true: "src/" + num + ".go", false: "docs/spec.md"}[risk == "yes"] + `", expect: [{kind: exit, value: "0"}]}
` + extra + `---
# Part ` + num + `
`
}

// boardRig is one repository on one forge, and the machine that a job runs on.
type boardRig struct {
	*testing.T
	dir, seed, bin string
	origin         string
	env            []string
	main           string
}

func (r *boardRig) git(dir string, args ...string) string {
	r.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = dir, r.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *boardRig) put(name, text string) {
	r.Helper()
	p := filepath.Join(r.seed, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.Fatal(err)
	}
	putFile(r.T, p, text)
}

// commit is a minute old, so that whatever a person says now comes after it.
func (r *boardRig) commit(id int, login, message string) string {
	r.Helper()
	was, at := r.env, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	defer func() { r.env = was }()
	r.env = append(slices.Clone(was), "GIT_AUTHOR_DATE="+at, "GIT_COMMITTER_DATE="+at)
	r.git(r.seed, "add", "-A")
	r.git(r.seed, "-c", "user.name="+login+"[bot]", "-c", fmt.Sprintf("user.email=%d+%s[bot]@users.noreply.github.com", id, login),
		"commit", "-q", "--allow-empty", "-m", message)
	return r.git(r.seed, "rev-parse", "HEAD")
}

func newBoardRig(t *testing.T, tool string) *boardRig {
	r := &boardRig{T: t, dir: t.TempDir()}
	r.seed, r.bin, r.origin = filepath.Join(r.dir, "seed"), filepath.Join(r.dir, "bin"), filepath.Join(r.dir, "forge.git")
	for _, d := range []string{r.seed, r.bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	url := "https://github.com/" + jobRepo + ".git"
	r.env = append(scrubbedEnv(), "PATH="+r.bin+string(os.PathListSeparator)+os.Getenv("PATH"), "HOME="+r.dir, "TMPDIR="+r.dir,
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=url."+r.origin+".insteadOf", "GIT_CONFIG_VALUE_0="+url,
		"GITHUB_ACTIONS=true", "GITHUB_REPOSITORY="+jobRepo, "GITHUB_SERVER_URL=https://github.com", "GITHUB_RUN_ID=1", "GITHUB_REF=refs/heads/main")

	// go builds the two tools; here it hands over what the test built before.
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	asDeskread := filepath.Join(r.dir, "deskread")
	forge := boardForge{Log: filepath.Join(r.dir, "asked.log"), Day: time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339), Merged: map[int]string{}, Bodies: map[int]string{}}
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	speak := "#!/bin/sh\n" + forgeFile + "='" + r.file() + "' exec '" + self + "' "
	for name, text := range map[string]string{
		asDeskread: speak + "deskread \"$@\"\n",
		filepath.Join(r.bin, "go"): `#!/bin/sh
case "$1 $4" in
"build .") cp '` + tool + `' "$3" ;;
"build ./cmd/deskread") cp '` + asDeskread + `' "$3" ;;
"version "*) ;;
"test "*) echo "go $*" >> '` + filepath.Join(r.dir, "go.log") + `' ;;
*) echo "go $*: not expected" >&2; exit 1 ;;
esac
`,
		filepath.Join(r.bin, "gh"):    speak + "gh \"$@\"\n",
		filepath.Join(r.bin, "sleep"): "#!/bin/sh\n",
		// main takes a push only from the App, and only with a token that may write contents.
		filepath.Join(r.bin, "git"): `#!/bin/sh
for a in "$@"; do [ "$a" = push ] && push=1; done
if [ -n "$push" ] && [ -e '` + r.dir + `/rules' ]; then
  case "$BOARD_PUSH_TOKEN$GH_TOKEN" in ` + writeTokenSentinel + `) ;; *) echo "remote: Permission to acme/app denied" >&2; exit 128 ;; esac
  grep -q contents '` + r.dir + `/scopes' || { echo "remote: Resource not accessible by integration" >&2; exit 128; }
fi
case "$push $*" in
*--dry-run*) ;;
1*) if [ -e '` + r.dir + `/race' ]; then rm '` + r.dir + `/race'; '` + realGit + `' -C '` + r.seed + `' push -q origin main || exit 1; fi ;;
esac
exec '` + realGit + `' "$@"
`,
	} {
		if err := os.WriteFile(name, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	r.git("", "init", "-q", "--bare", "-b", "main", r.origin)
	r.git(r.seed, "init", "-q", "-b", "main")
	r.git(r.seed, "remote", "add", "origin", url)
	r.put("docs/spec.md", "# Spec\n")
	r.put("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: acme\nrepos:\n  app: {cell: acme, repo: acme/app}\n")
	r.put("docs/streams/alpha/README.md", `---
stream: alpha
title: Alpha
serves: app
status: active
priority: P1
repo: acme/app
board: generated
---
# Alpha

<!-- statusgen:briefs:begin -->
<!-- statusgen:briefs:end -->
`)
	r.put("docs/streams/alpha/brief-01-one.md", jobBrief("01", "model", "no", ""))
	r.put("docs/streams/alpha/brief-02-two.md", jobBrief("02", "model", "no", ""))
	r.put("docs/streams/alpha/brief-03-three.md", jobBrief("03", "human", "yes", "decision-issue: 5\ngate-why: it cannot be undone\n"))
	r.put("docs/streams/alpha/brief-04-four.md", jobBrief("04", "human", "yes", "decision-issue: 6\ngate-why: it cannot be undone\n"))
	r.put("docs/streams/alpha/brief-05-five.md", jobBrief("05", "human", "yes", "decision-issue: 8\ngate-why: it cannot be undone\n"))
	for _, n := range []string{"01", "02", "03", "04", "05"} {
		r.put("docs/streams/alpha/records/"+n+"/import.jsonl", "")
	}
	r.put("statusgen/go.mod", "module x\n")
	r.put("tools/desk/go.mod", "module y\n")
	putFile(t, filepath.Join(r.seed, "statusgen", "pushcred.sh"), getFile(t, "pushcred.sh"))
	putFile(t, filepath.Join(r.seed, "statusgen", "landing.sh"), getFile(t, "landing.sh"))
	r.commit(11, "worker", "start")

	// 01 and 05 are delivered, tested and verified, and 05 waits for a person's yes; 02 and 03 have
	// landed and nobody recorded it.
	land := func(n int, num string) string {
		r.put("src/"+num+".go", "package src\n")
		forge.Bodies[n] = "Brief: alpha/" + num
		forge.Merged[n] = r.commit(11, "worker", fmt.Sprintf("part %s (#%d)\n\nBrief: alpha/%s", num, n, num))
		return forge.Merged[n]
	}
	at := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	event := func(num, kind, commit string, by account, body string) {
		at = at.Add(time.Second)
		raw := fmt.Sprintf(`{"v":1,"kind":%q,"brief":"alpha/%s","at":%q,"by":{"login":%q,"uid":%d,"kind":"app","for":"ada"},"commit":%q,"basis":"recorded",%s}`+"\n",
			kind, num, at.Format(time.RFC3339), by.Login, by.ID, commit, body)
		var e fact.Event
		if err := json.Unmarshal([]byte(raw), &e); err != nil {
			t.Fatal(err)
		}
		r.put("docs/streams/alpha/records/"+num+"/"+e.FileName(), raw)
	}
	worker, checker := app("worker", 11), app("checker", 22)
	verified, before := map[string]int{"01": 7, "05": 6}, map[string]string{}
	for num, n := range verified {
		before[num] = r.git(r.seed, "rev-parse", "HEAD")
		merge := land(n, num)
		event(num, "delivery", merge, worker, fmt.Sprintf(`"delivery":{"repo":"acme/app","pr":%d,"merge":%q,"author":{"login":"worker[bot]","uid":11,"kind":"app"}}`, n, merge))
		event(num, "state", merge, worker, `"state":{"to":"implemented","from":"todo","why":"delivered"}`)
	}
	tested := r.commit(11, "worker", "record the deliveries")
	tr, err := tree.Load(context.Background(), tree.Options{Root: r.seed, Repo: jobRepo})
	if err != nil {
		t.Fatal(err)
	}
	for num := range verified {
		event(num, "run", tested, checker, fmt.Sprintf(`"run":{"tree":%q,"checks":[{"id":"c1","hash":%q,"result":"pass","exit":0,`+
			`"output":"sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855","sandbox":"netns","base":"fail"}],"base_commit":%q,"verdict":"pass","tier":"strong","model":"judge-1","tool":"statusgen test"}`,
			r.git(r.seed, "rev-parse", "HEAD^{tree}"), tr.ByID[fact.ID("alpha/"+num)].Checks[0].Hash(), before[num]))
		event(num, "state", tested, checker, `"state":{"to":"verified","from":"implemented","why":"every requirement holds"}`)
	}
	r.commit(22, "checker", "record the runs")
	r.render(tool)
	r.commit(11, "worker", "the tables")
	land(8, "02")
	land(9, "03")
	r.git(r.seed, "push", "-q", "origin", "main")
	r.main = r.git(r.seed, "rev-parse", "HEAD")

	// The pull request: a merge commit on main, of a branch that edits a brief a person must rule on.
	r.git(r.seed, "checkout", "-q", "-b", "change")
	r.put("docs/streams/alpha/brief-04-four.md", jobBrief("04", "human", "yes", "decision-issue: 6\ngate-why: it can never be undone\n"))
	r.commit(11, "worker", "say it more clearly")
	r.git(r.seed, "checkout", "-q", "--detach", "main")
	r.git(r.seed, "-c", "user.name=forge", "-c", "user.email=forge@example.invalid", "merge", "-q", "--no-ff", "-m", "merge", "change")
	r.git(r.seed, "push", "-q", "origin", "HEAD:refs/pull/10/merge")
	r.set(forge)
	putFile(t, filepath.Join(r.dir, "rules"), "")
	putFile(t, filepath.Join(r.dir, "scopes"), "")
	return r
}

func (r *boardRig) file() string { return filepath.Join(r.dir, "forge.json") }

func (r *boardRig) forge() boardForge {
	r.Helper()
	f, err := readForge(r.file())
	if err != nil {
		r.Fatal(err)
	}
	return f
}

func (r *boardRig) set(f boardForge) {
	r.Helper()
	if err := writeForge(r.file(), f); err != nil {
		r.Fatal(err)
	}
}

func (r *boardRig) render(tool string) {
	r.Helper()
	cmd := exec.Command(tool, "regen", "--readmes", "--root", r.seed)
	cmd.Env = r.env
	if out, err := cmd.CombinedOutput(); err != nil {
		r.Fatalf("regen: %v\n%s", err, out)
	}
}

// stagedJobs is one of the workflows whose jobs run here.
func stagedJobs(t *testing.T, name string) workflow {
	t.Helper()
	p := filepath.Join(filepath.Dir(reconcileWorkflowPath()), name)
	return parseWorkflow(t, []byte(getFile(t, p)), p)
}

// happened is the event that starts a job, by the names the workflows read it with.
type happened map[string]string

// job runs every step of one job in order, as a runner does, and stops at the first that fails.
func (r *boardRig) job(wf workflow, name, down string, event happened) (code int, log string, results map[string]string) {
	r.Helper()
	job, ok := wf.Jobs[name]
	if !ok {
		r.Fatalf("the workflow has no job %q", name)
	}
	f := r.forge()
	f.Down = down
	r.set(f)
	temp, err := os.MkdirTemp(r.dir, "runner")
	if err != nil {
		r.Fatal(err)
	}
	workspace := filepath.Join(temp, "workspace")
	if err := os.Mkdir(workspace, 0o755); err != nil {
		r.Fatal(err)
	}
	at := func(f string) string { return filepath.Join(temp, "github-"+f) }
	for _, f := range []string{"env", "path", "output", "summary"} {
		putFile(r.T, at(f), "")
	}
	pull := strings.Contains(job.If, "'pull_request'")
	outputs := map[string]string{}
	known := map[string]string{
		"github.token": readTokenSentinel, "runner.temp": temp, "vars.ASSAY_TRUSTED_BOT_SLUGS": jobRoster, "vars.ASSAY_HUMAN_LOGIN_MAP": "ada:ada",
		"vars.ASSAY_BLESS_LOGIN": "ada:1", "vars.ASSAY_TRUSTED_LOGINS": "ada:1", "vars.ASSAY_STRONG_MODELS": "judge-1", "vars.ASSAY_VERIFIER_PUBKEY": "", "vars.ASSAY_ALLOWED_REPOS": jobRepo, "github.repository": jobRepo,
		"vars.ASSAY_HOME_REPO || github.repository": jobRepo, "vars.ASSAY_AUTOFLIP_STUCK_FAILS": "", "vars.ASSAY_AUTOFLIP_CLOSES": "true",
		"github.event.pull_request.base.sha": r.main, "github.event.pull_request.base.ref": "main", "github.event.pull_request.number": "10", "github.event.schedule": "17 * * * *",
	}
	maps.Copy(known, event)
	may := job.Permissions
	if may == nil {
		may = wf.Permissions
	}
	if strings.Contains(fmt.Sprint(may), "write") {
		known["github.token"] = writingJobToken
	}
	f = r.forge()
	grants, _ := may.(map[string]any)
	f.May = slices.Sorted(maps.Keys(grants))
	r.set(f)
	expr := regexp.MustCompile(`\$\{\{ (.*?) \}\}`)
	fill := func(where, s string) string {
		return expr.ReplaceAllStringFunc(s, func(x string) string {
			key := expr.FindStringSubmatch(x)[1]
			if v, ok := known[key]; ok {
				return v
			}
			if !strings.HasPrefix(key, "steps.") && !strings.HasPrefix(key, "needs.") {
				r.Fatalf("%s: the rig cannot resolve %q", where, x)
			}
			return outputs[key]
		})
	}
	results = map[string]string{}
	defer func() {
		for k, v := range job.Outputs {
			results["needs."+name+".outputs."+k] = fill(name, v)
		}
		results["summary"] = getFile(r.T, at("summary"))
	}()
	for _, st := range job.Steps {
		if m := regexp.MustCompile(`^\$\{\{ (steps\.\S+) (==|!=) '(\w*)' \}\}$`).FindStringSubmatch(st.If); m != nil {
			if (outputs[m[1]] == m[3]) != (m[2] == "==") {
				continue
			}
		} else if st.If != "" {
			r.Fatalf("%s: the rig cannot decide %q", st.Name, st.If)
		}
		switch {
		case strings.HasPrefix(st.Uses, "actions/checkout@"):
			r.git(r.dir, "clone", "-q", "https://github.com/"+jobRepo+".git", workspace)
			if pull {
				r.git(workspace, "fetch", "-q", "origin", "refs/pull/10/merge")
				r.git(workspace, "checkout", "-q", "FETCH_HEAD")
			}
			if st.With["persist-credentials"] != false {
				token := known["github.token"]
				if own, _ := st.With["token"].(string); own != "" {
					token = fill("checkout", own)
				}
				r.git(workspace, "config", "http.https://github.com/.extraheader", "AUTHORIZATION: basic "+token)
			}
			continue
		case strings.HasPrefix(st.Uses, "actions/create-github-app-token@"):
			f := r.forge()
			f.Scopes = nil
			for k := range st.With {
				if s, ok := strings.CutPrefix(k, "permission-"); ok {
					f.Scopes = append(f.Scopes, s)
				}
			}
			r.set(f)
			putFile(r.T, filepath.Join(r.dir, "scopes"), strings.Join(f.Scopes, "\n"))
			outputs["steps."+st.ID+".outputs.token"] = writeTokenSentinel
			continue
		case st.Uses != "":
			r.Fatalf("the rig does not know %s", st.Uses)
		case strings.HasPrefix(st.Name, "Install "):
			continue // a download, whose text TestReconcileJobInstallVerifies runs
		}
		env := append(slices.Clone(r.env), "RUNNER_TEMP="+temp, "GITHUB_ENV="+at("env"), "GITHUB_PATH="+at("path"),
			"GITHUB_OUTPUT="+at("output"), "GITHUB_STEP_SUMMARY="+at("summary"))
		for _, m := range []map[string]string{wf.Env, job.Env, readOutputs(r.T, at("env")), st.Env} {
			for k, v := range m {
				env = append(env, k+"="+fill(st.Name, v))
			}
		}
		dirs := strings.Fields(getFile(r.T, at("path")))
		slices.Reverse(dirs)
		env = append(env, "PATH="+strings.Join(append(dirs, r.bin, os.Getenv("PATH")), string(os.PathListSeparator)))
		cmd := exec.Command("bash", "-e", scriptFile(r.T, fill(st.Name, st.Run)))
		if cmd.Dir = workspace; st.WorkingDirectory != "" {
			cmd.Dir = fill(st.Name, st.WorkingDirectory)
		}
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		log += "== " + st.Name + "\n" + string(out)
		for k, v := range readOutputs(r.T, at("output")) {
			outputs["steps."+st.ID+".outputs."+k] = v
		}
		putFile(r.T, at("output"), "")
		if err != nil {
			return 1, log, results
		}
	}
	return 0, log, results
}

// landed is what main gained: the paths, by their change.
func (r *boardRig) landed() string {
	return r.git(r.origin, "diff", "--name-status", r.main, "refs/heads/main")
}

// asked lists the kinds that were asked for, the records left out.
func (r *boardRig) asked() []string {
	raw, err := os.ReadFile(filepath.Join(r.dir, "asked.log"))
	if err != nil && !os.IsNotExist(err) {
		r.Fatal(err)
	}
	return slices.DeleteFunc(slices.Compact(slices.Sorted(strings.FieldsSeq(string(raw)))), func(kind string) bool { return jobRecords[kind] != nil })
}

func buildTool(t *testing.T) string {
	t.Helper()
	requireJobTools(t)
	requireTool(t, "go")
	requireTool(t, "jq")
	tool := filepath.Join(t.TempDir(), "statusgen")
	if out, err := exec.Command("go", "build", "-o", tool, toolPackage).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return tool
}

// TestOnlyItsOwnDeskread: every approval is read through deskread, so a program of that name
// somewhere on PATH must not answer.
func TestOnlyItsOwnDeskread(t *testing.T) {
	tool := buildTool(t)
	r := newBoardRig(t, tool)
	other := t.TempDir()
	if err := os.Rename(filepath.Join(r.dir, "deskread"), filepath.Join(other, "deskread")); err != nil {
		t.Fatal(err)
	}
	run := func() (string, error) { // outside a job, where the rig's deskread refuses to answer
		cmd := exec.Command(tool, "--root", r.seed, "--next-up", "--forge")
		cmd.Env = append(slices.Clone(r.env), "PATH="+other+string(os.PathListSeparator)+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	missing := filepath.Join(filepath.Dir(tool), "deskread") + " is missing"
	if out, _ := run(); !strings.Contains(out, missing) {
		t.Errorf("a deskread elsewhere was started: %s", out)
	}
	if err := os.Rename(filepath.Join(other, "deskread"), filepath.Join(filepath.Dir(tool), "deskread")); err != nil {
		t.Fatal(err)
	}
	if out, _ := run(); !strings.Contains(out, "deskread changes: exit status 5: refused: no token of the job") {
		t.Errorf("its own was not: %s", out)
	}
}

// regression: #10690
func TestBoardJobs(t *testing.T) {
	tool := buildTool(t)
	for name, c := range map[string]struct {
		file  string
		lands string // what main gains, as a pattern
		says  []string
	}{
		"lint":           {"assay-statusgen.yml", `^$`, []string{"LINT: PASS", "are not needed"}},
		"corroborate":    {"assay-statusgen.yml", `^$`, []string{"clean: nothing in this change"}},
		"regen":          {"assay-statusgen.yml", `^A\tSTATUS\.md(\n[AM]\tdocs/streams/\.history\.jsonl)?$`, []string{"pushed on attempt 1"}},
		"model-autoflip": {"assay-statusgen.yml", `^M\tdocs/streams/alpha/README\.md(\nA\tdocs/streams/alpha/records/01/\S+\.json)+$`, []string{"alpha/01 FLIPPED verified→done"}},
		"reconcile": {"assay-statusgen.yml", `^M\tdocs/streams/alpha/README\.md(\nA\tdocs/streams/alpha/records/0[23]/\S+\.json)+$`,
			[]string{"alpha/02", "todo -> implemented", "held 1 brief(s): alpha/03", "the lint takes what is to land"}},
		"open": {"verify-gate-open.yml", `^$`, []string{"1 card(s) to open", "opening: verify-gate: acme:app:alpha:05"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			wf := stagedJobs(t, c.file)
			r := newBoardRig(t, tool)
			code, log, _ := r.job(wf, name, "", nil)
			if got := r.landed(); code != 0 || !regexp.MustCompile(c.lands).MatchString(got) {
				t.Fatalf("exit %d, main gained\n%s\n%s", code, got, log)
			}
			for _, want := range c.says {
				if !strings.Contains(log, want) {
					t.Errorf("the job does not say %q:\n%s", want, log)
				}
			}
			if !regexp.MustCompile(`the forge was asked with [1-9]\d* request\(s\) in [1-9]\d* read\(s\); 900 are left this hour`).MatchString(log) {
				t.Errorf("the job does not say what it cost:\n%s", log)
			}
			r = newBoardRig(t, tool) // without the records, each kind that the job needs is asked for by itself
			if code, log, _ := r.job(wf, name, "records", nil); code != 0 || !regexp.MustCompile(c.lands).MatchString(r.landed()) {
				t.Errorf("without the records: exit %d, main gained %q\n%s", code, r.landed(), log)
			}
			kinds := r.asked()
			if len(kinds) < 3 {
				t.Fatalf("the job read %q only:\n%s", kinds, log)
			}
			for _, down := range append(kinds, "every", "limit", "cut off") {
				t.Run("without "+down, func(t *testing.T) {
					t.Parallel()
					r := newBoardRig(t, tool)
					if code, log, _ := r.job(wf, name, down, nil); code == 0 || r.landed() != "" || len(r.forge().Cards) > 0 {
						t.Errorf("exit %d although the forge did not answer; main gained %q\n%s", code, r.landed(), log)
					} else if name == "model-autoflip" && strings.Contains(log, "could not be read, so nothing was decided") &&
						(!strings.Contains(log, "no brief was judged") || strings.Contains(log, "runtime panic") || strings.Contains(log, "0 COULD-NOT-CHECK")) {
						t.Errorf("the job does not say that the forge was not read:\n%s", log)
					} else if said := strings.Contains(log, limitTitle); said != (down == "cut off") {
						t.Errorf("the job says that the limit is the reason: %v\n%s", said, log)
					}
				})
			}
		})
	}
}

// TestLimitInOneStep: the digest never fails the reconcile, so a limit that is used up only there leaves
// an annotation on a run that lands its work. It must speak for that call of statusgen, not for the job.
// regression: #10690
func TestLimitInOneStep(t *testing.T) {
	r := newBoardRig(t, buildTool(t))
	wf := stagedJobs(t, "assay-statusgen.yml")
	steps := wf.Jobs["reconcile"].Steps
	i := slices.IndexFunc(steps, func(s wfStep) bool { return strings.Contains(s.Run, "--signoff-digest") })
	if i < 0 {
		t.Fatal("the job has no digest")
	}
	steps[i].Env[downNow] = "cut off"
	code, log, _ := r.job(wf, "reconcile", "", nil)
	if code != 0 || !strings.Contains(r.landed(), "records/02/") {
		t.Fatalf("exit %d, main gained %q\n%s", code, r.landed(), log)
	}
	_, said, found := strings.Cut(log, limitTitle)
	said, _, _ = strings.Cut(said, "\n")
	if !found || strings.Contains(said, "job") || !strings.Contains(said, "This call of statusgen decided nothing") {
		t.Errorf("found %v, and the annotation speaks for more than its own call: %q", found, said)
	}
}

// TestBoardJobsLeaveOut: a problem keeps the brief it is about off main and names it in the summary;
// what else the job found lands. A problem that may be of any brief lands nothing, and the job is red
// unless there was nothing to do.
func TestBoardJobsLeaveOut(t *testing.T) {
	tool := buildTool(t)
	const at = "docs/streams/alpha/"
	files := map[string]string{"01": "brief-01-one.md", "02": "brief-02-two.md", "04": "brief-04-four.md"}
	spoil := func(num string) func(*boardRig) {
		return func(r *boardRig) {
			p := at + files[num]
			r.put(p, strings.Replace(getFile(r.T, filepath.Join(r.seed, p)), "depends: []", `depends: ["alpha/77 [skip ci]"]`, 1))
		}
	}
	anybody := func(r *boardRig) {
		r.put("docs/streams/findings/F-about-something.md", "---\nid: F-about-something\naffects: [gone/02]\nresolved: false\n---\n")
	}
	unread := func(r *boardRig) { r.put("docs/roadmap/drives/x.yaml", "items: [\n") }
	nothing := func(*boardRig) {}
	// late runs after the tool has decided what may move, and before the commit that is judged.
	late := func(line string) [2]string {
		return [2]string{"git add -- docs/streams\n", line + "\n          git add -- docs/streams\n"}
	}
	// onMain puts a file on the main that the commit is made on, so that only the last lint sees it.
	onMain := func(p, write string) [2]string {
		return late(write + "; git add " + p + "; git commit -q -m 'a mistake' -- " + p + `; base="$(git rev-parse HEAD)"`)
	}
	const break1 = `sed -i 's/^depends: \[\]/depends: ["alpha\/77 [skip ci]"]/' `
	spoilLate := func(num string) [2]string { return onMain(at+files[num], break1+at+files[num]) }
	// beta keeps its table by hand, and its first brief has been delivered.
	const beta = "docs/streams/beta/"
	byHand := func(r *boardRig) {
		r.put(beta+"README.md", strings.NewReplacer("alpha", "beta", "Alpha", "Beta").Replace(`---
stream: alpha
title: Alpha
serves: app
status: active
priority: P1
repo: acme/app
---
# Alpha

| # | Brief | Wave | Effort | Status | Verified | Reviewed |
|---|-------|------|--------|--------|----------|----------|
| 01 | [Part 01](brief-01-one.md) | 1 | S | todo | — | — |
| 02 | [Part 02](brief-02-two.md) | 2 | S | in-progress | — | — |
`))
		for n, name := range map[string]string{"01": "brief-01-one.md", "02": "brief-02-two.md"} {
			r.put(beta+name, strings.Replace(jobBrief(n, "model", "no", ""), "app:alpha", "app:beta", 1))
		}
		r.commit(11, "worker", "beta")
		r.put("src/beta.go", "package src\n")
		f := r.forge()
		f.Bodies[11], f.Merged[11] = "Brief: beta/01", r.commit(11, "worker", "beta (#11)\n\nBrief: beta/01")
		r.set(f)
	}
	for name, c := range map[string]struct {
		job       string
		main      func(*boardRig)
		late      [2]string
		idle      bool     // an earlier run did all there was to do
		strict    bool     // ASSAY_AUTOFLIP_STUCK_FAILS
		fails     bool     // and nothing lands
		lands     []string // the briefs that main gains a record of
		out, says string   // the brief that is left out, and the title it is named under
	}{
		"reconcile, another brief":       {job: "reconcile", main: spoil("04"), lands: []string{"02", "03"}},
		"reconcile, one of two":          {job: "reconcile", main: spoil("02"), lands: []string{"03"}, out: "alpha/02", says: "### Warning, held: "},
		"reconcile, anybody":             {job: "reconcile", main: anybody, fails: true},
		"reconcile, anybody, idle":       {job: "reconcile", main: anybody, idle: true},
		"reconcile, a source":            {job: "reconcile", main: unread, fails: true},
		"reconcile, one of two, late":    {job: "reconcile", main: nothing, late: spoilLate("02"), lands: []string{"03"}, out: "alpha/02", says: "### Warning, left out: "},
		"reconcile, another brief, late": {job: "reconcile", main: nothing, late: spoilLate("04"), lands: []string{"02", "03"}},
		"reconcile, anybody, late":       {job: "reconcile", main: nothing, late: onMain("docs/streams/findings/F-x-y-z.md", `mkdir -p docs/streams/findings; printf -- '---\nid: F-x-y-z\naffects: [gone/02]\nresolved: false\n---\n' > docs/streams/findings/F-x-y-z.md`), fails: true},
		"reconcile, more than records":   {job: "reconcile", main: nothing, late: late(break1 + at + files["04"]), fails: true},
		"reconcile, by hand":             {job: "reconcile", main: byHand, lands: []string{"02", "03"}},
		"reconcile, by hand, late":       {job: "reconcile", main: byHand, late: onMain(beta+"brief-01-one.md", break1+beta+"brief-01-one.md"), lands: []string{"02", "03"}, out: "beta/01", says: "### Warning, left out: "},
		"model-autoflip, another brief":  {job: "model-autoflip", main: spoil("04"), lands: []string{"01"}},
		"model-autoflip, the one":        {job: "model-autoflip", main: spoil("01"), out: "alpha/01", says: "### Warning, not closed, and why"},
		"model-autoflip, anybody":        {job: "model-autoflip", main: anybody, fails: true},
		"model-autoflip, anybody, idle":  {job: "model-autoflip", main: anybody, idle: true},
		"model-autoflip, the one and a source": {job: "model-autoflip", main: func(r *boardRig) {
			p := at + files["01"] // a field that the gate leaves alone, so that the lint is what speaks
			r.put(p, strings.Replace(getFile(r.T, filepath.Join(r.seed, p)), "unblocks: []", "unblocks: [alpha/77]", 1))
			unread(r)
		}, fails: true},
		"model-autoflip, a source":          {job: "model-autoflip", main: unread, fails: true},
		"model-autoflip, the one, late":     {job: "model-autoflip", main: nothing, late: spoilLate("01"), out: "alpha/01", says: "### Warning, left out: "},
		"model-autoflip, the one, strict":   {job: "model-autoflip", main: nothing, late: spoilLate("01"), strict: true, out: "alpha/01", says: "### Warning, left out: "},
		"model-autoflip, more than records": {job: "model-autoflip", main: nothing, late: late(break1 + at + files["04"]), fails: true},
		"model-autoflip, another one, late": {job: "model-autoflip", main: nothing, late: spoilLate("04"), lands: []string{"01"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newBoardRig(t, tool)
			r.git(r.seed, "checkout", "-q", "main")
			wf := stagedJobs(t, "assay-statusgen.yml")
			if c.idle {
				if code, log, _ := r.job(wf, c.job, "", nil); code != 0 || r.landed() == "" {
					t.Fatalf("the run before: exit %d\n%s", code, log)
				}
				r.git(r.seed, "pull", "-q", "--ff-only", "origin", "main")
			}
			c.main(r)
			r.commit(11, "worker", "a mistake")
			r.git(r.seed, "push", "-q", "origin", "main")
			r.main = r.git(r.seed, "rev-parse", "HEAD")
			if c.late[0] != "" {
				p := filepath.Join(filepath.Dir(reconcileWorkflowPath()), "assay-statusgen.yml")
				text := getFile(t, p)
				head, job, found := strings.Cut(text, "\n  "+c.job+":\n")
				if !found || !strings.Contains(job, c.late[0]) {
					t.Fatalf("%q is not in the job", c.late[0])
				}
				wf = parseWorkflow(t, []byte(head+"\n  "+c.job+":\n"+strings.Replace(job, c.late[0], c.late[1], 1)), p)
			}
			event := happened{}
			if c.strict {
				event["vars.ASSAY_AUTOFLIP_STUCK_FAILS"] = "true"
			}
			code, log, said := r.job(wf, c.job, "", event)
			var got []string
			for _, m := range regexp.MustCompile(`(?m)^A\t`+at+`records/(\d+)/`).FindAllStringSubmatch(r.landed(), -1) {
				got = append(got, m[1])
			}
			got = slices.Compact(slices.Sorted(slices.Values(got)))
			if (code != 0) != (c.fails || c.strict) || !slices.Equal(got, c.lands) || c.fails && r.landed() != "" {
				t.Errorf("exit %d, main gained records of %v, want %v\n%s\n%s", code, got, c.lands, r.landed(), log)
			}
			if count := fmt.Sprintf("model-path auto-flip: %d flipped", len(c.lands)); c.job == "model-autoflip" && !c.fails && !c.idle && !strings.Contains(log, count) {
				t.Errorf("the job does not say %q\n%s", count, log)
			}
			if words := r.git(r.origin, "log", "--format=%B", r.main+"..main"); strings.Contains(words, "[skip ci]") {
				t.Errorf("a commit repeats what a brief says:\n%s", words)
			}
			moved := strings.Contains(r.landed(), "M\t"+beta+"README.md")
			if moved != (name == "reconcile, by hand") {
				t.Errorf("beta moved: %v\n%s", moved, log)
			}
			sum := said["summary"]
			if strings.HasSuffix(name, "more than records") && !strings.Contains(sum, files["04"]) {
				t.Errorf("the summary does not name the file:\n%s", sum)
			}
			if strings.Contains(sum, "**Nothing landed.**") != c.fails {
				t.Errorf("the summary says that nothing landed: %v\n%s", !c.fails, sum)
			}
			if c.out != "" {
				_, under, ok := strings.Cut(sum, c.says)
				if !ok || !regexp.MustCompile(`(?m)^- `+c.out+`( |$)`).MatchString(under) {
					t.Errorf("the summary does not name %s under %q:\n%s", c.out, c.says, sum)
				}
				stream, num, _ := strings.Cut(c.out, "/")
				row := func(rev string) string {
					return regexp.MustCompile(`(?m)^\| ` + num + ` \|.*`).FindString(r.git(r.origin, "show", rev+":docs/streams/"+stream+"/README.md"))
				}
				if row("main") != row(r.main) {
					t.Errorf("its row moved: %s", row("main"))
				}
			} else if !c.fails && c.lands != nil && strings.Contains(sum, "problem stops") {
				t.Errorf("the summary names somebody:\n%s", sum)
			}
		})
	}
}

// A merged pull request brings records and never a table, so the table on main is behind until this
// job writes it.
func TestRegenJobRendersTheTables(t *testing.T) {
	const readme = "docs/streams/alpha/README.md"
	tool := buildTool(t)
	wf := stagedJobs(t, "assay-statusgen.yml")
	for _, race := range []bool{false, true} {
		r := newBoardRig(t, tool)
		was := getFile(t, filepath.Join(r.seed, readme))
		stale := strings.Replace(was, "Part 02", "Part 20", 1)
		if stale == was {
			t.Fatal("the table does not name brief 02")
		}
		r.git(r.seed, "checkout", "-q", "main")
		r.put(readme, stale)
		r.commit(11, "worker", "behind")
		r.git(r.seed, "push", "-q", "origin", "main")
		r.main = r.git(r.seed, "rev-parse", "HEAD")
		if race { // somebody lands between the first commit and its push
			r.put("docs/spec.md", "# Spec, longer\n")
			r.commit(11, "worker", "in between")
			putFile(t, filepath.Join(r.dir, "race"), "")
		}
		code, log, _ := r.job(wf, "regen", "", nil)
		if got := r.landed(); code != 0 || !regexp.MustCompile(`(?m)^M\t`+regexp.QuoteMeta(readme)+`$`).MatchString(got) || r.git(r.origin, "show", "main:"+readme) != strings.TrimSpace(was) {
			t.Errorf("race %v: exit %d, main gained %q\n%s", race, code, got, log)
		}
		if race != strings.Contains(log, "attempt 2/3") {
			t.Errorf("race %v, and the job says\n%s", race, log)
		}
	}
}

// signOff opens the cards that are due, lets somebody close the first and runs what that starts. It
// returns the log of all jobs and the card. None of these jobs may reach main.
func (r *boardRig) signOff(open workflow, by account, reason, down string, meddle func(*card)) (string, card) {
	r.Helper()
	code, all, _ := r.job(open, "open", "", nil)
	f := r.forge()
	if code != 0 || len(f.Cards) != 1 {
		r.Fatalf("exit %d, %d cards:\n%s", code, len(f.Cards), all)
	}
	c := &f.Cards[0]
	c.State, c.Events = "closed", append(c.Events, cardEvent{"closed", by, time.Now().UTC().Format(time.RFC3339), reason, "hand"})
	if meddle != nil {
		meddle(c)
	}
	r.set(f)
	closing := stagedJobs(r.T, "verify-gate-close.yml")
	event := happened{"github.event.issue.body": c.Body, "github.event.issue.number": strconv.Itoa(c.Number),
		"github.event.sender.login": by.Login, "github.event.sender.type": by.Type}
	code, log, _ := r.job(closing, "admitted", "", event)
	if all += log; code == 0 {
		var said map[string]string
		_, log, said = r.job(closing, "judge", down, event)
		all += log
		maps.Copy(event, said)
		if code, log, _ = r.job(closing, "tell", "", event); code != 0 {
			r.Errorf("the card was not told:\n%s", log)
		}
		all += log
	}
	if got := r.landed(); got != "" {
		r.Errorf("the close itself changed main:\n%s", got)
	}
	return all, r.forge().Cards[0]
}

var ada = account{"ada", 1, "User"}

// tick runs the board job of the schedule and says whether main then holds 05 as done.
func (r *boardRig) tick(down string) (bool, string) {
	r.Helper()
	code, log, _ := r.job(stagedJobs(r.T, "assay-statusgen.yml"), "reconcile", down, nil)
	if (code == 0) != (down == "" || down == "records") {
		r.Errorf("the board job ended with exit %d:\n%s", code, log)
	}
	return strings.Contains(r.landed(), "records/05/"), log
}

// Each job that reads the forge spells out what its token may read, and that is all it may do.
func TestReadersSayWhatTheyRead(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(filepath.Dir(reconcileJobWorkflow), "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	readers := 0
	for _, p := range files {
		wf := parseWorkflow(t, []byte(getFile(t, p)), p)
		for name, job := range wf.Jobs {
			reads := false
			for _, st := range job.Steps {
				reads = reads || st.Env["DESKREAD_CI_WORKFLOW_TOKEN"] != "" || strings.Contains(st.Run, "--ci-workflow-token")
			}
			if !reads {
				continue
			}
			readers++
			if got, want := fmt.Sprint(job.Permissions), "map[contents:read issues:read pull-requests:read]"; got != want {
				t.Errorf("%s: job %s reads the forge with %s, want %s", filepath.Base(p), name, got, want)
			}
		}
	}
	if readers != 7 {
		t.Errorf("%d jobs read the forge, want 7", readers)
	}
}

// The App's token may do one thing per job: open cards, or push to main. Nothing else asks for one.
func TestAppTokensMayDoOneThing(t *testing.T) {
	got := map[string]string{}
	for _, file := range []string{"assay-statusgen.yml", "verify-gate-open.yml", "verify-gate-close.yml"} {
		for name, job := range stagedJobs(t, file).Jobs {
			for _, st := range job.Steps {
				if !strings.HasPrefix(st.Uses, "actions/create-github-app-token@") {
					continue
				}
				asked := []string{}
				for k, v := range st.With {
					if k != "app-id" && k != "private-key" {
						asked = append(asked, fmt.Sprintf("%s: %v", k, v))
					}
				}
				slices.Sort(asked)
				got[name] += strings.Join(asked, ", ") + ";"
			}
		}
	}
	const cards, push = "permission-issues: write;", "permission-contents: write;"
	if want := map[string]string{"open": cards, "regen": push, "model-autoflip": push, "reconcile": push}; !maps.Equal(got, want) {
		t.Errorf("the jobs ask for %v, want %v", got, want)
	}
}

// startedBy lists the events that can start a job with something in it that may write main: a token
// of the App, or the job's own. A job condition counts only where it names the event outright.
func startedBy(wf workflow, job wfJob) (events []string) {
	may := job.Permissions
	if may == nil {
		may = wf.Permissions
	}
	grants, listed := may.(map[string]any)
	writes := grants["contents"] == "write" || !listed && fmt.Sprint(may) != "read-all"
	for _, st := range job.Steps {
		if strings.HasPrefix(st.Uses, "actions/create-github-app-token@") {
			narrowed := slices.ContainsFunc(slices.Collect(maps.Keys(st.With)), func(k string) bool { return strings.HasPrefix(k, "permission-") })
			writes = writes || !narrowed || st.With["permission-contents"] == "write"
		}
	}
	if !writes {
		return nil
	}
	named := regexp.MustCompile(`(?:^|&& )(?:\$\{\{ )?github\.event_name == '(\w+)'`)
	for part := range strings.SplitSeq(job.If, "||") {
		m := named.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil || strings.Contains(job.If, "!(") {
			return slices.Sorted(maps.Keys(wf.On))
		}
		events = append(events, m[1])
	}
	return events
}

// ownRefs says that a push counts only on main or on a version tag.
func ownRefs(wf workflow) bool {
	push, _ := wf.On["push"].(map[string]any)
	branches, tags := fmt.Sprint(push["branches"]), fmt.Sprint(push["tags"])
	return branches == "[main]" || push["branches"] == nil && regexp.MustCompile(`^\[\S*v\S*\]$`).MatchString(tags)
}

// Whoever can cause an event must not thereby reach main. So what may write it starts only on what
// main took already, on the clock, or by hand.
func TestOnlyMainAndTheClockReachMain(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(filepath.Dir(reconcileJobWorkflow), "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	byHand := map[string]string{
		"evidence-automerge.yml enable": "takes no input and acts on what is on main",
		"release.yml release":           "runs in the environment release, whose settings say who may let it run and from where",
		"release.yml changelog-roll":    "runs on main alone and only moves the notes of the release",
	}
	got := map[string]bool{}
	for _, p := range files {
		wf := parseWorkflow(t, []byte(getFile(t, p)), p)
		for name, job := range wf.Jobs {
			id := filepath.Base(p) + " " + name
			for _, event := range startedBy(wf, job) {
				got[id] = true
				switch {
				case event == "push" && ownRefs(wf), event == "schedule", event == "workflow_dispatch" && byHand[id] != "":
				default:
					t.Errorf("%s can write main and is started by %s", id, event)
				}
			}
		}
	}
	if len(got) < 6 {
		t.Errorf("only %v can write main; the rest was not recognised", slices.Sorted(maps.Keys(got)))
	}
	for id := range byHand {
		if !got[id] {
			t.Errorf("%s is excused and does not write main", id)
		}
	}
}

func TestStartedBy(t *testing.T) {
	const app, narrow = "    steps:\n      - uses: actions/create-github-app-token@v1\n        with:\n          app-id: 1\n", "          permission-issues: write\n"
	for name, c := range map[string]struct{ job, want string }{
		"no permissions are named": {"    steps: []\n", "[issues push schedule]"},
		"every permission":         {"    permissions: write-all\n", "[issues push schedule]"},
		"it may only read":         {"    permissions: {contents: read}\n", "[]"},
		"contents":                 {"    permissions: {contents: write}\n", "[issues push schedule]"},
		"a token of the App":       {"    permissions: {contents: read}\n" + app, "[issues push schedule]"},
		"one that opens issues":    {"    permissions: {contents: read}\n" + app + narrow, "[]"},
		"on the clock":             {"    if: github.event_name == 'schedule' && github.repository == 'a/b'\n    permissions: {contents: write}\n", "[schedule]"},
		"not on the clock":         {"    if: ${{ !(github.event_name == 'schedule') }}\n    permissions: {contents: write}\n", "[issues push schedule]"},
		"on main's own push":       {"    if: ${{ github.event_name == 'push' && !contains(github.actor, 'x') }}\n    permissions: {contents: write}\n", "[push]"},
		"or something else":        {"    if: github.event_name == 'schedule' || github.actor == 'ada'\n    permissions: {contents: write}\n", "[issues push schedule]"},
		"one of two":               {"    if: github.event_name == 'schedule' || github.event_name == 'issues'\n    permissions: {contents: write}\n", "[schedule issues]"},
	} {
		wf := parseWorkflow(t, []byte("on: {issues: {}, push: {}, schedule: []}\njobs:\n  x:\n"+c.job), name)
		if got := fmt.Sprint(startedBy(wf, wf.Jobs["x"])); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

func TestSignOffJobs(t *testing.T) {
	tool := buildTool(t)
	open := stagedJobs(t, "verify-gate-open.yml")
	t.Run("a person closes it", func(t *testing.T) {
		t.Parallel()
		r := newBoardRig(t, tool)
		log, c := r.signOff(open, ada, "completed", "", nil)
		if said := r.forge().Said; c.State != "closed" || len(said) != 1 || !strings.Contains(said[0], "Your sign-off counts") {
			t.Fatalf("the card is %s, said %q\n%s", c.State, said, log)
		}
		finished, log := r.tick("")
		if text := r.git(r.origin, "log", "-1", "--format=%B", "main"); !finished || !strings.Contains(text, "alpha/05") || !strings.Contains(text, "signed off on #100") {
			t.Fatalf("main gained %q with\n%s\n%s", r.landed(), text, log)
		}
		if code, log, _ := r.job(open, "open", "", nil); code != 0 || len(r.forge().Cards) != 1 {
			t.Errorf("exit %d, and now there are %d cards:\n%s", code, len(r.forge().Cards), log)
		}
		r = newBoardRig(t, tool)
		r.signOff(open, ada, "completed", "records", nil)
		if finished, log := r.tick("records"); !finished {
			t.Errorf("without the records the brief is not done:\n%s", log)
		}
		kinds := r.asked()
		if len(kinds) < 3 {
			t.Fatalf("the jobs read %q only", kinds)
		}
		for _, kind := range kinds {
			t.Run("without "+kind, func(t *testing.T) {
				t.Parallel()
				r := newBoardRig(t, tool)
				if log, c := r.signOff(open, ada, "completed", kind, nil); c.State != "open" || len(r.forge().Said) != 1 {
					t.Errorf("the card is %s, said %q\n%s", c.State, r.forge().Said, log)
				}
				r = newBoardRig(t, tool)
				r.signOff(open, ada, "completed", "", nil)
				if finished, log := r.tick(kind); finished {
					t.Errorf("the brief is done without that read:\n%s", log)
				}
			})
		}
	})
	for name, c := range map[string]struct {
		by     account
		reason string
		meddle func(*card)
		state  string
		says   string
	}{
		"an app closes it":                {app("worker", 11), "completed", nil, "open", "must be closed by the human"},
		"a person says no":                {ada, "not_planned", nil, "closed", "did not approve"},
		"another account opened it":       {ada, "completed", func(c *card) { c.Author = app("github-actions", 41898282) }, "open", "does not finish"},
		"its text is not what is due":     {ada, "completed", func(c *card) { c.Body = strings.Replace(c.Body, "Part 05", "Part 50", 1) }, "open", "does not finish"},
		"its text names no brief":         {ada, "completed", func(c *card) { c.Body = "hello" }, "open", "Could not find a verify-gate marker"},
		"a merge that names it closed it": {ada, "completed", func(c *card) { c.Events[0].Via = "change" }, "open", "not by hand"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newBoardRig(t, tool)
			log, got := r.signOff(open, c.by, c.reason, "", c.meddle)
			if said := r.forge().Said; got.State != c.state || len(said) != 1 || !strings.Contains(said[0], c.says) {
				t.Errorf("the card is %s, said %q\n%s", got.State, said, log)
			}
			// The board job judges it again, also when the card was not reopened.
			f := r.forge()
			f.Cards[0].State = "closed"
			r.set(f)
			if finished, log := r.tick(""); finished {
				t.Errorf("the board job finished the brief:\n%s", log)
			}
		})
	}
	// A card that the workflow's own token opened looks right and approves nothing.
	t.Run("the workflow opens it as itself", func(t *testing.T) {
		t.Parallel()
		p := filepath.Join(filepath.Dir(reconcileWorkflowPath()), "verify-gate-open.yml")
		as := getFile(t, p)
		for _, x := range [][2]string{
			{"issues: read\n", "issues: write\n"}, {"GH_TOKEN: ${{ steps.app-token.outputs.token }}", "GH_TOKEN: ${{ github.token }}"},
			{"DESKREAD_CI_WORKFLOW_TOKEN: ${{ github.token }}", "DESKREAD_CI_WORKFLOW_TOKEN: " + readTokenSentinel},
		} {
			if strings.Count(as, x[0]) != 1 {
				t.Fatalf("%q does not occur once", x[0])
			}
			as = strings.Replace(as, x[0], x[1], 1)
		}
		r := newBoardRig(t, tool)
		if log, c := r.signOff(parseWorkflow(t, []byte(as), p), ada, "completed", "", nil); c.Author.ID == 33 || len(r.forge().Said) != 1 || strings.Contains(r.forge().Said[0], "counts") {
			t.Errorf("a card by %s counts:\n%s", c.Author.Login, log)
		}
		if finished, log := r.tick(""); finished {
			t.Errorf("it finished the brief:\n%s", log)
		}
	})
}

// A close that the workflow itself could not judge is reopened and filed for repair; a problem that
// main had before is no reason to refuse.
func TestSignOffWhenTheJobBreaks(t *testing.T) {
	tool := buildTool(t)
	const ask = `"${RUNNER_TEMP}/bin/statusgen" --root . --close-verify "$brief" --ci-workflow-token > "$out" 2>&1 || rc=$?`
	const lint = `"${RUNNER_TEMP}/bin/statusgen" --root . --lint --base "$base" --forge --ci-workflow-token > "$out" 2>&1 || rc=$?`
	const old = `echo "PROBLEM: alpha/04 (x): old. [r]" > "$out"; rc=1; `
	const before = `--ci-workflow-token > "$before" 2>&1 || true`
	for name, c := range map[string]struct {
		cut, put     string
		state, says  string
		filed, tells bool
	}{
		"no answer at all":         {ask, "exit 7", "open", "broke before it had an answer", true, true},
		"success without a change": {ask, `echo fine > "$out"`, "open", "changed nothing", true, true},
		"the reopen fails":         {`gh issue reopen "$ISSUE" --repo "$REPO" || {`, `false || {`, "closed", "could not be reopened", false, false},
		"a new problem":            {lint, old, "open", "alpha/04 (x): old.", false, true},
		"a problem of before":      {lint, old + "\n" + `echo "PROBLEM: alpha/04 (x): old. [r]" > "${RUNNER_TEMP}/was"`, "closed", "Your sign-off counts", false, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(filepath.Dir(reconcileWorkflowPath()), "verify-gate-close.yml")
			text := getFile(t, p)
			if strings.Count(text, c.cut) != 1 || strings.Count(text, before) != 1 {
				t.Fatalf("%q does not occur once", c.cut)
			}
			text = strings.Replace(text, c.cut, strings.ReplaceAll(c.put, "\n", "\n              "), 1)
			text = strings.Replace(text, before, before+`; [ ! -e "${RUNNER_TEMP}/was" ] || cp "${RUNNER_TEMP}/was" "$before"`, 1)
			closing := parseWorkflow(t, []byte(text), p)
			r := newBoardRig(t, tool)
			if code, log, _ := r.job(stagedJobs(t, "verify-gate-open.yml"), "open", "", nil); code != 0 || len(r.forge().Cards) != 1 {
				t.Fatalf("exit %d, %d cards:\n%s", code, len(r.forge().Cards), log)
			}
			f := r.forge()
			card := &f.Cards[0]
			card.State, card.Events = "closed", append(card.Events, cardEvent{"closed", ada, time.Now().UTC().Format(time.RFC3339), "completed", "hand"})
			if name == "the reopen fails" {
				card.Body = "hello"
			}
			r.set(f)
			event := happened{"github.event.issue.body": card.Body, "github.event.issue.number": strconv.Itoa(card.Number),
				"github.event.sender.login": "ada", "github.event.sender.type": "User"}
			_, log, said := r.job(closing, "judge", "", event)
			maps.Copy(event, said)
			code, more, _ := r.job(closing, "tell", "", event)
			log += more
			f = r.forge()
			filed := len(f.Cards) == 2 && strings.Contains(f.Cards[1].Title, "the workflow broke")
			if (code == 0) != c.tells || f.Cards[0].State != c.state || filed != c.filed || len(f.Said) != 1 || !strings.Contains(f.Said[0], c.says) ||
				strings.Contains(f.Said[0], "A repair issue has been filed.") != c.filed {
				t.Errorf("exit %d, the card is %s, filed %v, said %q\n%s", code, f.Cards[0].State, filed, f.Said, log)
			}
			if got := r.landed(); got != "" {
				t.Errorf("main gained %q", got)
			}
		})
	}
}

// What each of these jobs relies on, taken away: the job must be red and leave main alone.
func TestBoardJobsNeedTheirParts(t *testing.T) {
	tool := buildTool(t)
	for name, c := range map[string]struct{ file, job, old, new string }{
		"the push token reaches the tool":      {"assay-statusgen.yml", "model-autoflip", "env -u BOARD_PUSH_TOKEN ", ""},
		"the job's own token may write":        {"assay-statusgen.yml", "reconcile", "issues: read", "issues: write"},
		"the job's token cannot read changes":  {"assay-statusgen.yml", "reconcile", "      pull-requests: read\n", ""},
		"the job's token cannot read issues":   {"verify-gate-open.yml", "open", "      issues: read\n", ""},
		"the App token cannot push":            {"assay-statusgen.yml", "regen", "permission-contents: write", "permission-issues: write"},
		"the App token cannot open an issue":   {"verify-gate-open.yml", "open", "permission-issues: write", "permission-contents: write"},
		"the roster names no board writer":     {"verify-gate-open.yml", "open", "ASSAY_TRUSTED_BOT_SLUGS: ${{ vars.ASSAY_TRUSTED_BOT_SLUGS }}", "X: y"},
		"the roster has an entry nobody reads": {"verify-gate-open.yml", "open", "ASSAY_BLESS_LOGIN: ${{ vars.ASSAY_BLESS_LOGIN }}", "ASSAY_BLESS_LOGIN: ada"},
		"the lint is not told to be in a job":  {"assay-statusgen.yml", "lint", `--pr "${PR_NUMBER}" --forge --ci-workflow-token`, `--pr "${PR_NUMBER}" --forge`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(filepath.Dir(reconcileWorkflowPath()), c.file)
			from, rest, ok := strings.Cut(getFile(t, p), "\n  "+c.job+":\n")
			if !ok || !strings.Contains(rest, c.old) {
				t.Fatalf("job %s does not say %q", c.job, c.old)
			}
			text := from + "\n  " + c.job + ":\n" + strings.Replace(rest, c.old, c.new, 1)
			r := newBoardRig(t, tool)
			if code, log, _ := r.job(parseWorkflow(t, []byte(text), p), c.job, "", nil); code == 0 || r.landed() != "" || len(r.forge().Cards) > 0 {
				t.Errorf("exit %d, main gained %q\n%s", code, r.landed(), log)
			}
		})
	}
}

// TestDueAsksOnce: the tick at minute 17 always runs the board job; the others only when a card was
// closed, and a question without an answer is no "no".
func TestDueAsksOnce(t *testing.T) {
	requireJobTools(t)
	requireTool(t, "jq")
	job := stagedJobs(t, "assay-statusgen.yml").Jobs["due"]
	for name, c := range map[string]struct {
		tick, answer string
		run, fails   bool
	}{
		"the full tick":     {"17 * * * *", "", true, false},
		"nothing closed":    {"2,32,47 * * * *", "[]", false, false},
		"a card was closed": {"2,32,47 * * * *", `[{"number": 5}]`, true, false},
		"no answer":         {"2,32,47 * * * *", "", false, true},
		"not a list":        {"2,32,47 * * * *", "<html>", false, true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			curl := "#!/bin/sh\ncat > '" + dir + "/config'\necho \"$*\" > '" + dir + "/asked'\n"
			if c.answer == "" {
				curl += "exit 22\n"
			}
			if err := os.WriteFile(filepath.Join(dir, "curl"), []byte(curl+"printf '%s' '"+c.answer+"'\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("bash", "-e", scriptFile(t, job.Steps[0].Run))
			cmd.Env = append(scrubbedEnv(), "PATH="+dir+":"+os.Getenv("PATH"), "TICK="+c.tick, "GH_TOKEN="+readTokenSentinel,
				"GITHUB_API_URL=https://api.example.invalid", "GITHUB_REPOSITORY="+jobRepo, "GITHUB_OUTPUT="+filepath.Join(dir, "out"))
			putFile(t, filepath.Join(dir, "out"), "")
			out, err := cmd.CombinedOutput()
			if run := readOutputs(t, filepath.Join(dir, "out"))["run"] == "true"; run != c.run || (err != nil) != c.fails {
				t.Fatalf("run %v, %v\n%s", run, err, out)
			}
			if c.tick == "17 * * * *" {
				return
			}
			asked := getFile(t, filepath.Join(dir, "asked"))
			if !strings.Contains(asked, "/repos/"+jobRepo+"/issues?labels=verify-gate&state=closed&since=") || strings.Contains(asked+string(out), readTokenSentinel) || !strings.Contains(getFile(t, filepath.Join(dir, "config")), readTokenSentinel) {
				t.Errorf("asked %q", asked)
			}
		})
	}
}
