package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/claimref"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
	"github.com/medici-finance/assay/rebuild/internal/verifier"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

const homeNameMax = 64

var (
	itemKey    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,127}$`)
	homeName   = regexp.MustCompile(fmt.Sprintf(`^[A-Za-z0-9][A-Za-z0-9._-]{0,%d}$`, homeNameMax-1))
	branchName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)
)

// plan is a dispatch whose every input was found good before anything was touched.
type plan struct {
	repo, branch, name string // name is the worktree's
	detached           bool
	role               string // the agent's own, with the identity its commits carry
	userName, email    string
	dl                 deliverable
	siblings           []string // repositories the brief of a verifier reads beside its own

	claimKey, claimRepo string // claimRepo is where the claim lands
	claimKind, kind     forge.Kind
	claimStore          string
	claimTool, hint     string // hint is how a prompt spells the claim tool
	claimScript         bool

	keyBrief, keyShown         string // the brief the item key names
	gateHuman                  bool
	decisionRepo, decisionTool string
	ruling                     *ruled

	home        string // the operator's, in a dry run
	resume      *resumed
	context     *pickup // the receipt of a context pickup
	receipts    []receiptHandoff
	followUp    int // the merged change this work follows
	partial     bool
	rules       *rules
	round       round
	prepared    *prepared
	attested    *change.WorkerRun
	record      int // the issue of attested
	recordURL   string
	child       perfrec.Context
	outcomeRepo forge.Resolution
	outcomeDir  string
	packet      string
	performance string
	tracking    string // the verifier's own clone of the tracking repository
	trackingAt  string
}

func newPlan(o *options) (p *plan, err error) {
	p = &plan{}
	if o.observation != "" && (o.kit != "review" || o.pr <= 0) {
		return p, kit.Refused("--observation requires --kit review and --pr")
	}
	if o.kit == "verifier" {
		role, _, err := cred.SessionRole(tool)
		if err != nil {
			return p, err
		}
		if role != dispatcherRole && role != verifierRole {
			return p, kit.Refused("verifier dispatch requires a dispatching desk session")
		}
		if o.model == "" || o.brief == "" || o.pr != 0 {
			return p, kit.Refused("verifier dispatch requires explicit --model and a source brief; --pr is not a pre-work attestation target")
		}
	}
	if err := o.targetShape(); err != nil {
		return p, err
	}
	switch {
	case strings.TrimSpace(o.worktree) != "" && !o.dryRun:
		return p, refuse(stepWorktree, "--worktree is accepted only with --dry-run. A real dispatch names the home worktree "+
			"deskwt printed and nothing else; an operator-stated path must not override that placement.")
	case o.review() && strings.TrimSpace(o.branch) != "":
		return p, kit.Refused("--branch is not accepted with --kit review: reviewer worktrees are detached")
	case !itemKey.MatchString(o.item):
		return p, refuse(stepClaim, "%q is not a usable item key (letters, digits, dot, dash, underscore, slash; no "+
			"leading dash). The claim key is derived from it by a fixed rule every desk shares, so a key "+
			"outside this alphabet is one another desk would not derive the same claim from — and a claim "+
			"that does not collide is not a claim.", o.item)
	case canonicalTier(o.tier) == "":
		return p, refuse(stepStamp, "--tier %q is outside the tier vocabulary (%s). The tier is an attestation of what was "+
			"launched, so an unrecognised value must not be recorded as though it meant something.",
			o.tier, strings.Join(change.Tiers, "|"))
	}
	wants, id, err := o.namedBrief()
	if err != nil {
		return p, err
	}
	if err := p.identify(o); err != nil {
		return p, err
	}
	if err := o.checkAttestation(); err != nil {
		return p, err
	}
	if o.rework && o.kit != "worker" {
		return p, refuse(stepClaim, "--rework is a fresh implementer dispatch of a rework row and needs --kit worker, not %q.", o.kit)
	}
	if o.rework && o.pr != 0 {
		return p, refuse(stepClaim, "--rework and --pr contradict each other — --pr resumes an OPEN PR, --rework follows up a "+
			"MERGED one on a new branch. Pass one.")
	}
	if p.dl, err = o.deliverable(); err != nil {
		return p, err
	}
	if err := p.admitBrief(o, wants, id); err != nil {
		return p, err
	}
	if o.kit == "verifier" && p.dl.crosses(o.root) {
		if err := outsideRepositories(o.emitted()); err != nil {
			return p, err
		}
	}
	if err := p.aim(o); err != nil {
		return p, err
	}
	if err := p.nameHome(o); err != nil {
		return p, err
	}
	if err := p.findTools(o); err != nil {
		return p, err
	}
	if f := strings.TrimSpace(o.promptFile); f != "" {
		dir := filepath.Dir(f)
		if fi, err := os.Stat(dir); err != nil {
			return p, refuse(stepPrompt, "--prompt-file %q names a directory that does not exist (%s).", f, dir)
		} else if !fi.IsDir() {
			return p, refuse(stepPrompt, "--prompt-file %q sits under %s, which is not a directory.", f, dir)
		}
		if fi, err := os.Stat(f); err == nil && fi.IsDir() {
			return p, refuse(stepPrompt, "--prompt-file %q is a directory; name a file (the prompt is written beside it as <name>%s).",
				f, emittedSuffix)
		}
	}
	if strings.TrimSpace(o.worktree) != "" {
		if p.home, err = operatorHome(o.root, o.worktree); err != nil {
			return p, err
		}
	}
	p.rules, err = loadRules(o)
	return p, err
}

// identify checks the kit and finds the role and the commit identity its agent works under.
func (p *plan) identify(o *options) (err error) {
	text, err := kitText(o.kit)
	if err != nil {
		return err
	}
	if o.review() {
		for _, lane := range append([]string{""}, reviewLanes...) {
			if _, err := reviewKit.cut(text, lane); err != nil {
				return err
			}
		}
	}
	if _, err := readKit("common", "common-clauses"); err != nil {
		return err
	}
	if p.role = kitRole(o.kit); p.role == "" {
		return refuse(stepWorktree, "--kit %q maps to no dispatched-agent identity role — this is a build defect (the kit "+
			"vocabulary is closed and was already validated), not a caller error.", o.kit)
	}
	if p.userName, p.email, err = kit.RoleCommitIdentity(p.role); err != nil {
		return refuse(stepWorktree, "--kit %s dispatches under the %s role, but that role has no commit identity in the roster "+
			"(%s), so the agent's worktree would INHERIT the dispatching desk's identity and misattribute every "+
			"Evidence Runner cell — refusing rather than stamping or inheriting a wrong identity. %v",
			o.kit, p.role, kit.EnvTrustedBotSlugs, err)
	}
	if strings.TrimSpace(o.model) != "" {
		if _, err := stampKind(o).Labels(o.model, o.tier); err != nil {
			return refuse(stepStamp, "%v", err)
		}
	}
	return nil
}

func kitRole(name string) string {
	switch k := strings.ToLower(strings.TrimSpace(name)); k {
	case "worker", "worker-objective":
		return workerRole
	case "review":
		return reviewerRole
	case "verifier":
		return verifierRole
	}
	return ""
}

// aim settles which repository the work lands in, and which holds the claim under which key.
func (p *plan) aim(o *options) (err error) {
	if p.repo = p.dl.repo; !p.dl.active {
		if p.repo, err = o.targetRepo(); err != nil {
			return err
		}
	}
	if o.targeted() {
		if err := p.checkTarget(o); err != nil {
			return err
		}
	}
	if !kit.IsAllowedRepo(p.repo) {
		return refuse(stepClaim, "%s is not in the desk repo set — this verb dispatches work only into repos the desk "+
			"is rostered to act on.", p.repo)
	}
	path := strings.ReplaceAll(strings.Trim(o.item, "/"), "/", "--")
	p.claimRepo, p.claimKey = p.repo, kit.RepoShortLabel(p.repo)+"--"+path
	if workref.Negotiated(o.item) || strings.Contains(o.item, ":") || strings.Contains(o.item, "--") {
		p.claimKey = o.item
	}
	if p.dl.active && p.dl.home != "" && !strings.Contains(o.item, "--") {
		p.claimKey = p.dl.home + "--" + path
		if !itemKey.MatchString(p.claimKey) {
			return refuse(stepClaim, "the cross-repo claim key %q is outside the item-key grammar, so it is not handed to the "+
				"claim tool. Nothing was claimed.", p.claimKey)
		}
	}
	if o.review() && o.pr > 0 {
		if err := claimref.CheckReviewKey(p.claimKey, p.repo, o.pr); err != nil {
			return err
		}
	}
	split := p.dl.crosses(o.root)
	if o.verifier() && split {
		if p.outcomeRepo, err = trackingTarget(o, &p.dl); err != nil {
			return err
		}
		p.claimRepo, p.claimKind = p.outcomeRepo.Repo.Slug(), p.outcomeRepo.Kind
		if !kit.IsAllowedRepo(p.claimRepo) {
			return refuse(stepClaim, "the tracking repo %s is not in the desk repo set — a cross-repository verifier "+
				"claims there, so it must be rostered. Nothing was claimed.", p.claimRepo)
		}
	}
	store, err := claimref.Resolve(p.claimRepo, nil)
	if err != nil {
		return unsure(stepClaim, err, "no dispatch claim can be taken for %s — the claim store did not resolve. Nothing was "+
			"claimed, cut or minted.", p.claimRepo)
	}
	p.claimStore = store.Label()
	if store.Notice != "" {
		note("%s", store.Notice)
	}
	if p.detached = o.review() || o.verifier(); p.detached {
		if strings.TrimSpace(o.branch) != "" {
			return refuse(stepWorktree, "--branch is not accepted with --kit %s — its worktree is cut DETACHED "+
				"off origin/main and never touches a feature branch.", o.kit)
		}
		target, err := targetForge(p.repo, o.root)
		if err != nil {
			return err
		}
		if p.kind = target.Kind; o.verifier() && !split {
			p.outcomeRepo = target
		}
		return nil
	}
	if p.branch = o.branch; p.branch == "" && o.pr == 0 {
		p.branch = "feat/" + segment(o.item)
	}
	if p.branch != "" && (!branchName.MatchString(p.branch) || strings.Contains(p.branch, "..")) {
		return refuse(stepWorktree, "--branch %q is not a plain branch name (letters, digits, dot, dash, underscore, "+
			"slash; no leading dash, no '..'), so the worktree verb would refuse it.", p.branch)
	}
	return nil
}

// targetRepo is --repo, or what --root's origin names.
func (o *options) targetRepo() (string, error) {
	if s := strings.TrimSpace(o.repo); s != "" {
		return s, nil
	}
	r := call(o.root, nil, "git", "remote", "get-url", "origin")
	if r.Failed() {
		return "", r.FailVerbatim(kit.ExitUnverifiable, fmt.Sprintf("step %s: cannot read origin's URL in %s (%s) — pass --repo "+
			"<owner/name>. An item dispatched into the wrong repo is work nobody asked that repo for.", stepClaim, o.root, r.Said()))
	}
	slug := slugOf(r.Stdout)
	if slug == "" {
		return "", unsure(stepClaim, nil, "origin %q does not parse to an owner/name — pass --repo <owner/name>.", forge.RedactUserinfo(r.Stdout))
	}
	return slug, nil
}

// segment spells an item key as one part of a path.
func segment(item string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.Trim(item, "/"), "/", "-"), "..", "-")
}

// nameHome names the worktree: fresh for each review, and the session's own for other work.
func (p *plan) nameHome(o *options) error {
	base := segment(o.item)
	if o.verifier() {
		base = "verify-" + base
	}
	if !homeName.MatchString(base) {
		return refuse(stepWorktree, "the item key %q does not reduce to a usable worktree name — pass --branch and a key that does.", o.item)
	}
	if o.review() {
		nonce := make([]byte, 8)
		if _, err := rand.Read(nonce); err != nil {
			return kit.Unverifiable("cannot allocate a fresh reviewer worktree name; nothing was claimed", err)
		}
		const room = homeNameMax - len("review-") - 1 - 16
		p.name = "review-" + base[:min(len(base), room)] + "-" + hex.EncodeToString(nonce)
		return nil
	}
	session := ""
	for _, env := range []string{"DESK_SESSION", "CLAUDE_SESSION_ID"} {
		if s := strings.TrimSpace(os.Getenv(env)); session == "" && homeName.MatchString(s) {
			session = s
		}
	}
	var err error
	if p.name, err = sessionHome(base, session); err != nil {
		return refuse(stepWorktree, "%v; nothing was claimed.", err)
	}
	if o.verifier() {
		if p.siblings, err = siblings(o); err != nil {
			return refuse(stepWorktree, "the brief's declared files do not parse (%v), so its "+
				"sibling repositories cannot be snapshotted; nothing was claimed.", err)
		}
	}
	return nil
}

// sessionHome joins an item and a session. An item too long for that is cut and told apart by a digest of the whole.
func sessionHome(base, session string) (string, error) {
	if session == "" {
		return base, nil
	}
	if full := base + "-" + session; homeName.MatchString(full) {
		return full, nil
	}
	tag := kit.Sha256Hex([]byte(base))[:8]
	keep := homeNameMax - len(session) - len(tag) - 2
	if keep < 1 {
		return "", fmt.Errorf("the session id %q (%d characters) leaves no room for the item in a "+
			"%d-character worktree name, so no session-unique name fits; use a shorter $DESK_SESSION", session, len(session), homeNameMax)
	}
	name := base[:min(keep, len(base))] + "-" + tag + "-" + session
	if !homeName.MatchString(name) {
		return "", fmt.Errorf("the shortened worktree name %q is outside the worktree-name grammar", name)
	}
	return name, nil
}

// siblings are the other repositories that the brief's file list names.
func siblings(o *options) (out []string, err error) {
	text := o.readBrief()
	if text == "" {
		return nil, nil
	}
	files, err := briefdoc.DeclaredFileLocations(text)
	if err != nil {
		return nil, err
	}
	found := map[string]bool{}
	for _, f := range files {
		if name, _, ok := briefdoc.SiblingDeclaration(f.Path); ok {
			found[name] = true
		}
	}
	return kit.SortedKeys(found), nil
}

// findTools finds what takes the claim and, for a gated item, what ensures its decision issue.
func (p *plan) findTools(o *options) error {
	root := o.root
	if s := strings.TrimSpace(o.claimRoot); s != "" {
		root = absolute(s)
		if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
			return refuse(stepClaim, "--claim-root %q is not a directory this verb can read — it must name the checkout "+
				"that carries %s.", s, claimScript)
		}
	}
	tried := func(rel, binary string) string {
		under := "under --root, since no --claim-root was given"
		if strings.TrimSpace(o.claimRoot) != "" {
			under = "under --claim-root, which is authoritative: --root is not consulted when it is given"
		}
		return fmt.Sprintf("the pure-Go %s binary is not on PATH, and %s is not present (%s)", binary,
			absolute(filepath.Join(root, filepath.FromSlash(rel))), under)
	}
	elsewhere := " — if the item's repo does not carry the consumer scripts (they are centralized), " +
		"point --claim-root at the checkout that does; --root stays the item's own repo"
	if strings.TrimSpace(o.claimRoot) != "" {
		elsewhere = ""
	}
	script := filepath.Join(root, filepath.FromSlash(claimScript))
	_, err := installed(claimBinary)
	switch {
	case err == nil:
		p.claimTool, p.hint = claimBinary, claimBinary
	case exists(script):
		p.claimTool, p.claimScript, p.hint = script, true, claimScript
		if strings.TrimSpace(o.claimRoot) != "" {
			p.hint = script
		}
	default:
		return unsure(stepClaim, err, "no claim tool is available — %s, so no durable claim can be taken. A claim this "+
			"verb cannot place is NOT permission to proceed: a machine-local lock would serialise two "+
			"dispatchers on one machine and nothing at all across two, which is the case that "+
			"double-dispatches%s.", tried(claimScript, claimBinary), elsewhere)
	}
	if o.gateHuman && strings.TrimSpace(o.brief) == "" {
		return refuse(stepDecision, "--gate-human needs --brief <path> — the decision issue's content is DERIVED from "+
			"the item's own specification, never invented by the dispatcher.")
	}
	p.gateHuman = o.gateHuman || p.gateHuman
	if !p.gateHuman && p.keyBrief == "" && strings.TrimSpace(o.brief) == "" {
		if p.keyBrief, p.keyShown, err = o.keyBrief(); err != nil {
			return err
		}
	}
	g := p.gated(o)
	p.gateHuman = p.gateHuman || strings.TrimSpace(g.brief) != "" && g.gatesHuman()
	if !p.gateHuman {
		return nil
	}
	if p.decisionRepo, err = p.dl.decisionRepo(o.root, p.repo); err != nil {
		return err
	}
	script = filepath.Join(root, filepath.FromSlash(decisionScript))
	_, err = installed(decisionBinary)
	switch {
	case err == nil:
		p.decisionTool = decisionBinary
	case exists(script):
		p.decisionTool = script
	default:
		return unsure(stepDecision, err, "no decision helper is available, so the human-decision gate cannot be ensured — %s. "+
			"Dispatching a human-gated item with nothing in front of the human is the failure this "+
			"gate exists to close, so this refuses rather than skip the gate%s. Installing desk-tools "+
			"puts %s on PATH.", tried(decisionScript, decisionBinary), elsewhere, decisionBinary)
	}
	if p.ruling, err = findRuling(g); err != nil || p.ruling == nil {
		return err
	}
	if _, err := installed(statusgen); err != nil {
		return unsure(stepDecision, err, "%s records a ruling, but %s is not on PATH, so the ruling cannot be corroborated — "+
			"this refuses rather than take the ruling on the brief's word. Nothing was claimed.", p.ruling.where(g.shown()), statusgen)
	}
	return nil
}

// The admission of a verifier at the head of a change that is not merged yet.

func (o *options) target() verifier.HeadTarget {
	return verifier.HeadTarget{Change: o.targetChange, Head: o.targetHead}
}

func (o *options) targetShape() error {
	switch {
	case !o.targeted():
		return nil
	case !o.verifier():
		return kit.Refused("--target-change/--target-head are accepted only with --kit verifier")
	case o.crossRepo:
		return kit.Refused("a pre-merge verifier target is never admitted with --cross-repo")
	}
	if why := o.target().Problem(); why != "" {
		return kit.Refused(why)
	}
	return nil
}

func (p *plan) checkTarget(o *options) error {
	if p.dl.crosses(o.root) {
		return kit.Refused("a pre-merge verifier target is never admitted for a cross-repository brief")
	}
	if err := verifier.PremergeAllowed(p.repo); err != nil {
		return err
	}
	if r := call(o.root, nil, "git", "rev-parse", "--verify", "--quiet", o.targetHead+"^{commit}"); r.Failed() {
		return unsure(stepWorktree, nil, "change %d's head %s is not in %s — fetch the change head first; deskdispatch never fetches it",
			o.targetChange, o.targetHead, o.root)
	}
	return verifier.PremergeRunner()
}

// base names what a detached worktree is cut off.
func (o *options) base() string {
	if o.targeted() {
		return fmt.Sprintf("change %d head %s", o.targetChange, strings.TrimSpace(o.targetHead))
	}
	return "origin/main"
}
