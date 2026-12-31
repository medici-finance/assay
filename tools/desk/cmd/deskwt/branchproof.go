package main

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// branchproof.go — the reads behind the branch GC's cherry-clean proof, asked once per sweep
// instead of once per branch, and once per COMMIT instead of once per sweep.
//
// The proof needs two facts: which commits a branch has that the mainline lacks, and the
// patch-id of every commit on either side. Asked per branch that was three git processes per
// unmerged branch on every sweep, and the mainline side re-diffed the whole history on every
// sweep. A commit's diff never changes, so a sweep with nothing new has nothing to diff.
//
//   - branchGraph is one `git rev-list --parents` over every candidate at once; each branch's
//     own commits are read off it in memory.
//   - patchStore keeps commit -> patch-id between sweeps (deskkit's kept files). Only commits
//     it has not seen are diffed.
//
// A kept answer may HOLD a branch; it never deletes one. Before a cherry-clean branch is
// collected on a kept answer, reprove diffs that branch's commits and the mainline commits
// they are said to match again, in this run, and any difference holds the branch.
//
// When a batched read fails, one unreadable branch must not hold the others, so the pass falls
// back to the per-branch reads in branchgc.go, which hold only the branch that failed.

const patchStoreMagic = "assay-patch-ids-v1"

// patchRow is one kept answer: a commit and its patch-id, all zeros for a commit that has none
// (a merge, an empty commit).
const patchRow = 40

type patchStore struct {
	path  string
	ids   map[string]string // commit -> patch-id, "" when it has none
	kept  map[string]bool   // commits whose answer came from an earlier run
	dirty bool
}

// patchConfigKeys are the settings that can change the text of a diff, and so a patch-id.
var patchConfigKeys = []string{"diff.", "log.", "core."}

// openPatchStore reads the store for the repository at dir. Its identity is everything besides
// the commits that shapes a diff: the git program that writes it, the diff settings and the checkout's
// attributes. A different identity is a different file, so an old answer is never reread.
func openPatchStore(sc *sweepCtx, dir string) *patchStore {
	st := &patchStore{ids: map[string]string{}, kept: map[string]bool{}}
	git, gerr := exec.LookPath("git")
	if gerr != nil {
		return st
	}
	program, perr := os.Stat(git)
	config, cerr := gitConfigZ(dir)
	if perr != nil || cerr != nil {
		return st
	}
	id := []string{sc.commonDir, git, fmt.Sprint(program.Size()), fmt.Sprint(program.ModTime().UnixNano())}
	for _, kv := range strings.Split(config, "\x00") {
		if slices.ContainsFunc(patchConfigKeys, func(p string) bool { return strings.HasPrefix(kv, p) }) {
			id = append(id, kv)
		}
	}
	for _, f := range []string{filepath.Join(dir, ".gitattributes"), filepath.Join(sc.commonDir, "info", "attributes")} {
		raw, err := os.ReadFile(f)
		if err != nil && !os.IsNotExist(err) {
			return st
		}
		id = append(id, string(raw))
	}
	st.path = deskkit.KeptPath("patch-ids", id...)
	for rows := deskkit.ReadKept(st.path, patchStoreMagic); len(rows) >= patchRow; rows = rows[patchRow:] {
		commit, id := hex.EncodeToString(rows[:20]), ""
		if !bytes.Equal(rows[20:patchRow], make([]byte, 20)) {
			id = hex.EncodeToString(rows[20:patchRow])
		}
		st.ids[commit], st.kept[commit] = id, true
	}
	return st
}

// save keeps the answers for the commits this sweep still met: the mainline's and the
// remaining candidates'. A store of the SHA-256 object format is not kept.
func (st *patchStore) save(live func(commit string) bool) {
	if !st.dirty || st.path == "" {
		return
	}
	body := make([]byte, 0, len(st.ids)*patchRow)
	for commit, id := range st.ids {
		if !live(commit) {
			continue
		}
		c, cerr := hex.DecodeString(commit)
		p, perr := hex.DecodeString(id)
		if cerr != nil || perr != nil || len(c) != 20 || len(p) != 20 && len(p) != 0 {
			return
		}
		body = append(append(body, c...), append(p, make([]byte, 20-len(p))...)...)
	}
	deskkit.WriteKept(st.path, patchStoreMagic, body)
}

