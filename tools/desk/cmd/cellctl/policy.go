package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

// This file ports the CELL_MODEL_POLICY semantics #1388 added to the shell oracle
// (tools/cellctl/testdata/cellctl-shell-oracle.sh's model_policy()/apply_model_policy()/
// policy_claude_preflight()) into the Go binary — example-stream/10 shipped the Go port without
// them (assay#1390). The oracle and docs/cellctl-model-policy.md are the spec;
// tools/cellctl/tests/model-policy.test.py is the behavioural ORACLE this file's tests port cases
// from. See the PR body for exactly which oracle behaviours this file does, and does not, carry
// over — some of the oracle's launch-time mechanics (the live PreModelSwitch/PreToolUse Claude Code
// hook wiring, the local/managed settings.json availableModels/modelOverrides conflict scan, and
// the `up`/`check` per-role preflight loops) were ported afterwards in policy_enforce.go
// (assay#1392); the schema, resolution, deny and effort-propagation contract lives here.

// policyTierNames is the fixed four-tier ladder every provider must pin exactly.
var policyTierNames = []string{"top", "strong", "mid", "fast"}

// policyAliasToTier is the model-name alias each tier answers to, on top of the tier name itself.
// The Gemini 4 family words (#7918) answer too: `neon` and `carbon` are strong, `hydrogen` fast.
var policyAliasToTier = map[string]string{
	"fable": "top", "opus": "strong", "sonnet": "mid", "haiku": "fast",
	"neon": "strong", "carbon": "strong", "hydrogen": "fast",
}

// claudeSlotAliases are the aliases the claude harness exports as ANTHROPIC_DEFAULT_<ALIAS>_MODEL.
var claudeSlotAliases = []string{"fable", "opus", "sonnet", "haiku"}

// policyKnownRoles is the fixed role set a policy's `roles` map may name.
var policyKnownRoles = []string{"the-desk", "worker-desk", "review-desk", "verify-desk", "intake-desk"}

var claudeEffortLevels = []string{"low", "medium", "high", "xhigh", "max"}
var codexEffortLevels = []string{"minimal", "low", "medium", "high", "xhigh"}

// cursorEffortLevels is the cursor harness's whole effort vocabulary. The Cursor agent CLI has
// no effort flag: a Cursor model's reasoning level is part of its exact model ID, so the only
// effort a cursor tier can name is the selected model's own default.
var cursorEffortLevels = []string{"default"}

// policyHarnessFor is the one name/harness pairing rule: the provider named codex is the
// codex harness, the provider named cursor is the cursor harness, every other provider is
// claude. A harness is never chosen by anything but the provider name.
func policyHarnessFor(provider string) string {
	switch provider {
	case "codex", "cursor":
		return provider
	}
	return "claude"
}

// policyHarnessBinary is the executable a policy harness launches.
func policyHarnessBinary(harness string) string {
	if harness == "cursor" {
		return "agent"
	}
	return harness
}

// policyHarnessRequest is the harness a launch asks the policy for. A cursor cell or a
// --harness cursor run always asks for cursor, so the policy either resolves its cursor
// provider or refuses; it never silently launches the role on another harness.
func policyHarnessRequest(effective, flag string) string {
	if effective == "cursor" {
		return "cursor"
	}
	return flag
}

// HasCursorProvider reports whether the policy governs the cursor harness at all.
func (m *ModelPolicy) HasCursorProvider() bool {
	p, ok := m.Providers["cursor"]
	return ok && p.Harness == "cursor"
}

// nativeAuth reports whether the resolved route authenticates through its own harness
// (anthropic, codex, and every cursor route) rather than through a CELL_PROVIDER_* endpoint
// and credential variable. desk and check share it, so a launch and its check agree.
func (r *PolicyResolution) nativeAuth() bool {
	return r.Provider == "anthropic" || r.Provider == "codex" || r.Harness == "cursor"
}

// errNoCursorProvider is the refusal for a cursor launch under a policy that has no cursor
// provider: the policy does not govern cursor, so nothing may launch it.
func errNoCursorProvider() error {
	return policyFail("model policy has no cursor provider; add a cursor provider to the policy (docs/cellctl-model-policy.md) or use another harness")
}

