package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
)

// admission is the one run that the dispatcher let a verifier in for. The zero value binds nothing.
type admission struct {
	root, brief, commit string // the checkout of the brief, its path there, the commit to run at
	repo, home, work    string // the work in another repository, its checkout and its commit
}

// admitted asks deskdispatch which run a verifier was let in for, before anything of it is read or
// run. Only a verify loop and a home that deskdispatch made for a verifier have to ask.
func (c *Call) admitted(root, ref string) (admission, error) {
	if !strings.Contains(strings.ToLower(c.env("DESK_LOOP")), "verify") {
		file, err := c.git(root, "rev-parse", "--path-format=absolute", "--git-path", "assay-verifier-attestation.json")
		file = strings.TrimRight(file, "\r\n")
		if err == nil && (!filepath.IsAbs(file) || strings.ContainsAny(file, "\r\n")) { // an old git repeats an option that it doesn't know
			err = errors.New("git did not answer with one absolute path")
		}
		if err == nil {
			if _, err = os.Stat(file); errors.Is(err, os.ErrNotExist) {
				return admission{}, nil
			}
		}
		if err != nil { // not known is not a no
			return admission{}, fmt.Errorf("could not see whether this home was made for a verifier, so no check ran: %w", err)
		}
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return admission{}, err
	}
	brief, err := briefIn(root, ref)
	if err != nil {
		return admission{}, err
	}
	out, err := c.output(root, "deskdispatch", "--check-verifier", func(ctx context.Context) *exec.Cmd {
		return exec.CommandContext(ctx, "deskdispatch", "--check-verifier", "--root", root, "--brief", brief)
	})
	if err != nil {
		return admission{}, fmt.Errorf("this verifier is not admitted, so no check ran: %w", err)
	}
	return admissionOf([]byte(out), root)
}

// admissionOf reads the receipt. Work in another repository was admitted in its own checkout, and
// a run that starts anywhere else is refused.
func admissionOf(receipt []byte, root string) (admission, error) {
	var r struct {
		Issue                 int
		BriefRoot, SourceHome string
		Binding               struct {
			Version                                                           int
			Run, Repo, Source, SourceRepo, TrackingSource, Brief, Model, Tier string
		}
	}
	if err := json.Unmarshal(receipt, &r); err != nil {
		return admission{}, fmt.Errorf("the verifier's receipt does not read: %w", err)
	}
	b := r.Binding
	whole := r.Issue > 0 && b.Run != "" && b.Source != "" && b.Model != "" && b.Tier != "" && filepath.IsLocal(b.Brief) && path.Clean(b.Brief) == b.Brief
	switch b.Version {
	case 1:
		if whole {
			return admission{root: root, brief: b.Brief, commit: b.Source}, nil
		}
	case 2:
		if !whole || b.Repo == "" || b.SourceRepo == "" || b.TrackingSource == "" || !filepath.IsAbs(r.BriefRoot) || !filepath.IsAbs(r.SourceHome) {
			break
		}
		if !sameDir(root, r.SourceHome) {
			return admission{}, fmt.Errorf("refusing --root %s: the checks of this verifier run only from the admitted deliverable home %s; pass that one", root, r.SourceHome)
		}
		return admission{r.BriefRoot, b.Brief, b.TrackingSource, b.SourceRepo, r.SourceHome, b.Source}, nil
	default:
		return admission{}, fmt.Errorf("the verifier's receipt has the unknown version %d", b.Version)
	}
	return admission{}, errors.New("the verifier's receipt is not complete")
}

// binds holds the run to what was admitted: this brief, at this commit, with this work beside it.
func (a admission) binds(b *tree.Brief, req *runner.Request, near map[string]runner.Neighbour) error {
	if a.root == "" {
		return nil
	}
	if b.Path != a.brief {
		return fmt.Errorf("the verifier was admitted for %s, not for %s", a.brief, b.Path)
	}
	if req.Commit != a.commit {
		return fmt.Errorf("the verifier was admitted for commit %s, not for %s", a.commit, req.Commit)
	}
	if a.repo == "" {
		return nil
	}
	name := path.Base(a.repo)
	if at := req.At[name]; at != "" && at != a.work {
		return fmt.Errorf("the verifier was admitted for %s at %s, not at %s", a.repo, a.work, at)
	}
	if n := near[name]; !strings.EqualFold(n.Repo, a.repo) || !sameDir(n.Dir, a.home) {
		return fmt.Errorf("the checks would not read %s in the admitted deliverable home %s; start them with `deskdispatch --run-checks`", a.repo, a.home)
	}
	req.At[name] = a.work
	return nil
}

func sameDir(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil || !x.IsDir() {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

// briefIn is the path of a brief for deskdispatch, which knows no ids.
func briefIn(root, ref string) (string, error) {
	if filepath.Ext(ref) == ".md" {
		return ref, nil
	}
	id := fact.ID(ref)
	found, err := filepath.Glob(filepath.Join(root, "docs/streams", id.Stream(), "brief-"+id.Num()+"-*.md"))
	if err != nil || len(found) != 1 || id.Num() == "" {
		return "", fmt.Errorf("could not check whether this verifier is admitted: %q is not one brief under %s; give --brief the path that the assignment names", ref, root)
	}
	return found[0], nil
}
