package board

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

var (
	refInRepoBrief    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/[0-9]+[a-z]?$`)
	refCrossRepoBrief = regexp.MustCompile(`^[a-z0-9]+:[a-z0-9][a-z0-9-]*/[0-9]+[a-z]?$`)
	refCrossCellBrief = regexp.MustCompile(`^[a-z0-9]+:[a-z0-9]+:[a-z0-9][a-z0-9-]*/[0-9]+[a-z]?$`)
	refInRepoIssue    = regexp.MustCompile(`^#[0-9]+$`)
	refCrossRepoIssue = regexp.MustCompile(`^[a-z0-9]+#[0-9]+$`)
	globalBriefID     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*:[0-9]+[a-z]?$`)
	uuidV4            = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	edgeTypes         = []string{"behavioural-gate", "build-dep", "external-env", "external-repo", "human-gate", "ordering-gate"}
	homedInRe         = regexp.MustCompile(`^[^\s/]+/[^\s/]+$`)
	outcomeRevisionRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	budgetRe          = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)([kM]?)\s+(tokens|[A-Z]{3})$`)
	datedRe           = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \S`)
)

const floorRemedy = `remedy (two-stamp model): the routine drain may verify at a local tier, but before the human done close a floor-tier runner re-verifies — re-run the Verify table, append its Evidence rows, re-stamp the Verified cell "YYYY-MM-DD <runner>" with that pass leading the cell — then close the card again`

// aliasRegistry is docs/streams/graph-repos.yaml, the short names of sibling repositories.
type aliasRegistry struct {
	Cell, Self string
	Repos      map[string]struct {
		Cell        string `yaml:"cell"`
		Repo        string `yaml:"repo"`
		Unpublished bool   `yaml:"unpublished"`
	}
}

type registryRead struct {
	reg *aliasRegistry
	err error
}

func (v *View) aliases() (*aliasRegistry, error) {
	hit := once(v, "aliases", func() registryRead {
		path := v.path(registryFile)
		raw, err := v.read(path)
		if os.IsNotExist(err) {
			return registryRead{}
		}
		return parseAliases(raw, path, err)
	})
	return hit.reg, hit.err
}

// aliasesAt is the registry a commit carries, or the one on disk for "".
func (v *View) aliasesAt(rev string) (*aliasRegistry, error) {
	if rev == "" {
		return v.aliases()
	}
	out, err := v.git.run("ls-tree", "-z", rev, "--", registryFile)
	if err != nil {
		return nil, fmt.Errorf("git ls-tree %s -- %s: %w", rev, registryFile, err)
	}
	if out == "" {
		return nil, nil
	}
	if mode, _, _ := strings.Cut(out, " "); !in(mode, "100644", "100755") {
		return nil, fmt.Errorf("%s at %s is not a plain file (mode %s)", registryFile, rev, mode)
	}
	raw, err := v.git.show(rev, registryFile)
	if err != nil {
		return nil, fmt.Errorf("git show %s:%s: %w", rev, registryFile, err)
	}
	hit := parseAliases(raw, rev+":"+registryFile, nil)
	return hit.reg, hit.err
}

func parseAliases(raw []byte, path string, err error) registryRead {
	var doc struct {
		Schema        string `yaml:"schema"`
		aliasRegistry `yaml:",inline"`
	}
	if err == nil {
		err = yaml.Unmarshal(raw, &doc)
	}
	switch {
	case err != nil:
		return registryRead{nil, fmt.Errorf("%s: %w", path, err)}
	case doc.Schema != "graph-repos-v1":
		return registryRead{nil, fmt.Errorf("%s: schema must be graph-repos-v1, got %q", path, doc.Schema)}
	case doc.Cell == "":
		return registryRead{nil, fmt.Errorf("%s: cell must be non-empty", path)}
	}
	return registryRead{&doc.aliasRegistry, nil}
}

// unknownAlias is "" when the registry knows the alias.
func (reg *aliasRegistry) unknownAlias(alias string) string {
	if reg == nil {
		return fmt.Sprintf("alias %q cannot be resolved — no docs/streams/graph-repos.yaml registry", alias)
	}
	if _, ok := reg.Repos[alias]; !ok {
		return fmt.Sprintf("alias %q is not in docs/streams/graph-repos.yaml", alias)
	}
	return ""
}

func (reg *aliasRegistry) badRef(ref string) string {
	parts := strings.FieldsFunc(ref, func(r rune) bool { return r == ':' || r == '#' })
	switch {
	case refInRepoBrief.MatchString(ref), refInRepoIssue.MatchString(ref):
		return ""
	case refCrossRepoBrief.MatchString(ref), refCrossRepoIssue.MatchString(ref):
		return reg.unknownAlias(parts[0])
	case refCrossCellBrief.MatchString(ref):
		return reg.unknownAlias(parts[1])
	}
	return fmt.Sprintf("%q is not a valid reference (want <stream>/<NN>, <alias>:<stream>/<NN>, <alias>#<NNN>, #<NNN> or <cell>:<alias>:<stream>/<NN>)", ref)
}

func splitGlobalID(id string) (cell, alias, stream, num string, ok bool) {
	p := strings.Split(id, ":")
	if len(p) != 4 || slices.Contains(p, "") {
		return "", "", "", "", false
	}
	return p[0], p[1], p[2], p[3], true
}

// briefNumKey reads 01 and 1 as the same number.
func briefNumKey(n string) string {
	n = strings.TrimSpace(n)
	digits := strings.TrimRight(n, "abcdefghijklmnopqrstuvwxyz")
	return cmp.Or(strings.TrimLeft(digits, "0"), "0") + n[len(digits):]
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// briefChecker carries what the per-brief checks share across files.
type briefChecker struct {
	*View
	report
	aliasErrShown       bool
	numOwner, uuidOwner map[string]string
	depends, unblocks   map[string][]string
	handoffs            []struct{ path, producer, consumer string }
	versions            map[string]int // the authored revision of every typed brief
	waits               []plannedWait
	pinned              []pinnedRow
}

func briefFiles(v *View) report {
	c := &briefChecker{View: v, numOwner: map[string]string{}, uuidOwner: map[string]string{},
		depends: map[string][]string{}, unblocks: map[string][]string{}, versions: map[string]int{}}
	for _, s := range v.checked {
		for _, path := range v.briefPaths(s) {
			bf, err := v.brief(path)
			if err != nil {
				c.prob("%s", err.Error())
			} else if bf != nil {
				c.file(s, bf)
			}
		}
	}
	c.bindPins()
	c.waitForMilestones()
	for _, h := range c.handoffs {
		deps, known := c.depends[h.consumer]
		if !known {
			c.prob("%s: handoffs: consumer %s is not a typed brief in this tree", h.path, h.consumer)
		} else if !slices.Contains(deps, h.producer) {
			c.prob("%s: handoffs: consumer %s does not list %s in its depends: — a handoff satisfies only that one depends: edge", h.path, h.consumer, h.producer)
		}
	}
	for _, a := range slices.Sorted(maps.Keys(c.depends)) {
		for _, b := range c.depends[a] {
			if back, typed := c.unblocks[b]; b != a && typed && !slices.Contains(back, a) {
				c.note("%s: depends edge to %s is one-sided — %s declares `depends: %s` but %s does not list %s in its `unblocks:`. A genuine dependency is reciprocal (the target unblocks the dependent); reconcile the edge two-sided so blockedCount cannot be inflated into the critical tier (anti-gaming). Data-quality NOTICE; flips back to PROBLEM once the backlog is reconciled.", a, b, a, b, b, a)
			}
		}
	}
	for _, s := range v.checked {
		for _, b := range s.Briefs {
			if isWithdrawn(b.Status) && b.Schema != schemaV1 && !v2Family(b.Schema) {
				c.prob("%s/brief-%s: status withdrawn requires a schema brief-v3 brief file carrying withdrawn-date and withdrawn-reason (this row has none)", s.Name, b.Num)
			}
		}
	}
	return c.sorted()
}

// registry reports an unreadable alias file once, at its first use.
func (c *briefChecker) registry() *aliasRegistry {
	reg, err := c.aliases()
	if err != nil && !c.aliasErrShown {
		c.aliasErrShown = true
		c.prob("%s", err.Error())
	}
	return reg
}

func (c *briefChecker) file(s *Stream, bf *BriefFile) {
	path := bf.Path
	c.declaredFiles(bf)
	num, ok := briefNum(path)
	if !ok {
		c.prob("%s: filename must match brief-<NN>[-slug].md", path)
		return
	}
	id := filepath.Base(s.Dir) + "/" + num
	key := s.Dir + "\x00" + briefNumKey(num)
	if prev, dup := c.numOwner[key]; dup {
		c.prob("[brief-id-duplicate] brief ID %s is carried by both %s and %s, so a reference to it cannot tell them apart. Renumber the one this branch adds (`statusgen newbrief` allots a free number) and update anything that cites it; never renumber the brief main already carries. If main already carries both, renumber the one that merged second (`git log --first-parent --diff-filter=A -- <path>` on main names the merge that added each)", id, prev, path)
	} else {
		c.numOwner[key] = path
	}
	if v2Family(bf.Schema) {
		c.v2(s, bf, num)
		c.v4(bf)
	} else if bf.Brief != id {
		c.prob("%s: brief %q does not match filename-derived id %q", path, bf.Brief, id)
	}
	c.fields(bf)
	if row := s.row(num); row == nil {
		c.prob("%s: no row %q in the %s README brief table", path, num, s.Name)
	} else {
		join(s, row, bf)
		if len(bf.Requires) > 0 {
			c.waits = append(c.waits, plannedWait{path, row, bf.Requires})
		}
		for _, p := range bf.pins {
			if p.ref.Revision != 0 {
				c.pinned = append(c.pinned, pinnedRow{p, path, row})
			}
		}
		c.row(s, bf, row, id)
	}
	c.edges(bf, id)
}

func (c *briefChecker) fields(bf *BriefFile) {
	path := bf.Path
	for _, f := range []struct {
		name, val, want string
		optional        bool
		set             []string
	}{
		{"effort", bf.Effort, "S, M or L", false, []string{"S", "M", "L"}},
		{"gate", bf.Gate, "model or human", false, []string{"model", "human"}},
		{"value", bf.Value, "low, med or high", true, validValue},
		{"domain", bf.Domain, "clear, complicated, complex or chaotic", true, []string{"clear", "complicated", "complex", "chaotic"}},
		{"exec-tier", bf.ExecTier, "any or strong", true, validExecTier},
		{"blocked-by", bf.BlockedBy, "env", true, []string{"env"}},
	} {
		if !in(f.val, f.set...) && !(f.optional && f.val == "") {
			c.prob("%s: invalid %s %q (want %s)", path, f.name, f.val, f.want)
		}
	}
	if bf.ExecTier == "strong" && strings.TrimSpace(bf.ExecTierWhy) == "" {
		c.note("%s: brief %s has exec-tier: strong but no exec-tier-why — add a one-line rationale naming which derivation question(s) it answered yes", path, bf.Brief)
	}
	for _, f := range shardShape(bf.Shards) {
		c.prob("%s: %s", path, f)
	}
	if len(bf.Shards) > 0 && bf.Effort == "S" {
		c.note("%s: brief %s declares a %d-shard split on an Effort: S brief — the split is gated to work big enough to pay for the coordination, and an S brief is not it", path, bf.Brief, len(bf.Shards))
	}
	if m := bf.Measures; m != nil && strings.TrimSpace(*m) != "verification-debt" {
		c.prob("%s: unknown measures queue %q (want one of: %s) — the drain-before-instrument gate can only read a wired queue", path, *m, "verification-debt")
	}
	if bf.HomedIn != "" && !homedInRe.MatchString(bf.HomedIn) {
		c.prob("%s: invalid homed-in %q (want <owner>/<repo>)", path, bf.HomedIn)
	}
	if len(bf.Satisfies) > 0 {
		reg := c.registry()
		for _, ref := range bf.Satisfies {
			if why := badRequirementRef(ref, reg); why != "" {
				c.prob("%s: satisfies ref %s", path, why)
			}
		}
		c.note("%s: satisfies: %s (reserved, not gating)", path, countRequirements(len(bf.Satisfies)))
	}
	if bf.Budget != nil {
		if why := badBudget(*bf.Budget); why != "" {
			c.prob("%s: budget %s", path, why)
		}
	}
	if rev := bf.OutcomeRevision; rev != nil {
		if bf.Outcome == nil || strings.TrimSpace(*bf.Outcome) == "none" {
			c.prob("%s: outcome-revision %s", path, fmt.Sprintf("%q binds no outcome — it is the product target revision of the outcome: key, which is absent or none", *rev))
		} else if !outcomeRevisionRe.MatchString(*rev) {
			c.prob("%s: outcome-revision %s", path, fmt.Sprintf("%q is not a revision name (lowercase letters and digits, then '.', '_' or '-')", *rev))
		}
	}
	if bf.Outcome != nil {
		problem, notice := c.outcome(*bf.Outcome)
		if problem != "" {
			c.prob("%s: outcome %s", path, problem)
		}
		if notice != "" {
			c.note("%s: outcome %s", path, notice)
		}
	}
	if bf.anyRisk() && bf.Gate != "human" {
		c.prob("%s: a risk answer is yes but gate is %q (must be human)", path, bf.Gate)
	}
	if bf.riskGated() && strings.TrimSpace(bf.GateWhy) == "" {
		c.prob("%s: brief %s is risk-gated but has no gate-why — add a gate-why explaining what makes this brief risky", path, bf.Brief)
	}
	if strings.TrimSpace(bf.Why) == "" {
		c.note("%s: brief %s has no why: — add a why: explaining what makes this work worth doing (one to three lines a non-engineer could justify the work from)", path, bf.Brief)
	} else if why := thinWhy(bf.Why, bf.Title); why != "" {
		c.note("%s: brief %s has a why: that fails the substance floor (%s) — write independent rationale, not a restated title or placeholder", path, bf.Brief, why)
	}
	if len(bf.Sources) == 0 {
		c.prob("%s: sources must be non-empty", path)
	}
}

func (bf *BriefFile) riskGated() bool { return bf.Gate == "human" || bf.anyRisk() }

var (
	validValue    = []string{"low", "med", "high"}
	validExecTier = []string{"any", "strong"}
)

// join copies what the file declares onto its README row; a value that failed its check stays off the row.
func join(s *Stream, row *Brief, bf *BriefFile) {
	row.Schema, row.Depends, row.Unblocks = bf.Schema, bf.Depends, bf.Unblocks
	row.Gates, row.Feathers, row.Handoffs = bf.Gates, bf.Feathers, bf.Handoffs
	if in(bf.Value, validValue...) {
		row.Value = bf.Value
	}
	if in(bf.ExecTier, validExecTier...) {
		row.ExecTier = bf.ExecTier
	}
	if bf.BlockedBy == "env" {
		row.BlockedBy = bf.BlockedBy
	}
	if homedInRe.MatchString(bf.HomedIn) {
		row.HomedIn = bf.HomedIn
	}
	row.Gate, row.DeliverableRepo, row.TrackedIn, row.Delivery = bf.Gate, bf.DeliverableRepo, bf.TrackedIn, bf.Delivery
	row.IssueRefs = nil
	for _, n := range bf.Issues {
		if s.Repo != "" {
			row.IssueRefs = append(row.IssueRefs, fmt.Sprintf("%s#%d", s.Repo, n))
		}
	}
	row.Measures, row.Evidence = bf.Measures, bf.Evidence
	if w := bf.Withdrawal; w != nil {
		row.WithdrawnDate, row.WithdrawnReason, row.SupersededBy = w.Date, w.Reason, w.SupersededBy
	}
}

func (c *briefChecker) row(s *Stream, bf *BriefFile, row *Brief, id string) {
	path, gated := bf.Path, bf.riskGated()
	if row.Wave != bf.Wave {
		c.prob("%s: frontmatter wave %d != README table wave %d", path, bf.Wave, row.Wave)
	}
	c.withdrawal(s, bf, row, id)
	closed := settled(row.Status)
	if closed && !briefdoc.HasContent(bf.Evidence) {
		c.prob("%s: status %q requires a filled ## Evidence section (a content row beyond the contract comment)", path, row.Status)
	}
	if bf.Gate == "human" && row.Status == "done" && !hasHumanReviewer(row.Reviewed) {
		c.prob(`%s: gate is human but the done Reviewed entry %q names no human — it needs a "human:<name>" token (e.g. 2026-07-15 human:alex)`, path, row.Reviewed)
	}
	irreversible := bf.Risk["irreversible"] == "yes"
	if irreversible && closed && !hasHumanReviewer(row.Reviewed) {
		c.prob(`%s: risk.irreversible=yes but the %s Reviewed entry %q names no human — an irreversible brief needs a "human:<name>" review before it can be marked verified or done (a model verifier alone cannot close it)`, path, row.Status, row.Reviewed)
	}
	if gated && !irreversible && closed {
		if why := c.belowFloor(row.Verified); why != "" {
			c.prob("%s: risk-flagged brief marked %s but the Verified cell %q does not clear the verifier floor — %s — risk-flagged briefs verify at a strong-tier runner or a human; %s — methodology/19", path, row.Status, row.Verified, why, floorRemedy)
		} else if why := c.evidenceBelowFloor(bf.Evidence); why != "" {
			c.prob("%s: risk-flagged brief marked %s but its ## Evidence records rows run below the verifier floor with no strong-tier re-run curing them (%s) — the Verified cell %q names a clearing runner but does not speak for those rows — risk-flagged briefs verify at a strong-tier runner or a human; %s — methodology/19", path, row.Status, why, row.Verified, floorRemedy)
		}
	}
	if row.Status == "done" && !datedRe.MatchString(row.Reviewed) {
		c.prob(`%s: status done needs a dated Reviewed entry ("YYYY-MM-DD <runner>"); got %q — methodology/19`, path, row.Reviewed)
	}
	if msg := c.waiting(bf, row.Status); msg != "" {
		c.note("%s", msg)
	}
	if n := bf.DecisionIssue; n != 0 && row.Status == "done" && !regexp.MustCompile(fmt.Sprintf("#%d(?:[^0-9]|$)", n)).MatchString(bf.Body) {
		c.note("%s: brief %s is done but its body never records the outcome of decision-issue #%d — append the chosen option (referencing #%d) to the brief; keep the frontmatter linkage as the audit record (part (b))", path, bf.Brief, n, n)
	}
	if gated && row.Status == "done" && !strings.Contains(row.Reviewed, "security-review") {
		c.note("%s: risk-classed brief %s is done but its Reviewed cell %q records no security-review — risk-classed briefs record a security review at done", path, bf.Brief, row.Reviewed)
	}
}

func (c *briefChecker) edges(bf *BriefFile, id string) {
	path := bf.Path
	for _, ref := range bf.Depends {
		c.ref(path, "depends", ref, id)
	}
	c.depends[id], c.unblocks[id], c.versions[id] = bf.Depends, bf.Unblocks, bf.Version
	for _, h := range bf.Handoffs {
		if !slices.ContainsFunc(verifyRowsOf(bf), func(r VerifyRow) bool { return r.ID == h.Contract }) {
			c.prob("%s: handoffs: consumer %s names contract row %q, which is not a row of this brief's Verify table", path, h.Consumer, h.Contract)
		}
		c.ref(path, "handoffs", h.Consumer, id)
		c.handoffs = append(c.handoffs, struct{ path, producer, consumer string }{path, id, h.Consumer})
	}
	for _, ref := range bf.Depends {
		stream, num, _ := strings.Cut(ref, "/")
		if s := byName(c.universe, stream); s != nil {
			if dep := s.row(num); dep != nil && dep.Wave >= 0 && dep.Wave >= bf.Wave {
				c.note("%s: depends on %s (wave %d) but this brief is wave %d — deps must point to strictly-earlier waves (depWave < briefWave)", path, ref, dep.Wave, bf.Wave)
			}
		}
	}
	for _, ref := range bf.Unblocks {
		c.ref(path, "unblocks", ref, id)
	}
}

func (c *briefChecker) ref(path, kind, ref, self string) {
	stream, num, ok := strings.Cut(ref, "/")
	switch s := byName(c.universe, stream); {
	case ref == self:
		c.prob("%s: %s %q is self-referential (a brief may not %s itself) — a self-loop is a spurious dependency edge that would inflate blockedCount", path, kind, ref, kind)
	case !ok || stream == "" || num == "":
		c.prob("%s: %s %q is not a <stream>/<NN> id", path, kind, ref)
	case s == nil:
		c.prob("%s: %s %q references unknown stream %q", path, kind, ref, stream)
	case s.row(num) == nil:
		c.prob("%s: %s %q references unknown brief %q in stream %s", path, kind, ref, num, stream)
	}
}

func (c *briefChecker) v2(s *Stream, bf *BriefFile, num string) {
	path, reg := bf.Path, c.registry()
	if reg == nil {
		c.prob("%s: brief is schema brief-v2 but docs/streams/graph-repos.yaml (schema graph-repos-v1) is absent — a v2 tree requires the alias registry", path)
	}
	cell, alias, stream, n, ok := splitGlobalID(bf.Brief)
	switch {
	case strings.Contains(bf.Brief, "/") && !strings.Contains(bf.Brief, ":"):
		c.prob("%s: brief %q uses the brief-v1 <stream>/<NN> form, but this is a brief-v2 file — v2 ids are the hierarchical <cell>:<repo>:<stream>:<NN> form", path, bf.Brief)
	case !ok:
		c.prob("%s: brief %q is not a hierarchical <cell>:<repo>:<stream>:<NN> id", path, bf.Brief)
	default:
		if stream != s.Name || n != num {
			c.prob("%s: brief %q stream/NN (%s/%s) does not match the file path (%s/%s)", path, bf.Brief, stream, n, s.Name, num)
		}
		if reg == nil {
			break
		}
		if cell != reg.Cell {
			c.prob("%s: brief %q cell %q does not match docs/streams/graph-repos.yaml cell %q", path, bf.Brief, cell, reg.Cell)
		}
		if _, known := reg.Repos[alias]; !known {
			c.prob("%s: brief %q repo alias %q is not in docs/streams/graph-repos.yaml", path, bf.Brief, alias)
		}
	}
	if bf.Version < 1 {
		c.prob("%s: version must be an integer >= 1, got %d", path, bf.Version)
	}
	if bf.ID != "" && !uuidV4.MatchString(bf.ID) {
		c.prob("%s: id %q is not a uuid v4", path, bf.ID)
	}
	for _, list := range []struct {
		field string
		edges []GraphEdge
	}{{"gates", bf.Gates}, {"feathers", bf.Feathers}} {
		for _, e := range list.edges {
			if !in(e.Type, edgeTypes...) {
				c.prob("%s: %s edge on %q has unknown type %q (want one of: %s)", path, list.field, e.Ref, e.Type, strings.Join(edgeTypes, ", "))
			}
			if why := reg.badRef(e.Ref); why != "" {
				c.prob("%s: %s edge ref %s", path, list.field, why)
			}
		}
	}
	for _, ref := range bf.Supersedes {
		if why := reg.badRef(ref); why != "" {
			c.prob("%s: supersedes ref %s", path, why)
		}
	}
	if bf.ID == "" {
		return
	}
	if prev, dup := c.uuidOwner[bf.ID]; dup {
		c.prob("%s: id %q is already used by %s — a brief id (uuid) is minted once and never reused", path, bf.ID, prev)
	} else {
		c.uuidOwner[bf.ID] = path
	}
}

func shardShape(shards []Shard) (out []string) {
	bad := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	if len(shards) == 1 {
		bad("parallel-streams: declares %d shard; parallel dispatch needs at least 2 — remove the field or declare the second shard", len(shards))
	}
	seen := map[string]bool{}
	for _, s := range shards {
		name := strings.TrimSpace(s.Name)
		if name == "" {
			bad("parallel-streams: a shard has an empty name — a shard is claimed, dispatched and reported by name")
		} else if seen[name] {
			bad("parallel-streams: shard %q is declared twice — two shards with one name share one claim key, so one of them is invisible to the dispatcher", name)
		}
		seen[name] = true
		if len(s.Files) == 0 {
			bad("parallel-streams: shard %q declares no files: globs — an unscoped shard has no scope to be disjoint from", name)
		}
	}
	return out
}

func badBudget(raw string) string {
	val := strings.TrimSpace(raw)
	if val == "" {
		return `is empty — write the amount with its unit, e.g. "400k tokens" or "25 USD", or drop the key`
	}
	m := budgetRe.FindStringSubmatch(val)
	if m == nil {
		if _, err := strconv.ParseFloat(strings.TrimRight(val, "kM"), 64); err == nil {
			return fmt.Sprintf(`%q has no unit — a budget states what it is counted in, e.g. "%s tokens" or "%s USD"`, raw, val, val)
		}
		return fmt.Sprintf("%q is not a budget — want <amount>[k|M] <unit>, the unit being `tokens` or a three-letter currency code (e.g. \"400k tokens\", \"25 USD\")", raw)
	}
	if n, err := strconv.ParseFloat(m[1], 64); err != nil || n <= 0 {
		return fmt.Sprintf("%q must be a positive amount", raw)
	}
	return ""
}

func (c *briefChecker) outcome(raw string) (problem, notice string) {
	val, reg := strings.TrimSpace(raw), c.registry()
	if val == "none" {
		return "", ""
	}
	if val == "" {
		return `is empty — name the requirement id (REQ-<slug>) this brief should move, or write "outcome: none"`, ""
	}
	entries, err := c.requirements()
	cross := requirementCrossRef.MatchString(val)
	switch why := badRequirementRef(val, reg); {
	case why != "" && cross:
		return why, ""
	case why != "":
		return fmt.Sprintf("%q is not a registered outcome — want a requirement id from docs/streams/requirements/ (REQ-<slug>, or <alias>:REQ-<slug> cross-repo), or none", raw), ""
	case cross:
		return "", fmt.Sprintf("%s names a requirement in another repo's register — could-not-check offline (not verified to exist)", val)
	case err != nil:
		return "", fmt.Sprintf("%s: could-not-check — the requirement register is unreadable (%v)", val, err)
	case !slices.ContainsFunc(entries, func(e Requirement) bool { return strings.TrimSpace(e.ID) == val }):
		return fmt.Sprintf("names %s, which no requirement in docs/streams/requirements/ defines — an unknown outcome id (a typo, or a requirement never registered)", val), ""
	}
	return "", ""
}

func (c *briefChecker) declaredFiles(bf *BriefFile) {
	path := bf.Path
	tags := briefdoc.BriefFilesTags(bf.Body)
	var reg *aliasRegistry
	if len(tags) > 0 {
		reg = c.registry()
	}
	for i, tag := range tags {
		if slices.Contains(tags[:i], tag) {
			continue
		}
		if reg == nil {
			c.note("[declared-file-alias] %s: COULD-NOT-CHECK repository alias `%s` without a readable graph-repos.yaml", path, tag)
		} else if _, ok := reg.Repos[tag]; !ok {
			c.note("[declared-file-alias] %s: unknown repository alias `%s` in Context files; use an alias from graph-repos.yaml", path, tag)
		}
	}
	entries, err := briefdoc.DeclaredFileLocations(bf.Body)
	if err != nil {
		var refusal *briefdoc.Refusal
		if errors.As(err, &refusal) {
			c.note("%s: [declared-files] line %d: %s", path, bf.bodyLine+refusal.Line, refusal.Msg)
		} else {
			c.note("%s: [declared-files] COULD-NOT-CHECK declaration: %v", path, err)
		}
		return
	}
	var strict, loose []string
	for _, d := range entries {
		strict = append(strict, d.Path)
		if d.Planned || strings.ContainsAny(d.Path, "/?*[") {
			continue
		}
		if _, err := os.Lstat(filepath.Join(c.root, d.Path)); os.IsNotExist(err) {
			c.note("%s: [declared-files] line %d: missing root path %q; use its repository-relative path or mark a new file (planned)", path, bf.bodyLine+d.Line, d.Path)
		} else if err != nil {
			c.note("%s: [declared-files] line %d: COULD-NOT-CHECK root path %q: %v", path, bf.bodyLine+d.Line, d.Path, err)
		}
	}
	for _, raw := range bf.DeclaredPaths {
		if expanded, err := briefdoc.ExpandDeclaration(briefdoc.TrimScopeAnnotation(raw)); err == nil {
			loose = append(loose, expanded...)
		} else {
			loose = append(loose, raw)
		}
	}
	slices.Sort(loose)
	loose = slices.Compact(loose)
	slices.Sort(strict)
	for i := range max(len(strict), len(loose)) {
		if i < len(strict) && i < len(loose) && strict[i] == loose[i] {
			continue
		}
		reader, entry := "authoring diagnostics", ""
		if i == len(loose) || i < len(strict) && strict[i] < loose[i] {
			reader, entry = "declared inputs", strict[i]
		} else {
			entry = loose[i]
		}
		c.note("%s: [declared-files] Context files resolve to different paths: only %s includes %q", path, reader, entry)
		break
	}
}

// Withdrawal is what a brief-v3 file says about being withdrawn. The has flags keep "present but empty" apart.
type Withdrawal struct {
	keys         []string
	Date, Reason string
	SupersededBy []string
	context      *contextPin
}

func (r *fieldReader) withdrawal() *Withdrawal {
	w := &Withdrawal{}
	for _, k := range []string{"withdrawn-date", "withdrawn-reason", "superseded-by", "withdrawal-context"} {
		if _, ok := r.data[k]; ok {
			w.keys = append(w.keys, k)
		}
	}
	if len(w.keys) == 0 {
		return nil
	}
	switch d := r.data["withdrawn-date"].(type) {
	case string:
		w.Date = strings.TrimSpace(d)
	case time.Time:
		w.Date = d.Format(time.DateOnly)
	case nil:
	default:
		r.badf("withdrawn-date must be a YYYY-MM-DD string")
	}
	if val := r.data["withdrawn-reason"]; val != nil {
		s, ok := val.(string)
		if !ok {
			r.badf("withdrawn-reason must be a string")
		}
		w.Reason = strings.TrimSpace(s)
	}
	field(r, "superseded-by", &w.SupersededBy, stringList)
	for i := range w.SupersededBy {
		w.SupersededBy[i] = strings.TrimSpace(w.SupersededBy[i])
	}
	if in("withdrawal-context", w.keys...) {
		w.context = readContextPin(r)
	}
	return w
}

func (c *briefChecker) withdrawal(s *Stream, bf *BriefFile, row *Brief, id string) {
	path, w := bf.Path, bf.Withdrawal
	withdrawn := isWithdrawn(row.Status)
	carries := in(bf.Schema, schemaV3, schemaV4)
	switch {
	case !carries && withdrawn:
		c.prob("%s: brief %s is withdrawn but is schema %s — a withdrawn brief must be schema brief-v3 or brief-v4", path, id, bf.Schema)
	case !carries:
	case !withdrawn && w != nil:
		c.prob("%s: brief %s carries %s but its README status is %q — these keys belong only to a `withdrawn` brief; set the Status cell to withdrawn or remove them", path, id, strings.Join(w.keys, ", "), row.Status)
	case withdrawn:
		if w == nil {
			w = &Withdrawal{}
		}
		if w.Date == "" {
			c.prob("%s: brief %s is withdrawn but has no withdrawn-date — add `withdrawn-date: \"YYYY-MM-DD\"`", path, id)
		} else if len(w.Date) != 10 || strings.Trim(w.Date[:4]+w.Date[5:7]+w.Date[8:], "0123456789") != "" || w.Date[4] != '-' || w.Date[7] != '-' {
			c.prob("%s: brief %s withdrawn-date %q is not YYYY-MM-DD", path, id, w.Date)
		} else if _, ok := isoDate(w.Date); !ok {
			c.prob("%s: brief %s withdrawn-date %q is not a calendar date", path, id, w.Date)
		}
		if w.Reason == "" {
			c.prob("%s: brief %s is withdrawn but has no non-empty withdrawn-reason — say why, and what survives where", path, id)
		}
		for _, ref := range w.SupersededBy {
			c.successor(path, id, bf.Brief, ref)
		}
		if w.context != nil {
			for _, fault := range c.contextFaults(bf) {
				c.prob("%s: withdrawal-context: %s", path, fault)
			}
		} else if row.Verified != "" || row.Reviewed != "" || briefdoc.HasContent(bf.Evidence) || bf.Gate == "human" {
			c.note("%s: withdrawn brief %s retains execution/review obligations — preserve Evidence and Verified/Reviewed history; record a withdrawal-context for the revision-bound amendment and active-work treatment (offline claim coverage is could-not-check)", path, id)
		}
		if c.successorCycle(s.Name+"/"+row.Num, map[string]bool{}, map[string]bool{}) {
			c.prob("%s: superseded-by cycle among configured withdrawn briefs — a successor chain must terminate", path)
		}
	}
	for _, dep := range bf.Depends {
		target := c.ownBrief(dep)
		if target == nil || !isWithdrawn(target.Status) {
			continue
		}
		succ := "no successor (won't-fix)"
		if list := c.successors(dep); len(list) > 0 {
			succ = "successor " + strings.Join(list, ", ")
		}
		c.note("%s: depends on %s, which is withdrawn — %s; re-point the dependency (a withdrawn brief never satisfies a depends edge)", path, dep, succ)
	}
}

