package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// closeDeskWindows closes the windows that `up` opened in Herdr or Orca, one by one. What else is open
// beside them stays, and so does the window in which this program runs. all is false where some have to
// be closed by hand.
func (c *Cell) closeDeskWindows(cockpit string) (all bool, err error) {
	k := liveCockpit{}
	var recs []surfaceReceipt
	for _, role := range knownRoles {
		if rec, err := readSurfaceReceipt(c.cadenceDir(role)); err == nil && rec != nil && rec.Cockpit == cockpit {
			recs = append(recs, *rec)
		}
	}
	if cockpit == "orca" {
		return c.closeOrcaDesks(k, recs), nil
	}
	lock, err := c.herdrLease()
	if err != nil {
		return false, err
	}
	defer func() { _ = deskkit.UnlockFile(lock); _ = lock.Close() }()
	w, err := c.readHerdrWorkspace()
	if err != nil || w == nil {
		return true, err
	}
	if state, err := inspectHerdrWorkspace(w); err != nil {
		return false, err
	} else if state != herdrWorkspaceOwned {
		return true, c.dropHerdrWorkspace(w, state)
	}
	tabs, err := k.herdrTabs(w.ID)
	if err != nil {
		return false, err
	}
	own := os.Getenv("HERDR_TAB_ID")
	names := []string{"deskd"}
	for _, role := range knownRoles {
		names = append(names, surfaceLabel("herdr", c.Name, role), surfaceName(c.Name, role))
	}
	var failed error
	for _, t := range tabs {
		at := slices.IndexFunc(recs, func(r surfaceReceipt) bool { return r.Workspace == w.ID && r.Surface == t.ID })
		if at < 0 && !slices.Contains(names, t.Label) || t.ID == own || at >= 0 && k.runs(recs[at], os.Getpid()) {
			continue
		}
		if _, err := k.exec("herdr", "tab", "close", t.ID); err != nil {
			failed = errors.Join(failed, fmt.Errorf("herdr tab close %s (%s): %w", t.ID, deskkit.GraphicText(t.Label), err))
		}
	}
	if w.DefaultTab != "" && w.DefaultTab == own { // the next `up` would close it
		w.DefaultTab = ""
		failed = errors.Join(failed, c.saveHerdrWorkspace(w))
	}
	return true, failed
}

// runs: the program with this pid runs in that window.
func (k liveCockpit) runs(rec surfaceReceipt, pid int) bool {
	live, err := k.Live(rec)
	if err != nil {
		return false
	}
	for _, root := range live.Roots {
		if under, err := (psTable{}).Descendants(root); root == pid || err == nil && slices.Contains(under, pid) {
			return true
		}
	}
	return false
}

// closeOrcaDesks closes the desks' terminals by their handles, and names those that have to be closed by
// hand. all: there are none.
func (c *Cell) closeOrcaDesks(k liveCockpit, recs []surfaceReceipt) (all bool) {
	handles, byHand := map[string]string{}, []string{}
	for _, r := range recs {
		handles[r.Role] = r.Surface
	}
	if len(handles) < len(knownRoles) { // a desk without a receipt has its name, or its program in it
		live, _ := c.markedRoles()
		out, _ := k.exec("orca", "terminal", "list", "--worktree", "path:"+orDefault(c.Repo, c.Dir), "--json")
		var d struct {
			Result struct {
				Terminals []struct {
					Handle string `json:"handle"`
					Title  string `json:"title"`
				} `json:"terminals"`
			} `json:"result"`
		}
		_ = json.Unmarshal(out, &d)
		for _, role := range knownRoles {
			for _, t := range d.Result.Terminals {
				if handles[role] == "" && (t.Title == surfaceName(c.Name, role) || live[role] != 0 && k.runs(surfaceReceipt{Cockpit: "orca", Surface: t.Handle}, live[role])) {
					handles[role] = t.Handle
				}
			}
		}
	}
	canClose := k.CloseUnsupported(surfaceReceipt{Cockpit: "orca"}) == ""
	for _, role := range c.upRoles(false) {
		rec := surfaceReceipt{Cockpit: "orca", Surface: handles[role]}
		if rec.Surface != "" && (rec.Surface == os.Getenv("ORCA_TERMINAL_HANDLE") || k.runs(rec, os.Getpid())) {
			continue
		}
		if rec.Surface == "" || !canClose || k.Close(rec) != nil {
			byHand = append(byHand, surfaceName(c.Name, role))
		}
	}
	if len(byHand) > 0 {
		fmt.Printf("[cell] orca: these terminals could not be closed here; close those that are open by hand: %s\n", strings.Join(byHand, ", "))
	}
	return len(byHand) == 0
}
