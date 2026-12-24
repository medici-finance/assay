// Package forge takes one snapshot of pull requests, issues, comments and branches, before
// any rule runs. It only reads. What could not be read is named in Missing, so a failed
// read is never an empty answer.
package forge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/forgeread"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/statusgen/workref/trailers"
)

// Schema is the version of the snapshot file.
const Schema = 1

// Need says what the caller will ask about.
type Need struct {
	Repo     string // owner/name
	File     string // read this snapshot instead of the forge
	Issues   []int  // read these with their comments
	PRs      []int  // read these with their comments, reviews and body history
	OpenAll  bool   // list every open issue
	Merged   bool   // list merged pull requests
	Bugs     bool   // list the issues that report a bug, closed ones too
	OpenPRs  bool   // list open pull requests with their files
	History  bool   // read the edits and the label log of Issues too
	Branches bool
	Names    func(ref string) bool // with Merged, read those that name one of these briefs like PRs
	Cards    []string              // read the sign-off cards, open or closed, whose title names one of these
	Now      time.Time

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
		return f
	}
	r := &reader{Need: n, f: empty(n.Now)}
	if r.Run == nil {
		r.Run = run
	}
	r.all(ctx)
	return r.f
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
	base := empty(s.Forge.At)
	if s.Forge.PRs == nil {
		s.Forge.PRs = base.PRs
	}
	if s.Forge.Issues == nil {
		s.Forge.Issues = base.Issues
	}
	if s.Forge.Missing == nil {
		s.Forge.Missing = base.Missing
	}
	for n, p := range s.Forge.PRs {
		if p == nil || p.Number != n {
			return nil, fmt.Errorf("the forge snapshot files a pull request under the wrong number %d", n)
		}
	}
	for n, i := range s.Forge.Issues {
		if i == nil || i.Number != n {
			return nil, fmt.Errorf("the forge snapshot files an issue under the wrong number %d", n)
		}
	}
	return s.Forge, nil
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
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if out.Len() > 0 {
		return out.Bytes(), nil // a partial read exits non-zero and still says what it read
	}
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w: %s", name, args[0], err, strings.TrimSpace(errb.String()))
	}
	return nil, fmt.Errorf("%s %s answered nothing", name, args[0])
}

type reader struct {
	Need
	f *tree.Forge
}

// all makes one invocation per kind, each for the whole set.
func (r *reader) all(ctx context.Context) {
	if r.Repo == "" {
		r.f.Missing["all"] = "the repository is not known, so nothing can be read about it"
		return
	}
	if r.OpenAll {
		r.openIssues(ctx)
	}
	if r.Bugs {
		r.bugs(ctx)
	}
	if r.Merged {
		r.merged(ctx)
	}
	if r.OpenPRs {
		r.openChanges(ctx)
	}
	signOffs := r.signOffs(ctx)
	r.Issues = append(slices.Clone(r.Issues), signOffs...)
	r.items(ctx, "issue", "--issue", r.Issues, r.issue)
	r.items(ctx, "comments", "--issue", r.Issues, r.issueComments)
	r.items(ctx, "issue-states", "--issue", signOffs, r.states)
	if r.History {
		signOffs = r.Issues
	}
	r.history(ctx, signOffs)
	r.items(ctx, "change", "--change", r.PRs, r.change)
	r.items(ctx, "comments", "--change", r.PRs, r.changeComments)
	r.items(ctx, "reviews", "--change", r.PRs, r.reviews)
	r.items(ctx, "change-trust", "--change", r.PRs, r.bodyHistory)
	if r.Branches {
		raw, err := r.Run(ctx, "deskgit", "heads", "--repo", r.Repo)
		var heads []string
		if err == nil {
			heads, err = forgeread.ParseHeadsEnvelope(raw, r.Repo)
		}
		if err != nil {
			r.f.Missing["branches"] = err.Error()
		}
		for _, h := range heads {
			r.f.Branches = append(r.f.Branches, strings.TrimPrefix(h, "refs/heads/"))
		}
	}
}

func (r *reader) openIssues(ctx context.Context) {
	raw, err := r.Run(ctx, "deskread", "issues", "--repo", r.Repo)
	if err != nil {
		r.f.Missing["issues"] = err.Error()
		return
	}
	res, err := forgeread.ParseIssuesEnvelope(raw, []string{r.Repo})
	if err != nil {
		r.f.Missing["issues"] = err.Error()
		return
	}
	for _, u := range res.Unavailable {
		r.f.Missing["issues"] = u.Reason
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
	return fact.Actor{Login: a.Login, UID: a.ID, Kind: kind}
}

type change struct {
	Number         int      `json:"number"`
	State          string   `json:"state"`
	HeadSHA        string   `json:"headSha"`
	HeadRef        string   `json:"headRef"`
	Title          string   `json:"title"`
	Body           string   `json:"body"`
	CrossRepo      string   `json:"crossRepo"`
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
	pr.Title, pr.Body, pr.State, pr.Head, pr.HeadSHA = c.Title, c.Body, c.State, c.HeadRef, c.HeadSHA
	pr.Briefs, pr.Fork = briefs(c.Body), pr.Fork || c.CrossRepo == "fork"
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
			r.PRs = append(r.PRs, n)
		}
	}
}

