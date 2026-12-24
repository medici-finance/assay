// Package claim keeps the lock files under ~/.config/desk-tools/claims that stop two sessions doing the same work.
package claim

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// StaleAfter is the age at which a claim without live work may be taken over.
const StaleAfter = 120 * time.Minute

const lockWait = 60 * time.Second

var Kinds = []string{"dispatch", "route", "file", "close", "verify"}

type Claim struct {
	Kind   string `json:"kind"`
	Item   string `json:"item"`
	Owner  string `json:"owner"`
	Branch string `json:"branch,omitempty"`
	TS     string `json:"ts"`
}

// UnmarshalJSON also reads the field names of the older writers.
func (c *Claim) UnmarshalJSON(data []byte) error {
	var a struct {
		Kind    string `json:"kind"` // the tags show in error messages
		Item    string `json:"item"`
		Owner   string `json:"owner"`
		Branch  string `json:"branch"`
		TS      string `json:"ts"`
		ItemID  string `json:"itemID"`
		Runner  string `json:"runner"`
		Claimed string `json:"claimed"`
		Brief   string `json:"brief"`
		Session string `json:"session"`
	}
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*c = Claim{a.Kind, cmp.Or(a.Item, a.ItemID, a.Brief), cmp.Or(a.Owner, a.Runner, a.Session), a.Branch, cmp.Or(a.TS, a.Claimed)}
	return nil
}

// Dir is one directory of claims. Stale is StaleAfter unless it is set. Active says whether a branch still has live
// work; without it, a claim that names a branch never goes stale.
type Dir struct {
	Path   string
	Stale  time.Duration
	Active func(branch string) bool
}

// Default is this user's own claims directory.
func Default() (Dir, error) {
	state, err := kit.StateDir()
	if err != nil {
		return Dir{}, kit.Unverifiable("cannot resolve desk-tools dir (HOME missing?)", err)
	}
	return Dir{Path: filepath.Join(state, "claims"), Stale: StaleAfter}, nil
}

// needs refuses an operation on no directory, which would use the current one.
func (d Dir) needs(operation string) error {
	if d.Path == "" {
		return kit.Unverifiable("claim: "+operation+" needs a ClaimsDir", nil)
	}
	return nil
}

func (d Dir) File(item string) string {
	return filepath.Join(d.Path, strings.NewReplacer("/", "_", string(filepath.Separator), "_", "..", "_").Replace(item)+".claim")
}

func (d Dir) lock() (*os.File, error) {
	if err := os.MkdirAll(d.Path, 0o700); err != nil {
		return nil, kit.Unverifiable("claim: cannot create claims dir", err)
	}
	f, err := os.OpenFile(filepath.Join(d.Path, ".claims.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, kit.Unverifiable("claim: cannot open claims lock", err)
	}
	for deadline := time.Now().Add(lockWait); ; time.Sleep(50 * time.Millisecond) {
		err := kit.TryLockExclusive(f)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, kit.ErrLockBusy) {
			f.Close()
			return nil, kit.Unverifiable("claim: cannot acquire claims lock", err)
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, kit.Unverifiable(fmt.Sprintf(
				"claim: claims lock held >%s (stale lock?) — another claim op may be stuck; retry, or a human clears it", lockWait), nil)
		}
	}
}

// Read returns a claim file's record, empty when it cannot be read.
func Read(path string) (c Claim) {
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &c) != nil {
		return Claim{}
	}
	return c
}

// Grant is the answer to Acquire. A reclaimed claim was stale and belonged to PriorOwner.
type Grant struct {
	Acquired, Reclaimed bool
	PriorOwner          string
	Age                 time.Duration
}

// Acquire takes the claim for c.Item, unless a live holder has it.
func (d Dir) Acquire(c Claim) (Grant, error) {
	if err := d.needs("Acquire"); err != nil {
		return Grant{}, err
	}
	if c.Item == "" {
		return Grant{}, kit.Refused("claim: Acquire needs a non-empty Item")
	}
	c.TS = cmp.Or(c.TS, time.Now().UTC().Format(time.RFC3339))
	lock, err := d.lock()
	if err != nil {
		return Grant{}, err
	}
	defer lock.Close()
	payload, err := json.Marshal(c)
	if err != nil {
		return Grant{}, kit.Unverifiable("claim: cannot marshal claim", err)
	}
	path := d.File(c.Item)
	write := func(f *os.File, what string) error {
		_, err := f.Write(payload)
		closed := f.Close()
		if err != nil {
			return kit.Unverifiable("claim: cannot write "+what, err)
		} else if closed != nil {
			return kit.Unverifiable("claim: cannot close "+what, closed)
		}
		return nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		if err := write(f, "claim"); err != nil {
			return Grant{}, err
		}
		return Grant{Acquired: true}, nil
	}
	if !os.IsExist(err) {
		return Grant{}, kit.Unverifiable("claim: cannot create claim", err)
	}
	if stale, err := d.isStale(path); err != nil || !stale {
		return Grant{}, err
	}
	g := Grant{Acquired: true, Reclaimed: true, PriorOwner: Read(path).Owner}
	if info, err := os.Stat(path); err == nil {
		g.Age = time.Since(info.ModTime())
	}
	f, err = os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0o600)
	if os.IsNotExist(err) { // released since
		return Grant{}, nil
	} else if err != nil {
		return Grant{}, kit.Unverifiable("claim: cannot rewrite stale claim", err)
	}
	if err := write(f, "reclaimed claim"); err != nil {
		return Grant{}, err
	}
	return g, nil
}

