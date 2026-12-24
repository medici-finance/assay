// Package admission says whether queued work may start: whether a pull request already carries its issue.
package admission

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// Issue is the issue a placeholder brief stands for. A merged pull request in partial does not finish it.
type Issue struct {
	Repo    string
	Number  int
	partial map[int]bool
}

var placeholderStem = regexp.MustCompile(`^(?:[a-zA-Z0-9_.-]+-)?issue-([1-9][0-9]*)$`)

type placeholderMeta struct {
	Schema, Brief, Repo string
	Issue               int
	Delivery            []any
}

// PlaceholderNumber is the issue number in the name of a placeholder brief, 0 for an ordinary brief.
func PlaceholderNumber(stem string) int {
	m := placeholderStem.FindStringSubmatch(stem)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// Carried reads the issue behind a brief's id, wherever its repository is; Number is 0 for an ordinary brief.
func Carried(root, id string) (Issue, error) {
	meta, err := readPlaceholder(root, id)
	return Issue{Repo: meta.Repo, Number: meta.Issue}, err
}

func readPlaceholder(root, id string) (none placeholderMeta, err error) {
	stream, stem, ok := strings.Cut(id, "/")
	n := PlaceholderNumber(stem)
	if !ok || n == 0 {
		return none, nil
	}
	if stream == "" || stream == "." || stream == ".." || strings.ContainsAny(stream, `/\`) {
		return none, fmt.Errorf("invalid placeholder stream %q", stream)
	}
	raw, err := readBelow(root, filepath.Join("docs", "streams", stream, stem+".md"))
	if err != nil {
		return none, fmt.Errorf("cannot read issue placeholder %s: %w", id, err)
	}
	var meta placeholderMeta
	if err := yaml.Unmarshal([]byte(briefdoc.Frontmatter(string(raw))), &meta); err != nil {
		return none, fmt.Errorf("invalid placeholder %s: %w", id, kit.OldNames(err, "admission.", "deskkit."))
	}
	if meta.Schema != "placeholder-v1" || meta.Brief != id || meta.Issue != n || !kit.ValidRepoSlug(meta.Repo) {
		return none, fmt.Errorf("placeholder %s has no matching repository and issue identity", id)
	}
	return meta, nil
}

// Placeholder reads the issue behind a brief's id for work in localRepo; Number is 0 for an ordinary brief.
func Placeholder(root, localRepo, id string) (none Issue, err error) {
	meta, err := readPlaceholder(root, id)
	if err != nil || meta.Issue == 0 {
		return none, err
	}
	if !strings.EqualFold(meta.Repo, localRepo) && !kit.IsAllowedRepo(meta.Repo) {
		return none, fmt.Errorf("source repo %s is outside the admitted scope", meta.Repo)
	}
	issue := Issue{Repo: meta.Repo, Number: meta.Issue}
	if len(meta.Delivery) > 0 {
		if issue.partial, err = partialDeliveries(meta.Delivery, meta.Repo, loadAliases(root)); err != nil {
			return none, fmt.Errorf("cannot resolve %s delivery: %w", id, err)
		}
	}
	return issue, nil
}

// readBelow reads a file that must not lie outside root, links included.
func readBelow(root, path string) ([]byte, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	return dir.ReadFile(path)
}

const aliasFile = "docs/streams/graph-repos.yaml"

// aliases are the repositories a tree's short names stand for, "" for one it withholds.
type aliases struct {
	repos map[string]string
	err   error // why there are none
}

func loadAliases(root string) aliases {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(aliasFile)))
	if os.IsNotExist(err) {
		return aliases{err: errors.New("the tree has no " + aliasFile + " to resolve the alias against")}
	}
	if err != nil {
		return aliases{err: fmt.Errorf("the alias registry could not be read (%v)", err)}
	}
	var doc struct {
		Schema string `yaml:"schema"`
		Repos  map[string]struct {
			Repo        *string `yaml:"repo"`
			Unpublished bool    `yaml:"unpublished"`
		} `yaml:"repos"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return aliases{err: fmt.Errorf("the alias registry could not be parsed (%v)", err)}
	}
	if doc.Schema != "graph-repos-v1" {
		return aliases{err: fmt.Errorf("the alias registry's schema is %q, not graph-repos-v1", doc.Schema)}
	}
	a := aliases{repos: map[string]string{}}
	for alias, e := range doc.Repos {
		a.repos[alias] = ""
		if e.Repo != nil && !e.Unpublished {
			a.repos[alias] = strings.TrimSpace(*e.Repo)
		}
	}
	return a
}

// resolve reads "<alias>#<number>".
func (a aliases) resolve(ref string) (repo string, n int, err error) {
	alias, num, ok := strings.Cut(strings.TrimSpace(ref), "#")
	n, bad := strconv.Atoi(num)
	if !ok || alias == "" || bad != nil || n <= 0 {
		return "", 0, errors.New("it is not an <alias>#<N> ref")
	}
	if a.err != nil {
		return "", 0, a.err
	}
	repo, known := a.repos[alias]
	switch {
	case !known:
		return "", 0, fmt.Errorf("alias %q is not in the registry", alias)
	case repo == "":
		return "", 0, fmt.Errorf("alias %q is withheld in this tree's registry", alias)
	}
	return repo, n, nil
}

// partialDeliveries are the pull requests of repo that a delivery list says cover only a part, and none says cover all.
func partialDeliveries(list []any, repo string, known aliases) (map[int]bool, error) {
	partial, full := map[int]bool{}, map[int]bool{}
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, errors.New("a delivery: entry is not a mapping")
		}
		in, _ := m["in"].(string)
		covers, _ := m["covers"].(string)
		covers = strings.TrimSpace(covers)
		if covers != "full" && covers != "partial" {
			continue
		}
		at, n, err := known.resolve(in)
		switch {
		case err != nil && covers == "partial":
			return nil, fmt.Errorf("could-not-check the delivery: claim %q: %w", in, err)
		case err != nil || !strings.EqualFold(at, repo):
		case covers == "full":
			full[n] = true
		default:
			partial[n] = true
		}
	}
	for n := range full {
		delete(partial, n)
	}
	return partial, nil
}

