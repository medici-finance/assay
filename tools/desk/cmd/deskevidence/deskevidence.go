package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/readercaps"
	capstree "github.com/medici-finance/assay/statusgen/readercaps/tree"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const (
	toolName = "deskevidence"
	maxBytes = 256 * 1024 // bound on a single outcome record

	// maxEvidenceFileBytes bounds the --evidence-file a landing commits: a brief file that
	// accumulates one Evidence pass after another. Large briefs reached 262144 bytes and
	// completed verifications (one a clean PASS) could not land (#6861). The bound is 1 MiB,
	// the largest file the forge Contents API returns inline, so the landing can still read
	// the branch copy it replaces. Witness bytes are never trimmed to fit.
	maxEvidenceFileBytes = 1024 * 1024
)

// legacySidecarGlob names the RETIRED shared verify-outcomes log and any rotation shard of it,
// directly under docs/streams/ (#882). #1338's raised write-size override for this log, and its
// naming constant, are RETIRED with it: the class guard below now refuses writing this shape at
// all, so no write ever reaches a size check against it, and a single per-file outcome record is
// nowhere near the general maxBytes cap that now applies uniformly. The glob is kept, under this
// fresh name, ONLY so isVerifyOutcomesSidecar below still recognises the shape for the
// verified-outcome closure gates (guardVerifiedOutcomes, gateVerifiedSidecarLanding) if it is
// ever addressed directly.
const legacySidecarGlob = "verify-outcomes*.jsonl"

// isVerifyOutcomesSidecar reports whether repoPath names a verify-outcome record: the
// #882 per-file layout (docs/streams/verify-outcomes/<stream>/<file>.json) or the
// retired shared log/rotation shard directly under docs/streams/. The verified-outcome closure
// gates (guardVerifiedOutcomes, gateVerifiedSidecarLanding) key on this to decide whether a
// landing carries a verify-outcome row to check — not a same-named file nested one level deeper
// in a stream subdirectory, which is a different, unrelated artifact.
func isVerifyOutcomesSidecar(repoPath string) bool {
	cleaned := path.Clean(repoPath)
	dir := path.Dir(cleaned)
	if dir == "docs/streams" {
		matched, err := path.Match(legacySidecarGlob, path.Base(cleaned))
		return err == nil && matched
	}
	return path.Dir(dir) == deskkit.OutcomeRecordsDir && strings.HasSuffix(cleaned, ".json")
}

// refuseAppendedOutcomesLog is the #882 class guard: deskevidence never writes to
// a shared appended docs/streams/*.jsonl log again — not verify-outcomes.jsonl (retired to the
// per-file layout below), and not any sibling log a future sink might try to append to (the
// repair-obligation projection included). A record that concurrent PRs each add, stored as lines
// appended to ONE shared file, is exactly the shape whose server-side merge (the forge applies no
// merge driver) conflicts every sibling PR that touches it concurrently; this refuses the class
// at its one write chokepoint rather than one log at a time.
func refuseAppendedOutcomesLog(targetRepoPath string) error {
	cleaned := path.Clean(targetRepoPath)
	if path.Dir(cleaned) == "docs/streams" && strings.HasSuffix(cleaned, ".jsonl") {
		return deskkit.Refused("refused: " + targetRepoPath +
			" is a shared appended docs/streams/*.jsonl log — #882 retired that class " +
			"(concurrent writers must not reopen it); verify outcomes now land one file per record under " +
			deskkit.OutcomeRecordsDir + "/, via --outcome-record")
	}
	return nil
}

// refuseRecordByEvidenceFile keeps the verify-outcome records directory for --outcome-record
// (#9565). That route checks a record's shape, completeness, binding and redaction and derives
// its name; this one commits bytes as given, so every rule added there was missing here. The
// whole directory is refused, not only paths shaped like a record.
func refuseRecordByEvidenceFile(targetRepoPath string) error {
	// Both spellings: admission reads a backslash as a separator, the forge as a name byte.
	under := func(p string) bool { return strings.HasPrefix(p, deskkit.OutcomeRecordsDir+"/") }
	if under(path.Clean(targetRepoPath)) || under(deskkit.CleanRepoPath(targetRepoPath)) {
		return deskkit.Refused("refused: " + targetRepoPath + " is under " + deskkit.OutcomeRecordsDir +
			"/, which --evidence-file does not write — land a verify-outcome record with --outcome-record <local-file>, " +
			"which checks the record and derives its path")
	}
	return nil
}

// isAttestedBrief reports whether target is a brief: by its file name, or by being the one
// the run's receipt binds. Both paths are cleaned as CheckEvidenceTarget cleans them.
func isAttestedBrief(target string, receipt deskkit.VerifierReceipt) bool {
	clean := deskkit.CleanRepoPath(target)
	return isBriefFile(clean) || clean == deskkit.CleanRepoPath(receipt.Binding.Brief)
}

// refuseStaleBrief refuses a whole-file landing of a brief whose text outside ## Evidence is not
// the target branch's (#9565). CheckEvidenceContent compares with the brief the run was admitted
// on, so a run admitted before the brief was edited passes it while putting the old text back.
func refuseStaleBrief(targetRepoPath string, receipt deskkit.VerifierReceipt, remote, commit []byte) error {
	if !isAttestedBrief(targetRepoPath, receipt) || deskkit.SameOutsideEvidence(remote, commit) {
		return nil
	}
	return deskkit.Refused("refused: the local copy of " + targetRepoPath + " differs from the target branch's outside ## Evidence, " +
		"so landing the whole file would overwrite that text — land only the new rows with --brief-path " + targetRepoPath +
		" --evidence-file <fragment>; if the brief changed after this run was admitted, the run needs a new admission")
}

// refuseDroppedLines refuses a whole-file landing that would remove what the branch holds
// (#9677): for a brief, any line under ## Evidence, which the outside-Evidence comparison
// above never sees; for a stream README without the briefs-table markers, which has no
// row-scoped rebase, any line at all save the line of a row named with --row.
func refuseDroppedLines(target string, receipt deskkit.VerifierReceipt, remote, commit []byte, rows []string) error {
	switch {
	case isAttestedBrief(target, receipt):
		n, first := droppedLines(deskkit.EvidenceLines(remote), deskkit.EvidenceLines(commit), nil)
		if n == 0 {
			return nil
		}
		return deskkit.Refused(fmt.Sprintf("refused: the local copy of %s lacks %d line(s) the target branch holds under ## Evidence "+
			"(first: line %d of the branch's copy), and Evidence is append-only — land only the new rows with --brief-path %s "+
			"--evidence-file <fragment>; pass --allow-shrink only if removing them is intended", target, n, first, target))
	case path.Base(deskkit.CleanRepoPath(target)) == "README.md" && !hasTableMarkers(remote):
		n, first := droppedLines(strings.Split(string(remote), "\n"), strings.Split(string(commit), "\n"), rows)
		if n == 0 {
			return nil
		}
		return deskkit.Refused(fmt.Sprintf("refused: the local copy of %s lacks %d line(s) the target branch holds "+
			"(first: line %d of the branch's copy) and there is no briefs table to rebase onto — start again from the branch's copy; "+
			"--row <first cell> permits an edit of that row's table line, --allow-shrink a removal that is intended", target, n, first))
	}
	return nil
}

// droppedLines counts the non-blank lines of before that after no longer holds, comparing
// whole lines and counting repeats, and returns the 1-based number of the first. Each row
// named in rows excuses one such table line when after holds a new line for that row: an
// edit in place, not a loss.
func droppedLines(before, after, rows []string) (n, first int) {
	spare := map[string]int{}
	for _, line := range after {
		spare[line]++
	}
	var gone []int
	for i, line := range before {
		switch {
		case strings.TrimSpace(line) == "":
		case spare[line] > 0:
			spare[line]--
		default:
			gone = append(gone, i)
		}
	}
	named := map[string]bool{}
	for _, row := range rows {
		named[strings.TrimSpace(row)] = true
	}
	edited := map[string]bool{}
	for line, left := range spare {
		if key, ok := deskkit.TableRowKey(line); ok && left > 0 && named[key] {
			edited[key] = true
		}
	}
	for _, i := range gone {
		if key, ok := deskkit.TableRowKey(before[i]); ok && edited[key] {
			delete(edited, key)
			continue
		}
		if n == 0 {
			first = i + 1
		}
		n++
	}
	return n, first
}

// cmdEvidence implements the evidence-commit logic. Flow:
//  1. Parse args, validate repo + evidence file
//  2. Read local evidence file
//  3. BodyCheck (secret scan)
//  4. Resolve target content: if --brief-path is given, merge evidence into brief
//  5. Fetch remote file to get current SHA + content for idempotency
//  6. Idempotency check: same content digest at same head → noop
//  7. AllowWrite rate limit
//  8. Commit conditionally through the forge as verifier App
//  9. Verify the landed commit's author is the verifier App bot
//
// It is called ONLY from runOutward, which owns the single deferred audit line (`ac`);
// the audit lock is taken at step 7 by ac.enterWriteWindow and held through the audit
// append. Adding a second entry point, or a budget spend that bypasses enterWriteWindow,
// would re-open #227.

// verifierEvidenceAdmissionFn is pre-work admission, read through the forge the
// CALLER hands it. Admission reads the dispatcher's attestation record from the
// forge, so it needs a credential; the landing supplies the forge it has already
// resolved under its minted verifier token (admitLanding), and admission never
// resolves one of its own.
var verifierEvidenceAdmissionFn = deskkit.CheckVerifierEvidenceWithForge

