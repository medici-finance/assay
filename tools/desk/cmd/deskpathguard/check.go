package main

// check.go — `deskpathguard check`'s CLI wiring: read the PR, run Evaluate (protected.go),
// apply the label when it fails. The forge-facing shape (session-role mint, AllowWrite
// budget, ApplyLabels) follows the desklabel precedent verbatim.

import (
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const toolName = "deskpathguard"

// roleFn resolves the App role this session acts under (DESK_LOOP → role). Production
// binds it to sessionRole; a test substitutes a fixed role. There is no --as flag and no
// worker default: a claimed role is not a fact, a minted one is.
var roleFn = sessionRole

func sessionRole() (string, error) {
	role, _, err := deskkit.SessionTokenRole(toolName)
	if err != nil {
		return "", deskkit.Refused(
			"refused: deskpathguard could not resolve which App role this session acts under (" + err.Error() +
				") — run inside a booted desk window (DESK_LOOP set) whose role the roster binds to an App.")
	}
	return role, nil
}

type checkRequest struct {
	repo   string
	number int
	dryRun bool
	// kind is "" (untyped GetIssue, unchanged) or deskkit.TargetChange (--kind mr, #5032).
	kind deskkit.TargetKind
}

func parseCheckArgs(args []string) (checkRequest, error) {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dryRun := fs.Bool("dry-run", false, "resolve the verdict and print it, but never write the label")
	kindFlag := fs.String("kind", "", "force the object kind for <number>: mr (pr is accepted as an alias of mr) — matters when GitLab's separate issue/MR sequences both have a match at this number; default resolves automatically. issue is refused: an issue has no diff to check")
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return checkRequest{}, deskkit.Refused("check: " + err.Error())
		}
		args = fs.Args()
		if len(args) == 0 {
			break
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
	if len(pos) != 2 {
		return checkRequest{}, deskkit.Refused(fmt.Sprintf(
			"check: want exactly two positionals <owner/repo> <number>, got %d", len(pos)))
	}
	req := checkRequest{repo: strings.TrimSpace(pos[0]), dryRun: *dryRun}
	owner, name, ok := strings.Cut(req.repo, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return checkRequest{}, deskkit.Refused(fmt.Sprintf("check: repo %q is not <owner/repo>", deskkit.StripControl(req.repo)))
	}
	numText := strings.TrimLeft(strings.TrimSpace(pos[1]), "#!")
	n, err := strconv.Atoi(numText)
	if err != nil || n <= 0 {
		return checkRequest{}, deskkit.Refused(fmt.Sprintf("check: number %q is not a positive integer", deskkit.StripControl(pos[1])))
	}
	req.number = n
	if *kindFlag != "" {
		kind, kerr := deskkit.ParseTargetKind(*kindFlag)
		if kerr != nil {
			return checkRequest{}, kerr
		}
		if kind == deskkit.TargetIssue {
			return checkRequest{}, deskkit.Refused("refused: --kind issue: an issue has no diff — " +
				"check evaluates a pull/merge request's protected-path touch (use --kind mr)")
		}
		req.kind = kind
	}
	return req, nil
}

// requireRepo enforces the allowed-repo set. This tool introduces no repo list of its own:
// the roster is the single declared source.
func requireRepo(repo string) error {
	if !deskkit.IsAllowedRepo(repo) {
		return deskkit.Refused(fmt.Sprintf("repo %q is outside the desk-tools repo set", deskkit.StripControl(repo)))
	}
	return nil
}

// readCheckTarget is check's one author/labels read. Untyped it is GetIssue — which on a
// GitLab number carrying both an issue and a merge request refuses could-not-check — and
// with --kind mr it is GetIssueTyped(TargetChange), which reads the merge request only and
// never the issue at that number. Every other read and the label write already address the
// change.
func readCheckTarget(fg deskkit.Forge, fr deskkit.ForgeRepo, req checkRequest) (*deskkit.Issue, error) {
	if req.kind == "" {
		return fg.GetIssue(fr, req.number)
	}
	return fg.GetIssueTyped(fr, req.number, req.kind)
}

func cmdCheck(args []string, out io.Writer) error {
	req, err := parseCheckArgs(args)
	if err != nil {
		return err
	}
	if err := requireRepo(req.repo); err != nil {
		return err
	}

	role, err := roleFn()
	if err != nil {
		return err
	}
	mintedRole = role

	fg, fr, ferr := forgeForFn(req.repo)
	if ferr != nil {
		return ferr
	}

	iss, ierr := readCheckTarget(fg, fr, req)
	if ierr != nil {
		return deskkit.Unverifiable(fmt.Sprintf(
			"could-not-check: cannot read %s#%d before evaluating its protected-path touch", req.repo, req.number), ierr)
	}

	// The file list and diff are read by change number. Spend one metadata
	// read before either call so an ambiguous comparison can check that
	// both revisions stayed stable. Clear and exempt cases need no recheck.
	before, count := readRevisions(fg, fr, req.number)
	changed, cerr := fg.ListChangedFiles(fr, req.number)
	var diffText, unread string
	perFile := false
	if cerr == nil && slices.ContainsFunc(changed, func(f deskkit.ChangedFile) bool {
		return isBriefPath(f.Filename) || isBriefPath(f.PreviousFilename)
	}) {
		diffText, cerr = fg.ChangeDiff(fr, req.number)
		// Only the forge's "too large" allows the second way: the list just read has each
		// file's patch. A brief without one leaves the change unread.
		if deskkit.IsForgeDiffTooLarge(cerr) {
			if missing := briefsWithoutPatch(changed); len(missing) > 0 {
				unread = fmt.Sprintf("the forge refuses the whole diff as too large (%v) and lists no patch for %s",
					cerr, deskkit.StripControl(strings.Join(missing, ", ")))
			} else {
				perFile, cerr = true, nil
			}
		}
	}
	var entries []FileEntry
	var pending, untouched []pendingBrief
	if cerr == nil {
		for _, f := range changed {
			// A brief moved out of the tree loses its entire table, even
			// when the rename has no edited lines. Match either name once.
			touched := isBriefPath(f.PreviousFilename) && !isBriefPath(f.Filename)
			if isBriefPath(f.Filename) {
				if perFile {
					diffText = patchDiff(f)
				}
				impact := verifyDiff(diffText, f.Filename, f.PreviousFilename)
				brief := pendingBrief{len(entries), f.Filename, f.PreviousFilename}
				switch impact {
				case verifyUnclear:
					pending = append(pending, brief)
				case verifyUntouched:
					untouched = append(untouched, brief)
				}
				touched = impact != verifyUntouched
			}
			for i, path := range []string{f.Filename, f.PreviousFilename} {
				if path == "" || (i == 1 && path == f.Filename) {
					continue
				}
				entries = append(entries, FileEntry{
					Path:                 path,
					VerifySectionTouched: isBriefPath(path) && touched,
				})
			}
		}
	}

	cfg := deskkit.EffectiveConfig()
	desk, _ := cfg.RoleBotIdentity("desk")
	verifier, _ := cfg.RoleBotIdentity("verifier")

	input := EvalInput{
		AuthorLogin:    iss.Author.Login,
		DeskLogins:     desk.AcceptedLogins(),
		VerifierLogins: verifier.AcceptedLogins(),
		ExistingLabels: iss.Labels,
		Files:          entries,
		DiffReadable:   cerr == nil,
		Unread:         unread,
		Partial:        len(changed) != count, // GitHub stops at 3000 files without saying so
	}
	// Assume uncertain files require review first. Exempt changes need no table reads.
	mark := func(b pendingBrief, touched bool) {
		entries[b.first].VerifySectionTouched = touched
		if b.previous != "" && b.previous != b.path && isBriefPath(b.previous) {
			entries[b.first+1].VerifySectionTouched = touched
		}
	}
	for _, b := range untouched {
		mark(b, true)
	}
	res := Evaluate(input)
	if res.Label && len(untouched) > 0 {
		for _, b := range untouched {
			if typedChecks(fg, fr, b.path, before.head) {
				pending = append(pending, b)
			} else {
				mark(b, false)
			}
		}
		res = Evaluate(input)
	}
	var outcomes []string
	if res.Label && len(pending) > 0 {
		outcomes = resolveBriefs(fg, fr, req.number, before, entries, pending)
		res = Evaluate(input)
	}

	fmt.Fprintf(out, "deskpathguard: %s#%d state=%s reason=%q\n", req.repo, req.number, res.State, res.Reason)
	for _, o := range outcomes {
		_, _ = fmt.Fprintln(out, o) // A diagnostic write must never prevent applying the label.
	}

	if res.State == stateCouldNotCheck {
		return deskkit.Unverifiable(fmt.Sprintf(
			"could-not-check: %s#%d — %s", req.repo, req.number, res.Reason), nil)
	}

	if !res.Label {
		fmt.Fprintln(out, "label: none")
		return nil
	}

	fmt.Fprintf(out, "label: %s\n", wroteToTheTestLabel)
	fmt.Fprintln(out, gateForcedLine)

	if req.dryRun {
		fmt.Fprintf(out, "dry-run: would apply %q to %s#%d and force gate: human\n", wroteToTheTestLabel, req.repo, req.number)
		return nil
	}

	if err := deskkit.AllowWrite(toolName, req.repo, req.number); err != nil {
		return err
	}
	change := deskkit.LabelChange{Target: deskkit.TargetChange, Add: []deskkit.LabelSpec{{Name: wroteToTheTestLabel}}}
	if _, werr := fg.ApplyLabels(fr, req.number, change); werr != nil {
		if deskkit.ExitCodeOf(werr) == deskkit.ExitRefused {
			return werr
		}
		return deskkit.Unverifiable(fmt.Sprintf("cannot apply %q to %s#%d", wroteToTheTestLabel, req.repo, req.number), werr)
	}
	fmt.Fprintf(out, "applied: %s on %s#%d\n", wroteToTheTestLabel, req.repo, req.number)
	return nil
}
