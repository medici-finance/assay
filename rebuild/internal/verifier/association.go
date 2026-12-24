package verifier

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	gitrepo "github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

const registryPath = "docs/streams/graph-repos.yaml"

// registry is a repository's list of short names for the repositories its briefs deliver to.
type registry struct {
	Schema string `yaml:"schema"`
	Self   string `yaml:"self"`
	Repos  map[string]struct {
		Repo *string `yaml:"repo"`
	} `yaml:"repos"`
}

var alias = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

func parseRegistry(raw string) (g registry, err error) {
	if yaml.Unmarshal([]byte(raw), &g) != nil || g.Schema != "graph-repos-v1" {
		return g, kit.Refused("invalid verifier association registry")
	}
	for name, e := range g.Repos {
		if !alias.MatchString(name) || e.Repo != nil && !kit.ValidRepoSlug(strings.TrimSpace(*e.Repo)) {
			return g, kit.Refused("invalid verifier association registry entry")
		}
	}
	if _, ok := g.Repos[g.Self]; g.Self != "" && !ok {
		return g, kit.Refused("invalid verifier association registry self")
	}
	return g, nil
}

func (g registry) repo(name string) (string, error) {
	if e, ok := g.Repos[name]; ok && e.Repo != nil && kit.ValidRepoSlug(strings.TrimSpace(*e.Repo)) {
		return strings.TrimSpace(*e.Repo), nil
	}
	return "", kit.Unverifiable("verifier deliverable alias is unavailable in its immutable registry", nil)
}

// deliverables lists the repositories a brief says it delivers to; none means its own.
func deliverables(brief string, read func() (registry, error)) (repos []string, err error) {
	var fm struct {
		Deliverable string `yaml:"deliverable_repo"`
		Homed       string `yaml:"homed-in"`
	}
	fence := func(l string) bool { return strings.TrimSpace(l) == "---" }
	if lines := strings.Split(brief, "\n"); fence(lines[0]) {
		end := slices.IndexFunc(lines[1:], fence)
		if end < 0 {
			return nil, kit.Refused("unclosed verifier brief frontmatter")
		}
		if yaml.Unmarshal([]byte(strings.Join(lines[1:end+1], "\n")), &fm) != nil {
			return nil, kit.Refused("invalid verifier brief frontmatter")
		}
	}
	tags := briefdoc.BriefFilesTags(brief)
	if fm.Deliverable == "" && fm.Homed == "" && len(tags) == 0 {
		return nil, nil
	}
	g, err := read()
	if err != nil {
		return nil, err
	}
	if fm.Deliverable != "" {
		repo, err := g.repo(fm.Deliverable)
		if err != nil {
			return nil, err
		}
		if fm.Homed != "" && !strings.EqualFold(fm.Homed, repo) {
			return nil, kit.Refused("conflicting verifier deliverable declarations")
		}
		return []string{repo}, nil
	}
	if fm.Homed != "" {
		for _, name := range kit.SortedKeys(g.Repos) {
			if repo, err := g.repo(name); err == nil && strings.EqualFold(repo, fm.Homed) {
				return []string{repo}, nil
			}
		}
		return nil, kit.Refused("verifier homed-in repository is not registered")
	}
	for _, tag := range tags {
		repo, err := g.repo(tag)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(repos, func(r string) bool { return strings.EqualFold(r, repo) }) {
			repos = append(repos, repo)
		}
	}
	return repos, nil
}

// Deliverables reads them at a commit, with git.
func Deliverables(root, commit, brief string) ([]string, error) {
	raw, err := gitBytes(root, "cat-file", "blob", commit+":"+filepath.ToSlash(brief))
	if err != nil {
		return nil, kit.Unverifiable("cannot read verifier association brief", err)
	}
	return deliverables(string(raw), func() (registry, error) {
		raw, err := gitBytes(root, "cat-file", "blob", commit+":"+registryPath)
		if err != nil {
			return registry{}, kit.Unverifiable("missing immutable verifier association registry", err)
		}
		return parseRegistry(string(raw))
	})
}

// origin names the repository of a checkout by its configured origin.
func origin(root string) (string, error) {
	raw, err := git(root, "config", "--get", "remote.origin.url")
	if err != nil {
		return "", err
	}
	return forge.RemoteSlug(raw)
}

