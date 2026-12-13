package main

// deliverable.go — CROSS-REPO DISPATCH: which repo an item's deliverable lands in, resolved
// through the alias registry and nothing else.
//
// THE DEFECT CLASS IT CLOSES. A brief is TRACKED in one repo (its file, its board row) while its
// DELIVERABLE may land in a sibling repo. Every lane used to assume the two were the same checkout,
// so a brief whose code lives elsewhere was dispatched into the tracking checkout: the worker got a
// worktree that did not contain the files it had to change, and either stalled or recreated the
// work where nobody asked for it. Warnings did not help — the tool said something looked off and
// then cut the worktree anyway.
//
// THE RULE. The alias registry (docs/streams/graph-repos.yaml, schema graph-repos-v1) is the ONLY
// resolution path. An item names its deliverable repo by ALIAS — never by a guess from a repo name's
// resemblance to an alias — through one of three declarations:
//
//   - the brief's `deliverable_repo: <alias>` frontmatter field (the topology contract's field);
//   - the brief's `homed-in: <owner>/<name>` frontmatter field — accepted only when that repo is
//     REGISTERED under some alias, so it resolves through the same registry;
//   - an alias prefix on the item key, `<alias>:<stream>/<NN>` — the alias names the repo the brief
//     is TRACKED in, and with no deliverable declared the deliverable is that same repo.
//
// When none of the three is present nothing here runs, and the dispatch behaves exactly as before.
// When any is present:
//
//   - no registry at the registry root → could-not-check (exit 6), never a guess;
//   - an alias the registry does not define → REFUSAL (exit 5) naming the missing alias;
//   - an alias the registry reserves but does not publish (`repo: null`) → could-not-check (exit 6):
//     point --claim-root at a checkout whose registry copy names it;
//   - the resolved repo differs from --repo, or from --root's own origin → HARD FAIL (exit 5)
//     naming the alias, the resolved repo and the checkout's actual repo. It runs before the claim,
//     so no claim is taken and no worktree is cut.
//
// ONE NARROW ACCEPTANCE (declared deliverable repos). A brief with no deliverable_repo/homed-in is
// tracked AND delivered in its home repo — unless its own `files:` list says otherwise: an entry
// tagged `[<alias>]` (e.g. "- `[<alias>]` `../<sibling>/path`") declares that the brief changes
// files in <alias>'s repo. When --repo is given and equals a repo so declared — the tag resolved
// through the SAME registry, published there — --repo is accepted as the deliverable repo. Every
// other witness is unchanged: --root's origin must still be that repo, the claim key keeps the
// TRACKING alias, and the claim, token and worktree land in --repo exactly as for deliverable_repo.
// An unknown or unpublished tag, a tag outside the brief's `files:` list, a --repo no tag names, an
// absent --repo, or a brief that declares deliverable_repo/homed-in explicitly → the HARD FAIL above.
//
// THE AUTHORING-PR ACCEPTANCE. A dispatch with --pr N onto the brief's TRACKING repo (its home
// alias, resolved through the same registry) is accepted: that change is the one that authors the
// brief, and its reviewer needs the PR's own tree with --brief still passed so a `gate: human` brief
// stays detected. The home alias must be NAMED for the item — the item-key prefix or the brief's
// brief-v2 id. A home alias that merely defaults to the `self` of the registry this run read is no
// evidence: any checkout's registry may name itself, so a --pr onto a third repo whose own registry
// declares `self:` would otherwise pass as its own tracking repo. The change's repo is --repo, else
// --root's origin; --root's origin must still be that tracking repo, so a --root at the deliverable's
// checkout is the same HARD FAIL. A fresh dispatch (no --pr), a tracking repo that is only the
// registry's defaulted `self`, a --pr onto any repo other than the named tracking repo, or an unknown
// tracking repo → the HARD FAIL above (with --pr onto a defaulted `self`, the refusal names the fix:
// prefix the item key with the tracking alias).
//
// WHERE THE REGISTRY IS READ. Under --claim-root when given, else --root. --claim-root is the
// tracking checkout — the one that carries the brief, its board and the full registry copy — and it
// is already authoritative for the claim tool; the registry follows it for the same reason. The
// deliverable repo's own checkout (--root) stays the worktree source.

