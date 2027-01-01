// Package forge takes one snapshot of pull requests, issues, comments and branches, before
// any rule runs. It only reads. What could not be read is named in Missing, so a failed
// read is never an empty answer.
package forge

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/medici-finance/assay/deskcore/ownprogram"
	"github.com/medici-finance/assay/forgeread"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/statusgen/workref/trailers"
)

// Schema is the version of the snapshot file.
const Schema = 1

// Need says what the caller will ask about.
type Need struct {
	Repo     string           // owner/name
	File     string           // read this snapshot instead of the forge
	Issues   []int            // read these with their comments
	PRs      []int            // read these with their comments, reviews and body history
	Merges   []int            // the same without the comments: nobody is asked there
	Told     []int            // read the comments of these pull requests: who ran the checks may say so there
	ToldBy   []string         // the same for those that hold these commits, whose number nothing here gives
	Commits  []string         // read who the forge says made these
	OpenAll  bool             // list every open issue
	Merged   bool             // list merged pull requests
	Labelled bool             // list the issues that report a bug and those that ask a person, closed ones too
	OpenPRs  bool             // list open pull requests
	Files    bool             // with OpenPRs, the files of each
	History  bool             // read the edits and the label log of Issues too
	Edits    []int            // read these like Issues, and whether their text was edited
	Labels   []int            // read these with their label log, and without their comments
	Ended    []int            // read whether these are closed, by whom and as what, and their labels
	Others   map[string][]int // the same for issues of other repositories; a job has no token for them
	Branches bool
	Heads    *tree.Forge                 // the branches, where the caller read them already
	Holds    func(branch string) bool    // with the branches, read the pull requests made from those that hold a brief
	Names    func(ref string) bool       // with Merged, read those that name one of these briefs like Merges
	Hears    func(ref string) bool       // the same, like Told
	Inside   func(merge string) []string // what a merge brought in, to ask who wrote it when a pull request names one that Hears
	Cards    []string                    // read the sign-off cards, open or closed, whose title names one of these
	Weighs   func(label string) bool     // whether it matters how this label was taken off; nil: it always does
	Now      time.Time
	Workflow bool // in a CI job: read with the job's own token, which reaches this repository only

	Receipt *Receipt // keep here what each read was answered; nil keeps nothing

	// Run reads one envelope; nil runs the installed read verb.
	Run func(ctx context.Context, name string, args ...string) ([]byte, error)
}

// Snapshot is the file form of one read.
type Snapshot struct {
	Schema int         `json:"schema"`
	Repo   string      `json:"repo"`
	Forge  *tree.Forge `json:"forge"`
}

// Load never fails: what went wrong is in Missing, and a file that cannot be used misses
// everything.
func Load(ctx context.Context, n Need) *tree.Forge {
	if n.File != "" {
		f, err := ReadFile(n.File, n.Repo)
		if err != nil {
			f = empty(n.Now)
			f.Missing["all"] = err.Error()
		}
		n.heads(f)
		return f
	}
	used := usage{}
	r := n.reader(&used)
	n.heads(r.f)
	r.all(ctx)
	r.f.Used = used.String()
	return r.f
}

func (n Need) reader(used *usage) *reader {
	r := &reader{Need: n, f: empty(n.Now)}
	if r.Run == nil {
		r.Run = run
	}
	do := r.Run
	r.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name != "deskread" {
			raw, err := do(ctx, name, args...)
			n.Receipt.add(ctx, name, args, raw, err)
			return raw, err
		}
		if r.Workflow {
			args = append(args, "--ci-workflow-token")
		}
		if raw := r.none.answer(r.Repo, args); raw != nil {
			used.add(raw)
			return raw, nil
		}
		raw, err := do(ctx, name, args...)
		used.add(raw)
		if err == nil {
			r.none.heard(r.Repo, raw)
		}
		n.Receipt.add(ctx, name, args, raw, err)
		return raw, err
	}
	return r
}

// heads takes over the branches that the caller read.
func (n Need) heads(f *tree.Forge) {
	if n.Heads == nil {
		return
	}
	f.Branches, f.Tips = n.Heads.Branches, n.Heads.Tips
	delete(f.Missing, "branches")
	if why := n.Heads.Missing["branches"]; why != "" {
		f.Missing["branches"] = why
	}
}

// usage adds up what the reads cost, so that somebody sees the forge's limit coming.
type usage struct{ reads, silent, requests, alone, left int }

func (u *usage) add(raw []byte) {
	var env struct {
		Usage *struct {
			Requests  int  `json:"requests"`
			Alone     int  `json:"alone"`
			Remaining *int `json:"remaining"`
		} `json:"usage"`
	}
	u.reads++
	if json.Unmarshal(raw, &env) != nil || env.Usage == nil {
		u.silent++
		return
	}
	u.requests, u.alone = u.requests+env.Usage.Requests, u.alone+env.Usage.Alone
	if n := env.Usage.Remaining; n != nil && (u.left == 0 || *n+1 < u.left) {
		u.left = *n + 1 // one more, so that 0 is "not said"
	}
}

func (u usage) String() string {
	if u.reads == 0 {
		return "the forge was not asked anything"
	}
	s := fmt.Sprintf("the forge was asked with %d request(s) in %d read(s)", u.requests, u.reads)
	if u.silent > 0 {
		s = fmt.Sprintf("the forge was asked in %d read(s); %d of them did not say how many requests they took, the others took %d", u.reads, u.silent, u.requests)
	}
	if u.alone > 0 {
		s += fmt.Sprintf("; %d item(s) were read one by one", u.alone)
	}
	if u.left > 0 {
		s += fmt.Sprintf("; %d are left this hour", u.left-1)
	}
	return s
}

func empty(at time.Time) *tree.Forge {
	return &tree.Forge{PRs: map[int]*tree.PR{}, Issues: map[int]*tree.Issue{}, Missing: map[string]string{}, At: at}
}

// ReadFile reads a snapshot and refuses one that is not a snapshot of this repository.
func ReadFile(path, repo string) (*tree.Forge, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var s Snapshot
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("the forge snapshot does not parse: %w", err)
	}
	switch {
	case s.Schema != Schema:
		return nil, fmt.Errorf("the forge snapshot has schema %d, this build reads %d", s.Schema, Schema)
	case repo == "" || !strings.EqualFold(s.Repo, repo):
		return nil, fmt.Errorf("the forge snapshot is of %q, not %q", s.Repo, repo)
	case s.Forge == nil:
		return nil, errors.New("the forge snapshot is empty")
	}
	if err := sound(s.Forge); err != nil {
		return nil, err
	}
	for _, repo := range slices.Sorted(maps.Keys(s.Forge.Elsewhere)) {
		o := s.Forge.Elsewhere[repo]
		if o == nil || repo != strings.ToLower(repo) || len(o.Elsewhere) > 0 {
			return nil, fmt.Errorf("the forge snapshot does not say what it read of %q", repo)
		} else if err := sound(o); err != nil {
			return nil, err
		}
	}
	return s.Forge, nil
}