// A package seam keeps offline landing fixtures out of the operator's ledger.
// Production always uses the shared budget check, and only through ac.enterWriteWindow,
// which takes the audit lock first.
var evidenceWriteBudget = deskkit.AllowWrite

// admitVerifierEvidence runs pre-work admission for the exact path this landing
// writes, so the attested brief is part of what admits the landing, never only
// of what is recorded about it. fg is the landing's own resolved forge. A nil fg
// refuses here: handed on, it would make the shared reader resolve a forge by
// itself — a second resolution outside the landing's mint, which is the ordering
// fault that refused every landing with "no minted verifier token".
func admitVerifierEvidence(root, repo, target string, fg deskkit.Forge, ac *auditCtx) (deskkit.VerifierReceipt, error) {
	if fg == nil {
		return deskkit.VerifierReceipt{}, deskkit.Refused("refused: pre-work admission was reached with no resolved forge — " +
			"the landing mints the verifier token and resolves its forge before admission, and admission never resolves its own")
	}
	receipt, err := verifierEvidenceAdmissionFn(root, repo, target, fg)
	if err != nil {
		return receipt, err
	}
	ac.attestation = receipt.EvidenceBinding()
	ac.brief = receipt.Binding.Brief
	ac.toolUpgrade = ""
	if receipt.ToolUpgrade != nil {
		// Admission accepted a desk-tools upgrade against main's pin: the landing
		// record names it, beside the binding it admitted (#7353).
		ac.toolUpgrade = receipt.ToolUpgrade.Trailer()
	}
	return receipt, nil
}

// admitLanding is the one place a landing obtains its credential, its forge and its
// admission, in the only order that works:
//
//  1. mint the verifier App installation token (mintTokenFn → deskkit.WriteVerbRoleCredential, #5457). The
//     JWT→installation-token exchange lives in the identity layer, not in this package;
//  2. resolve the forge that serves the repo under that token. The custody step refuses when
//     no token has been minted and never falls back to an ambient identity;
//  3. scope a publication snapshot and run pre-work admission THROUGH that forge,
//     bound to the exact target this landing writes. GitHub reads branch content
//     with admission, but no destination bytes are consumed before admission passes.
//
// Admission reads the forge, so it cannot precede the mint: run first, its read meets the
// custody step's empty-token refusal and every landing refuses. Both landing shapes call
// this, and every later read and the write use the forge it returns — one forge for admission
// and the landing alike, renewed in place after a long phase (renew, #9484).
//
// The caller places it after the refusals that need only the command line (and, for an
// outcome record, the record's own bytes), so those still never mint, and BEFORE any read
// the landing takes as input to its write: the local evidence file, the branch content, the
// merge and the gates over them all follow admission.
func admitLanding(root, repoSlug, owner, name, target, branch string, ac *auditCtx) (deskkit.Forge, deskkit.ForgeRepo, deskkit.VerifierReceipt, error) {
	ac.options.repo = repoSlug
	credential, merr := mintTokenFn(repoSlug)
	if merr != nil {
		return nil, deskkit.ForgeRepo{}, deskkit.VerifierReceipt{}, merr
	}
	ac.options.credential = credential
	fg, fr, ferr := forgeForFn(owner, name)
	if ferr != nil {
		return nil, fr, deskkit.VerifierReceipt{}, ferr
	}
	fresh := fg
	ac.freshForge = fresh
	fg = deskkit.EvidenceLandingForge(fg, fr, target, branch)
	receipt, aerr := admitVerifierEvidence(root, repoSlug, target, fg, ac)
	if aerr != nil {
		return nil, fr, receipt, aerr
	}
	// The lint pair can outlast the credential minted above (#9484). At each later phase
	// (around the lint, before each statusgen child given the credential, and at the write
	// window) renew mints again through the same path,
	// which hands back the held token while it has its full life left. It moves both forges
	// this landing holds, the snapshot one and the re-read one, in place onto a forge
	// resolved after that mint, so every reference preparation took follows; and it moves
	// the statusgen children onto the credential.
	landing := fg
	ac.renew = func() error {
		credential, err := mintTokenFn(repoSlug)
		if err != nil {
			return err
		}
		if credential == ac.options.credential {
			return nil // the held credential still has its full life: nothing moves
		}
		next, _, err := forgeForFn(owner, name)
		if err != nil {
			return err
		}
		for _, held := range []deskkit.Forge{landing, fresh} {
			if err := deskkit.RenewLandingCredential(held, next); err != nil {
				return err
			}
		}
		ac.options.credential = credential
		return nil
	}
	ac.options.renew = func() (deskkit.RoleCredential, error) {
		err := ac.renew()
		return ac.options.credential, err
	}
	fg = ac.guardBase(fg)
	// A merged or closed change's branch is done: refuse before anything is written to it. Read
	// through the landing's own forge, so the one choke point covers every landing shape.
	if derr := refuseDoneBranch(fg, fr, branch); derr != nil {
		return nil, fr, receipt, derr
	}
	// Admission (the attestation record, its trust events and labels, the verifier home's
	// checkout and tree) was read during preparation, outside the audit lock. It is re-run in
	// the write window through the forge WITHOUT the publication snapshot — so its reads are
	// fresh, under the credential renewed for the write window (renew) — and the landing
	// refuses when it no longer admits, or admits a different binding or read root.
	ac.addRecheck(func() error {
		again, err := verifierEvidenceAdmissionFn(root, repoSlug, target, fresh)
		if err != nil {
			return changedSincePrep("pre-work admission", err)
		}
		if again.EvidenceBinding() != receipt.EvidenceBinding() || again.BriefRoot != receipt.BriefRoot || again.SourceHome != receipt.SourceHome ||
			upgradeLine(again.ToolUpgrade) != upgradeLine(receipt.ToolUpgrade) {
			return changedSincePrep("the admitted verifier binding", nil)
		}
		return nil
	})
	// The done-branch gate is re-read in the write window too, through the forge without the
	// publication snapshot: a change on the branch that merged or closed after preparation
	// refuses here, before anything is written.
	ac.addRecheck(func() error {
		return refuseDoneBranch(fresh, fr, branch)
	})
	return fg, fr, receipt, nil
}