func allowedOrigin(root string) (string, error) {
	repo, err := origin(root)
	if err == nil && !kit.IsAllowedRepo(repo) {
		err = kit.Refused("verifier source outside configured repositories")
	}
	return repo, err
}

const notMain = "verifier queue source is not fetched origin/main"

// Snapshot names a checkout's repository and commit, and refuses one that is not at the fetched main.
func Snapshot(root string) (repo, commit string, err error) {
	if repo, err = allowedOrigin(root); err != nil {
		return repo, "", err
	}
	if commit, err = git(root, "rev-parse", "HEAD"); err != nil {
		return repo, commit, err
	}
	main, err := git(root, "rev-parse", "refs/remotes/origin/main")
	if err == nil && main != commit {
		err = kit.Refused(notMain)
	}
	return repo, commit, err
}

// Pass answers the same questions for a whole plan, and reads each thing once.
type Pass struct {
	Session *perfrec.Session
	roots   map[string]*passRoot
}

type passRoot struct {
	git        *gitrepo.Repo
	openErr    error
	head, main func() (string, error)
	repo       string
	registries map[string]func() (registry, error)
	briefs     map[string]func() ([]string, error)
}

func (p *Pass) root(root string) *passRoot {
	key, err := filepath.Abs(root)
	if err != nil {
		return &passRoot{openErr: err}
	}
	if r, ok := p.roots[key]; ok {
		return r
	}
	defer p.Session.Phase("association-root")()
	r := &passRoot{registries: map[string]func() (registry, error){}, briefs: map[string]func() ([]string, error){}}
	r.git, r.openErr = gitrepo.Open(key)
	r.head = once(func() (head string, err error) {
		if r.repo, err = allowedOrigin(root); err != nil {
			return "", err
		}
		if head, err = r.git.Resolve("HEAD"); err != nil {
			return "", kit.Unverifiable("cannot establish verifier source HEAD", err)
		}
		return head, nil
	})
	r.main = once(func() (string, error) {
		main, err := r.git.Resolve("refs/remotes/origin/main")
		if err != nil {
			return "", kit.Unverifiable("cannot establish verifier source fetched main", err)
		}
		if head, _ := r.head(); main != head {
			return "", kit.Refused(notMain)
		}
		return main, nil
	})
	if p.roots == nil {
		p.roots = map[string]*passRoot{}
	}
	p.roots[key] = r
	return r
}

func once[T any](read func() (T, error)) func() (T, error) {
	var v T
	var err error
	done := false
	return func() (T, error) {
		if !done {
			done = true
			v, err = read()
		}
		return v, err
	}
}

// Head names the repository and the commit of a checkout.
func (p *Pass) Head(root string) (repo, commit string, err error) {
	r := p.root(root)
	if r.openErr != nil {
		return "", "", kit.Unverifiable("cannot open verifier source", r.openErr)
	}
	commit, err = r.head()
	return r.repo, commit, err
}

// Snapshot is Head, and refuses a checkout that is not at the fetched main.
func (p *Pass) Snapshot(root string) (repo, commit string, err error) {
	if repo, commit, err = p.Head(root); err == nil {
		_, err = p.root(root).main()
	}
	return repo, commit, err
}

func (p *Pass) Deliverables(root, commit, brief string) ([]string, error) {
	defer p.Session.Phase("association")()
	const unread = "cannot read verifier association brief"
	r, brief := p.root(root), filepath.ToSlash(brief)
	if r.openErr != nil {
		return nil, kit.Unverifiable(unread, r.openErr)
	}
	if !commit40.MatchString(commit) {
		return nil, kit.Refused("verifier association requires an exact revision")
	}
	key := commit + ":" + brief
	if r.registries[commit] == nil {
		r.registries[commit] = once(func() (registry, error) {
			defer p.Session.Phase("association-registry")()
			raw, err := r.git.FileAt(commit, registryPath)
			if err != nil {
				return registry{}, kit.Unverifiable("missing immutable verifier association registry", err)
			}
			return parseRegistry(raw)
		})
	}
	if r.briefs[key] == nil {
		r.briefs[key] = once(func() ([]string, error) {
			raw, err := r.git.FileAt(commit, brief)
			if err != nil {
				return nil, kit.Unverifiable(unread, err)
			}
			return deliverables(raw, r.registries[commit])
		})
	}
	return r.briefs[key]()
}