// sound fills in what was left out and refuses an item under a wrong number.
func sound(f *tree.Forge) error {
	base := empty(f.At)
	if f.PRs == nil {
		f.PRs = base.PRs
	}
	if f.Issues == nil {
		f.Issues = base.Issues
	}
	if f.Missing == nil {
		f.Missing = base.Missing
	}
	for n, p := range f.PRs {
		if p == nil || p.Number != n {
			return fmt.Errorf("the forge snapshot files a pull request under the wrong number %d", n)
		}
	}
	for n, i := range f.Issues {
		if i == nil || i.Number != n {
			return fmt.Errorf("the forge snapshot files an issue under the wrong number %d", n)
		}
	}
	return nil
}

// Encode is the file form of a snapshot.
func Encode(repo string, f *tree.Forge) ([]byte, error) {
	b, err := json.MarshalIndent(Snapshot{Schema, repo, f}, "", " ")
	return append(b, '\n'), err
}

func run(ctx context.Context, name string, args ...string) ([]byte, error) {
	var cmd *exec.Cmd
	switch name {
	case "deskgit":
		cmd = exec.CommandContext(ctx, "deskgit", args...)
	case "deskread":
		cmd = exec.CommandContext(ctx, "deskread", args...)
	default:
		return nil, fmt.Errorf("%s does not read the forge", name)
	}
	if err := Own(cmd); err != nil {
		return nil, err
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if out.Len() > 0 {
		return out.Bytes(), nil // a partial read exits non-zero and still says what it read
	}
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w: %s", name, args[0], err, Said(errb.String()))
	}
	return nil, fmt.Errorf("%s %s answered nothing", name, args[0])
}

// Own makes cmd start the program of that name in this one's install folder, or says where it is
// missing. Every approval is read through these programs, so whatever else has the name on PATH
// must not answer.
func Own(cmd *exec.Cmd) error {
	p, err := ownprogram.Find(cmd.Args[0])
	if err != nil {
		return fmt.Errorf("%s is started only from the folder of statusgen itself: %w", cmd.Args[0], err)
	}
	cmd.Path, cmd.Err = p, nil
	return nil
}

var ownWords = regexp.MustCompile(`^(?:desk[a-z]+: )?((?:refused|could-not-check|unverifiable|disabled)\b.*)`)

// Said is what a desk tool wrote about its own failure. Anything else in its output may be text
// from the forge, which anybody can write, so it is not passed on.
func Said(stderr string) string {
	for line := range strings.Lines(stderr) {
		if m := ownWords.FindStringSubmatch(line); m != nil {
			return plain(m[1])
		}
	}
	return "it gave no reason of its own"
}

// plain keeps a reason on one line and short, and leaves out what would act on a terminal.
func plain(why string) string {
	why = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, strings.TrimSpace(why))
	if r := []rune(why); len(r) > 300 {
		why = string(r[:300]) + "…"
	}
	return why
}

type reader struct {
	Need
	f     *tree.Forge
	seen  map[string]listing      // the pull requests, by the state that was asked for
	held  map[string]map[int]item // what a record gave already, by kind, flag and number
	none  refusal
	whole []int // of Issues, those of which every kind is asked
}

// lost notes that a whole read failed, and not only the answer about one thing.
func (r *reader) lost(kind, area, why string) {
	why = plain(why)
	if area != "" {
		r.f.Missing[area] = why
	}
	if said := kind + ": " + why; !slices.Contains(r.f.Down, said) {
		r.f.Down = append(r.f.Down, said)
	}
}

// all makes one invocation per kind, each for the whole set.
func (r *reader) all(ctx context.Context) {
	if r.Repo == "" {
		r.f.Missing["all"] = "the repository is not known, so nothing can be read about it"
		return
	}
	// What nobody asked for is not known either; each read below takes its own word back.
	for area, asked := range map[string]bool{"issues": r.OpenAll, "prs": r.Merged, "open-prs": r.OpenPRs, "cards": len(r.Cards) > 0, "branches": r.Branches || r.Heads != nil, tree.BugIssues: r.Labelled, tree.DecisionIssues: r.Labelled} {
		if !asked {
			r.f.Missing[area] = tree.NotAsked
		}
	}
	if r.OpenAll {
		r.openIssues(ctx)
	}
	if r.Labelled {
		r.f.Bugs = r.listed(ctx, bugLabel, tree.BugIssues, "bug issues")
		r.f.Decisions = r.listed(ctx, decisionLabel, tree.DecisionIssues, "questions to a person")
	}
	if r.Merged {
		r.merged(ctx)
	}
	if r.OpenPRs {
		r.openChanges(ctx)
	}
	signOffs := r.signOffs(ctx)
	signOffs = slices.Concat(signOffs, r.Edits)
	r.Issues = append(slices.Clone(r.Issues), signOffs...)
	r.whole = signOffs
	r.record(ctx, "issue-record", "--issue", slices.Concat(r.Issues, r.Labels, r.Ended))
	r.items(ctx, "issue", "--issue", slices.Concat(r.Issues, r.Labels, r.Ended), r.issue)
	r.pulls(ctx, slices.Concat(r.Issues, r.Ended))
	r.items(ctx, "comments", "--issue", slices.DeleteFunc(slices.Clone(r.Issues), r.isPull), r.issueComments)
	r.items(ctx, "issue-states", "--issue", slices.DeleteFunc(slices.Concat(signOffs, r.Ended), r.isPull), r.states)
	if r.History {
		signOffs = r.Issues
	}
	open := slices.DeleteFunc(slices.Clone(r.Labels), func(n int) bool { // a label that the issue shows settles it
		i := r.f.Issues[n]
		return r.Weighs != nil && i != nil && slices.ContainsFunc(i.Labels, r.Weighs)
	})
	r.history(ctx, signOffs, r.labels(ctx, slices.Concat(signOffs, open)))
	all := slices.Concat(r.PRs, r.Merges)
	r.record(ctx, "change-record", "--change", all)
	r.items(ctx, "change", "--change", all, r.change)
	if open := slices.DeleteFunc(slices.Clone(r.PRs), func(n int) bool { return !r.either(n) }); len(open) > 1 &&
		!slices.ContainsFunc(open, func(n int) bool { return r.f.Issues[n] != nil || r.f.PRs[n] != nil }) {
		r.lost("change", "", r.f.Missing["change change "+strconv.Itoa(open[0])])
	}
	r.items(ctx, "comments", "--change", slices.Concat(r.PRs, r.Told), r.changeComments)
	r.items(ctx, "reviews", "--change", all, r.reviews)
	r.items(ctx, "change-trust", "--change", all, r.bodyHistory)
	r.commits(ctx)
	r.toldBy(ctx)
	r.elsewhere(ctx)
	if r.Branches {
		raw, err := r.Run(ctx, "deskgit", "heads", "--repo", r.Repo)
		var heads forgeread.HeadsEnvelope
		if err == nil {
			heads, err = forgeread.ParseHeadsEnvelope(raw, r.Repo)
		}
		if err != nil {
			r.lost("heads", "branches", err.Error())
		} else {
			r.f.Branches, r.f.Tips = Heads(heads)
		}
		delete(r.seen, "open") // made needs a list that is younger than the branches
	}
	r.made(ctx)
}

