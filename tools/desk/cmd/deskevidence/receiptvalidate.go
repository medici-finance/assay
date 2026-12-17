package main

// receiptvalidate.go — #882 Task step 3's receipt validation: three recurring
// verify-wake-v1 receipt defects reviewers kept bouncing Evidence PRs for (medici-finance/assay
// issue #882 comment, 2026-09-27), now refused at the writer instead of caught per-PR in review.
//
//   - (a) `inputs` must name every declared deliverable the brief's `## Context` `files:` block
//     lists, read from the brief AT THE RECORD's sha (never the working tree).
//   - (b) `blocker_ref` must be an actual reference (#<N>, <owner>/<repo>#<N>, or a forge
//     issue/PR/run URL) that the configured forge can read — never free text.
//   - (c) the receipt's own `file:<brief-path>` hash must equal the brief AS IT LANDS on the
//     target branch (which already carries this landing's own Evidence append), read from the
//     forge — never the pre-Evidence copy the receipt might have hashed at wake-evaluation time.
//
// Only a record carrying `wake_schema:verify-wake-v1` is validated; a legacy-shape
// verified/verify-fail record (no wake_schema) is untouched, as today.

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// validateReceipt runs all three checks in order for a verify-wake-v1 record. root is the local
// checkout (--root, or "." — the SAME tree the statusgen PROBLEM-diff guard already lints)
// used ONLY to resolve the brief's own repo-relative path and to read it at the record's OWN sha
// (a git-local, offline read: the record's sha is already-landed history, unlike (c)'s branch-tip
// read, which must go through the forge). fg/fr/branch are used for the forge reads (b) and (c)
// need.
func validateReceipt(root string, fg deskkit.Forge, fr deskkit.ForgeRepo, branch, repoSlug string, wr deskkit.WakeReceipt) error {
	defaultOwner, defaultName := fr.Owner, fr.Name
	if wr.Repo != "" {
		if o, n, ok := splitRepo(wr.Repo); ok {
			defaultOwner, defaultName = o, n
		}
	}
	if err := validateReceiptInputsCoverDeliverables(root, wr); err != nil {
		return err
	}
	if err := validateReceiptBlockerRef(fg, defaultOwner, defaultName, wr.BlockerRef); err != nil {
		return err
	}
	if err := validateReceiptBriefHashAsLanded(fg, fr, branch, root, wr); err != nil {
		return err
	}
	return nil
}

// --- (a) inputs coverage ------------------------------------------------------------------

// parseDeclaredFiles is deskkit.BriefDeclaredFiles: the writer (BuildOutcomeRecord) derives a
// receipt's inputs from the same parse this check (a) holds it to, so the two cannot drift.
func parseDeclaredFiles(content string) ([]string, error) { return deskkit.BriefDeclaredFiles(content) }

// localBriefPath resolves a brief key to its repo-relative file path via the SAME glob
// convention verifyloop's resolveBrief uses (docs/streams/<stream>/brief-<NN>-*.md) against the
// LOCAL checkout at root. This is a naming-convention lookup only — it never assumes the file's
// CONTENT at that path is current; (a) reads the content at the record's own sha via git, (c)
// reads it on the target branch via the forge.
func localBriefPath(root, stream, num string) (string, error) {
	pattern := filepath.Join(root, "docs", "streams", stream, "brief-"+num+"-*.md")
	matches, _ := filepath.Glob(pattern)
	if len(matches) == 0 {
		return "", fmt.Errorf("brief file not found: %s", pattern)
	}
	rel, err := filepath.Rel(root, matches[0])
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

// gitShowAt reads a repo-relative path at a git ref from the LOCAL checkout at root — an
// offline, git-plumbing read (no forge call) of already-landed history. Used only for (a): the
// record's own sha is necessarily already in the past, so the local checkout (which every
// verify-desk invocation of deskevidence runs from) already carries it.
func gitShowAt(root, sha, relPath string) ([]byte, error) {
	cmd := outcomeGit(root, "show", sha+":"+relPath)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%v: %s", err, strings.TrimSpace(errb.String()))
	}
	return out.Bytes(), nil
}

// Coverage shares the writer's declaration expansion and requires every file,
// not one arbitrary member of a declared directory. Observation binding separately
// checks the exact file hashes and scope keys against the admitted Source.
func validateReceiptInputsCoverDeliverables(root string, wr deskkit.WakeReceipt) error {
	stream, num, kerr := deskkit.SplitBriefKey(wr.Brief)
	if kerr != nil {
		return deskkit.Refused("refused: receipt brief key " + wr.Brief + " is invalid: " + kerr.Error())
	}
	sha := strings.TrimSpace(wr.SHA)
	if sha == "" {
		return deskkit.Unverifiable("receipt for "+wr.Brief+" carries no sha to read its declared deliverables at", nil)
	}
	briefPath, perr := localBriefPath(root, stream, num)
	if perr != nil {
		return deskkit.Unverifiable("cannot resolve the brief file for "+wr.Brief+" under "+root+": "+perr.Error(), perr)
	}
	content, gerr := gitShowAt(root, sha, briefPath)
	if gerr != nil {
		return deskkit.Unverifiable("cannot read "+briefPath+" at "+sha+" (the record's own sha): "+gerr.Error(), gerr)
	}
	declared, err := parseDeclaredFiles(string(content))
	if err != nil {
		return err
	}
	tree, err := newGitOutcomeTree(root, sha)
	if err != nil {
		return err
	}
	local, siblings := deskkit.SplitSiblingDeclarations(declared)
	scope, err := deskkit.ResolveDeclaredScope(local, tree)
	if err != nil {
		return err
	}
	// A file is covered by its own file:<path> key or by its declared directory's
	// file:<dir>/ key (#4865); one member's key never covers the directory.
	if missing := scope.Uncovered(wr.Inputs); len(missing) > 0 {
		return deskkit.Refused("refused: receipt inputs omits declared deliverable file:" + missing[0] +
			" for " + wr.Brief + " (declared in ## Context files: at " + sha + ")")
	}
	// Not dead code: on this validator path this is the only check that binds
	// a ../<sibling>/ declaration (TestSiblingCoverageValidator). In the full
	// landing flow the writer re-derivation in deskkit.BuildOutcomeRecord also
	// refuses an unbound sibling, earlier.
	return deskkit.CheckSiblingCoverage(siblings, wr.Inputs)
}

