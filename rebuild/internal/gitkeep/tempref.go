package gitkeep

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	tempRefLimit  = 256
	receiptLimit  = 4096
	receiptOwner  = "deskmerge"
	tempRefPrefix = "refs/deskmerge/tmp/"
	unpublished   = ".receipt-" // a receipt still being written; it allows nothing
)

// receipt is what a command writes down about a temporary reference, so that a later run can remove it safely.
type receipt struct {
	Version        int    `json:"version"`
	Owner          string `json:"owner"`
	Ref            string `json:"ref"`
	Hash           string `json:"hash,omitempty"`
	Complete       bool   `json:"complete"`
	CleanupPending bool   `json:"cleanup_pending,omitempty"`
}

// TempRef is one fetch target of deskmerge, alive from BeginTempRef until Complete.
type TempRef struct {
	Name    string
	root    string
	path    string
	receipt receipt
}

// TempRefResult is what became of one temporary reference.
type TempRefResult struct {
	Ref            string `json:"ref"`
	State          string `json:"state"`
	Reason         string `json:"reason"`
	CleanupPending bool   `json:"cleanup_pending,omitempty"`
}

func receiptDir(common string) string {
	return filepath.Join(common, "assay-maintenance", "temporary-refs")
}

// checkReceiptDir refuses a receipt directory that is a link; with create it first makes a missing one.
func checkReceiptDir(common string, create bool) error {
	for _, dir := range []string{filepath.Dir(receiptDir(common)), receiptDir(common)} {
		if create {
			if err := os.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
				return err
			}
		}
		st, err := os.Lstat(dir)
		if err != nil {
			return err
		}
		if !st.IsDir() {
			return errors.New("temporary receipt directory is not a real directory")
		}
	}
	return nil
}

func parseReceipt(name string, data []byte) (r receipt, ok bool) {
	key := strings.TrimSuffix(name, ".json")
	id, err := hex.DecodeString(key)
	ok = json.Unmarshal(data, &r) == nil && err == nil && len(id) == 16 && name == key+".json" && r.Version == 1 &&
		r.Owner == receiptOwner && r.Ref == tempRefPrefix+key && (r.Hash == "" || git.ValidID(r.Hash))
	return r, ok
}

func (r receipt) save(path string) error { return replaceJSON(path, unpublished, r) }

func drop(path string) error {
	if err := os.Remove(path); !os.IsNotExist(err) {
		return err
	}
	return nil
}

func BeginTempRef(root string) (*TempRef, error) {
	common, err := git.CommonDir(root)
	if err != nil {
		return nil, err
	}
	if err := checkReceiptDir(common, true); err != nil {
		return nil, err
	}
	var id [16]byte
	_, _ = rand.Read(id[:])
	key := hex.EncodeToString(id[:])
	t := &TempRef{Name: tempRefPrefix + key, root: root, path: filepath.Join(receiptDir(common), key+".json")}
	t.receipt = receipt{Version: 1, Owner: receiptOwner, Ref: t.Name}
	return t, createJSON(t.path, t.receipt)
}

// Observe records and returns what the fetch put in the reference.
func (t *TempRef) Observe() (string, error) {
	r, err := git.Open(t.root)
	if err != nil {
		return "", err
	}
	id, exists, err := readTempRef(t.root, r, t.Name)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", errors.New("temporary fetch reference is absent or invalid")
	}
	t.receipt.Hash = id
	return id, t.receipt.save(t.path)
}

// Complete declares that nothing writes the reference any more, and removes it.
func (t *TempRef) Complete() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, err := t.declareComplete()
	if err != nil {
		return err
	}
	_, err = consume(ctx, t.root, t.path, r, false)
	return err
}

func (t *TempRef) declareComplete() (receipt, error) {
	if err := kit.Guard(); err != nil {
		return receipt{}, err
	}
	common, err := commonDir(t.root)
	if err != nil {
		return receipt{}, err
	}
	if err := checkReceiptDir(common, false); err != nil {
		return receipt{}, err
	}
	data, err := readFile(t.path, receiptLimit)
	if os.IsNotExist(err) { // an earlier cleanup already took it
		done := t.receipt
		done.Complete = true
		return done, nil
	}
	if err != nil {
		return receipt{}, err
	}
	fresh, ok := parseReceipt(filepath.Base(t.path), data)
	if !ok || fresh.Ref != t.Name {
		return receipt{}, errors.New("temporary completion receipt changed or is invalid")
	}
	if fresh.Hash != t.receipt.Hash {
		return receipt{}, errors.New("temporary completion receipt observation changed")
	}
	if fresh.Complete || fresh.CleanupPending {
		return fresh, nil
	}
	fresh.Complete = true
	return fresh, fresh.save(t.path)
}

