// Package worksource binds a typed work reference to the exact brief it names at this checkout's HEAD.
package worksource

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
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

// Subject is one brief revision as a commit holds it.
type Subject struct {
	UUID       string `json:"uuid"`
	Version    uint64 `json:"version"`
	Repository string `json:"repository"`
	Commit     string `json:"commit"`
	Path       string `json:"path"`
}

var (
	uuidPattern   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
	labelPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

func (s Subject) Validate() error {
	if !uuidPattern.MatchString(s.UUID) || s.Version == 0 || !kit.ValidRepoSlug(s.Repository) || !commitPattern.MatchString(s.Commit) {
		return kit.Refused("invalid exact brief subject")
	}
	if s.Path == "" || path.Clean(s.Path) != s.Path || strings.ContainsAny(s.Path, "\\ \t\r\n:") || strings.HasPrefix(s.Path, "/") || strings.HasPrefix(s.Path, "../") {
		return kit.Refused("invalid repository-relative brief subject path")
	}
	return nil
}

type record struct {
	identity workref.Identity
	subject  Subject
}

// Catalog is every brief of a checkout that has an identity.
type Catalog struct {
	declaring workref.Context
	registry  workref.Registry
	label     string
	records   []record
}

// Selection is a reference with the one brief it names, and the key a claim on that brief has.
type Selection struct {
	Reference workref.Result
	Subject   Subject
	ClaimKey  string
}

func (c Catalog) Select(value string) (none Selection, err error) {
	r, err := workref.Resolve(value, &c.declaring, c.registry, workref.Brief)
	if err != nil {
		return none, kit.Refused("work reference: " + err.Error())
	}
	var found []Subject
	for _, rec := range c.records {
		if rec.identity == r.Identity {
			found = append(found, rec.subject)
		}
	}
	if len(found) > 1 {
		return none, kit.Refused("ambiguous brief source observation")
	}
	if len(found) == 0 {
		return none, kit.Unverifiable("exact brief source observation unavailable", nil)
	}
	s := found[0]
	if err := s.Validate(); err != nil {
		return none, err
	}
	if !labelPattern.MatchString(c.label) {
		return none, kit.Refused("ambiguous repository claim label")
	}
	if r.LogicalKey != s.UUID {
		return none, kit.Refused("resolved logical key does not bind the observed brief UUID")
	}
	if r.Revision != 0 && r.Revision != s.Version {
		return none, kit.Unverifiable("requested exact brief revision unavailable", nil)
	}
	return Selection{r, s, c.label + "--" + r.Stream + "--" + r.Number}, nil
}

func (s Selection) Validate() error {
	if err := s.Subject.Validate(); err != nil {
		return err
	}
	r := s.Reference
	if !strings.HasPrefix(s.Subject.Path, "docs/streams/"+r.Stream+"/brief-"+r.Number+"-") || !strings.HasSuffix(s.Subject.Path, ".md") {
		return kit.Refused("selected subject path differs from brief identity")
	}
	if _, err := workref.Parse(r.Spelling, workref.Brief); err != nil {
		return kit.Refused("selected original spelling is invalid")
	}
	if r.Kind != workref.Brief || r.LogicalKey != s.Subject.UUID || r.Compatibility != r.Identity.Compatibility() ||
		r.Revision != 0 && r.Revision != s.Subject.Version {
		return kit.Refused("selected brief kind, UUID or exact revision mismatch")
	}
	label, ok := strings.CutSuffix(s.ClaimKey, "--"+r.Stream+"--"+r.Number)
	if !ok || !labelPattern.MatchString(label) {
		return kit.Refused("selected physical claim key differs from logical brief identity")
	}
	return nil
}

// Typed reports a reference in the newer spelling, which only this package may resolve.
func Typed(ref string) bool {
	for _, mark := range []string{"@", ":b-", "/b-", ":m-", "/m-"} {
		if strings.Contains(ref, mark) {
			return true
		}
	}
	return false
}

// Peers are the readers known to take part. This build never knows them all, so CheckOperation refuses every operation.
func Peers() (peers []readercaps.Advertisement, complete bool) {
	return []readercaps.Advertisement{readercaps.ForTool("desktools")}, false
}

// CheckOperation asks whether every participating reader understands subjects bound to a brief revision.
func CheckOperation(operation string, peers []readercaps.Advertisement, complete bool) error {
	if !complete || len(peers) == 0 {
		return kit.Unverifiable("complete participating reader/writer observations unavailable", nil)
	}
	need := readercaps.Require(readercaps.Operation{Operation: operation, Schemas: []string{"brief-v4"}, Semantics: []string{"qualified-brief-subject-v1"}})
	for _, peer := range peers {
		switch r := readercaps.Assess(need, peer); r.State {
		case readercaps.Supported:
		case readercaps.Unsupported:
			return kit.Refused(r.Reason)
		default:
			return kit.Unverifiable(r.Reason, nil)
		}
	}
	return nil
}

type graphRepos struct {
	Schema string `yaml:"schema"`
	Cell   string `yaml:"cell"`
	Repos  map[string]struct {
		Cell string  `yaml:"cell"`
		Repo *string `yaml:"repo"`
	} `yaml:"repos"`
}

// Load reads the catalog of the checkout around dir. An empty repository stands for the checkout's origin.
func Load(dir, repository string) (none Catalog, err error) {
	unable := func(what string, err error) (Catalog, error) { return none, kit.Unverifiable("work source "+what, err) }
	top, err := kit.Toplevel(dir)
	if err != nil {
		return unable("repository unreadable", err)
	}
	repo, err := git.Open(top)
	if err != nil {
		return unable("repository unreadable", err)
	}
	head, err := repo.Resolve("HEAD")
	if err != nil {
		return unable("commit unavailable", errors.Unwrap(err))
	}
	names, err := repo.Files(head)
	if err != nil {
		return unable("tree unreadable", err)
	}
	if repository == "" {
		urls, err := repo.ScopedRemoteURLs("origin")
		if errors.Is(err, git.ErrScopeUnmerged) {
			return unable("origin could be changed by worktree-scope or include config", err)
		}
		if err != nil || len(urls) != 1 {
			return none, kit.Unverifiable("unambiguous work source origin unavailable", err)
		}
		if repository, err = forge.RemoteSlug(urls[0]); err != nil {
			return none, err
		}
	}
	raw, err := repo.FileAt(head, "docs/streams/graph-repos.yaml")
	if err != nil {
		return unable("graph registry unavailable", err)
	}
	var graph graphRepos
	if err := yaml.Unmarshal([]byte(raw), &graph); err != nil || graph.Schema != "graph-repos-v1" {
		return none, kit.Refused("invalid work source graph registry")
	}
	cat := Catalog{label: kit.RepoShortLabel(repository)}
	var roots []workref.Root
	for alias, entry := range graph.Repos {
		root := workref.Root{Cell: entry.Cell, Repo: alias}
		if root.Cell == "" {
			root.Cell = graph.Cell
		}
		roots = append(roots, root)
		if entry.Repo != nil && *entry.Repo == repository {
			if cat.declaring.Repo != "" {
				return none, kit.Refused("ambiguous source repository aliases")
			}
			cat.declaring = workref.Context{Cell: root.Cell, Repo: alias}
		}
	}
	if cat.declaring.Repo == "" {
		return none, kit.Unverifiable("source repository has no published owning root", nil)
	}
	var bindings []workref.Binding
	for _, name := range names {
		if !briefPath.MatchString(name) {
			continue
		}
		rec, err := cat.brief(repo, Subject{Repository: repository, Commit: head, Path: name})
		if err != nil {
			return none, kit.Unverifiable("incomplete work source observations", err)
		}
		if rec != nil {
			cat.records = append(cat.records, *rec)
			bindings = append(bindings, workref.Binding{Identity: rec.identity, Key: rec.subject.UUID})
		}
	}
	if cat.registry, err = workref.NewRegistry(roots, bindings); err != nil {
		return none, kit.Refused("work source registry: " + err.Error())
	}
	return cat, nil
}

var briefPath = regexp.MustCompile(`^docs/streams/[^/]*/brief-[^/]*\.md$`)

// brief reads one brief file; a brief that names no identity is no record.
func (c Catalog) brief(repo *git.Repo, s Subject) (*record, error) {
	raw, err := repo.FileAt(s.Commit, s.Path)
	if err != nil {
		return nil, err
	}
	block, _, err := briefdoc.Split(raw)
	if err != nil {
		return nil, err
	}
	fields, err := briefdoc.ParseFields(block)
	if err != nil {
		return nil, err
	}
	identity := fields.Values["brief"]
	if identity == "" {
		return nil, nil
	}
	id, err := workref.Parse(identity, workref.Brief)
	if err != nil || id.Cell == "" || id.Repo == "" || id.Revision != 0 {
		return nil, fmt.Errorf("invalid work definition in %s", s.Path)
	}
	if id.Cell != c.declaring.Cell || id.Repo != c.declaring.Repo {
		return nil, fmt.Errorf("foreign work definition in %s", s.Path)
	}
	if !strings.HasPrefix(s.Path, "docs/streams/"+id.Stream+"/brief-"+id.Number+"-") {
		return nil, fmt.Errorf("work definition path mismatch in %s", s.Path)
	}
	if s.Version, err = strconv.ParseUint(fields.Values["version"], 10, 64); err != nil {
		return nil, fmt.Errorf("invalid work version in %s", s.Path)
	}
	s.UUID = fields.Values["id"]
	return &record{id.Identity, s}, s.Validate()
}

// CheckTrailer resolves the briefs a trailer names. No reader of this release supports such a trailer, so one that
// resolves is refused all the same.
func CheckTrailer(t workref.Trailer, root string) error {
	c, err := Load(root, "")
	if err != nil {
		return err
	}
	values := []string{t.Value}
	if t.Kind == workref.TrailerAuthors {
		values = strings.FieldsFunc(t.Value, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
	}
	seen := map[string]bool{}
	for _, v := range values {
		sel, err := c.Select(v)
		if err != nil {
			return err
		}
		r := sel.Reference
		if local := r.Cell == c.declaring.Cell && r.Repo == c.declaring.Repo; local == (t.Kind == workref.TrailerCrossRepoBrief) {
			return kit.Refused("brief trailer owning root disagrees with link kind")
		}
		if seen[r.LogicalKey] {
			return kit.Refused("duplicate logical brief trailer")
		}
		seen[r.LogicalKey] = true
	}
	peers, _ := Peers()
	return CheckOperation("trailer", peers, true)
}

const subjectToken = "subject-v1="

// claimPrefix are the five fields every claim message starts with.
func claimPrefix(fields []string) bool {
	if len(fields) < 5 || fields[0] != "dispatch-claim" {
		return false
	}
	for i, key := range []string{"owner=", "state=", "branch="} {
		if !strings.HasPrefix(fields[i+2], key) || len(fields[i+2]) == len(key) {
			return false
		}
	}
	return fields[3] == "state=claimed" || fields[3] == "state=dispatched"
}

func subjectField(field string) bool {
	return strings.HasPrefix(field, "subject") && strings.Contains(field, "=") || strings.Contains(field, "subject-v")
}

// EncodeSubject writes the subject into a claim message, right after its prefix.
func EncodeSubject(message string, s Subject) (string, error) {
	if err := s.Validate(); err != nil {
		return "", err
	}
	fields := strings.Fields(message)
	if !claimPrefix(fields) {
		return "", kit.Refused("invalid claim payload prefix")
	}
	for _, f := range fields[5:] {
		if subjectField(f) {
			return "", kit.Refused("duplicate or note-injected claim subject token")
		}
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	out := append(fields[:5:5], subjectToken+base64.RawURLEncoding.EncodeToString(raw))
	return strings.Join(append(out, fields[5:]...), " "), nil
}

// DecodeSubject reads the subject of a claim message. Anything that looks like one but is not exactly what
// EncodeSubject writes is refused.
func DecodeSubject(message string) (s Subject, present bool, err error) {
	refuse := func(why string) (Subject, bool, error) { return Subject{}, false, kit.Refused(why) }
	fields := strings.Fields(message)
	prefix := claimPrefix(fields)
	token := ""
	for i, f := range fields {
		if i < 5 && prefix || !subjectField(f) {
			continue
		}
		value, ok := strings.CutPrefix(f, subjectToken)
		if i != 5 || !ok {
			return refuse("duplicate or note-injected claim subject token")
		}
		if token = value; token == "" {
			return refuse("empty claim subject token")
		}
	}
	if token == "" {
		return s, false, nil
	}
	if !prefix {
		return refuse("invalid claim payload prefix")
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) > 2048 {
		return refuse("malformed claim subject token")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&s) != nil {
		return refuse("malformed claim subject")
	}
	if canonical, err := json.Marshal(s); err != nil || !bytes.Equal(raw, canonical) {
		return refuse("noncanonical or duplicate claim subject fields")
	}
	if err := s.Validate(); err != nil {
		return s, false, err
	}
	return s, true, nil
}