// Heads is a branch advertisement as the tree holds it: the names, and where each branch stands.
func Heads(env forgeread.HeadsEnvelope) (names tree.List[string], tips tree.List[tree.Tip]) {
	names.Add()
	for _, h := range env.Heads {
		name := strings.TrimPrefix(h, "refs/heads/")
		names.Add(name)
		if tip := env.Tips[h]; tip != "" {
			tips.Add(tree.Tip{Branch: name, SHA: tip})
		}
	}
	return names, tips
}

// made reads the pull requests that were made from the branches that hold a brief, so that the board
// can tell a branch whose work is over. The open ones are listed after the branches, so that one opened
// for a push in between is among them. A failure is only noted here, because the claims
// then stay and nothing is decided on them.
func (r *reader) made(ctx context.Context) {
	heads, read := r.f.Branches.All()
	if !read || r.Holds == nil {
		return
	}
	left := map[string]bool{}
	for _, h := range heads {
		if r.Holds(h) {
			left[h] = true
		}
	}
	found := tree.Read[tree.BranchPR]()
	for _, state := range []string{"open", "merged", "closed"} { // one with an open pull request needs no other
		if len(left) == 0 {
			break
		}
		l, err := r.list(ctx, state)
		if err == nil && l.Incomplete && state == "open" {
			err = errors.New("there are more open pull requests than one read returns")
		}
		if err != nil {
			r.f.Missing[tree.BranchPRs] = plain(err.Error())
			return
		}
		if l.Incomplete {
			r.f.Missing[tree.OlderBranchPRs] = "only the finished pull requests that changed last were read"
		}
		over := map[string]bool{}
		for _, c := range l.Changes {
			if !left[c.HeadRef] {
				continue
			}
			from := c.CrossRepo
			if from == "same" && c.HeadRepo != "" && !strings.EqualFold(c.HeadRepo, r.Repo) {
				from = "" // the forge says two things
			}
			p := tree.BranchPR{Number: c.Number, Branch: c.HeadRef, Commit: c.HeadSHA, Merge: c.MergeCommitSHA, State: strings.ToUpper(c.State), From: from, Into: c.BaseRef}
			if c.Author != nil {
				p.Author = c.Author.actor()
			}
			found.Add(p)
			over[c.HeadRef] = over[c.HeadRef] || p.State == "OPEN" && from != "fork"
		}
		maps.DeleteFunc(left, func(h string, _ bool) bool { return over[h] })
	}
	r.f.Made = found
}

// pulls reads those of the numbers that turned out to be pull requests: "#5" does not say which it is.
func (r *reader) pulls(ctx context.Context, nums []int) {
	r.items(ctx, "change", "--change", slices.DeleteFunc(slices.Clone(nums), func(n int) bool {
		return !r.isPull(n) || r.f.PRs[n] != nil || slices.Contains(r.PRs, n) || slices.Contains(r.Merges, n)
	}), r.change)
}

// isPull: the read of issues said that this number is a pull request.
func (r *reader) isPull(n int) bool {
	return strings.Contains(r.f.Missing["issue issue "+strconv.Itoa(n)], tree.IsAChange)
}

// elsewhere reads the state and the labels, and keeps no text: the board that shows them may be public
// where the other repository is not. What fails there says nothing about the reads of this repository.
func (r *reader) elsewhere(ctx context.Context) {
	if r.Workflow {
		return
	}
	for _, repo := range slices.Sorted(maps.Keys(r.Others)) {
		o := &reader{Need: Need{Repo: repo, Ended: r.Others[repo], Run: r.Run}, f: empty(r.f.At)}
		o.items(ctx, "issue", "--issue", o.Ended, o.issue)
		o.pulls(ctx, o.Ended)
		closed := slices.DeleteFunc(slices.Clone(o.Ended), func(n int) bool { return o.f.Issues[n] == nil || !strings.EqualFold(o.f.Issues[n].State, "closed") })
		o.items(ctx, "issue-states", "--issue", closed, o.states)
		for _, i := range o.f.Issues {
			i.Title, i.Body, i.Author = "", "", fact.Actor{}
			states, read := i.States.All()
			for k := range states {
				states[k].By = fact.Actor{}
			}
			if read {
				i.States = tree.Read(states...)
			}
		}
		for n, p := range o.f.PRs {
			o.f.PRs[n] = &tree.PR{Number: n, State: p.State, MergedAt: p.MergedAt, Into: p.Into}
		}
		if r.f.Elsewhere == nil {
			r.f.Elsewhere = map[string]*tree.Forge{}
		}
		r.f.Elsewhere[repo] = o.f
	}
}

// toldBy reads the pull requests that only the read of a commit names, as after a merge that
// wrote no commit of its own.
func (r *reader) toldBy(ctx context.Context) {
	var nums []int
	for _, h := range r.ToldBy {
		if c := r.f.Commits[h]; c != nil {
			changes, read := c.Changes.All()
			if !read {
				continue // the gate finds the same and says so
			}
			for _, ch := range changes {
				nums = append(nums, ch.Number)
			}
		}
	}
	r.record(ctx, "change-record", "--change", nums)
	r.items(ctx, "change", "--change", nums, r.change)
	r.items(ctx, "comments", "--change", nums, r.changeComments)
}

func (r *reader) openIssues(ctx context.Context) {
	// The labels say what is work, and what waits for a person.
	raw, err := r.live(ctx, "issues", "--repo", r.Repo)
	if err != nil {
		r.lost("issues", "issues", err.Error())
		return
	}
	res, err := forgeread.ParseIssuesEnvelope(raw, []string{r.Repo})
	if err != nil {
		r.lost("issues", "issues", err.Error())
		return
	}
	for _, u := range res.Unavailable {
		r.lost("issues", "issues", u.Reason)
	}
	for _, i := range res.Issues[r.Repo] {
		up, _ := time.Parse(time.RFC3339, i.UpdatedAt)
		r.f.Issues[i.Number] = &tree.Issue{Number: i.Number, Title: i.Title, State: i.State, Labels: i.Labels,
			Author: account{i.AuthorLogin, i.AuthorID, i.AuthorType}.actor(), Created: i.Created(), Updated: up}
	}
}

type account struct {
	Login string `json:"login"`
	ID    int64  `json:"id"`
	Type  string `json:"type"`
}

