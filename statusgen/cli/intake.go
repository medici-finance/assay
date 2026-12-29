package cli

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/intake"
	"github.com/medici-finance/assay/statusgen/record"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
)

// rounds bounds how often a lane may ask for more: issues, then commits, then runs, then once more.
const rounds = 6

// shared reports whether the root is a main checkout, which others work in. It is one, too, while
// git cannot tell. A person who has a clone to themselves says so.
func (c *Call) shared(root string) bool {
	if v := c.env("STATUSGEN_SCAN_PRIMARY_OK"); v == "1" || strings.EqualFold(v, "true") {
		return false
	}
	dirs, err := c.gitPaths(root, 2, "--git-dir", "--git-common-dir")
	if err != nil {
		c.note("whether others share this checkout is not known, so it counts as shared: %v", err)
		return true
	}
	return dirs[0] == dirs[1]
}

// signOff reads the comment that arms an unattended lane.
func (c *Call) signOff(t *tree.Tree, rule string) *intake.SignOff {
	raw, err := t.Read("docs/streams/issue-flow/rulings.md")
	if err != nil {
		return nil
	}
	link := intake.SignOffURL(string(raw), rule)
	repo, id, ok := intake.CommentOf(link)
	if !ok {
		return nil
	}
	page, _, _ := strings.Cut(link, "#")
	n, err := strconv.Atoi(page[strings.LastIndexByte(page, '/')+1:])
	if err != nil {
		return &intake.SignOff{Missing: "the link names no issue"}
	}
	need := forge.Need{Repo: repo, Issues: []int{n}, File: c.Snapshot, Workflow: c.Workflow}
	pull := strings.Contains(page, "/pull/") // the forge reads the two kinds by different names
	if pull {
		need.Issues, need.PRs = nil, []int{n}
	}
	f := forge.Load(c.Ctx, need)
	why := "the comment is not there"
	var on *tree.List[tree.Comment]
	if i := f.Issues[n]; i != nil && !pull {
		on = &i.Comments
	} else if p := f.PRs[n]; p != nil && pull {
		on = &p.Comments
	}
	if on != nil {
		said, read := on.All()
		if !read {
			why = "the comments were not read"
		}
		for _, x := range said {
			if strconv.FormatInt(x.ID, 10) == id {
				if x.Internal {
					return &intake.SignOff{Missing: "the comment is an internal one, which only members of the project can read"}
				}
				return &intake.SignOff{By: x.Author, Body: x.Body, Edited: x.Edited}
			}
		}
	}
	for _, w := range f.Missing {
		if w != tree.NotAsked {
			why = w
		}
	}
	return &intake.SignOff{Missing: why}
}

// fill reads the wanted issues in full, each of them once, and puts them into what was read of
// their repository. It reports whether there was anything left to ask.
func (c *Call) fill(repos map[string]*tree.Forge, w intake.Want, asked map[string]bool) (more bool) {
	for repo, nums := range w {
		f := repos[repo]
		nums = slices.DeleteFunc(slices.Clone(nums), func(n int) bool { return f == nil || asked[repo+"#"+strconv.Itoa(n)] })
		if len(nums) == 0 {
			continue
		}
		more = true
		full := forge.Load(c.Ctx, forge.Need{Repo: repo, Issues: nums, History: true, File: c.Snapshot, Workflow: c.Workflow})
		for _, n := range nums {
			asked[repo+"#"+strconv.Itoa(n)] = true
			was, i := f.Issues[n], full.Issues[n]
			if i == nil {
				continue
			}
			if was != nil {
				i.Created, i.Updated, i.States = was.Created, was.Updated, was.States
			}
			f.Issues[n] = i
		}
	}
	return more
}

func (c *Call) openIssues(repos []string) map[string]*tree.Forge {
	out := map[string]*tree.Forge{}
	for _, r := range repos {
		out[r] = forge.Load(c.Ctx, forge.Need{Repo: r, OpenAll: true, File: c.Snapshot, Workflow: c.Workflow})
	}
	return out
}

// scanIssues shows the open issues on the board. The unattended lane does so for the home
// repository only, and only while its sign-off stands.
func scanIssues(unattended bool) func(*Call) int {
	return func(c *Call) int {
		t, err := c.one(want{})
		if err != nil {
			return c.fail("%v", err)
		}
		a := intake.Ask{Unattended: unattended, Shared: c.shared(t.Root), DryRun: c.DryRun}
		if (c.Text["judgments"] == "") != (c.Text["scan-target"] == "") {
			return c.fail("--judgments and --scan-target go together")
		}
		if c.Text["judgments"] != "" {
			a.Publish = c.publish(t)
		}
		if !a.Shared {
			repos := strings.FieldsFunc(t.Config.Opts["ASSAY_SCAN_REPOS"], func(r rune) bool { return strings.ContainsRune(",; \t\r\n", r) })
			if unattended {
				a.SignOff, repos = c.signOff(t, "R-7"), nil
				if t.Config.HomeRepo != "" && a.SignOff != nil && a.SignOff.Missing == "" {
					repos = []string{t.Config.HomeRepo}
				}
			}
			a.Repos = c.openIssues(repos)
			for r, f := range a.Repos {
				if nums := intake.Closed(t, r, f); f.Unread("issues") == "" && len(nums) > 0 {
					read, _ := forge.Load(c.Ctx, forge.Need{Repo: r, Ended: nums, File: c.Snapshot, Workflow: c.Workflow}).ListIssues() // one that is not there stays on the board, and the scan says so
					for _, i := range read {
						f.Issues[i.Number] = i
					}
				}
			}
		}
		p, want := intake.Scan(t, a)
		asked := map[string]bool{}
		for range rounds {
			if !c.fill(a.Repos, want, asked) {
				break
			}
			p, want = intake.Scan(t, a)
		}
		return c.carry(p)
	}
}