// pathWithin reports whether p lies inside dir, after resolving symlinks where
// the path exists, so an alias of the root cannot place a fragment inside it.
func pathWithin(dir, p string) bool {
	resolve := func(x string) string {
		x, _ = filepath.Abs(x)
		if r, err := filepath.EvalSymlinks(x); err == nil {
			return r
		}
		if r, err := filepath.EvalSymlinks(filepath.Dir(x)); err == nil {
			return filepath.Join(r, filepath.Base(x))
		}
		return x
	}
	rel, err := filepath.Rel(resolve(dir), resolve(p))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// attestationTrailer carries the admitting run's binding into the landed commit.
func (a *auditCtx) attestationTrailer() string {
	if a.attestation == "" {
		return ""
	}
	return "\n\n" + a.attestationRecord()
}

// attestationRecord is the admitted binding and, when admission accepted one, the
// desk-tools upgrade it accepted — the lines every landing record carries (#7353).
func (a *auditCtx) attestationRecord() string {
	if a.toolUpgrade == "" {
		return a.attestation
	}
	return a.attestation + "\n" + a.toolUpgrade
}

// upgradeLine is the record line for an accepted upgrade, or "" for none.
func upgradeLine(u *deskkit.ToolUpgrade) string {
	if u == nil {
		return ""
	}
	return u.Trailer()
}

func cmdEvidence(args []string, ac *auditCtx) (err error) {
	// Skip the tool name prefix that run() already removed.
	rest := args

	if len(rest) < 2 {
		return deskkit.Refused("usage: deskevidence <owner/repo> <branch> --evidence-file <repo-path> [--brief-path <repo-path>]")
	}
	repoSlug := rest[0]
	branch := rest[1]
	flagArgs := rest[2:]

	owner, name, ok := splitRepo(repoSlug)
	if !ok {
		return deskkit.Refused("repo must be owner/name, got " + repoSlug)
	}
	if strings.TrimSpace(branch) == "" {
		return deskkit.Refused("branch is required")
	}
	ac.repo = repoSlug

	// The repo set is compiled in and no flag or env widens it. This is a cheap
	// refusal placed before any network call, so a typo'd or hostile owner/repo never
	// reaches the App-token commit path. deskevidence was the only outward-writing desk
	// command missing this gate (#1282).
	if !deskkit.IsAllowedRepo(repoSlug) {
		return deskkit.Refused("refused: " + repoSlug + " is not in the desk-tools repo set")
	}

	fs := flag.NewFlagSet("deskevidence", flag.ContinueOnError)
	fs.SetOutput(new(strings.Builder))
	evidenceFile := fs.String("evidence-file", "", "repo-relative path to the evidence/brief file, or with --brief-path an absolute fragment path outside --root (required, unless --outcome-record is given)")
	briefPath := fs.String("brief-path", "", "if set, merge evidence into this brief file instead of committing evidence-file directly")
	// --outcome-record (#882) commits ONE new verify-outcome record at the
	// path RecordName derives from its bytes, retiring the shared appended
	// docs/streams/verify-outcomes.jsonl log this flag replaces. Mutually exclusive with
	// --evidence-file/--brief-path.
	// --outcome-only (#5759) lands an --outcome-record that names no Evidence: accepted only
	// for a BLOCKED or could-not-check re-run of a verified or done brief, whose Evidence
	// append the verdict gate refuses (outcomeonly.go).
	outcomeOnly := fs.Bool("outcome-only", false, "with --outcome-record: record a non-decisive re-run of a verified or done brief whose Evidence append is refused; the record states evidence_withheld and its sha is the admitted observation commit")
	flipVerified := fs.Bool("flip-verified", false, "with --outcome-record: commit a model-gated verified transition and its PASS record together")
	// --remove-superseded removes ONE outcome record that the --superseded-by record for the
	// same brief supersedes, as a pinned conditional forge write (removesuperseded.go).
	removeSuperseded := fs.String("remove-superseded", "", "repo-relative path of an outcome record to remove; it must be superseded by the --superseded-by record for the same brief (lands as a pinned conditional forge write)")
	supersededBy := fs.String("superseded-by", "", "with --remove-superseded: repo-relative path of the newer outcome record for the same brief")
	outcomeRecord := fs.String("outcome-record", "", "local JSON file holding ONE new verify-outcome record to commit at the path RecordName derives; with --root, an absolute file outside --root (mutually exclusive with --evidence-file/--brief-path)")
	// --root binds the LOCAL read of a repo-relative --evidence-file to an explicit
	// checkout, instead of the current working directory. #1709: a writeguard can reset a
	// session's cwd to a SHARED checkout between shell calls, so a deskevidence run that did
	// not first `cd` into its worktree read the shared checkout's STALE copy of the file and
	// committed it — silently reverting the file while reporting success. Passing
	// --root <worktree> makes a repo-relative --evidence-file resolve against that worktree
	// wherever the process happens to be. It rebases only the LOCAL read; the path committed
	// to the remote branch stays the repo-relative one.
	// Verifier admission reads the same --root: a landing names the dispatched verifier
	// home, never the desk's own checkout.
	// It is counted (onceString): the preparation lock is keyed on this parsed value, and a
	// repeated --root (in any spelling the flag package accepts: --root, -root, --root=…) would
	// leave the landing on the last one while a reader of the command line saw the first.
	runRecord := fs.String("run-record", "", "absolute path, outside --root, of the run record statusgen verifyrun wrote for a converted stream; it lands unchanged under its own name")
	var rootFlag onceString
	fs.Var(&rootFlag, "root", "the dispatched verifier home: admission is checked here and a repo-relative --evidence-file resolves against it instead of the current working directory (a --brief-path fragment may be an absolute path outside it)")
	root := &rootFlag.value
	// --append-only guards a line-oriented sidecar against a net row DELETION. #1709: the
	// whole-file Contents-API commit model has no protection against an append-only file
	// shrinking, so a stale-base/wrong-file mistake reverted a sidecar (25→17 rows) as a
	// "success". It is auto-enabled for .jsonl targets (the sidecar convention) and can be
	// forced for any file; --allow-shrink is the intentional-edit override.
	appendOnlyFlag := fs.Bool("append-only", false, "refuse the commit if it would reduce the target's row count below the current remote (auto-enabled for .jsonl sidecars)")
	allowShrink := fs.Bool("allow-shrink", false, "override the append-only shrink guard, and the refusal of a whole-file landing that removes lines the branch holds, when that is genuinely intended")
	// --dry-run (verify-integrity/04 item 1): print the commits-API landing plan and stop
	// before the write. It still mints the verifier App token, resolves the forge, runs
	// pre-work admission, fetches the remote content, merges/scans it and runs the statusgen
	// PROBLEM-diff guard — every gate that can fail BEFORE a write is exercised for real, so a
	// clean dry-run is real evidence the landing would succeed. The one exception is the
	// main-branch gate (gateMain): a dry run it would refuse prints that refusal ahead of the
	// plan instead, so it previews and is no evidence. It stops short of AllowWrite
	// (never spends the write-rate-limit budget) and fg.WriteFile (never writes). There is no
	// local-git branch anywhere in this tool to fall back to: an unmintable token refuses at
	// the mint step (admitLanding), dry-run or not.
	dryRun := fs.Bool("dry-run", false, "print the commits-API landing plan without committing")
	// --row (repeatable) names the brief-table row(s) a landing to a
	// generated-table target may touch. Required whenever the target's REMOTE content
	// carries the marker-wrapped Briefs table (rowscope.go). On a README.md without one it names
	// the table line a landing may edit (refuseDroppedLines); ignored for any other target.
	var rowFlags stringSliceFlag
	fs.Var(&rowFlags, "row", "brief-table row number this landing may touch (repeatable); "+
		"required when the target's remote content carries the generated-table markers; "+
		"on a README.md without them, the row whose table line may be edited")
	applyOverride, _ := deskkit.RegisterOutboundOverride(fs, "deskevidence", "land")
	if perr := fs.Parse(flagArgs); perr != nil {
		return deskkit.Refused("bad flags: " + perr.Error())
	}
	if oerr := applyOverride(); oerr != nil {
		return oerr
	}
	if rootFlag.count > 1 {
		return deskkit.Refused(fmt.Sprintf("refused: --root given %d times — name the landing root once", rootFlag.count))
	}
	// Main-branch write guard (#1282), and the draft route out of it (#8550) — draftroute.go.
	// It reads --dry-run: a dry run is previewed past the gate, never refused by it.
	branch, gateErr := gateMain(branch, *root, *flipVerified || *removeSuperseded != "" || *supersededBy != "", *dryRun, ac)
	if gateErr != nil {
		return gateErr
	}
	// Preparation lock on the PARSED --root (the value admission and the local read use),
	// before admission reads the home. The root the landing stages into is locked as well once
	// admission names it (enterPrep is a no-op when that is the same directory).
	if perr := ac.enterPrep(*root); perr != nil {
		return perr
	}
	// Capability preflight reads only the local tree at that root and the tool version: it runs
	// under the preparation lock, before landing reads, credentials and effects, and a refused
	// attempt still leaves one row. It reads the PARSED root, so every spelling of the flag
	// checks the tree the landing uses.
	preflightRoot := *root
	if preflightRoot == "" {
		preflightRoot = "."
	}
	var diagnostic strings.Builder
	if code := deskkit.RefuseIfTreeV2BelowV1([]string{preflightRoot}, deskkit.EffectiveToolVersion(version), "deskevidence", &diagnostic); code != 0 {
		return capabilityError(code, diagnostic.String())
	}

	// --outcome-record is a SEPARATE landing shape from --evidence-file/--brief-path: it
	// commits a brand-new per-file verify-outcome record at the path RecordName derives,
	// rather than merging into or replacing an existing whole file. Checked (and mutual
	// exclusivity enforced) BEFORE --evidence-file is required below, so this branch never
	// needs one.
	if *removeSuperseded != "" || *supersededBy != "" {
		if *removeSuperseded == "" || *supersededBy == "" {
			return deskkit.Refused("refused: --remove-superseded and --superseded-by are given together")
		}
		if *outcomeRecord != "" || *evidenceFile != "" || *briefPath != "" {
			return deskkit.Refused("refused: --remove-superseded is mutually exclusive with --outcome-record/--evidence-file/--brief-path")
		}
		if ferr := refuseUnhonouredFlags(fs, routeRemoveSuperseded); ferr != nil {
			return ferr
		}
		return cmdOutcomeRecordRemove(*removeSuperseded, *supersededBy, repoSlug, owner, name, branch, *root, *dryRun, ac)
	}
	if *runRecord != "" {
		if ferr := refuseUnhonouredFlags(fs, routeRunRecord); ferr != nil {
			return ferr
		}
		return cmdRunRecord(*runRecord, repoSlug, owner, name, branch, *root, *dryRun, ac)
	}
	if *outcomeRecord != "" {
		if *evidenceFile != "" || *briefPath != "" {
			return deskkit.Refused("refused: --outcome-record is mutually exclusive with --evidence-file/--brief-path")
		}
		// A flag this route does not read is refused, never ignored (routeflags.go, #4554).
		if ferr := refuseUnhonouredFlags(fs, routeOutcomeRecord); ferr != nil {
			return ferr
		}
		if *flipVerified && *outcomeOnly {
			return deskkit.Refused("refused: --flip-verified and --outcome-only are mutually exclusive")
		}
		return cmdOutcomeRecordWrite(*outcomeRecord, repoSlug, owner, name, branch, *root, *outcomeOnly, *flipVerified, *dryRun, ac)
	}
	if *outcomeOnly {
		return deskkit.Refused("refused: --outcome-only is valid only with --outcome-record")
	}
	if ferr := refuseUnhonouredFlags(fs, routeEvidenceFile); ferr != nil {
		return ferr
	}

	if *evidenceFile == "" {
		return deskkit.Refused("--evidence-file is required")
	}

	// Generated-file guard. STATUS.md is generated and its single writer is main's CI:
	// it is regenerated locally and never committed, on main or on a branch. This tool
	// is what makes main a *sanctioned* channel (see the main-branch guard above), and
	// VERIFIER_MAIN_OK is set routinely in the verify-desk window, so one coarse env var
	// must not also open main to a generated file. Refused for BOTH targets and on every
	// branch, before any network call — with --brief-path set the brief is fetched to be
	// merged, so checking only the resolved target would fetch first.
	for _, p := range []string{*evidenceFile, *briefPath} {
		if p != "" && path.Base(p) == "STATUS.md" {
			return deskkit.Refused("refused: " + p +
				" is generated — main's CI is its single writer; regenerate locally, never commit it")
		}
		// Class guard (#882, Task step 5): refuse ANY write to a shared
		// appended docs/streams/*.jsonl log, before any network call.
		if p != "" {
			if cerr := refuseAppendedOutcomesLog(p); cerr != nil {
				return cerr
			}
		}
	}

	evidenceRepoPath := *evidenceFile
	ac.file = evidenceRepoPath

	// Determine the target repo path this commit will land at. Computed here, ahead of the
	// local-read resolution below, because admission and the docs/streams scoping guard both
	// need it and it depends on nothing else (not --root, not the file's own content).
	var targetRepoPath string
	if *briefPath != "" {
		targetRepoPath = *briefPath
	} else {
		targetRepoPath = evidenceRepoPath
	}
	ac.file = targetRepoPath
	if rerr := refuseRecordByEvidenceFile(targetRepoPath); rerr != nil {
		return rerr
	}

	// Mint, resolve the forge, then pre-work admission through that forge — bound to the
	// exact target this landing writes (admitLanding). Everything above is a refusal that
	// needs only the command line, so a call those refuse never mints. Everything below — the
	// local evidence read, the branch read, the merge and every gate over them — is input to
	// the write, and runs only for an admitted landing.
	fg, fr, receipt, aerr := admitLanding(*root, repoSlug, owner, name, targetRepoPath, branch, ac)
	if aerr != nil {
		return aerr
	}

	evidenceRoot := receipt.EvidenceRoot(*root)
	if receipt.Binding.Version == 2 && strings.TrimSpace(evidenceRoot) == "" {
		return deskkit.Unverifiable("admission supplied no Evidence read root", nil)
	}
	if cerr := refuseConverted(evidenceRoot, receipt); cerr != nil {
		return cerr
	}
	// The gates below stage into this root (lintRoot); lock it before anything reads it.
	if perr := ac.enterPrep(evidenceRoot); perr != nil {
		return perr
	}

	// Resolve the LOCAL read path. With --root set, a repo-relative --evidence-file is read
	// from that checkout (#1709) rather than the process cwd; the target repo path committed
	// to the branch stays evidenceRepoPath either way. An absolute --evidence-file names no
	// repo path, so with --root it is admitted only as a --brief-path fragment that lies
	// OUTSIDE --root: the fragment is verifier output, which never sits in the attested
	// home (admission refuses any untracked file there), while the committed path is still
	// the repo-relative --brief-path. Every other absolute form stays refused.
	localReadPath := evidenceRepoPath
	if *root != "" {
		if info, serr := os.Stat(*root); serr != nil || !info.IsDir() {
			return deskkit.Unverifiable("--root "+*root+" is not a readable directory", serr)
		}
		if filepath.IsAbs(evidenceRepoPath) {
			if *briefPath == "" || pathWithin(*root, evidenceRepoPath) {
				return deskkit.Refused("refused: --evidence-file must be a repo-relative path when --root is set, " +
					"or a --brief-path fragment outside --root; got absolute " + evidenceRepoPath)
			}
		}
	}
	if !filepath.IsAbs(evidenceRepoPath) && evidenceRoot != "" {
		localReadPath = filepath.Join(evidenceRoot, evidenceRepoPath)
	}
	if filepath.IsAbs(evidenceRepoPath) && evidenceRoot != "" && pathWithin(evidenceRoot, evidenceRepoPath) {
		return deskkit.Refused("refused: an absolute fragment must be outside the admitted Evidence root")
	}

	// Name-addressed reads admit the actual bytes from the receipt's read root,
	// independently of discovery scope. Absolute fragments retain their separate path.
	readLocal := func() ([]byte, error) {
		if !filepath.IsAbs(evidenceRepoPath) {
			content, result := capstree.ReadRecord(evidenceRoot, evidenceRepoPath, deskkit.ReaderCapabilities(deskkit.EffectiveToolVersion(version), toolName))
			if err := capabilityResultError(result); err != nil {
				return nil, err
			}
			return content, nil
		}
		content, rerr := os.ReadFile(localReadPath)
		if rerr != nil {
			return nil, deskkit.Unverifiable("cannot read --evidence-file "+localReadPath, rerr)
		}
		if err := requireRecordCapabilities(content, localReadPath); err != nil {
			return nil, err
		}
		return content, nil
	}
	localContent, lerr := readLocal()
	if lerr != nil {
		return lerr
	}
	// The local input is pinned by digest here and re-read in the write window: the commit is
	// built from these bytes, so a file changed after preparation refuses rather than landing
	// content the gates judged under another input.
	localDigest := deskkit.Sha256Hex(localContent)
	ac.addRecheck(func() error {
		again, err := readLocal()
		if err != nil {
			return changedSincePrep("the local --evidence-file "+localReadPath, err)
		}
		if deskkit.Sha256Hex(again) != localDigest {
			return changedSincePrep("the local --evidence-file "+localReadPath, nil)
		}
		return nil
	})
	// The general per-file cap is sized for a brief file — a few KB. #1338's raised override
	// for the verify-outcomes aggregate sidecar is RETIRED (#882): that file's
	// unbounded fleet-wide growth was the reason it needed one, and the class guard above now
	// refuses writing that shape at all, so no evidence-file/brief-path write ever reaches
	// this check for it. The general cap applies uniformly.
	if len(localContent) > maxEvidenceFileBytes {
		return deskkit.Refused(fmt.Sprintf("refused: evidence file exceeds %d bytes (%d)", maxEvidenceFileBytes, len(localContent)))
	}

	// docs/streams/ scoping guard (deskevidence: refuse a landing that adds a statusgen
	// PROBLEM or lands outside docs/streams/). deskevidence exists to commit Evidence rows
	// and the brief-status flips that accompany them under that tree; a target path
	// resolving anywhere else — a stray root file, a directory-traversal escape, an
	// absolute path — is refused here, before the landing reads the branch. This is exactly the
	// "landed outside docs/streams/" main-red shape: a stray root file landed by a
	// deskevidence commit, outside the tree the tool is meant to write to.
	//
	// Checked on the CLEANED repo-relative form: path.Clean collapses any ../ segments the
	// string carries, so an escape (docs/streams/../../etc/passwd) shows up as a path that
	// no longer starts with docs/streams/ rather than surviving as a literal "..". An
	// absolute path fails path.IsAbs outright — a Contents-API repo path is never absolute
	// in real use, so refusing one here is not a new restriction, it is the first thing
	// that has ever checked the shape. Placed after the root-contradiction and oversize
	// checks above (both more specific refusals for the shapes they cover) so neither is
	// ever shadowed by this more general one.
	if !underDocsStreams(targetRepoPath) {
		return deskkit.Refused("refused: target path " + targetRepoPath +
			" resolves outside docs/streams/ — deskevidence only writes under that tree")
	}
	// A witness row naming a read-set file lands only with that file in one
	// commit (the read-set introduction binding). Copy every named file from
	// the run's state directory now, before any forge call and so before any
	// worktree cleanup; pairReadSets refuses a missing one before the write.
	readSetRoot := evidenceRoot
	if readSetRoot == "" {
		readSetRoot = "."
	}
	readSets := captureReadSets(localContent, readSetRoot)

	// The source was admitted independently of the conditional-write destination.
	// Judge its immutable identity boundary against fetched main, never an older
	// Evidence branch. The actual new write remains under verifier App custody.
	if ierr := publishEvidenceIdentityGate(*root, receipt); ierr != nil {
		return ierr
	}

	// fg / fr below are the forge admitLanding resolved under the minted verifier token — the
	// same forge admission read through. Nothing here mints or resolves again.

	// Read the current remote content of the target ONCE, up front. It is the base every
	// scoping decision below is judged against: the brief merge (a genuine read → transform →
	// write, which is why ReadFile exists on the seam alongside WriteFile — the merge cannot be
	// folded into a backend-agnostic write), the secret scan's "what is genuinely NEW" question
	// (#966, below), and — later — the idempotency and shrink-guard checks. A single fetch means
	// none of those can disagree about what is already on the branch. A path ABSENT on the
	// branch is a create (empty remote), not an error, EXCEPT with --brief-path: a brief must
	// already exist to be merged into, so a not-found is propagated exactly as it was when this
	// same ReadFile lived inside mergeEvidence.
	//
	// The target is read as a record only from a plain file the forge shows to be the entry's
	// own bytes (S-2266-8): a file the Contents API serves with its content left out (over its
	// size limit) arrives as an empty body, and taking that as the branch's copy would make an
	// empty base for the merge, the decision-gate judge and the shrink guards, so a write that
	// drops a gate: human brief's frontmatter or board row would be judged as adding it.
	var remoteContent []byte
	remoteExists := false
	remoteSHA := ""
	cur, rerr := fg.ReadFile(fr, deskkit.ReadFileInput{File: targetRepoPath, Ref: branch})
	if rerr != nil {
		if !deskkit.IsForgeNotFound(rerr) || *briefPath != "" {
			return rerr
		}
	} else {
		if kerr := plainFileRead(cur, fr, targetRepoPath, branch, "the landing's target", false); kerr != nil {
			return kerr
		}
		remoteContent, remoteExists = cur.Content, cur.Exists
		remoteSHA = cur.SHA
	}

	if err := requireRecordCapabilities(remoteContent, targetRepoPath+" on "+branch); err != nil {
		return err
	}

	// Resolve the content to commit: with --brief-path, merge the new evidence into the brief's
	// ## Evidence section against the remote content just fetched; otherwise the local evidence
	// file IS the target's whole content (the caller merged it locally before calling this tool).
	var commitContent []byte
	blockAlready := false
	// The on-behalf-of principal is stamped into every App-run Evidence row this landing ADDS
	// that does not already name the roster's principal — a planted non-principal annotation is
	// stripped and restamped, one naming a different recognised human refuses (principalstamp.go)
	// — from the roster, never from argv or the content, or the landing refuses here, before any
	// write. On --brief-path the stamp is decided on the
	// merged brief (so a headerless fragment reads under the brief's own table header, as the
	// lint will read it) and then applied to the fragment, which is what is merged: the block-
	// level idempotency check then compares the stamped block with what a stamped earlier
	// landing left standing.
	// The principal the stamp writes is re-resolved in the write window: a roster change after
	// preparation refuses rather than landing rows stamped for a principal no longer bound.
	var stampSubject *string
	resolveSubject := func() (string, error) {
		s, err := principalSubjectFn(repoSlug)
		if err == nil && stampSubject == nil {
			stampSubject = &s
			ac.addRecheck(func() error {
				again, aerr := principalSubjectFn(repoSlug)
				if aerr != nil || again != *stampSubject {
					return changedSincePrep("the on-behalf-of principal", aerr)
				}
				return nil
			})
		}
		return s, err
	}
	// stampedRows records every Runner cell the stamp wrote (original row → stamped row), so a
	// --dry-run shows the rows exactly as they will land, restamps included.
	var stampedRows map[string]string
	if *briefPath != "" {
		merged, present := mergeEvidenceContent(remoteContent, localContent)
		stampedMerged, stamped, serr := stampEvidencePrincipal(merged, remoteContent, resolveSubject)
		if serr != nil {
			return serr
		}
		stampedRows = stamped
		if len(stamped) > 0 {
			merged, present = mergeEvidenceContent(remoteContent, stampFragment(localContent, stamped))
			if !bytes.Equal(merged, stampedMerged) {
				return deskkit.Unverifiable("on-behalf-of stamp: the stamped fragment did not merge to the stamped brief "+
					"— refusing rather than land a row whose Runner cell this tool cannot account for", nil)
			}
		}
		commitContent = merged
		blockAlready = present
	} else {
		stampedContent, stamped, serr := stampEvidencePrincipal(localContent, remoteContent, resolveSubject)
		if serr != nil {
			return serr
		}
		stampedRows = stamped
		commitContent = stampedContent
	}

	if err := checkAddedRowAttribution(commitContent, remoteContent); err != nil {
		return err
	}

	// Row-scoped README landings. A direct-write target (never
	// --brief-path — a brief file never carries the generated table) whose REMOTE content
	// carries the marker-wrapped Briefs table may only have its NAMED rows' lifecycle cells
	// changed by this landing: --row is required, and the committed content is rebased onto
	// the remote so every other byte — every other row, the named rows' authoring cells, and
	// everything outside the markers — comes from the remote unchanged, however stale the
	// local copy is. Detected on the REMOTE fetch, never the local file, so a target with no
	// such table today behaves exactly as before. A stream README that carries a marker
	// literal but no region statusgen and this tool agree on is refused rather than treated
	// as table-less (fail closed: a drifted or mangled marker must not disarm the guard).
	var rowScopeRows []string
	if *briefPath == "" && remoteExists && rowScopeMalformed(targetRepoPath, remoteContent) {
		return deskkit.Refused("refused: " + targetRepoPath +
			" carries a statusgen briefs-table marker but no complete, line-anchored " +
			tableMarkerBegin + " / " + tableMarkerEnd +
			" region — refusing a whole-file write that would bypass the row-scope guard; repair the markers first")
	}
	if *briefPath == "" && remoteExists && hasTableMarkers(remoteContent) {
		if len(rowFlags) == 0 {
			return deskkit.Refused("refused: " + targetRepoPath +
				" carries the generated-table markers — --row <NN> is required (repeatable) naming which row(s) this landing may touch")
		}
		rebased, staleForeign, staleAuthoring, rerr := rebaseNamedRows(remoteContent, commitContent, rowFlags)
		if rerr != nil {
			return rerr
		}
		for _, key := range staleForeign {
			fmt.Fprintln(stderr, "stale-local: row "+key+" differed and was NOT written")
		}
		for _, key := range staleAuthoring {
			fmt.Fprintln(stderr, "stale-local: row "+key+" authoring cell(s) differed and were NOT written (only its lifecycle cells land)")
		}
		commitContent = rebased
		rowScopeRows = append([]string(nil), rowFlags...)
	}

	// Block-level idempotency: a fresh Evidence block byte-equivalent (after normalising line
	// endings, trailing whitespace and trailing blank lines) to the block already standing in
	// the brief's ## Evidence section is a no-op — it proves what the last run proved and has
	// nothing to land. Decided on the content the fetch above already returned, so it adds no
	// extra API call, and taken BEFORE the shrink guard (like the file-level noop) so an
	// idempotent re-run is never mistaken for a shrink. NOTHING is fetched-then-put.
	if blockAlready {
		ac.successResult = deskkit.ResultNoop
		ac.detail = fmt.Sprintf("noop: Evidence block already present in %s on %s (sha %s)",
			targetRepoPath, branch, shortSHA(remoteSHA))
		fmt.Fprintln(stdout, ac.detail)
		return nil
	}

	if *briefPath == "" && remoteExists {
		if err := refuseStaleBrief(targetRepoPath, receipt, remoteContent, commitContent); err != nil {
			return err
		}
		if !*allowShrink {
			if err := refuseDroppedLines(targetRepoPath, receipt, remoteContent, commitContent, rowFlags); err != nil {
				return err
			}
		}
	}

	// Append-only sidecars (the .jsonl streams under docs/streams/) grow row-by-row and
	// never shrink in normal use; a net row DROP is the #1709 signature. Auto-enable the
	// shrink guard for that class, and honour an explicit --append-only for any other file.
	appendOnly := *appendOnlyFlag || strings.HasSuffix(targetRepoPath, ".jsonl")

	// Secret-scan only the bytes THIS commit ADDS relative to what is already on the branch
	// (#901, #966, #1161) — on EVERY landing path, by ONE rule: addedLines(remoteContent,
	// commitContent), the multiset line-diff of what is about to be committed against what
	// the branch already carries.
	//
	// Scanning anything wider re-refuses, forever, on secret-shaped material the brief
	// already carried through the normal PR scan: a Verify row's own quoted command, a slash-
	// list of stream identifiers, a Kubernetes PVC uid, a fingerprint named in prose. That
	// is what stalled a PASSED human-gated brief at `implemented` in #1161. Two earlier
	// fixes narrowed the scan one path at a time — #901 scoped the --brief-path merge to the
	// evidence file, #966 scoped the direct write to addedLines(remote, local) — and left the
	// two paths answering the same question ("what does THIS commit add?") on two different
	// surfaces. On the --brief-path path the evidence file is NOT the added bytes when it
	// re-quotes a line the brief already carries verbatim (an Evidence row that repeats the
	// Verify row it proves is the everyday case): mergeEvidenceContent appends the whole
	// block, but a line already on the branch is not a byte this landing adds, and scanning
	// it as one refused the landing on text that predated it by weeks. Diffing the MERGED
	// content against the remote gives the answer the direct-write path already had.
	//
	// A brand-new file (remoteExists false) has no base to diff against, so the whole thing
	// is genuinely new and is scanned whole; with --brief-path the brief must already exist
	// (a not-found was propagated above), so that path always diffs.
	scanTarget := localContent
	if remoteExists {
		scanTarget = addedLines(remoteContent, commitContent)
	}
	// A refusal names the ORIGIN of the offending bytes — `added by --evidence-file:<line>`,
	// the line of the file the caller wrote — and the branch copy's own secret-shaped runs,
	// which this landing does not own and never refuses on, are NAMED on stderr as
	// `pre-existing in <target>:<line>` (#1161). Neither message carries the span.
	//
	// The scan is the ONE outbound-write check (desktools-v2/10), run here as a pre-flight on
	// the bytes this landing adds; the checking Forge re-runs it on the same added lines at
	// the write itself.
	if err := receipt.CheckEvidenceContent(targetRepoPath, commitContent, rowScopeRows); err != nil {
		return err
	}
	if berr := evidenceOutboundCheck(repoSlug, targetRepoPath, scanTarget, commitContent); berr != nil {
		return withAddedOrigin(berr, scanTarget, localContent)
	}
	if remoteExists {
		preexistingNotice(stderr, targetRepoPath, remoteContent)
	}

	// Public-repo write gate. deskevidence writes a file directly to a remote branch — an
	// outward write. A public target is authorized only by a listed `:public` allowed-repos
	// entry and an internal one by `:internal` (a `:public` mislabel is tolerated; see
	// deskkit.PublicRepoGate); any other non-private target refuses.
	// The gate's visibility read goes through the SAME forge backend already resolved above
	// (fg) — never a second, hardcoded GitHub-only client (assay#1054): a GitLab-resolved
	// repo must have its visibility answered by GitLab's own API, not GitHub's, and fg is
	// already whichever backend the resolver picked.
	fetcher := deskkit.ForgeRepoInfoFetcher{Forge: fg}
	if gerr := publicRepoGateFn(fetcher, owner, name); gerr != nil {
		return gerr
	}
	addVisibilityRecheck(ac, owner, name)

	bodyDig := deskkit.Sha256Hex(commitContent)
	ac.bodyDig = bodyDig

	// Idempotency: same content already on the branch → noop, before any write budget is spent.
	if remoteExists && deskkit.Sha256Hex(remoteContent) == bodyDig {
		ac.successResult = deskkit.ResultNoop
		ac.detail = fmt.Sprintf("noop: %s already has this content on %s", targetRepoPath, branch)
		fmt.Fprintln(stdout, "noop: "+targetRepoPath+" already has this content on "+branch)
		return nil
	}

	// Append-only shrink guard (#1709), pre-checked here so a doomed write never spends a
	// budget; the WriteFile op enforces the SAME constraint post-fetch as an independent second
	// layer (constraint passed in via AppendOnly, backend refuses after its own fetch).
	if appendOnly && !*allowShrink && remoteExists {
		remoteRows := rowCount(remoteContent)
		newRows := rowCount(commitContent)
		if newRows < remoteRows {
			return deskkit.Refused(fmt.Sprintf(
				"refused: %s is append-only and this commit would SHRINK it from %d to %d rows (%d fewer) — "+
					"almost always a stale-cwd or wrong-file mistake, not an intended edit; "+
					"pass --root <checkout> so --evidence-file resolves against the right worktree, "+
					"or --allow-shrink to override when the reduction is intended",
				targetRepoPath, remoteRows, newRows, remoteRows-newRows))
		}
	}

	// The read-set files this commit introduces, from the copy taken above.
	companions, perr := pairReadSets(readSets, commitContent, remoteContent, targetRepoPath)
	if perr != nil {
		return perr
	}
	for _, c := range companions {
		ac.options.with = append(ac.options.with, boardEdit{Path: c.File, Content: c.Content})
	}

	// statusgen PROBLEM-diff guard (deskevidence: refuse a landing that adds a statusgen
	// PROBLEM or lands outside docs/streams/). Diffs the PROBLEM set statusgen --lint
	// reports for the landing worktree BEFORE this write against the set it reports AFTER
	// staging commitContent at targetRepoPath, and refuses if the landing would introduce
	// any PROBLEM not already present — a pre-existing red elsewhere in the repo never
	// blocks a clean landing (#1078), only a PROBLEM THIS write would add. Placed after the
	// noop/shrink checks (nothing to lint when nothing is landing) and before the rate
	// limit (a doomed write should not spend a budget slot).
	//
	// The landing worktree is --root when given, the process cwd otherwise — the same
	// fallback the local-read resolution above already uses, so "the tree this check lints"
	// and "the tree a bare --evidence-file would have been read from" are always the same
	// tree.
	lintRoot := evidenceRoot
	if lintRoot == "" {
		lintRoot = "."
	}
	// Non-decisive verdict gate (#5759): a BLOCKED or could-not-check re-run of a
	// verified or done brief is recorded in the outcome record only, never appended
	// to Evidence — statusgen evidenceverdict reads the latest verdict with the
	// protected-closure lint's own selector (verdictgate.go). Before any write.
	// The status is the target branch's: the board files its tip changed since the
	// home's HEAD are read once here (fail closed) and reused by the decision gate.
	var boardEdits []boardEdit
	boardRead := false
	if isBriefFile(targetRepoPath) {
		edits, herr := decisionGateBranchBoardFn(fg, fr, lintRoot, branch, targetRepoPath)
		if herr != nil {
			return herr
		}
		boardEdits, boardRead = edits, true
	}
	if err := gateNonDecisiveVerdict(targetRepoPath, lintRoot, boardEdits, remoteContent, commitContent, remoteExists, ac.options); err != nil {
		return err
	}
	if err := ac.renewCredential(); err != nil {
		return err
	}
	introduced, lerr := lintDiffFn(lintRoot, targetRepoPath, commitContent, ac.options)
	if lerr != nil {
		return lerr
	}
	if err := ac.renewCredential(); err != nil {
		return err
	}
	if len(introduced) > 0 {
		return deskkit.Refused(fmt.Sprintf(
			"refused: landing %s would introduce %d new statusgen PROBLEM(s) not present in %s before this change:\n%s",
			targetRepoPath, len(introduced), lintRoot, strings.Join(introduced, "\n")))
	}
	// Decision-gate hold, network layer (lifecycle-v1 §4.5). The lint above carries the
	// hold's offline layer (a well-formed ruling: link); this landing rides the Contents
	// API with no pull request, so the check that reads WHO wrote the linked comment runs
	// here, on the same staged write (decisiongate.go). The landing home is bound to the
	// commit fixed at dispatch, behind the target branch, so the board files the branch
	// changed since are read at its tip and judged in place of the home's (S-2266-6);
	// when that cannot be done the landing is could-not-check.
	if !boardRead {
		edits, herr := decisionGateBranchBoardFn(fg, fr, lintRoot, branch, targetRepoPath)
		if herr != nil {
			return herr
		}
		boardEdits = edits
	}
	gateRefused, gerr := decisionGateDiffFn(lintRoot, targetRepoPath, remoteContent, remoteExists, commitContent, boardEdits, ac.options)
	if gerr != nil {
		return gerr
	}
	if len(gateRefused) > 0 {
		return deskkit.Refused(fmt.Sprintf(
			"refused: landing %s would move, relabel or drop a gate: human brief with no human ruling on its decision issue (decision-gate hold, lifecycle-v1 §4.5):\n%s",
			targetRepoPath, strings.Join(gateRefused, "\n")))
	}
	// Ruling subject: the in-process gate binds the recorded
	// ruling to this brief's exact work subject, beside the statusgen run above.
	if err := rulingSubjectGateFn(fg, fr, lintRoot, targetRepoPath, remoteContent, commitContent); err != nil {
		return err
	}
	// The board the gates judged was read from the forge at branch, and the decision-gate
	// judge reads who wrote each ruling from the forge: neither is pinned by the conditional
	// write. Both are re-read in the write window — the board must be the one judged, and the
	// judge (cheap next to the lint pair) re-runs on it and must still refuse nothing. The
	// lint pair and the verdict gate stay in preparation: their inputs are the
	// staged root (re-validated by the admission re-check), the commit bytes (the local digest
	// and the destination's conditional write) and this board.
	judgedBoard := boardEdits
	ac.addRecheck(func() error {
		edits, herr := decisionGateBranchBoardFn(ac.freshForge, fr, lintRoot, branch, targetRepoPath)
		if herr != nil {
			return changedSincePrep("the target branch's board", herr)
		}
		if !sameBoard(edits, judgedBoard) {
			return changedSincePrep("the target branch's board", nil)
		}
		again, gerr := decisionGateDiffFn(lintRoot, targetRepoPath, remoteContent, remoteExists, commitContent, edits, ac.options)
		if gerr != nil {
			return changedSincePrep("the decision-gate verdict", gerr)
		}
		if len(again) > 0 {
			return changedSincePrep("the decision-gate verdict", deskkit.Refused(strings.Join(again, "\n")))
		}
		if err := rulingSubjectGateFn(ac.freshForge, fr, lintRoot, targetRepoPath, remoteContent, commitContent); err != nil {
			return changedSincePrep("the ruling-subject verdict", err)
		}
		return nil
	})

	// --dry-run stops HERE — after every gate that can refuse a landing has already run
	// (mint, forge resolution, admission, remote read, merge, secret scan, public-repo gate, noop/shrink
	// checks, statusgen PROBLEM-diff), before the write-rate-limit spend and the write itself.
	// The plan below names the commits-API call this run WOULD make; it never mentions a
	// local `git commit` because there is no such path in this tool to fall back to.
	if *dryRun {
		verb := "create"
		if remoteExists {
			verb = "update"
		}
		added, removed := rowDelta(remoteContent, commitContent)
		ac.successResult = deskkit.ResultNoop
		ac.detail = fmt.Sprintf("dry-run: would %s %s on %s via conditional forge write for %s (sha256 %s, +%d/-%d rows)",
			verb, targetRepoPath, branch, repoSlug, bodyDig, added, removed)
		_, _ = fmt.Fprintf(stdout, "dry-run plan: conditional forge write to %s — %s %s on %s, "+
			"authenticated as the verifier App (%s); sha256 %s; no local `git commit` in this plan\n",
			repoSlug, verb, targetRepoPath, ac.planBranch(branch, targetRepoPath, commitContent), deskkit.RoleAppLoginOrEmpty("verifier"), bodyDig)
		rows := make([]string, 0, len(stampedRows))
		for _, to := range stampedRows {
			rows = append(rows, to)
		}
		sort.Strings(rows)
		for _, row := range rows {
			fmt.Fprintf(stdout, "dry-run: on-behalf-of principal stamped by this tool (lands as): %s\n", row)
		}
		for _, c := range companions {
			fmt.Fprintf(stdout, "dry-run: read-set file in the same commit: %s\n", c.File)
		}
		return nil
	}

	// Outward-write rate limit. pr=0 is the repo's unnumbered bucket; deskevidence carries a
	// per-tool override on it (see unnumberedBucketCap in ratelimit.go).
	if werr := ac.enterWriteWindow(toolName, repoSlug, 0); werr != nil {
		return werr
	}

	// On-behalf-of trailer (multi-principal/01): every Evidence commit carries the human
	// principal it is on behalf of as a git trailer, or refuses (exit 5) rather than land
	// one without it. Resolved immediately before the write — every gate above it (the
	// lint-diff check, the rate limit) already ran.
	commitSuffix, oerr := deskkit.OnBehalfOfCommitSuffix("", repoSlug)
	if oerr != nil {
		return oerr
	}

	// Independently recheck that only the named lifecycle cells differ from
	// the destination. The scoped forge shares the validated file snapshot;
	// GitHub's blob-SHA precondition and GitLab's last_commit_id check at
	// the server reject concurrent changes, instead of paying for another
	// non-atomic freshness read here. Non-snapshot forges retain their reads.
	rowScopeSHA := ""
	if len(rowScopeRows) > 0 {
		sha, rserr := rowScopeWriteTimeCheck(fg, fr, targetRepoPath, branch, rowScopeRows, commitContent)
		if rserr != nil {
			return rserr
		}
		rowScopeSHA = sha
	}

	if err := requireRecordCapabilities(commitContent, targetRepoPath); err != nil {
		return err
	}

	// A human-gated base is never written, so the lane is chosen before any write: a forge that
	// accepts a direct write to it reports no sentinel to fall back on (#8550).
	if ac.draftRoute {
		return landEvidenceAsChange(fg, fr, repoSlug, branch, targetRepoPath, commitContent, appendOnly, *allowShrink, remoteContent, rowScopeSHA, companions, ac)
	}

	// Write the Evidence row through the resolved forge, as the verifier App.
	writeInput := deskkit.WriteFileInput{
		File:        targetRepoPath,
		Branch:      branch,
		Content:     commitContent,
		Message:     "Evidence: verification row for " + targetRepoPath + ac.attestationTrailer() + commitSuffix,
		AppendOnly:  appendOnly,
		AllowShrink: *allowShrink,
		ExpectedSHA: rowScopeSHA,
		Companions:  companions,
	}
	res, cerr := landWrite(fg, fr, writeInput)
	if cerr != nil {
		return cerr
	}

	// The Evidence lane on a forge whose default branch takes no direct write. WriteFile
	// reports the sentinel WITHOUT writing; land the row on a side branch and open a draft
	// change instead, and say so on stdout. It never attempts the direct write and reports
	// success, and it never skips the row.
	if res.DefaultBranchNotWritable {
		return landEvidenceAsChange(fg, fr, repoSlug, branch, targetRepoPath, commitContent, appendOnly, *allowShrink, remoteContent, rowScopeSHA, companions, ac)
	}

	if reportWriteNoop(res, targetRepoPath, ac) {
		return nil
	}

	// Verify the exact write receipt resolves as a commit before accepting its author.
	attr, aerr := checkWriteAttribution(fg, fr, res)
	// Name the net row delta so a success line can no longer hide a replace or a deletion
	// behind a "committed … success" (#1709).
	added, removed := rowDelta(remoteContent, commitContent)
	delta := fmt.Sprintf("+%d/-%d rows", added, removed)
	base := fmt.Sprintf("committed %s to %s on %s (sha %s, %s)", targetRepoPath, repoSlug, branch, string(res.CommitSHA), delta)
	ac.detail = base + " — " + attr
	if aerr != nil {
		return aerr
	}
	fmt.Fprintf(stdout, "committed %s to %s on %s (sha %s, %s) — %s\n",
		targetRepoPath, repoSlug, branch, string(res.CommitSHA), delta, attr)
	return nil
}

// landEvidenceAsChange is the Evidence lane for a base that takes no direct write: a
// human-gated main (#8550) or a forge-closed default branch (GitLab — pilot D-8). It writes the
// row to a NEW side branch cut from the base, opens a DRAFT change from that branch, and names
// the change on stdout — so a verified brief's Evidence still lands, as a reviewable change
// rather than a direct commit, and NO direct write to the base is attempted.
//
// rowScopeSHA, when non-empty, is the content id rowScopeWriteTimeCheck's independent re-fetch
// (of base, the same ref StartBranch cuts the side branch from) already validated the pending
// content against, in cmdEvidence just before this lane was chosen. It rides into this write as
// ExpectedSHA so the backend's OWN write-time probe of StartBranch — which it always performs to
// fill in the forge's native conditional-write field, whether or not a caller asked for one — is
// checked against that same id, not merely echoed back into the write unchecked. Without it, the
// backend's probe only ever compares the write to itself (it always matches), so a table change
// in the window between the caller's re-check and the backend's own probe lands unrefused: the
// side branch is cut from whatever the table has become by then, and the pending content (built
// against the earlier, now-stale read) silently reverts the row(s) that moved in that window, in
// a diff no merge can surface because the side branch's parent already carries the reversion.
// Empty (no row-scope rows named) means no such precondition applies, exactly as before.
func landEvidenceAsChange(fg deskkit.Forge, fr deskkit.ForgeRepo, repoSlug, base, target string, content []byte, appendOnly, allowShrink bool, remoteContent []byte, rowScopeSHA string, companions []deskkit.CompanionFile, ac *auditCtx) error {
	// On-behalf-of trailer (multi-principal/01) — see the direct-write path above.
	commitSuffix, oerr := deskkit.OnBehalfOfCommitSuffix("", repoSlug)
	if oerr != nil {
		return oerr
	}

	if err := requireRecordCapabilities(content, target); err != nil {
		return err
	}

	added, removed := rowDelta(remoteContent, content)
	return landAsDraft(fg, fr, repoSlug, deskkit.WriteFileInput{
		File:        target,
		Branch:      sideBranchFor(target, content),
		Content:     content,
		Message:     "Evidence: verification row for " + target + ac.attestationTrailer() + commitSuffix,
		StartBranch: base,
		AppendOnly:  appendOnly,
		AllowShrink: allowShrink,
		ExpectedSHA: rowScopeSHA,
		Companions:  companions,
	}, "Verification Evidence row for `"+target+"`", fmt.Sprintf("+%d/-%d rows", added, removed), ac)
}

// publicRepoGateFn is the seam for deskkit.PublicRepoGate — tests set it to a no-op stub so
// they need no live repo-visibility read. Production uses the real gate.
var publicRepoGateFn = deskkit.PublicRepoGate

// rowCount returns the number of non-empty (row-bearing) lines in b. Trailing newlines and
// blank lines do not count, so a sidecar with or without a final newline reports the same
// row count.
func rowCount(b []byte) int {
	n := 0
	for _, ln := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(ln) != "" {
			n++
		}
	}
	return n
}