// Partial are the pull requests of repo that a brief's delivery list declares to be a part of its work. An error means that
// this is not certain.
func Partial(root, brief, briefID, repo string) (map[int]bool, error) {
	front, _, err := briefdoc.Split(brief)
	if err != nil {
		return nil, fmt.Errorf("the brief's frontmatter could not be read (%v)", err)
	}
	values, err := briefdoc.ParseMapping(front)
	if err != nil {
		return nil, fmt.Errorf("the brief's frontmatter could not be parsed (%v)", err)
	}
	want := strings.ToLower(strings.TrimSpace(briefID))
	named, _ := values["brief"].(string)
	switch got := workref.CanonicalBriefID(strings.TrimSpace(named)); {
	case strings.TrimSpace(named) == "":
		return nil, fmt.Errorf("the brief file carries no `brief:` id, so it cannot be tied to %s", want)
	case got == "":
		return nil, fmt.Errorf("the brief file's `brief:` id %q does not parse, so it cannot be tied to %s", named, want)
	case got != want:
		return nil, fmt.Errorf("the brief file is %s, not the dispatched item %s", got, want)
	}
	if values["delivery"] == nil {
		return nil, nil
	}
	list, ok := values["delivery"].([]any)
	if !ok {
		return nil, errors.New("the brief's delivery: is not a list")
	}
	return partialDeliveries(list, repo, loadAliases(root))
}

// carrier is a pull request whose trailers name an issue.
type carrier struct {
	number int
	merged bool
}

// Carriers finds the pull requests that carry an issue: in a repository's window of recent ones first, then by search.
type Carriers struct {
	Window func(repo string) (*forge.ChangeList, error)
	Search func(repo, id string) ([]forge.IssueSearchResult, error)

	windows   map[string]*window
	exhausted error // the forge's rate limit was hit: no further searches
}

