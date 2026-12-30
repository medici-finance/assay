package cli

import (
	"bufio"
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/author"
	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/report/milestone"
	"github.com/medici-finance/assay/statusgen/rules"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/scaffold"
	"github.com/medici-finance/assay/statusgen/streamview"
	"github.com/medici-finance/assay/statusgen/tree"
)

// own are the flags that one command reads and hands on as text.
var own = []struct {
	name, use string
	many      bool
}{
	{"stream", "the stream of the new brief", false},
	{"number", "its number; without it the next free one", false},
	{"title", "its title", false},
	{"effort", "S, M or L", false},
	{"depends", "a brief it waits for; repeatable", true},
	{"regulatory", "risk question: yes or no", false},
	{"customer", "risk question: yes or no", false},
	{"irreversible", "risk question: yes or no", false},
	{"sensitive-data", "risk question: yes or no", false},
	{"gate", "refused: the four answers decide it", false},
	{"verify-command", "the command of its first check", false},
	{"shell", "sh, cmd or pwsh", false},
	{"schema", "brief-v4, or legacy for the stream's older one", false},
	{"reader-caps", "a file that says what another reader can read; repeatable", true},
	{"requires-milestone", "<stream>:m-<NN>@<version>; repeatable", true},
	{"shard", "name=glob[,glob], one part of a split; repeatable", true},
	{"head", "the commit to merge", false},
	{"probe", "go-build also builds the merged tree", false},
	{"prs", "saved answer of gh pr list --json number,headRefName,headRefOid,files", false},
	{"milestone", "<cell>:<repo>:<stream>:m-<NN>[@<version>]", false},
	{"tz", "timezone of the days, by its IANA name", false},
	{"as-of", "the last point, RFC 3339; without it now", false},
	{"decision-markers", "file with the text of the issues that are open already", false},
	{"existing-markers", "file with the text of the cards that are open already", false},
	{"judgments", "file of recorded intake judgments, one JSON object a line", false},
	{"scan-target", "owner/name of the repository the scan is committed to", false},
	{"checks", "LIST=REVIEW,...: file with rewritten checks, and what a second reader said of them; repeatable", true},
	{"holds", "file with the open remarks a person decided to hold briefs for; repeatable", true},
	{"answers", "verifyrun: file outside the repository in which a model answers the checks of its class; migrate: file with the answers that questions about briefs got before, repeatable", true},
	{"compared", "file with the changed checks that a second reader found as strict as before; repeatable", true},
	{"delivered", "LIST=REVIEW: file with the merges that carried work and that history does not tie to their brief, and what a second reader said of them; repeatable", true},
	{"earlier", "LIST=REVIEW: file with the briefs whose page was on a branch, under another name or in another repository when their work landed, and what a second reader said of them; repeatable", true},
	{"earlier-from", "owner/name=CLONE: where a repository that --earlier names is checked out; nothing else is read from it; repeatable", true},
	{"words", "file that says who read the checks that speak of a planted fault in words alone, and how; repeatable", true},
	{"own-work", "stream/NN of a brief that the person who merges the conversion delivered himself: --compared names a reader for its checks, and for no others; repeatable", true},
	{"neighbour", "owner/name of a repository that stands next to this one and that neither docs/streams/graph-repos.yaml nor the roster lists; repeatable", true},
	{"for", "the person the run is made for, as the roster names them", false},
	{"why", "why the brief moves, one sentence", false},
	{"reason", "ID=TEXT: why this check changed; one for each changed check", true},
	{"superseded-by", "the brief that carries the work on; repeatable", true},
	{"issue", "owner/name#N; repeatable", true},
	{"body-contains", "only comments that contain this text", false},
	{"pubkey", "file with the verifier's public key", false},
}

// carry prints a plan and writes its files, all in one go; it answers with the plan's own code.
func (c *Call) carry(p tree.Plan) int {
	for _, e := range p.Errs {
		c.warn("%s\n", e)
	}
	if c.DryRun {
		for _, rel := range slices.Sorted(maps.Keys(p.Files)) {
			c.say("--- would write %s\n%s", rel, p.Files[rel])
		}
	} else if err := put(c.Roots[0], p.Files); err != nil {
		c.warn("statusgen: nothing was written: %v\n", err)
		return No
	}
	for _, l := range p.Lines {
		c.say("%s", l)
	}
	return p.Exit
}

