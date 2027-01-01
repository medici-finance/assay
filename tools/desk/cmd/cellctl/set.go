package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cli"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/publication"
)

// knownCellEnvKey reports a key `cellctl set` writes without --force: a lever in the key
// registry (envkeys.go), machine-wide or per-cell. The per-role model pins are listed there for
// the roles cellctl knows and a provider's three variables are matched by shape, so a typo'd
// role, tier or provider variable is refused rather than silently scaffolding a variable
// nothing reads. A key cellctl reads that is not a lever (a per-run switch, an ambient host
// variable) still needs --force: it does not belong in a file.
func knownCellEnvKey(k string) bool { return envKeyIsLever(k) }

// validateEnvKey is everything that can be checked WITHOUT touching the file: the key is a
// shell-identifier shape, is a known cell.env key unless force, and (for DESK_MODEL_the_desk
// specifically) is not an Opus pin. Split out of setEnvKey so a multi-key `set` can validate
// every KEY=VALUE before the backup or the first write — a refusal on key 2 of 3 must leave
// cell.env exactly as it found it.
func validateEnvKey(key, value string, force bool) {
	if !validEnvKeyShape(key) {
		die("set: '%s' is not a valid KEY (letters, digits, underscore; must not start with a digit)", key)
	}
	if !force && !knownCellEnvKey(key) {
		die("set: '%s' is not a known cell.env key — pass --force to set it anyway", key)
	}
	if key == "DESK_MODEL_the_desk" {
		refuseOpusForTheDesk(value)
	}
	// Value checks on the same footing as the Opus rule above — never bypassable by --force,
	// which only widens the KEY allowlist. A persisted value that is not one load_cell /
	// cockpit_want accepts would only surface as a refusal at the NEXT boot; `set` catches it
	// here instead.
	switch key {
	case "CELL_CADENCE":
		resolveCadence("house", value, "")
	case "CELL_TICK_BUDGET":
		resolveCadence("house", "30m", value)
	case "CELL_HARNESS":
		if !valueIn(value, harnessValues) {
			die("set: CELL_HARNESS must be one of %s, got '%s'", joinPipe(harnessValues), value)
		}
	case "TMUX_SESSION":
		if !sessionNameOK(value) {
			die("set: "+sessionNameRefused, value)
		}
	case "CELL_KIND":
		if !valueIn(value, kindValues) {
			die("set: CELL_KIND must be one of %s, got '%s'", joinPipe(kindValues), value)
		}
	case "CELL_COCKPIT":
		if !valueIn(value, cockpitValues) {
			die("set: CELL_COCKPIT must be one of %s, got '%s'", joinPipe(cockpitValues), value)
		}
	case deskkit.EnvRepairAdmission:
		// The dispatch-boundary repair-admission gate is a strict on/off opt-in
		// (deskkit.RepairAdmissionEnabled enables ONLY on the literal "on"). A malformed value
		// is refused here, on the SAME footing as the Opus/harness/kind rules above — never
		// bypassable by --force, which only widens the KEY allowlist, never the value rule for a
		// known key.
		if value != "on" && value != "off" {
			die("set: %s must be 'on' or 'off', got '%s'", deskkit.EnvRepairAdmission, value)
		}
	case modelTTLKey:
		// Every boot reads this key; a value parseModelTTL refuses would stop the next boot.
		if _, err := parseModelTTL(value); err != nil {
			die("set: %s: %v", modelTTLKey, err)
		}
	}
}

// envFileValue is the LAST active `KEY=` line's value in a cell.env, or ("", false) when the
// file carries no such line. File-level on purpose: `set`/`show` must never SOURCE an
// operator-writable file to answer "what does cell.env say", and this is also how `show` tells a
// cell.env value from a compiled default.
func envFileValue(envfile, key string) (string, bool) {
	f, err := os.Open(envfile)
	if err != nil {
		return "", false
	}
	defer f.Close()
	val, found := "", false
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, key+"=") {
			val, found = strings.TrimPrefix(line, key+"="), true
		}
	}
	return val, found
}

