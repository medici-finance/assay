package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

// lane.go — the DISPATCH-LANE SEAM.
//
// Every dispatch this drain makes goes through SelectLane below, and nothing else in this package
// knows which lane ran. That isolation is the point: the loop, the queue, the trust gate, the
// coalesce window and the exit ledger are all lane-agnostic, so replacing a lane is a change to
// this one file and to nothing else.
//
// NOTE FOR THE FUTURE MAINTAINER:
//
//	transcription lane pending a recorded operator ruling; swap here.
//
// The scan-carrier-PR lane below is today's shape: the drain derives the delta locally and
// carries it to the target repo behind a draft PR. A successor lane, in which the target repo
// re-derives and commits the delta itself in response to the inbound event, is drafted but not
// ratified. Until that ruling is recorded and the successor is deployed and armed, this lane
// stands unchanged — do not anticipate the cutover, and when it comes, implement the new Lane and
// change SelectLane. The loop does not move.

// LaneName identifies a dispatch lane in the plan output and the exit ledger.
type LaneName string

const (
	// LaneScanCarrierPR carries the scan delta to the target repo behind a draft PR.
	LaneScanCarrierPR LaneName = "scan-carrier-pr"
	// LaneIssueFiling files an issue through the sanctioned filing verb (the bug, finding and
	// needs-decision exits).
	LaneIssueFiling LaneName = "issue-filing"
	// LaneRouting is the JUDGMENT lane. It executes nothing: it emits the item for a model tier to
	// route through the five tracked exits. The routing test — who told us to do this, and which
	// exit this becomes — is judgment, and a loop that computed it would be confidently wrong in
	// the direction that compounds through every worker the resulting brief spawns.
	LaneRouting LaneName = "routing"
)

// LaneRequest is everything a lane is given. It is a value, not a handle to the loop: a lane cannot
// re-enter the drain, re-read the queue, or change the window.
type LaneRequest struct {
	Item     loopengine.Item
	Tier     loopengine.Tier
	Root     string // the target checkout the scan is rooted at
	Worktree string // the ISOLATED linked worktree the scan runs in — never the shared checkout
	Branch   string // the scan branch cut inside that worktree
	Base     string // the ref the worktree is cut from (a fetched REMOTE head, never a local branch)
	DiffBase string // the ref the derived counts are diffed against
	Open     *OpenScanPR
	// Carried maps each scan-directory path another open scan carrier already carries to that
	// carrier's number. The lane puts those paths back before committing (carriers.go).
	Carried map[string]int
	Policy  CoalescePolicy
	Now     time.Time
	DryRun  bool
}

// LaneOutcome is what a lane hands back to Land.
type LaneOutcome struct {
	Lane     LaneName
	Exit     Exit
	Artifact string
	Decision CoalesceDecision
	// Worktree is the scan worktree the lane actually ran in: the request's, or — on a coalesce —
	// a retained scan worktree it reused (retainedCarrierWorktree). Cleanup keys on this one.
	Worktree string
	// Steps is the exact command sequence the lane ran, or — under --dry-run — would run. It is
	// the audit surface: a lane that reports an outcome without the steps that produced it is a
	// claim, not evidence.
	Steps []string
	// Warnings are failures that came AFTER the lane's outward write had landed — a cleanup that
	// could not put local state back. They do not undo the exit: the artifact exists, so the item
	// has left the front door, and failing the dispatch would make the ledger report a leak for
	// an item that did leave. They are never swallowed either: each is a "# WARNING:" step in the
	// dispatch block and a line of its own in the pass report.
	Warnings []string
	// Unwritten names the batch members the scan wrote NO placeholder for (written.go). Land
	// records no exit for them and parks them for a routing decision: a placeholder exit whose
	// artifact does not carry the member's placeholder is a false exit (#6601).
	Unwritten []string
	// MemberArtifacts overrides Artifact for a member whose placeholder is carried by ANOTHER open
	// scan carrier, so its exit names the change that actually carries it.
	MemberArtifacts map[string]string
	// metaDir is the private directory the lane created for the derived title and body files, or
	// "" when it created none. Execute removes it whatever happened.
	metaDir string
}

