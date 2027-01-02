package main

import (
	"bufio"
	"bytes"
	"crypto/sha1" //nolint:gosec // git's object id, not a signature
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// boardread.go — one run's reads of the target branch's board, each made once.
//
// Every landing reads the board files the branch changed since its home was cut, before it is
// judged and again in the write window; a batch does both for each entry. On a busy branch that
// is hundreds of files, at two requests a file, and nearly all of it is the same files at the
// same commit. What a full commit id names never changes, so an answer read at one is good for
// the whole run. What does change is which commit the branch stands at. While the entries of a
// batch are prepared, the answer that the first entry to join it was judged on serves those after
// it: if the branch moved since, the write window refuses that first entry, and with it the batch.
// The write window asks again for each entry, and a branch that moved brings its own reads.
//
// Only answers are kept. A read that failed is made again by the next one that needs it.

// boardReads holds one run's answers at full commit ids. A run reads the board on one goroutine.
type boardReads struct {
	files    map[boardKey]*deskkit.FileContent
	compares map[boardKey]*deskkit.RefComparison
	trees    map[boardKey][]deskkit.TreeEntry

	// tips is where each branch stood when the first entry to join the batch was prepared, and nil
	// outside the preparation of a batch: then nothing about a branch is remembered.
	tips map[string]*deskkit.RepoCommit
}

// boardKey is a repository, a full commit id, and the path or the second commit asked about.
type boardKey struct{ repo, commit, what string }

func newBoardReads() *boardReads {
	return &boardReads{files: map[boardKey]*deskkit.FileContent{}, compares: map[boardKey]*deskkit.RefComparison{}, trees: map[boardKey][]deskkit.TreeEntry{}}
}

// sharedBoardReads finds the answers of the run that a forge was resolved for. The board is read
// through the landing's forge and, in the write window, through its forge without the publication
// snapshot; admitLanding names both here, so the two share one set. A forge nobody named shares
// nothing.
var sharedBoardReads sync.Map // deskkit.Forge -> *boardReads

func shareBoardReads(reads *boardReads, forges ...deskkit.Forge) {
	for _, fg := range forges {
		if fg != nil && reflect.TypeOf(fg).Comparable() {
			sharedBoardReads.Store(fg, reads)
		}
	}
}

func boardReadsOf(fg deskkit.Forge) *boardReads {
	if fg != nil && reflect.TypeOf(fg).Comparable() {
		if r, ok := sharedBoardReads.Load(fg); ok {
			return r.(*boardReads)
		}
	}
	return newBoardReads()
}

// kept returns the answer for key, or asks and keeps what it is told. A commit that is not a full
// id could name another one next time, so nothing asked about it is kept.
func kept[T any](in map[boardKey]T, key boardKey, ask func() (T, error)) (T, error) {
	if !deskkit.IsFullSHA(key.commit) {
		return ask()
	}
	if got, ok := in[key]; ok {
		return got, nil
	}
	got, err := ask()
	if err == nil {
		in[key] = got
	}
	return got, err
}

// tip is the commit branch stands at.
func (r *boardReads) tip(fg deskkit.Forge, fr deskkit.ForgeRepo, branch string) (*deskkit.RepoCommit, error) {
	if got := r.tips[branch]; got != nil {
		return got, nil
	}
	got, err := fg.GetCommit(fr, branch)
	if err == nil && got != nil && got.SHA != "" && r.tips != nil {
		r.tips[branch] = got
	}
	return got, err
}

func (r *boardReads) compare(fg deskkit.Forge, fr deskkit.ForgeRepo, head, tip string) (*deskkit.RefComparison, error) {
	if !deskkit.IsFullSHA(tip) {
		return fg.CompareRefs(fr, head, tip)
	}
	return kept(r.compares, boardKey{fr.Slug(), head, tip}, func() (*deskkit.RefComparison, error) { return fg.CompareRefs(fr, head, tip) })
}

func (r *boardReads) tree(fg deskkit.Forge, fr deskkit.ForgeRepo, commit, dir string) ([]deskkit.TreeEntry, error) {
	return kept(r.trees, boardKey{fr.Slug(), commit, dir}, func() ([]deskkit.TreeEntry, error) { return decisionGateTreeFn(fg, fr, commit, dir) })
}

func (r *boardReads) file(fg deskkit.Forge, fr deskkit.ForgeRepo, tip, name string) (*deskkit.FileContent, error) {
	return kept(r.files, boardKey{fr.Slug(), tip, name}, func() (*deskkit.FileContent, error) {
		return fg.ReadFile(fr, deskkit.ReadFileInput{File: name, Ref: tip})
	})
}

// boardListAbove is how many unread files make the listing of the board (two requests a
// directory) cheaper than reading each.
const boardListAbove = 6

// fromHome answers ahead of the loop that judges the files one by one, as far as the home can.
// It reports nothing: whatever it leaves open is read there, where the error is worded.
//
// The forge's listing of the board says which blob, with which mode, stands at each path. A blob
// that the home's object store holds is then taken from there, once its bytes are shown to hash
// to the id the forge named: that is the same content the forge would serve, without asking for it.
//
// What the home lacks is left to the loop, which asks for one file at a time and stops at the
// first refusal. The token is shared by every run on the machine, and the forge limits how much
// is asked on it at once (deskkit.DefaultTokenConcurrencyTrip), so a run adds one read, not several.
func (r *boardReads) fromHome(fg deskkit.Forge, fr deskkit.ForgeRepo, root, tip string, names []string) {
	if !deskkit.IsFullSHA(tip) {
		return
	}
	var left []string
	for _, n := range names {
		if r.files[boardKey{fr.Slug(), tip, n}] == nil {
			left = append(left, n)
		}
	}
	if len(left) <= boardListAbove {
		return
	}
	ids := map[string]string{} // path -> blob of a plain file
	for _, dir := range decisionGateBoardDirs {
		entries, err := r.tree(fg, fr, tip, dir)
		if err != nil {
			break // a backend without the listing, or an answer that is not whole
		}
		for _, e := range entries {
			if e.Mode == "100644" || e.Mode == "100755" {
				ids[e.Path] = e.OID
			}
		}
	}
	var asked []string
	for _, n := range left {
		if ids[n] != "" {
			asked = append(asked, ids[n])
		}
	}
	local := homeBlobs(root, asked)
	for _, n := range left {
		if body, ok := local[ids[n]]; ok {
			r.files[boardKey{fr.Slug(), tip, n}] = &deskkit.FileContent{Content: body, SHA: ids[n], Exists: true, Kind: deskkit.FileKindRegular}
		}
	}
}

// homeBlobs reads blobs from the object store of the home at root and returns those whose bytes
// hash to the id asked for. Anything else is left out.
func homeBlobs(root string, ids []string) map[string][]byte {
	got := map[string][]byte{}
	if len(ids) == 0 {
		return got
	}
	cmd := outcomeGit(root, "cat-file", "--batch")
	cmd.Dir = os.TempDir()
	cmd.Stdin = strings.NewReader(strings.Join(ids, "\n") + "\n")
	// Only what is here counts: a partial clone must not fetch each missing blob by itself.
	cmd.Env = append(cmd.Env, "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0")
	out, _ := cmd.Output() // git may stop at a damaged object; what it wrote before is judged below
	for r := bufio.NewReader(bytes.NewReader(out)); ; {
		line, err := r.ReadString('\n')
		if err != nil {
			return got
		}
		f := strings.Fields(line)
		if len(f) == 2 && f[1] == "missing" {
			continue
		}
		size, serr := 0, error(nil)
		if len(f) == 3 {
			size, serr = strconv.Atoi(f[2])
		}
		if len(f) != 3 || serr != nil || size < 0 || size > len(out) {
			return got
		}
		body := make([]byte, size+1) // and the newline after it
		if _, err := io.ReadFull(r, body); err != nil {
			return got
		}
		body = body[:size]
		sum := sha1.Sum(append(fmt.Appendf(nil, "blob %d\x00", size), body...)) //nolint:gosec // see the import
		if f[1] == "blob" && hex.EncodeToString(sum[:]) == f[0] {
			got[f[0]] = body
		}
	}
}