// validateKindChange asserts the target kind's own precondition against the EFFECTIVE value of
// the key it needs — given in this same call's KEY=VALUE list, else the file's current line — so
// `set <cell> CELL_KIND=house CELL_ROOTS=…` in one call passes while `CELL_KIND=house` alone on
// a cell with no CELL_ROOTS refuses, naming the missing key, before a backup or an edit is made.
//
// The effective value is read through the ONE cell.env loader (effectiveCellEnv), never a
// file-level re-parse of its own: a second reader that strips quotes or backslashes its own way
// passes or refuses a value loadCell then reads differently (a Windows `C:\…` path, a %q-escaped
// launcher). TestCellEnvValueReaders keeps it that way.
func validateKindChange(envfile, kind string, kvs []string) {
	need := ""
	e := effectiveCellEnv(envfile, kvs)
	from := effectiveCellEnv(envfile, nil).GetOr("CELL_KIND", "k8s")
	switch {
	case kind == "house" && from == "peer":
		die("set: refused: a peer cell does not become a house cell — its own keys would be replaced by a link to the operator's config home; nothing written")
	case from == "peer" && kind != "peer":
		// No kind change leads out of peer (#5877).
		die("set: refused: a peer cell keeps CELL_KIND=peer — no kind change leads out of peer (scaffold a new cell of the kind you want); nothing written")
	case kind == "peer" && from == "house":
		die("set: refused: a house cell's config home is the operator's, and converting it would mean copying the operator's credentials — scaffold a new peer cell (cellctl new <cell> --kind peer); nothing written")
	case kind == "peer" && from != "peer" && from != "k8s" && from != "scrubbed":
		die("set: refused: CELL_KIND=peer is reachable only from k8s or scrubbed, not %s; nothing written", from)
	}
	switch kind {
	case "container":
		if cfg := e.Get("CELL_CONTAINER_CONFIG"); cfg != "" {
			if e.Get("CELL_CONTAINER_LAUNCHER") != "" {
				die("set: clear CELL_CONTAINER_LAUNCHER when selecting native container configuration")
			}
			if !filepath.IsAbs(cfg) || !isRegular(cfg) {
				die("set: CELL_CONTAINER_CONFIG must be an absolute configuration file")
			}
			return
		}
		need = "CELL_CONTAINER_LAUNCHER"
	case "house", "peer":
		need = "CELL_ROOTS"
	case "scrubbed":
		need = "CELL_REPO_SLUG"
	default:
		return
	}
	// A line `cellctl new` wrote with %q may be shell-quoted (CELL_ROOTS='' on a container cell
	// is the empty string once sourced, not two characters); the loader already reads it so.
	v := e.Get(need)
	if v == "" {
		die("set: CELL_KIND=%s needs %s, which is neither set in %s nor given in this call — a %s cell cannot load without it (set both in one call, or %s first); nothing written", kind, need, envfile, kind, need)
	}
	if kind == "container" {
		if err := cellPathCheck(runtime.GOOS, v); err != nil {
			die("set: container launcher: %v — CELL_KIND=container needs an absolute executable CELL_CONTAINER_LAUNCHER, got '%s'; nothing written", err, v)
		}
	}
	if kind == "container" && !isExecFile(v) {
		die("set: CELL_KIND=container needs an absolute executable CELL_CONTAINER_LAUNCHER, got '%s'; nothing written", v)
	}
	if kind == "peer" && from != "peer" {
		c := peerCellForSet(envfile, kvs)
		if miss := c.peerCustodyMisses(os.Environ()); len(miss) > 0 {
			die("set: refused: CELL_KIND=peer needs the cell to pass every custody row as it stands on disk (cellctl check %s after the change); nothing written:\n  MISS  %s", c.Name, strings.Join(miss, "\n  MISS  "))
		}
	}
}

// effectiveCellEnv is what the two files will say to loadCell once this call's KEY=VALUE pairs
// are written: the machine-wide defaults file, then the cell's file read through the loader,
// then each pair overlaid exactly as the loader will read the raw `KEY=VALUE` line setEnvKey
// writes for it.
//
// The defaults file is a layer this function READS and never a file `set` writes: every write
// goes through setEnvKey on the cell's own cell.env. Reading it here is what keeps a pair `set`
// validates from being judged against a different cell than the one loadCell will then build.
//
// Every line is read over the process environment, as loadCell reads it, so a `$VAR` in either
// file or in a pair expands to what a launch from this shell expands it to. Read over nothing,
// `$HOME/launcher` became `/launcher` and `set` judged a path no cell boots with.
//
// The result still holds only the keys the two files and the pairs assign. That part is
// deliberate: `set` judges what the files say, so a variable exported in the one shell that
// happens to run `set` neither satisfies a precondition (a launcher, a stream-root map) nor
// hides a missing line the next launch, from another shell, would trip on.
func effectiveCellEnv(envfile string, kvs []string) *Env {
	boot := bootCellEnv(envfile)
	for _, kv := range kvs {
		if k, v, ok := splitKV(kv); ok {
			if k != "CELL_COMMS_CONFIG" {
				v = unquoteShellValue(v, boot)
			}
			boot.putFrom(k, v, layerCellEnv)
		}
	}
	return fileLayers(boot)
}