type window struct {
	byIssue    map[int][]carrier
	searched   map[int]bool
	incomplete bool
	err        error
}

func (w *window) add(repo string, n int, state, body string, only int) {
	state = strings.ToUpper(strings.TrimSpace(state))
	trailers, err := workref.ParseTrailers(body)
	if err != nil || state != "OPEN" && state != "MERGED" {
		return
	}
	for _, t := range trailers {
		if t.Kind != workref.TrailerIssue || t.Repo != "" && !strings.EqualFold(t.Repo, repo) {
			continue
		}
		issue, err := strconv.Atoi(t.Value)
		if err == nil && issue > 0 && (only == 0 || only == issue) {
			w.byIssue[issue] = append(w.byIssue[issue], carrier{n, state == "MERGED"})
		}
	}
}

// Fill gives the window of a repository, so that it is not read again.
func (c *Carriers) Fill(repo string, list *forge.ChangeList, err error) *window {
	w := &window{byIssue: map[int][]carrier{}, searched: map[int]bool{}, err: err}
	if err == nil {
		w.incomplete = list.Incomplete
		for _, p := range list.Changes {
			w.add(repo, p.Number, p.State, p.Body, 0)
		}
	}
	if c.windows == nil {
		c.windows = map[string]*window{}
	}
	c.windows[strings.ToLower(repo)] = w
	return w
}

func (c *Carriers) window(repo string) *window {
	if w := c.windows[strings.ToLower(repo)]; w != nil {
		return w
	}
	list, err := c.Window(repo)
	return c.Fill(repo, list, err)
}

// pick prefers an open pull request. Merged ones declared partial do not count.
func (i Issue) pick(all []carrier) (first carrier) {
	for _, p := range all {
		switch {
		case !p.merged:
			return p
		case !i.partial[p.number] && first.number == 0:
			first = p
		}
	}
	return first
}

func (c *Carriers) find(i Issue) (none carrier, err error) {
	w := c.window(i.Repo)
	if w.err != nil {
		return none, w.err
	}
	found := i.pick(w.byIssue[i.Number])
	if found.number != 0 || w.searched[i.Number] || !w.incomplete {
		return found, nil
	}
	if c.exhausted != nil {
		return none, c.exhausted
	}
	hits, err := c.Search(i.Repo, fmt.Sprintf("issue-%d", i.Number))
	if err != nil {
		if forge.RateLimited(err) {
			c.exhausted = err
		}
		return none, err
	}
	w.searched[i.Number] = true
	delete(w.byIssue, i.Number)
	for _, p := range hits {
		w.add(i.Repo, p.Number, p.State, p.Body, i.Number)
	}
	return i.pick(w.byIssue[i.Number]), nil
}

// Check finds the pull request that carries the issue, and says what to do with it. The number is 0 for none.
func (c *Carriers) Check(i Issue) (number int, merged bool, why string, err error) {
	pr, err := c.find(i)
	at := fmt.Sprintf("%s#%d", i.Repo, i.Number)
	switch {
	case err != nil || pr.number == 0:
		return 0, false, "", err
	case pr.merged:
		why = fmt.Sprintf("issue %s has merged PR %s#%d; reconcile the open issue before starting fresh work", at, i.Repo, pr.number)
	default:
		why = fmt.Sprintf("issue %s has open PR %s#%d; resume that PR", at, i.Repo, pr.number)
	}
	return pr.number, pr.merged, why, nil
}

// Hold says why a placeholder brief must not start, or "". It is unknown when that could not be checked.
func (c *Carriers) Hold(root, repo, id string) (why string, unknown bool) {
	issue, err := Placeholder(root, repo, id)
	if err != nil {
		return "issue PR could-not-check: " + err.Error(), true
	}
	if issue.Number == 0 {
		return "", false
	}
	if _, _, why, err = c.Check(issue); err != nil {
		return fmt.Sprintf("issue PR could-not-check for %s#%d: %v", issue.Repo, issue.Number, err), true
	}
	return why, false
}
