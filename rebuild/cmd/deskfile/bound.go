package main

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
	"github.com/medici-finance/assay/rebuild/internal/worksource"
)

const (
	noBrief = "none"
	streams = "docs/streams/"
	aliases = streams + "graph-repos.yaml"
)

var (
	changeRef  = regexp.MustCompile(`^([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)#([1-9][0-9]{0,9})$`)
	briefShown = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*(?:[:/][a-z0-9][a-z0-9._-]*)+$`)
	roleShown  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	briefLink  = regexp.MustCompile(`brief-[0-9]+-[A-Za-z0-9._-]+\.md`)
)

type pullRef struct {
	repo   string
	number int
}

func (p pullRef) String() string { return p.repo + "#" + strconv.Itoa(p.number) }

func parsePull(s string) (*pullRef, error) {
	m := changeRef.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil || !kit.ValidRepoSlug(m[1]) {
		return nil, kit.Refusedf("refused: --for-pr %q is not <owner>/<repo>#<N> (for example example-org/example-repo#12)", s)
	}
	n, err := strconv.Atoi(m[2])
	if err != nil {
		return nil, kit.Refusedf("refused: --for-pr %q has no positive change number", s)
	}
	return &pullRef{m[1], n}, nil
}

// bindFlags reads --for-pr and --brief, and the role the filing is counted by.
func (r *request) bindFlags() (err error) {
	if blank(r.forPR) {
		if !blank(r.brief) {
			return kit.Refused("refused: --brief names the brief of a --for-pr change request — pass --for-pr <owner>/<repo>#<N> with it")
		}
		return nil
	}
	if r.forceFile {
		return kit.Refused("refused: --force-file raises the per-session rate, which a --for-pr filing is not " +
			"counted by — drop --force-file (a bound filing has its own per-change count)")
	}
	if r.pr, err = parsePull(r.forPR); err != nil {
		return err
	}
	if !kit.IsAllowedRepo(r.pr.repo) {
		return kit.Refused("refused: --for-pr repository " + r.pr.repo + " is not in the desk-tools repo set")
	}
	if r.pr.repo != r.repo {
		return kit.Refusedf("refused: --for-pr %s is in %s, but -R is %s"+
			" — a bound filing is filed in the change request's own repository (-R %s)", r.pr, r.pr.repo, r.repo, r.pr.repo)
	}
	if r.role, _, err = cred.SessionRole("deskfile"); err != nil {
		return kit.Unverifiable("deskfile new --for-pr: the App role this session writes as cannot be resolved, so the bound "+
			"filing cannot be counted against it — holding before any create", err)
	}
	return nil
}

// binding is an open change and the brief it carries.
type binding struct {
	pr     pullRef
	brief  string
	limits string
}

// carrier is the change being bound to, as the forge shows it.
type carrier struct {
	at       target
	pr       pullRef
	head     string
	base     string
	trailers []workref.Trailer
	files    []forge.ChangedFile
}

// bind checks that the change is open and that the brief named is the one it carries.
func (a *act) bind(pr pullRef, brief string) (*binding, error) {
	at, err := a.open(pr.repo)
	if err != nil {
		return nil, err
	}
	got, err := at.forge.GetPullRequest(at.repo, pr.number)
	if err != nil {
		return nil, kit.Unverifiable("cannot read change request "+pr.String()+" — holding rather than bind to it", err)
	}
	if !strings.EqualFold(got.State, "open") {
		return nil, kit.Refusedf("refused: %s is %s, not open — a filing can be bound only to an open change request", pr, got.State)
	}
	c := carrier{at: at, pr: pr, head: got.HeadSHA, base: got.BaseRef}
	if c.trailers, err = workref.ParseTrailers(got.Body); err != nil {
		return nil, kit.Refused("refused: " + pr.String() + "'s link trailers cannot be read: " + err.Error())
	}
	if _, c.files, err = forge.CompleteFiles(at.forge, at.repo, pr.number); err != nil {
		return nil, kit.Unverifiable("cannot read the complete diff of "+pr.String(), err)
	}
	if blank(brief) {
		if c.carriesBrief() {
			return nil, kit.Refusedf("refused: %s carries a brief, so --for-pr needs --brief <id> naming it", pr)
		}
		return &binding{pr: pr, brief: noBrief}, nil
	}
	if worksource.Typed(brief) {
		if _, err := workref.Parse(brief, workref.Brief); err != nil {
			return nil, kit.Refused("refused: work reference: " + err.Error())
		}
		peers, complete := worksource.Peers()
		if err := worksource.CheckOperation("filing", peers, complete); err != nil {
			return nil, err
		}
		return nil, kit.Unverifiable("selected forge subject observation unavailable", nil)
	}
	id, err := c.verify(a, brief)
	if err != nil {
		return nil, err
	}
	return &binding{pr: pr, brief: id}, nil
}

func (c *carrier) carriesBrief() bool {
	return slices.ContainsFunc(c.trailers, func(t workref.Trailer) bool { return t.Kind != workref.TrailerIssue }) ||
		slices.ContainsFunc(c.files, func(f forge.ChangedFile) bool { return isBriefFile(f.Filename) || isBriefFile(f.PreviousFilename) })
}

func isBriefFile(p string) bool {
	dir, base := path.Split(p)
	return strings.HasPrefix(dir, streams) && strings.HasPrefix(base, "brief-") && strings.HasSuffix(base, ".md")
}

// verify returns the full id of the brief, which its file gives.
func (c *carrier) verify(a *act, arg string) (string, error) {
	stream, number, ok := workref.SplitBrief(arg)
	if !ok || strings.ContainsAny(arg, " \t\n") {
		return "", kit.Refusedf("refused: --brief %q is not a brief id (<stream>/<NN>, <stream>:<NN> or a qualified colon form)", arg)
	}
	id, tracker := strings.ToLower(stream+"/"+number), c.pr.repo
	named := false // a trailer of the change names this brief
	for _, t := range c.trailers {
		switch t.Kind {
		case workref.TrailerBrief:
			named = named || workref.CanonicalBriefID(t.Value) == id
		case workref.TrailerCrossRepoBrief:
			alias, s, n, ok := workref.SplitCrossRepoBrief(t.Value)
			if !ok {
				return "", kit.Refusedf("refused: %s's Cross-repo-brief trailer is malformed", c.pr)
			}
			repo, err := c.resolveAlias(alias)
			if err != nil {
				return "", err
			}
			tracker, named = repo, named || strings.ToLower(s+"/"+n) == id
		}
	}
	at, files := c.at, c.files
	if !strings.EqualFold(tracker, c.pr.repo) {
		if !kit.IsAllowedRepo(tracker) {
			return "", kit.Refused("refused: tracking repository " + tracker + " is not in the desk-tools repo set")
		}
		var err error
		if at, err = a.open(tracker); err != nil {
			return "", err
		}
		files = nil // the change's files are not the tracker's
	}
	file, declared, err := at.findBrief(stream, number, files, c.head)
	if err != nil {
		return "", err
	}
	full, err := qualify(arg, id, declared)
	if err != nil {
		return "", err
	}
	if !named && !slices.ContainsFunc(files, func(f forge.ChangedFile) bool { return f.Filename == file || f.PreviousFilename == file }) {
		return "", kit.Refusedf("refused: %s is not %s's brief — no Brief: or Cross-repo-brief: trailer names it and the diff does "+
			"not touch %s. Bind the filing to the change request that carries this brief.", id, c.pr, file)
	}
	return full, nil
}

// resolveAlias reads which repository the short name in a cross-repository trailer stands for.
func (c *carrier) resolveAlias(alias string) (string, error) {
	slug := c.at.repo.Slug()
	file, err := c.at.forge.ReadFile(c.at.repo, forge.ReadFileInput{File: aliases, Ref: c.base})
	if err != nil || !file.Exists {
		return "", kit.Unverifiable("cannot read "+aliases+" on "+slug+" to resolve alias "+alias, err)
	}
	var g struct {
		Repos map[string]struct {
			Repo *string `yaml:"repo"`
		} `yaml:"repos"`
	}
	if err := yaml.Unmarshal(file.Content, &g); err != nil {
		return "", kit.Unverifiable("cannot parse "+aliases+" on "+slug, err)
	}
	e, ok := g.Repos[alias]
	if !ok {
		return "", kit.Refused("refused: Cross-repo-brief alias " + alias + " is not registered in " + aliases)
	}
	if e.Repo == nil || !kit.ValidRepoSlug(strings.TrimSpace(*e.Repo)) {
		return "", kit.Unverifiable("alias "+alias+" has no published repository in "+aliases+" — the brief cannot be read from here", nil)
	}
	return strings.TrimSpace(*e.Repo), nil
}

// findBrief finds the brief's file among the files of a change, or else in its stream's README on the default branch.
func (at target) findBrief(stream, number string, files []forge.ChangedFile, head string) (file, declared string, err error) {
	read := func(file, ref string) (*forge.FileContent, error) {
		c, err := at.forge.ReadFile(at.repo, forge.ReadFileInput{File: file, Ref: ref})
		if err != nil {
			return nil, kit.Unverifiable("cannot read "+file+" on "+at.repo.Slug(), err)
		}
		return c, nil
	}
	dir, prefix := streams+stream+"/", "brief-"+number+"-"
	ours := func(p string) bool {
		d, base := path.Split(path.Clean(p))
		return strings.EqualFold(d, dir) && strings.HasPrefix(base, prefix) && strings.HasSuffix(base, ".md") && len(base) > len(prefix+".md")
	}
	first := func(paths []string, ref string) (bool, error) {
		for _, p := range paths {
			c, err := read(p, ref)
			if err != nil || c.Exists {
				if err == nil {
					file, declared = p, declaredBrief(c.Content)
				}
				return true, err
			}
		}
		return false, nil
	}
	var paths []string
	for _, f := range files {
		if f.Status != "removed" && ours(f.Filename) {
			paths = append(paths, f.Filename)
		}
	}
	if done, err := first(paths, head); done {
		return file, declared, err
	}
	branch, err := at.forge.RepoDefaultBranch(at.repo)
	if err != nil {
		return "", "", kit.Unverifiable("cannot read the default branch of "+at.repo.Slug(), err)
	}
	readme, err := read(dir+"README.md", branch)
	if err != nil {
		return "", "", err
	}
	paths = nil
	if readme.Exists {
		for _, name := range briefLink.FindAllString(string(readme.Content), -1) {
			if ours(dir+name) && !slices.Contains(paths, dir+name) {
				paths = append(paths, dir+name)
			}
		}
	}
	if done, err := first(paths, branch); done {
		return file, declared, err
	}
	return "", "", kit.Refusedf("refused: brief %s/%s does not resolve to a brief file in %s", stream, number, at.repo.Slug())
}

// declaredBrief is the `brief:` id in a brief file's front matter.
func declaredBrief(content []byte) string {
	lines := strings.Split(string(content), "\n")
	if strings.TrimSpace(lines[0]) != "---" {
		return ""
	}
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			break
		}
		if v, ok := strings.CutPrefix(line, "brief:"); ok {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

// qualify returns the id a brief declares, once what the caller gave agrees with it as far as it goes.
func qualify(arg, id, declared string) (string, error) {
	declared = strings.ToLower(strings.TrimSpace(declared))
	given := strings.Split(strings.ToLower(strings.TrimSpace(arg)), ":")
	qualified := len(given) > 2
	if declared == "" {
		if qualified {
			return "", kit.Refusedf("refused: --brief %q is qualified, but brief %s carries no "+
				"frontmatter brief: id to check the qualifier against — pass %s", arg, id, id)
		}
		return id, nil
	}
	if workref.CanonicalBriefID(declared) != id {
		return id, nil
	}
	if !briefShown.MatchString(declared) {
		return "", kit.Refusedf("refused: brief %s's frontmatter id %q is not a well-formed brief id "+
			"(lower-case segments joined by ':' or '/', no spaces or '|')", id, declared)
	}
	full := strings.Split(declared, ":")
	if !qualified {
		return declared, nil
	}
	if len(given) > len(full) {
		return "", kit.Refusedf("refused: --brief %q is qualified beyond the brief's own id %s", arg, declared)
	}
	if !slices.Equal(given, full[len(full)-len(given):]) {
		return "", kit.Refusedf("refused: --brief %q does not name the brief whose id is %s", arg, declared)
	}
	return declared, nil
}

// linkBack tells the change about the issue that was filed for it. It has its own line in the audit log.
func (b *binding) linkBack(filed *act, url string) (err error) {
	a := newAct(attachBound)
	a.session = filed.session
	a.row.Repo, a.row.PR = b.pr.repo, &b.pr.number
	a.notes[noteLimits] = b.limits
	defer func() { a.log(err) }()
	at, err := a.open(b.pr.repo)
	if err != nil {
		return err
	}
	body := []byte(fmt.Sprintf("Filed %s for this change request (brief %s).\n", url, b.brief))
	a.row.BodyDigest = kit.Sha256Hex(body)
	comment, err := a.comment(at, b.pr.number, forge.TargetChange, body)
	if err != nil {
		return err
	}
	a.row.Detail = "back-link " + url + " commented " + comment + " kind=" + string(forge.TargetChange)
	return nil
}