// --- (b) blocker_ref must be an actual reference ------------------------------------------

// validateReceiptBlockerRef is check (b): blocker_ref must match #<N>, <owner>/<repo>#<N>, or a
// forge URL to an issue/PR/run — parsed into owner/repo/number, NEVER fetched as a URL — and the
// writer then reads that issue/PR/run through the configured forge API. A well-formed reference
// the forge does not have is refused; a read that fails for any other reason is could-not-check.
func validateReceiptBlockerRef(fg deskkit.Forge, defaultOwner, defaultName, raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return deskkit.Refused("refused: receipt blocker_ref is empty — must be #<N>, <owner>/<repo>#<N>, or a forge issue/PR/run URL")
	}

	ref, perr := deskkit.ParseBlockerRef(raw, defaultOwner, defaultName)
	if perr != nil {
		return perr
	}
	kind, number, runID := ref.Kind, ref.Number, ref.RunID
	repo := ref.Repo()
	var lerr error
	switch kind {
	case "run":
		_, lerr = fg.RunStatus(repo, deskkit.RunRef{ID: runID})
	case "change":
		_, lerr = fg.GetIssueTyped(repo, number, deskkit.TargetChange)
	case "issue":
		// An /issues/ URL states its kind; on GitLab issue #N and merge request !N coexist and
		// the bare resolver refuses such a number, so the read is typed (#6264).
		_, lerr = fg.GetIssueTyped(repo, number, deskkit.TargetIssue)
	default: // "numbered" (#N names no kind) reads via the bare resolver, which may refuse
		_, lerr = fg.GetIssue(repo, number)
	}
	if lerr == nil {
		return nil
	}
	if deskkit.IsForgeNotFound(lerr) {
		return deskkit.Refused("refused: receipt blocker_ref " + raw + " does not exist on the forge")
	}
	return deskkit.Unverifiable("could not verify receipt blocker_ref "+raw, lerr)
}

// --- (c) the brief's file: revision must be the brief AS IT LANDS -------------------------

// validateReceiptBriefHashAsLanded is check (c): the receipt's own `file:<brief-path>` input
// must equal the SHA-256 of the brief as it stands on the TARGET BRANCH right now — the copy
// this very landing's own Evidence append already lands ahead of the outcome record (Task step
// 3: the outcome record is always the LAST write of a landing) — read from the forge, never the
// local checkout (which may not have fetched the latest branch tip).
func validateReceiptBriefHashAsLanded(fg deskkit.Forge, fr deskkit.ForgeRepo, branch, root string, wr deskkit.WakeReceipt) error {
	stream, num, kerr := deskkit.SplitBriefKey(wr.Brief)
	if kerr != nil {
		return deskkit.Refused("refused: receipt brief key " + wr.Brief + " is invalid: " + kerr.Error())
	}
	briefPath, perr := localBriefPath(root, stream, num)
	if perr != nil {
		return deskkit.Unverifiable("cannot resolve the brief file for "+wr.Brief+" under "+root+": "+perr.Error(), perr)
	}
	key := "file:" + briefPath
	wantHash, ok := wr.Inputs[key]
	if !ok {
		return deskkit.Refused("refused: receipt inputs has no " + key + " to compare against the brief as it lands on " + branch)
	}
	cur, rerr := fg.ReadFile(fr, deskkit.ReadFileInput{File: briefPath, Ref: branch})
	if rerr != nil {
		return deskkit.Unverifiable("cannot read "+briefPath+" on "+branch+" to check the receipt's brief revision", rerr)
	}
	if kerr := plainFileRead(cur, fr, briefPath, branch, "the receipt's brief revision", true); kerr != nil {
		return kerr
	}
	gotHash := deskkit.Sha256Hex(cur.Content)
	if !strings.EqualFold(strings.TrimSpace(wantHash), gotHash) {
		return deskkit.Refused(fmt.Sprintf(
			"refused: receipt %s does not match %s AS IT LANDS on %s (receipt=%s, landed=%s) — the brief's "+
				"file: revision must be hashed AFTER this landing's own Evidence append; re-issue the record",
			key, briefPath, branch, wantHash, gotHash))
	}
	// The Evidence-free brief: digest, when carried, must describe the same landed brief.
	if want, ok := wr.Inputs[deskkit.InputKeyBriefPrefix+briefPath]; ok {
		if got := deskkit.BriefInputDigest(cur.Content); !strings.EqualFold(strings.TrimSpace(want), got) {
			return deskkit.Refused(fmt.Sprintf(
				"refused: receipt %s%s does not match %s AS IT LANDS on %s (receipt=%s, landed=%s) — re-issue the record",
				deskkit.InputKeyBriefPrefix, briefPath, briefPath, branch, want, got))
		}
	}
	return nil
}

func outcomeGit(root string, args ...string) *exec.Cmd {
	cmd := exec.Command("git", append([]string{"--no-replace-objects", "-C", root}, args...)...)
	cmd.Env = deskkit.VerifierReadEnv()
	return cmd
}
