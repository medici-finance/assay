package main

// protectedforkscope.go — the protected-table provenance check on a fork pull request (#8726).
//
// THE DEFECT. A pull_request run from a fork is not given the repository's Actions variables,
// so ASSAY_TRUSTED_BOT_SLUGS is empty there and the roster binds no verifier role. The
// acceptance-transition audit of every closed protected brief then refuses with the
// could-not-check "provenance: no verifier role is bound" (evidenceActorPolicyFromRoster via
// flipProvenance), and protectedClosureProblems reports each as a PROBLEM. Every fork pull
// request carried those PROBLEMs whatever it changed.
//
// THE SCOPE. On a fork pull_request run only, that one could-not-check is a NOTICE for a brief
// the pull request's diff does not touch. A brief it touches stays a PROBLEM: the brief file
// changed, or its row in the stream's Briefs table changed (a status move there is how a
// closure is made, so a row-only diff counts). Nothing else moves:
//   - Fork detection reads the event payload (the head repository differs from the base
//     repository), never the roster being empty.
//   - Same-repository pull requests, pushes, schedules and local runs are unchanged.
//   - Every other refusal, including a provenance refusal from a readable roster, is unchanged.
//   - An unreadable payload, an unresolvable merge-base or an unreadable diff leaves every
//     refusal a PROBLEM, with one NOTICE saying why the scope could not be established.
//
// The NOTICE is a could-not-check, never a pass: a same-repository or main run, which is given
// the verifier binding, still judges the brief.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
)

// forkScopeNoticeSuffix follows the refusal text on a downgraded line.
const forkScopeNoticeSuffix = " — could-not-check on a fork pull request run, which is not given the " +
	"repository's verifier binding. This pull request does not touch the brief or its Briefs-table " +
	"row, so it is a NOTICE here, not a pass; same-repository and main runs still judge it"

// forkProvenanceScope decides, once per lint run, which unbound-verifier refusals are downgraded.
// A nil scope downgrades nothing.
type forkProvenanceScope struct {
	root    string
	streams []*Stream
	unbound string // the policy's Unavailable text; set only when the verifier role is unbound

	loaded  bool
	fork    bool
	touched map[string]bool // "<stream>/<num>" the diff touches
	why     string          // non-empty: the scope could not be established; nothing is downgraded
	needed  bool            // an unbound-verifier refusal was met, so why (if any) is reported
}

// newForkProvenanceScope returns nil unless the roster is readable and binds no verifier role:
// no other policy state has a refusal this scope may downgrade.
func newForkProvenanceScope(root string, streams []*Stream) *forkProvenanceScope {
	p := evidenceActorPolicyFromRoster()
	if !p.VerifierUnbound || p.Unavailable == "" {
		return nil
	}
	return &forkProvenanceScope{root: root, streams: streams, unbound: p.Unavailable}
}

// untouchedUnbound reports whether refusal on brief s/b is the unbound-verifier could-not-check
// on a fork pull_request run whose diff does not touch the brief.
func (sc *forkProvenanceScope) untouchedUnbound(s *Stream, b Brief, refusal string) bool {
	if sc == nil || !strings.HasSuffix(refusal, "provenance: "+sc.unbound) {
		return false
	}
	sc.needed = true
	sc.load()
	if sc.why != "" || !sc.fork {
		return false
	}
	return !sc.touched[s.Name+"/"+b.Num]
}

func (sc *forkProvenanceScope) load() {
	if sc.loaded {
		return
	}
	sc.loaded = true
	fork, why := forkPullRequestFromEvent()
	if why != "" {
		sc.why = why
		return
	}
	if sc.fork = fork; !fork {
		return
	}
	touched, err := protectedTouchedBriefs(sc.root, sc.streams)
	if err != nil {
		sc.why = err.Error()
		return
	}
	sc.touched = touched
}

// notes is the scope's own could-not-check, reported only when it mattered.
func (sc *forkProvenanceScope) notes() []string {
	if sc == nil || !sc.needed || sc.why == "" {
		return nil
	}
	return []string{"protected table: fork pull request scoping could-not-check (" + sc.why +
		") — every unbound-verifier refusal stays a PROBLEM"}
}

// forkPullRequestFromEvent reads the runner's event payload. fork is true only on a pull_request
// event whose head repository differs from its base repository. why is non-empty when a
// pull_request event's payload cannot say which.
func forkPullRequestFromEvent() (fork bool, why string) {
	if os.Getenv("GITHUB_EVENT_NAME") != "pull_request" {
		return false, ""
	}
	p := os.Getenv("GITHUB_EVENT_PATH")
	if p == "" {
		return false, "GITHUB_EVENT_PATH is unset"
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return false, fmt.Sprintf("the event payload could not be read (%v)", err)
	}
	type side struct {
		Repo *struct {
			FullName string `json:"full_name"`
		} `json:"repo"`
	}
	var ev struct {
		PullRequest *struct {
			Head side `json:"head"`
			Base side `json:"base"`
		} `json:"pull_request"`
	}
	if err := json.Unmarshal(raw, &ev); err != nil {
		return false, fmt.Sprintf("the event payload is not JSON (%v)", err)
	}
	if ev.PullRequest == nil {
		return false, "the event payload carries no pull request"
	}
	head, base := ev.PullRequest.Head.Repo, ev.PullRequest.Base.Repo
	if head == nil || strings.TrimSpace(head.FullName) == "" {
		return false, "the event payload names no head repository"
	}
	if base == nil || strings.TrimSpace(base.FullName) == "" {
		return false, "the event payload names no base repository"
	}
	return !strings.EqualFold(strings.TrimSpace(head.FullName), strings.TrimSpace(base.FullName)), ""
}