// actor keeps the forge's own word for the account type; anything it does not say stays unknown.
func (a account) actor() fact.Actor {
	kind := "unknown"
	switch strings.ToLower(a.Type) {
	case "user":
		kind = "human"
	case "bot":
		kind = "app"
	}
	if strings.HasSuffix(strings.ToLower(a.Login), "[bot]") {
		kind = "app"
	}
	if a.half() {
		a.ID = 0
	}
	return fact.Actor{Login: a.Login, UID: a.ID, Kind: kind}
}

// half says that the forge gave a number and no name. Of a deleted account it gives neither.
func (a account) half() bool { return a.Login == "" && a.ID != 0 }

// errHalf fails the read of a whole list, because a later entry can change what an earlier one says.
var errHalf = errors.New("the read gave an account by its number and not by its name")

type change struct {
	Number         int      `json:"number"`
	State          string   `json:"state"`
	HeadSHA        string   `json:"headSha"`
	HeadRef        string   `json:"headRef"`
	Title          string   `json:"title"`
	Body           string   `json:"body"`
	BaseRef        string   `json:"baseRef"`
	CrossRepo      string   `json:"crossRepo"`
	HeadRepo       string   `json:"headRepo"`
	CreatedAt      string   `json:"createdAt"`
	UpdatedAt      string   `json:"updatedAt"`
	MergedAt       string   `json:"mergedAt"`
	MergeCommitSHA string   `json:"mergeCommitSha"`
	Author         *account `json:"author"`
}

func (r *reader) put(c change) error {
	pr := r.f.PRs[c.Number]
	if pr == nil {
		pr = &tree.PR{Number: c.Number}
		r.f.PRs[c.Number] = pr
	}
	pr.Title, pr.Body, pr.State, pr.Head, pr.Into, pr.HeadSHA = c.Title, c.Body, c.State, c.HeadRef, c.BaseRef, c.HeadSHA
	pr.Briefs, pr.Fork = Briefs(c.Body), pr.Fork || c.CrossRepo == "fork"
	if c.MergeCommitSHA != "" {
		pr.Merge = c.MergeCommitSHA
	}
	if c.Author != nil {
		pr.Author = c.Author.actor()
	}
	var err error
	if c.MergedAt != "" {
		pr.MergedAt, err = time.Parse(time.RFC3339, c.MergedAt)
	}
	return err
}

func (r *reader) merged(ctx context.Context) {
	for _, n := range r.changes(ctx, "merged", "prs") {
		// The list does not say whether a text was edited after the merge, so what names a brief is read whole.
		if p := r.f.PRs[n]; p != nil && r.Names != nil && slices.ContainsFunc(p.Briefs, func(id fact.ID) bool { return r.Names(string(id)) }) {
			r.Merges = append(r.Merges, n)
			if r.Hears != nil && slices.ContainsFunc(p.Briefs, func(id fact.ID) bool { return r.Hears(string(id)) }) {
				r.Told = append(r.Told, n)
				if r.Inside != nil && p.Merge != "" {
					r.Commits = append(r.Commits, r.Inside(p.Merge)...)
				}
			}
		}
	}
}

// listing is the answer about the pull requests in one state, those that changed last first.
type listing struct {
	Repo       string   `json:"repo"`
	Changes    []change `json:"changes"`
	Incomplete bool     `json:"incomplete"`
}

// list asks once for the pull requests in one state.
func (r *reader) list(ctx context.Context, state string) (l listing, err error) {
	if l, there := r.seen[state]; there {
		return l, nil
	}
	var env struct {
		Schema  int                     `json:"schema"`
		Repos   []listing               `json:"repos"`
		Partial []forgeread.Unavailable `json:"partial"`
	}
	if err := r.ask(ctx, &env, &env.Schema, "changes", "--repo", r.Repo, "--state", state); err != nil {
		return l, err
	}
	err = errors.New("the read answered nothing for this repository")
	for _, u := range env.Partial {
		err = errors.New(u.Reason)
	}
	for _, rp := range env.Repos {
		if strings.EqualFold(rp.Repo, r.Repo) {
			l.Changes, l.Incomplete, err = append(l.Changes, rp.Changes...), l.Incomplete || rp.Incomplete, nil
		}
	}
	if err == nil {
		if r.seen == nil {
			r.seen = map[string]listing{}
		}
		r.seen[state] = l
	}
	return l, err
}

// changes lists the pull requests in one state and returns their numbers.
func (r *reader) changes(ctx context.Context, state, area string) (nums []int) {
	l, err := r.list(ctx, state)
	if err != nil {
		r.lost("changes", area, err.Error())
		return nil
	}
	if l.Incomplete && state == "merged" {
		// A long-lived repository always has more. What is here can be used; what is not here is not known.
		r.f.Missing[tree.OlderPRs] = "only the " + strconv.Itoa(len(l.Changes)) + " merged pull requests that changed last were read"
	} else if l.Incomplete {
		r.f.Missing[area] = "there are more " + state + " pull requests than one read returns"
	}
	for _, c := range l.Changes {
		if err := r.put(c); err != nil {
			r.f.Missing[area] = err.Error()
		}
		nums = append(nums, c.Number)
	}
	return nums
}

// ask runs one read of the forge into env, which holds the schema.
func (r *reader) ask(ctx context.Context, env any, schema *int, args ...string) error {
	raw, err := r.Run(ctx, "deskread", args...)
	if err != nil {
		return err
	}
	return decode(raw, env, schema)
}

// live runs one read of a list whose labels decide what is dispatched or trusted. deskread may
// otherwise answer from a list that it keeps, in which a label that the forge served late can be
// missing for up to 12 hours. The lists of pull requests, which carry no label here, and the label
// histories, whose last event each read confirms, are asked for without it. A job keeps nothing.
func (r *reader) live(ctx context.Context, args ...string) ([]byte, error) {
	if r.Workflow {
		return r.Run(ctx, "deskread", args...)
	}
	raw, err := r.Run(ctx, "deskread", append(slices.Clone(args), "--live")...)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == exitRefused {
		return r.Run(ctx, "deskread", args...) // one that is too old to know the word keeps nothing either
	}
	return raw, err
}

// exitRefused is how deskread ends when it refuses its command line, before it reads anything.
const exitRefused = 5

func decode(raw []byte, env any, schema *int) error {
	if err := json.Unmarshal(raw, env); err != nil {
		return fmt.Errorf("the forge read does not parse: %w", err)
	}
	if *schema != forgeread.EnvelopeSchema {
		return fmt.Errorf("the forge read has schema %d, this build reads %d", *schema, forgeread.EnvelopeSchema)
	}
	return nil
}

