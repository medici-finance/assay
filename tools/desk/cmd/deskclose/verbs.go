package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// The CLOSED mode set. Every place that needs the list derives it from here — the
// dispatcher, the usage text, the manifest row validator — so a mode cannot exist in
// one and not another.
const (
	modeDuplicate     = "duplicate"
	modeSuperseded    = "superseded"
	modeReviewRequest = "review-request"
	modeManifest      = "manifest"
)

func modes() []string {
	return []string{modeDuplicate, modeSuperseded, modeReviewRequest, modeManifest,
		modeSelfWithdraw, modeVerifyGateRefire, modeTriage}
}

func modeList() string { return strings.Join(modes(), " | ") }

// rowModes are the modes a manifest ROW may carry. `manifest` is not one of them: a
// manifest that could contain a manifest row is a recursion with a human authorization
// at only one level of it. Neither identity+structure lane (lanes.go: self-withdraw,
// verify-gate-refire) is one either: neither is a human-ruled batch primitive, so a
// manifest row cannot invoke one under a ruling that never named it as a granted lane.
func rowModes() []string { return []string{modeDuplicate, modeSuperseded, modeReviewRequest} }

// REST state_reason values. The gh CLI's "not planned" spelling is not an
// API value: the forge adapter sends these strings directly in the JSON body.
const (
	reasonNotPlanned = "not_planned"
	reasonCompleted  = "completed"
)

// valueFlags are the flags that consume the following argument, keyed by their BARE name
// (no leading dashes). The positional splitter needs them so `-R owner/repo 123` does not
// read the repo as the item number.
//
// Keying on the bare name — and matching a token by stripping its dashes in valueFlagName —
// is deliberate: Go's flag package treats `-by` and `--by` as the SAME flag, so the splitter
// has to as well. When it did not, an operator who wrote the single-dash spelling
// (`superseded <pr> -R … -by …`) tripped `flag needs an argument: -by`: the splitter did not
// recognise `-by` as value-consuming, failed to pair it with the value that WAS present, and
// then mis-read that value as a second positional. The failure looked "environmental" — it
// depended only on which dash spelling the caller happened to type — which is exactly the
// report on this lane. Recognising both spellings makes the split agree with how flag.Parse
// will read the same argv, in every argument order.
var valueFlags = map[string]bool{
	"R": true, "of": true, "by": true, "file": true, "rulings": true,
	"resume-from": true, "max-wait": true, "mined": true, "dispute": true,
	"kind": true, "by-kind": true, "of-kind": true, "because": true, "reason": true,
	"disposition": true, "tracker": true,
}

// valueFlagName reports the bare name of a value-consuming flag token, matching how flag.Parse
// reads it: one or two leading dashes are equivalent, and a `--flag=value` token carries its own
// value so it is NOT one that consumes the FOLLOWING argument. "" means the token is not a
// value-consuming flag (a bare positional, a boolean flag, or a `=`-joined value).
func valueFlagName(tok string) string {
	if !strings.HasPrefix(tok, "-") || strings.Contains(tok, "=") {
		return ""
	}
	name := strings.TrimLeft(tok, "-")
	if valueFlags[name] {
		return name
	}
	return ""
}

// numTokenRe recognises the positional item number in its accepted spellings: a bare number,
// `#N`, or the typed `!N` that names a merge request on a forge whose issues and changes are
// separate number sequences. The sigil is kept ON the token and parsed by
// deskkit.ParseItemRef — stripping it here would throw away the only thing that tells the two
// kinds apart.
// A repo-qualified spelling matches too, so it lands in the positional slot and is refused
// with a message that says the repository is named by -R — rather than falling through to the
// flag parser, which would report an argument-count error naming neither cause nor fix.
var numTokenRe = regexp.MustCompile(`^(?:[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)?[#!]?\d+$`)

// splitPositionals pulls bare item numbers out of an argv so the brief's documented
// shape (`deskclose duplicate -R <repo> <N> --of <M>`) parses. Go's flag package stops
// at the first non-flag token, which would silently drop every flag AFTER the number —
// and a dropped `--mined` is a mandatory assertion that quietly became optional.
func splitPositionals(args []string) (flags []string, positional []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if valueFlagName(a) != "" && i+1 < len(args) {
			flags = append(flags, a, args[i+1])
			i++
			continue
		}
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
			continue
		}
		if numTokenRe.MatchString(a) {
			positional = append(positional, a)
			continue
		}
		flags = append(flags, a)
	}
	return flags, positional
}