// cleanTempRefs looks at every receipt and, unless dry, removes the finished references. The caller holds the lock.
func cleanTempRefs(ctx context.Context, root string, dry bool) (results []TempRefResult, err error) {
	common, err := git.CommonDir(root)
	if err != nil {
		return nil, err
	}
	entries, err := receipts(ctx, common, "temporary receipt directory exceeds inventory budget 256")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		if strings.HasPrefix(e.Name(), unpublished) {
			continue
		}
		path := filepath.Join(receiptDir(common), e.Name())
		data, err := readFile(path, receiptLimit)
		r, ok := parseReceipt(e.Name(), data)
		if err != nil || !ok {
			results = append(results, TempRefResult{Ref: e.Name(), State: "held", Reason: "unreadable or unregistered completion receipt"})
			continue
		}
		var row TempRefResult
		if dry {
			row, err = settle(ctx, root, path, r, true)
		} else {
			row, err = consume(ctx, root, path, r, true)
		}
		results = append(results, row)
		if err != nil {
			return results, err
		}
	}
	return results, nil
}

// receipts lists the receipt directory; one that does not exist is empty.
func receipts(ctx context.Context, common, tooMany string) ([]os.DirEntry, error) {
	entries, err := list(ctx, receiptDir(common), tempRefLimit, tooMany)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if linked := checkReceiptDir(common, false); err == nil && linked != nil {
		return nil, linked
	}
	return entries, err
}

// consume removes one finished reference with its receipt, under the lock that every such cleanup takes.
func consume(ctx context.Context, root, path string, r receipt, locked bool) (TempRefResult, error) {
	row := TempRefResult{Ref: r.Ref, State: "held", CleanupPending: r.CleanupPending}
	if err := errors.Join(ctx.Err(), kit.Guard()); err != nil {
		return row, err
	}
	common, err := commonDir(root)
	if err != nil {
		return row, err
	}
	if err := checkReceiptDir(common, false); err != nil {
		return row, err
	}
	if !locked {
		release, ok, err := tryLock(filepath.Join(common, TempRefLock))
		if err != nil {
			return row, err
		}
		if !ok {
			row.Reason = heldCleanup + "; completed receipt retained"
			return row, nil
		}
		defer release()
	}
	if err := ctx.Err(); err != nil {
		return row, err
	}
	data, err := readFile(path, receiptLimit)
	if os.IsNotExist(err) {
		row.State, row.Reason = "absent", "completion receipt already drained"
		return row, nil
	}
	if err != nil {
		return row, err
	}
	fresh, ok := parseReceipt(filepath.Base(path), data)
	if !ok || fresh.Ref != r.Ref {
		return row, errors.New("temporary completion receipt changed or is invalid")
	}
	return settle(ctx, root, path, fresh, false)
}

