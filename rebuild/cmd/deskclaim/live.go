package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	beaconFresh = 60 * time.Minute

	cannotProve  = "no-repo-cannot-prove"
	noLiveSignal = "old-no-live-signal"
)

// probe decides whether an old claim's branch still has live work: checked out somewhere, or its owner's beacon is
// fresh. When it cannot look, the claim counts as live. because says what decided.
type probe struct {
	repo, owner, because string
}

func (p *probe) active(branch string) bool {
	p.because = cannotProve
	if p.repo == "" {
		return true
	}
	out, err := worktrees(p.repo)
	if err != nil {
		return true
	}
	path := ""
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimSpace(line)
		if w, ok := strings.CutPrefix(line, "worktree "); ok {
			path = strings.TrimSpace(w)
		} else if ref, ok := strings.CutPrefix(line, "branch "); ok && strings.TrimSpace(ref) == "refs/heads/"+branch && path != "" {
			p.because = "branch-checked-out:" + path
			return true
		}
	}
	live, known := beaconLive(p.owner)
	if !known {
		return true
	}
	if p.because = noLiveSignal; live {
		p.because = "beacon-live"
	}
	return live
}

func worktrees(repo string) (string, error) {
	out, err := exec.Command("git", "-C", repo, "worktree", "list", "--porcelain").Output()
	return string(out), err
}

func beaconLive(owner string) (live, known bool) {
	state, err := kit.StateDir()
	dir := filepath.Join(state, "roster")
	if info, serr := os.Stat(dir); err != nil || serr != nil || !info.IsDir() || owner == "" {
		return false, false
	}
	raw, err := os.ReadFile(filepath.Join(dir, owner+".json"))
	if err != nil {
		return false, os.IsNotExist(err)
	}
	var beacon struct{ Updated string }
	if json.Unmarshal(raw, &beacon) != nil {
		return false, false
	}
	updated, err := time.Parse(time.RFC3339, strings.TrimSpace(beacon.Updated))
	return time.Since(updated) <= beaconFresh, err == nil
}

// repoOr is the --repo flag, or the current directory when it is in a repository.
func repoOr(flag string) string {
	if flag != "" {
		return flag
	}
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	if _, err := worktrees(cwd); err != nil {
		return ""
	}
	return cwd
}
