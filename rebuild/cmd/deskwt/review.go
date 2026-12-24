package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/dispatch"
	"github.com/medici-finance/assay/rebuild/internal/gitkeep"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/preflight"
	"github.com/medici-finance/assay/rebuild/internal/reviewhome"
)

const reviewRetired = "review checkout retired"

// hasReceipt is true for a receipt that cannot be read, too.
func hasReceipt(admin string) bool {
	if admin == "" {
		return false
	}
	_, err := os.Lstat(filepath.Join(admin, reviewhome.ReceiptFile))
	return !errors.Is(err, fs.ErrNotExist)
}

func (a *act) reviewExited() error {
	home, attempt := a.args[0], a.args[1]
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	r, err := openRepo(dir)
	if err != nil {
		return err
	}
	rt, err := r.check(home)
	if err != nil {
		return err
	}
	if here := resolved(dir); here == rt || inside(here, rt) {
		return kit.Refused("the parent must acknowledge review exit from outside the review checkout")
	}
	if _, err := os.Lstat(rt); os.IsNotExist(err) {
		set, err := r.registered()
		if err != nil {
			return err
		}
		if key, _, _ := strings.Cut(attempt, "@"); !set[rt] && dispatch.ValidRef(key, attempt) {
			a.noop("review checkout already absent")
			fmt.Println(a.row.Detail)
			return nil
		}
	}
	admin, err := r.ownAdmin(rt)
	if err != nil {
		return err
	}
	receipt, err := reviewhome.Read(admin)
	if err != nil {
		return kit.Unverifiable("cannot read confirmed review", err)
	}
	if receipt.Home != rt || receipt.Attempt != attempt {
		return kit.Refused("review exit does not match the confirmed checkout attempt")
	}
	if bound, _, err := receipt.Identity(); err != nil || bound != admin {
		return kit.Unverifiable("review checkout identity changed", err)
	}
	if err := receipt.Acknowledge(admin); err != nil {
		return kit.Unverifiable("cannot record reviewer exit", err)
	}
	a.row.Repo, a.row.Detail = receipt.Repo, reviewRetired
	if why := r.history().retire(rt, admin, attempt, minIdle, false); why != "" {
		a.row.Detail = "reviewer exit recorded; queued for prune: " + why
	}
	fmt.Println(a.row.Detail)
	return nil
}

// retire removes the checkout of a confirmed review that has ended, or says why it stays. attempt may be "".
func (h *history) retire(rt, admin, attempt string, idle time.Duration, dryRun bool) string {
	if !dryRun {
		f, err := gitkeep.OpenLock(filepath.Join(h.common, "assay-review-retirement.lock"))
		if err != nil {
			return err.Error()
		}
		defer f.Close()
		if err := kit.TryLockExclusive(f); err != nil {
			return "retirement lock: " + err.Error()
		}
		defer func() { _ = kit.UnlockFile(f) }()
	}
	r, err := reviewhome.Read(admin)
	if err != nil {
		return err.Error()
	}
	if r.Home != rt || attempt != "" && attempt != r.Attempt {
		return "confirmed checkout path changed"
	}
	exited, err := os.ReadFile(filepath.Join(admin, reviewhome.ExitFile))
	if err != nil || string(exited) != r.Attempt {
		return "awaiting reviewer exit and evidence handoff"
	}
	if why := h.reviewHold(r, admin, idle); why != "" {
		return why
	}
	c := h.claimFor(rt)
	if !c.released() || c.key != r.Key {
		return "cannot prove release of this claim: " + c.why
	}
	if why := h.publishedHead(c.remote, r); why != "" || dryRun {
		return why
	}
	if _, err := kit.RunHook(kit.HookBeforeRemove, kit.HookEnv{RunKey: r.Key, Worktree: rt, Repo: r.Repo}); err != nil {
		return "before_remove: " + err.Error()
	}
	if why := h.retaken(c); why != "" {
		return why
	}
	admitted, err := h.admissions()
	if err != nil {
		return err.Error()
	}
	if why := admissionHold(admitted, rt); why != "" {
		return why
	}
	if why := h.reviewHold(r, admin, idle); why != "" {
		return why
	}
	restore, why := h.setConfigAside(rt, admin)
	if why != "" {
		return why
	}
	if _, err := inventory(h.shared, "--git-dir="+h.common, "worktree", "remove", "--", rt); err != nil {
		restore()
		return err.Error()
	}
	return ""
}