// changes lists the pull requests in one state and returns their numbers.
func (r *reader) changes(ctx context.Context, state, area string) (nums []int) {
	var env struct {
		Schema int `json:"schema"`
		Repos  []struct {
			Repo       string   `json:"repo"`
			Changes    []change `json:"changes"`
			Incomplete bool     `json:"incomplete"`
		} `json:"repos"`
		Partial []forgeread.Unavailable `json:"partial"`
	}
	raw, err := r.Run(ctx, "deskread", "changes", "--repo", r.Repo, "--state", state)
	if err == nil {
		err = decode(raw, &env, &env.Schema)
	}
	if err != nil {
		r.f.Missing[area] = err.Error()
		return nil
	}
	r.f.Missing[area] = "the read answered nothing for this repository"
	for _, u := range env.Partial {
		r.f.Missing[area] = u.Reason
	}
	for _, rp := range env.Repos {
		if !strings.EqualFold(rp.Repo, r.Repo) {
			continue
		}
		delete(r.f.Missing, area)
		if rp.Incomplete && state == "merged" {
			// A long-lived repository always has more. What is here can be used; what is not here is not known.
			r.f.Missing[tree.OlderPRs] = "only the " + strconv.Itoa(len(rp.Changes)) + " merged pull requests that changed last were read"
		} else if rp.Incomplete {
			r.f.Missing[area] = "there are more " + state + " pull requests than one read returns"
		}
		for _, c := range rp.Changes {
			if err := r.put(c); err != nil {
				r.f.Missing[area] = err.Error()
			}
			nums = append(nums, c.Number)
		}
	}
	return nums
}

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
	Repo     string `json:"repo"`
	Number   int    `json:"number"`
	Reason   string `json:"reason"`
	Comments *[]struct {
		AuthorLogin string `json:"authorLogin"`
		AuthorID    int64  `json:"authorId"`
		AuthorType  string `json:"authorType"`
		CreatedAt   string `json:"createdAt"`
		UpdatedAt   string `json:"updatedAt"`
		Body        string `json:"body"`
		DatabaseID  int64  `json:"databaseId"`
	} `json:"comments"`
	Issue *struct {
		State  string   `json:"state"`
		Title  string   `json:"title"`
		Body   string   `json:"body"`
		Labels []string `json:"labels"`
		Author *account `json:"author"`
	} `json:"issue"`
	Change  *change `json:"change"`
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