// protectedTouchedBriefs returns the "<stream>/<num>" briefs the working tree changes relative to
// its merge-base with refs/remotes/origin/main: a brief file is added, edited, renamed, deleted
// or untracked, or the brief's Briefs-table row differs. A stream whose README cannot be compared
// row by row, or whose directory lies outside the lint root, counts every brief in it as touched.
// An error means nothing is known.
//
// It starts no Git process of its own (the statusgen Git-launch inventory is down-only). It reuses
// three existing recorded reads: productionChangedBriefs (the notice ratchet's brief-file diff,
// untracked files included), treeFiles (the merge-base tree listing, which is what catches a
// deleted or renamed-away brief file) and transitionBriefBytes (the README blob at the base).
func protectedTouchedBriefs(root string, streams []*Stream) (map[string]bool, error) {
	base := mergeBaseExact(root, remoteMainRef)
	if !isObjectID(base) {
		return nil, fmt.Errorf("the merge-base with %s could not be resolved", remoteMainRef)
	}
	edited, err := productionChangedBriefs(root, base)
	if err != nil {
		return nil, fmt.Errorf("the brief files changed since the merge-base could not be read (%v)", err)
	}
	baseTree, err := treeFiles(root, base)
	if err != nil {
		return nil, fmt.Errorf("the merge-base tree could not be listed (%v)", err)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("the lint root could not be resolved (%v)", err)
	}
	rel := func(p string) (string, bool) {
		abs, err := filepath.Abs(p)
		if err != nil {
			return "", false
		}
		r, err := filepath.Rel(absRoot, abs)
		if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			return "", false
		}
		return filepath.ToSlash(r), true
	}
	touched := map[string]bool{}
	for _, s := range streams {
		dir, dirOK := rel(s.Dir)
		readme, ok := rel(filepath.Join(s.Dir, "README.md"))
		rowsDiffer := func(string) bool { return true }
		if ok && dirOK {
			if baseRows, headRows, ok := protectedRowsAt(root, s, base, readme); ok {
				rowsDiffer = func(num string) bool { return !reflect.DeepEqual(baseRows[num], headRows[num]) }
			}
		}
		// The brief files per number on each side, root-relative and sorted. A file added,
		// deleted or renamed makes the two lists differ; an edit in place is in edited.
		headFiles, baseFiles := map[string][]string{}, map[string][]string{}
		for _, path := range briefFilePaths(s) {
			if _, n, valid := expectedBriefID(path); valid {
				r, ok := rel(path)
				if !ok {
					r = "\x00outside:" + path
				}
				headFiles[n] = append(headFiles[n], r)
			}
		}
		for p := range baseTree {
			if dirOK && filepath.ToSlash(filepath.Dir(filepath.FromSlash(p))) == dir {
				if _, n, valid := expectedBriefID(p); valid && isBriefPath(p) {
					baseFiles[n] = append(baseFiles[n], p)
				}
			}
		}
		for _, list := range baseFiles {
			sort.Strings(list)
		}
		for _, b := range s.Briefs {
			key := s.Name + "/" + b.Num
			if !dirOK || rowsDiffer(b.Num) || !slices.Equal(headFiles[b.Num], baseFiles[b.Num]) {
				touched[key] = true
				continue
			}
			for _, r := range headFiles[b.Num] {
				if _, changed := edited[r]; changed {
					touched[key] = true
				}
			}
		}
	}
	return touched, nil
}

// protectedRowsAt parses the stream's Briefs table at base and in the working tree, keyed by
// brief number. ok is false when either side cannot be read or parsed.
func protectedRowsAt(root string, s *Stream, base, readme string) (baseRows, headRows map[string][]Brief, ok bool) {
	rows := func(raw []byte) (map[string][]Brief, bool) {
		body := strings.ReplaceAll(string(raw), "\r\n", "\n")
		if _, b, err := splitFrontmatter(body); err == nil {
			body = b
		}
		briefs, err := parseBriefTable(body)
		if err != nil {
			return nil, false
		}
		m := map[string][]Brief{}
		for _, b := range briefs {
			m[b.Num] = append(m[b.Num], b)
		}
		return m, true
	}
	old, err := transitionBriefBytes(root, readme, base)
	if err != nil {
		return nil, nil, false
	}
	cur, err := os.ReadFile(filepath.Join(s.Dir, "README.md"))
	if err != nil {
		return nil, nil, false
	}
	if baseRows, ok = rows(old); !ok {
		return nil, nil, false
	}
	if headRows, ok = rows(cur); !ok {
		return nil, nil, false
	}
	return baseRows, headRows, true
}