func (v *View) ownBrief(id string) *Brief {
	stream, num, _ := strings.Cut(id, "/")
	for _, s := range v.universe {
		if s.Name == stream {
			return s.row(num)
		}
	}
	return nil
}

// successors come from the brief's file, which may not have been joined to its row yet.
func (v *View) successors(id string) []string {
	stream, num, _ := strings.Cut(id, "/")
	for _, s := range v.universe {
		if s.Name != stream {
			continue
		}
		for _, path := range v.briefPaths(s) {
			if n, ok := briefNum(path); ok && n == num {
				if bf, err := v.brief(path); err == nil && bf != nil && bf.Withdrawal != nil {
					return bf.Withdrawal.SupersededBy
				}
				break
			}
		}
		if row := s.row(num); row != nil {
			return row.SupersededBy
		}
		return nil
	}
	return nil
}

// ownIdentity is the root's <cell>:<alias>, declared by the registry or by its first v2 brief.
func (v *View) ownIdentity() string {
	return once(v, "ownIdentity", func() string {
		if reg, _ := v.aliases(); reg != nil && reg.Self != "" {
			return reg.Cell + ":" + reg.Self
		}
		for c := range v.cards(v.universe) {
			if cell, alias, _, _, ok := splitGlobalID(c.File.Brief); ok && v2Family(c.File.Schema) {
				return cell + ":" + alias
			}
		}
		return ""
	})
}