// rowDelta reports how many non-empty rows newer adds and removes relative to older,
// comparing the two as MULTISETS of trimmed line text. For an append-only sidecar (one
// JSON object per line) this is exact row accounting that is insensitive to reordering; for
// any other file it is a serviceable line-level delta. A pure append yields (added>0,
// removed=0); the #1709 clobber (25→17) yields removed=8.
func rowDelta(older, newer []byte) (added, removed int) {
	count := func(b []byte) map[string]int {
		m := map[string]int{}
		for _, ln := range strings.Split(string(b), "\n") {
			if t := strings.TrimSpace(ln); t != "" {
				m[t]++
			}
		}
		return m
	}
	o, n := count(older), count(newer)
	for row, nc := range n {
		if extra := nc - o[row]; extra > 0 {
			added += extra
		}
	}
	for row, oc := range o {
		if gone := oc - n[row]; gone > 0 {
			removed += gone
		}
	}
	return added, removed
}

// addedLines returns the lines of newer that older does NOT already carry, as a SET diff:
// a line that stands ANYWHERE in older, byte-for-byte, is not a byte this landing adds,
// however many times newer repeats it. It is the secret scan's base on every landing path
// (#966 without --brief-path, #1161 with it): deskevidence has no other way to know what a
// body actually adds relative to the branch, and scanning anything wider re-refuses on any
// secret-shaped run the file already carried, forever (see cmdEvidence's secret-scan
// comment).
//
// SET, not multiset, is the deliberate difference from rowDelta's counting. rowDelta answers
// "how many rows changed" for the audit trail, where a duplicated row IS a row added. The
// scan answers "does this landing put a byte on the branch the branch does not already
// publish", and a line the branch copy already carries — an Evidence row that re-quotes the
// Verify-row command it proves is the everyday case — adds nothing the branch does not
// already say, whichever line of the file it lands on (#1161). Order follows newer's own
// line order, which keeps the result readable; reBase64ish (the scanner's high-entropy run
// detector) never matches across a newline, so nothing a line-oriented diff could split a
// run across is lost by blanking unchanged lines in place. Keeping those blanks is what makes
// the scanner's line number the destination file's line number (#3283).
//
// Unlike rowDelta this does NOT trim or drop lines: unchanged lines become blank placeholders
// rather than disappearing, and a blank line carries no secret. Keeping every destination
// line also avoids gluing unrelated characters together across an original line boundary.
func addedLines(older, newer []byte) []byte {
	present := map[string]bool{}
	for _, ln := range strings.Split(string(older), "\n") {
		present[ln] = true
	}
	lines := strings.Split(string(newer), "\n")
	for i, ln := range lines {
		if present[ln] {
			lines[i] = ""
		}
	}
	return []byte(strings.Join(lines, "\n"))
}

