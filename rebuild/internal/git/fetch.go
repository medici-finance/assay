package git

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/go-git/go-billy/v5/osfs"
	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/client"
	"github.com/go-git/go-git/v5/plumbing/transport/file"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/plumbing/transport/server"
	"github.com/go-git/go-git/v5/storage"
	"github.com/go-git/go-git/v5/storage/filesystem/dotgit"
	"github.com/go-git/go-git/v5/storage/memory"
)

// Remote is a URL and the token to reach it with, if any.
type Remote struct {
	URL, User, Token string
}

func (r Remote) auth() transport.AuthMethod {
	if r.Token == "" {
		return nil
	}
	return &http.BasicAuth{Username: cmp.Or(r.User, "x-access-token"), Password: r.Token}
}

func (r Remote) in(s storage.Storer) *gogit.Remote {
	return gogit.NewRemote(s, &config.RemoteConfig{Name: "origin", URLs: []string{r.URL}})
}

// Refs lists what a remote advertises.
func (r Remote) Refs() ([]*plumbing.Reference, error) {
	refs, err := r.in(memory.NewStorage()).List(&gogit.ListOptions{Auth: r.auth()})
	if err != nil {
		return nil, fmt.Errorf("gitcore: list: %w", err)
	}
	return refs, nil
}

// Heads lists a remote's branches.
func (r Remote) Heads() ([]string, error) {
	refs, err := r.Refs()
	if err != nil {
		return nil, err
	}
	heads := []string{}
	for _, ref := range refs {
		if ref.Name().IsBranch() {
			heads = append(heads, ref.Name().String())
		}
	}
	slices.Sort(heads)
	return heads, nil
}

func (r Remote) fetch(s storage.Storer, specs []config.RefSpec) error {
	err := r.in(s).Fetch(&gogit.FetchOptions{RefSpecs: specs, Auth: r.auth(), Force: true, Tags: gogit.NoTags})
	if err == gogit.NoErrAlreadyUpToDate {
		return nil
	}
	return err
}

const stageNamespace = "refs/gitcore-fetch/"