type item struct {
	Repo     string            `json:"repo"`
	Number   int               `json:"number"`
	Reason   string            `json:"reason"`
	Failed   map[string]string `json:"failed"` // of a record: why it lacks one of its kinds
	Comments *[]struct {
		AuthorLogin string `json:"authorLogin"`
		AuthorID    int64  `json:"authorId"`
		AuthorType  string `json:"authorType"`
		CreatedAt   string `json:"createdAt"`
		UpdatedAt   string `json:"updatedAt"`
		Body        string `json:"body"`
		DatabaseID  int64  `json:"databaseId"`
		Internal    bool   `json:"internal"`
	} `json:"comments"`
	Issue *struct {
		State  string   `json:"state"`
		Title  string   `json:"title"`
		Body   string   `json:"body"`
		Labels []string `json:"labels"`
		Author *account `json:"author"`
	} `json:"issue"`
	Change        *change `json:"change"`
	ChangeCommits *struct {
		Complete bool      `json:"complete"`
		Commits  *[]signed `json:"commits"`
	} `json:"changeCommits"`
	Reviews *[]struct {
		AuthorLogin string `json:"authorLogin"`
		AuthorID    int64  `json:"authorId"`
		State       string `json:"state"`
		CommitID    string `json:"commitId"`
		SubmittedAt string `json:"submittedAt"`
	} `json:"reviews"`
	LabelEvents *struct {
		Complete bool `json:"complete"`
		Events   []struct {
			Label      string `json:"label"`
			Removed    bool   `json:"removed"`
			CreatedAt  string `json:"createdAt"`
			ActorLogin string `json:"actorLogin"`
			ActorID    int64  `json:"actorId"`
			Via        string `json:"via"`
		} `json:"events"`
	} `json:"labelEvents"`
	ChangeFiles *struct {
		ChangedFiles int `json:"changedFiles"`
		Files        []struct {
			Filename         string `json:"filename"`
			PreviousFilename string `json:"previousFilename"`
		} `json:"files"`
	} `json:"changeFiles"`
	IssueStates *struct {
		Complete bool `json:"complete"`
		Events   []struct {
			Kind      string   `json:"kind"`
			Actor     *account `json:"actor"`
			CreatedAt string   `json:"createdAt"`
			Reason    string   `json:"reason"`
			Via       string   `json:"via"`
		} `json:"events"`
	} `json:"issueStates"`
	Trust *struct {
		BodyEditedAt     string `json:"bodyEditedAt"`
		BodyHistoryKnown bool   `json:"bodyHistoryKnown"`
	} `json:"trust"`
}

// records names the kinds that one answer of a record holds.
var records = map[string][]string{
	"issue-record":  {"issue", "comments", "issue-states", "trust", "label-events"},
	"change-record": {"change", "comments", "reviews", "change-trust"},
}

// record asks for several kinds at once and keeps the answers for items, which asks by itself for
// what is not here: all of it where the read verb is older than the records, and a kind that no
// answer holds, so that such a kind fails as a whole read does.
func (r *reader) record(ctx context.Context, kind, flag string, nums []int) {
	nums = slices.Compact(slices.Sorted(slices.Values(nums)))
	if len(nums) == 0 || len(nums) == 1 && !r.wanted(kind, nums[0]) {
		return
	}
	args := []string{kind}
	for _, n := range nums {
		args = append(args, flag, r.Repo+"#"+strconv.Itoa(n))
	}
	var env struct {
		Schema  int    `json:"schema"`
		Items   []item `json:"items"`
		Partial []item `json:"partial"`
	}
	if r.ask(ctx, &env, &env.Schema, args...) != nil {
		return
	}
	if len(nums) == 1 && (len(env.Items) != 1 || len(env.Items[0].Failed) > 0) {
		return // its own reads say what is wrong with it, or that it is of the other kind
	}
	if r.held == nil {
		r.held = map[string]map[int]item{}
	}
	all := slices.Concat(env.Items, env.Partial)
	for _, k := range records[kind] {
		if !slices.ContainsFunc(env.Items, func(it item) bool { _, bad := it.Failed[k]; return !bad }) {
			continue
		}
		for _, it := range all {
			if !strings.EqualFold(it.Repo, r.Repo) {
				continue
			}
			one := it
			if why, bad := it.Failed[k]; bad {
				one = item{Repo: it.Repo, Number: it.Number, Reason: cmp.Or(why, "the read gave no reason")}
			} else if k == "label-events" && it.Reason == "" && r.asksAlone(it) {
				continue
			}
			if r.held[k+flag] == nil {
				r.held[k+flag] = map[int]item{}
			}
			r.held[k+flag][it.Number] = one
		}
	}
}

// wanted says that most of what a record holds is asked of n, so that one read for all of it is worth
// it for a single item too.
func (r *reader) wanted(kind string, n int) bool {
	return kind == "change-record" && !r.either(n) || kind == "issue-record" && slices.Contains(r.Issues, n) && (r.History || slices.Contains(r.whole, n))
}

// asksAlone says that only the read of the label events tells the history: the record left it out, or
// a label that weighs was taken off, and a record does not say whether by hand.
func (r *reader) asksAlone(it item) bool {
	if it.LabelEvents == nil {
		return true
	}
	for _, e := range it.LabelEvents.Events {
		if e.Removed && e.Via == "" && (e.Label == "" || r.Weighs == nil || r.Weighs(e.Label)) {
			return true
		}
	}
	return false
}

// items reads one kind for a whole set and hands each answer to take. Every number that got
// no usable answer is named in Missing.
func (r *reader) items(ctx context.Context, kind, flag string, nums []int, take func(item) error) {
	if len(nums) == 0 {
		return
	}
	nums = slices.Compact(slices.Sorted(slices.Values(nums)))
	left := map[int]string{}
	args := []string{kind}
	var held []item
	for _, n := range nums {
		left[n] = "the read answered nothing for it"
		if it, ok := r.held[kind+flag][n]; ok {
			held = append(held, it)
			continue
		}
		args = append(args, flag, r.Repo+"#"+strconv.Itoa(n))
	}
	var env struct {
		Schema  int    `json:"schema"`
		Items   []item `json:"items"`
		Partial []item `json:"partial"`
	}
	var err error
	if len(args) > 1 {
		err = r.ask(ctx, &env, &env.Schema, args...)
	}
	if err != nil {
		for n := range left {
			left[n] = err.Error()
		}
		env.Items, env.Partial = nil, nil
	}
	for _, it := range held {
		if it.Reason != "" {
			env.Partial = append(env.Partial, it)
		} else {
			env.Items = append(env.Items, it)
		}
	}
	for _, p := range env.Partial {
		if _, asked := left[p.Number]; asked && strings.EqualFold(p.Repo, r.Repo) {
			left[p.Number] = p.Reason
		}
	}
	for _, it := range env.Items {
		if _, asked := left[it.Number]; !asked || !strings.EqualFold(it.Repo, r.Repo) {
			continue
		}
		if err := take(it); err != nil {
			left[it.Number] = err.Error()
			continue
		}
		delete(left, it.Number)
	}
	// Of a number asked for as both, the answer to one of the two is always no; all sees whether both are.
	sure := slices.DeleteFunc(slices.Clone(nums), func(n int) bool { return r.either(n) || strings.Contains(left[n], tree.IsAChange) })
	if len(left) == len(nums) && (err != nil || len(sure) > 1) {
		r.lost(kind, "", left[nums[0]])
	}
	if n := slices.IndexFunc(nums, func(n int) bool { return strings.Contains(left[n], limitSpent) }); n >= 0 {
		r.lost(kind, "", left[nums[n]])
	}
	for n, why := range left {
		r.f.Missing[kind+" "+strings.TrimPrefix(flag, "--")+" "+strconv.Itoa(n)] = why
	}
}

