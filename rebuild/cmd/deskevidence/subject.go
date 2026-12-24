package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/ruling"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// A brief that lands must be the one its recorded ruling was made on, at that version, and so must every brief its new
// Evidence names.

var (
	numberedBrief = regexp.MustCompile(`^docs/streams/([^/]+)/brief-([0-9]+)-[^/]*\.md$`)
	typedBrief    = regexp.MustCompile(`(?:[A-Za-z0-9_.-]+[:/]){1,3}b-[0-9]+(?:@[0-9]+)?`)
	gateMark      = regexp.MustCompile(`<!--\s*decision-gate:\s*(\S+?)\s*-->`)
)

// judged is the brief that lands, as the graph's registry knows it.
type judged struct {
	path, id, version, key string
	declaring              *workref.Context
	registry               workref.Registry
}

func (s site) checkSubjects(root string, c update) error {
	p := path.Clean(filepath.ToSlash(c.path))
	if !isBrief(p) {
		return nil
	}
	block, _, err := briefdoc.Split(string(c.new))
	if err != nil {
		return nil
	}
	fields, err := briefdoc.ParseFields(block)
	if err != nil {
		return nil
	}
	field := func(name string) string { return trim(fields.Values[name]) }
	j := judged{path: c.path, id: field("brief"), version: field("version"), key: field("id")}
	if j.id == "" {
		if m := numberedBrief.FindStringSubmatch(p); m != nil {
			j.id = m[1] + "/" + m[2]
		}
	}
	if err := j.checkEvidence(root, s.slug(), field("schema"), c); err != nil {
		return err
	}
	link := ruling.CommentLink.FindStringSubmatch(strings.Trim(field("ruling"), `"'`))
	if field("gate") != "human" || link == nil || link[3] != "issues" {
		return nil
	}
	return s.checkRuling(root, j, link, field("decision-issue"))
}

func (j *judged) revision(tail string) (uint64, error) {
	if j.version == "" {
		return 0, nil
	}
	n, err := strconv.ParseUint(j.version, 10, 64)
	if err != nil || n == 0 {
		return 0, kit.Refusedf("refused: landing %s: the brief's version: %q is not a positive integer%s", j.path, j.version, tail)
	}
	return n, nil
}

// checkRuling judges the comment behind the link of the brief's ruling.
func (s site) checkRuling(root string, j judged, link []string, decision string) error {
	version, err := j.revision(", so it cannot carry a revision-bound ruling")
	if err != nil || j.id == "" {
		return err
	}
	if err := j.register(root, s.slug()); err != nil {
		return kit.Unverifiablef(err, "could-not-check: landing %s: the ruling-subject registry", j.path)
	}
	on := forge.Repo{Owner: link[1], Name: link[2]}
	number, _ := strconv.Atoi(link[4])
	id, _ := strconv.ParseInt(link[5], 10, 64)
	var said *forge.Comment
	if comments, err := s.ListCommentsTyped(on, number, forge.TargetIssue); err == nil {
		i := slices.IndexFunc(comments, func(c forge.Comment) bool { return c.DatabaseID == id })
		if i < 0 {
			return kit.Refusedf("refused: landing %s: the ruling comment %d is not on %s#%d (deleted or never there)", j.path, id, on.Slug(), number)
		}
		said = &comments[i]
	}
	issue, err := s.GetIssueTyped(on, number, forge.TargetIssue)
	if err != nil {
		issue = nil
	}
	want, _ := strconv.Atoi(decision)
	state, reason, detail := s.bound(j, version, on, number, want, said, issue)
	switch state {
	case workref.Bound:
		return nil
	case workref.CouldNotCheck:
		return kit.Unverifiablef(nil, "could-not-check: landing %s: ruling subject (%s): %s", j.path, reason, detail)
	}
	return kit.Refusedf("refused: landing %s: the recorded ruling does not bind this brief's work subject (%s): %s", j.path, reason, detail)
}

