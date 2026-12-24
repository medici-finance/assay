package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// An item can be tracked in one repository and delivered in another. The registry of the tracking checkout names both by
// alias, and nothing else does.

const (
	registryFile   = "docs/streams/graph-repos.yaml"
	registrySchema = "graph-repos-v1"
	aliasGrammar   = " is outside the alias grammar (lowercase letters, digits, dash, underscore)"
)

var (
	aliasName = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	itemAlias = regexp.MustCompile(`^([a-z][a-z0-9_-]{0,31}):(.+)$`)
	plainSlug = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}/[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
)

type registryEntry struct {
	Cell        string  `yaml:"cell"`
	Repo        *string `yaml:"repo"`
	Unpublished bool    `yaml:"unpublished"`
}

// registryDoc has no name, so that the decoder's errors spell it out.
type registryDoc = struct {
	Schema string                   `yaml:"schema"`
	Self   string                   `yaml:"self"`
	Repos  map[string]registryEntry `yaml:"repos"`
}

type registry struct {
	path string
	registryDoc
}

// badRegistry is a registry that says something malformed, rather than one that cannot be read.
type badRegistry struct{ error }

// loadRegistry gives nil when the tree has no registry.
func loadRegistry(root string) (*registry, error) {
	r := &registry{path: filepath.Join(root, filepath.FromSlash(registryFile))}
	raw, err := os.ReadFile(r.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(raw, &r.registryDoc); err != nil {
		return nil, fmt.Errorf("%s: %v", r.path, err)
	}
	if r.Schema != registrySchema {
		return nil, fmt.Errorf("%s: schema must be %s, got %q", r.path, registrySchema, r.Schema)
	}
	bad := func(format string, a ...any) (*registry, error) {
		return nil, badRegistry{fmt.Errorf("%s: "+format, append([]any{r.path}, a...)...)}
	}
	for alias, e := range r.Repos {
		if !aliasName.MatchString(alias) {
			return bad("alias key %q"+aliasGrammar, alias)
		}
		if e.Repo != nil && !plainSlug.MatchString(strings.TrimSpace(*e.Repo)) {
			return bad("alias %q has repo %q, which is not a plain owner/name", alias, *e.Repo)
		}
	}
	given := r.Self
	if r.Self = strings.TrimSpace(given); r.Self != "" {
		if !aliasName.MatchString(r.Self) {
			return bad("self %q"+aliasGrammar, given)
		}
		if _, ok := r.Repos[r.Self]; !ok {
			return bad("self %q is not one of the registry's own aliases", r.Self)
		}
	}
	return r, nil
}

// repo is what an alias stands for; it is "" when the registry reserves the alias without publishing its repository.
func (r *registry) repo(alias string) (slug string, known bool) {
	e, known := r.Repos[alias]
	if e.Repo != nil {
		slug = strings.TrimSpace(*e.Repo)
	}
	return slug, known
}

func (r *registry) aliasOf(slug string) string {
	for _, alias := range kit.SortedKeys(r.Repos) {
		if got, _ := r.repo(alias); got != "" && strings.EqualFold(got, slug) {
			return alias
		}
	}
	return ""
}

func (r *registry) unregistered(alias, source string) error {
	return refuse(stepClaim, "alias %q (from %s) is not registered in %s (registered: %s). The registry is the only "+
		"legal resolution path — an unregistered alias is refused, never resolved by resemblance. "+
		"Nothing was claimed and no worktree was cut.", alias, source, r.path, strings.Join(kit.SortedKeys(r.Repos), ", "))
}

// deliverable is where an item is delivered and where it is tracked. It is not active for an item that names no alias.
type deliverable struct {
	active              bool
	alias, source, repo string // the repository the work lands in
	home, tracking      string // the alias and the repository that track the item
	homeNamed           bool   // whether the item itself names its tracking alias
	trackingRoot, path  string
	crossBrief          bool // delivered under --cross-repo
}

func (d *deliverable) trailer(item string) string { return d.home + ":" + briefID(item) }

func (d *deliverable) crosses(root string) bool {
	if !d.active {
		return false
	}
	if d.tracking != "" {
		return !strings.EqualFold(d.tracking, d.repo)
	}
	return resolved(d.trackingRoot) != resolved(root)
}

// label names the tracking repository in a prompt.
func (d *deliverable) label() string {
	switch {
	case d.tracking != "":
		return "`" + d.tracking + "`"
	case d.home != "":
		return "the tracking repo (alias `" + d.home + "`)"
	}
	return "the tracking repo"
}

// decisionRepo is where the decision issue of a gated item lives.
func (d *deliverable) decisionRepo(root, repo string) (string, error) {
	switch {
	case !d.active, d.tracking == "" && !d.crosses(root):
		return repo, nil
	case d.tracking == "":
		return "", unsure(stepDecision, nil, "this human-gated item is tracked under alias %q, which the registry at %s reserves but "+
			"does not publish, so the repo its decision issue lives in cannot be resolved (could-not-check). "+
			"The gate never falls back to the deliverable repo %s. Point --claim-root at a tracking "+
			"checkout whose registry publishes %q. Nothing was claimed.", d.home, d.path, repo, d.home)
	case !kit.IsAllowedRepo(d.tracking):
		return "", refuse(stepDecision, "the tracking repo %s is not in the desk repo set. Nothing was claimed.", d.tracking)
	}
	return d.tracking, nil
}

func crossRefusal(format string, a ...any) error {
	return refuse(stepClaim, "--cross-repo refused: %s. Nothing was claimed and no worktree was cut.", fmt.Sprintf(format, a...))
}

func (d *deliverable) mismatch(what, actual, hint string) error {
	return refuse(stepClaim, "HARD FAIL — alias %q (from %s) resolves to %s via %s, but %s is %s. The deliverable "+
		"lands in %s, so dispatching from this checkout would cut the worker's worktree in the wrong "+
		"repo. Nothing was claimed and no worktree was cut. Re-run with --repo %s, --root at a checkout "+
		"of %s, and --claim-root at the tracking checkout that carries the registry and the brief "+
		"(a verifier's claim, Evidence and outcome record still land in the tracking repo).%s",
		d.alias, d.source, d.repo, d.path, what, actual, d.repo, d.repo, d.repo, hint)
}

// authors is whether a dispatch onto an open change may work in the tracking repository, where the brief was written.
func (d *deliverable) authors(o *options, repo string) bool {
	return o.pr > 0 && d.homeNamed && d.tracking != "" && strings.EqualFold(repo, d.tracking)
}

func (d *deliverable) authorHint(o *options, repo string) string {
	if o.pr <= 0 || d.homeNamed || d.tracking == "" || !strings.EqualFold(repo, d.tracking) {
		return ""
	}
	return fmt.Sprintf(" An authoring-PR dispatch (--pr) is accepted onto the brief's tracking repo only when "+
		"the tracking alias is named for the item — the brief's brief-v2 id, or the alias of the repo that "+
		"tracks the brief as a prefix on the item key (<alias>:%s) — not when it defaults to the self %q of "+
		"the registry this run read, since any checkout's registry can name itself.", o.item, d.home)
}

func (d *deliverable) takeAuthoring(o *options) {
	d.alias, d.repo = d.home, d.tracking
	d.source = fmt.Sprintf("the authoring change (--pr %d) in the brief's tracking repo", o.pr)
}

// idAlias is the alias in a brief id of the form brief-v2 uses.
func idAlias(id string) string {
	if parts := strings.Split(strings.TrimSpace(id), ":"); len(parts) == 4 {
		return parts[1]
	}
	return ""
}

func (o *options) deliverable() (d deliverable, err error) {
	var text, declared, homedIn, named string
	if strings.TrimSpace(o.brief) != "" {
		raw, err := os.ReadFile(o.brief)
		if err != nil {
			return d, unsure(stepClaim, err, "--brief %s could not be read (%v), so whether it declares a deliverable repo cannot be "+
				"established. Nothing was claimed.", o.brief, err)
		}
		text = string(raw)
		front := briefdoc.Frontmatter(text)
		if _, err := briefdoc.ParseFields(front); err != nil {
			return d, unsure(stepClaim, err, "--brief %s has frontmatter that cannot be read (%v), so whether it declares a "+
				"deliverable repo cannot be established. Nothing was claimed.", o.brief, err)
		}
		declared, homedIn, named = field(front, "deliverable_repo"), field(front, "homed-in"), idAlias(field(front, "brief"))
	}
	if o.alias == "" && declared == "" && homedIn == "" && named == "" {
		if o.crossRepo {
			return d, crossRefusal("this item names no tracking alias (no `<alias>:` item-key prefix and no " +
				"brief-v2 id on --brief), so there is no home repo to deliver across from")
		}
		return d, nil
	}
	d.active, d.trackingRoot = true, absolute(o.root)
	if s := strings.TrimSpace(o.claimRoot); s != "" {
		d.trackingRoot = absolute(s)
	}
	reg, err := loadRegistry(d.trackingRoot)
	switch bad := (badRegistry{}); {
	case errors.As(err, &bad):
		return d, refuse(stepClaim, "the alias registry is refused — %v. A registry value reaches the claim key, the claim and "+
			"token repo, and the worker prompt, so a malformed one is never acted on. Nothing was claimed.", err)
	case err != nil:
		return d, unsure(stepClaim, err, "the alias registry could not be read (%v) — the deliverable repo is resolved through it "+
			"and nothing else, so no repo is guessed. Nothing was claimed.", err)
	case reg == nil:
		return d, unsure(stepClaim, nil, "this item declares a repo alias, but there is no alias registry at %s — it is the only "+
			"legal resolution path, so no repo is guessed. Point --claim-root at the tracking checkout that "+
			"carries %s. Nothing was claimed.", filepath.Join(d.trackingRoot, filepath.FromSlash(registryFile)), registryFile)
	}
	d.path = reg.path
	if o.alias != "" && named != "" && o.alias != named {
		return d, refuse(stepClaim, "the item-key prefix names alias %q but the brief's own brief-v2 id names %q — two "+
			"different tracking repos. Nothing was claimed.", o.alias, named)
	}
	var homeSource string
	switch {
	case o.alias == "" && named != "":
		d.home, homeSource = named, "the brief's brief-v2 id"
	case o.alias == "":
		d.home, homeSource = reg.Self, "the registry's self"
	default:
		d.home, homeSource = o.alias, "the item-key prefix"
	}
	d.homeNamed = o.alias != "" || named != ""
	if d.home != "" && d.home != reg.Self {
		if !aliasName.MatchString(d.home) {
			return d, refuse(stepClaim, "%s names %q, which is not a registry alias. Nothing was claimed.", homeSource, d.home)
		}
		if _, known := reg.repo(d.home); !known {
			return d, reg.unregistered(d.home, homeSource)
		}
	}
	d.tracking, _ = reg.repo(d.home)
	given := strings.TrimSpace(o.repo)
	if o.crossRepo {
		if err := d.crossDelivery(reg, given, declared, homedIn); err != nil {
			return d, err
		}
		return d, d.checkOrigin(o)
	}
	switch {
	case declared != "":
		d.alias, d.source = declared, "the brief's deliverable_repo"
		if got, _ := reg.repo(declared); homedIn != "" && got != "" && !strings.EqualFold(got, homedIn) {
			return d, refuse(stepClaim, "the brief declares deliverable_repo %q (→ %s via %s) and homed-in %q — two "+
				"different deliverable repos. Fix the brief so both name one repo. Nothing was claimed.", declared, got, reg.path, homedIn)
		}
	case homedIn != "":
		if d.alias, d.source = reg.aliasOf(homedIn), "the brief's homed-in"; d.alias == "" {
			return d, refuse(stepClaim, "the brief is homed-in %q, but no alias in %s publishes that repo — the registry is "+
				"the only legal resolution path, so an unregistered repo is refused rather than trusted. "+
				"Register it (or declare deliverable_repo: <alias>). Nothing was claimed.", homedIn, reg.path)
		}
	default:
		d.alias, d.source = d.home, homeSource
	}
	if !aliasName.MatchString(d.alias) {
		return d, refuse(stepClaim, "%s names %q, which is not a registry alias (lowercase letters, digits, dash, "+
			"underscore). Nothing was claimed.", d.source, d.alias)
	}
	var known bool
	if d.repo, known = reg.repo(d.alias); !known {
		return d, reg.unregistered(d.alias, d.source)
	}
	if d.repo == "" {
		return d, unsure(stepClaim, nil, "alias %q (from %s) is reserved in %s but its repo is not published there, so it cannot "+
			"be resolved from this registry copy (could-not-check). Point --claim-root at the tracking "+
			"checkout whose registry names it. Nothing was claimed.", d.alias, d.source, reg.path)
	}
	if given != "" && !strings.EqualFold(given, d.repo) {
		tag := ""
		for _, t := range briefdoc.BriefFilesTags(text) {
			if got, _ := reg.repo(t); tag == "" && declared == "" && homedIn == "" && got != "" && strings.EqualFold(got, given) {
				tag = t
			}
		}
		switch {
		case tag != "":
			d.alias, d.source = tag, "the ["+tag+"] tag on the brief's files: list"
			d.repo, _ = reg.repo(tag)
		case d.authors(o, given):
			d.takeAuthoring(o)
		default:
			return d, d.mismatch("--repo", given, d.authorHint(o, given))
		}
	}
	return d, d.checkOrigin(o)
}

// crossDelivery takes --repo as the place where a brief of another repository is delivered.
func (d *deliverable) crossDelivery(reg *registry, given, declared, homedIn string) error {
	const drop = ", which names its deliverable repo explicitly; drop --cross-repo and dispatch at that repo"
	switch {
	case given == "":
		return crossRefusal("--repo is not given — it names the repo the deliverable PR opens in")
	case declared != "":
		return crossRefusal("the brief declares deliverable_repo %q"+drop, declared)
	case homedIn != "":
		return crossRefusal("the brief declares homed-in %q"+drop, homedIn)
	case !d.homeNamed:
		return crossRefusal("the tracking alias is not named for this item (no `<alias>:` item-key prefix and no " +
			"brief-v2 id) — it would default to this registry's own self")
	}
	alias := reg.aliasOf(given)
	if alias == "" {
		return crossRefusal("--repo %s is not published under any alias in %s — the registry is the "+
			"only legal resolution path, so an unregistered repo is refused rather than trusted", given, reg.path)
	}
	if alias == d.home || d.tracking != "" && strings.EqualFold(d.tracking, given) {
		return crossRefusal("--repo %s is the brief's own tracking repo (alias %q) — nothing crosses; drop --cross-repo", given, d.home)
	}
	d.alias, d.repo, d.crossBrief, d.source = alias, given, true, fmt.Sprintf("--cross-repo (--repo, alias %q)", alias)
	return nil
}

// checkOrigin requires --root to be a checkout of the repository the work lands in.
func (d *deliverable) checkOrigin(o *options) error {
	origin := call(o.root, nil, "git", "remote", "get-url", "origin")
	if origin.Failed() {
		return origin.FailVerbatim(kit.ExitUnverifiable, fmt.Sprintf("step %s: alias %q resolves to %s, but %s's origin could not be "+
			"read (%s), so whether --root is a checkout of that repo cannot be established. Nothing was claimed.",
			stepClaim, d.alias, d.repo, o.root, origin.Said()))
	}
	actual := slugOf(origin.Stdout)
	if actual == "" {
		return unsure(stepClaim, nil, "alias %q resolves to %s, but --root's origin %q does not parse to an owner/name. "+
			"Nothing was claimed.", d.alias, d.repo, forge.RedactUserinfo(origin.Stdout))
	}
	if !strings.EqualFold(actual, d.repo) {
		if strings.TrimSpace(o.repo) != "" {
			return d.mismatch("--root "+o.root, actual, "")
		}
		if !d.authors(o, actual) {
			return d.mismatch("--root "+o.root, actual, d.authorHint(o, actual))
		}
		d.takeAuthoring(o)
	}
	d.repo = actual
	return nil
}