// limitSpent is in the reason of every item that was not read because the forge's limit is used up.
// Such a run is cut off somewhere, so it counts as a whole read that failed.
const limitSpent = "rate limit is used up"

// LimitSpent says whether one of the reads that failed did so because the limit is used up.
func LimitSpent(down []string) bool {
	return slices.ContainsFunc(down, func(why string) bool { return strings.Contains(why, limitSpent) })
}

// either: nothing told whether this is an issue or a pull request, so it is asked for as both.
func (r *reader) either(n int) bool { return slices.Contains(r.Issues, n) && slices.Contains(r.PRs, n) }

var errNoAnswer = errors.New("the read returned no such field")

func (r *reader) issue(it item) error {
	if it.Issue == nil {
		return errNoAnswer
	}
	i := r.madeIssue(it.Number)
	i.State, i.Title, i.Body, i.Labels = it.Issue.State, it.Issue.Title, it.Issue.Body, it.Issue.Labels
	if it.Issue.Author != nil {
		i.Author = it.Issue.Author.actor()
	}
	return nil
}

// comments keeps a comment whose edit time is unreadable as edited: it cannot be shown to be
// what its author wrote.
func comments(it item) (out tree.List[tree.Comment], err error) {
	if it.Comments == nil {
		return out, errNoAnswer
	}
	out = tree.Read[tree.Comment]()
	for _, c := range *it.Comments {
		who := account{c.AuthorLogin, c.AuthorID, c.AuthorType}
		if who.half() {
			return tree.List[tree.Comment]{}, errHalf
		}
		at, err1 := time.Parse(time.RFC3339, c.CreatedAt)
		up, err2 := time.Parse(time.RFC3339, c.UpdatedAt)
		m := tree.Comment{ID: c.DatabaseID, Author: who.actor(),
			Body: c.Body, At: at, Internal: c.Internal, Edited: err1 != nil || err2 != nil || !up.Equal(at)}
		if m.Edited && err2 == nil {
			m.EditedAt = up
		}
		out.Add(m)
	}
	return out, nil
}

func (r *reader) issueComments(it item) error {
	i, err := r.readIssue(it.Number)
	if err == nil {
		i.Comments, err = comments(it)
	}
	return err
}

// madeIssue is the issue in the snapshot, which starts empty when nothing told of it before.
func (r *reader) madeIssue(n int) *tree.Issue {
	if r.f.Issues[n] == nil {
		r.f.Issues[n] = &tree.Issue{Number: n}
	}
	return r.f.Issues[n]
}

func (r *reader) readIssue(n int) (*tree.Issue, error) {
	if i := r.f.Issues[n]; i != nil {
		return i, nil
	}
	return nil, errors.New("the issue itself was not read")
}

func (r *reader) pr(n int) (*tree.PR, error) {
	if p := r.f.PRs[n]; p != nil {
		return p, nil
	}
	return nil, errors.New("the pull request itself was not read")
}

func (r *reader) change(it item) error {
	if it.Change == nil {
		return errNoAnswer
	}
	it.Change.Number = it.Number
	return r.put(*it.Change)
}

func (r *reader) changeComments(it item) error {
	p, err := r.pr(it.Number)
	if err == nil {
		p.Comments, err = comments(it)
	}
	return err
}

func (r *reader) reviews(it item) error {
	p, err := r.pr(it.Number)
	if err != nil {
		return err
	}
	if it.Reviews == nil {
		return errNoAnswer
	}
	var out []tree.Review
	for _, v := range *it.Reviews {
		at, err := time.Parse(time.RFC3339, v.SubmittedAt)
		if err == nil && (account{Login: v.AuthorLogin, ID: v.AuthorID}).half() {
			err = errHalf
		}
		if err != nil {
			return err
		}
		out = append(out, tree.Review{Author: fact.Actor{Login: v.AuthorLogin, UID: v.AuthorID}, State: strings.ToUpper(v.State), Commit: v.CommitID, At: at})
	}
	slices.SortStableFunc(out, func(a, b tree.Review) int { return a.At.Compare(b.At) })
	p.Reviews = tree.Read(out...)
	return nil
}

func (r *reader) bodyHistory(it item) error {
	p, err := r.pr(it.Number)
	if err != nil {
		return err
	}
	if it.Trust == nil || !it.Trust.BodyHistoryKnown {
		return errors.New("the edit history of the text is not known")
	}
	if it.Trust.BodyEditedAt != "" {
		if p.BodyEdited, err = time.Parse(time.RFC3339, it.Trust.BodyEditedAt); err != nil {
			return err
		}
	}
	p.BodyRead = true
	return nil
}

// Briefs is what the body says it delivers, as written: which repository a longer name
// means is for the caller to decide.
func Briefs(body string) []fact.ID {
	var out []fact.ID
	for _, t := range trailers.Scan([]byte(body)) {
		if t.Kind == trailers.TrailerBrief {
			out = append(out, fact.ID(strings.TrimRight(t.Value, ".,;:")))
		}
	}
	return out
}

// other asks for the issue that ref names if it is one of another repository.
func (n *Need) other(t *tree.Tree, ref string) {
	repo, i := t.Elsewhere(ref)
	if i == 0 || slices.Contains(n.Others[repo], i) {
		return
	}
	if n.Others == nil {
		n.Others = map[string][]int{}
	}
	n.Others[repo] = append(n.Others[repo], i)
}