var policyModelIDRe = regexp.MustCompile(`^[A-Za-z0-9_.:/-]+(\[1m\])?$`)
var policyProviderNameRe = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// PolicyTier is one provider's one tier: an EXACT model ID (never a floating alias), its default
// effort and the efforts that ID actually supports.
type PolicyTier struct {
	Model            string
	Effort           string
	SupportedEfforts []string
}

// PolicyProvider is one entry of the policy's `providers` map.
type PolicyProvider struct {
	Harness string
	Tiers   map[string]PolicyTier
}

// PolicyRole is one entry of the policy's `roles` map: which provider and which of its tiers.
type PolicyRole struct {
	Provider string
	Tier     string
}

// ModelPolicy is a loaded, SCHEMA-VALIDATED CELL_MODEL_POLICY file. Validation covers every
// provider and role in the file, not only the ones the current invocation's role touches — a
// typo in an unused provider still refuses the whole policy (docs/cellctl-model-policy.md
// "Resolution").
type ModelPolicy struct {
	Schema        int
	Deny          []string
	Providers     map[string]PolicyProvider
	Roles         map[string]PolicyRole
	ProviderDesks map[string]map[string]ProviderDesk
	// Banned is the policy's own `deny` globs. The built-in Opus 5.0 prohibition is not listed
	// here: policyDenied applies it to every value, even when `deny` is empty or omitted — the
	// prohibition is not something a policy file can lift.
	Banned []string
	SHA256 string
}

func policyFail(format string, args ...any) error {
	return fmt.Errorf("model-policy: "+format, args...)
}

// exactKeys reports whether m's key set is exactly `keys` — no fewer, no more. It is how this
// file ports every one of the oracle's `set(x) != {...}` refusals (a required field missing OR
// an unexpected extra field are the SAME refusal).
func exactKeys(m map[string]json.RawMessage, keys ...string) bool {
	if len(m) != len(keys) {
		return false
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return false
		}
	}
	return true
}

func exactKeysSlice(m map[string]json.RawMessage, keys []string) bool {
	return exactKeys(m, keys...)
}

func contains(set []string, v string) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}
	return false
}

func allIn(vals, allowed []string) bool {
	for _, v := range vals {
		if !contains(allowed, v) {
			return false
		}
	}
	return true
}

// policyBase strips a trailing (case-insensitive) "[1m]" context suffix and lowercases the rest —
// the form every alias/tier/deny comparison is made in, so `Opus5`, `OPUS-5[1m]` and `opus-5` are
// one value for matching purposes.
func policyBase(value string) string {
	lower := strings.ToLower(value)
	return strings.TrimSuffix(lower, "[1m]")
}

func isFloatingAlias(base string) bool {
	if contains(policyTierNames, base) || strings.HasSuffix(base, "-latest") {
		return true
	}
	for alias := range policyAliasToTier {
		if base == alias {
			return true
		}
	}
	switch base {
	case "default", "best", "latest", "inherit", "opusplan":
		return true
	}
	return false
}

// globToRegex translates a shell-glob DENY pattern (`*`/`?` only — the only metacharacters the
// example policy and the oracle's fnmatch-based deny list use) into an ANCHORED regex. This is
// NOT filepath.Match/path.Match: both of those treat '/' as a path separator `*` will not cross,
// but a denied model id can legitimately contain one (`gateway/claude-opus-5`), and the oracle's
// fnmatch does not special-case it either.
func globToRegex(pat string) string {
	var b strings.Builder
	b.WriteString("^")
	for _, r := range pat {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteString("$")
	return b.String()
}

// policyDenied reports whether value is refused: always for the built-in Opus 5.0 prohibition
// (isBannedOpus50), and otherwise when it matches one of the policy's `deny` globs in banned.
func policyDenied(value string, banned []string) bool {
	b := policyBase(value)
	if isBannedOpus50(b) {
		return true
	}
	for _, pat := range banned {
		if regexp.MustCompile(globToRegex(strings.ToLower(pat))).MatchString(b) {
			return true
		}
	}
	return false
}

// loadModelPolicy reads, parses and fully validates one CELL_MODEL_POLICY file — schema, deny,
// every provider (harness/tiers shape, exact model IDs, floating-alias refusal, per-harness
// effort levels, the GLM/K3 effort restriction) and every role (known name, provider+tier only,
// both resolvable). A single sha256 of the raw bytes is computed once and carried on the result
// (docs/cellctl-model-policy.md "Inspect, launch and verify adoption": `show`/dry-run print it).
func loadModelPolicy(path string) (*ModelPolicy, error) {
	raw, err := readPolicySource(path)
	if err != nil {
		return nil, policyFail("cannot read policy file %s: %v", path, err)
	}
	return parseModelPolicy(raw, path)
}

// readPolicySource reads a file that locates or carries the model policy, refusing anything that
// is not a regular file. The open is non-blocking, so a FIFO (or a device) at a policy path
// cannot block the caller; the model-policy hook takes these paths from its inherited
// environment, and a hook that hangs is a hook Claude Code eventually skips. A missing file
// still reports os.ErrNotExist, which the catalog lookup relies on.
func readPolicySource(path string) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file (%s)", path, info.Mode().Type())
	}
	return io.ReadAll(f)
}