// common carries the flags every mode shares.
type common struct {
	repo    string
	dryRun  bool
	rulings string
	// kindFlag is the raw `--kind` value; kind is what it resolved to, together with any
	// sigil the item number itself carried. Empty means the caller stated no kind, which is
	// the correct answer on a forge with one number sequence and a refusal on one without.
	kindFlag string
	kind     deskkit.TargetKind
	// applyOverride records --force-scan-override for the outbound-write check every close
	// comment crosses (desktools-v2/10); called once the flags are parsed.
	applyOverride func() error
}

func (c *common) bind(fs *flag.FlagSet) {
	fs.StringVar(&c.repo, "R", "", "owner/repo")
	fs.BoolVar(&c.dryRun, "dry-run", false, "validate and read the remote; write nothing")
	fs.StringVar(&c.rulings, "rulings", defaultRulingsPath, "path to the rulings register carrying "+rulingID)
	fs.StringVar(&c.kindFlag, "kind", "",
		"which kind of object the item number names: issue | mr (pr is an alias of mr). "+
			"Equivalent to writing the number as `!N`; required only where a project carries both kinds at one number")
	c.applyOverride, _ = deskkit.RegisterOutboundOverride(fs, "deskclose", fs.Name())
}

// statedTargetKind resolves the kind of a TARGET reference from its own sigil and its kind
// flag, BEFORE any forge read. Doing it here rather than at the point of use means an
// unparseable reference or a sigil that contradicts its flag is refused pre-flight, with no
// request emitted and no partial write behind it.
func statedTargetKind(refName, ref, flagName, flagValue string) (deskkit.TargetKind, error) {
	parsed, err := deskkit.ParseItemRef(ref)
	if err != nil {
		return "", err
	}
	flagKind, ferr := parseKindFlag(flagName, flagValue)
	if ferr != nil {
		return "", ferr
	}
	return deskkit.ResolveStatedKind(refName, parsed, flagKind)
}

// parseKindFlag resolves a `--kind`-shaped flag value. An empty value is "unstated", which is
// a legitimate answer — the forge resolves it where it can. Anything else goes through the
// shared vocabulary so deskclose cannot accept a kind word its siblings reject.
func parseKindFlag(name, value string) (deskkit.TargetKind, error) {
	if strings.TrimSpace(value) == "" {
		return "", nil
	}
	k, err := deskkit.ParseTargetKind(value)
	if err != nil {
		return "", deskkit.Refused(fmt.Sprintf("refused: %s: %s", name,
			strings.TrimPrefix(err.Error(), "refused: ")))
	}
	return k, nil
}

// requireRepo applies the repo allowlist. The set is roster configuration read from
// outside every ref the tools evaluate; deskclose adds no list of its own and has no
// flag that widens it.
func requireRepo(repo string) error {
	if strings.TrimSpace(repo) == "" {
		return deskkit.Refused("refused: -R <owner/repo> is required")
	}
	if !deskkit.IsAllowedRepo(repo) {
		return deskkit.Refused(fmt.Sprintf(
			"refused: %s is not in the desk's allowed repo set %v — deskclose introduces no repo list of "+
				"its own and has no flag that widens one", deskkit.StripControl(repo), deskkit.AllowedRepos()))
	}
	return nil
}

// closeReq is one close, fully specified. Nothing downstream of applyClose consults a
// flag: every decision it makes is a field here or a value it fetched itself.
type closeReq struct {
	repo   string
	number int
	mode   string
	// kind is the kind of object `number` names, as the caller STATED it (`!N` or --kind),
	// or "" when they stated none. It selects the typed read; every write after that read
	// takes its kind from the object that was actually fetched, never from this field.
	kind deskkit.TargetKind
	// target is the canonical item this close points at (`--of` / `--by` / the PR ref
	// extracted from a review-request body). Empty only where the lane has none.
	target string
	// targetKind is the kind the caller stated for `target` (`--by !N` / --by-kind), or ""
	// when they stated none.
	targetKind deskkit.TargetKind
	// mined is the duplicate lane's mandatory "I checked for unique value first"
	// assertion, echoed verbatim into the close comment.
	mined  string
	dryRun bool
	g      grant
	// verdict, when set, is the two-role superseded lane's reviewer verdict, rendered
	// into the close comment as a machine-readable block (superseded.go).
	verdict *supersedeVerdict
	// crossRef, when set, is posted on the superseding TARGET before the close so the
	// record reads in both directions even if the close itself then fails.
	crossRef *crossRef
}

