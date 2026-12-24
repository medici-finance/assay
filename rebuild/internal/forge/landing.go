package forge

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	gitlab "gitlab.com/gitlab-org/api/client-go"
)

const landingQuery = `query EvidenceLandingSnapshot($owner:String!,$name:String!,$number:Int!,$branch:String!,$file:String!){
 repository(owner:$owner,name:$name){
  visibility
  ref(qualifiedName:$branch){target{__typename oid ... on Commit{
   file(path:$file){mode object{__typename oid ... on Blob{byteSize isBinary text}}}
  }}}
  issue(number:$number){
   number title body state url author{login __typename ... on User{databaseId} ... on Bot{databaseId}}
   lastEditedAt
   comments(first:100){pageInfo{hasNextPage} nodes{createdAt lastEditedAt author{login __typename ... on User{databaseId} ... on Bot{databaseId}}}}
   labels(first:100){pageInfo{hasNextPage} nodes{name}}
   timelineItems(first:100,itemTypes:[LABELED_EVENT,UNLABELED_EVENT]){
    pageInfo{hasNextPage} nodes{__typename
     ... on LabeledEvent{createdAt actor{login __typename} label{name}}
     ... on UnlabeledEvent{createdAt actor{login __typename} label{name}}
    }
   }
  }
 }
}`

// landing serves every read an evidence write is judged by from one look at the
// forge, and makes the write conditional on what that look showed.
type landing struct {
	Forge
	repo         Repo
	file, branch string
	issue        *Issue
	prior        *FileContent
	absent       bool
	snap         *snapshot
	project      *gitlab.Project
	attempted    bool
}

// ForLanding prepares a forge from Open for one write of file on branch.
func ForLanding(f Forge, repo Repo, file, branch string) Forge {
	c, ok := f.(*checked)
	if !ok {
		return f
	}
	if _, nested := c.Forge.(*landing); nested {
		return f
	}
	return &checked{Forge: &landing{Forge: c.Forge, repo: repo, file: file, branch: branch}, role: c.role}
}

// RenewLanding gives a landing the backend, and so the credential, of a newly opened forge.
func RenewLanding(old, next Forge) error {
	o, ok := old.(*checked)
	n, nok := next.(*checked)
	if !ok || !nok {
		return refuse("credential renewal needs two checked forges")
	}
	if o.role != n.role {
		return refuse("credential renewal refused: role %q cannot take the forge of role %q", o.role, n.role)
	}
	if _, nested := n.Forge.(*landing); nested {
		return refuse("credential renewal needs a freshly resolved forge, not another landing")
	}
	slot := &o.Forge
	if l, ok := o.Forge.(*landing); ok {
		slot = &l.Forge
	}
	if a, b := backendName(*slot), backendName(n.Forge); a != b {
		return refuse("credential renewal refused: the forge changed from %s to %s", a, b)
	}
	*slot = n.Forge
	return nil
}

func backendName(f Forge) string {
	if _, ok := f.(*GitLab); ok {
		return "*deskkit.GitLabForge"
	}
	return "*deskkit.GitHubForge"
}

func (l *landing) GetIssueTyped(repo Repo, number int, kind Target) (*Issue, error) {
	if repo != l.repo || kind != TargetIssue {
		return l.Forge.GetIssueTyped(repo, number, kind)
	}
	if l.issue != nil && l.issue.Number == number {
		return cloneIssue(l.issue), nil
	}
	if g, ok := l.Forge.(*GitHub); ok && l.issue == nil && !l.attempted {
		s, err := g.snapshot(repo, number, l.file, l.branch)
		if err != nil {
			return nil, err
		}
		l.snap, l.issue, l.prior, l.absent = s, s.issue, s.file, s.file == nil
		return cloneIssue(l.issue), nil
	}
	issue, err := l.Forge.GetIssueTyped(repo, number, kind)
	if err == nil && issue != nil && l.issue == nil {
		l.issue = cloneIssue(issue)
	}
	return issue, err
}

func cloneIssue(i *Issue) *Issue {
	c := *i
	c.Labels = slices.Clone(i.Labels)
	return &c
}

func (l *landing) snapped(repo Repo, number int) bool {
	return l.snap != nil && repo == l.repo && number == l.issue.Number
}

func (l *landing) IssueTrustEvents(repo Repo, number int) (*TrustPayload, error) {
	if l.snapped(repo, number) {
		p := *l.snap.trust
		p.Events = slices.Clone(p.Events)
		return &p, nil
	}
	return l.Forge.IssueTrustEvents(repo, number)
}

func (l *landing) ListIssueLabelEvents(repo Repo, number int) ([]LabelEvent, error) {
	if l.snapped(repo, number) && !l.snap.moreEvents {
		return slices.Clone(l.snap.events), nil
	}
	return l.Forge.ListIssueLabelEvents(repo, number)
}