func parseModelPolicy(raw []byte, path string) (*ModelPolicy, error) {
	sum := sha256.Sum256(raw)
	m := &ModelPolicy{SHA256: hex.EncodeToString(sum[:])}

	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil, policyFail("invalid JSON in %s: %v", path, err)
	}
	for k := range top {
		switch k {
		case "schema", "deny", "providers", "roles":
		default:
			return nil, policyFail("unknown policy field %q", k)
		}
	}
	var schema int
	if v, ok := top["schema"]; ok {
		_ = json.Unmarshal(v, &schema)
	}
	if schema != 1 {
		return nil, policyFail("unsupported schema (expected 1)")
	}
	m.Schema = schema

	var deny []string
	if v, ok := top["deny"]; ok {
		if err := json.Unmarshal(v, &deny); err != nil {
			return nil, policyFail("deny must contain nonempty model patterns")
		}
	}
	for _, d := range deny {
		if d == "" {
			return nil, policyFail("deny must contain nonempty model patterns")
		}
	}
	m.Deny = deny
	// The built-in Opus-5.0 prohibition is NOT a pattern here: policyDenied applies it to every
	// value via isBannedOpus50 (model.go), which matches the 5.0 id by version — so a policy file
	// cannot lift it, and a suffixed 5.0 id (a date, a provider tail) is the same tier as
	// `claude-opus-5`, while Opus 5.5 (`claude-opus-5-5`) and the other 5.x minors stay allowed.
	m.Banned = append([]string{}, deny...)

	providersRaw, ok := top["providers"]
	if !ok {
		return nil, policyFail("missing providers")
	}
	var providersMap map[string]json.RawMessage
	if err := json.Unmarshal(providersRaw, &providersMap); err != nil {
		return nil, policyFail("invalid providers: %v", err)
	}
	m.Providers = map[string]PolicyProvider{}
	for name, praw := range providersMap {
		if !policyProviderNameRe.MatchString(name) {
			return nil, policyFail("invalid provider name %q", name)
		}
		var item map[string]json.RawMessage
		if err := json.Unmarshal(praw, &item); err != nil {
			return nil, policyFail("provider %q: %v", name, err)
		}
		if !exactKeys(item, "harness", "tiers") {
			return nil, policyFail("provider must contain harness and tiers")
		}
		var harness string
		_ = json.Unmarshal(item["harness"], &harness)
		if harness != policyHarnessFor(name) {
			return nil, policyFail("codex provider requires codex harness; cursor provider requires cursor harness; other providers require claude")
		}
		var tiersMap map[string]json.RawMessage
		if err := json.Unmarshal(item["tiers"], &tiersMap); err != nil {
			return nil, policyFail("provider %q: invalid tiers: %v", name, err)
		}
		if !exactKeysSlice(tiersMap, policyTierNames) {
			return nil, policyFail("%s must pin top, strong, mid and fast", name)
		}
		tiers := map[string]PolicyTier{}
		for tierName, traw := range tiersMap {
			var spec map[string]json.RawMessage
			if err := json.Unmarshal(traw, &spec); err != nil {
				return nil, policyFail("tier must contain model, effort and supported_efforts")
			}
			if !exactKeys(spec, "model", "effort", "supported_efforts") {
				return nil, policyFail("tier must contain model, effort and supported_efforts")
			}
			var value, effort string
			var supported []string
			_ = json.Unmarshal(spec["model"], &value)
			_ = json.Unmarshal(spec["effort"], &effort)
			if err := json.Unmarshal(spec["supported_efforts"], &supported); err != nil {
				return nil, policyFail("unsupported effort for %s/%s", name, tierName)
			}
			// The [1m] context suffix is a Claude Code selector; Cursor takes no bracket form.
			if value == "" || !policyModelIDRe.MatchString(value) || (harness == "cursor" && strings.HasSuffix(value, "[1m]")) {
				return nil, policyFail("invalid exact model ID")
			}
			if isFloatingAlias(policyBase(value)) || (harness == "cursor" && policyBase(value) == "auto") {
				return nil, policyFail("tier targets must be exact IDs, not floating aliases")
			}
			if policyDenied(value, m.Banned) {
				return nil, policyFail("tier map contains denied model %s", value)
			}
			levels := claudeEffortLevels
			switch harness {
			case "codex":
				levels = codexEffortLevels
			case "cursor":
				levels = cursorEffortLevels
			}
			if len(supported) == 0 || !allIn(supported, levels) || !contains(supported, effort) {
				return nil, policyFail("unsupported effort for %s/%s", name, tierName)
			}
			if (strings.HasPrefix(value, "glm-5.3") || policyBase(value) == "k3" || policyBase(value) == "k3-256k") && !allIn(supported, []string{"low", "high", "max"}) {
				return nil, policyFail("GLM 5.3 and Kimi K3 support low, high or max effort")
			}
			tiers[tierName] = PolicyTier{Model: value, Effort: effort, SupportedEfforts: supported}
		}
		m.Providers[name] = PolicyProvider{Harness: harness, Tiers: tiers}
	}

	rolesRaw, ok := top["roles"]
	if !ok {
		return nil, policyFail("missing roles")
	}
	var rolesMap map[string]json.RawMessage
	if err := json.Unmarshal(rolesRaw, &rolesMap); err != nil {
		return nil, policyFail("invalid roles: %v", err)
	}
	m.Roles = map[string]PolicyRole{}
	// A policy written before the review-desk rename keys the review role by its retired
	// spelling; it is folded, and a new-name entry wins when both are present.
	rolesMap = foldRoleKeys(rolesMap)
	for name, rraw := range rolesMap {
		if !contains(policyKnownRoles, name) {
			return nil, policyFail("unknown role %s", name)
		}
		var item map[string]json.RawMessage
		if err := json.Unmarshal(rraw, &item); err != nil {
			return nil, policyFail("role %q: %v", name, err)
		}
		if !exactKeys(item, "provider", "tier") {
			return nil, policyFail("role must contain provider and tier")
		}
		var provider, tier string
		_ = json.Unmarshal(item["provider"], &provider)
		_ = json.Unmarshal(item["tier"], &tier)
		if _, ok := m.Providers[provider]; !ok {
			return nil, policyFail("unknown provider or tier for %s", name)
		}
		if !contains(policyTierNames, tier) {
			return nil, policyFail("unknown provider or tier for %s", name)
		}
		m.Roles[name] = PolicyRole{Provider: provider, Tier: tier}
	}

	return m, nil
}