func (r closeReq) stateReason() string {
	if r.mode == modeReviewRequest {
		return reasonCompleted
	}
	return reasonNotPlanned
}

// ---------------------------------------------------------------- the verbs

func cmdDuplicate(args []string, out io.Writer) error {
	fs := flag.NewFlagSet(modeDuplicate, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var c common
	c.bind(fs)
	of := fs.String("of", "", "the canonical item this duplicates (N | #N | !N | owner/repo#N | owner/repo!N | web URL)")
	ofKindFlag := fs.String("of-kind", "", "which kind of object --of names: issue | mr (pr is an alias of mr)")
	mined := fs.String("mined", "", "one-line summary of the unique value folded into --of, or 'nothing-unique'")
	n, err := parseItemVerb(fs, args, &c)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*of) == "" {
		return deskkit.Refused("refused: duplicate requires --of <M>, the canonical item")
	}
	ofKind, err := statedTargetKind("--of", strings.TrimSpace(*of), "--of-kind", *ofKindFlag)
	if err != nil {
		return err
	}
	// --mined is mandatory and is checked BEFORE the lane refusal below, so the
	// contract stays enforced against the day the lane unlocks. A duplicate close
	// without a statement that the loser was mined for unique value first is the exact
	// content loss the two-role duplicate procedure exists to prevent.
	if strings.TrimSpace(*mined) == "" {
		return deskkit.Refused(
			"refused: duplicate requires --mined <summary> — a one-line statement of what unique value " +
				"was folded into the canonical item, or the literal 'nothing-unique'. It is echoed into " +
				"the close comment, so the claim is on the record and falsifiable.")
	}
	g, err := gateFor(&c)
	if err != nil {
		return err
	}
	// R-1 withdraws this lane from the desk. See supersedeMarker.
	if !g.DuplicateLaneGranted {
		return deskkit.Refused(fmt.Sprintf(
			"refused: the duplicate lane is NOT the desk's to run. %s leaves it with the "+
				"two-role duplicate procedure: a strong-tier worker reviews both items and folds "+
				"the loser's unique content into the FIRST-FILED survivor, and then a REVIEWER closes the "+
				"duplicate — only after agreeing the content moved. Two roles, and neither is a batch tool.\n"+
				"  Fold the content, then have the reviewer close %s#%d.\n"+
				"  This unlocks only if %s's sign-off says %q; accepting %s as written does not widen it.",
			rulingID, c.repo, n, rulingID, supersedeMarker, rulingID))
	}
	return applyClose(closeReq{
		repo: c.repo, number: n, mode: modeDuplicate, kind: c.kind,
		target: strings.TrimSpace(*of), targetKind: ofKind, mined: strings.TrimSpace(*mined),
		dryRun: c.dryRun, g: g,
	}, out)
}

// cmdSuperseded is the TWO-ROLE lane (superseded.go). The flags are the same for both
// roles; which half runs is decided by the token in use, never by a flag. --dispute is
// the reviewer's disagreement and is refused under a worker token.
func cmdSuperseded(args []string, out io.Writer) error {
	fs := flag.NewFlagSet(modeSuperseded, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var c common
	c.bind(fs)
	by := fs.String("by", "", "the issue or change that supersedes this item "+
		"(N | #N | !N | owner/repo#N | owner/repo!N | web URL)")
	byKindFlag := fs.String("by-kind", "", "which kind of object --by names: issue | mr (pr is an alias of mr). "+
		"Equivalent to writing it as `!N`")
	dispute := fs.String("dispute", "", "reviewer role only: dispute the standing proposal for this reason — applies "+
		labelNeedsDecision+" and never closes")
	n, err := parseItemVerb(fs, args, &c)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*by) == "" {
		return deskkit.Refused("refused: superseded requires --by <ref> (an issue or change). " +
			deskkit.TypedRefForms())
	}
	byKind, err := statedTargetKind("--by", strings.TrimSpace(*by), "--by-kind", *byKindFlag)
	if err != nil {
		return err
	}
	return runSupersededLane(c, n, strings.TrimSpace(*by), byKind, *dispute, out)
}