func (l *landing) RepoVisibility(repo Repo) (string, error) {
	if l.snap != nil && repo == l.repo {
		return l.snap.visibility, nil
	}
	g, ok := l.Forge.(*GitLab)
	if !ok || repo != l.repo || l.attempted {
		return l.Forge.RepoVisibility(repo)
	}
	if l.project == nil {
		p, err := g.project(repo)
		if err != nil {
			return "", err
		}
		if p.Visibility == "" || p.DefaultBranch == "" {
			return "", unknown("evidence project response has no visibility or default branch")
		}
		l.project = p
	}
	return string(l.project.Visibility), nil
}

func (l *landing) ReadFile(repo Repo, in ReadFileInput) (*FileContent, error) {
	if l.attempted || repo != l.repo || in.File != l.file || in.Ref != l.branch {
		return l.Forge.ReadFile(repo, in)
	}
	if l.absent {
		return nil, &APIError{Status: http.StatusNotFound, Method: "GET", Path: l.file}
	}
	if l.prior != nil {
		return cloneFile(l.prior), nil
	}
	f, err := l.Forge.ReadFile(repo, in)
	l.absent = NotFound(err)
	if err == nil && f != nil {
		if f.Exists && f.SHA == "" {
			return nil, unknown("evidence destination has no conditional-write revision")
		}
		l.prior = cloneFile(f)
	}
	return f, err
}

func cloneFile(f *FileContent) *FileContent {
	c := *f
	c.Content = slices.Clone(f.Content)
	return &c
}

func (l *landing) WriteFile(repo Repo, in WriteFileInput) (*WriteFileResult, error) {
	if l.attempted {
		return nil, refuse("evidence publication already attempted; obtain a fresh snapshot and reconcile the previous outcome")
	}
	here := repo == l.repo && in.File == l.file
	existed := l.prior != nil && l.prior.Exists
	bind := func() error {
		if !existed {
			return nil
		}
		err := in.checkVersion(true, l.prior.SHA)
		in.ExpectedSHA = l.prior.SHA
		return err
	}
	if g, ok := l.Forge.(*GitLab); ok && l.project != nil && here && in.basedOn() == l.branch && (l.prior != nil || l.absent) {
		if err := bind(); err != nil {
			return nil, err
		}
		l.attempted = in.Branch != l.project.DefaultBranch
		return g.writeOver(repo, in, l.project, l.prior)
	}
	if l.snap != nil && here && in.Branch == l.branch && in.StartBranch == "" {
		l.attempted = true
		res, err := l.Forge.(*GitHub).writeOver(repo, in, l.prior)
		if err != nil {
			return nil, because(err, "conditional evidence write not confirmed; reconcile the destination before retrying")
		}
		return res, nil
	}
	if here && (in.Branch == l.branch || in.StartBranch == l.branch) {
		if err := bind(); err != nil {
			return nil, err
		}
		if !existed && l.absent {
			if in.ExpectedSHA != "" {
				return nil, refuse("refusing a write to %s on %s conditional on content id %s: the validators read no file there",
					in.File, in.Branch, in.ExpectedSHA)
			}
			in.ExpectAbsent = true
		}
	}
	return l.Forge.WriteFile(repo, in)
}

type snapshot struct {
	issue      *Issue
	trust      *TrustPayload
	events     []LabelEvent
	moreEvents bool
	visibility string
	file       *FileContent
}

// wholeConn tells a list that is missing from one that is empty.
type wholeConn[T any] struct {
	PageInfo *struct{ HasNextPage *bool }
	Nodes    []T
}

func (c *wholeConn[T]) known() bool {
	return c != nil && c.PageInfo != nil && c.PageInfo.HasNextPage != nil && c.Nodes != nil
}

type snapIssue struct {
	Number                  int
	Title, Body, State, URL string
	Author                  *actor
	Comments                *wholeConn[writing]
	Labels                  *wholeConn[ghLabelWire]
	TimelineItems           *wholeConn[struct {
		Typename  string `json:"__typename"`
		CreatedAt string
		Actor     *actor
		Label     *ghLabelWire
	}]
}

const cannotSnap = "cannot read evidence publication snapshot: "

