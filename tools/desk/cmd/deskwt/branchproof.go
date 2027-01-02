package main

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"maps"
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
//   - branchGraph is one `git rev-list --parents` over the mainline and every candidate at once;
//     which commits are the mainline's and which are each branch's own is read off it in memory.
//     Both sides come from that one answer of git's, because a graft, a replace ref or a shallow
//     boundary can take a commit out of the history git shows, and sweepCtx's own walk of the
//     mainline knows none of them: a patch found only there is not on the mainline.
//   - patchStore keeps commit -> patch-id between sweeps (deskkit's kept files). Only commits
//     it has not seen are diffed.
//
// A kept answer may HOLD a branch; it never deletes one. Before a cherry-clean branch is
// collected on a kept answer, reprove diffs that branch's commits and the mainline commits
// they are said to match again, in this run, and any difference holds the branch.
//
// When a batched read fails, one unreadable branch must not hold the others, so the pass falls
// back to the per-branch reads in branchgc.go, which hold only the branch that failed. So it does
// when an object is missing: what was kept would hide that, and those reads say could-not-check.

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

// openPatchStore reads the store for the checkout at dir. Everything besides the commits that
// shapes a diff is its identity (patchidentity.go), and a different identity is a different file,
// so an answer given under other settings is never reread. Where that cannot be told in full,
// nothing is kept.
func openPatchStore(sc *sweepCtx, dir string) *patchStore {
	st := &patchStore{ids: map[string]string{}, kept: map[string]bool{}}
	id, err := patchIdentity(sc, dir)
	if err != nil {
		return st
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
	return patchIDPipe(dir, strings.Join(commits, "\n")+"\n", "--no-walk=unsorted", "--stdin")
}

// branchGraph holds the commits ahead of the mainline on any candidate, with their parents.
type branchGraph map[string][]string

// readBranchGraph also returns the mainline's own commits, in git's order, newest first.
func readBranchGraph(dir, mainTip string, tips []string) (g branchGraph, mainline []string, err error) {
	out, err := revList(dir, mainTip+"\n"+strings.Join(tips, "\n")+"\n", "--parents", "--stdin")
	if err != nil {
		return nil, nil, err
	}
	g = branchGraph{}
	var order []string
	for line := range strings.Lines(out) {
		if f := strings.Fields(line); len(f) > 0 {
			g[f[0]] = f[1:]
			order = append(order, f[0])
		}
	}
	onMain := map[string]bool{mainTip: true}
	for todo := []string{mainTip}; len(todo) > 0; {
		c := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for _, p := range g[c] {
			if !onMain[p] {
				onMain[p] = true
				todo = append(todo, p)
			}
		}
	}
	for _, c := range order {
		if onMain[c] {
			mainline = append(mainline, c)
			delete(g, c)
		}
	}
	return g, mainline, nil
}

// allObjects reports whether the repository has every object of the mainline and the tips. A diff
// made now fails on a missing one; an answer kept from before it went missing would not. This
// looks for each object without reading the files' contents, so it takes a small part of the time
// of the diffs, and it does not see a file object that is there but damaged.
func allObjects(dir, mainTip string, tips []string) bool {
	_, err := revList(dir, mainTip+"\n"+strings.Join(tips, "\n")+"\n", "--objects", "--quiet", "--stdin")
	return err == nil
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
	main  []string // the mainline's commits as the graph's read gave them, newest first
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
	graph, main, err := readBranchGraph(dir, sc.mainTip, tips)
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
	if len(store.kept) > 0 && !allObjects(dir, sc.mainTip, tips) {
		return p
	}
	if store.fill(dir, slices.Compact(commits)) == nil {
		p.graph, p.main, p.store = graph, main, store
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
	if p.landedErr = p.store.fill(dir, p.main); p.landedErr != nil {
		return nil, p.landedErr
	}
	p.landed = make(map[string]string, len(p.main))
	for _, c := range p.main {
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
			if why == "" && (live[c] == "" || live[witness] != live[c]) {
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
	live := make(map[string]bool, len(p.main))
	for _, c := range p.main {
		live[c] = true
	}
	p.store.save(func(commit string) bool {
		_, ahead := p.graph[commit]
		return live[commit] || ahead
	})
}