// Fetch updates the refs the refspecs name, in one request. go-git would overwrite them unasked, so it fetches into a
// namespace of its own and each ref is then moved here, and only if it may be. prune drops refs the remote no longer has.
func (r *Repo) Fetch(from Remote, prune bool, refspecs ...string) (err error) {
	var nonce [8]byte
	_, _ = rand.Read(nonce[:])
	root := stageNamespace + hex.EncodeToString(nonce[:]) + "/"
	var staged []config.RefSpec
	for i, text := range refspecs {
		if err := config.RefSpec(text).Validate(); err != nil {
			return fmt.Errorf("gitcore: invalid refspec %q: %w", text, err)
		}
		src, dst, _ := strings.Cut(strings.TrimPrefix(text, "+"), ":")
		staged = append(staged, config.RefSpec(fmt.Sprintf("+%s:%s%d/%s", src, root, i, dst)))
	}
	defer func() {
		if e := r.dropStage(root); err == nil {
			err = e
		}
	}()
	if err := from.fetch(r.repo.Storer, staged); err != nil {
		return fmt.Errorf("gitcore: fetch: %w", err)
	}
	for i, text := range refspecs {
		if err := r.applyStage(fmt.Sprintf("%s%d/", root, i), config.RefSpec(text), prune); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repo) refs() (refs []*plumbing.Reference, err error) {
	iter, err := r.repo.Storer.IterReferences()
	if err != nil {
		return nil, err
	}
	defer iter.Close()
	err = iter.ForEach(func(ref *plumbing.Reference) error {
		refs = append(refs, ref)
		return nil
	})
	return refs, err
}

func (r *Repo) applyStage(stage string, spec config.RefSpec, prune bool) error {
	refs, err := r.refs()
	if err != nil {
		return fmt.Errorf("gitcore: fetch: list refs: %w", err)
	}
	fetched := map[plumbing.ReferenceName]plumbing.Hash{}
	names := map[string]bool{}
	for _, ref := range refs {
		names[ref.Name().String()] = true
		if dst, ok := strings.CutPrefix(ref.Name().String(), stage); ok {
			if ref.Type() != plumbing.HashReference {
				return fmt.Errorf("gitcore: fetch: staged ref %s is not a hash reference", ref.Name())
			}
			fetched[plumbing.ReferenceName(dst)] = ref.Hash()
		}
	}
	var refused []string
	if prune {
		for _, ref := range refs {
			name := ref.Name()
			_, kept := fetched[name]
			if kept || strings.HasPrefix(name.String(), stageNamespace) || ref.Type() != plumbing.HashReference || !spec.Reverse().Match(name) {
				continue
			}
			removed, err := r.removeRef(name)
			if removed {
				delete(names, name.String())
			}
			if err != nil {
				refused = append(refused, fmt.Sprintf("%s (could not be pruned: %v)", name, err))
			}
		}
	}
	for _, dst := range slices.Sorted(maps.Keys(fetched)) {
		if why := r.moveRef(dst, fetched[dst], spec.IsForceUpdate(), names); why != "" {
			refused = append(refused, dst.String()+" ("+why+")")
		} else {
			names[dst.String()] = true
		}
	}
	if len(refused) > 0 {
		return errors.New("gitcore: fetch: some refs were not updated: " + strings.Join(refused, ", "))
	}
	return nil
}

// moveRef points a ref at a commit, or says why it may not.
func (r *Repo) moveRef(name plumbing.ReferenceName, to plumbing.Hash, force bool, names map[string]bool) string {
	old, err := r.repo.Storer.Reference(name)
	switch {
	case errors.Is(err, plumbing.ErrReferenceNotFound):
		old = nil
		if other := nameConflict(name.String(), names); other != "" {
			return "cannot create it: " + other + " exists"
		}
		if common, err := r.commonDir(); err == nil {
			removeEmptyTree(looseRef(filepath.Join(common, "refs"), name.String()))
		}
	case err != nil:
		return "could not be read: " + err.Error()
	case old.Type() != plumbing.HashReference:
		return "a symbolic ref; not written through"
	case old.Hash() == to:
		return ""
	case force:
	case strings.HasPrefix(name.String(), "refs/tags/"):
		return "would clobber an existing tag"
	default:
		if why := r.notFastForward(old.Hash(), to); why != "" {
			return why
		}
	}
	if err := r.repo.Storer.CheckAndSetReference(plumbing.NewHashReference(name, to), old); err != nil {
		return "could not be written: " + err.Error()
	}
	return ""
}

// nameConflict finds a ref that is a directory of name, or below it.
func nameConflict(name string, names map[string]bool) string {
	for i, c := range name {
		if c == '/' && names[name[:i]] {
			return name[:i]
		}
	}
	for n := range names {
		if strings.HasPrefix(n, name+"/") {
			return name + "/…"
		}
	}
	return ""
}

func (r *Repo) notFastForward(from, to plumbing.Hash) string {
	a, err := r.repo.CommitObject(from)
	if err != nil {
		return "cannot read the local commit " + from.String() + ": " + err.Error()
	}
	b, err := r.repo.CommitObject(to)
	if err != nil {
		return "cannot read the fetched commit " + to.String() + ": " + err.Error()
	}
	ok, err := a.IsAncestor(b)
	if err != nil {
		return "cannot tell whether it fast-forwards: " + err.Error()
	}
	if !ok {
		return "non-fast-forward: the origin's commit " + to.String()[:12] + " does not descend from the local " + from.String()[:12]
	}
	return ""
}

func (r *Repo) commonDir() (string, error) {
	dir, err := gitDirOf(r.dir)
	if err != nil {
		return "", err
	}
	if common, err := commonDirOf(dir); err == nil && common != "" {
		dir = common
	}
	return dir, nil
}

func (r *Repo) dropStage(stage string) error {
	stage = strings.TrimSuffix(stage, "0/")
	if common, err := r.commonDir(); err == nil {
		_ = os.RemoveAll(filepath.Join(common, filepath.FromSlash(stage)))
	}
	refs, err := r.refs()
	if err != nil {
		return fmt.Errorf("gitcore: fetch: list refs to drop the staging namespace: %w", err)
	}
	for _, ref := range refs {
		if strings.HasPrefix(ref.Name().String(), stage) {
			if _, err := r.removeRef(ref.Name()); err != nil {
				return fmt.Errorf("gitcore: fetch: drop staged ref %s: %w", ref.Name(), err)
			}
		}
	}
	return nil
}

func (r *Repo) removeRef(name plumbing.ReferenceName) (removed bool, err error) {
	dir, err := r.commonDir()
	if err != nil {
		return false, fmt.Errorf("could not locate the common git directory: %w", err)
	}
	if err := dotgit.New(osfs.New(dir)).RemoveRef(name); err != nil {
		return false, err
	}
	if _, err := r.repo.Storer.Reference(name); err == nil {
		return false, errors.New("the reference still resolves after its removal")
	} else if !errors.Is(err, plumbing.ErrReferenceNotFound) {
		return false, fmt.Errorf("cannot confirm the removal: %w", err)
	}
	removeEmptyParents(filepath.Join(dir, "refs"), name.String())
	logs := filepath.Join(dir, "logs", "refs")
	if p := looseRef(logs, name.String()); p != "" {
		if fi, err := os.Lstat(p); err == nil && !fi.IsDir() {
			if err := os.Remove(p); err != nil {
				return true, fmt.Errorf("removed, but its reflog could not be: %w", err)
			}
		}
		removeEmptyParents(logs, name.String())
	}
	return true, nil
}

// looseRef is a ref's file below a refs directory, or "" for a name that is no clean path.
func looseRef(refsDir, name string) string {
	rel, ok := strings.CutPrefix(name, "refs/")
	if !ok || rel != filepath.Clean(rel) || !filepath.IsLocal(rel) {
		return ""
	}
	return filepath.Join(refsDir, filepath.FromSlash(rel))
}

// removeEmptyParents keeps the first two levels, such as refs/remotes/origin.
func removeEmptyParents(refsDir, name string) {
	path := looseRef(refsDir, name)
	if path == "" {
		return
	}
	for n := strings.Count(name, "/"); n > 2; n-- {
		if path = filepath.Dir(path); os.Remove(path) != nil {
			return
		}
	}
}

func removeEmptyTree(dir string) bool {
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil || slices.ContainsFunc(entries, func(e os.DirEntry) bool { return !removeEmptyTree(filepath.Join(dir, e.Name())) }) {
		return false
	}
	return os.Remove(dir) == nil
}

func init() { client.InstallProtocol("file", localTransport{file.DefaultClient}) }

// localTransport serves a repository on this disk without the git-upload-pack program.
type localTransport struct{ transport.Transport }

func (localTransport) NewUploadPackSession(ep *transport.Endpoint, auth transport.AuthMethod) (transport.UploadPackSession, error) {
	dir, err := localGitDir(ep.Path)
	if err != nil {
		return nil, err
	}
	st := storer(dir, NewObjects())
	s, err := server.NewClient(server.MapLoader{ep.String(): st}).NewUploadPackSession(ep, auth)
	return knownHaves{s, st}, err
}

func localGitDir(p string) (string, error) {
	for _, dir := range []string{p, p + ".git"} {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return gitDirOf(dir)
		}
		head, err := os.Stat(filepath.Join(dir, "HEAD"))
		if err != nil || head.IsDir() {
			continue
		}
		objects, err := os.Stat(filepath.Join(dir, "objects"))
		_, linked := os.Stat(filepath.Join(dir, "commondir"))
		if err == nil && objects.IsDir() || linked == nil {
			return dir, nil
		}
	}
	return "", transport.ErrRepositoryNotFound
}