// auditCtx accumulates fields for the ONE audit line per invocation.
// finalize is deferred so exactly one line is written.
type auditCtx struct {
	options       childOptions
	attestation   string
	toolUpgrade   string // the accepted desk-tools upgrade's record line, or ""
	verb          string
	repo          string
	file          string
	bodyDig       string
	detail        string
	successResult string          // ResultOK unless a noop set it to ResultNoop
	draftRoute    bool            // main is human-gated and unsanctioned: land on a side branch (gateMain)
	gatedDryRun   bool            // a --dry-run the main-branch gate would refuse: previewed, never written (gateMain)
	brief         string          // the attested brief path, for a draft change's link trailer
	lock          *auditLock      // held from enterWriteWindow through the audit append
	lockWaited    time.Duration   // lock waiting spent so far; the run's total is bounded by lockWait
	prep          []*prepLock     // preparation locks held, one per canonical landing root (enterPrep)
	prepKeys      map[string]bool // canonical keys of the roots in prep
	rechecks      []func() error  // preparation reads re-validated in the write window (addRecheck)
	rechecked     bool            // the rechecks ran (once per run)
	freshForge    deskkit.Forge   // the landing's forge WITHOUT the publication snapshot, for re-reads
	renew         func() error    // mints again and moves the landing onto it (admitLanding, #9484)
}