func (g *GitHub) snapshot(repo Repo, number int, file, branch string) (*snapshot, error) {
	var out struct {
		Data struct {
			Repository *struct {
				Visibility string
				Issue      json.RawMessage
				Ref        *struct {
					Target *struct {
						Typename string `json:"__typename"`
						OID      string
						File     json.RawMessage
					}
				}
			}
		}
		Errors []struct {
			Type string
			Path []any
		}
	}
	v := repoVars(repo, "number", number, "branch", "refs/heads/"+strings.TrimPrefix(branch, "refs/heads/"), "file", file)
	if err := g.graphql(landingQuery, v, &out); err != nil {
		return nil, err
	}
	bad := func(reason string) (*snapshot, error) { return nil, unknown("%s", cannotSnap+reason) }
	if len(out.Errors) > 0 {
		if len(out.Errors) != 1 || out.Errors[0].Type != "NOT_FOUND" {
			return bad("GraphQL returned errors")
		}
		if !slices.Equal(out.Errors[0].Path, []any{"repository", "ref", "target", "file"}) {
			return bad("GraphQL NOT_FOUND outside destination file")
		}
	}
	r := out.Data.Repository
	if r == nil || r.Ref == nil || r.Ref.Target == nil || r.Ref.Target.Typename != "Commit" || len(r.Ref.Target.OID) != 40 {
		return bad("missing repository or branch commit")
	}
	if !slices.Contains([]string{"PUBLIC", "PRIVATE", "INTERNAL"}, r.Visibility) {
		return bad("missing or unknown live repository visibility")
	}
	var w snapIssue
	if json.Unmarshal(r.Issue, &w) != nil {
		return bad("missing or malformed attestation issue")
	}
	var written trustItem
	if json.Unmarshal(r.Issue, &written) != nil {
		return bad("malformed attestation history")
	}
	trust, err := written.payload()
	if w.Number != number || !w.Labels.known() || !w.TimelineItems.known() || !w.Comments.known() || err == nil && !trust.BodyHistoryKnown {
		return bad("incomplete attestation issue, labels or history")
	}
	if err != nil {
		return bad("malformed trust history")
	}
	s := &snapshot{trust: trust, visibility: strings.ToLower(r.Visibility), moreEvents: *w.TimelineItems.PageInfo.HasNextPage,
		issue: &Issue{Number: w.Number, Title: w.Title, Body: w.Body, State: strings.ToLower(w.State), URL: w.URL,
			Author: w.Author.account(), Labels: names(w.Labels.Nodes)}}
	if *w.Labels.PageInfo.HasNextPage {
		issue, err := g.GetIssueTyped(repo, number, TargetIssue)
		if err != nil {
			return nil, err
		}
		s.issue.Labels = issue.Labels
	}
	for _, e := range w.TimelineItems.Nodes {
		if e.Typename != "LabeledEvent" && e.Typename != "UnlabeledEvent" {
			return bad("unrecognised label event")
		}
		if e.Label == nil || e.Label.Name == "" {
			return bad("unreadable label event")
		}
		s.events = append(s.events, LabelEvent{Name: e.Label.Name, AppliedBy: e.Actor.account().Login, CreatedAt: e.CreatedAt,
			Removed: e.Typename == "UnlabeledEvent"})
	}
	raw := r.Ref.Target.File
	switch {
	case len(raw) == 0:
		return bad("missing destination lookup")
	case string(raw) == "null":
		return s, nil
	case len(out.Errors) > 0:
		return bad("GraphQL NOT_FOUND without an absent destination")
	}
	s.file, err = g.snapFile(repo, raw)
	return s, err
}

func (g *GitHub) snapFile(repo Repo, raw json.RawMessage) (*FileContent, error) {
	const regular, incomplete = 0o100644, cannotSnap + "destination is not a complete regular text blob"
	var f struct {
		Mode   int
		Object *struct {
			Typename string `json:"__typename"`
			OID      string
			ByteSize *int
			IsBinary *bool
			Text     *string
		}
	}
	if json.Unmarshal(raw, &f) != nil {
		return nil, unknown(cannotSnap + "malformed destination lookup")
	}
	b := f.Object
	if f.Mode != regular || b == nil || b.Typename != "Blob" || b.IsBinary == nil || *b.IsBinary || b.ByteSize == nil || *b.ByteSize < 0 {
		return nil, unknown(incomplete)
	}
	file := &FileContent{SHA: b.OID, Exists: true, Kind: FileRegular}
	if b.Text != nil && *b.ByteSize == len(*b.Text) && isBlob(b.OID, []byte(*b.Text)) {
		file.Content = []byte(*b.Text)
		return file, nil
	}
	// The text GraphQL gives is cut or altered for some blobs; the blob itself is not.
	if !fullID.MatchString(b.OID) {
		return nil, unknown(incomplete)
	}
	var w restBlob
	if _, err := g.get(repo, &w, "/git/blobs/%s", b.OID); err != nil {
		if NotFound(err) {
			err = nil
		}
		return nil, kit.Unverifiable(cannotSnap+"destination blob unreadable", err)
	}
	content, err := w.bytes()
	if w.Encoding != "base64" || !strings.EqualFold(w.SHA, b.OID) || w.Size == nil || *w.Size != *b.ByteSize ||
		err != nil || len(content) != *b.ByteSize || !utf8.Valid(content) {
		return nil, unknown(incomplete)
	}
	if !isBlob(b.OID, content) {
		return nil, unknown(cannotSnap + "destination bytes do not match the returned Git blob")
	}
	file.Content = content
	return file, nil
}