// put writes every file or none.
func put(root string, files tree.Files) error {
	was := tree.Files{}
	for _, rel := range slices.Sorted(maps.Keys(files)) {
		at := filepath.Join(root, filepath.FromSlash(rel))
		old, err := os.ReadFile(at)
		if err == nil {
			was[rel] = old
		} else if was[rel] = nil; !errors.Is(err, fs.ErrNotExist) {
			err = fmt.Errorf("%s: %w", rel, err)
			return errors.Join(err, undo(root, was, rel))
		}
		if files[rel] != nil {
			_, err = write(root, rel, string(files[rel]))
		} else if err = os.Remove(at); errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
		if err != nil {
			return errors.Join(err, undo(root, was, rel))
		}
	}
	return nil
}

// undo leaves the file that failed alone: it was not changed.
func undo(root string, was tree.Files, failed string) (err error) {
	delete(was, failed)
	if len(was) > 0 {
		if err = put(root, was); err != nil {
			err = fmt.Errorf("and what was written before could not be put back: %w", err)
		}
	}
	return err
}

func (c *Call) clock() time.Time {
	if c.Now.IsZero() {
		return time.Now().UTC()
	}
	return c.Now
}

func newBrief(c *Call) int {
	t, err := c.one(want{})
	if err != nil {
		return c.fail("%v", err)
	}
	a := author.Ask{Stream: c.Text["stream"], Number: c.Text["number"], Title: c.Text["title"], Effort: cmp.Or(c.Text["effort"], "M"), Gate: c.Text["gate"],
		Command: c.Text["verify-command"], Shell: c.Text["shell"], Schema: c.Text["schema"], Depends: c.Many["depends"], Milestones: c.Many["requires-milestone"],
		Risk: map[string]string{}, Readers: map[string][]byte{}, UUID: uuid()}
	for _, k := range author.RiskKeys {
		a.Risk[k] = c.Text[k]
	}
	if c.Interactive {
		in := bufio.NewScanner(c.In)
		for _, k := range author.RiskKeys {
			c.print("Does this change touch %s? yes or no: ", k)
			if !in.Scan() {
				return c.fail("nobody answered %q, and the gate is decided by all four answers", k)
			}
			a.Risk[k] = in.Text()
		}
	}
	for _, p := range c.Many["reader-caps"] {
		if a.Readers[p], err = os.ReadFile(p); err != nil {
			return c.fail("could-not-check: %v", err)
		}
	}
	if c.Offline {
		a.OpenMissing, a.NoFresh = "--offline", "--offline"
	} else {
		a.Open, a.OpenMissing = c.openPRs(t)
		if _, err := c.git(t.Root, "fetch", "--quiet", "origin", "main"); err != nil {
			a.NoFresh = err.Error()
		} else if a.Fresh, err = c.git(t.Root, "show", "-s", "--format=%cs @ %h", trunk); err != nil {
			a.NoFresh = err.Error()
		}
		a.Fresh = strings.TrimSpace(a.Fresh)
	}
	p := author.NewBrief(t, a)
	if p.Exit == Yes {
		after, err := c.one(want{files: p.Files})
		if err != nil {
			return c.fail("%v", err)
		}
		p = author.Judge(p, t, after)
	}
	return c.carry(p)
}

func (c *Call) openPRs(t *tree.Tree) (out []author.OpenPR, missing string) {
	if t.Repo == "" {
		return nil, "the origin remote names no repository"
	}
	f := forge.Load(c.Ctx, forge.Need{Repo: t.Repo, OpenPRs: true, File: c.Snapshot, Workflow: c.Workflow})
	prs, missing := f.ListPRs("open-prs")
	for area, why := range f.Missing {
		if strings.HasPrefix(area, "change-files ") {
			missing = area + ": " + why
		}
	}
	for _, pr := range prs {
		files, read := pr.Files.All()
		if !read && missing == "" {
			missing = "the files of pull request #" + strconv.Itoa(pr.Number) + " were not read"
		}
		out = append(out, author.OpenPR{Number: pr.Number, Fork: pr.Fork, Files: files, More: pr.MoreFiles})
	}
	return out, missing
}