// renewCredential runs the landing's renewal, if it has been admitted (#9484).
func (a *auditCtx) renewCredential() error {
	if a.renew == nil {
		return nil
	}
	return a.renew()
}

func (a *auditCtx) log(result, detail string) {
	if a.attestation != "" {
		detail += " " + a.attestation
	}
	if a.toolUpgrade != "" {
		detail += " " + a.toolUpgrade
	}
	// An Evidence landing is an outward forge write: success renews a fresh HEARTBEAT lease
	// (#6510). The dry-run paths set ResultNoop, so a rehearsal never renews.
	if err := deskkit.LogOutwardAct(deskkit.Entry{
		Tool:       toolName,
		Verb:       a.verb,
		ArgsDigest: deskkit.ArgsDigest(os.Args[1:]),
		BodyDigest: a.bodyDig,
		Repo:       a.repo,
		Result:     result,
		Detail:     detail,
	}); err != nil {
		fmt.Fprintln(stderr, "deskevidence: could-not-check audit append: "+readercaps.Diagnostic(err.Error()))
	}
}

func (a *auditCtx) finalize(err error) {
	if err == nil {
		result := a.successResult
		if result == "" {
			result = deskkit.ResultOK
		}
		a.log(result, a.detail)
		return
	}
	var result string
	switch deskkit.ExitCodeOf(err) {
	case deskkit.ExitDisabled:
		result = deskkit.ResultDisabled
	case deskkit.ExitRateLimited:
		result = deskkit.ResultRateLimited
	case deskkit.ExitRefused:
		result = deskkit.ResultRefused
	default:
		// A lock-wait refusal is contention, not a write that may have landed (#6227).
		result = deskkit.LockStepResult(err, deskkit.ResultUnverifiable)
	}
	// On the failure paths the durable record must still say WHAT happened, not only why
	// the invocation was refused. cmdEvidence sets a.detail exactly once on an erroring
	// path — the attribution post-condition, where the commit has ALREADY landed on the
	// remote under a foreign identity — and `err.Error()` alone names the wrong identity
	// but drops the path, repo, branch and SHA that landed. That path is the one where the
	// audit line is the only record, because the tool cannot undo the commit: it is "a
	// report rather than a prevention", so the report has to carry the facts. Keep both.
	detail := err.Error()
	if a.detail != "" {
		detail = a.detail + " — " + detail
	}
	a.log(result, detail)
}