// fileLayers is what the two files set, without the process environment.
func fileLayers(boot *Env) *Env {
	e := &Env{vals: map[string]string{}, set: map[string]bool{}}
	for k, layer := range boot.src {
		if layer == layerDefaults || layer == layerCellEnv {
			e.putFrom(k, boot.vals[k], layer)
		}
	}
	return e
}

// bootCellEnv is the environment a launch from this shell builds before any per-kind step: the
// process environment, the machine-wide defaults file, then the cell's own file read through the
// loader. effectiveCellEnv overlays a call's pairs on it and keeps only the two file layers;
// shadowedPinNotices keeps all of it, because where the shared model files live is a process
// setting (CELLS_ROOT) as much as a file one.
func bootCellEnv(envfile string) *Env {
	boot, err := readCellEnv(envfile)
	if err != nil {
		die("set: %v", err)
	}
	return boot
}

func readCellEnv(envfile string) (*Env, error) {
	boot := newEnvFromProcess()
	if _, _, err := overlayCellDefaults(boot, cellDefaultsFor(envfile)); err != nil {
		return nil, fmt.Errorf("%w; nothing written", err)
	}
	return boot, parseCellEnv(boot, envfile)
}

func splitKV(kv string) (string, string, bool) {
	i := strings.IndexByte(kv, '=')
	if i < 0 {
		return "", "", false
	}
	return kv[:i], kv[i+1:], true
}

// applyEnvKVs is the ONE write path for every persisted change — `cellctl set` (both forms) and
// `desk`/`up --set` alike. Pass 1 validates every pair and touches nothing on a refusal; pass 2
// writes exactly one backup, then applies each pair in order. A model pin set here is recorded
// EXPLICIT: an operator chose it, so the cheap-default reset never moves it.
func applyEnvKVs(e *Env, envfile string, force bool, kvs []string) {
	applyEnvKVsKind(e, envfile, force, kvs, pinKindExplicit)
}

// applyEnvKVsKind is applyEnvKVs with the provenance a model pin in kvs is recorded under:
// EXPLICIT, or DEFAULT for `set ... --default` (a pin the reset may lower once it ages past the
// TTL).
func applyEnvKVsKind(e *Env, envfile string, force bool, kvs []string, pinKind string) {
	if len(kvs) == 0 {
		die("set: at least one KEY=VALUE is required (cellctl set <cell> KEY=VALUE [...])")
	}
	for _, kv := range kvs {
		key, value, _ := splitKV(kv)
		validateEnvKey(key, value, force)
		if key == "CELL_KIND" {
			validateKindChange(envfile, value, kvs)
		}
	}
	// Judge Cursor against the final transaction, so a multi-key switch to a
	// house cell is accepted atomically and an unsupported combination writes nothing.
	final := envWithFileForCursor(envfile, kvs)
	if final.Get("CELL_HARNESS") == "cursor" {
		// A named policy is judged by its contents, fail-closed: one that cannot be loaded,
		// or that has no cursor provider, refuses the Cursor configuration.
		var policy *ModelPolicy
		if path := final.Get("CELL_MODEL_POLICY"); path != "" {
			if !filepath.IsAbs(path) {
				path = filepath.Join(filepath.Dir(envfile), path)
			}
			m, err := loadModelPolicy(path)
			if err != nil {
				die("set: cursor cannot be checked against CELL_MODEL_POLICY: %v; nothing written", err)
			}
			policy = m
		}
		if err := cursorConfigurationError(final.GetOr("CELL_KIND", "k8s"), final.Get("CELL_PROVIDER"), policy); err != nil {
			die("set: %v; nothing written", err)
		}
	}
	unlock, err := lockModelPins(filepath.Dir(envfile))
	if err != nil {
		die("set: %v; nothing written", err)
	}
	defer unlock()
	fmt.Printf("[set] backup written: %s\n", backupCellEnv(envfile))
	for _, kv := range kvs {
		key, value, _ := splitKV(kv)
		setEnvKey(envfile, key, value, force)
	}
	recordPins(envfile, kvs, pinKind, time.Now())
}