// warn records a post-write failure on both surfaces — the step sequence and the warnings list.
func (o *LaneOutcome) warn(msg string) {
	o.Warnings = append(o.Warnings, msg)
	o.Steps = append(o.Steps, "# WARNING: "+msg)
}

// Lane is the swappable unit. One method, one direction, no callbacks into the loop.
type Lane interface {
	Name() LaneName
	Execute(LaneRequest) (LaneOutcome, error)
}

// SelectLane is THE seam — the one function that maps a tiered item onto a lane. A cutover swaps
// what this returns; the drain around it is untouched.
func SelectLane(it loopengine.Item, tier loopengine.Tier, x Exec, w WriteFile) Lane {
	if tier == loopengine.TierSession {
		// Judgment: emitted, never executed.
		return routingLane{}
	}
	switch LaneName(it.Payload["lane"]) {
	case LaneIssueFiling:
		return issueFilingLane{exec: x}
	default:
		return scanCarrierPRLane{exec: x, write: w}
	}
}

// WriteFile is the file seam the derived title and body are captured through. The derivation verb
// prints to stdout by design and both the PR verb and the drift gate read files, so the capture is
// part of the lane rather than a shell redirection this binary cannot see.
type WriteFile func(path, content string) error

// Exec is the process seam. Every outward and local command a lane runs goes through it, so the
// lanes' command SHAPES are unit-testable without a checkout, a remote or a token.
type Exec func(dir, name string, args ...string) (string, error)