// resolveInTiers is the shared alias/tier/exact-ID resolver the oracle's `resolve()` nested
// function implements, used both for the top-level role resolution and for an explicit
// --model/--provider override or a child-model request. `value` is never empty (callers check).
func resolveInTiers(tiers map[string]PolicyTier, value string, banned []string) (*PolicyTier, string, error) {
	if value == "" {
		return nil, "", policyFail("empty model request")
	}
	if policyDenied(value, banned) {
		return nil, "", policyFail("denied model %s", value)
	}
	base := policyBase(value)
	tierName := base
	if alias, ok := policyAliasToTier[base]; ok {
		tierName = alias
	}
	if spec, ok := tiers[tierName]; ok {
		if strings.HasSuffix(strings.ToLower(value), "[1m]") && !strings.HasSuffix(strings.ToLower(spec.Model), "[1m]") {
			return nil, "", policyFail("context suffix not pinned for %s", value)
		}
		cp := spec
		return &cp, tierName, nil
	}
	var matches []PolicyTier
	var matchTiers []string
	for tn, spec := range tiers {
		if value == spec.Model {
			matches = append(matches, spec)
			matchTiers = append(matchTiers, tn)
		}
	}
	if len(matches) > 0 {
		efforts := map[string]bool{}
		for _, mm := range matches {
			efforts[mm.Effort] = true
		}
		if len(efforts) != 1 {
			return nil, "", policyFail("ambiguous effort for model ID; request a tier instead")
		}
		cp := matches[0]
		return &cp, matchTiers[0], nil
	}
	return nil, "", policyFail("unmapped model %s", value)
}