// shadowedPinNotices names every model pin in kvs that the cell, as it now stands, will not read.
// namespaceChosen is true for the role-sugar call that names --harness: the operator picked the pin
// namespace on purpose (the flag selects it and is not persisted), so a pin there is not an accident
// of the cell's own harness and gets no namespace notice. A policy or provider defaults still do.
// It runs after the write: it judges the cell the next launch will build. Two things make a
// written pin dead. The cell resolves its models through a policy file or the provider defaults,
// which supersede every DESK_MODEL_*/CODEX_MODEL_*/CURSOR_MODEL_* pin outright (the same
// cellModelPolicy a launch asks, so the two cannot disagree); or the pin sits in a namespace the
// cell's harness does not read. The write is never refused here: a pin written ahead of removing
// a provider-defaults file is legitimate, so this only says what decides instead.
func shadowedPinNotices(envfile string, kvs []string, namespaceChosen bool) []string {
	var notes []string
	var c *Cell
	var policySource string
	var policyErr error
	for _, kv := range kvs {
		key, _, _ := splitKV(kv)
		pinHarness, _, ok := modelPinKey(key)
		if !ok {
			continue
		}
		if c == nil {
			e := bootCellEnv(envfile)
			kind := e.GetOr("CELL_KIND", "k8s")
			if kind == "scrubbed" {
				e.dropLaunchingShell(scrubbedOwnKeys) // as loadCell does, before the harness is read
			}
			c = &Cell{Dir: filepath.Dir(envfile), Env: e, Kind: kind, Harness: e.GetOr("CELL_HARNESS", "claude")}
			var policy *ModelPolicy
			policy, policySource, policyErr = c.cellModelPolicy()
			if policyErr == nil && policy == nil {
				policySource = ""
			}
		}
		switch {
		case policyErr != nil:
			notes = append(notes, fmt.Sprintf("[set] could not check whether %s is read: %v", key, policyErr))
		case c.Env.Get("CELL_MODEL_POLICY") != "":
			notes = append(notes, fmt.Sprintf("[set] notice: %s is written but NOT read: this cell takes its models from the model policy %s (CELL_MODEL_POLICY), which supersedes every model pin in cell.env; edit that file to change the role's model", key, policySource))
		case policySource != "":
			shared, _ := configuredPath(c.Env, "CELL_PROVIDER_DEFAULTS", "providers.json", cellsRoot(c.Env))
			local, _ := configuredPath(c.Env, "CELL_PROVIDER_OVERRIDES", "providers.json", c.Dir)
			notes = append(notes, fmt.Sprintf("[set] notice: %s is written but NOT read: this cell takes its models from the provider defaults %s, which supersede every model pin in cell.env; change the role's tier in that file (every cell) or in this cell's own override file %s (this cell only), and restart the cell's running windows", key, shared, local))
		case pinHarness != c.Harness && !namespaceChosen:
			prefix, def := "", ""
			for _, sp := range pinSpaces {
				if sp.harness == c.Harness {
					prefix, def = sp.prefix, sp.def
				}
			}
			notes = append(notes, fmt.Sprintf("[set] notice: %s is written but NOT read: this cell's harness is %s, which reads %s<role> and %s, not the %s pins; set the %s key instead, or change CELL_HARNESS", key, c.Harness, prefix, def, pinHarness, c.Harness))
		}
	}
	return notes
}

// Pin the resolved cell directory for the read and subsequent publication.
// Never resolve the cell.env entry itself.
func readCellEnvForEdit(envfile string) (*os.Root, os.FileInfo, []byte) {
	dir, err := os.OpenRoot(filepath.Dir(envfile))
	if err != nil {
		die("set: cannot open cell directory: %v", err)
	}
	st, err := dir.Lstat("cell.env")
	if err != nil || !st.Mode().IsRegular() || filepath.Base(envfile) != "cell.env" {
		die("set: %v", errors.Join(fmt.Errorf("%s must be a regular file", envfile), err, dir.Close()))
	}
	f, err := dir.Open("cell.env")
	if err != nil {
		die("set: cannot read %s: %v", envfile, errors.Join(err, dir.Close()))
	}
	if opened, err := f.Stat(); err != nil || !os.SameFile(st, opened) {
		die("set: %v", errors.Join(fmt.Errorf("%s changed while opening", envfile), err, f.Close(), dir.Close()))
	}
	raw, err := io.ReadAll(f)
	if err = errors.Join(err, f.Close()); err != nil {
		die("set: cannot read %s: %v", envfile, errors.Join(err, dir.Close()))
	}
	return dir, st, raw
}