func (d Dir) isStale(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, kit.Unverifiable("claim: cannot stat existing claim", err)
	}
	limit := d.Stale
	if limit <= 0 {
		limit = StaleAfter
	}
	if time.Since(info.ModTime()) <= limit {
		return false, nil
	}
	if _, err := os.ReadFile(path); err != nil {
		return false, kit.Unverifiable("claim: cannot read existing claim", err)
	}
	branch := Read(path).Branch
	return branch == "" || d.Active != nil && !d.Active(branch), nil
}

// IsStale reports whether an existing claim may be taken over. A missing one is not stale.
func (d Dir) IsStale(item string) (bool, error) {
	if err := d.needs("IsStale"); err != nil {
		return false, err
	}
	if _, err := os.Stat(d.File(item)); os.IsNotExist(err) {
		return false, nil
	} else if err != nil {
		return false, kit.Unverifiable("claim: cannot stat claim", err)
	}
	return d.isStale(d.File(item))
}

func (d Dir) Release(item string) error {
	if err := d.needs("Release"); err != nil {
		return err
	}
	if err := os.Remove(d.File(item)); err != nil && !os.IsNotExist(err) {
		return kit.Unverifiable("claim: cannot remove claim", err)
	}
	return nil
}

// ReleaseMatching removes a claim only while it is still the one that want describes.
func (d Dir) ReleaseMatching(want Claim) (bool, error) {
	if err := d.needs("ReleaseMatching"); err != nil {
		return false, err
	}
	if want.Item == "" {
		return false, kit.Refused("claim: ReleaseMatching needs a non-empty Item")
	}
	lock, err := d.lock()
	if err != nil {
		return false, err
	}
	defer lock.Close()
	b, err := os.ReadFile(d.File(want.Item))
	if os.IsNotExist(err) {
		return false, nil
	} else if err != nil {
		return false, kit.Unverifiable("claim: ReleaseMatching cannot read existing claim", err)
	}
	var have Claim
	if json.Unmarshal(b, &have) != nil {
		return false, kit.Unverifiable("claim: ReleaseMatching cannot parse existing claim", nil)
	}
	if have.Owner != want.Owner || have.Branch != want.Branch || have.TS != want.TS {
		return false, nil
	}
	if err := os.Remove(d.File(want.Item)); err != nil && !os.IsNotExist(err) {
		return false, kit.Unverifiable("claim: ReleaseMatching cannot remove claim", err)
	}
	return true, nil
}

// ListError names the claim files a List could not read; the readable ones are returned with it.
type ListError struct {
	Skipped []string
	Err     error
}

func (e *ListError) Error() string {
	return fmt.Sprintf("%d claim file(s) could-not-check: %v", len(e.Skipped), e.Err)
}
func (e *ListError) Unwrap() error { return e.Err }

func (d Dir) List() (claims []Claim, err error) {
	if err := d.needs("List"); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(d.Path)
	if os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, kit.Unverifiable("claim: cannot read claims dir", err)
	}
	var skipped []string
	var failures []error
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".claim") {
			continue
		}
		var c Claim
		step := "read"
		data, err := os.ReadFile(filepath.Join(d.Path, e.Name()))
		if err == nil {
			step, err = "parse", json.Unmarshal(data, &c)
		}
		if err != nil {
			skipped = append(skipped, e.Name())
			failures = append(failures, fmt.Errorf("%s: cannot %s claim: %w", e.Name(), step, err))
			continue
		}
		claims = append(claims, c)
	}
	if len(skipped) > 0 {
		return claims, kit.Unverifiable("claim: listing incomplete", &ListError{skipped, errors.Join(failures...)})
	}
	return claims, nil
}