// NeedOf is what the gate will ask about the briefs that can still move, or about some of them.
// The issues that hold work back are read for all: they are few, and the board shows them. Finished
// briefs are asked about only when they are named, and archived ones also when the change touches them.
func NeedOf(t *tree.Tree, about func(*tree.Brief) bool, named ...*tree.Brief) Need {
	n := Need{Repo: t.Repo, Now: t.Now}
	if t.Config != nil {
		n.Weighs = t.Config.AsksPerson
	}
	// A number may be padded on one side only, and reading one too many does no harm.
	plain := func(id fact.ID) string { return id.Stream() + "/" + strings.TrimLeft(id.Num(), "0") }
	open, told := map[string]bool{}, map[string]bool{}
	among := func(m map[string]bool) func(string) bool {
		return func(ref string) bool {
			id, own := t.Local(ref)
			return own && m[plain(id)]
		}
	}
	n.Names, n.Hears = among(open), among(told)
	ruling := func(link string) {
		if repo, number, _, ok := tree.CommentRef(link); ok && strings.EqualFold(repo, t.Repo) {
			n.Issues, n.PRs = append(n.Issues, number), append(n.PRs, number)
		}
	}
	approved := func(r *tree.Record) {
		for _, link := range t.Rulings(r) {
			ruling(link)
		}
	}
	for i := range t.Reg.Decisions {
		r := &t.Reg.Decisions[i]
		if t.Base != nil && !slices.ContainsFunc(t.Base.Reg.Decisions, func(o tree.Record) bool { return o.ID == r.ID && reflect.DeepEqual(o.Fields, r.Fields) }) {
			approved(r) // judged when it comes in, and taken as it stands from then on
		}
	}
	behind := func(c *tree.Commit, heard bool) { // who delivered it: the opener of its pull request, or whoever made it on main
		if c != nil && c.PR > 0 {
			n.Merges = append(n.Merges, c.PR)
			if heard {
				n.Told = append(n.Told, c.PR)
			}
		} else if c != nil {
			n.Commits = append(n.Commits, c.Hash)
			if heard {
				n.ToldBy = append(n.ToldBy, c.Hash)
			}
		}
	}
	titled, brought := map[string][]*tree.Commit{}, map[*tree.Commit][]*tree.Commit{}
	var chain []*tree.Commit
	if g := t.Landed(); g != nil {
		for _, c := range g.Commits {
			if in := g.Landing[c]; in != nil {
				brought[in] = append(brought[in], c)
			}
		}
		chain = g.Chain()
		for _, c := range chain {
			if c.Title != "" {
				titled[plain(c.Title)] = append(titled[plain(c.Title)], c)
			}
		}
	}
	within := func(c *tree.Commit) (out []string) { // whose work it was: others may have added to the branch
		for _, x := range brought[c] {
			if x == c && len(c.Parents) > 1 { // nor did who pressed the button, unless the merge holds something of its own
				if _, err := t.Remade(c.Hash); err == nil {
					continue
				}
			} else if x == c {
				continue
			}
			out = append(out, x.Hash)
		}
		if out == nil && c != nil {
			out = []string{c.Hash}
		}
		return out
	}
	var editors sync.WaitGroup // to see who made the checks takes the longest
	var one sync.Mutex
	var edited []string
	var delivered []*tree.Commit
	inside := func(c *tree.Commit) { delivered = append(delivered, c) }
	n.Inside = func(merge string) []string {
		if g := t.Landed(); g != nil {
			return within(g.ByHash[merge])
		}
		return nil
	}
	if g := t.Landed(); g != nil && g.Converted != nil && g.Converted.PR > 0 {
		n.PRs = append(n.PRs, g.Converted.PR)
	}
	if t.Base != nil {
		for id, was := range t.Base.ByID { // a placeholder that left the board is no longer in its stream
			b := t.ByID[id]
			if b == nil {
				if b = was; was.DecisionIssue > 0 { // where a person agrees that it goes
					n.Issues = append(n.Issues, was.DecisionIssue)
				}
				if t.Git != nil { // and may have said no
					for _, c := range t.Git.Delivered[id] {
						behind(c, true)
					}
					for _, e := range was.Events {
						if e.Delivery != nil {
							behind(t.Landed().ByHash[e.Delivery.Merge], true)
						}
					}
				}
			}
			if i := t.Issue(cmp.Or(b.Issues...)); i > 0 && was.OnBoard() && (b == was || b.Retired(was)) && (about == nil || about(b)) {
				n.Ended = append(n.Ended, i)
				if b.Gate != "human" && !b.Risk.Any() {
					n.Labels = append(n.Labels, i)
				}
			}
		}
	}
	board := map[*tree.Brief]bool{}
	for _, s := range t.Streams {
		for _, b := range s.Briefs {
			board[b] = true
		}
	}
	for b := range t.All() {
		if !board[b] && !slices.Contains(named, b) && (t.Base == nil || about != nil && !about(b)) {
			continue // the archive is judged only where a change touches it or somebody names it
		}
		st := b.State.Status
		if (st == fact.Done || st == fact.Withdrawn) && t.Base == nil && !slices.Contains(named, b) {
			continue
		}
		for _, e := range slices.Concat(b.Gates, b.Feathers) {
			if i := t.Issue(e.Ref); i > 0 {
				n.Issues, n.Ended = append(n.Issues, i), append(n.Ended, i)
			}
			n.other(t, e.Ref)
		}
		for _, e := range b.Events { // the board says whose turn it is, also where no verdict hinges on it
			if e.Run != nil && e.Run.Blocker != nil && strings.EqualFold(e.Run.Blocker.Kind, "human-action") && (st == fact.Implemented || st == fact.Verified) {
				at, _, _ := strings.Cut(e.Run.Blocker.Ref, " ") // people explain themselves after the issue
				if i := t.Issue(at); i > 0 {
					n.Issues = append(n.Issues, i)
				}
				n.other(t, at)
			}
		}
		if about != nil && !about(b) {
			continue
		}
		open[plain(b.ID)] = true
		if t.Base != nil || b.Gate == "human" || b.Risk.Any() {
			for i := range t.Reg.Decisions {
				if r := &t.Reg.Decisions[i]; b.Design != "" && r.ID == b.Design {
					approved(r) // a person may have taken it back there, and who signs or reviews is shown its text
				}
			}
		}
		// Who did the work matters once somebody has answered every check, or the one that a consumer
		// waits for, or judges a change of the brief.
		run := slices.DeleteFunc(slices.Clone(b.Checks), func(c fact.Check) bool { return c.Class == "human" })
		covered, _ := b.State.Covered(run) // what only a person answers is asked on the card
		judged := t.Base != nil || covered == fact.Pass || len(run) == 0 && len(b.Checks) > 0 || slices.Contains(named, b) ||
			slices.ContainsFunc(b.Handoffs, func(h fact.Handoff) bool { return b.State.Result[h.Contract].Result == fact.Pass })
		// A person may say no where the work came in, so that is read wherever a word of theirs, or a run,
		// can count.
		heard := judged || b.Gate == "human" || b.Risk.Any() || slices.ContainsFunc(b.Events, func(e fact.Event) bool {
			return e.Kind == fact.KCheckChange || e.Kind == fact.KRun && e.Basis == fact.Recorded
		})
		told[plain(b.ID)] = heard
		if b.DecisionIssue > 0 {
			n.Issues = append(n.Issues, b.DecisionIssue)
		}
		if _, at, _, _ := tree.CommentRef(b.Ruling); at != b.DecisionIssue {
			ruling(b.Ruling)
		}
		var was *tree.Brief
		if t.Base != nil {
			was = t.Base.ByID[b.ID]
		}
		if was != nil && was.DecisionIssue > 0 {
			n.Issues = append(n.Issues, was.DecisionIssue) // a change cannot move the question away from its answers
		}
		if b.Gate != "human" && !b.Risk.Any() {
			cited := b.Cited(was)
			if b.Placeholder { // it takes no steps, so it answers only when it comes in
				if cited = nil; t.Base != nil {
					cited = b.Recited(was)
				}
			}
			for _, ref := range cited {
				if i := t.Issue(ref); i > 0 {
					n.Labels = append(n.Labels, i)
				}
			}
			if t.Base != nil && !b.Placeholder {
				n.Labels = append(n.Labels, t.SourceIssues(b, was)...)
			}
		}
		// A card of finished work is asked for only when the change under judgement finishes it.
		if st != fact.Done && st != fact.Withdrawn || st == fact.Done && (was == nil || was.State.Status != fact.Done || len(was.Holds) > 0) {
			n.Cards = append(n.Cards, b.Name, string(b.ID))
		}
		for _, e := range b.Events {
			if e.Run != nil && e.Run.Signed != "" {
				if i := t.Issue(e.Run.Signed); i > 0 {
					n.Edits = append(n.Edits, i)
				}
			} else if e.Kind == fact.KCheckChange || e.Kind == fact.KRun && e.Basis == fact.Recorded && e.Run != nil && slices.ContainsFunc(e.Run.Checks, func(r fact.CheckResult) bool { return r.Result == fact.Pass }) {
				wrote := t.Writers(&e)
				if e.Kind == fact.KCheckChange && e.Basis == fact.Imported && e.Commit == "" { // it counts with a yes of somebody who never changed its file
					wrote = append(wrote, t.LandedWriters(e.File())...)
				}
				for _, c := range wrote {
					n.Commits = append(n.Commits, c.Hash)
				}
			}
			if e.Run != nil && e.Run.Blocker != nil && (st == fact.Implemented || st == fact.Verified) {
				if i := t.Issue(e.Run.Blocker.Ref); i > 0 {
					n.Issues = append(n.Issues, i) // whether it was done, and whether it asks a person
				}
			}
			if a := e.Approval; a != nil && strings.EqualFold(a.Repo, t.Repo) && a.Issue > 0 {
				// The record does not say which kind of thread it names; the wrong one is just missing.
				n.Issues, n.PRs = append(n.Issues, a.Issue), append(n.PRs, a.Issue)
			}
			if e.Delivery != nil && t.Git != nil {
				behind(t.Landed().ByHash[e.Delivery.Merge], heard)
				if judged {
					inside(t.Landed().ByHash[e.Delivery.Merge])
				}
			}
			if e.Delivery != nil && e.Delivery.PR > 0 {
				n.Merges = append(n.Merges, e.Delivery.PR)
				if heard {
					n.Told = append(n.Told, e.Delivery.PR)
				}
			} else if e.Delivery != nil && e.Delivery.Merge == "" && t.Git != nil {
				behind(t.Landed().Carrier(&e), heard)
				if judged {
					inside(t.Landed().Carrier(&e))
				}
			}
		}
		finishes := st == fact.Done && t.Base != nil && (was == nil || was.State.Status != fact.Done)
		if judged && (st == fact.Implemented || st == fact.Verified || finishes) { // a change of its fields since needs a review
			if first := t.FirstDelivery(b); first != nil {
				edits, _ := t.PageEdits(b, first)
				for _, e := range edits {
					behind(e.Landing, false)
					inside(e.Landing)
				}
			}
		}
		if was != nil && t.Git != nil { // who changes the page, when it takes somebody else's word
			if c := t.Git.Touched[b.Path]; c != nil && t.Landed().ByHash[c.Hash] == nil {
				n.Commits = append(n.Commits, c.Hash)
			}
			for _, c := range t.ScriptEdits(b, was) {
				n.Commits = append(n.Commits, c.Hash)
			}
		}
		if judged && t.Git != nil && (b.Stream == nil || !b.Stream.Native) { // who took an answer off its page
			gone, _ := t.Erased(b) // the gate finds the same error and says so
			for _, x := range gone {
				if x.ID != "" && !slices.ContainsFunc(b.Checks, func(c fact.Check) bool { return c.ID == x.ID && c.Hash() == x.Hash }) {
					continue // to a question that is no longer asked
				}
				for _, c := range x.Gone {
					n.Commits = append(n.Commits, c.Hash)
				}
			}
		}
		if t.Git != nil {
			// A merge that only its title ties to the brief counts when it changed the brief's files.
			other := slices.DeleteFunc(slices.Clone(titled[plain(b.ID)]), func(c *tree.Commit) bool {
				files, _ := t.Brings(c).Files()
				return !slices.ContainsFunc(files, b.Plans)
			})
			landed := slices.Concat(t.Git.Delivered[b.ID], other)
			for _, c := range landed {
				behind(c, heard)
				if judged {
					inside(c)
				}
			}
			for i := range b.Events {
				if e := &b.Events[i]; e.Delivery != nil {
					landed = append(landed, cmp.Or(t.Landed().ByHash[e.Delivery.Merge], t.Landed().Carrier(e)))
				}
			}
			var came func([]fact.Check) error
			read := slices.ContainsFunc(b.Events, func(e fact.Event) bool {
				if e.Approval != nil && e.Approval.Earlier != nil {
					came = func([]fact.Check) error { return nil }
				}
				return e.Approval != nil && e.Approval.Compared != nil && e.Approval.Compared.Reader != ""
			}) // its checks count with a reviewer who made none of them
			if judged && (read || came != nil) { // the reviewer of the conversion counts too, if none of it is theirs
				inside(t.Landed().Converted)
			}
			if judged && (read || came != nil || b.Gate != "human" && !b.Risk.Any()) { // another agent may approve what they made of its checks
				first := -1
				for _, c := range landed {
					first = max(first, slices.Index(chain, c))
				}
				if first >= 0 {
					editors.Go(func() {
						by, _, _ := t.CheckEditors(b, chain[first], came) // the gate finds the same error and says so
						one.Lock()
						defer one.Unlock()
						for _, c := range by {
							edited = append(edited, c.Hash)
						}
					})
				}
			}
		}
	}
	var merges []string
	for _, c := range delivered {
		if c != nil && len(c.Parents) > 1 && len(brought[c]) > 0 {
			merges = append(merges, c.Hash)
		}
	}
	t.Remake(merges)
	for _, c := range delivered {
		n.Commits = append(n.Commits, within(c)...)
	}
	editors.Wait()
	slices.Sort(edited)
	n.Commits = append(n.Commits, edited...)
	if n.Merged = len(open) > 0; n.Merged && t.Base != nil && t.Git != nil { // whose pull request the change is
		for _, c := range t.Coming() {
			n.Commits = append(n.Commits, c.Hash)
		}
	}
	return n
}