// knownHaves drops the client's commits that the server lacks, which go-git's server fails on.
type knownHaves struct {
	transport.UploadPackSession
	objects storage.Storer
}

func (s knownHaves) UploadPack(ctx context.Context, req *packp.UploadPackRequest) (*packp.UploadPackResponse, error) {
	known := *req
	known.Haves = slices.DeleteFunc(slices.Clone(req.Haves), func(h plumbing.Hash) bool { return s.objects.HasEncodedObject(h) != nil })
	return s.UploadPackSession.UploadPack(ctx, &known)
}

// LocalBranches are the short names of the local branches, sorted.
func (r *Repo) LocalBranches() ([]string, error) {
	refs, err := r.refs()
	if err != nil {
		return nil, fmt.Errorf("gitcore: refs: %w", err)
	}
	var out []string
	for _, ref := range refs {
		if ref.Type() == plumbing.HashReference && ref.Name().IsBranch() {
			out = append(out, ref.Name().Short())
		}
	}
	slices.Sort(out)
	return out, nil
}

// BranchesInUse are the refs that any worktree has checked out, or is rebasing or bisecting.
func (r *Repo) BranchesInUse() (used map[string]bool, err error) {
	dir, err := gitDirOf(r.dir)
	if err != nil {
		return nil, fmt.Errorf("gitcore: checked-out branches %s: %w", r.dir, err)
	}
	common, err := commonDirOf(dir)
	if err != nil {
		return nil, fmt.Errorf("gitcore: read commondir of %s: %w", dir, err)
	}
	common = cmp.Or(common, dir)
	used = map[string]bool{}
	cfg, err := r.repo.Storer.Config()
	if err != nil {
		return nil, fmt.Errorf("gitcore: read %s: %w", filepath.Join(common, "config"), err)
	}
	if !strings.EqualFold(strings.TrimSpace(cfg.Raw.Section("core").Option("bare")), "true") {
		if err := worktreeBranches(common, used); err != nil {
			return nil, err
		}
	}
	trees, err := os.ReadDir(filepath.Join(common, "worktrees"))
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("gitcore: list worktrees of %s: %w", common, err)
	}
	for _, t := range trees {
		admin := filepath.Join(common, "worktrees", t.Name())
		if _, err := os.Stat(filepath.Join(admin, "HEAD")); !t.IsDir() || os.IsNotExist(err) {
			continue // git lists no branch for a half-removed worktree either
		}
		if err := worktreeBranches(admin, used); err != nil {
			return nil, err
		}
	}
	return used, nil
}

