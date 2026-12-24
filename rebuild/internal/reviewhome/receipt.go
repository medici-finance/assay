// Package reviewhome keeps the two files that let a review's checkout be removed: a receipt that its review was confirmed on
// the forge, and the word of whoever started the reviewer that it has exited. Both live in git's own directory for the checkout.
package reviewhome

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/go-git/go-git/v5/plumbing/format/config"

	"github.com/medici-finance/assay/rebuild/internal/dispatch"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	ReceiptFile = "assay-review-finished.json"
	ExitFile    = "assay-review-exited"
)

// Stamp is what a dispatch wrote into the worktree's own configuration.
type Stamp struct{ Key, Repo, Store, Attempt, ReviewAttempt, HandoffSource string }

// ReadStamp reads a stamp from git's directory for a worktree. One that was never dispatched has none.
func ReadStamp(admin string) (Stamp, error) {
	data, err := os.ReadFile(filepath.Join(admin, "config.worktree"))
	if errors.Is(err, fs.ErrNotExist) {
		return Stamp{}, nil
	}
	if err != nil {
		return Stamp{}, err
	}
	cfg := config.New()
	if config.NewDecoder(bytes.NewReader(data)).Decode(cfg) != nil {
		return Stamp{}, errors.New("cannot parse worktree config")
	}
	get := func(key string) string { return strings.TrimSpace(cfg.Section("assay").Option(key)) }
	return Stamp{get("runKey"), get("claimRepo"), get("claimStore"), get("dispatchRef"), get("reviewAttempt"), get("handoffSourceRef")}, nil
}

// DataOnly says that git runs no program because of a configuration key.
func DataOnly(key string) bool {
	key = strings.ToLower(key)
	return key == "user.name" || key == "user.email" || strings.HasPrefix(key, "assay.") && key != "assay."
}

type Receipt struct {
	Home         string `json:"home"`
	Repo         string `json:"repo"`
	PR           int    `json:"pr"`
	Key          string `json:"claim"`
	Attempt      string `json:"dispatch_ref"`
	Head         string `json:"review_head"`
	CheckoutHead string `json:"checkout_head"`
	Review       string `json:"confirmed_review"`
}

// Identity finds git's directory and the commit of the checkout, if it is still the one of this review.
func (r Receipt) Identity() (admin, head string, err error) {
	if !filepath.IsAbs(r.Home) || r.PR <= 0 || !dispatch.ValidRef(r.Key, r.Attempt) || !r.keyFits() {
		return "", "", errors.New("invalid review home, claim or dispatch attempt")
	}
	if admin, err = git.Dir(r.Home); err != nil {
		return "", "", err
	}
	common, err := git.CommonDir(r.Home)
	if err != nil || filepath.Dir(admin) != filepath.Join(common, "worktrees") {
		return "", "", errors.New("expected a linked review checkout")
	}
	raw, err := os.ReadFile(filepath.Join(admin, "gitdir"))
	if err != nil {
		return "", "", err
	}
	back := strings.TrimSpace(string(raw))
	if !filepath.IsAbs(back) {
		back = filepath.Join(admin, back)
	}
	if back, err = filepath.EvalSymlinks(back); err != nil || back != filepath.Join(r.Home, ".git") {
		return "", "", errors.New("review checkout registration changed")
	}
	stamp, err := ReadStamp(admin)
	if err != nil {
		return "", "", err
	}
	if stamp.Key != r.Key || stamp.Attempt != r.Attempt || stamp.ReviewAttempt != r.Attempt || !strings.EqualFold(stamp.Repo, r.Repo) {
		return "", "", errors.New("review dispatch stamp changed")
	}
	if raw, err = os.ReadFile(filepath.Join(admin, "HEAD")); err != nil {
		return "", "", err
	}
	if head = strings.TrimSpace(string(raw)); !commitID(head) {
		return "", "", errors.New("review checkout is not detached")
	}
	return admin, head, nil
}

// keyFits says whether the claim is for a review of this change: <repository>--pr-<number>, with or without a --<lane>.
func (r Receipt) keyFits() bool {
	if _, err := forge.RefPath("dispatch/" + r.Key); err != nil || strings.Contains(r.Key, "/") || strings.TrimSpace(r.Repo) == "" {
		return false
	}
	labels := []string{kit.RepoShortLabel(r.Repo), r.Repo[strings.LastIndex(r.Repo, "/")+1:]}
	return slices.ContainsFunc(labels, func(label string) bool {
		label = strings.TrimSpace(label)
		lane, ok := strings.CutPrefix(r.Key, fmt.Sprintf("%s--pr-%d", label, r.PR))
		return ok && label != "" && (lane == "" || strings.HasPrefix(lane, "--") && lane != "--")
	})
}

func commitID(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}

// Confirm records that the review is on the forge.
func (r Receipt) Confirm() error {
	admin, head, err := r.Identity()
	if err != nil {
		return err
	}
	if r.CheckoutHead = head; !commitID(r.Head) || r.Review == "" {
		return errors.New("missing confirmed review")
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return writeOnce(admin, ReceiptFile, b)
}

func Read(admin string) (r Receipt, err error) {
	b, err := os.ReadFile(filepath.Join(admin, ReceiptFile))
	if err != nil {
		return r, err
	}
	err = json.Unmarshal(b, &r)
	if err == nil && (!commitID(r.Head) || !commitID(r.CheckoutHead) || r.Review == "") {
		err = errors.New("incomplete confirmed review")
	}
	return r, err
}

// Acknowledge records that the reviewer has exited.
func (r Receipt) Acknowledge(admin string) error {
	return writeOnce(admin, ExitFile, []byte(r.Attempt))
}

// writeOnce links a finished file into place, and refuses to replace one with other contents.
func writeOnce(admin, name string, b []byte) error {
	tmp, err := os.CreateTemp(admin, ".review-handoff-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	if err == nil {
		err = tmp.Sync()
	}
	if closed := tmp.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	path := filepath.Join(admin, name)
	if err = os.Link(tmp.Name(), path); !errors.Is(err, fs.ErrExist) {
		return err
	}
	old, err := os.ReadFile(path)
	if err == nil && !bytes.Equal(old, b) {
		return fmt.Errorf("different review already recorded in %s", name)
	}
	return err
}
