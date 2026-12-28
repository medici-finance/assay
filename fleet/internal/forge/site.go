package forge

import (
	"errors"
	"fmt"
	"regexp"
)

// The code hosts that the fleet can work on.
const (
	GitHub = "github"
	GitLab = "gitlab"
)

// Site is one repository on one code host.
type Site struct {
	Kind string // GitHub or GitLab
	API  string // GitHub: the REST root, https://api.github.com. GitLab: the server, https://gitlab.example.com, also with a path
	Git  string // what the repository's name is appended to for git, and for a person's browser
	Repo string // owner/name; on GitLab group/name, also with groups inside groups
	CA   string // file with the certificates to trust; "" for those of the system
}

var (
	ownerName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*/[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	groupName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*(/[A-Za-z0-9_][A-Za-z0-9_.-]*)+$`)
)

func (s Site) repos() *regexp.Regexp {
	if s.Kind == GitLab {
		return groupName
	}
	return ownerName
}

// CheckRepo says whether the repository has a name that this code host can have.
func (s Site) CheckRepo() error {
	if !s.repos().MatchString(s.Repo) {
		return fmt.Errorf("%q is not the name of a repository on %s, as in owner/name", s.Repo, s.Kind)
	}
	return nil
}

// Origin is the address for git.
func (s Site) Origin() string { return s.Git + "/" + s.Repo + ".git" }

// Page is the address of a pull or merge request for a browser, up to its number.
func (s Site) Page() string {
	if s.Kind == GitLab {
		return s.Git + "/" + s.Repo + "/-/merge_requests/"
	}
	return s.Git + "/" + s.Repo + "/pull/"
}

// New connects to the code host with the credential of one account.
func New(s Site, token TokenSource) (Forge, error) {
	if s.Kind == GitLab {
		return nil, errors.New("GitLab is not built yet")
	}
	return NewGitHub(s.API, s.Git, token), nil
}