func (c *briefChecker) successor(path, id, fullID, ref string) {
	local := ref
	switch {
	case ref == "":
		c.prob("%s: superseded-by has an empty entry", path)
		return
	case globalBriefID.MatchString(ref):
		seg := strings.Split(ref, ":")
		cell, alias, _, _, _ := splitGlobalID(fullID)
		if want := seg[0] + ":" + seg[1]; want != cell+":"+alias && want != c.ownIdentity() {
			c.note("%s: superseded-by %q: could-not-check target existence or successor chain — root not configured; syntax checked only", path, ref)
			return
		}
		local = seg[2] + "/" + seg[3]
	case !refInRepoBrief.MatchString(ref):
		c.prob("%s: superseded-by %q is not a brief id (want <stream>/<NN> for this repo, or the global <cell>:<repo-alias>:<stream>:<NN>)", path, ref)
		return
	}
	stream, num, _ := strings.Cut(local, "/")
	switch {
	case local == id:
		c.prob("%s: superseded-by %q is the brief itself — a brief cannot supersede itself", path, ref)
	case c.ownBrief(local) != nil:
	case local == ref:
		c.prob("%s: superseded-by %q does not resolve to a brief in this repo (no README row %s in stream %s)", path, ref, num, stream)
	default:
		c.prob("%s: superseded-by %q does not resolve — no README row %s in stream %s of the configured root it names", path, ref, num, stream)
	}
}