// publish says what the scan may show of the recorded judgments. The text is private only when the
// roster marks the target private and the one address the root pushes to is that repository.
func (c *Call) publish(t *tree.Tree) *intake.Publish {
	p := &intake.Publish{Public: true}
	var err error
	if p.Log, err = os.ReadFile(c.Text["judgments"]); errors.Is(err, fs.ErrNotExist) {
		p.Absent = true
	} else if err != nil {
		p.Missing = err.Error()
	}
	target := c.Text["scan-target"]
	private := false
	for name, seen := range t.Config.Repos {
		private = private || strings.EqualFold(name, target) && seen == "private"
	}
	if !private {
		return p
	}
	const host, user = "github.com", "git" + "@" // elsewhere the text stays local
	out, _ := c.git(t.Root, "remote", "get-url", "--push", "--all", "origin")
	at := strings.TrimSuffix(strings.TrimSpace(out), ".git")
	for _, form := range []string{"https://" + host + "/", user + host + ":", "ssh://" + user + host + "/"} {
		if name, ok := strings.CutPrefix(at, form); ok && strings.EqualFold(name, target) {
			p.Public = false
			return p
		}
	}
	p.Fix = "; origin must push to that repository and nowhere else: git config --replace-all remote.origin.pushurl https://" + host + "/" + target + ".git"
	return p
}

// transcribe records what the verifier signed on the home repository's issues.
func transcribe(c *Call) int {
	t, err := c.one(want{})
	if err != nil {
		return c.fail("%v", err)
	}
	home := t.Config.HomeRepo
	v := intake.Verdicts{Shared: c.shared(t.Root), Home: &tree.Forge{}, Trees: map[string]*tree.Tree{}, Key: []byte(cmp.Or(c.env(gate.VerifierKey), t.Config.Opts[gate.VerifierKey]))}
	if p := c.Text["pubkey"]; p != "" {
		if v.Key, err = os.ReadFile(p); err != nil {
			v.KeyMissing = err.Error()
		}
	} else if len(v.Key) == 0 {
		v.KeyMissing = "pass --pubkey or set " + gate.VerifierKey
	}
	repos := map[string]*tree.Forge{}
	if !v.Shared {
		if v.SignOff = c.signOff(t, "R-6"); home != "" && v.SignOff != nil && v.SignOff.Missing == "" {
			repos = c.openIssues([]string{home})
			v.Home = repos[home]
		}
	}
	p, owed := intake.Transcribe(t, v)
	asked := map[string]bool{}
	for range rounds {
		more := c.fill(repos, owed.Issues, asked)
		for _, commit := range owed.Trees {
			more = true
			v.Trees[commit], _ = tree.Load(c.Ctx, tree.Options{Root: t.Root, Rev: commit, Now: t.Now, Repo: t.Repo}) // nil says that it did not read
		}
		for _, r := range owed.Runs {
			more = true
			v.Runs = append(v.Runs, c.again(t, r))
		}
		if !more {
			break
		}
		p, owed = intake.Transcribe(t, v)
	}
	if len(p.Events) > 0 && !c.DryRun {
		if _, err := c.record(t, p.Events); err != nil {
			return c.fail("%v", err)
		}
		if p.Events, err = record.Readable(t, p.Events); err != nil {
			return c.fail("%v", err)
		}
		after, err := c.one(want{})
		if err == nil {
			err = intake.Recorded(after, p)
		}
		if err != nil {
			return c.fail("%v", err)
		}
	}
	return c.carry(p)
}

// again runs checks a verifier answered. One that cannot be run comes back unknown, which the
// lane reads as no.
func (c *Call) again(t *tree.Tree, r intake.Rerun) fact.Event {
	none := fact.Event{Brief: r.Brief, Commit: r.Commit, Run: &fact.Run{}}
	b := t.ByID[r.Brief]
	box := c.runner(t.Root, runner.Netns{}, c.watch)
	box.Name, box.Beside = neighbours(c.Ctx, t)
	box.Owners = owners(t)
	box.Roster, box.RosterAt = t.Config.ForChecks(t.Repo)
	checks, err := t.ScriptedAt(c.Ctx, r.Commit, b.Checks)
	if err == nil {
		var e fact.Event
		if e, err = box.Run(c.Ctx, runner.Request{Brief: r.Brief, Checks: checks, Only: r.Checks, Commit: r.Commit, By: c.self(t)}); err == nil {
			return e
		}
	}
	c.note("%s could not be run again at %s: %v", r.Brief, r.Commit, err)
	for _, k := range b.Checks {
		none.Run.Checks = append(none.Run.Checks, fact.CheckResult{ID: k.ID, Hash: k.Hash(), Result: fact.Unknown})
	}
	return none
}
