package repin

import (
	"errors"
	"fmt"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
)

// Branch is the one branch that a pin pull request comes from. It is made again for every
// release, so there is never a second open one.
const Branch = "release-train/pins"

const (
	refMain   = "refs/assay-repin/main"
	refHead   = "refs/assay-repin/head"
	refRecord = "refs/assay-repin/record"
)

// errMoved: the branch is not at the commit that was asked about.
var errMoved = fmt.Errorf("%w: its branch has moved", ErrDiffers)

// Site is one repository whose pins follow the releases.
type Site struct {
	Repo *gitcore.Repo // a clone of it with its history
	// Fetch fetches from the forge into Repo.
	Fetch func(refspecs ...string) error
	// Status returns the newest status of a commit of this repository under a context, and who
	// posted it.
	Status func(commit, context string) (state, by string, err error)
	Main   string // the name of the branch that pull requests go into
	// Get reads a public address. Root is what the release's signature is checked against.
	Get  deskkit.Fetcher
	Root releaseattest.Root
}

// Latest reads and checks the release that is the latest one now.
func Latest(get deskkit.Fetcher, root releaseattest.Root) (Release, error) {
	tag, ok, err := deskkit.CompositionSource{Fetch: get}.LatestReleaseTag()
	if err != nil {
		return Release{}, err
	}
	if !ok {
		return Release{}, errors.New("there is no latest release")
	}
	return LoadRelease(tag, func(asset string) ([]byte, error) {
		return get(fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", deskkit.DefaultReleaseHome, tag, asset))
	}, root)
}

func (s *Site) input(rel Release, base string) Input {
	return Input{Repo: s.Repo, Base: base, Release: rel, Record: s.record, Source: func(p string) ([]byte, error) {
		return s.Get(fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s", deskkit.DefaultReleaseHome, rel.Commit, p))
	}}
}

func (s *Site) fetch(from, to string) (string, error) {
	if err := s.Fetch("+" + from + ":" + to); err != nil {
		return "", unread(err)
	}
	id, err := s.Repo.Resolve(to)
	return id.String(), unread(err)
}

func (s *Site) record(r *RecordRules, branch string) (string, error) {
	at, err := s.fetch("refs/heads/"+branch, refRecord)
	if err != nil {
		if strings.Contains(err.Error(), "couldn't find remote ref") {
			return "", fmt.Errorf("%w: there is no branch %s", ErrNotYet, branch)
		}
		return "", err
	}
	state, by, err := s.Status(at, r.Status)
	if err != nil {
		return "", unread(err)
	}
	if state != "success" || by != r.By {
		return "", fmt.Errorf("%s on %s is %q from %q, not success from %q", r.Status, at, state, by, r.By)
	}
	return at, nil
}

// Make makes the change to rel on top of main. open is the head of the pull request that is
// open, or "". When that is still right, Make returns it unchanged, so that its checks and its
// approval stay. Only the answer that it isn't right any more leads to a new one: when something
// could not be read, or the branch has moved from open meanwhile, that is Make's error.
func (s *Site) Make(rel Release, open string) (Change, error) {
	main, err := s.fetch("refs/heads/"+s.Main, refMain)
	if err != nil {
		return Change{}, err
	}
	if open != "" {
		c, err := s.check(rel, open, "refs/heads/"+Branch, main)
		if errors.Is(err, errMoved) {
			return Change{}, unread(err)
		}
		if err == nil || errors.Is(err, ErrUnread) {
			return c, err
		}
	}
	return Build(s.input(rel, main))
}

// Check proves that head, the last commit of pull request number, is what the latest release
// gives. Any answer but nil means that it isn't, or that it could not be found out.
func (s *Site) Check(number int, head string) (Change, error) {
	rel, err := Latest(s.Get, s.Root)
	if err != nil {
		return Change{}, err
	}
	main, err := s.fetch("refs/heads/"+s.Main, refMain)
	if err != nil {
		return Change{}, err
	}
	return s.check(rel, head, fmt.Sprintf("refs/pull/%d/head", number), main)
}

func (s *Site) check(rel Release, head, from, main string) (Change, error) {
	got, err := s.fetch(from, refHead)
	if err != nil {
		return Change{}, err
	}
	if got != head {
		return Change{}, fmt.Errorf("%w: %s is at %s and not at %s", errMoved, from, got, head)
	}
	base, err := s.Repo.MergeBase(main, head)
	if err != nil {
		if strings.Contains(err.Error(), "no common ancestor") {
			return Change{}, fmt.Errorf("%w: %s does not grow from main", ErrDiffers, head)
		}
		return Change{}, unread(err)
	}
	return Check(s.input(rel, base), head, main)
}