func (c *briefChecker) successorCycle(id string, visiting, done map[string]bool) bool {
	if visiting[id] {
		return true
	}
	if row := c.ownBrief(id); done[id] || row == nil || !isWithdrawn(row.Status) {
		return false
	}
	visiting[id] = true
	for _, ref := range c.successors(id) {
		if cell, alias, stream, num, ok := splitGlobalID(ref); ok && globalBriefID.MatchString(ref) && cell+":"+alias == c.ownIdentity() {
			ref = stream + "/" + num
		}
		if refInRepoBrief.MatchString(ref) && c.successorCycle(ref, visiting, done) {
			return true
		}
	}
	delete(visiting, id)
	done[id] = true
	return false
}

var (
	failHeadingRe = regexp.MustCompile(`^#{3,6}[ \t]`)
	anyDateRe     = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)
	fixIssueRe    = regexp.MustCompile(`(?i)\b(?:fix(?:es|ed)?|repair(?:s|ed)?)(?:\s+issue)?\s+#([0-9]+)\b`)
)

// waiting is what an unfinished brief is waiting on: a sign-off card, or a re-run after a fix landed.
func (v *View) waiting(bf *BriefFile, status string) string {
	if !in(status, "in-progress", "implemented", "verified") {
		return ""
	}
	fallback := ""
	if bf.Gate == "human" && bf.DecisionIssue == 0 {
		fallback = fmt.Sprintf("%s: brief %s is gate:human at %s but has no decision-issue — file one via --decision-issues", bf.Path, bf.Brief, status)
	}
	var lines []string
	stripped, _ := stripComments(blankFences(bf.Evidence))
	for line := range strings.SplitSeq(stripped, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), ">") {
			lines = append(lines, briefdoc.StrikethroughRe.ReplaceAllString(line, ""))
		}
	}
	evidence := strings.Join(lines, "\n")
	switch briefdoc.LastVerdict(evidence, false) {
	case briefdoc.VerdictFail:
		date, ok := failDate(lines)
		sha := ""
		if ok {
			sha, ok = v.fixAfter(bf, date)
		}
		if !ok {
			return strings.TrimSpace(fallback + "\n" + fmt.Sprintf("%s: could-not-check stale FAIL — Evidence date or main history unavailable; verify-desk must assess and arrange independent re-verification", bf.Path))
		}
		if sha != "" {
			return fmt.Sprintf("%s: brief %s has stale FAIL — newest relevant main commit %s postdates Evidence %s; a non-implementer RE-VERIFY supersedes it", bf.Path, bf.Brief, sha, date.Format(time.DateOnly))
		}
	case briefdoc.VerdictPass:
		if fallback != "" && strictPass(evidence) && !failAfterPass(evidence) {
			return fmt.Sprintf("%s: brief %s sign-off card missing — verify-desk lands the marker / verify-gate-open files the card", bf.Path, bf.Brief)
		}
	}
	return fallback
}