// settle says what may be done with a reference and, unless dry, does it.
func settle(ctx context.Context, root, path string, r receipt, dry bool) (TempRefResult, error) {
	row := TempRefResult{Ref: r.Ref, State: "held", CleanupPending: r.CleanupPending}
	end := func(state, reason string, err error) (TempRefResult, error) {
		row.State, row.Reason = state, reason
		return row, err
	}
	if r.CleanupPending {
		return end("held", "prior cleanup process custody unconfirmed; operator confirmation required", nil)
	}
	if !r.Complete {
		return end("held", "producer has not declared completion", nil)
	}
	repo, err := git.Open(root)
	if err != nil {
		return end("held", "could-not-check: repository unreadable", err)
	}
	id, exists, err := readTempRef(root, repo, r.Ref)
	if err != nil {
		const why = "could-not-check: reference is unreadable, malformed or symbolic"
		return end("held", why, kit.Unverifiable(why, err))
	}
	if !exists {
		if !dry {
			err = drop(path)
		}
		return end("absent", "completed operation has no remaining reference", err)
	}
	if r.Hash == "" || id != r.Hash {
		return end("held", "fetched hash absent or reference changed after observation", nil)
	}
	common, err := git.CommonDir(root)
	if err != nil {
		return end("held", "could-not-check: shared directory unreadable", err)
	}
	inUse, err := heldByWorktree(common, repo, r)
	if err != nil {
		return end("held", "could-not-check: worktree holders unreadable", err)
	}
	if inUse {
		return end("held", "reference or object is held by a worktree HEAD", nil)
	}
	if dry {
		return end("planned", "registered producer completed; exact hash; no worktree holder", nil)
	}
	if err := CheckHooks(ctx, root); err != nil {
		return end("held", "ref transaction hook policy refused cleanup", err)
	}
	if err := kit.Guard(); err != nil {
		return end("held", "runtime guard refused cleanup", err)
	}
	const planned = "registered producer completed; exact hash; no worktree holder"
	r.CleanupPending = true
	if err := r.save(path); err != nil {
		return end("planned", planned, err)
	}
	err = deleteTempRef(ctx, root, r)
	if err == nil {
		return end("deleted", planned, drop(path))
	}
	if errors.Is(err, errCleanupUnknown) {
		row.CleanupPending = true
		return end("held", "compare-and-delete process cleanup could not be confirmed", err)
	}
	r.CleanupPending = false
	if e := r.save(path); e != nil {
		return end("held", planned, errors.Join(err, e))
	}
	if errors.Is(err, errDiagnostic) {
		return end("held", "compare-and-delete emitted an uncertain diagnostic", err)
	}
	if repo, e := git.Open(root); e != nil {
		const why = "could-not-check: repository after compare-and-delete is unreadable"
		return end("held", why, kit.Unverifiable(why, errors.Join(err, e)))
	} else if _, exists, e := readTempRef(root, repo, r.Ref); e != nil {
		const why = "could-not-check: reference after compare-and-delete is unreadable, malformed or symbolic"
		return end("held", why, kit.Unverifiable(why, errors.Join(err, e)))
	} else if !exists {
		return end("absent", planned, drop(path))
	}
	return end("held", "compare-and-delete refused; reference may have moved", err)
}

var errDiagnostic = errors.New("local ref transaction emitted diagnostic uncertainty")

func deleteTempRef(ctx context.Context, dir string, r receipt) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := kit.Guard(); err != nil {
		return err
	}
	if err := CheckHooks(ctx, dir); err != nil {
		return err
	}
	if _, err := gitPath(); err != nil {
		return err
	}
	env := childEnv(userEnv, "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=")
	args := []string{"-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "protocol.allow=never", "update-ref", "--no-deref", "-d", r.Ref, r.Hash}
	_, stderr, _, err := child(ctx, dir, env, args...)
	if stderr != "" {
		err = errors.Join(err, errDiagnostic)
	}
	if err != nil {
		return fmt.Errorf("temporary ref compare-and-delete: %w (%s)", err, stderr)
	}
	return nil
}

func readTempRef(root string, r *git.Repo, name string) (id string, exists bool, err error) {
	id, exists, err = r.DirectRef(name)
	if err != nil {
		return "", exists, err
	}
	if exists {
		if !git.ValidID(id) {
			return "", true, errors.New("temporary reference has an invalid object id")
		}
		return id, true, nil
	}
	common, err := git.CommonDir(root)
	if err != nil {
		return "", false, err
	}
	return "", false, refFileAbsent(name, common)
}

func refFileAbsent(name string, dirs ...string) error {
	for _, dir := range dirs {
		_, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(name)))
		if err == nil {
			return fmt.Errorf("reference %s exists but is unreadable", name)
		}
		if !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// heldByWorktree reports a reference that some worktree has checked out, by name or by commit.
func heldByWorktree(common string, repo *git.Repo, r receipt) (bool, error) {
	dirs := []string{common}
	entries, err := worktrees(common)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			return false, errors.New("unreadable worktree registration")
		}
		dirs = append(dirs, filepath.Join(common, "worktrees", e.Name()))
	}
	for _, dir := range dirs {
		data, err := readFile(filepath.Join(dir, "HEAD"), 1<<20)
		if err != nil {
			return false, err
		}
		head := strings.TrimSpace(string(data))
		if name, ok := strings.CutPrefix(head, "ref: "); ok {
			if err := git.ValidRefName(name); err != nil {
				return false, fmt.Errorf("invalid worktree HEAD reference: %w", err)
			}
			if name == r.Ref {
				return true, nil
			}
			id, exists, err := repo.DirectRef(name)
			switch {
			case err == nil && !exists: // a branch without a commit yet
				if err := refFileAbsent(name, common, dir); err != nil {
					return false, err
				}
				continue
			case err != nil && exists: // a branch that names another one
				id, err = repo.Resolve(name)
			}
			if err != nil {
				return false, err
			}
			head = id
		}
		if !git.ValidID(head) {
			return false, errors.New("worktree HEAD is not a full object id")
		}
		if head == r.Hash {
			return true, nil
		}
	}
	return false, nil
}