// bound tells whether the comment is a person's ruling on the brief, made on its decision issue and never edited.
func (s site) bound(j judged, version uint64, on forge.Repo, number, want int, c *forge.Comment, issue *forge.Issue) (
	state workref.BindingState, reason, detail string) {
	refused, unread := workref.Refused, workref.CouldNotCheck
	is := func(state workref.BindingState, reason, format string, a ...any) (workref.BindingState, string, string) {
		return state, reason, fmt.Sprintf(format, a...)
	}
	const onIssue, edited, actor = "issue", "edited", "actor"
	switch {
	case c == nil:
		return is(unread, onIssue, "the ruling comment could not be read")
	case issue == nil:
		return is(unread, onIssue, "the decision issue could not be read")
	case want <= 0:
		return is(refused, onIssue, "the brief records no decision issue")
	case !strings.EqualFold(on.Slug(), s.slug()) || number != want:
		return is(refused, onIssue, "the ruling comment is on %s#%d, not on the brief's decision issue %s#%d", on.Slug(), number, s.slug(), want)
	case issue.Number != want:
		return is(refused, onIssue, "the issue read is %s#%d, not the brief's decision issue %s#%d", on.Slug(), issue.Number, s.slug(), want)
	case c.CreatedAt == "" || c.UpdatedAt == "":
		return is(unread, edited, "the forge did not report the ruling comment's creation and update times")
	case c.CreatedAt != c.UpdatedAt:
		return is(refused, edited, "the ruling comment was edited (created %s, updated %s)", c.CreatedAt, c.UpdatedAt)
	case c.Author.Type == "":
		return is(unread, actor, "the forge did not report the ruling author's account type")
	case c.Author.Type != "User" || strings.HasSuffix(strings.ToLower(c.Author.Login), "[bot]"):
		return is(refused, actor, "the ruling author is a %s account, not a person", c.Author.Type)
	}
	roster := kit.EffectiveConfig()
	mapped := func(login string) bool { return login != "" && strings.EqualFold(login, c.Author.Login) }
	if !slices.ContainsFunc(slices.Collect(maps.Values(roster.HumanLogins)), mapped) {
		return is(refused, actor, "the ruling author is not mapped as a human")
	}
	if pin := roster.Humans[strings.ToLower(c.Author.Login)]; pin > 0 && c.Author.ID == 0 {
		return is(unread, actor, "the forge did not report the ruling author's account ID")
	} else if pin > 0 && c.Author.ID != pin {
		return is(refused, actor, "the ruling author's account ID does not match the roster")
	}
	brief, err := workref.BriefSubject(j.id, version, j.declaring, j.registry)
	if err != nil {
		return is(unread, "subject", "the judged brief's identity %q does not resolve: %v", j.id, err)
	}
	body := strings.ReplaceAll(issue.Body, "\r\n", "\n")
	if !slices.ContainsFunc(gateMark.FindAllStringSubmatch(body, -1), func(m []string) bool {
		r, err := workref.Resolve(trim(m[1]), j.declaring, j.registry, workref.Brief)
		return err == nil && r.LogicalKey == brief.LogicalKey
	}) {
		return is(refused, onIssue, "the decision issue carries no decision-gate marker that resolves to %s", brief.LogicalKey)
	}
	b := workref.BindRulingSubject(workref.RulingEvidence{Comment: c.Body, CreatedAt: c.CreatedAt, Card: ruling.DecisionCard(body)}, brief,
		j.declaring, j.registry)
	if b.Reason == workref.ReasonCard {
		return b.State, "card-unavailable", b.Detail
	}
	return b.State, "subject", b.Reason + ": " + b.Detail
}

// register finds the names the checkout's graph registry gives its repositories, the brief's own among them.
func (j *judged) register(root, slug string) error {
	raw, err := os.ReadFile(filepath.Join(root, "docs", "streams", "graph-repos.yaml"))
	var roots []workref.Root
	if errors.Is(err, os.ErrNotExist) {
		j.declaring = &workref.Context{Cell: "local", Repo: "local"}
		if ref, err := workref.Parse(j.id, workref.Brief); err == nil && ref.Cell != "" {
			j.declaring = &workref.Context{Cell: ref.Cell, Repo: ref.Repo}
		}
		roots = []workref.Root{{Cell: j.declaring.Cell, Repo: j.declaring.Repo}}
	} else if err != nil {
		return err
	} else if roots, j.declaring, err = readGraph(raw, slug); err != nil {
		return err
	}
	if j.registry, err = workref.NewRegistry(roots, nil); err != nil || j.key == "" {
		return err
	}
	r, err := workref.Resolve(j.id, j.declaring, j.registry, workref.Brief)
	if err != nil {
		return fmt.Errorf("the brief's identity %q does not resolve: %v", j.id, err)
	}
	j.registry, err = workref.NewRegistry(roots, []workref.Binding{{Identity: r.Identity, Key: j.key}})
	return err
}