// failDate is the latest date in the block that holds the last verdict line.
func failDate(lines []string) (date time.Time, ok bool) {
	heading := func(i int) bool { return failHeadingRe.MatchString(strings.TrimSpace(lines[i])) }
	verdict := briefdoc.PassFailVerdictRe.MatchString
	last := -1
	for i, line := range lines {
		if verdict(line) {
			last = i
		}
	}
	if last < 0 {
		return date, false
	}
	start, end := last, last+1
	for start > 0 && !heading(start) && (heading(start-1) || !verdict(lines[start-1])) {
		start--
	}
	for end < len(lines) && !heading(end) {
		end++
	}
	for _, s := range anyDateRe.FindAllString(strings.Join(lines[start:end], "\n"), -1) {
		if d, ok := isoDate(s); ok && d.After(date) {
			date = d
		}
	}
	return date, !date.IsZero()
}

// fixAfter is the newest main commit, dated after the failed run's day, that touches the brief's files or names its issues.
func (v *View) fixAfter(bf *BriefFile, date time.Time) (sha string, ok bool) {
	line := v.mainLine()
	issues := map[string]bool{}
	for _, n := range bf.Issues {
		issues[strconv.Itoa(n)] = true
	}
	for _, m := range fixIssueRe.FindAllStringSubmatch(bf.Body, -1) {
		issues[strconv.Itoa(atoi(m[1]))] = true
	}
	if !v.git.complete() || line == nil || len(bf.DeclaredRaw) == 0 && len(issues) == 0 {
		return "", false
	}
	var newest time.Time
	take := func(c *mainCommit) {
		if !c.when().Before(date.AddDate(0, 0, 1)) && c.when().After(newest) {
			newest, sha = c.when(), c.short
		}
	}
	if len(bf.DeclaredRaw) > 0 {
		touching, ok := v.mainCommitsTouching(bf.DeclaredRaw)
		if !ok {
			return "", false
		}
		for _, c := range touching {
			take(c)
		}
	}
	for _, c := range line {
		for n := range issues {
			if c.issues[n] {
				take(c)
				break
			}
		}
	}
	return sha, true
}
