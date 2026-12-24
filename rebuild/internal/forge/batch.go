package forge

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// Many issues or changes in one GraphQL question. Every question has a fixed number of slots, so
// that its text never varies; a slot not in use is switched off by its variable.

const (
	CommentBatch = 5
	StateBatch   = 20
	recordSlots  = 32

	who = "{" + actorFields + "}"
)

func batchQuery(slots int, vars, field, selection string) string {
	var declared, asked strings.Builder
	for i := range slots {
		declared.WriteString(strings.ReplaceAll(",$n#:Int!,$use#:Boolean!"+vars, "#", fmt.Sprint(i)))
		asked.WriteString(strings.ReplaceAll("a#:"+field+"(number:$n#) @include(if:$use#){"+selection+"} ", "#", fmt.Sprint(i)))
	}
	return "query($owner:String!,$name:String!" + declared.String() + "){repository(owner:$owner,name:$name){" + asked.String() + "}}"
}

func batchVars(repo Repo, slots int, numbers []int) (v vars, alias map[string]int) {
	v, alias = repoVars(repo), map[string]int{}
	for i := range slots {
		n, use := 0, i < len(numbers)
		if use {
			n = numbers[i]
			alias[fmt.Sprint("a", i)] = n
		}
		v[fmt.Sprint("n", i)], v[fmt.Sprint("use", i)] = n, use
	}
	return v, alias
}

func identities(numbers []int) bool {
	seen := map[int]bool{}
	for _, n := range numbers {
		if n <= 0 || int64(n) > 1<<31-1 || seen[n] {
			return false
		}
		seen[n] = true
	}
	return true
}

// batcher is the GitHub client under a forge, or nil when it must be asked one by one.
func batcher(f any) *GitHub {
	switch v := f.(type) {
	case *GitHub:
		return v
	case *checked:
		return batcher(v.Forge)
	case readOnly:
		return batcher(v.Reads)
	}
	return nil
}

func (g *GitHub) admits(repo Repo) bool {
	return kit.ValidRepoSlug(repo.Slug()) && (g.Only == "" || strings.EqualFold(g.Only, repo.Slug()))
}

type IssueState struct {
	Number       int
	State, Title string
}

var stateQuery = batchQuery(StateBatch, "", "issue", "number state title")

// IssueStates reads the state of every number, or fails.
func IssueStates(f Reads, repo Repo, numbers []int) ([]IssueState, error) {
	if !identities(numbers) {
		return nil, unknown("positive issue-state request has an invalid or repeated issue identity")
	}
	out := make([]IssueState, 0, len(numbers))
	if g := batcher(f); g != nil && len(numbers) > 1 {
		for chunk := range slices.Chunk(numbers, StateBatch) {
			states, err := g.issueStates(repo, chunk)
			if err != nil {
				return nil, kit.Unverifiable("cannot read positive issue states for "+repo.Slug(), err)
			}
			out = append(out, states...)
		}
		return out, nil
	}
	for _, n := range numbers {
		issue, err := f.GetIssueTyped(repo, n, TargetIssue)
		if err != nil {
			return nil, because(err, "could-not-check: positive issue state for %s#%d could not be read", repo.Slug(), n)
		}
		if issue.Number != n || issue.State != "open" && issue.State != "closed" {
			return nil, unknown("positive issue-state observation for issue %d is missing or has an unknown identity/state", n)
		}
		out = append(out, IssueState{n, issue.State, issue.Title})
	}
	return out, nil
}