// underDocsStreams reports whether repoPath, once cleaned, resolves under docs/streams/ —
// the tree deskevidence exists to write to (see the docs/streams/ scoping guard in
// cmdEvidence). An absolute path is refused outright: a Contents-API repo path is never
// absolute in real use. A relative path is checked on its path.Clean form, so a
// directory-traversal escape (docs/streams/../../etc/passwd) shows up as failing the
// prefix check rather than surviving as a literal "..".
func underDocsStreams(repoPath string) bool {
	cleaned := path.Clean(repoPath)
	return !path.IsAbs(cleaned) && strings.HasPrefix(cleaned, "docs/streams/")
}

func splitRepo(s string) (owner, name string, ok bool) {
	parts := strings.Split(s, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func shortSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// mergeEvidenceContent finds the ## Evidence section in remoteContent and appends the evidence
// content. It returns the merged content and a flag that is true when the fresh block is already
// standing in the section (a block-level no-op — see blockAlreadyPresent).
//
// This is the pure text-transform half of what was a single mergeEvidence function; the read
// itself (the ReadFile op) now happens once, up front in cmdEvidence, alongside the fetch the
// secret scan's added-bytes scoping (#966) and the idempotency/shrink-guard checks all judge
// themselves against — a brief absent on the branch is refused there (a brief must exist to be
// merged into), so remoteContent here is always a real brief body, never a not-found.
func mergeEvidenceContent(remoteContent, evidence []byte) (merged []byte, alreadyPresent bool) {
	// Find the ## Evidence section and append.
	// The Evidence section starts with "## Evidence" and ends at end of file
	// or at the next "## " heading.
	evidenceStr := string(evidence)
	remoteStr := string(remoteContent)

	// Clean up evidence: remove leading/trailing whitespace but keep internal newlines
	evidenceStr = strings.TrimSpace(evidenceStr)

	// If the remote has a "## Evidence" section, append to it. The section is located the way
	// the lint and the on-behalf-of stamp locate it (evidenceSpan): in the body only, after the
	// frontmatter block, on the first line that trims to `## Evidence`, ending at the next line
	// that trims to a `## ` heading. A `## Evidence` line inside the frontmatter is not the
	// section, so the merged rows never land where the stamp does not read them.
	lines := strings.Split(remoteStr, "\n")
	idx, evidenceMarker, evidenceEnd := -1, "", -1
	if from, closed := briefBodyStart(lines); closed {
		off := 0
		for i := 0; i < len(lines); i++ {
			if idx < 0 && i >= from && strings.TrimSpace(lines[i]) == "## Evidence" {
				if i == len(lines)-1 { // the heading ends the file with no newline
					remoteStr += "\n"
				}
				idx, evidenceMarker = off, lines[i]+"\n"
			} else if idx >= 0 && strings.HasPrefix(strings.TrimSpace(lines[i]), "## ") {
				// The "\n" ahead of the next heading; a heading right after `## Evidence` (an
				// empty section) ends it at the heading line itself.
				evidenceEnd = max(off-1, idx+len(evidenceMarker))
				break
			}
			off += len(lines[i]) + 1
		}
	}
	if idx < 0 {
		// No Evidence section found — append one at the end. This CREATES the section, so it is
		// never a block-level no-op.
		out := strings.TrimRight(remoteStr, "\n") + "\n\n## Evidence\n" + evidenceStr + "\n"
		return []byte(out), false
	}

	if evidenceEnd < 0 { // no later heading: the section runs to EOF
		evidenceEnd = len(remoteStr)
	}

	// Build the merged content: before Evidence + Evidence header + existing + new + after.
	existingEvidence := strings.TrimRight(remoteStr[idx+len(evidenceMarker):evidenceEnd], "\n")

	// Block-level idempotency: if the fresh block is already standing in the section, report it
	// so the flow can no-op WITHOUT a second fetch or any write. Decided on the content this
	// read already returned.
	alreadyPresent = blockAlreadyPresent(existingEvidence, evidenceStr)

	out := remoteStr[:idx] + evidenceMarker
	if existingEvidence != "" {
		out += existingEvidence + "\n"
		// A fresh block that opens its own table starts after a blank line, so a renderer reads
		// it as a new table, the way the lint does, rather than as rows of a table (or of the
		// pipe-less line closing one) the section already ends with.
		if opensTable(evidenceStr) {
			out += "\n"
		}
	}
	out += evidenceStr + "\n"
	if evidenceEnd < len(remoteStr) {
		out += remoteStr[evidenceEnd:]
	}

	return []byte(out), alreadyPresent
}

// opensTable reports whether block begins with a table header: a `|`-led line with a separator
// line under it, as the lint reads one.
func opensTable(block string) bool {
	lines := strings.SplitN(block, "\n", 3)
	return len(lines) >= 2 && strings.HasPrefix(strings.TrimSpace(lines[0]), "|") &&
		evidenceSeparatorRe.MatchString(strings.Trim(strings.TrimSpace(lines[1]), "|"))
}

// normalizeEvidenceText normalises a block or an Evidence section for the block-equivalence
// check: line endings collapse to "\n", trailing whitespace is trimmed per line, and trailing
// blank lines are dropped. Nothing looser — once these are applied the comparison stays exact,
// so a re-run on a different date or with a different runner (genuinely new text) still differs.
func normalizeEvidenceText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	for i, ln := range lines {
		lines[i] = strings.TrimRight(ln, " \t")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// blockAlreadyPresent reports whether the fresh Evidence block, after normalisation, is already
// standing at the tail of the existing ## Evidence section — a contiguous substring anchored at
// the section's end. The most-recently-appended block sits at that tail, so an exact re-run
// matches it, while:
//   - a PARTIAL re-run (a prefix of the standing block) does not reach the section's end and is
//     new content that lands;
//   - a block differing by even one character does not match and lands;
//   - a SUPERSET (the standing block plus new rows) is longer than the tail and lands, carrying
//     its whole fresh content unchanged.
//
// Anchoring at the end (rather than a match anywhere in the section) is what keeps the prefix
// case new content; a leading placeholder comment or an older block ahead of the tail is skipped
// by the same anchoring.
func blockAlreadyPresent(existingSection, freshBlock string) bool {
	section := normalizeEvidenceText(existingSection)
	block := normalizeEvidenceText(freshBlock)
	if block == "" {
		return false
	}
	return section == block || strings.HasSuffix(section, "\n"+block)
}