func cmdReviewRequest(args []string, out io.Writer) error {
	fs := flag.NewFlagSet(modeReviewRequest, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var c common
	c.bind(fs)
	n, err := parseItemVerb(fs, args, &c)
	if err != nil {
		return err
	}
	// The ruling and the item do not need each other (ahead.go).
	askRuling(c.rulings)
	if len(asked) > 0 {
		ask(c.repo, askedFor{op: opItem, n: n, kind: c.kind})
	}
	g, err := gateFor(&c)
	if err != nil {
		return err
	}
	return applyClose(closeReq{
		repo: c.repo, number: n, mode: modeReviewRequest, kind: c.kind, dryRun: c.dryRun, g: g,
	}, out)
}

// parseItemVerb parses the flags + the single positional item number the three
// item-level verbs share, and applies the repo allowlist.
func parseItemVerb(fs *flag.FlagSet, args []string, c *common) (int, error) {
	flags, pos := splitPositionals(args)
	if err := fs.Parse(flags); err != nil {
		return 0, deskkit.Refused(fs.Name() + ": " + err.Error())
	}
	if err := c.applyOverride(); err != nil {
		return 0, err
	}
	pos = append(pos, fs.Args()...)
	if len(pos) != 1 {
		return 0, deskkit.Refused(fmt.Sprintf(
			"refused: %s takes exactly one item number, got %d %v", fs.Name(), len(pos), pos))
	}
	ref, err := deskkit.ParseItemRef(pos[0])
	if err != nil {
		return 0, err
	}
	if ref.Repo != "" {
		return 0, deskkit.Refused(fmt.Sprintf(
			"refused: the item number takes no owner/repo prefix (%s) — the repository is named by -R",
			deskkit.StripControl(pos[0])))
	}
	flagKind, kerr := parseKindFlag("--kind", c.kindFlag)
	if kerr != nil {
		return 0, kerr
	}
	kind, kerr := deskkit.ResolveStatedKind("the item number", ref, flagKind)
	if kerr != nil {
		return 0, kerr
	}
	c.kind = kind
	if err := requireRepo(c.repo); err != nil {
		return 0, err
	}
	return ref.Number, nil
}

// gateFor runs the ruling gate once per process. Every mode goes through it, so there
// is no verb that can reach a write without a fetched-and-verified human artifact
// behind it.
var cachedGrant *grant

func gateFor(c *common) (grant, error) {
	if cachedGrant != nil {
		return *cachedGrant, nil
	}
	g, err := authorize(c.rulings)
	if err != nil {
		return grant{}, err
	}
	cachedGrant = &g
	return g, nil
}

// ---------------------------------------------------------------- the close itself

// applyClose is the single path to a close. All four modes funnel through it, so a
// precondition added here cannot be missing from one lane.
//
// Order matters and is fixed:
//
//  1. read the item              — a read failure is exit 6, never an assumption
//  2. idempotent no-op           — already closed is success, so a resumed run is safe
//  3. decision-label refusal     — before any lane logic, in every mode
//  4. lane preconditions         — merged-not-closed, disposition record, target state
//  5. comment (charged write)    — the trail lands BEFORE the close
//     5b. cross-reference           — two-role superseded lane only: the back-reference on
//     the target, also BEFORE the close
//  6. close   (charged write)
//  7. postcondition             — the item is RE-READ and must read closed; a close the
//     re-read contradicts is exit 6 plus a filed repair issue (postcondition.go)
//
// Step 2 is the BENIGN replay: the effect is already present, proven by step 1's read, so
// nothing is written. It is not the no-op shape step 7 catches — a close THIS run claimed
// whose effect the re-read shows ABSENT — which is a failure, never success.
//
// Steps 5 and 6 are two charged writes per item. That is the budget arithmetic the
// manifest loop is bounded by, and it is deliberate: the comment is what makes a wrong
// batch auditable and reversible. Only when step 7 fails does a third charged write follow —
// the repair issue, gated and audited like the other two (closeRefused) — and that row then
// stops the batch, since a failed close is a hard error.
func applyClose(r closeReq, out io.Writer) error {
	a := &auditCtx{verb: r.mode, repo: r.repo, number: r.number}

	it, err := fetchItem(r.repo, r.number, r.kind)
	if err != nil {
		a.log(deskkit.ResultUnwritten, err.Error())
		return err
	}
	a.title = it.Title
	// Every write below addresses the object that was READ, so its kind comes from the read
	// rather than from what the caller said it would be.
	itemKind := labelTargetOf(it)

	// Benign replay: the effect is already present (proven by the read above). Distinct from
	// the no-op shape the postcondition fails on — see step 7 and postcondition.go.
	if it.closed() {
		a.log(deskkit.ResultNoop, "already closed — idempotent no-op")
		fmt.Fprintf(out, "noop\t%s\talready closed\n", itemRef(r.repo, r.number, itemKind))
		return nil
	}
	if err := refuseDecisionItem(r.repo, it); err != nil {
		a.log(deskkit.ResultRefused, err.Error())
		return err
	}

	target, disp, err := verifyLane(&r, it)
	if err != nil {
		a.log(resultFor(err), err.Error())
		return err
	}
	r.target = target
	body := closeComment(r, it, disp)

	if r.dryRun {
		// ResultDryRun is emitted only from a path that provably performed no outward
		// write, and the flag that selects it is the flag that suppresses the write.
		a.log(deskkit.ResultDryRun, "dry-run: verified, wrote nothing")
		fmt.Fprintf(out, "dry-run\t%s\t%s\ttarget=%s\n", itemRef(r.repo, r.number, itemKind), r.mode, r.target)
		fmt.Fprintln(out, body)
		return nil
	}

	if err := allowWrite(r.repo, r.number); err != nil {
		a.log(deskkit.ResultRateLimited, err.Error())
		return err
	}
	if err := postComment(r.repo, r.number, itemKind, body); err != nil {
		a.log(deskkit.ResultUnverifiable, err.Error())
		return err
	}
	a.log(deskkit.ResultOK, "posted the pre-close comment")

	if r.crossRef != nil {
		if err := allowWrite(r.crossRef.repo, r.crossRef.number); err != nil {
			a.log(deskkit.ResultRateLimited, "comment posted, cross-reference and close deferred: "+err.Error())
			return err
		}
		if err := postComment(r.crossRef.repo, r.crossRef.number, r.crossRef.kind, r.crossRef.body); err != nil {
			a.log(deskkit.ResultUnverifiable, err.Error())
			return err
		}
		a.log(deskkit.ResultOK, fmt.Sprintf("posted the back-reference on %s#%d", r.crossRef.repo, r.crossRef.number))
	}

	if err := allowWrite(r.repo, r.number); err != nil {
		// The comment landed and the close did not. That is the resumable state by
		// design: re-running re-posts a comment and closes, and the close is what the
		// idempotency check keys on.
		a.log(deskkit.ResultRateLimited, "comment posted, close deferred: "+err.Error())
		return err
	}
	if err := closeItem(r.repo, r.number, itemKind, r.stateReason(), true); err != nil {
		// The comment (and any cross-reference) already landed; the close did not — either the
		// close call refused, or the read-back did not show the item closed. This is the
		// silent-success bug's exact scenario, and it must NEVER report success: a comment-only
		// outcome is a PARTIAL, exit 6, with the forge's own words carried through the error
		// chain (Error() appends the cause, so it is stated once).
		return closeRefused(a, r.repo, r.number, err)
	}
	a.log(deskkit.ResultOK, fmt.Sprintf("closed as %s via lane %s (target %s)", r.stateReason(), r.mode, r.target))
	fmt.Fprintf(out, "closed\t%s\t%s\ttarget=%s\treason=%s\n", itemRef(r.repo, r.number, itemKind), r.mode, r.target, r.stateReason())
	return nil
}

// verifyLane applies the per-lane preconditions and returns the resolved target plus
// any disposition record consulted.
//
// The target it returns is CANONICAL — rendered from the parsed reference
// (resolvedRef.String), never the text the caller, a manifest row or a record supplied.
// applyClose echoes it into the close comment, the dry-run and close receipts and the
// audit detail, so this is the one choke point between a target's source text and every
// place a target is printed.
func verifyLane(r *closeReq, it item) (string, dispositionRead, error) {
	var disp dispositionRead
	target := r.target
	targetKind := r.targetKind
	var resolved *resolvedRef

	if r.mode == modeReviewRequest {
		n, err := extractPRRef(r.repo, it)
		if err != nil {
			return "", disp, err
		}
		// The ref came out of the issue BODY, where `#N` is how a human writes a pull
		// request. The lane then requires that target to be a MERGED pull request, so the
		// kind is not a guess here — it is the lane's own precondition, stated.
		target = fmt.Sprintf("#%d", n)
		targetKind = deskkit.TargetChange
	}

	// A PULL REQUEST being closed must already carry a terminal disposition record.
	// deskclose supplies the human authorization and the execution; the FINDING is the
	// worker's, recorded by deskdisposition.
	if it.isPR() {
		d, err := requireTerminalDisposition(r.repo, r.number, target)
		if err != nil {
			return "", disp, err
		}
		disp = d
		if target == "" {
			// The record's Evidence becomes the target only through its parse: it is text
			// any commenter can have written, so it is re-rendered (or refused without being
			// repeated), never carried onward as written.
			if _, ok := parseRef(d.Record.Evidence); !ok {
				return "", disp, deskkit.Refused(fmt.Sprintf(
					"refused: the disposition record on %s#%d names Evidence that does not parse as a whole "+
						"item reference, so it cannot stand in for a target. The value is not repeated here; "+
						"declare the target, or re-record the disposition with a reference.",
					r.repo, r.number))
			}
			target = echoRef(r.repo, d.Record.Evidence)
		}
	}

	// Lanes 2 and 3 require the referenced PR to be genuinely MERGED. A ref that names
	// an ISSUE skips this check — an issue cannot merge — so the ref kind is resolved
	// first, and an unresolvable ref is a refusal rather than a skipped check.
	if r.mode == modeSuperseded || r.mode == modeReviewRequest {
		tr, err := resolveRef(r.repo, target, targetKind)
		if err != nil {
			return "", disp, err
		}
		resolved = &tr
		askMergedTarget(tr)
		refItem, err := fetchItem(tr.repo, tr.number, tr.kind)
		if err != nil {
			return "", disp, err
		}
		// The back-reference is posted on THIS object, so it is written with the kind the
		// object turned out to be — read, not assumed.
		if r.crossRef != nil {
			r.crossRef.kind = labelTargetOf(refItem)
		}
		if refItem.isPR() {
			if err := requireMergedPR(tr.repo, tr.number); err != nil {
				return "", disp, err
			}
		} else if r.mode == modeReviewRequest {
			return "", disp, deskkit.Refused(fmt.Sprintf(
				"refused: %s#%d is an issue, not a pull request — the review-request lane closes on a "+
					"MERGED PR and nothing else", tr.repo, tr.number))
		}
	}

	if r.mode == modeDuplicate {
		tr, err := resolveRef(r.repo, target, targetKind)
		if err != nil {
			return "", disp, err
		}
		resolved = &tr
		refItem, err := fetchItem(tr.repo, tr.number, tr.kind)
		if err != nil {
			return "", disp, err
		}
		if refItem.closed() && !refItem.isPR() {
			return "", disp, deskkit.Refused(fmt.Sprintf(
				"refused: the canonical item %s#%d is itself closed — folding a duplicate into a closed "+
					"issue retires both", tr.repo, tr.number))
		}
	}
	if resolved == nil {
		if strings.TrimSpace(target) == "" {
			return "", disp, nil
		}
		// A lane that did not resolve its target above still never echoes it raw.
		tr, err := resolveRef(r.repo, target, targetKind)
		if err != nil {
			return "", disp, err
		}
		resolved = &tr
	}
	return resolved.String(), disp, nil
}

// resolvedRef is one target reference after parsing: where it lives, which number it is,
// and the kind the caller STATED for it ("" = unstated, resolved by the forge).
type resolvedRef struct {
	repo   string
	number int
	kind   deskkit.TargetKind
}

// String renders the reference canonically: repository-qualified, in the sigil the
// serving forge writes that object with (itemRef).
func (t resolvedRef) String() string {
	return itemRef(t.repo, t.number, t.kind)
}

// resolveRef turns any accepted reference form — `N`, `#N`, `!N`, `owner/repo#N`,
// `owner/repo!N`, or the object's web URL — into a resolvedRef, defaulting the repo to the
// item's own and folding in a kind the caller stated separately (`--by-kind`). An
// unparseable ref is a refusal: deskclose never proceeds on a target it could not identify,
// and a ref whose sigil and whose kind flag disagree is a refusal too rather than a pick.
func resolveRef(defaultRepo, ref string, statedKind deskkit.TargetKind) (resolvedRef, error) {
	parsed, err := deskkit.ParseItemRef(ref)
	if err != nil {
		return resolvedRef{}, err
	}
	kind, kerr := deskkit.ResolveStatedKind(ref, parsed, statedKind)
	if kerr != nil {
		return resolvedRef{}, kerr
	}
	repo := parsed.Repo
	if repo == "" {
		repo = defaultRepo
	}
	if err := requireRepo(repo); err != nil {
		return resolvedRef{}, err
	}
	return resolvedRef{repo: repo, number: parsed.Number, kind: kind}, nil
}

// closeComment renders the trail. It names the lane, the canonical target and the
// authorizing ruling artifact, so a reader of the closed item can check the authority
// rather than take the tool's word for it.
func closeComment(r closeReq, it item, d dispositionRead) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Closing via the **%s** lane.\n\n", r.mode)
	fmt.Fprintf(&b, "- Canonical target: %s\n", deskkit.StripControl(r.target))
	fmt.Fprintf(&b, "- State reason: %s\n", r.stateReason())
	fmt.Fprintf(&b, "- Authorizing ruling: %s — %s\n", rulingID, r.g.SignOffURL)
	if r.mined != "" {
		fmt.Fprintf(&b, "- Mined for unique value first: %s\n", deskkit.StripControl(r.mined))
	}
	if d.Record.Verdict != "" {
		fmt.Fprintf(&b, "- Disposition record: %s — evidence %s (recorded %s by %s)\n",
			renderRecordField(d.Record.Verdict), echoRef(r.repo, d.Record.Evidence),
			renderRecordField(d.Record.RecordedAt), renderRecordField(d.Record.RecordedBy))
	}
	if r.verdict != nil {
		fmt.Fprintf(&b, "- Two-role verdict: **%s** — proposed by %s, confirmed by %s\n\n",
			r.verdict.kind, deskkit.StripControl(r.verdict.proposal.Author), deskkit.StripControl(r.verdict.by))
		b.WriteString(r.verdict.block())
	}
	b.WriteString("\nThis close is the propagation of a human-authorized event, not a judgement by the " +
		"tool that performed it. If it is wrong, reopen it — nothing here is irreversible, and the " +
		"lane, the target and the authorizing artifact are all named above so the decision is auditable.\n")
	return b.String()
}

func resultFor(err error) string {
	switch {
	case deskkit.IsRefused(err):
		return deskkit.ResultRefused
	case deskkit.IsRateLimited(err):
		return deskkit.ResultRateLimited
	case deskkit.IsDisabled(err):
		return deskkit.ResultDisabled
	default:
		return deskkit.ResultUnwritten
	}
}

// ---------------------------------------------------------------- audit

type auditCtx struct {
	verb   string
	repo   string
	number int
	title  string
}

func (a *auditCtx) log(result, detail string) {
	n := a.number
	_ = deskkit.Log(deskkit.Entry{
		Tool:       toolName,
		Verb:       a.verb,
		Result:     result,
		Detail:     deskkit.StripControl(detail),
		Repo:       a.repo,
		PR:         &n,
		Title:      a.title,
		ArgsDigest: deskkit.ArgsDigest(os.Args[1:]),
	})
}