// backupCellEnv writes one private copy before editing the configuration.
func backupCellEnv(envfile string) string {
	dir, _, raw := readCellEnvForEdit(envfile)
	stamp := time.Now().UTC()
	name := "cell.env.bak-" + stamp.Format("20060102T150405Z")
	err := publication.Create(dir, name, raw)
	if os.IsExist(err) {
		name = "cell.env.bak-" + stamp.Format("20060102T150405.000000000Z")
		err = publication.Create(dir, name, raw)
	}
	if err = errors.Join(err, dir.Close()); err != nil {
		die("set: cannot write %s: %v", name, err)
	}
	return filepath.Join(filepath.Dir(envfile), name)
}

func envWithFileForCursor(envfile string, kvs []string) *Env {
	return effectiveCellEnv(envfile, kvs)
}

// setEnvKey is the single-key rewrite/append, after validateEnvKey has already passed. The
// rewrite is line-for-line: an existing `KEY=...` line (not a `#`-commented one) is replaced in
// place so comments and ordering are untouched; a key with no active line is appended.
func setEnvKey(envfile, key, value string, force bool) {
	before := writeEnvKey(envfile, key, value, force)
	shown := before
	if shown == "" {
		shown = "<unset>"
	}
	fmt.Printf("[set] %s: %s -> %s\n", key, shown, value)
}

// writeEnvKey is setEnvKey's write, silent, returning the value the key held before ("" when it
// had no active line).
func writeEnvKey(envfile, key, value string, force bool) string {
	validateEnvKey(key, value, force)
	return writeEnvKeys(envfile, []string{key + "=" + value})[0]
}

// writeEnvKeys rewrites every pair into envfile in ONE atomic replace (a temp file in the same
// directory, renamed over it), so a reader never sees a half-written cell.env. The caller has
// validated the pairs. It returns each key's previous value, in order.
func writeEnvKeys(envfile string, kvs []string) []string {
	dir, st, raw := readCellEnvForEdit(envfile)
	out := string(raw)
	befores := make([]string, 0, len(kvs))
	for _, kv := range kvs {
		key, value, _ := splitKV(kv)
		// The comms argument is a literal manifest path. Encode it in the existing
		// cell.env grammar so apostrophes, dollars and backslashes survive reload.
		stored := value
		if key == "CELL_COMMS_CONFIG" {
			stored = bashQuote(value)
		}
		var before string
		out, before = rewriteEnvLine(out, key, stored)
		befores = append(befores, before)
	}
	err := publication.Replace(dir, "cell.env", []byte(out), st.Mode().Perm(), st)
	if err = errors.Join(err, dir.Close()); err != nil {
		die("set: cannot write %s: %v", envfile, err)
	}
	return befores
}

// rewriteEnvLine replaces the first active `key=` line of raw in place (comments and ordering
// untouched) or appends one, and returns the new text and the value the key held before.
func rewriteEnvLine(raw, key, stored string) (string, string) {
	trailingNewline := strings.HasSuffix(raw, "\n")
	lines := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
	before, has := "", false
	for i, l := range lines {
		if strings.HasPrefix(l, key+"=") {
			if !has {
				before = strings.TrimPrefix(l, key+"=")
				lines[i] = key + "=" + stored
			}
			has = true
		}
	}
	if !has {
		lines = append(lines, key+"="+stored)
	}
	out := strings.Join(lines, "\n")
	if trailingNewline || !has {
		out += "\n"
	}
	return out, before
}

// writeFileAtomic publishes auxiliary cell files alongside the configuration.
func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	err = publication.Replace(dir, filepath.Base(path), data, mode, nil)
	return errors.Join(err, dir.Close())
}

// activeHarnessOf is the LAST `CELL_HARNESS=` line in a cell.env, or `claude` when the file
// carries none. File-level, not loadCell, on purpose: `set` edits the file directly and never
// sources it (sourcing an operator-writable cell.env as part of `set` would execute arbitrary
// shell in it), so this reads the one line it needs by hand.
func activeHarnessOf(envfile string) string {
	return envWithFileForCursor(envfile, nil).GetOr("CELL_HARNESS", "claude")
}

const setUsage = "cellctl set <cell> KEY=VALUE [KEY=VALUE...] [--force] [--default]  |  cellctl set <cell> <role> [--harness claude|codex|cursor] --model <m>  |  cellctl set <cell> [--kind <k>] [--cockpit <c>] [--harness <h>] [--provider <p>]"