func readGraph(raw []byte, slug string) (roots []workref.Root, declaring *workref.Context, err error) {
	var graph struct {
		Schema, Cell, Self string
		Repos              map[string]struct {
			Cell        string
			Repo        *string
			Unpublished bool
		}
	}
	if err := yaml.Unmarshal(raw, &graph); err != nil || graph.Schema != "graph-repos-v1" {
		return nil, nil, errors.New("invalid docs/streams/graph-repos.yaml")
	}
	var ours, published []string
	cells := map[string]string{}
	for _, alias := range kit.SortedKeys(graph.Repos) {
		e := graph.Repos[alias]
		cells[alias] = e.Cell
		if e.Cell == "" {
			cells[alias] = graph.Cell
		}
		roots = append(roots, workref.Root{Cell: cells[alias], Repo: alias})
		if e.Repo != nil && strings.EqualFold(*e.Repo, slug) {
			ours = append(ours, alias)
		}
		if !e.Unpublished {
			published = append(published, alias)
		}
	}
	self := graph.Self
	switch {
	case self != "":
	case len(ours) == 1:
		self = ours[0]
	case len(published) == 1:
		self = published[0]
	default:
		return nil, nil, fmt.Errorf("the alias registry names no declaring alias for %s", slug)
	}
	cell, ok := cells[self]
	if !ok {
		return nil, nil, fmt.Errorf("self alias %q is not in the alias registry", self)
	}
	return roots, &workref.Context{Cell: cell, Repo: self}, nil
}

// checkEvidence refuses new Evidence that names this brief at another version.
func (j *judged) checkEvidence(root, slug, schema string, c update) error {
	had := evidenceLines(c.old)
	var refs []string
	for _, l := range evidenceLines(c.new) {
		if !slices.Contains(had, l) {
			refs = append(refs, typedBrief.FindAllString(l, -1)...)
		}
	}
	if refs == nil || j.id == "" {
		return nil
	}
	if err := j.register(root, slug); err != nil {
		return kit.Unverifiablef(err, "could-not-check: landing %s: the Evidence subject registry", j.path)
	}
	version, err := j.revision("")
	if err != nil {
		return err
	}
	if version == 0 && schema != "" && schema != "brief-v1" {
		version = 1
	}
	own, err := workref.BriefSubject(j.id, version, j.declaring, j.registry)
	if err != nil {
		return kit.Unverifiablef(err, "could-not-check: landing %s: the brief's identity %q does not resolve", j.path, j.id)
	}
	for _, ref := range refs {
		r, err := workref.Resolve(ref, j.declaring, j.registry, workref.Brief)
		if err != nil || r.LogicalKey != own.LogicalKey {
			continue
		}
		if r.Compatibility == "" {
			err = fmt.Errorf("%q has no brief fullId", ref)
		} else {
			_, err = workref.ResolveQualified(r.Compatibility, nil)
		}
		if err != nil {
			return kit.Unverifiablef(err, "could-not-check: landing %s: the Evidence reference %q", j.path, ref)
		}
		named := workref.SubjectOf(r)
		if own.Revision != 0 && named.Revision == 0 {
			return kit.Unverifiablef(errors.New("could-not-check: work-subject"), "could-not-check: landing %s: the Evidence names %q, which does not "+
				"establish revision %d of this brief", j.path, ref, own.Revision)
		}
		if !workref.SameSubject(own, named) {
			return kit.Refusedf("refused: landing %s: the Evidence names %q, not this brief's subject %s: checked-failed: work-subject", j.path, ref, own)
		}
	}
	return nil
}

func evidenceLines(content []byte) (out []string) {
	in := false
	for l := range strings.SplitSeq(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n") {
		if strings.HasPrefix(l, "## ") {
			in = trim(l) == "## Evidence"
		} else if in {
			out = append(out, l)
		}
	}
	return out
}
