// Package worksource reads the briefs that a checkout's HEAD defines under a qualified identity, and resolves the
// briefs a pull request's trailer names among them.
package worksource

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/readercaps"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// Subject is one version of a brief at one commit.
type Subject struct {
	UUID       string `json:"uuid"`
	Version    uint64 `json:"version"`
	Repository string `json:"repository"`
	Commit     string `json:"commit"`
	Path       string `json:"path"`
}

var (
	uuid  = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	label = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	sha   = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

func (s Subject) Validate() error {
	if !uuid.MatchString(s.UUID) || s.Version == 0 || !kit.ValidRepoSlug(s.Repository) || !sha.MatchString(s.Commit) {
		return kit.Refused("invalid exact brief subject")
	}
	if s.Path == "" || path.Clean(s.Path) != s.Path || strings.ContainsAny(s.Path, "\\ \t\r\n:") || strings.HasPrefix(s.Path, "/") ||
		strings.HasPrefix(s.Path, "../") {
		return kit.Refused("invalid repository-relative brief subject path")
	}
	return nil
}

// Catalog is what one repository defines. Subjects are keyed by brief.
type Catalog struct {
	Declaring workref.Context
	Registry  workref.Registry
	Subjects  map[workref.Identity][]Subject
	Label     string // the repository's name in a claim key
}

// Local reads the catalog of the checkout around root. An empty repository stands for the origin's.
func Local(root, repository string) (c Catalog, err error) {
	fail := func(what string, err error) (Catalog, error) {
		return Catalog{}, kit.Unverifiable("work source "+what, err)
	}
	top, err := kit.Toplevel(root)
	if err != nil {
		return fail("repository unreadable", err)
	}
	repo, err := git.Open(top)
	if err != nil {
		return fail("repository unreadable", err)
	}
	head, err := repo.Resolve("HEAD")
	if err != nil {
		return fail("commit unavailable", errors.Unwrap(err))
	}
	names, err := repo.Files(head)
	if err != nil {
		return fail("tree unreadable", err)
	}
	if repository == "" {
		urls, pinned, err := repo.PinnedRemoteURLs("origin", false)
		if err == nil && pinned != "" {
			err = fmt.Errorf("gitcore: remote-urls origin: %w: worktree-scope config sets remote.origin.url", git.ErrScopeUnmerged)
		}
		if errors.Is(err, git.ErrScopeUnmerged) {
			return fail("origin could be changed by worktree-scope or include config", err)
		}
		if err != nil || len(urls) != 1 {
			return Catalog{}, kit.Unverifiable("unambiguous work source origin unavailable", err)
		}
		if repository, err = forge.RemoteSlug(urls[0]); err != nil {
			return Catalog{}, err
		}
	}
	raw, err := repo.FileAt(head, "docs/streams/graph-repos.yaml")
	if err != nil {
		return fail("graph registry unavailable", err)
	}
	roots, err := c.readRegistry(raw, repository)
	if err != nil {
		return Catalog{}, err
	}
	c.Subjects, c.Label = map[workref.Identity][]Subject{}, kit.RepoShortLabel(repository)
	var bindings []workref.Binding
	for _, name := range names {
		if !isBriefPath(name) {
			continue
		}
		id, subject, err := c.readBrief(repo, Subject{Repository: repository, Commit: head, Path: name})
		if err != nil {
			return Catalog{}, kit.Unverifiable("incomplete work source observations", err)
		}
		if subject.UUID != "" {
			c.Subjects[id] = append(c.Subjects[id], subject)
			bindings = append(bindings, workref.Binding{Identity: id, Key: subject.UUID})
		}
	}
	if c.Registry, err = workref.NewRegistry(roots, bindings); err != nil {
		return Catalog{}, kit.Refused("work source registry: " + err.Error())
	}
	return c, nil
}

func (c *Catalog) readRegistry(raw, repository string) (roots []workref.Root, err error) {
	var graph struct {
		Schema, Cell string
		Repos        map[string]struct {
			Cell string
			Repo *string
		}
	}
	if err := yaml.Unmarshal([]byte(raw), &graph); err != nil || graph.Schema != "graph-repos-v1" {
		return nil, kit.Refused("invalid work source graph registry")
	}
	for alias, entry := range graph.Repos {
		cell := entry.Cell
		if cell == "" {
			cell = graph.Cell
		}
		roots = append(roots, workref.Root{Cell: cell, Repo: alias})
		if entry.Repo != nil && *entry.Repo == repository {
			if c.Declaring.Repo != "" {
				return nil, kit.Refused("ambiguous source repository aliases")
			}
			c.Declaring = workref.Context{Cell: cell, Repo: alias}
		}
	}
	if c.Declaring.Repo == "" {
		return nil, kit.Unverifiable("source repository has no published owning root", nil)
	}
	return roots, nil
}

func isBriefPath(name string) bool {
	rel, ok := strings.CutPrefix(name, "docs/streams/")
	return ok && strings.Count(rel, "/") == 1 && strings.HasPrefix(path.Base(name), "brief-") && strings.HasSuffix(name, ".md")
}

// readBrief leaves the UUID empty for a brief without a qualified identity.
func (c *Catalog) readBrief(repo *git.Repo, s Subject) (id workref.Identity, _ Subject, err error) {
	fail := func(format string, a ...any) (workref.Identity, Subject, error) {
		return id, s, fmt.Errorf(format, a...)
	}
	raw, err := repo.FileAt(s.Commit, s.Path)
	if err != nil {
		return id, s, err
	}
	block, _, err := briefdoc.Split(raw)
	if err != nil {
		return id, s, err
	}
	fields, err := briefdoc.ParseFields(block)
	if err != nil {
		return id, s, err
	}
	declared := fields.Values["brief"]
	if declared == "" {
		return id, s, nil
	}
	ref, err := workref.Parse(declared, workref.Brief)
	switch id = ref.Identity; {
	case err != nil || ref.Cell == "" || ref.Repo == "" || ref.Revision != 0:
		return fail("invalid work definition in %s", s.Path)
	case ref.Cell != c.Declaring.Cell || ref.Repo != c.Declaring.Repo:
		return fail("foreign work definition in %s", s.Path)
	case !strings.HasPrefix(s.Path, "docs/streams/"+ref.Stream+"/brief-"+ref.Number+"-"):
		return fail("work definition path mismatch in %s", s.Path)
	}
	if s.Version, err = strconv.ParseUint(fields.Values["version"], 10, 64); err != nil {
		return fail("invalid work version in %s", s.Path)
	}
	s.UUID = fields.Values["id"]
	return id, s, s.Validate()
}

// Select finds the brief a reference names.
func (c Catalog) Select(ref string) (workref.Result, Subject, error) {
	fail := func(err error) (workref.Result, Subject, error) { return workref.Result{}, Subject{}, err }
	r, err := workref.Resolve(ref, &c.Declaring, c.Registry, workref.Brief)
	if err != nil {
		return fail(kit.Refused("work reference: " + err.Error()))
	}
	found := c.Subjects[r.Identity]
	if len(found) == 0 {
		return fail(kit.Unverifiable("exact brief source observation unavailable", nil))
	}
	s := found[0]
	switch {
	case len(found) > 1:
		return fail(kit.Refused("ambiguous brief source observation"))
	case !label.MatchString(c.Label):
		return fail(kit.Refused("ambiguous repository claim label"))
	case r.LogicalKey != s.UUID:
		return fail(kit.Refused("resolved logical key does not bind the observed brief UUID"))
	case r.Revision != 0 && r.Revision != s.Version:
		return fail(kit.Unverifiable("requested exact brief revision unavailable", nil))
	}
	return r, s, nil
}

// Qualified reports whether a trailer's value needs the catalog: it names a revision or a typed number.
func Qualified(value string) bool {
	return strings.Contains(value, "@") || strings.Contains(value, ":b-") || strings.Contains(value, "/b-") ||
		strings.Contains(value, ":m-") || strings.Contains(value, "/m-")
}

// CheckTrailer resolves the briefs a trailer names. No reader of this release supports such a trailer, so one that
// resolves is refused all the same.
func CheckTrailer(t workref.Trailer, root string) error {
	c, err := Local(root, "")
	if err != nil {
		return err
	}
	values := []string{t.Value}
	if t.Kind == workref.TrailerAuthors {
		values = strings.FieldsFunc(t.Value, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
	}
	seen := map[string]bool{}
	for _, v := range values {
		r, _, err := c.Select(v)
		if err != nil {
			return err
		}
		if local := r.Cell == c.Declaring.Cell && r.Repo == c.Declaring.Repo; local == (t.Kind == workref.TrailerCrossRepoBrief) {
			return kit.Refused("brief trailer owning root disagrees with link kind")
		}
		if seen[r.LogicalKey] {
			return kit.Refused("duplicate logical brief trailer")
		}
		seen[r.LogicalKey] = true
	}
	need := readercaps.Require(readercaps.Operation{Operation: "trailer", Schemas: []string{"brief-v4"}, Semantics: []string{"qualified-brief-subject-v1"}})
	switch result := readercaps.Assess(need, readercaps.ForTool("desktools")); result.State {
	case readercaps.Supported:
		return nil
	case readercaps.Unsupported:
		return kit.Refused(result.Reason)
	default:
		return kit.Unverifiable(result.Reason, nil)
	}
}