// RealExec runs the lane's declared toolset for real. It launches by dispatching name to a
// LITERAL-argv `exec.Command` per binary rather than `exec.Command(name, …)` with a variable —
// so the forge-CLI ban resolves every launch site to a compile-time constant and this seam is
// no longer an unresolved-argv blind spot the ban has to carry in its ledger. The toolset is
// closed by construction: an unknown name is refused, never launched, so a name reaching here
// from anywhere can only start one of the five binaries named below (none a forge CLI).
func RealExec(dir, name string, args ...string) (string, error) {
	var cmd *exec.Cmd
	switch name {
	case "git":
		cmd = exec.Command("git", args...)
	case "statusgen":
		cmd = exec.Command("statusgen", args...)
	case "deskpr":
		cmd = exec.Command("deskpr", args...)
	case "deskscanbody":
		// It judges text that is about to be public, so a program that only has its name must not.
		scan, err := deskkit.OwnProgram("deskscanbody")
		if err != nil {
			return "", err
		}
		cmd = exec.Command(scan, args...)
	case "deskfile":
		cmd = exec.Command("deskfile", args...)
	default:
		return "", fmt.Errorf("scanloop: refusing to launch %q — the lane executor launches only its "+
			"declared toolset (git, statusgen, deskpr, deskscanbody, deskfile)", name)
	}
	cmd.Dir = dir
	out, err := deskkit.StdoutOf(cmd) // the callers read the answer, and a notice on stderr is none
	if err != nil {
		return out, fmt.Errorf("%s %s: %w", name, deskkit.RedactRemoteArgv(args), err)
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// the scan-carrier-PR lane
// ---------------------------------------------------------------------------

// scanCarrierPRLane derives the placeholder delta in an ISOLATED worktree and carries it to the
// target repo as a draft PR.
//
// Three non-negotiables, all learned the same way — a scan rooted at a shared checkout once left a
// dozen stale-modified and a dozen untracked placeholder files behind, uncommitted, resurrecting
// content the default branch had already superseded:
//
//   - ISOLATE. The scan runs in its own linked worktree. It is never rooted at a shared checkout,
//     and no branch is cut inside one. assertIsolatedScanRoot refuses before anything runs, and the
//     scanner enforces the same rule again on its own account.
//   - SYNC FRESH. The worktree is cut from the fetched remote head, never from whatever the local
//     branch happens to be: a stale base makes the scan re-create placeholders the default branch
//     has since enriched.
//   - COMMIT AND CARRY, ALWAYS. The run is not done until the delta is committed and a draft PR is
//     open. Placeholder files left uncommitted in ANY tree are dirt, not output.
type scanCarrierPRLane struct {
	exec  Exec
	write WriteFile
}

func (l scanCarrierPRLane) Name() LaneName { return LaneScanCarrierPR }

// Execute carries the delta, then removes the lane's own title and body files whatever happened —
// a failed carry must not leave them behind either.
func (l scanCarrierPRLane) Execute(req LaneRequest) (LaneOutcome, error) {
	out, err := l.carry(req)
	// The cleanup is keyed to the private directory the carry itself created, never to a path
	// derived from the worktree name: it removes only what this pass made.
	if out.metaDir != "" {
		if rmErr := os.RemoveAll(out.metaDir); rmErr != nil {
			// A leftover private metadata directory blocks nothing, so it is reported, never
			// allowed to turn a landed carry into a dispatch error.
			out.warn("could not remove the scan metadata directory " + out.metaDir + ": " + rmErr.Error())
		}
	}
	return out, err
}

func (l scanCarrierPRLane) carry(req LaneRequest) (LaneOutcome, error) {
	out := LaneOutcome{Lane: LaneScanCarrierPR, Exit: ExitPlaceholder}

	if err := assertIsolatedScanRoot(req.Root, req.Worktree); err != nil {
		return out, err
	}
	out.Worktree = req.Worktree
	repo := strings.TrimSpace(req.Item.Payload["repo"])
	if repo == "" {
		return out, deskkit.Refused("scan-carrier lane: the item carries no target repo")
	}
	if !deskkit.IsAllowedRepo(repo) {
		return out, deskkit.Refused("scan-carrier lane: " + repo + " is outside the configured write boundary — " +
			"the scan READ scope and the write boundary are deliberately different sets, and this lane writes")
	}

	decision, why := req.Policy.Decide(req.Open, req.Now)
	out.Decision = decision

	run := l.exec
	if run == nil {
		run = RealExec
	}
	write := l.write
	if write == nil {
		write = writeTextFile
	}
	capture := func(dir, name string, args ...string) (string, error) {
		out.Steps = append(out.Steps, renderStep(dir, name, args))
		if req.DryRun {
			return "", nil
		}
		return run(dir, name, args...)
	}
	step := func(dir, name string, args ...string) error {
		_, err := capture(dir, name, args...)
		return err
	}

	base := req.Base
	if base == "" {
		base = "refs/remotes/origin/main"
	}
	diffBase := req.DiffBase
	if diffBase == "" {
		diffBase = "origin/main"
	}

	// 1. sync fresh, then isolate.
	if err := step(req.Root, "git", "fetch", "origin"); err != nil {
		return out, err
	}
	cutFrom := base
	// A fresh branch name is new, so -b. The open scan branch is NOT: the pass that opened the PR
	// cut it, and `git worktree remove` deletes the worktree but not its branch, so a local branch
	// of that name is still there on the next tick and -b would refuse every coalesce in the window
	// ("a branch named … already exists"). -B resets it to the fetched remote head instead.
	branchFlag := "-b"
	if decision.Act() == CoalesceInto {
		// Re-cut from the open scan branch, with the remote head merged in first: never scan a
		// base that is behind the default branch.
		cutFrom = "origin/" + req.Open.Branch
		branchFlag = "-B"
	}
	// A coalesce re-cuts the OPEN carrier branch, and an earlier pass that failed after its commit
	// may have retained its scan worktree with that branch still checked out; `worktree add` would
	// then die on "already used by worktree" on every pass in the window. A retained scan worktree
	// that is clean and sits exactly at the remote carrier tip is the state `-B` would have
	// produced, so the pass carries on IN it. Anything else refuses and is left untouched. A reused
	// worktree is removed at the end of the pass like a fresh one, and `git worktree remove` takes
	// its gitignored files with it (the clean check sees untracked files, not ignored ones); the
	// skill's recovery step tells the operator to copy out anything kept there first.
	reused := ""
	if decision.Act() == CoalesceInto {
		held, err := retainedCarrierWorktree(capture, req)
		if err != nil {
			return out, err
		}
		reused = held
	}
	if reused != "" {
		req.Worktree = reused
		out.Worktree = reused
		out.Steps = append(out.Steps, "# reuse: "+req.Branch+" is checked out, clean, at the remote carrier tip in the retained scan worktree "+reused)
	} else if err := step(req.Root, "git", "worktree", "add", req.Worktree, branchFlag, req.Branch, cutFrom); err != nil {
		return out, err
	}
	if decision.Act() == CoalesceInto {
		if err := step(req.Worktree, "git", "merge", "--no-edit", base); err != nil {
			return out, err
		}
	}

	// 2. derive the delta. The scanner is wrapped, never re-implemented, and it refuses a shared
	//    checkout on its own account — this lane's guard is the earlier, cheaper one.
	//    The judgment log and the target name are handed over so the scan can publish each judged
	//    item's handoff (the scan stays the only placeholder writer). The target is the drain's
	//    resolved target repo and nothing broader: statusgen compares it with the checkout's own
	//    origin before it lets free text out.
	state, err := deskkit.StateDir()
	if err != nil {
		return out, deskkit.Unverifiable("scan-carrier lane: cannot resolve the desk state dir for the judgment log", err)
	}
	if err := step(req.Worktree, "statusgen", "--root", ".", "--scan-issues",
		"--judgments", filepath.Join(state, handoffRecordsFile), "--scan-target", repo); err != nil {
		return out, err
	}

	// 2b. put back what another open scan carrier already carries, so this carrier is its own
	//     delta and merges in any order (carriers.go). Untracked files are cleaned, tracked ones
	//     restored to the base this worktree was cut from — both inside the isolated worktree only.
	//
	//     The same read is what the members are credited from: a member is a placeholder exit only
	//     if the scan wrote its placeholder (written.go). A batch item always names its members; a
	//     request with neither members nor carried paths keeps the plain commit path.
	members := strings.Fields(req.Item.Payload["members"])
	if len(req.Carried) > 0 || len(members) > 0 {
		st, err := capture(req.Worktree, "git", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--", deskkit.ScanDir)
		if err != nil {
			return out, err
		}
		changed := parseStatusZ(st)
		if !req.DryRun && len(members) > 0 {
			credited, unwritten := creditMembers(members, changed)
			out.Unwritten = unwritten
			for m, p := range credited {
				if n, ok := req.Carried[p]; ok {
					if out.MemberArtifacts == nil {
						out.MemberArtifacts = map[string]string{}
					}
					out.MemberArtifacts[m] = fmt.Sprintf("%s#%d", repo, n)
				}
			}
			for _, m := range unwritten {
				out.Steps = append(out.Steps, "# unwritten: the scan wrote no placeholder for "+m+
					" — no placeholder exit is recorded for it; it is parked for a routing decision")
			}
		}
		var restore, clean []string
		by := map[int]bool{}
		first := 0
		for _, c := range changed {
			n, ok := carriedBy(req.Carried, c.path)
			if !ok {
				continue
			}
			by[n] = true
			if first == 0 || n < first {
				first = n
			}
			if c.untracked {
				clean = append(clean, c.path)
			} else {
				restore = append(restore, c.path)
			}
		}
		if len(restore) > 0 {
			if err := step(req.Worktree, "git", append([]string{"--literal-pathspecs", "checkout", "-q", "HEAD", "--"}, restore...)...); err != nil {
				return out, err
			}
		}
		if len(clean) > 0 {
			if err := step(req.Worktree, "git", append([]string{"--literal-pathspecs", "clean", "-f", "-q", "--"}, clean...)...); err != nil {
				return out, err
			}
		}
		excluded := len(restore) + len(clean)
		if len(req.Carried) > 0 {
			note := fmt.Sprintf("# exclude: %d path(s) already carried by open scan carrier(s) %s left out of this carrier",
				excluded, carriersNamed(by))
			if req.DryRun {
				note = fmt.Sprintf("# exclude: any of %d path(s) carried by other open scan carrier(s) are left out of this carrier",
					len(req.Carried))
			}
			out.Steps = append(out.Steps, note)
		}
		if !req.DryRun && excluded == len(changed) {
			// Nothing of this pass's own to commit — the scan wrote nothing, or everything it wrote
			// is already on an open carrier — so no commit and no PR. A member whose placeholder is
			// on another carrier names that carrier; an unwritten member has no artifact at all.
			if first > 0 {
				out.Artifact = fmt.Sprintf("%s#%d", repo, first)
			}
			if len(changed) == 0 {
				out.Steps = append(out.Steps, "# zero delta: the scan wrote nothing under "+deskkit.ScanDir+
					" — no commit and no carrier")
			}
			if err := removeScanWorktree(capture, step, req); err != nil {
				out.warn("cleanup: could not remove worktree " + req.Worktree + ": " + err.Error() +
					" — worktree retained for diagnosis; nothing was committed or published")
				releaseRetainedBranch(&out, step, req)
			}
			out.Steps = append(out.Steps, "# coalesce: "+string(decision)+" — "+why)
			return out, nil
		}
	}

	// 3. commit the delta, path-scoped: the run is not done until it is committed.
	if err := step(req.Worktree, "git", "add", deskkit.ScanDir); err != nil {
		return out, err
	}
	if err := step(req.Worktree, "git", "commit", "-m", "chore(intake): scan"); err != nil {
		return out, err
	}

	// 4. carry it. Push and title/body regeneration are ONE call — see PushAndRegenerate.
	//
	// The title and body are DERIVED from the branch's own diff on EVERY push, never hand-written
	// and never carried over from the previous push: the counts describe a diff that grows with
	// each coalesced commit.
	metaDir := dryRunMetaDir
	if !req.DryRun {
		d, err := newScanMetaDir()
		if err != nil {
			return out, deskkit.Unverifiable("scan-carrier lane: cannot create a private directory for the derived "+
				"title and body files", err)
		}
		metaDir = d
		out.metaDir = d
	}
	titleFile, bodyFile := scanMetaFiles(metaDir)
	var title string
	regenerate := func() error {
		t, err := capture(req.Worktree, "deskscanbody", "emit", "--base", diffBase, "--format", "title")
		if err != nil {
			return err
		}
		title = strings.TrimSpace(t)
		if req.DryRun && title == "" {
			title = derivedTitlePlaceholder
		}
		body, err := capture(req.Worktree, "deskscanbody", "emit", "--base", diffBase, "--format", "body")
		if err != nil {
			return err
		}
		if !req.DryRun {
			if err := write(titleFile, title+"\n"); err != nil {
				return err
			}
			if err := write(bodyFile, body); err != nil {
				return err
			}
		}
		// The gate half: it exits 5 when the stated counts disagree with the diff and 6 when it
		// cannot take the diff at all. A could-not-check is never a pass. It runs on the dry-run
		// path too — as a printed step — so the sequence an operator reviews is the sequence that
		// runs, gate included.
		return step(req.Worktree, "deskscanbody", "check", "--base", diffBase, "--text-file", titleFile)
	}

	switch decision.Act() {
	case CoalesceInto:
		out.Artifact = fmt.Sprintf("%s#%d", repo, req.Open.Number)
		err := PushAndRegenerate(
			func() error { return step(req.Worktree, "deskpr", "update") },
			func() error {
				if err := regenerate(); err != nil {
					return err
				}
				// The title/body refresh goes out through the sanctioned `deskpr edit` verb —
				// which edits the OPEN PR of the branch this worktree is on (in the coalesce
				// path that branch IS the open scan PR's branch, req.Branch == open.Branch, so
				// the edit lands on req.Open.Number), and carries the same secret-scan, public-
				// repo self-containment gate, rate limit and re-review notice every other desk
				// write does. It replaces the raw `gh pr edit` this lane used before the edit
				// verb existed, so the lane no longer reaches a forge through a CLI at all.
				return step(req.Worktree, "deskpr", "edit", "--title", title, "--body-file", bodyFile)
			})
		if err != nil {
			return out, err
		}
	default:
		out.Artifact = repo + " (new draft scan PR)"
		if err := regenerate(); err != nil {
			return out, err
		}
		if err := step(req.Worktree, "deskpr", "create", "--title", title, "--body-file", bodyFile); err != nil {
			return out, err
		}
	}

	// 5. put the isolated worktree back.
	//
	// The carrier is PUBLISHED by now: the create or the push-and-edit above succeeded. A failure
	// here is a cleanup failure, never a dispatch failure — returning it as an error once made the
	// exit ledger report "nothing landed" and the leak check name the item as un-exited while its
	// carrier PR sat open. So the artifact stands as the item's exit and the failure is reported
	// on its own line. The worktree is RETAINED for diagnosis: no --force, no other deletion.
	if err := removeScanWorktree(capture, step, req); err != nil {
		out.warn("cleanup: could not remove worktree " + req.Worktree + ": " + err.Error() +
			" — worktree retained for diagnosis; the carrier " + out.Artifact + " is published and stands as this item's exit")
		releaseRetainedBranch(&out, step, req)
	}

	out.Steps = append(out.Steps, "# coalesce: "+string(decision)+" — "+why)
	return out, nil
}

// removeScanWorktree is git's own removal, which refuses a tree that holds anything. It takes the word
// of the index for what is staged, though, and a program that stages a file can leave that wrong
// (gitcore.StagedPaths): so the entries are compared first. A tree that is not there is git's to judge.
func removeScanWorktree(capture func(dir, name string, args ...string) (string, error), step func(dir, name string, args ...string) error, req LaneRequest) error {
	if _, err := os.Lstat(filepath.Join(req.Worktree, ".git")); err == nil && !req.DryRun {
		repo, err := gitcore.Open(req.Worktree)
		if err != nil {
			return err
		}
		staged, err := repo.StagedPaths(func() (string, error) { return capture(req.Worktree, "git", "ls-files", "--stage", "-z") })
		if err != nil {
			return err
		}
		if len(staged) > 0 {
			return fmt.Errorf("%d path(s) are staged and not committed, %s first", len(staged), gitcore.ShownPath(staged[0]))
		}
	}
	return step(req.Root, "git", "worktree", "remove", req.Worktree)
}

// releaseRetainedBranch detaches the HEAD of a worktree the cleanup could not remove, so the carrier
// branch is no longer checked out there. Without it the retained worktree still holds the branch,
// and the next pass inside the coalesce window cannot re-cut it ("already used by worktree"): the
// retry would fail before it published, and the item would leak on every tick until a human
// removed the worktree. Detaching moves nothing on disk — HEAD stays on the same commit, and every
// untracked or modified file stays where it is for diagnosis.
//
// The git dir is named EXPLICITLY (the worktree's own .git file) rather than found by walking up
// from the worktree path: if the path is not a worktree at all, the walk could land in an
// enclosing repository and detach that one. An explicit git dir that does not exist simply fails.
func releaseRetainedBranch(out *LaneOutcome, step func(dir, name string, args ...string) error, req LaneRequest) {
	wt := filepath.Clean(req.Worktree)
	if err := step(req.Root, "git", "--git-dir="+filepath.Join(wt, ".git"), "--work-tree="+wt, "checkout", "--detach"); err != nil {
		out.warn("cleanup: could not detach the retained worktree " + wt + ": " + err.Error() +
			" — it still has " + req.Branch + " checked out, so a later pass cannot coalesce onto that branch until the worktree is removed")
	}
}

// ---------------------------------------------------------------------------
// the issue-filing lane
// ---------------------------------------------------------------------------

// issueFilingLane files an issue through the sanctioned filing verb, which dedupes first and stamps
// the raising loop. Omitting that stamp is NOT neutral: the issue lands with unknown provenance,
// which is the absence of an answer and never "a human raised it".
type issueFilingLane struct{ exec Exec }

func (l issueFilingLane) Name() LaneName { return LaneIssueFiling }

func (l issueFilingLane) Execute(req LaneRequest) (LaneOutcome, error) {
	out := LaneOutcome{Lane: LaneIssueFiling}

	repo := strings.TrimSpace(req.Item.Payload["repo"])
	if repo == "" {
		return out, deskkit.Refused("issue-filing lane: the item carries no target repo")
	}
	if !deskkit.IsAllowedRepo(repo) {
		return out, deskkit.Refused("issue-filing lane: " + repo + " is outside the configured write boundary")
	}
	exit := Exit(req.Item.Payload["exit"])
	if !exit.Filed() {
		return out, deskkit.Refused("issue-filing lane: " + string(exit) + " is not an exit this lane files; " +
			"the filed exits are " + strings.Join(filedExitNames(), ", "))
	}
	title := strings.TrimSpace(req.Item.Payload["title"])
	bodyFile := strings.TrimSpace(req.Item.Payload["body-file"])
	if title == "" || bodyFile == "" {
		return out, deskkit.Refused("issue-filing lane: a filed exit needs both a title and a body file")
	}

	run := l.exec
	if run == nil {
		run = RealExec
	}
	args := []string{"new", "--repo", repo, "--title", title, "--body-file", bodyFile, "--raised-by", raisedByRole}
	for _, lbl := range exit.Labels() {
		args = append(args, "--label", lbl)
	}
	out.Steps = append(out.Steps, renderStep(req.Root, "deskfile", args))
	if !req.DryRun {
		if _, err := run(req.Root, "deskfile", args...); err != nil {
			return out, err
		}
	}
	out.Exit = exit
	out.Artifact = repo
	return out, nil
}

// raisedByRole is this loop's role in the roster's role bindings — the same binding its App token is
// minted against. The filing verb refuses (exit 5) any role the roster does not bind and prints the
// bound set, so this is a declared value rather than a name spelled after the skill.
const raisedByRole = "issue-loop"

// ---------------------------------------------------------------------------
// the routing lane (judgment — emitted, never executed)
// ---------------------------------------------------------------------------

type routingLane struct{}

func (routingLane) Name() LaneName { return LaneRouting }

// Execute EMITS. It runs no command and makes no write: the item is handed to a model tier with the
// five exits named, and the drain waits for the structured result. Computing this here is exactly
// the mistake the tier split exists to prevent.
func (routingLane) Execute(req LaneRequest) (LaneOutcome, error) {
	return LaneOutcome{
		Lane: LaneRouting,
		Exit: ExitUnrouted,
		Steps: []string{
			"# JUDGMENT — not computed here. Route " + req.Item.ID + " to exactly one tracked exit: " +
				strings.Join(exitNames(), " · "),
			"# The ownership test (was this monitor-fired or human-directed?) and the exit choice are " +
				"the model tier's call; this loop supplies the queue, the trust verdict and the ledger.",
		},
	}, nil
}

// ---------------------------------------------------------------------------
// isolation guard
// ---------------------------------------------------------------------------

// assertIsolatedScanRoot refuses a scan worktree that is not genuinely isolated: an empty or
// relative path (a failed worktree creation would otherwise leak the current directory into every
// step that follows), and — the real defect — a worktree nested INSIDE the checkout being scanned,
// which is the shared-checkout scan wearing a different name.
func assertIsolatedScanRoot(root, worktree string) error {
	if strings.TrimSpace(worktree) == "" {
		return deskkit.Refused("scan-carrier lane: no scan worktree path — refusing to run in the current directory")
	}
	if !filepath.IsAbs(worktree) {
		return deskkit.Refused("scan-carrier lane: the scan worktree path must be ABSOLUTE (" + worktree +
			"); a relative path resolves against whatever directory the step happens to run in")
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return deskkit.Unverifiable("scan-carrier lane: cannot resolve the target checkout "+root, err)
	}
	absWT := filepath.Clean(worktree)
	if absWT == absRoot {
		return deskkit.Refused("scan-carrier lane: the scan worktree IS the target checkout — " +
			"the scan runs in its own linked worktree, never rooted at a shared checkout")
	}
	if strings.HasPrefix(absWT, absRoot+string(filepath.Separator)) {
		return deskkit.Refused("scan-carrier lane: the scan worktree " + absWT + " is nested inside the target checkout " +
			absRoot + " — that is a shared-checkout scan under another name")
	}
	return nil
}

func renderStep(dir, name string, args []string) string {
	return "(" + dir + ") " + name + " " + strings.Join(args, " ")
}

// The derived title and body files live in a PRIVATE directory the carry creates for itself
// (newScanMetaDir), never inside the worktree and never beside it:
//
//   - a file the lane writes INSIDE the worktree is untracked there, and `git worktree remove`
//     refuses a worktree holding untracked files — every carry then ended in a dispatch error with
//     the worktree left behind. The worktree holds only what the scan derives and commits;
//   - a file BESIDE the worktree sits in the worktree's parent, which is the shared, world-writable
//     tmp base under the sanctioned prefix. Its name is predictable from the worktree's, so another
//     local account could plant a symlink or a file of its own there before the lane writes, and
//     redirect the write or swap the title and body between the write and the reads that check and
//     publish them (#6282 review). A fresh 0700 directory from os.MkdirTemp has an unpredictable
//     name that only this user can enter, so nobody else can place anything at the paths inside it;
//   - a fixed shared path would let two parallel scans clobber each other; a per-carry directory
//     cannot collide.
const (
	scanTitleName = "title"
	scanBodyName  = "body"
	// scanMetaDirPattern is the os.MkdirTemp pattern of the private metadata directory.
	scanMetaDirPattern = "scanloop-meta-"
	// dryRunMetaDir stands in for the private directory on the dry-run path, which creates none.
	dryRunMetaDir = "<private scan metadata dir>"
	// derivedTitlePlaceholder stands in for the real title on the dry-run path, where no derivation
	// verb actually ran. It is deliberately not a plausible title: a dry-run step an operator could
	// mistake for the real one is worse than an obviously synthetic one.
	derivedTitlePlaceholder = "<derived from the branch diff at run time>"
)

// newScanMetaDir creates the carry's private metadata directory: a fresh, randomly named
// directory under the user's temp directory, created exclusively with mode 0700.
func newScanMetaDir() (string, error) {
	return os.MkdirTemp("", scanMetaDirPattern)
}

// scanMetaFiles returns the title and body file paths inside the carry's private metadata dir.
func scanMetaFiles(dir string) (title, body string) {
	return filepath.Join(dir, scanTitleName), filepath.Join(dir, scanBodyName)
}

func writeTextFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o600)
}

// handoffCompanionSuffix is the suffix of a published handoff companion, which lives beside its
// placeholder (`<stem>.md`) and is written by the same scan pass.
const handoffCompanionSuffix = ".handoff.json"

// carriedBy reports which open scan carrier carries path, if any. A published handoff companion
// travels with its placeholder: when another carrier carries `<stem>.md`, `<stem>.handoff.json` is
// theirs too. Splitting the pair would commit a companion with no pointer to it, which the
// next scan reads as a judgment a reactivation already spent, and never publishes.
func carriedBy(carried map[string]int, path string) (int, bool) {
	if n, ok := carried[path]; ok {
		return n, true
	}
	if stem, ok := strings.CutSuffix(path, handoffCompanionSuffix); ok {
		n, ok := carried[stem+".md"]
		return n, ok
	}
	return 0, false
}