// items reads one kind for a whole set and hands each answer to take. Every number that got
// no usable answer is named in Missing.
func (r *reader) items(ctx context.Context, kind, flag string, nums []int, take func(item) error) {
	if len(nums) == 0 {
		return
	}
	nums = slices.Compact(slices.Sorted(slices.Values(nums)))
	left := map[int]string{}
	args := []string{kind}
	for _, n := range nums {
		args = append(args, flag, r.Repo+"#"+strconv.Itoa(n))
		left[n] = "the read answered nothing for it"
	}
	var env struct {
		Schema  int    `json:"schema"`
		Items   []item `json:"items"`
		Partial []item `json:"partial"`
	}
	raw, err := r.Run(ctx, "deskread", args...)
	if err == nil {
		err = decode(raw, &env, &env.Schema)
	}
	if err != nil {
		for n := range left {
			left[n] = err.Error()
		}
		env.Items, env.Partial = nil, nil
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
	for n, why := range left {
		r.f.Missing[kind+" "+strings.TrimPrefix(flag, "--")+" "+strconv.Itoa(n)] = why
	}
}

var errNoAnswer = errors.New("the read returned no such field")

func (r *reader) issue(it item) error {
	if it.Issue == nil {
		return errNoAnswer
	}
	i := r.f.Issues[it.Number]
	if i == nil {
		i = &tree.Issue{Number: it.Number}
		r.f.Issues[it.Number] = i
	}
	i.State, i.Title, i.Body, i.Labels = it.Issue.State, it.Issue.Title, it.Issue.Body, it.Issue.Labels
	if it.Issue.Author != nil {
		i.Author = it.Issue.Author.actor()
	}
	return nil
}

// comments keeps a comment whose edit time is unreadable as edited: it cannot be shown to be
// what its author wrote.
func comments(it item) ([]tree.Comment, error) {
	if it.Comments == nil {
		return nil, errNoAnswer
	}
	out := []tree.Comment{}
	for _, c := range *it.Comments {
		at, err1 := time.Parse(time.RFC3339, c.CreatedAt)
		up, err2 := time.Parse(time.RFC3339, c.UpdatedAt)
		out = append(out, tree.Comment{ID: c.DatabaseID, Author: account{c.AuthorLogin, c.AuthorID, c.AuthorType}.actor(),
			Body: c.Body, At: at, Edited: err1 != nil || err2 != nil || !up.Equal(at)})
	}
	return out, nil
}

func (r *reader) issueComments(it item) error {
	i := r.f.Issues[it.Number]
	if i == nil {
		return errors.New("the issue itself was not read")
	}
	var err error
	i.Comments, err = comments(it)
	return err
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
		if err != nil {
			return err
		}
		out = append(out, tree.Review{Author: fact.Actor{Login: v.AuthorLogin, UID: v.AuthorID}, State: strings.ToUpper(v.State), Commit: v.CommitID, At: at})
	}
	slices.SortStableFunc(out, func(a, b tree.Review) int { return a.At.Compare(b.At) })
	p.Reviews = out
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

// briefs is what the body says it delivers, as written: which repository a longer name
// means is for the caller to decide.
func briefs(body string) []fact.ID {
	var out []fact.ID
	for _, t := range trailers.Scan([]byte(body)) {
		if t.Kind == trailers.TrailerBrief {
			out = append(out, fact.ID(strings.TrimRight(t.Value, ".,;:")))
		}
	}
	return out
}

// NeedOf is what the gate will ask about the briefs that can still move.
func NeedOf(t *tree.Tree) Need {
	n := Need{Repo: t.Repo, Now: t.Now, Merged: true}
	// A number may be padded on one side only, and reading one too many does no harm.
	plain := func(id fact.ID) string { return id.Stream() + "/" + strings.TrimLeft(id.Num(), "0") }
	open := map[string]bool{}
	n.Names = func(ref string) bool {
		id, own := t.Local(ref)
		return own && open[plain(id)]
	}
	ruling := func(link string) {
		if repo, number, _, ok := tree.CommentRef(link); ok && strings.EqualFold(repo, t.Repo) {
			n.Issues, n.PRs = append(n.Issues, number), append(n.PRs, number)
		}
	}
	for _, r := range t.Reg.Decisions {
		link, _ := r.Fields["ruling"].(string)
		if t.Base != nil && !slices.ContainsFunc(t.Base.Reg.Decisions, func(o tree.Record) bool { return o.ID == r.ID && reflect.DeepEqual(o.Fields, r.Fields) }) {
			ruling(link) // judged when it comes in, and taken as it stands from then on
		}
	}
	for _, s := range t.Streams {
		for _, b := range s.Briefs {
			st := b.State.Status
			if (st == fact.Done || st == fact.Withdrawn) && t.Base == nil {
				continue
			}
			open[plain(b.ID)] = true
			if b.DecisionIssue > 0 {
				n.Issues = append(n.Issues, b.DecisionIssue)
			}
			if _, at, _, _ := tree.CommentRef(b.Ruling); at != b.DecisionIssue {
				ruling(b.Ruling)
			}
			for _, e := range slices.Concat(b.Gates, b.Feathers) {
				if i := t.Issue(e.Ref); i > 0 {
					n.Issues = append(n.Issues, i)
				}
			}
			var was *tree.Brief
			if t.Base != nil {
				was = t.Base.ByID[b.ID]
			}
			if was != nil && was.DecisionIssue > 0 {
				n.Issues = append(n.Issues, was.DecisionIssue) // a change cannot move the question away from its answers
			}
			// A card of finished work is asked for only when the change under judgement finishes it.
			if st == fact.Implemented || st == fact.Verified || st == fact.Done && (was == nil || was.State.Status != fact.Done || len(was.Holds) > 0) {
				n.Cards = append(n.Cards, b.Name, string(b.ID))
			}
			for _, e := range b.Events {
				if a := e.Approval; a != nil && strings.EqualFold(a.Repo, t.Repo) && a.Issue > 0 {
					// The record does not say which kind of thread it names; the wrong one is just missing.
					n.Issues, n.PRs = append(n.Issues, a.Issue), append(n.PRs, a.Issue)
				}
				if e.Delivery != nil && e.Delivery.PR > 0 {
					n.PRs = append(n.PRs, e.Delivery.PR)
				} else if e.Delivery != nil && e.Delivery.Merge == "" && t.Git != nil {
					if c := t.Landed().Carrier(e.Src); c != nil && c.PR > 0 {
						n.PRs = append(n.PRs, c.PR)
					}
				}
			}
			if t.Git != nil {
				for _, c := range t.Git.Delivered[b.ID] {
					if c.PR > 0 {
						n.PRs = append(n.PRs, c.PR)
					}
				}
			}
		}
	}
	return n
}