// PolicyResolution is one role's fully resolved provider/harness/model/effort, plus what the
// launch needs to propagate that: the CLAUDE env block (ANTHROPIC_* aliases, the subagent
// model) or the CODEX `-c` argv fragments (which do carry the effort). `tiers`/`banned` are carried so a later
// ResolveChild call resolves within the SAME provider's tier map without re-loading the file.
type PolicyResolution struct {
	Provider     string
	Harness      string
	Role         string
	Model        string
	Effort       string
	Tier         string
	PolicySHA256 string
	// Requested is the explicit --model/DESK_MODEL_OVERRIDE this resolution was made for ("" for
	// the role's own tier). The runtime hook re-resolves with the SAME request, so the parent
	// effort it checks a child against is the one the window actually launched with.
	Requested string
	ClaudeEnv map[string]string
	CodexArgs []string

	tiers  map[string]PolicyTier
	banned []string
}

// Resolve is the port of the oracle's `model_policy resolve|launch`: given a role, an optional
// --provider/--model/--harness override (any of which may be empty), it returns the one
// provider/model/effort that role's window boots with, or an error naming exactly what refused.
func (m *ModelPolicy) Resolve(role, providerOverride, requested, harnessOverride string) (*PolicyResolution, error) {
	assignment, ok := m.Roles[role]
	if !ok {
		return nil, policyFail("unknown role %s", role)
	}
	provider := providerOverride
	if provider == "" {
		if harnessOverride == "codex" || harnessOverride == "cursor" {
			provider = harnessOverride
		} else {
			provider = assignment.Provider
		}
	}
	entry, ok := m.Providers[provider]
	if !ok {
		return nil, policyFail("unknown provider or tier for %s", role)
	}
	harness := entry.Harness
	if harnessOverride != "" && harnessOverride != harness {
		return nil, policyFail("harness override disagrees with provider; select a matching --provider")
	}

	desk, hasDesk := m.ProviderDesks[provider][role]
	if hasDesk {
		assignment.Tier = desk.Tier
	}
	var selected *PolicyTier
	var tierName string
	if requested != "" {
		var err error
		selected, tierName, err = resolveInTiers(entry.Tiers, requested, m.Banned)
		if err != nil {
			return nil, err
		}
	} else {
		t, ok := entry.Tiers[assignment.Tier]
		if !ok {
			return nil, policyFail("unknown provider or tier for %s", role)
		}
		selected, tierName = &t, assignment.Tier
	}
	model, effort := selected.Model, selected.Effort
	if hasDesk && requested == "" && desk.Effort != "" {
		effort = desk.Effort
	}
	// the-desk must run a valid TOP tier. isOpusPin is the single source of the "which opus tiers
	// are refused for the-desk" decision (model.go): the bare `opus` alias, `claude-opus-5` (5.0)
	// and older opus tiers are refused, while Opus 5.5 (`claude-opus-5-5`) — a valid top tier — is
	// not. Sharing it with the legacy-path sites keeps the carve-out from forking between them.
	if role == "the-desk" && harness == "claude" && isOpusPin(model) {
		return nil, policyFail("the-desk requires a non-Opus top-tier model")
	}

	res := &PolicyResolution{
		Provider: provider, Harness: harness, Role: role, Model: model, Effort: effort,
		Tier: tierName, PolicySHA256: m.SHA256, Requested: requested, tiers: entry.Tiers, banned: m.Banned,
	}
	switch harness {
	case "claude":
		env := map[string]string{}
		// Only the slots Claude Code reads: the other aliases (`neon`, …) name no Claude slot.
		for _, alias := range claudeSlotAliases {
			env["ANTHROPIC_DEFAULT_"+strings.ToUpper(alias)+"_MODEL"] = entry.Tiers[policyAliasToTier[alias]].Model
		}
		env["ANTHROPIC_MODEL"] = model
		env["CLAUDE_CODE_SUBAGENT_MODEL"] = model
		// Effort deliberately does NOT travel as CLAUDE_CODE_EFFORT_LEVEL: the env var
		// outranks agent frontmatter, so exporting it would pin every child agent to the
		// session level and defeat a per-agent `effort:` override. `--effort` (which
		// frontmatter CAN override) is the only effort channel for the claude harness.
		if provider == "anthropic" {
			env["ANTHROPIC_BASE_URL"] = "https://api.anthropic.com"
		}
		res.ClaudeEnv = env
	case "codex":
		res.CodexArgs = []string{
			"-c", `model_provider="openai"`,
			"-c", fmt.Sprintf("model_reasoning_effort=%q", effort),
			"-c", fmt.Sprintf("agents.default_subagent_model=%q", model),
			"-c", fmt.Sprintf("agents.default_subagent_reasoning_effort=%q", effort),
		}
	case "cursor":
		// Cursor takes the policy model as its exact --model argument and nothing else: it
		// has no effort flag and no Claude or Codex configuration, so neither is set.
	}
	return res, nil
}