func worktreeBranches(admin string, used map[string]bool) (err error) {
	read := func(rel string) string {
		raw, e := os.ReadFile(filepath.Join(admin, rel))
		if e != nil && !os.IsNotExist(e) && err == nil {
			err = fmt.Errorf("gitcore: read %s: %w", filepath.Join(admin, rel), e)
		}
		return strings.TrimSpace(string(raw))
	}
	has := func(rel string, dir bool) bool {
		fi, err := os.Stat(filepath.Join(admin, rel))
		return err == nil && (!dir || fi.IsDir())
	}
	if target, ok := strings.CutPrefix(read("HEAD"), "ref:"); ok {
		used[strings.TrimSpace(target)] = true
	}
	rebasing := ""
	if has("rebase-apply", true) {
		if !has("rebase-apply/applying", false) {
			rebasing = read("rebase-apply/head-name")
		}
	} else if has("rebase-merge", true) {
		rebasing = read("rebase-merge/head-name")
	}
	if strings.HasPrefix(rebasing, "refs/heads/") {
		used[rebasing] = true
	}
	if has("BISECT_LOG", false) {
		from := read("BISECT_START")
		if _, e := hex.DecodeString(from); from != "" && !(e == nil && (len(from) == 40 || len(from) == 64)) {
			if !strings.HasPrefix(from, "refs/") {
				from = "refs/heads/" + from
			}
			used[from] = true
		}
	}
	for line := range strings.SplitSeq(read("rebase-merge/update-refs"), "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "refs/") {
			used[line] = true
		}
	}
	return err
}