// reviewHold says what in a review's checkout is not as the review left it, or is still in use.
func (h *history) reviewHold(r reviewhome.Receipt, admin string, idle time.Duration) string {
	if now, head, err := r.Identity(); err != nil || now != admin || head != r.CheckoutHead {
		return "checkout registration, dispatch or detached HEAD changed"
	}
	present := func(name string) bool {
		_, err := os.Lstat(filepath.Join(admin, name))
		return !errors.Is(err, fs.ErrNotExist)
	}
	if present("locked") {
		return "checkout is locked or lock is unreadable"
	}
	if why := idleHold(admin, r.Home, idle); why != "" {
		return why
	}
	for _, op := range []string{"index.lock", "HEAD.lock", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_START", "rebase-apply",
		"rebase-merge", "sequencer"} {
		if present(op) {
			return "Git operation in progress or unreadable: " + op
		}
	}
	if why := h.configHold(r.Home, filepath.Join(admin, "config.worktree")); why != "" {
		return why
	}
	here := []string{"--git-dir=" + admin, "--work-tree=" + r.Home}
	status, err := inventory(r.Home, append(here, "--no-optional-locks", "-c", "core.untrackedCache=false", "status", "--porcelain=v1", "-z",
		"--ignored=matching", "--untracked-files=all", "--ignore-submodules=none")...)
	if err != nil {
		return err.Error()
	}
	if status != "" {
		return "tracked, untracked or ignored files require handoff"
	}
	files, err := inventory(r.Home, append(here, "ls-files", "-v", "--stage", "-z")...)
	if err != nil {
		return err.Error()
	}
	for entry := range strings.SplitSeq(files, "\x00") {
		if strings.HasPrefix(entry, "H 160000 ") {
			return "review submodules require separate preservation"
		}
		if entry != "" && entry[0] != 'H' {
			return "index contains hidden or nonstandard entries"
		}
	}
	return ""
}

// publishedHead says why the commit that was reviewed may be nowhere but here, or "".
func (h *history) publishedHead(remote string, r reviewhome.Receipt) string {
	refs, err := h.onRemote(r.CheckoutHead)
	switch {
	case err != nil:
		return err.Error()
	case len(refs) > 0:
		return ""
	case r.CheckoutHead != r.Head:
		return "checkout commit is not reachable from a remote-tracking ref"
	case remote == "" || strings.HasPrefix(remote, "-"):
		return "cannot name the repository that publishes the review head"
	}
	number := strconv.Itoa(r.PR)
	names := []string{"refs/pull/" + number + "/head", "refs/merge-requests/" + number + "/head"}
	ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
	defer cancel()
	run := remoteCall(ctx, h.dir, "git", append([]string{"ls-remote", "--refs", remote}, names...)...)
	if run.Failed() {
		return "cannot read the published review head"
	}
	for line := range strings.SplitSeq(run.Stdout, "\n") {
		if id, ref, ok := strings.Cut(line, "\t"); ok && id == r.CheckoutHead && slices.Contains(names, ref) {
			return ""
		}
	}
	return r.Repo + " no longer advertises the confirmed review commit"
}

// setConfigAside takes a checkout's own configuration out of git's sight, so that what was judged is what git then runs with.
// restore puts it back. If that fails the checkout stays held, for want of its stamp.
func (r *repo) setConfigAside(rt, admin string) (restore func(), why string) {
	path, aside := filepath.Join(admin, "config.worktree"), filepath.Join(admin, "assay-config.worktree.retiring")
	if err := os.Rename(path, aside); errors.Is(err, fs.ErrNotExist) {
		return func() {}, ""
	} else if err != nil {
		return nil, "cannot set aside per-worktree configuration before removal"
	}
	restore = func() { _ = os.Rename(aside, path) }
	if why = r.configHold(rt, aside); why != "" {
		restore()
	}
	return restore, why
}