// ResolveChild is the port of the oracle's PreToolUse Agent/Task hook branch: given an explicit
// child-model request from a dispatched sub-agent, it resolves that request within the SAME
// provider's tier map and refuses a child tier whose supported_efforts does not include the
// PARENT's effort — a child cannot silently inherit an effort layer it does not support.
// "" and "inherit" are the no-op child requests: they carry the parent's own model/effort
// forward unchanged.
func (res *PolicyResolution) ResolveChild(requested string) (model, effort string, err error) {
	if requested == "" || requested == "inherit" {
		return res.Model, res.Effort, nil
	}
	target, _, err := resolveInTiers(res.tiers, requested, res.banned)
	if err != nil {
		return "", "", err
	}
	if !contains(target.SupportedEfforts, res.Effort) {
		return "", "", policyFail("child model does not support inherited effort %s", res.Effort)
	}
	return target.Model, res.Effort, nil
}

// claudeMinVersion is docs/cellctl-model-policy.md's floor: "Claude Code >=2.1.251 is required."
var claudeMinVersion = [3]int{2, 1, 251}

var semverRe = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)

// claudeBinary is a package-level constant so the forge-CLI-shellout ban (tools/desk/internal/
// forgeban) can resolve checkClaudeMinVersion's exec.Command argv[0] at scan time — it is not a
// forge CLI, but an unresolved (non-constant) argv[0] is exactly the shape that ban cannot tell
// apart from one, so it is spelled as a literal here rather than threaded through as a
// parameter.
const claudeBinary = "claude"

// checkClaudeMinVersion is the version half of the oracle's `policy_claude_preflight` — the
// settings.json/managed-settings allowlist-conflict scan that function also runs is
// scanClaudeSettingsConflicts in policy_enforce.go. It shells out to `claude --version` (a
// local binary invocation, not a network call) and refuses below the floor above.
func checkClaudeMinVersion() error {
	out, err := exec.Command(claudeBinary, "--version").Output()
	if err != nil {
		return policyFail("cannot read %s version for model policy: %v", claudeBinary, err)
	}
	return checkClaudeVersionOutput(string(out))
}

// claudeVersionTriple reads the installed version for callers that only need to compare it
// (the role-context floor) and treat an unreadable version as "unknown" rather than a refusal.
// It lives in this file, beside claudeBinary, because the forge-CLI-shellout ban resolves an
// exec site's argv[0] only against a constant declared in the SAME file.
func claudeVersionTriple() ([3]int, bool) {
	var v [3]int
	out, err := exec.Command(claudeBinary, "--version").Output()
	if err != nil {
		return v, false
	}
	m := semverRe.FindStringSubmatch(string(out))
	if m == nil {
		return v, false
	}
	for i := 0; i < 3; i++ {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

// checkClaudeVersionOutput is the pure (no exec) half: parse a `claude --version` transcript
// and compare it to the floor. Split out so tests exercise the parsing/comparison logic
// directly, without needing a binary literally named "claude" resolvable on PATH for every
// case.
func checkClaudeVersionOutput(out string) error {
	m := semverRe.FindStringSubmatch(out)
	if m == nil {
		return policyFail("cannot parse %s version output for model policy: %q", claudeBinary, strings.TrimSpace(out))
	}
	var v [3]int
	for i := 0; i < 3; i++ {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	if v[0] < claudeMinVersion[0] ||
		(v[0] == claudeMinVersion[0] && v[1] < claudeMinVersion[1]) ||
		(v[0] == claudeMinVersion[0] && v[1] == claudeMinVersion[1] && v[2] < claudeMinVersion[2]) {
		return policyFail("model policy requires Claude Code >=2.1.251")
	}
	return nil
}