func (g *GitHub) issueStates(repo Repo, numbers []int) (out []IssueState, err error) {
	if !g.admits(repo) {
		return nil, kit.Refused("positive issue-state read is outside the admitted repository")
	}
	v, _ := batchVars(repo, StateBatch, numbers)
	var raw json.RawMessage
	if err := g.graphql(stateQuery, v, &raw); err != nil {
		return nil, err
	}
	var env struct {
		Data *struct {
			Repository map[string]json.RawMessage `json:"repository"`
		} `json:"data"`
		Errors []json.RawMessage `json:"errors"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("cannot decode positive issue-state observation: %w", err)
	}
	if len(env.Errors) != 0 || env.Data == nil || len(env.Data.Repository) != len(numbers) {
		return nil, fmt.Errorf("positive issue-state observation is incomplete or carries GraphQL errors")
	}
	for slot, n := range numbers {
		var row *struct {
			Number int
			State  string
			Title  *string
		}
		if json.Unmarshal(env.Data.Repository[fmt.Sprint("a", slot)], &row) != nil || row == nil || row.Number != n || row.Title == nil {
			return nil, fmt.Errorf("positive issue-state observation for issue %d is missing or has a different identity", n)
		}
		state := strings.ToLower(row.State)
		if state != "open" && state != "closed" {
			return nil, fmt.Errorf("positive issue-state observation for issue %d has an unknown state", n)
		}
		out = append(out, IssueState{n, state, *row.Title})
	}
	return out, nil
}

var commentsQuery = batchQuery(CommentBatch, ",$after#:String", "issue",
	"number comments(first:100,after:$after#){pageInfo{hasNextPage endCursor} nodes{createdAt author"+who+"}}")

func CanBatchComments(f Reads) bool { return batcher(f) != nil }

// IssueComments reads who commented on up to five issues, and when.
func IssueComments(f Reads, repo Repo, numbers []int) (map[int]*TrustPayload, error) {
	if len(numbers) == 0 || len(numbers) > CommentBatch {
		return nil, kit.Refused("issue comment batch is outside its bounded size")
	}
	if !identities(numbers) {
		return nil, kit.Refused("issue comment batch has an invalid or repeated identity")
	}
	out := map[int]*TrustPayload{}
	if g := batcher(f); g != nil && len(numbers) > 1 {
		return out, g.issueComments(repo, numbers, out)
	}
	for _, n := range numbers {
		var err error
		if out[n], err = f.IssueContentEvents(repo, n); err != nil {
			return nil, err
		}
		if out[n] == nil {
			return nil, unknown("missing issue comment history")
		}
	}
	return out, nil
}

func (g *GitHub) issueComments(repo Repo, numbers []int, out map[int]*TrustPayload) error {
	if !g.admits(repo) {
		return kit.Refused("issue comment history is outside the admitted repository")
	}
	cursor := map[int]any{}
	for _, n := range numbers {
		out[n], cursor[n] = &TrustPayload{}, nil
	}
	for page := 0; page < maxEventPages && len(cursor) > 0; page++ {
		v, alias := batchVars(repo, CommentBatch, numbers)
		for i := range CommentBatch {
			v[fmt.Sprint("after", i)] = nil
			if i < len(numbers) {
				after, pending := cursor[numbers[i]]
				v[fmt.Sprint("use", i)], v[fmt.Sprint("after", i)] = pending, after
				if !pending {
					delete(alias, fmt.Sprint("a", i))
				}
			}
		}
		resp, err := g.ask(commentsQuery, v)
		if err != nil {
			return err
		}
		pages, err := commentPages(resp.Body, alias, repo)
		_ = resp.Body.Close()
		if err != nil {
			return because(err, "cannot read complete issue comment batch")
		}
		for n, p := range pages {
			out[n].Events = append(out[n].Events, p.events...)
			if out[n].Complete = !p.more; !p.more || p.after == "" {
				delete(cursor, n)
			} else {
				cursor[n] = p.after
			}
		}
	}
	return nil
}

type commentPage struct {
	events []ContentEvent
	more   bool
	after  string
}

type member struct {
	name  string
	value json.RawMessage
}

// fieldsOf gives an object's fields in the order they came, repeats included.
func fieldsOf(raw json.RawMessage) (fields []member, err error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if open, err := dec.Token(); err != nil || open != json.Delim('{') {
		return nil, fmt.Errorf("expected comment response object")
	}
	for dec.More() {
		var f member
		if err = dec.Decode(&f.name); err != nil {
			return nil, fmt.Errorf("invalid comment response key")
		}
		if err = dec.Decode(&f.value); err != nil {
			return nil, err
		}
		fields = append(fields, f)
	}
	return fields, nil
}

// commentPages reads a batch; the first thing wrong with it, in the order it came, is what is reported.
func commentPages(body io.Reader, alias map[string]int, repo Repo) (map[int]commentPage, error) {
	var raw json.RawMessage
	dec := json.NewDecoder(body)
	if err := dec.Decode(&raw); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("comment response did not end cleanly: %v", err)
	}
	top, err := fieldsOf(raw)
	if err != nil {
		return nil, err
	}
	pages, seen := map[int]commentPage{}, map[string]bool{}
	once := func(name string) error {
		if seen[name] {
			return fmt.Errorf("repeated comment %s", name)
		}
		seen[name] = true
		return nil
	}
	failures := false
	for _, f := range top {
		if f.name != "data" && f.name != "errors" {
			continue
		}
		if err := once(f.name); err != nil {
			return nil, err
		}
		if f.name == "errors" {
			var list []json.RawMessage
			if json.Unmarshal(f.value, &list) != nil {
				return nil, fmt.Errorf("malformed comment errors")
			}
			failures = failures || len(list) > 0
			continue
		}
		data, err := fieldsOf(f.value)
		if err != nil {
			return nil, err
		}
		for _, f := range data {
			if f.name != "repository" {
				continue
			}
			if err := once(f.name); err != nil {
				return nil, err
			}
			rows, err := fieldsOf(f.value)
			if err != nil {
				return nil, err
			}
			for _, row := range rows {
				n, asked := alias[row.name]
				if _, again := pages[n]; !asked || again {
					return nil, fmt.Errorf("unexpected or repeated comment alias")
				}
				if pages[n], err = commentPageOf(row.value, repo, n); err != nil {
					return nil, err
				}
			}
		}
	}
	if failures || len(pages) != len(alias) {
		return nil, fmt.Errorf("comment observation is incomplete or carries GraphQL errors")
	}
	return pages, nil
}

func commentPageOf(raw json.RawMessage, repo Repo, n int) (commentPage, error) {
	type issueCommentPage struct {
		Number   int
		Comments *struct {
			PageInfo *struct {
				HasNextPage *bool
				EndCursor   string
			}
			Nodes *[]writing
		}
	}
	var row *issueCommentPage
	if err := typeNamed(json.Unmarshal(raw, &row), ""); err != nil {
		return commentPage{}, err
	}
	if row == nil || row.Number != n || row.Comments == nil || row.Comments.PageInfo == nil ||
		row.Comments.PageInfo.HasNextPage == nil || row.Comments.Nodes == nil {
		return commentPage{}, fmt.Errorf("missing comment identity or page provenance for issue %d", n)
	}
	events, err := contentEvents(*row.Comments.Nodes, repo, n)
	return commentPage{events, *row.Comments.PageInfo.HasNextPage, row.Comments.PageInfo.EndCursor}, err
}

type CommentTimes struct {
	Comments []Comment
	Err      error
}

var timesQuery = batchQuery(CommentBatch, "", "pullRequest", "number comments(first:100){nodes{createdAt author"+who+"}}")

// ChangeCommentTimes reads who commented on up to five changes, and when. One that fails fails alone.
func ChangeCommentTimes(f Reads, repo Repo, numbers []int) (map[int]CommentTimes, error) {
	if len(numbers) == 0 || len(numbers) > CommentBatch || !kit.ValidRepoSlug(repo.Slug()) {
		return nil, kit.Refused("change comment-time batch is outside its bounded scope")
	}
	if !identities(numbers) {
		return nil, kit.Refused("change comment-time batch has an invalid or repeated identity")
	}
	out := map[int]CommentTimes{}
	g := batcher(f)
	if g == nil {
		for _, n := range numbers {
			comments, err := f.ListComments(repo, n)
			out[n] = CommentTimes{comments, err}
		}
		return out, nil
	}
	if !g.admits(repo) {
		return nil, kit.Refused("change comment times are outside the admitted repository")
	}
	v, alias := batchVars(repo, CommentBatch, numbers)
	type changeCommentTimeWire struct {
		Number   int
		Comments *struct{ Nodes *[]writing }
	}
	type commentTimeError = struct {
		Message string `json:"message"`
		Path    []any  `json:"path"`
	}
	var wire struct {
		Data struct {
			Repository map[string]*changeCommentTimeWire `json:"repository"`
		} `json:"data"`
		Errors []commentTimeError
	}
	if err := g.graphql(timesQuery, v, &wire); err != nil {
		return nil, err
	}
	for name, n := range alias {
		bad := slices.ContainsFunc(wire.Errors, func(e commentTimeError) bool {
			at := aliasAt(e.Path)
			_, asked := alias[at]
			return !asked || at == name
		})
		row := wire.Data.Repository[name]
		if bad || row == nil || row.Number != n || row.Comments == nil || row.Comments.Nodes == nil || len(*row.Comments.Nodes) > perPage {
			out[n] = CommentTimes{Err: unknown("cannot read change comment activity for %s#%d", repo.Slug(), n)}
			continue
		}
		comments := []Comment{}
		for _, c := range *row.Comments.Nodes {
			comments = append(comments, Comment{Author: c.Author.account(), CreatedAt: c.CreatedAt})
		}
		out[n] = CommentTimes{Comments: comments}
	}
	return out, nil
}

// aliasAt is the slot an error is about, or empty when it is about more.
func aliasAt(path []any) string {
	if len(path) < 2 || path[0] != "repository" {
		return ""
	}
	name, _ := path[1].(string)
	return name
}

// planner is the client that plans read many records with.
func planner(f Forge) *GitHub {
	if _, locked := f.(readOnly); locked {
		return nil
	}
	return batcher(f)
}

func (g *GitHub) records(repo Repo, numbers []int, query string) (raw map[int]json.RawMessage, failed map[int]error, err error) {
	v, alias := batchVars(repo, recordSlots, numbers)
	var env struct {
		Data   struct{ Repository map[string]json.RawMessage }
		Errors []struct{ Path []any }
	}
	if err := g.graphql(query, v, &env); err != nil {
		return nil, nil, err
	}
	bad := unknown("incomplete or errored batched attestation observation")
	raw, failed = map[int]json.RawMessage{}, map[int]error{}
	for _, e := range env.Errors {
		n, asked := alias[aliasAt(e.Path)]
		if !asked {
			return nil, nil, bad
		}
		failed[n] = bad
	}
	if env.Data.Repository == nil {
		return nil, nil, bad
	}
	for name, n := range alias {
		if raw[n] = env.Data.Repository[name]; len(raw[n]) == 0 || string(raw[n]) == "null" {
			failed[n] = bad
		}
	}
	return raw, failed, nil
}

// inRange splits numbers, sorted and without repeats, into those GraphQL can ask for and the rest.
func inRange(numbers []int) (ok, bad []int) {
	for _, n := range slices.Compact(slices.Sorted(slices.Values(numbers))) {
		if n <= 0 || int64(n) > 1<<31-1 {
			bad = append(bad, n)
		} else {
			ok = append(ok, n)
		}
	}
	return ok, bad
}

// Pending is a change and all its files.
type Pending struct {
	PR    *PullRequest
	Files []ChangedFile
	Err   error
}

var (
	pendingQuery = batchQuery(recordSlots, "", "pullRequest", "number state merged headRefOid baseRefName changedFiles author"+who+
		" headRepository{nameWithOwner} baseRepository{nameWithOwner}")
	pendingFilesQuery = batchQuery(recordSlots, "", "pullRequest",
		"number headRefOid changedFiles files(first:100){totalCount pageInfo{hasNextPage} nodes{path changeType}}")
)

// PendingChanges gives a reader of many changes, or nil when the forge has none.
func PendingChanges(f Forge) func(Repo, []int) map[int]Pending {
	g := planner(f)
	if g == nil {
		return nil
	}
	return func(repo Repo, numbers []int) map[int]Pending {
		out := map[int]Pending{}
		valid, bad := inRange(numbers)
		if !g.admits(repo) {
			valid, bad = nil, append(bad, valid...)
		}
		for _, n := range bad {
			out[n] = Pending{Err: kit.Refused("pending-change batch target is outside credential scope or GraphQL range")}
		}
		if len(valid) == 1 {
			pr, files, err := CompleteFiles(f, repo, valid[0])
			out[valid[0]] = Pending{pr, files, err}
			return out
		}
		for start := 0; start < len(valid); start += recordSlots {
			end := min(start+recordSlots, len(valid))
			if err := g.pending(f, repo, valid[start:end], out); err != nil {
				for _, n := range valid[end:] {
					out[n] = Pending{Err: err}
				}
				break
			}
		}
		return out
	}
}

func (g *GitHub) pending(f Forge, repo Repo, chunk []int, out map[int]Pending) error {
	fail := func(numbers []int, err error) error {
		for _, n := range numbers {
			out[n] = Pending{Err: err}
		}
		return err
	}
	raw, failed, err := g.records(repo, chunk, pendingQuery)
	if err != nil {
		return fail(chunk, err)
	}
	var ready []int
	for _, n := range chunk {
		p := Pending{Err: failed[n]}
		if p.Err == nil {
			p.PR, p.Err = pendingChange(raw[n], n)
		}
		if out[n] = p; p.Err == nil {
			ready = append(ready, n)
		}
	}
	if len(ready) == 0 {
		return nil
	}
	if raw, failed, err = g.records(repo, ready, pendingFilesQuery); err != nil {
		return fail(ready, err)
	}
	for _, n := range ready {
		p := out[n]
		if p.Err = failed[n]; p.Err == nil {
			var more bool
			if p.Files, more, p.Err = pendingFiles(raw[n], p.PR); p.Err == nil && more {
				pr, files, err := CompleteFiles(f, repo, n)
				if err == nil && (pr.HeadSHA != p.PR.HeadSHA || pr.ChangedFiles != p.PR.ChangedFiles) {
					err = unknown("pending change moved during complete file fallback")
				}
				p = Pending{pr, files, err}
			}
		}
		out[n] = p
	}
	return nil
}

// CompleteFiles reads a change and its files, and fails unless the forge's own count agrees.
func CompleteFiles(f Reads, repo Repo, number int) (*PullRequest, []ChangedFile, error) {
	pr, err := f.GetPullRequest(repo, number)
	if err != nil {
		return nil, nil, err
	}
	files, err := f.ListChangedFiles(repo, number)
	if err != nil {
		return nil, nil, err
	}
	if len(files) != pr.ChangedFiles {
		return nil, nil, fmt.Errorf("%s#%d lists %d changed files but the forge counts %d; the list is not provably complete",
			repo.Slug(), number, len(files), pr.ChangedFiles)
	}
	return pr, files, nil
}

func pendingChange(raw []byte, number int) (*PullRequest, error) {
	var w struct {
		Number, ChangedFiles           *int
		State, HeadRefOID, BaseRefName *string
		Merged                         *bool
		Author                         *actor
		HeadRepository, BaseRepository *struct{ NameWithOwner string }
	}
	if json.Unmarshal(raw, &w) != nil || w.Number == nil || *w.Number != number || w.State == nil || w.Merged == nil || w.HeadRefOID == nil ||
		!kit.IsFullSHA(*w.HeadRefOID) || w.BaseRefName == nil || *w.BaseRefName == "" || w.ChangedFiles == nil || *w.ChangedFiles < 0 {
		return nil, unknown("incomplete pending-change metadata")
	}
	state := strings.ToLower(*w.State)
	switch {
	case state != "open" && state != "closed" && state != "merged":
		return nil, unknown("unknown pending-change state")
	case state == "merged" && !*w.Merged:
		return nil, unknown("inconsistent pending-change merge state")
	case state == "merged":
		state = "closed"
	}
	pull := ghPullWire{PullRequest: PullRequest{Number: number, State: state, Merged: *w.Merged}, ChangedFiles: *w.ChangedFiles}
	author := w.Author.account()
	pull.User = restUser{Login: author.Login, ID: author.ID}
	pull.Head.SHA, pull.Base.Ref = *w.HeadRefOID, *w.BaseRefName
	if w.HeadRepository != nil {
		pull.Head.Repo = &ghPullRepoWire{FullName: w.HeadRepository.NameWithOwner}
	}
	if w.BaseRepository != nil {
		pull.Base.Repo = &ghPullRepoWire{FullName: w.BaseRepository.NameWithOwner}
	}
	return pull.change(), nil
}

var changeTypes = map[string]string{"ADDED": "added", "MODIFIED": "modified", "CHANGED": "modified", "DELETED": "removed",
	"RENAMED": "renamed", "COPIED": "copied"}

func pendingFiles(raw []byte, pr *PullRequest) (files []ChangedFile, more bool, err error) {
	bad := unknown("incomplete or moved pending-change files")
	var w struct {
		Number, ChangedFiles *int
		HeadRefOID           *string
		Files                *struct {
			TotalCount *int
			PageInfo   *struct{ HasNextPage *bool }
			Nodes      *[]*struct{ Path, ChangeType *string }
		}
	}
	is := func(got *int, want int) bool { return got != nil && *got == want }
	if json.Unmarshal(raw, &w) != nil || !is(w.Number, pr.Number) || w.HeadRefOID == nil || *w.HeadRefOID != pr.HeadSHA ||
		!is(w.ChangedFiles, pr.ChangedFiles) || w.Files == nil || !is(w.Files.TotalCount, pr.ChangedFiles) || w.Files.PageInfo == nil ||
		w.Files.PageInfo.HasNextPage == nil || w.Files.Nodes == nil {
		return nil, false, bad
	}
	seen := map[string]bool{}
	for _, n := range *w.Files.Nodes {
		if n == nil || n.Path == nil || *n.Path == "" || n.ChangeType == nil || seen[*n.Path] || changeTypes[*n.ChangeType] == "" {
			return nil, false, bad
		}
		seen[*n.Path] = true
		files = append(files, ChangedFile{Filename: *n.Path, Status: changeTypes[*n.ChangeType], PatchAbsent: true})
	}
	more = *w.Files.PageInfo.HasNextPage
	if len(files) > perPage || len(files) > pr.ChangedFiles || more && len(files) == 0 || !more && len(files) != pr.ChangedFiles {
		return nil, false, bad
	}
	return files, more, nil
}

// RecordReader answers the reads that judge one attestation from what a batch brought.
type RecordReader interface {
	GetIssueTyped(repo Repo, number int, kind Target) (*Issue, error)
	IssueTrustEvents(repo Repo, number int) (*TrustPayload, error)
	ListIssueLabelEvents(repo Repo, number int) ([]LabelEvent, error)
}

// record is one issue seen twice, around its history.
type record struct {
	repo   Repo
	number int
	issues [2]*Issue
	trust  *TrustPayload
	labels []LabelEvent
	errs   [4]error // first issue, trust, second issue, labels
	reads  int
}

func (r *record) is(repo Repo, number int) bool { return repo == r.repo && number == r.number }

func (r *record) GetIssueTyped(repo Repo, number int, kind Target) (*Issue, error) {
	if !r.is(repo, number) || kind != TargetIssue || r.reads >= len(r.issues) {
		return nil, unknown("unexpected batched attestation target or read")
	}
	r.reads++
	if err := r.errs[2*(r.reads-1)]; err != nil {
		return nil, err
	}
	if r.issues[r.reads-1] == nil {
		return nil, unknown("missing batched attestation issue")
	}
	issue := *r.issues[r.reads-1]
	return &issue, nil
}

func (r *record) IssueTrustEvents(repo Repo, number int) (*TrustPayload, error) {
	switch {
	case !r.is(repo, number):
		return nil, unknown("unexpected batched history target")
	case r.errs[1] == nil && r.trust == nil:
		return nil, unknown("missing batched body history")
	}
	return r.trust, r.errs[1]
}

func (r *record) ListIssueLabelEvents(repo Repo, number int) ([]LabelEvent, error) {
	if !r.is(repo, number) {
		return nil, unknown("unexpected batched label target")
	}
	return r.labels, r.errs[3]
}

var (
	recordQuery  = batchQuery(recordSlots, "", "issue", "number title body state url author"+who+" labels(first:100){pageInfo{hasNextPage} nodes{name}}")
	historyQuery = batchQuery(recordSlots, "", "issue", issueTrustFields)
	labelsQuery  = batchQuery(recordSlots, "", "issue", "timelineItems(first:100,itemTypes:[LABELED_EVENT,UNLABELED_EVENT]){pageInfo{hasNextPage} "+
		"nodes{__typename ...on LabeledEvent{createdAt actor"+who+" label{name}} ...on UnlabeledEvent{createdAt actor"+who+" label{name}}}}")
)

// Attestations gives a reader of many attestation issues, or nil when the forge has none. judge
// is called once for each number that could be asked for; the rest come back as errors.
func Attestations(f Forge) func(repo Repo, numbers []int, judge func(int, RecordReader)) map[int]error {
	g := planner(f)
	if g == nil {
		return nil
	}
	return func(repo Repo, numbers []int, judge func(int, RecordReader)) map[int]error {
		failed := map[int]error{}
		valid, bad := inRange(numbers)
		if !g.admits(repo) {
			for _, n := range append(valid, bad...) {
				failed[n] = kit.Refused("batched attestation repository is outside credential scope")
			}
			return failed
		}
		for _, n := range bad {
			failed[n] = kit.Refused("verifier attestation number must be a positive GraphQL Int")
		}
		for len(valid) > 0 {
			chunk := valid[:min(recordSlots, len(valid))]
			valid = valid[len(chunk):]
			records, err := g.attestations(f, repo, chunk)
			for _, n := range chunk {
				judge(n, records[n])
			}
			if err != nil {
				for _, n := range valid {
					failed[n] = err
				}
				break
			}
		}
		return failed
	}
}

func (g *GitHub) attestations(f Forge, repo Repo, chunk []int) (map[int]*record, error) {
	out := map[int]*record{}
	for _, n := range chunk {
		out[n] = &record{repo: repo, number: n}
	}
	for stage, query := range []string{recordQuery, historyQuery, recordQuery, labelsQuery} {
		raw, failed, err := g.records(repo, chunk, query)
		if err != nil {
			for _, r := range out {
				for later := stage; later < len(r.errs); later++ {
					r.errs[later] = err
				}
			}
			return out, err
		}
		for _, n := range chunk {
			r := out[n]
			if r.errs[stage] = failed[n]; failed[n] != nil {
				continue
			}
			switch stage {
			case 1:
				r.trust, r.errs[stage] = recordHistory(raw[n])
			case 3:
				var more bool
				if r.labels, more, r.errs[stage] = recordLabels(raw[n]); r.errs[stage] == nil && more {
					r.labels, r.errs[stage] = f.ListIssueLabelEvents(repo, n)
				}
			default:
				issue, more, err := recordIssue(raw[n], n)
				if err == nil && more {
					issue, err = f.GetIssueTyped(repo, n, TargetIssue)
				}
				r.issues[stage/2], r.errs[stage] = issue, err
			}
		}
	}
	return out, nil
}

func recordIssue(raw []byte, number int) (*Issue, bool, error) {
	var w snapIssue
	if json.Unmarshal(raw, &w) != nil {
		return nil, false, unknown("malformed batched issue")
	}
	if w.Number != number || !w.Labels.known() || w.State != "OPEN" && w.State != "CLOSED" {
		return nil, false, unknown("missing batched issue or label provenance")
	}
	return &Issue{Number: w.Number, Title: w.Title, Body: w.Body, State: strings.ToLower(w.State), URL: w.URL, Author: w.Author.account(),
		Labels: names(w.Labels.Nodes)}, *w.Labels.PageInfo.HasNextPage, nil
}

func recordHistory(raw []byte) (*TrustPayload, error) {
	var w snapIssue
	var written trustItem
	if json.Unmarshal(raw, &w) == nil && json.Unmarshal(raw, &written) == nil && w.Comments.known() {
		if p, err := written.payload(); err != nil || p.BodyHistoryKnown {
			return p, err
		}
	}
	return nil, unknown("missing batched body-history provenance")
}

func recordLabels(raw []byte) (events []LabelEvent, more bool, err error) {
	var w snapIssue
	if json.Unmarshal(raw, &w) != nil || !w.TimelineItems.known() {
		return nil, false, unknown("missing batched label-history provenance")
	}
	for _, e := range w.TimelineItems.Nodes {
		if e.Typename != "LabeledEvent" && e.Typename != "UnlabeledEvent" || e.Label == nil || e.Label.Name == "" {
			return nil, false, unknown("unknown batched label event")
		}
		by := e.Actor.account()
		events = append(events, LabelEvent{Name: e.Label.Name, AppliedBy: by.Login, AppliedByID: by.ID, CreatedAt: e.CreatedAt,
			Removed: e.Typename == "UnlabeledEvent"})
	}
	return events, *w.TimelineItems.PageInfo.HasNextPage, nil
}

// ChangesByBrief gives a reader of the changes that name a brief, or nil when the forge has none.
func ChangesByBrief(f Forge) func(Repo, string) ([]IssueSearchResult, error) {
	g := planner(f)
	if g == nil {
		return nil
	}
	return func(repo Repo, brief string) ([]IssueSearchResult, error) {
		brief = strings.TrimSpace(brief)
		if brief == "" || !oneToken(brief) {
			return nil, kit.Refused("brief-trailer lookup id must be one opaque token")
		}
		if !g.admits(repo) {
			return nil, kit.Refused("brief-trailer lookup target is outside the admitted repo")
		}
		m := markerSearch{text: "Brief: " + brief, what: "brief-trailer", changes: true}
		if issue := strings.TrimPrefix(brief, "issue-"); issuePlaceholder.MatchString(brief) {
			m.text, m.what = issue, "issue-trailer"
		}
		return g.searchMarkers(repo, m)
	}
}

var issuePlaceholder = regexp.MustCompile(`^issue-[1-9][0-9]*$`)

// RunSubject says what a run was started for.
func RunSubject(f Forge, repo Repo, run RunRef) (*WorkflowRunSubject, error) {
	if g, ok := backendOf(f).(*GitHub); ok {
		return g.runSubject(repo, run)
	}
	return nil, unknown("could-not-check: ReadWorkflowRunSubject is served only by the GitHub backend for %s", repo.Slug())
}

// DescendantDiff lists what changed between a commit and one built on it. Only GitLab serves it.
func DescendantDiff(f Forge, repo Repo, from, to string) ([]ChangedFile, error) {
	if g, ok := backendOf(f).(*GitLab); ok {
		return g.descendantDiff(repo, from, to)
	}
	return nil, unknown("could-not-check: ReadDescendantDiff is served only by the GitLab backend for %s", repo.Slug())
}