func cmdSet(cell string, v *cli.Values, pos []string) {
	e := newEnvFromProcess()
	d := cellDir(e, cell)
	abs, err := filepath.Abs(d)
	if err != nil {
		die("set: cannot resolve cell directory: %v", err)
	}
	envfile := filepath.Join(abs, "cell.env")

	needValue(v, "harness", "--harness needs a value ("+joinPipe(harnessValues)+")")
	needValue(v, "model", "--model needs a value")
	needValue(v, "kind", "--kind needs a value ("+joinPipe(kindValues)+")")
	needValue(v, "cockpit", "--cockpit needs a value ("+joinPipe(cockpitValues)+")")
	needValue(v, "provider", "--provider needs a value (kimi|glm, or a name with CELL_PROVIDER_<NAME>_BASE_URL/_TOKEN_ENV in cell.env)")
	force, resettable := v.Bool("force"), v.Bool("default")
	harness, model, kind, cockpit, provider := v.String("harness"), v.String("model"), v.String("kind"), v.String("cockpit"), v.String("provider")
	role := ""
	var kvs, sugar []string
	for _, a := range pos {
		switch {
		case strings.Contains(a, "="):
			kvs = append(kvs, a)
		case valueIn(normalizeRole(a), knownRoles):
			if role != "" {
				die("set: '%s' — a role was already given ('%s'); only one role-sugar call at a time", a, role)
			}
			role = normalizeRole(a)
		default:
			die("set: '%s' is not KEY=VALUE (or a role name, with --model and optionally --harness)", a)
		}
	}
	if kind != "" {
		sugar = append(sugar, "CELL_KIND="+kind)
	}
	if cockpit != "" {
		sugar = append(sugar, "CELL_COCKPIT="+cockpit)
	}
	if provider != "" {
		sugar = append(sugar, "CELL_PROVIDER="+provider)
	}
	if role != "" {
		// Role-sugar form: computes the model-pin KEY itself from the ACTIVE harness (the flag
		// given here, else the cell's own CELL_HARNESS) so a codex call writes
		// CODEX_MODEL_<role>, never DESK_MODEL_<role>. With a role, --harness SELECTS the
		// namespace and is not itself persisted.
		if model == "" {
			die("set: '%s' needs --model <m> (role-sugar form: cellctl set <cell> <role> [--harness claude|codex] --model <m>)", role)
		}
		if len(kvs) != 0 {
			die("set: the role-sugar form and KEY=VALUE pairs cannot be combined in one call")
		}
		h := harness
		if h == "" {
			h = "claude"
		}
		if !valueIn(h, harnessValues) {
			die("set: --harness must be one of %s, got '%s'", joinPipe(harnessValues), harness)
		}
		active := harness
		if active == "" {
			active = activeHarnessOf(envfile)
		}
		mvar := "DESK_MODEL_" + underscore(role)
		if active == "codex" {
			mvar = "CODEX_MODEL_" + underscore(role)
		} else if active == "cursor" {
			mvar = "CURSOR_MODEL_" + underscore(role)
		}
		kvs = []string{mvar + "=" + model}
	} else {
		if model != "" {
			die("set: --model needs a role (cellctl set <cell> <role> --model <m>); the harness-wide default is the KEY=VALUE form (DESK_MODEL_DEFAULT / CODEX_MODEL_default)")
		}
		if harness != "" {
			sugar = append(sugar, "CELL_HARNESS="+harness)
		}
	}
	kvs = append(kvs, sugar...)
	pinKind := pinKindExplicit
	if resettable {
		pinKind = pinKindDefault
		pins := false
		for _, kv := range kvs {
			if k, _, ok := splitKV(kv); ok && isModelPinKey(k) {
				pins = true
			}
		}
		if !pins {
			die("set: --default records a model pin as resettable, and this call sets no model pin (DESK_MODEL_<role>, CODEX_MODEL_<role>, CURSOR_MODEL_<role> or a harness default); nothing written")
		}
	}
	applyEnvKVsKind(e, envfile, force, kvs, pinKind)
	// After the normal success lines, never instead of them: the write stands and the exit code
	// is unchanged. A pin nothing reads is the one outcome those lines cannot show.
	for _, note := range shadowedPinNotices(envfile, kvs, role != "" && harness != "") {
		fmt.Fprintln(os.Stderr, note)
	}
}