// configHold names a setting in a worktree's own configuration that this tool did not write and that could make git run a program.
func (r *repo) configHold(rt, path string) string {
	const what, unreadable = "per-worktree configuration sets ", "per-worktree configuration is unreadable"
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return ""
	} else if err != nil {
		return unreadable
	}
	out, err := inventory(rt, "config", "--file", path, "--null", "--list")
	if err != nil {
		return unreadable + ": " + err.Error()
	}
	var order []string
	values, bare := map[string][]string{}, map[string]bool{}
	for record := range strings.SplitSeq(out, "\x00") {
		if record == "" {
			continue
		}
		name, value, set := strings.Cut(record, "\n")
		if values[name] == nil {
			order = append(order, name)
		}
		values[name] = append(values[name], value)
		bare[name] = bare[name] || !set
	}
	var want map[string][]string
	helper := ""
	for _, name := range order {
		if reviewhome.DataOnly(name) {
			continue
		}
		if want == nil {
			if want, helper, err = r.provisioned(); err != nil {
				return what + strconv.Quote(name) + " and the transport deskwt provisions from this checkout base cannot be derived: " + err.Error()
			}
		}
		got := values[name]
		exact, known := want[name]
		if !bare[name] && (known && slices.Equal(got, exact) || helper != "" && name == helper && len(got) == 1 && ownHelper(got[0])) {
			continue
		}
		return what + strconv.Quote(name) + " other than as deskwt provisioned it, and Git may use it to run a program; remove it to allow retirement"
	}
	return ""
}

// provisioned is what wire writes for this repository, and the key that it writes the credential helper under.
func (r *repo) provisioned() (exact map[string][]string, helper string, err error) {
	fetch, err := originURLs(r.dir, false)
	if err != nil {
		return nil, "", err
	}
	if len(fetch) == 0 {
		return nil, "", errors.New("origin has no URL")
	}
	host, err := hostOf(fetch[0])
	if err != nil {
		return nil, "", err
	}
	exact = map[string][]string{"credential.helper": {""}}
	if host == "" {
		return exact, "", nil
	}
	slug, err := slugOf(r.dir)
	for _, key := range urlKeys {
		exact[key] = []string{"", httpsURL(host, slug)}
	}
	return exact, helperKey(host), err
}

func ownHelper(v string) bool {
	user, path, ok := preflight.ParseTokenHelper(v)
	return ok && slices.Contains(helperUsers, user) && filepath.IsAbs(path) && v == preflight.TokenHelper(user, path)
}

// reviews counts the finished reviews' checkouts of one sweep, and what the ones still there take up.
type reviews struct {
	retired, pending, unknownSize, unknownAge int

	bytes  int64
	oldest time.Duration
	walked int
}

func (b reviews) summary(dryRun bool) string {
	retired := "review_retired"
	if dryRun {
		retired = "review_would_retire"
	}
	return fmt.Sprintf("%s=%d review_backlog=%d review_backlog_bytes=%d review_oldest=%s review_unknown_size=%d review_unknown_age=%d",
		retired, b.retired, b.pending, b.bytes, b.oldest.Truncate(time.Second), b.unknownSize, b.unknownAge)
}

// hold counts a checkout that stays. confirmed is its receipt.
func (b *reviews) hold(rt string, confirmed fs.FileInfo) {
	const mostWalked = 200000
	b.pending++
	age := time.Duration(-1)
	if confirmed != nil {
		age = time.Since(confirmed.ModTime())
	}
	if age < 0 {
		b.unknownAge++
	}
	b.oldest = max(b.oldest, age)
	var size int64
	if err := filepath.WalkDir(rt, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if b.walked >= mostWalked {
			return errors.New("review backlog size budget spent")
		}
		b.walked++
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err == nil {
			size += info.Size()
		}
		return err
	}); err != nil {
		b.unknownSize++
		return
	}
	b.bytes += size
}
