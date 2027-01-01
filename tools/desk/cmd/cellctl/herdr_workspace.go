package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Workspace receipts are private to each cell. A persistent random metadata token prevents
// a recycled Herdr ID from becoming authority over someone else's workspace.
type herdrWorkspace struct {
	ID         string `json:"workspace_id"`
	Owner      string `json:"owner"`
	DefaultTab string `json:"default_tab,omitempty"`
}

func (c *Cell) herdrDir() string { return filepath.Join(c.Dir, "run", "herdr") }
func (c *Cell) herdrLease() (*os.File, error) {
	dir := c.herdrDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := privateCommsDir(dir); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "owner.lock")
	if _, err := os.Lstat(path); err == nil {
		if err = privateCommsFile(path); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = deskkit.TryLockExclusive(f); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
func (c *Cell) readHerdrWorkspace() (*herdrWorkspace, error) {
	path := filepath.Join(c.herdrDir(), "workspace.json")
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if err := privateCommsFile(path); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var w herdrWorkspace
	if json.Unmarshal(b, &w) != nil || w.Owner == "" {
		return nil, fmt.Errorf("invalid cell Herdr workspace receipt")
	}
	return &w, nil
}
func (c *Cell) saveHerdrWorkspace(w *herdrWorkspace) error {
	b, err := json.Marshal(w)
	if err != nil {
		return err
	}
	dir := c.herdrDir()
	f, err := os.CreateTemp(dir, "workspace-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(append(b, '\n')); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, "workspace.json"))
}

// herdrWorkspaceState is what the live Herdr inventory says about a receipt's workspace.
type herdrWorkspaceState int

const (
	herdrWorkspaceGone     herdrWorkspaceState = iota // no live workspace carries the receipt's ID
	herdrWorkspaceOwned                               // live, and its owner tag equals the receipt's
	herdrWorkspaceUntagged                            // live, but with no owner tag at all
)

// verifyHerdrWorkspace reports whether the receipt's workspace is live and provably this cell's.
// An untagged workspace is not this cell's: the caller recreates or drops, never controls it.
func verifyHerdrWorkspace(w *herdrWorkspace) (bool, error) {
	state, err := inspectHerdrWorkspace(w)
	return state == herdrWorkspaceOwned, err
}

// inspectHerdrWorkspace is the one reader of the cellctl_owner tag. Only an ABSENT tag (a Herdr
// restart drops workspace metadata) is untagged; a present tag that differs from the receipt's
// owner, empty included, is a refusal, so a recycled ID can never gain control.
func inspectHerdrWorkspace(w *herdrWorkspace) (herdrWorkspaceState, error) {
	// An ID-less receipt is a create that never finished (Herdr refused, or the run died). The
	// owner token is reported only after the ID is saved, under the cell lease, so no live
	// workspace can carry it: the receipt holds no authority and the caller recreates or drops it.
	if w.ID == "" {
		return herdrWorkspaceGone, nil
	}
	out, err := exec.Command("herdr", "workspace", "list").Output()
	if err != nil {
		return herdrWorkspaceGone, fmt.Errorf("inspect cell Herdr workspace: %w", err)
	}
	var d struct {
		Result struct {
			Workspaces *[]struct {
				ID     string            `json:"workspace_id"`
				Tokens map[string]string `json:"tokens"`
			} `json:"workspaces"`
		} `json:"result"`
	}
	if json.Unmarshal(out, &d) != nil || d.Result.Workspaces == nil {
		return herdrWorkspaceGone, fmt.Errorf("invalid Herdr workspace inventory")
	}
	for _, live := range *d.Result.Workspaces {
		if live.ID == w.ID {
			owner, tagged := live.Tokens["cellctl_owner"]
			if !tagged {
				return herdrWorkspaceUntagged, nil
			}
			if owner != w.Owner {
				return herdrWorkspaceGone, fmt.Errorf("cell Herdr workspace ownership changed; refusing control")
			}
			return herdrWorkspaceOwned, nil
		}
	}
	return herdrWorkspaceGone, nil
}

// warnUntaggedHerdrWorkspace names the workspace a Herdr restart left without its owner tag.
// cellctl cannot prove it owns that workspace, so it never closes it; the operator is told once,
// on stderr, which ID and label to close.
func (c *Cell) warnUntaggedHerdrWorkspace(w *herdrWorkspace, action string) {
	fmt.Fprintf(os.Stderr, "cellctl: cell %s Herdr workspace %s has no owner tag (Herdr restarted?); %s. Close the untagged workspace %s labelled %q yourself if it is no longer wanted.\n", c.Name, w.ID, action, w.ID, c.Name)
}

// warnUnfinishedHerdrReceipt names the one residue an unfinished create can leave: Herdr may have
// made a workspace before the ID was saved, and that workspace carries no owner token, so cellctl
// can never close it. The operator is told once, on stderr, to look for it by the cell's label.
func (c *Cell) warnUnfinishedHerdrReceipt(w *herdrWorkspace, action string) {
	if w != nil && w.ID == "" {
		fmt.Fprintf(os.Stderr, "cellctl: cell %s had an unfinished Herdr workspace create; %s. A prior attempt may have left an untagged workspace labelled %q for you to close.\n", c.Name, action, c.Name)
	}
}
func (c *Cell) ensureHerdrWorkspace() (*herdrWorkspace, error) {
	lock, err := c.herdrLease()
	if err != nil {
		return nil, err
	}
	defer func() { deskkit.UnlockFile(lock); lock.Close() }()
	w, err := c.readHerdrWorkspace()
	if err != nil {
		return nil, err
	}
	if w != nil {
		state, err := inspectHerdrWorkspace(w)
		if err != nil {
			return nil, err
		}
		if state == herdrWorkspaceOwned {
			return w, nil
		}
		if state == herdrWorkspaceUntagged {
			c.warnUntaggedHerdrWorkspace(w, "creating a fresh one")
		}
		c.warnUnfinishedHerdrReceipt(w, "recreating it")
	}
	if !helpHas("report-metadata", "herdr", "workspace") {
		return nil, fmt.Errorf("Herdr requires workspace report-metadata for cell ownership")
	}
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	w = &herdrWorkspace{Owner: hex.EncodeToString(nonce[:])}
	if err = c.saveHerdrWorkspace(w); err != nil {
		return nil, err
	}
	// A failed create names the exact command tried and herdr's own words (docs/cellctl.md,
	// Fall-through rules): "exit status 1" alone tells the operator nothing (#985).
	create := []string{"workspace", "create", "--label", c.Name, "--cwd", c.Dir, "--no-focus"}
	out, err := exec.Command("herdr", create...).Output()
	if err != nil {
		var said string
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			said = ": " + strings.TrimSpace(string(exit.Stderr))
		}
		return nil, fmt.Errorf("'herdr %s' failed (%v)%s; re-run with --cockpit tmux", strings.Join(create, " "), err, said)
	}
	var d struct {
		Result struct {
			Workspace struct {
				ID string `json:"workspace_id"`
			} `json:"workspace"`
			Tab struct {
				ID string `json:"tab_id"`
			} `json:"tab"`
		} `json:"result"`
	}
	if json.Unmarshal(out, &d) != nil || d.Result.Workspace.ID == "" {
		return nil, fmt.Errorf("Herdr created no identifiable cell workspace")
	}
	w.ID = d.Result.Workspace.ID
	w.DefaultTab = d.Result.Tab.ID
	if err = c.saveHerdrWorkspace(w); err != nil {
		return nil, err
	}
	if err = exec.Command("herdr", "workspace", "report-metadata", w.ID, "--source", "cellctl", "--token", "cellctl_owner="+w.Owner).Run(); err != nil {
		return nil, err
	}
	live, err := verifyHerdrWorkspace(w)
	if err != nil {
		return nil, err
	}
	if !live {
		return nil, fmt.Errorf("new cell Herdr workspace disappeared")
	}
	return w, nil
}
func (c *Cell) closeHerdrWorkspace() error {
	if _, err := os.Lstat(c.herdrDir()); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	lock, err := c.herdrLease()
	if err != nil {
		return err
	}
	defer func() { deskkit.UnlockFile(lock); lock.Close() }()
	w, err := c.readHerdrWorkspace()
	if err != nil || w == nil {
		return err
	}
	state, err := inspectHerdrWorkspace(w)
	if err != nil {
		return err
	}
	if state == herdrWorkspaceOwned {
		if err = exec.Command("herdr", "workspace", "close", w.ID).Run(); err != nil {
			return err
		}
	}
	return c.dropHerdrWorkspace(w, state)
}

// dropHerdrWorkspace forgets a workspace that is closed, or not provably this cell's.
func (c *Cell) dropHerdrWorkspace(w *herdrWorkspace, state herdrWorkspaceState) error {
	if state == herdrWorkspaceUntagged {
		c.warnUntaggedHerdrWorkspace(w, "dropping its receipt without closing it")
	}
	c.warnUnfinishedHerdrReceipt(w, "dropping its receipt")
	return os.Remove(filepath.Join(c.herdrDir(), "workspace.json"))
}

func (c *Cell) dropHerdrDefault(w *herdrWorkspace) error {
	if w.DefaultTab == "" {
		return nil
	}
	lock, err := c.herdrLease()
	if err != nil {
		return err
	}
	defer func() { deskkit.UnlockFile(lock); lock.Close() }()
	saved, err := c.readHerdrWorkspace()
	if err != nil {
		return err
	}
	if saved == nil || saved.ID != w.ID || saved.Owner != w.Owner {
		return fmt.Errorf("cell workspace changed during launch")
	}
	if saved.DefaultTab == "" {
		return nil
	}
	live, err := verifyHerdrWorkspace(saved)
	if err != nil {
		return err
	}
	if !live {
		return fmt.Errorf("cell workspace disappeared during launch")
	}
	tab := saved.DefaultTab
	saved.DefaultTab = ""
	if err = c.saveHerdrWorkspace(saved); err != nil {
		return err
	}
	return exec.Command("herdr", "tab", "close", tab).Run()
}