import (
	"github.com/medici-finance/assay/statusgen/briefdoc"

	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// registryRel is the alias registry's path under a stream root.
const registryRel = "docs/streams/graph-repos.yaml"

// registrySchema is the only registry schema this verb reads.
const registrySchema = "graph-repos-v1"

// aliasRe bounds a registry alias as it may appear as an item-key prefix. It deliberately admits
// no `/`, so the repo-qualified plan-key spelling `<owner>/<name>:…` is never read as an alias.
var aliasRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

// repoSlugRe is the strict owner/name grammar a registry `repo:` value must satisfy before it is
// compared, used as a claim/token repo, or rendered into a prompt. A value outside it (a newline, a
// space, a URL, a third path segment) is refused, never interpolated.
var repoSlugRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}/[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// registryContentError is a registry that PARSED but whose content breaks the grammar this verb
// relies on (an alias key, a `self:` value or a `repo:` value). It is a refusal (exit 5), never a
// could-not-check: the registry is caller-supplied input, and a value that would reach a claim key or
// a prompt unvalidated is exactly what must not be acted on.
type registryContentError struct{ msg string }

func (e registryContentError) Error() string { return e.msg }

// itemAliasRe splits `<alias>:<rest>` off an item key.
var itemAliasRe = regexp.MustCompile(`^([a-z][a-z0-9_-]{0,31}):(.+)$`)

// splitItemAlias separates an `<alias>:` prefix from an item key. A key with no prefix returns
// ("", item) unchanged. The remainder is validated by the ordinary item-key grammar afterwards, so
// a hostile remainder (`x:../escape`, `x:--flag`) is refused exactly as a bare one is.
func splitItemAlias(item string) (alias, rest string) {
	m := itemAliasRe.FindStringSubmatch(item)
	if m == nil {
		return "", item
	}
	return m[1], m[2]
}

type registryEntry struct {
	Cell        string  `yaml:"cell"`
	Repo        *string `yaml:"repo"`
	Unpublished bool    `yaml:"unpublished"`
}

// aliasRegistry is the parsed graph-repos-v1 registry.
type aliasRegistry struct {
	path  string
	self  string
	repos map[string]registryEntry
}

// loadAliasRegistry reads the registry under root. ok=false (with a nil error) means the file is
// absent; a present-but-unreadable or malformed file is an error.
func loadAliasRegistry(root string) (*aliasRegistry, bool, error) {
	path := filepath.Join(root, filepath.FromSlash(registryRel))
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var doc struct {
		Schema string                   `yaml:"schema"`
		Self   string                   `yaml:"self"`
		Repos  map[string]registryEntry `yaml:"repos"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, false, fmt.Errorf("%s: %v", path, err)
	}
	if doc.Schema != registrySchema {
		return nil, false, fmt.Errorf("%s: schema must be %s, got %q", path, registrySchema, doc.Schema)
	}
	// Every value this verb may act on or render is validated HERE, once, before any of it is used:
	// each alias key, each published `repo:`, and `self:`. A registry carrying one bad value is
	// refused whole — a partially-trusted registry is not a registry.
	for k, e := range doc.Repos {
		if !aliasRe.MatchString(k) {
			return nil, false, registryContentError{fmt.Sprintf(
				"%s: alias key %q is outside the alias grammar (lowercase letters, digits, dash, underscore)", path, k)}
		}
		if e.Repo != nil && !repoSlugRe.MatchString(strings.TrimSpace(*e.Repo)) {
			return nil, false, registryContentError{fmt.Sprintf(
				"%s: alias %q has repo %q, which is not a plain owner/name", path, k, *e.Repo)}
		}
	}
	self := strings.TrimSpace(doc.Self)
	if self != "" {
		if !aliasRe.MatchString(self) {
			return nil, false, registryContentError{fmt.Sprintf(
				"%s: self %q is outside the alias grammar (lowercase letters, digits, dash, underscore)", path, doc.Self)}
		}
		if _, ok := doc.Repos[self]; !ok {
			return nil, false, registryContentError{fmt.Sprintf(
				"%s: self %q is not one of the registry's own aliases", path, self)}
		}
	}
	return &aliasRegistry{path: path, self: self, repos: doc.Repos}, true, nil
}

// repoOf returns the published owner/name for alias. known=false means the alias is not defined;
// known=true with an empty repo means the alias is reserved but unpublished in this copy.
func (r *aliasRegistry) repoOf(alias string) (repo string, known bool) {
	e, ok := r.repos[alias]
	if !ok {
		return "", false
	}
	if e.Repo == nil {
		return "", true
	}
	return strings.TrimSpace(*e.Repo), true
}

// aliasFor is the reverse lookup: the alias whose published repo is repo (case-insensitive).
func (r *aliasRegistry) aliasFor(repo string) (string, bool) {
	keys := make([]string, 0, len(r.repos))
	for k := range r.repos {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if got, _ := r.repoOf(k); got != "" && strings.EqualFold(got, repo) {
			return k, true
		}
	}
	return "", false
}

// deliverable is the resolved cross-repo shape of one dispatch. active=false means the item
// declared no alias at all and the legacy repo resolution applies unchanged.
type deliverable struct {
	active bool
	// alias / source: the deliverable alias and which declaration named it.
	alias  string
	source string
	// repo is the deliverable repo the alias resolves to — the claim, token, worktree and PR repo.
	repo string
	// homeAlias / trackingRepo: the alias the brief is TRACKED under (the item-key prefix, else the
	// brief's brief-v2 id, else the registry's own `self`) and its published repo, "" when unknown or
	// unpublished.
	homeAlias    string
	trackingRepo string
	// trackingNamed: the home alias was NAMED for this item — by the item-key prefix or the brief's
	// brief-v2 id — rather than defaulted to the `self` of whichever registry the run read. Only a
	// named tracking repo admits the authoring-PR acceptance: a defaulted one is just the checkout
	// vouching for itself, so it is no evidence that this checkout tracks the brief.
	trackingNamed bool
	// trackingRoot is the ABSOLUTE registry root — the checkout `deskpr create --root` must name so
	// the PR's `Brief:` trailer resolves against the tracking repo's board.
	trackingRoot string
	registryPath string
	// crossRepoBrief: --cross-repo accepted --repo as the deliverable repo of a brief homed in the
	// tracking repo (medici-finance/assay#2748), so the PR links it with `Cross-repo-brief:`.
	crossRepoBrief bool
}

// crossRepoTrailer is the exact link line a --cross-repo PR carries: the tracking alias, then the
// brief id — the `<alias>:<stream>/<NN>` item key deskdispatch itself accepts.
func (d deliverable) crossRepoTrailer(item string) string {
	return "Cross-repo-brief: " + d.homeAlias + ":" + briefIDFromItem(item)
}

// crossRepo reports whether the deliverable lands in a repo other than the one tracking the brief.
// An unknown tracking repo with an active resolution is treated as cross-repo whenever the tracking
// root is not the deliverable checkout itself, so the prompt errs toward naming the tracking root.
func (d deliverable) crossRepo(root string) bool {
	if !d.active {
		return false
	}
	if d.trackingRepo != "" {
		return !strings.EqualFold(d.trackingRepo, d.repo)
	}
	return resolvePath(d.trackingRoot) != resolvePath(root)
}

// decisionTarget is the repo the human-decision gate ensures its issue in. It is a distinct type
// so the deliverable repo — a plain string carried everywhere else in a dispatch — cannot be handed
// to stepDecision by mistake (medici-finance/assay#5525): the only constructor in production code
// is deliverable.decisionTarget, which picks the TRACKING repo.
type decisionTarget struct{ repo string }

// decisionTarget resolves where the decision issue for this item lives: the repo that TRACKS the
// brief (its file, its board row, and so its decision issue), never the repo its deliverable lands
// in. repo is the dispatch's resolved deliverable repo and root its --root.
//
// The dispatch repo has already passed the roster check. A published tracking alias
// names a separate decision destination, so check it before reading or filing there.
func (d deliverable) decisionTarget(root, repo string) (decisionTarget, error) {
	switch {
	case !d.active:
		return decisionTarget{repo: repo}, nil
	case d.trackingRepo != "":
		if !deskkit.IsAllowedRepo(d.trackingRepo) {
			return decisionTarget{}, deskkit.Refused(fmt.Sprintf(
				"step %s: the tracking repo %s is not in the desk repo set. Nothing was claimed.",
				stepDecisionGate, d.trackingRepo))
		}
		return decisionTarget{repo: d.trackingRepo}, nil
	case !d.crossRepo(root):
		return decisionTarget{repo: repo}, nil
	}
	return decisionTarget{}, deskkit.Unverifiable(fmt.Sprintf(
		"step %s: this human-gated item is tracked under alias %q, which the registry at %s reserves but "+
			"does not publish, so the repo its decision issue lives in cannot be resolved (could-not-check). "+
			"The gate never falls back to the deliverable repo %s. Point --claim-root at a tracking "+
			"checkout whose registry publishes %q. Nothing was claimed.",
		stepDecisionGate, d.homeAlias, d.registryPath, repo, d.homeAlias), nil)
}

// briefV2Alias returns the repo-alias segment of a brief-v2 typed id (`<cell>:<alias>:<stream>:<NN>`),
// or "" when the value is not of that shape (a v1 brief, or no `brief:` field). The alias names the
// repo the brief is TRACKED in.
func briefV2Alias(id string) string {
	parts := strings.Split(strings.TrimSpace(id), ":")
	if len(parts) != 4 {
		return ""
	}
	return parts[1]
}

// briefField returns the shared parser's value for the top-level frontmatter key, or "" when the
// block cannot be read or does not set it. It reads that key only, never another key whose
// spelling starts with the same text.
func briefField(front, key string) string {
	f, err := briefdoc.ParseFields(front)
	if err != nil {
		return ""
	}
	return f.Values[key]
}

// resolveBriefPath locates --brief: absolute as given; relative under --root first (the base the
// decision gate reads), then under --claim-root (a cross-repo brief lives in the tracking checkout).
// "" when it resolves nowhere.
func resolveBriefPath(o dispatchOpts) string {
	b := strings.TrimSpace(o.brief)
	if b == "" {
		return ""
	}
	if filepath.IsAbs(b) {
		if fileExists(b) {
			return b
		}
		return ""
	}
	for _, base := range []string{o.root, o.claimRoot} {
		if strings.TrimSpace(base) == "" {
			continue
		}
		if p := filepath.Join(base, filepath.FromSlash(b)); fileExists(p) {
			return p
		}
	}
	return ""
}

// resolveBrief resolves --brief ONCE, before anything else reads it, and returns the options with
// o.brief replaced by the resolved ABSOLUTE path — so every reader (the deliverable resolution, the
// human-gate detection, the decision script, the write-scope echo) reads the SAME file. briefShown
// keeps the caller's spelling for the prompt when the file sits under --root (the agent's worktree
// carries it at that relative path); a brief found only under --claim-root is shown by its absolute
// path in the tracking checkout. A --brief that resolves nowhere is REFUSED here: a dispatch that
// cannot read its own specification cannot know whether it is human-gated or which repo it belongs
// to, and proceeding past that could-not-check is how a gate: human brief was dispatched ungated.
func resolveBrief(o dispatchOpts) (dispatchOpts, error) {
	given := strings.TrimSpace(o.brief)
	if given == "" {
		return o, nil
	}
	p := resolveBriefPath(o)
	if p == "" {
		return o, deskkit.Refused(fmt.Sprintf(
			"step %s: --brief %q does not resolve to a file (absolute, or relative to --root, then to "+
				"--claim-root). Its human gate and its deliverable repo cannot be read, so nothing is dispatched "+
				"on it. Nothing was claimed.", stepClaimAcquire, o.brief))
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	o.briefShown = given
	if rootAbs, err := filepath.Abs(o.root); err == nil {
		if rel, rerr := filepath.Rel(rootAbs, p); rerr != nil || strings.HasPrefix(rel, "..") {
			o.briefShown = p
		}
	}
	o.brief = p
	return o, nil
}

// briefArg is the brief as handed to a child that runs from --root and as shown in the prompt: the
// caller's spelling when the file sits under --root, else the resolved absolute path.
func briefArg(o dispatchOpts) string {
	if strings.TrimSpace(o.briefShown) != "" {
		return o.briefShown
	}
	return o.brief
}

// resolveDeliverable resolves the item's deliverable repo through the alias registry and checks it
// against the checkout the worktree would be cut from. It runs inside validateCallerPreconditions —
// before admission, the token mint, the claim and the worktree — so every refusal here costs
// nothing durable.
func resolveDeliverable(o dispatchOpts) (deliverable, error) {
	var d deliverable

	// --brief was resolved to an absolute path by resolveBrief before this runs (an unresolvable one
	// is already refused), so an unreadable file here is a could-not-check, never "no declaration".
	var declDeliverable, declHomedIn, declV2Alias, briefText string
	if strings.TrimSpace(o.brief) != "" {
		raw, err := os.ReadFile(o.brief)
		if err != nil {
			return d, deskkit.Unverifiable(fmt.Sprintf(
				"step %s: --brief %s could not be read (%v), so whether it declares a deliverable repo cannot be "+
					"established. Nothing was claimed.", stepClaimAcquire, o.brief, err), err)
		}
		briefText = string(raw)
		front := briefFrontmatterBlock(briefText)
		// A block the shared parser refuses could still carry a declaration, so
		// it is a could-not-check too, never "declares nothing".
		if _, perr := briefdoc.ParseFields(front); perr != nil {
			return d, deskkit.Unverifiable(fmt.Sprintf(
				"step %s: --brief %s has frontmatter that cannot be read (%v), so whether it declares a "+
					"deliverable repo cannot be established. Nothing was claimed.", stepClaimAcquire, o.brief, perr), perr)
		}
		declDeliverable = briefField(front, "deliverable_repo")
		declHomedIn = briefField(front, "homed-in")
		declV2Alias = briefV2Alias(briefField(front, "brief"))
	}
	if o.itemAlias == "" && declDeliverable == "" && declHomedIn == "" && declV2Alias == "" {
		if o.crossRepo {
			return d, crossRepoRefusal("this item names no tracking alias (no `<alias>:` item-key prefix and no " +
				"brief-v2 id on --brief), so there is no home repo to deliver across from")
		}
		return d, nil
	}
	d.active = true

	regRoot := o.root
	if s := strings.TrimSpace(o.claimRoot); s != "" {
		regRoot = s
	}
	if abs, err := filepath.Abs(regRoot); err == nil {
		regRoot = abs
	}
	d.trackingRoot = regRoot

	reg, ok, err := loadAliasRegistry(regRoot)
	if ce, isContent := err.(registryContentError); isContent {
		return d, deskkit.Refused(fmt.Sprintf(
			"step %s: the alias registry is refused — %s. A registry value reaches the claim key, the claim and "+
				"token repo, and the worker prompt, so a malformed one is never acted on. Nothing was claimed.",
			stepClaimAcquire, ce.msg))
	}
	if err != nil {
		return d, deskkit.Unverifiable(fmt.Sprintf(
			"step %s: the alias registry could not be read (%v) — the deliverable repo is resolved through it "+
				"and nothing else, so no repo is guessed. Nothing was claimed.", stepClaimAcquire, err), err)
	}
	if !ok {
		return d, deskkit.Unverifiable(fmt.Sprintf(
			"step %s: this item declares a repo alias, but there is no alias registry at %s — it is the only "+
				"legal resolution path, so no repo is guessed. Point --claim-root at the tracking checkout that "+
				"carries %s. Nothing was claimed.",
			stepClaimAcquire, filepath.Join(regRoot, filepath.FromSlash(registryRel)), registryRel), nil)
	}
	d.registryPath = reg.path

	// The home (tracking) alias: the item-key prefix, else the alias segment of the brief's own
	// brief-v2 id, else the registry's own `self` (validated at load: alias grammar + a registered key).
	if o.itemAlias != "" && declV2Alias != "" && o.itemAlias != declV2Alias {
		return d, deskkit.Refused(fmt.Sprintf(
			"step %s: the item-key prefix names alias %q but the brief's own brief-v2 id names %q — two "+
				"different tracking repos. Nothing was claimed.", stepClaimAcquire, o.itemAlias, declV2Alias))
	}
	d.homeAlias = o.itemAlias
	homeSource := "the item-key prefix"
	if d.homeAlias == "" && declV2Alias != "" {
		d.homeAlias, homeSource = declV2Alias, "the brief's brief-v2 id"
	}
	d.trackingNamed = d.homeAlias != ""
	if d.homeAlias == "" {
		d.homeAlias, homeSource = reg.self, "the registry's self"
	}
	if d.homeAlias != "" && d.homeAlias != reg.self {
		if !aliasRe.MatchString(d.homeAlias) {
			return d, deskkit.Refused(fmt.Sprintf(
				"step %s: %s names %q, which is not a registry alias. Nothing was claimed.",
				stepClaimAcquire, homeSource, d.homeAlias))
		}
		if _, known := reg.repoOf(d.homeAlias); !known {
			return d, unregisteredAlias(d.homeAlias, homeSource, reg)
		}
	}
	if d.homeAlias != "" {
		d.trackingRepo, _ = reg.repoOf(d.homeAlias)
	}

	if o.crossRepo {
		if err := d.acceptCrossRepo(o, reg, declDeliverable, declHomedIn); err != nil {
			return d, err
		}
		return d, d.checkRootOrigin(o)
	}

	// The deliverable alias: deliverable_repo, else homed-in (reverse-resolved), else the home alias.
	switch {
	case declDeliverable != "":
		d.alias, d.source = declDeliverable, "the brief's deliverable_repo"
		if declHomedIn != "" {
			if got, _ := reg.repoOf(declDeliverable); got != "" && !strings.EqualFold(got, declHomedIn) {
				return d, deskkit.Refused(fmt.Sprintf(
					"step %s: the brief declares deliverable_repo %q (→ %s via %s) and homed-in %q — two "+
						"different deliverable repos. Fix the brief so both name one repo. Nothing was claimed.",
					stepClaimAcquire, declDeliverable, got, reg.path, declHomedIn))
			}
		}
	case declHomedIn != "":
		alias, found := reg.aliasFor(declHomedIn)
		if !found {
			return d, deskkit.Refused(fmt.Sprintf(
				"step %s: the brief is homed-in %q, but no alias in %s publishes that repo — the registry is "+
					"the only legal resolution path, so an unregistered repo is refused rather than trusted. "+
					"Register it (or declare deliverable_repo: <alias>). Nothing was claimed.",
				stepClaimAcquire, declHomedIn, reg.path))
		}
		d.alias, d.source = alias, "the brief's homed-in"
	case o.itemAlias != "":
		d.alias, d.source = o.itemAlias, "the item-key prefix"
	default:
		d.alias, d.source = d.homeAlias, homeSource
	}
	if !aliasRe.MatchString(d.alias) {
		return d, deskkit.Refused(fmt.Sprintf(
			"step %s: %s names %q, which is not a registry alias (lowercase letters, digits, dash, "+
				"underscore). Nothing was claimed.", stepClaimAcquire, d.source, d.alias))
	}
	repo, known := reg.repoOf(d.alias)
	if !known {
		return d, unregisteredAlias(d.alias, d.source, reg)
	}
	if repo == "" {
		return d, deskkit.Unverifiable(fmt.Sprintf(
			"step %s: alias %q (from %s) is reserved in %s but its repo is not published there, so it cannot "+
				"be resolved from this registry copy (could-not-check). Point --claim-root at the tracking "+
				"checkout whose registry names it. Nothing was claimed.",
			stepClaimAcquire, d.alias, d.source, reg.path), nil)
	}
	d.repo = repo

	// HARD FAIL on a mismatch — the check the whole class turns on. Two witnesses, both pre-claim.
	if r := strings.TrimSpace(o.repo); r != "" && !strings.EqualFold(r, repo) {
		// The narrow acceptances: --repo is a repo the brief's own files: list declares (only when
		// the deliverable was NOT declared explicitly — an explicit deliverable_repo/homed-in names
		// exactly one repo, and a tag never overrides it), or --repo is the tracking repo and --pr
		// names the brief's AUTHORING change there.
		tag := ""
		if declDeliverable == "" && declHomedIn == "" {
			tag = declaredTagFor(briefText, reg, r)
		}
		switch {
		case tag != "":
			repo, _ = reg.repoOf(tag)
			d.alias, d.source, d.repo = tag, "the ["+tag+"] tag on the brief's files: list", repo
		case authoringPR(o, d, r):
			repo = d.acceptAuthoringPR(o)
		default:
			return d, mismatch(d, "--repo", r, authoringPRHint(o, d, r))
		}
	}
	return d, d.checkRootOrigin(o)
}

// checkRootOrigin is the second pre-claim witness: --root's origin must be d.repo (or, with no
// --repo, the authoring-PR acceptance's tracking repo). On success d.repo becomes the checkout's
// own canonical origin slug.
func (d *deliverable) checkRootOrigin(o dispatchOpts) error {
	repo := d.repo
	origin := runCmd(o.root, "git", "remote", "get-url", "origin")
	if origin.err != nil {
		return origin.run.FailVerbatim(deskkit.ExitUnverifiable, fmt.Sprintf(
			"step %s: alias %q resolves to %s, but %s's origin could not be read (%s), so whether --root is a "+
				"checkout of that repo cannot be established. Nothing was claimed.",
			stepClaimAcquire, d.alias, repo, o.root, origin.run.Said()))
	}
	actual := repoSlugFromURL(origin.stdout)
	if actual == "" {
		return deskkit.Unverifiable(fmt.Sprintf(
			"step %s: alias %q resolves to %s, but --root's origin %q does not parse to an owner/name. "+
				"Nothing was claimed.", stepClaimAcquire, d.alias, repo, deskkit.RedactRemoteUserinfo(origin.stdout)), nil)
	}
	if !strings.EqualFold(actual, repo) {
		// With no --repo the change's repo IS --root's origin, so the authoring-PR acceptance reads
		// that one witness. With --repo given it was already decided above, and --root must agree.
		if strings.TrimSpace(o.repo) != "" {
			return mismatch(*d, "--root "+o.root, actual, "")
		}
		if !authoringPR(o, *d, actual) {
			return mismatch(*d, "--root "+o.root, actual, authoringPRHint(o, *d, actual))
		}
		d.acceptAuthoringPR(o)
	}
	// From here on the repo is the checkout's OWN canonical origin slug, not the registry's spelling:
	// the two matched case-insensitively, and the claim, the mint and the allowlist should see the
	// one spelling the forge actually serves.
	d.repo = actual
	return nil
}

// acceptCrossRepo is the --cross-repo resolution (medici-finance/assay#2748): the brief resolves to
// its HOME (the tracking alias, already resolved and registry-checked above), and --repo names the
// repo the PR opens in. It widens exactly one shape, and refuses every other:
//   - --repo is given, and the registry publishes it under an alias (the registry stays the only
//     resolution path — an unregistered repo is never trusted by name);
//   - the tracking alias was NAMED for this item (the item-key prefix or the brief-v2 id), never
//     defaulted to the registry's own self;
//   - the brief declares no deliverable_repo / homed-in: an explicit declaration names exactly one
//     repo, and the flag never overrides it;
//   - --repo is not the tracking repo itself (nothing crosses; drop the flag).
//
// The home alias may be reserved-but-unpublished in this registry: only the deliverable repo must
// resolve, and the tracking repo is then never spelled out. --root's origin is still checked
// against --repo afterwards (checkRootOrigin), exactly as on every other path.
func (d *deliverable) acceptCrossRepo(o dispatchOpts, reg *aliasRegistry, declDeliverable, declHomedIn string) error {
	r := strings.TrimSpace(o.repo)
	switch {
	case r == "":
		return crossRepoRefusal("--repo is not given — it names the repo the deliverable PR opens in")
	case declDeliverable != "":
		return crossRepoRefusal(fmt.Sprintf("the brief declares deliverable_repo %q, which names its deliverable repo "+
			"explicitly; drop --cross-repo and dispatch at that repo", declDeliverable))
	case declHomedIn != "":
		return crossRepoRefusal(fmt.Sprintf("the brief declares homed-in %q, which names its deliverable repo "+
			"explicitly; drop --cross-repo and dispatch at that repo", declHomedIn))
	case !d.trackingNamed:
		return crossRepoRefusal("the tracking alias is not named for this item (no `<alias>:` item-key prefix and no " +
			"brief-v2 id) — it would default to this registry's own self")
	}
	alias, found := reg.aliasFor(r)
	if !found {
		return crossRepoRefusal(fmt.Sprintf("--repo %s is not published under any alias in %s — the registry is the "+
			"only legal resolution path, so an unregistered repo is refused rather than trusted", r, reg.path))
	}
	if alias == d.homeAlias || (d.trackingRepo != "" && strings.EqualFold(d.trackingRepo, r)) {
		return crossRepoRefusal(fmt.Sprintf("--repo %s is the brief's own tracking repo (alias %q) — nothing crosses; "+
			"drop --cross-repo", r, d.homeAlias))
	}
	d.alias, d.repo, d.crossRepoBrief = alias, r, true
	d.source = fmt.Sprintf("--cross-repo (--repo, alias %q)", alias)
	return nil
}

// crossRepoRefusal is the exit-5 refusal for a --cross-repo dispatch that does not have the one
// shape the flag admits. Like every refusal in this file it precedes the claim, the mint and the
// worktree.
func crossRepoRefusal(why string) error {
	return deskkit.Refused(fmt.Sprintf("step %s: --cross-repo refused: %s. Nothing was claimed and no worktree was "+
		"cut.", stepClaimAcquire, why))
}

// briefFilesTags returns the `[alias]` tags on the entries of the brief BODY's first `files:` list —
// the list grammar the write-scope reader takes (frontmatter skipped; a block list of `- ` entries,
// indented continuation lines ignored, closed by a blank line or a left-margin line). One deliberate
// difference: a `files:` line inside a fenced code block (three or more backticks or tildes) is an
// illustration, not the brief's list, so it is skipped and the scan goes on to the real list. A tag
// anywhere else — prose, the frontmatter, a fenced example, after the list — declares nothing. An
// unclosed fence hides everything after it, so it fails closed.
func briefFilesTags(text string) []string { return deskkit.BriefFilesTags(text) }

// declaredTagFor returns the alias of a `files:` tag that resolves, through reg, to a PUBLISHED repo
// equal to repo (case-insensitive) — or "" when no tag declares repo. An unknown or unpublished tag
// never matches: the registry is the only resolution path, here as everywhere in this file.
func declaredTagFor(text string, reg *aliasRegistry, repo string) string {
	for _, tag := range briefFilesTags(text) {
		if got, _ := reg.repoOf(tag); got != "" && strings.EqualFold(got, repo) {
			return tag
		}
	}
	return ""
}

// authoringPR reports whether repo is the brief's TRACKING repo and the dispatch names an
// already-open change (--pr N) — the shape of a brief-AUTHORING PR: the change adds or edits the
// brief in the repo that tracks it, while the brief's deliverable lands elsewhere. Its reviewer (or
// resumer) needs the PR's own tree, not the deliverable's, and --brief must still be passed so the
// human gate is read. Nothing else is relaxed: the tracking alias must be NAMED for this item (the
// item-key prefix or the brief's brief-v2 id — never the registry's own `self`, which any checkout
// can declare about itself), it resolves through the registry (an unknown or unpublished home alias
// never matches), --root's origin is still checked against it, and every other refusal in this file
// has already run.
func authoringPR(o dispatchOpts, d deliverable, repo string) bool {
	return o.pr > 0 && d.trackingNamed && d.trackingRepo != "" && strings.EqualFold(repo, d.trackingRepo)
}

// authoringPRHint is the remedy line a HARD FAIL carries when the dispatch WOULD be an authoring-PR
// acceptance but for one missing piece of evidence: --pr is given and repo is the registry's own
// `self`, which was defaulted rather than named. Otherwise "".
func authoringPRHint(o dispatchOpts, d deliverable, repo string) string {
	if o.pr <= 0 || d.trackingNamed || d.trackingRepo == "" || !strings.EqualFold(repo, d.trackingRepo) {
		return ""
	}
	return fmt.Sprintf(" An authoring-PR dispatch (--pr) is accepted onto the brief's tracking repo only when "+
		"the tracking alias is named for the item — the brief's brief-v2 id, or the alias of the repo that "+
		"tracks the brief as a prefix on the item key (<alias>:%s) — not when it defaults to the self %q of "+
		"the registry this run read, since any checkout's registry can name itself.", o.item, d.homeAlias)
}

// acceptAuthoringPR re-points d at the tracking repo for an authoring-PR dispatch and returns it.
func (d *deliverable) acceptAuthoringPR(o dispatchOpts) string {
	d.alias, d.repo = d.homeAlias, d.trackingRepo
	d.source = fmt.Sprintf("the authoring change (--pr %d) in the brief's tracking repo", o.pr)
	return d.repo
}

func unregisteredAlias(alias, source string, reg *aliasRegistry) error {
	keys := make([]string, 0, len(reg.repos))
	for k := range reg.repos {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return deskkit.Refused(fmt.Sprintf(
		"step %s: alias %q (from %s) is not registered in %s (registered: %s). The registry is the only "+
			"legal resolution path — an unregistered alias is refused, never resolved by resemblance. "+
			"Nothing was claimed and no worktree was cut.",
		stepClaimAcquire, alias, source, reg.path, strings.Join(keys, ", ")))
}

func mismatch(d deliverable, what, actual, hint string) error {
	return deskkit.Refused(fmt.Sprintf(
		"step %s: HARD FAIL — alias %q (from %s) resolves to %s via %s, but %s is %s. The deliverable "+
			"lands in %s, so dispatching from this checkout would cut the worker's worktree in the wrong "+
			"repo. Nothing was claimed and no worktree was cut. Re-run with --repo %s, --root at a checkout "+
			"of %s, and --claim-root at the tracking checkout that carries the registry and the brief "+
			"(a verifier's claim, Evidence and outcome record still land in the tracking repo).%s",
		stepClaimAcquire, d.alias, d.source, d.repo, d.registryPath, what, actual, d.repo, d.repo, d.repo, hint))
}