func uuid() string {
	var b [16]byte
	rand.Read(b[:]) // never fails
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func shardCheck(c *Call) int {
	if (c.Brief == "") == (len(c.Many["shard"]) == 0) {
		return c.fail("shardcheck needs either --brief or --shard")
	}
	t, err := c.one(want{})
	if err != nil {
		return c.fail("%v", err)
	}
	name, parts := "the split", []tree.Shard{}
	if c.Brief != "" {
		b, err := c.runBrief(t)
		if err != nil {
			return c.fail("%v", err)
		}
		name, parts = b.Path, b.Parallel
	}
	for _, s := range c.Many["shard"] {
		p, err := author.ParseShard(s)
		if err != nil {
			return c.fail("--shard: %v", err)
		}
		parts = append(parts, p)
	}
	return c.carry(author.ShardCheck(t, name, parts))
}

func mergeCheck(c *Call) int {
	if p := c.Text["probe"]; p != "" && p != "go-build" {
		return c.fail("--probe knows one probe: go-build")
	}
	root := c.Roots[0]
	if c.Fetch {
		if _, err := c.git(root, "fetch", "--quiet", "origin"); err != nil {
			return c.fail("could-not-check: the base would be as old as the last fetch: %v", err)
		}
	}
	m, err := tree.Merge(c.Ctx, root, cmp.Or(c.Base, trunk), cmp.Or(c.Text["head"], "HEAD"))
	if err != nil {
		return c.fail("could-not-check: %v", err)
	}
	var at [3]*tree.Tree
	for i, rev := range []string{m.Commit, m.Base, m.Head} {
		if at[i], err = tree.Load(c.Ctx, tree.Options{Root: root, Rev: rev, Now: c.Now, Repo: c.Repo}); err != nil {
			return c.fail("could-not-check: %v", err)
		}
		c.trees = append(c.trees, at[i])
	}
	p := author.Probe{Asked: c.Text["probe"] != ""}
	if p.Asked && len(m.Conflicts) == 0 {
		here, mine := author.Modules(at[0]), author.Modules(at[2])
		p.Merged, p.Why = c.builds(root, m.Commit, here)
		broken := slices.DeleteFunc(mine, func(dir string) bool { return p.Merged[dir].Result != fact.Fail })
		if p.Why == "" && len(broken) > 0 {
			p.Head, p.Why = c.builds(root, m.Head, broken)
		}
	} else if p.Asked {
		p.Why = "the texts do not merge"
	}
	return c.carry(author.MergeCheck(m, at[0], at[1], at[2], p))
}

// builds asks the runner which of the modules build at a commit. The answer is about no brief and is
// not recorded; the runner wants a name for its question, and to hear that nobody vouches for it.
func (c *Call) builds(root, commit string, modules []string) (map[string]author.Built, string) {
	if len(modules) == 0 {
		return nil, ""
	}
	why := map[string]string{}
	r := c.runner(root, runner.Netns{}, func(o runner.Observation) { why[o.Check] = strings.TrimSpace(o.Why + " " + o.Tail) })
	if t, err := c.one(want{}); err == nil { // without it no module is downloaded
		r.Owners = owners(t)
	}
	e, err := r.Run(c.Ctx, runner.Request{Brief: "mergecheck/0", Checks: author.BuildProbe(modules), Commit: commit, By: fact.Actor{Kind: "unknown"}})
	if err != nil {
		return nil, err.Error()
	}
	out := map[string]author.Built{}
	for _, dir := range modules { // one that the runner did not get to has no result
		out[dir] = author.Built{}
	}
	for _, res := range e.Run.Checks {
		b := author.Built{Result: res.Result, Output: res.Output, Why: why[res.ID]}
		if res.Exit != nil {
			b.Exit = *res.Exit
		}
		out[res.ID] = b
	}
	return out, ""
}

func previewStamps(c *Call) int {
	t, err := c.one(want{base: cmp.Or(c.Base, trunk)})
	if err != nil {
		return c.fail("could-not-check: %v", err)
	}
	return c.carry(author.PreviewStamps(t))
}

func withdrawalAudit(c *Call) int {
	raw, err := os.ReadFile(c.Text["prs"])
	if err != nil {
		return c.fail("could-not-check: --prs: %v", err)
	}
	t, err := c.one(want{})
	if err != nil {
		return c.fail("could-not-check: %v", err)
	}
	return c.carry(author.WithdrawalAudit(t, raw))
}

func milestoneReport(c *Call) int {
	q := milestone.Request{Milestone: c.Text["milestone"], Zone: c.Text["tz"], AsOf: c.clock(), Reads: c.reads()}
	if at := c.Text["as-of"]; at != "" {
		var err error
		if q.AsOf, err = time.Parse(time.RFC3339, at); err != nil {
			return c.fail("--as-of: %v", err)
		}
	}
	if q.Milestone == "" || q.Zone == "" || q.AsOf.After(c.clock()) {
		return c.fail("milestone-report needs --milestone and --tz, and --as-of may not be in the future")
	}
	t, err := c.one(want{})
	if err != nil {
		return c.fail("could-not-check: %v", err)
	}
	r, err := milestone.Report(c.Ctx, t, q)
	var raw []byte
	if err == nil {
		raw, err = streamview.EncodeMilestoneReport(r)
	}
	if err != nil {
		return c.fail("could-not-check: %v", err)
	}
	_, _ = c.Out.Write(raw)
	return Yes
}

// reads is what this build says of itself to other tools.
func (c *Call) reads() readercaps.Advertisement {
	var names []string
	for _, s := range rules.Schemas {
		names = append(names, s.Name)
	}
	return readercaps.Advertisement{Schema: readercaps.AdvertisementSchema, Provider: "statusgen", Version: c.Version,
		Operations: []readercaps.Operation{
			{Operation: "syntax", Schemas: names, Semantics: []string{}},
			{Operation: "preflight", Schemas: []string{readercaps.RequirementsSchema}, Semantics: []string{"required-semantics-v1"}},
		}}
}

func initialize(c *Call) int {
	switch {
	case len(c.Args) == 1 && c.set["root"] || len(c.Roots) > 1:
		return c.fail("init takes one repository, as --root or as an argument")
	case len(c.Args) == 1:
		c.Roots = c.Args
	}
	host, err := scaffold.Forge(c.Text["forge"])
	if err != nil {
		return c.fail("%v", err)
	}
	return scaffold.Init{Root: c.Roots[0], Forge: host, DryRun: c.DryRun, Version: c.Version, Out: c.Out, Err: c.Err}.Run()
}

// watchdog says whether STATUS.md is still being written, and prints the issue to file. The commit
// date counts; a file outside git has only its own time.
func watchdog(c *Call) int {
	if len(c.Roots) > 1 {
		return c.fail("the watchdog looks at one --root at a time")
	}
	root := c.Roots[0]
	var at time.Time
	out, failed := c.git(root, "log", "-1", "--format=%cI", "--", "STATUS.md")
	if failed == nil {
		at, _ = time.Parse(time.RFC3339, strings.TrimSpace(out))
	} else if tree.NoRepo(root, failed.Error()) {
		failed = nil
	} else {
		c.note("when STATUS.md was last committed is not known: %v", failed)
	}
	if fi, err := os.Stat(filepath.Join(root, "STATUS.md")); at.IsZero() && err == nil && failed == nil {
		at = fi.ModTime()
	}
	return c.carry(cards.Watchdog(root, at, c.clock()))
}

func signoffDigest(c *Call) int {
	t, err := c.one(want{})
	var judge cards.Judge
	if err == nil && t.Forge == nil && strings.EqualFold(c.env("GITHUB_ACTIONS"), "true") {
		// Whether a brief waits can hang on what stands on the forge, and nobody checks a job that says "nothing waits".
		err = errors.New("the forge was not asked: a job reads this queue with --forge")
	}
	if err == nil {
		judge = gate.New(t)
	}
	d := cards.Queue(t, judge, c.clock(), err)
	if !c.JSON {
		c.say("%s", strings.TrimRight(d.Text(c.clock()), "\n"))
	} else if code := c.pretty(d); code != Yes {
		return code
	}
	if d.State == "could-not-check" {
		return Unchecked
	}
	return Yes
}

// issues prints the cards of one kind that are not open yet, for the job that opens them.
func issues(k cards.Kind, markers string) func(*Call) int {
	return func(c *Call) int {
		var open []byte
		if at := c.Text[markers]; at != "" {
			var err error
			if open, err = os.ReadFile(at); err != nil {
				return c.fail("--%s: %v", markers, err)
			}
		}
		t, err := c.one(want{base: "HEAD", whole: true}) // the card links to the commit it was made from
		if err != nil {
			return c.fail("%v", err)
		}
		// A failed read would drop cards from the list, and a person would never be asked.
		for _, area := range []string{"all", "cards"} {
			if t.Forge != nil && t.Forge.Asked(area) && t.Forge.Missing[area] != "" {
				return c.fail("could-not-check: the forge was not read, so nobody knows which cards are due (%s: %s); run it again", area, t.Forge.Missing[area])
			}
		}
		asked := t.Forge != nil && t.Forge.Asked("cards")
		g := gate.New(t)
		if k.SignOff() && asked {
			there, err := g.Raised()
			if err != nil {
				return c.fail("could-not-check: %v", err)
			}
			open = append(open, there...)
		}
		due := cards.Plan(t, k, string(open), g)
		if k.SignOff() && !asked && (t.Forge == nil || len(due) > 0) && strings.EqualFold(c.env("GITHUB_ACTIONS"), "true") {
			// The job that still calls it this way opens the cards itself, and a close of those counts for nothing.
			return c.fail("could-not-check: a job lists sign-off cards only with --forge, and opens them as the App that the roster names")
		}
		return c.pretty(due)
	}
}