// patchWorkers is how many diff pipelines a first sweep over a long history runs at once.
const patchWorkers = 4

// fill works out the patch-id of every listed commit the store lacks. A failure adds nothing.
func (st *patchStore) fill(dir string, commits []string) error {
	var missing []string
	for _, c := range commits {
		if _, ok := st.ids[c]; !ok {
			missing = append(missing, c)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	// Whole stretches of history per worker: neighbouring commits share their pack deltas.
	workers := min(patchWorkers, runtime.NumCPU(), 1+len(missing)/200)
	parts := slices.Collect(slices.Chunk(missing, (len(missing)+workers-1)/workers))
	got, errs := make([]map[string]string, len(parts)), make([]error, len(parts))
	var wg sync.WaitGroup
	for i, part := range parts {
		wg.Go(func() { got[i], errs[i] = patchIDsOf(dir, part) })
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	for _, c := range missing {
		st.ids[c] = "" // no patch-id came back for it, unless one of the parts says otherwise
	}
	for _, ids := range got {
		maps.Copy(st.ids, ids)
	}
	st.dirty = true
	return nil
}

// patchIDsOf diffs exactly the listed commits and returns the patch-id of each that has one.
// Merges are left out, as in every patch-id read of this pass.
func patchIDsOf(dir string, commits []string) (map[string]string, error) {
	return patchIDPipe(dir, strings.Join(commits, "\n")+"\n",
		"log", "--no-merges", "-p", "--format=commit %H", "--no-walk=unsorted", "--stdin")
}

// branchGraph holds the commits ahead of the mainline on any candidate, with their parents.
type branchGraph map[string][]string

func readBranchGraph(dir, mainTip string, tips []string) (branchGraph, error) {
	r, _, err := runGitStdin(dir, "^"+mainTip+"\n"+strings.Join(tips, "\n")+"\n", "rev-list", "--parents", "--stdin")
	if err != nil {
		return nil, err
	}
	g := branchGraph{}
	for line := range strings.Lines(r) {
		if f := strings.Fields(line); len(f) > 0 {
			g[f[0]] = f[1:]
		}
	}
	return g, nil
}

// ahead is branchCommitsAhead read off the graph. Every ancestor of a mainline commit is on
// the mainline, so a walk from the tip that stops at the first commit outside the graph meets
// exactly the commits of <mainline>..<tip>.
func (g branchGraph) ahead(tip string) (nonMerge []string, hasMerge bool) {
	seen := map[string]bool{tip: true}
	for todo := []string{tip}; len(todo) > 0; {
		c := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		parents, ok := g[c]
		if !ok {
			continue
		}
		if len(parents) > 1 {
			hasMerge = true
		} else {
			nonMerge = append(nonMerge, c)
		}
		for _, p := range parents {
			if !seen[p] {
				seen[p] = true
				todo = append(todo, p)
			}
		}
	}
	return nonMerge, hasMerge
}

// cherryProofs answers the cherry-clean question for every candidate of one sweep. A nil store
// means a batched read failed: every answer then comes from the per-branch reads.
type cherryProofs struct {
	dir   string
	sc    *sweepCtx
	graph branchGraph
	store *patchStore

	landed    map[string]string // patch-id -> a mainline commit carrying it
	landedErr error
	landedSet bool
}

// newCherryProofs reads what all candidates share.
func newCherryProofs(sc *sweepCtx, dir string, tips []string) *cherryProofs {
	p := &cherryProofs{dir: dir, sc: sc}
	if len(tips) == 0 {
		return p
	}
	graph, err := readBranchGraph(dir, sc.mainTip, tips)
	if err != nil {
		return p
	}
	// Only a branch the merge rule does not already hold needs its commits diffed.
	var commits []string
	for _, tip := range tips {
		if nonMerge, hasMerge := graph.ahead(tip); !hasMerge {
			commits = append(commits, nonMerge...)
		}
	}
	slices.Sort(commits)
	store := openPatchStore(sc, dir)
	if store.fill(dir, slices.Compact(commits)) == nil {
		p.graph, p.store = graph, store
	}
	return p
}

// commitsAhead and branchIDs have the shape of the per-branch reads they stand in for.
func (p *cherryProofs) commitsAhead(dir, tip string) (nonMerge []string, hasMerge bool, err error) {
	if p.store == nil {
		return branchCommitsAhead(dir, tip)
	}
	nonMerge, hasMerge = p.graph.ahead(tip)
	return nonMerge, hasMerge, nil
}

func (p *cherryProofs) branchIDs(dir, tip string, nonMerge []string) (map[string]struct{}, error) {
	if p.store == nil {
		return patchIDsForRange(dir, mainlineRef+".."+tip)
	}
	ids := map[string]struct{}{}
	for _, c := range nonMerge {
		if id := p.store.ids[c]; id != "" {
			ids[id] = struct{}{}
		}
	}
	return ids, nil
}

// mainline is the set of patch-ids on the mainline, worked out on first use.
func (p *cherryProofs) mainline(dir string) (map[string]string, error) {
	if p.landedSet {
		return p.landed, p.landedErr
	}
	p.landedSet = true
	if p.store == nil {
		ids, err := patchIDsForRange(dir, mainlineRef)
		p.landed, p.landedErr = make(map[string]string, len(ids)), err
		for id := range ids {
			p.landed[id] = ""
		}
		return p.landed, p.landedErr
	}
	if p.landedErr = p.store.fill(dir, p.sc.mainOrder); p.landedErr != nil {
		return nil, p.landedErr
	}
	p.landed = make(map[string]string, len(p.sc.mainOrder))
	for _, c := range p.sc.mainOrder {
		if id := p.store.ids[c]; id != "" {
			p.landed[id] = c
		}
	}
	return p.landed, nil
}

// reprove takes the tips judged cherry-clean and returns those whose proof does not hold when
// every commit it rests on is diffed again now. A proof made only of this run's own diffs is
// already that, and costs nothing here.
func (p *cherryProofs) reprove(tips []string) (failed map[string]string) {
	failed = map[string]string{}
	if p.store == nil {
		return failed
	}
	need := map[string]bool{}
	var kept []string
	for _, tip := range tips {
		nonMerge, _ := p.graph.ahead(tip)
		commits := slices.Clone(nonMerge)
		for _, c := range nonMerge {
			commits = append(commits, p.landed[p.store.ids[c]])
		}
		if !slices.ContainsFunc(commits, func(c string) bool { return p.store.kept[c] }) {
			continue
		}
		kept = append(kept, tip)
		for _, c := range commits {
			need[c] = true
		}
	}
	if len(kept) == 0 {
		return failed
	}
	live, err := patchIDsOf(p.dir, slices.Sorted(maps.Keys(need)))
	for _, tip := range kept {
		nonMerge, hasMerge := p.graph.ahead(tip)
		why := ""
		switch {
		case err != nil:
			why = "the proof could not be repeated before the delete: " + errText(err)
		case hasMerge || len(nonMerge) == 0:
			why = "the proof no longer holds"
		}
		for _, c := range nonMerge {
			witness := p.landed[p.store.ids[c]]
			_, onMain := p.sc.mainAncestors[witness]
			if why == "" && (live[c] == "" || !onMain || live[witness] != live[c]) {
				why = fmt.Sprintf("commit %s no longer matches the mainline commit kept for it", shortSHA(c))
			}
		}
		if why != "" {
			failed[tip] = why
			// Forget what was kept, so the next sweep works it out from the commits.
			p.store.dirty = true
			for _, c := range nonMerge {
				witness := p.landed[p.store.ids[c]]
				delete(p.store.ids, witness)
				delete(p.store.ids, c)
			}
		}
	}
	return failed
}

func (p *cherryProofs) save() {
	if p.store == nil {
		return
	}
	p.store.save(func(commit string) bool {
		_, onMain := p.sc.mainAncestors[commit]
		_, ahead := p.graph[commit]
		return onMain || ahead
	})
}
