package board

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

const (
	classCI      = "check:ci"
	classCheck   = "check"
	classCluster = "check:cluster"
	gateModel    = "gate:model"
	gateHuman    = "gate:human"

	envPostgres    = "service:disposable-postgres"
	envPostgresDSN = "ASSAY_TEST_POSTGRES_DSN"
)

var (
	rowClasses     = []string{classCI, classCheck, classCluster, gateModel, gateHuman}
	rowShells      = []string{"sh", "cmd", "pwsh"}
	rowObligations = []string{"mutation", "flow", "dereference", "neighbour"}
	envNameRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	envVarRe       = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)
	envAllowedRe   = regexp.MustCompile(`^(DEVENV_[A-Z0-9_]+|ASSAY_TEST_[A-Z0-9_]+)$`)
	inputSuffixRe  = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,31}$`)
	verifyScriptRe = regexp.MustCompile(`^docs/streams/[^/\s]+/verify\.d/[^\s]+\.sh$`)
)

// VerifyRow is one row of a brief's Verify table.
type VerifyRow struct {
	briefdoc.VerificationRow
	Class, Shell string
	Obligations  []string // the ones this build knows
	RiskText     string
}

func cellWord(raw string) string { return lower(briefdoc.NormalizeRowID(raw)) }

// rowClass is the class a row runs under; an unclassed row is a plain check.
func rowClass(classed bool, cell string) string {
	exec, _ := briefdoc.SplitRowClassCell(cell)
	if c := cellWord(exec); classed && c != "" {
		return c
	}
	return classCheck
}

func rowShell(cell string) string {
	if s := cellWord(cell); s != "" {
		return s
	}
	return "sh"
}

func compileRows(section string) (rows []VerifyRow) {
	for _, r := range briefdoc.CompileVerification(section) {
		row := VerifyRow{VerificationRow: r, Class: rowClass(r.Classed, r.ClassCell), Shell: rowShell(r.ShellCell),
			RiskText: r.CommandCell + " " + strings.TrimSpace(r.Expect)}
		for _, o := range r.Obligations {
			if in(o, rowObligations...) {
				row.Obligations = append(row.Obligations, o)
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func verifyRowsOf(bf *BriefFile) []VerifyRow {
	if bf.verifyRows == nil {
		bf.verifyRows = compileRows(bf.Verify)
	}
	return bf.verifyRows
}

var rowNumEscaper = strings.NewReplacer(`\`, `\\`, "[", `\x5b`)

func rowNum(num string) string { return rowNumEscaper.Replace(num) }

func whichRow(r briefdoc.RowCells) string {
	if r.Num == "" {
		return "a Verify row"
	}
	return "Verify row " + rowNum(r.Num)
}

// rowEnv is a parsed Env cell: kind[:name[:entry,entry]].
type rowEnv struct {
	full, env, kind string
	known, declares bool
	names           []string
}

func readRowEnv(cell string) rowEnv {
	full := strings.TrimSpace(strings.Trim(strings.TrimSpace(cell), "`"))
	e := rowEnv{full: full}
	base := cell
	if p := strings.SplitN(full, ":", 3); len(p) == 3 {
		base, e.declares = p[0]+":"+p[1], true
		for n := range strings.SplitSeq(p[2], ",") {
			e.names = append(e.names, strings.TrimSpace(n))
		}
	}
	e.env = cellWord(base)
	kind, name, named := strings.Cut(e.env, ":")
	e.kind = kind
	switch kind {
	case "":
		e.known = e.env == ""
	case "tree":
		e.known = !named
	case "host":
		e.known = !named || envNameRe.MatchString(name)
	case "service", "cluster":
		e.known = envNameRe.MatchString(name)
	}
	return e
}

// sensitiveVar names the kind of program that would act on a variable by itself.
func sensitiveVar(name string) string {
	u := strings.ToUpper(name)
	starts := func(set ...string) bool {
		return slices.ContainsFunc(set, func(p string) bool { return strings.HasPrefix(u, p) })
	}
	switch {
	case in(u, "PATH", "HOME") || starts("XDG_"):
		return "path-and-home"
	case starts("LD_", "DYLD_"):
		return "dynamic-loader"
	case in(u, "NODE_OPTIONS", "NODE_PATH", "PYTHONPATH", "PYTHONHOME", "PYTHONSTARTUP", "PERL5LIB", "PERL5OPT", "PERLLIB", "RUBYOPT", "RUBYLIB"):
		return "interpreter-options"
	case starts("GIT_", "GH_", "BASH_FUNC_") || in(u, "GITHUB_TOKEN", "GITHUB_ENTERPRISE_TOKEN", "BASH_ENV", "ENV", "SHELLOPTS", "BASHOPTS", "PS4"):
		return "tool-configuration"
	case in(u, "SSH_AUTH_SOCK", "GPG_AGENT_INFO"):
		return "agent-socket"
	case starts("ASSAY_"):
		return "Assay"
	}
	return ""
}

func (e rowEnv) serviceNames(r *report, path, where string) {
	for i, n := range e.names {
		allowed := envAllowedRe.MatchString(n)
		docker := strings.HasPrefix(n, "ASSAY_TEST_DOCKER_")
		switch {
		case !envVarRe.MatchString(n):
			r.prob("%s: %s declares name %q in environment %q, which is not a well-formed variable name — a declared name is upper-case letters, digits and `_`, written `service:<name>:<NAME>[,<NAME>…]` with no empty entry; fix the cell — desk-containers/35", path, where, n, e.full)
		case slices.Contains(e.names[:i], n):
			r.prob("%s: %s declares name %q twice in environment %q — each name is declared once; drop the duplicate — desk-containers/35", path, where, n, e.full)
		case docker:
			r.prob("%s: %s declares name %q in environment %q, which is outside the dev-env allow-list — a name under `%s` points a row at a container engine, and no row receives one, declared or not. Drop the name — verifyrun-services/02", path, where, n, e.full, "ASSAY_TEST_DOCKER_")
		case !allowed:
			class := "it is in no named class, and every name outside the allow-list refuses (deny by default)"
			if c := sensitiveVar(n); c != "" {
				class = "it is in the " + c + " class, which a shell, loader, interpreter, tool or Assay component reads on its own"
			}
			r.prob("%s: %s declares name %q in environment %q, which is outside the dev-env allow-list — a declarable name matches `DEVENV_[A-Z0-9_]+` or `ASSAY_TEST_[A-Z0-9_]+` (never `ASSAY_TEST_DOCKER_*`) and nothing else; %s. Rename it into the DEVENV_ namespace and pass it to the tool explicitly in the row's command — desk-containers/35", path, where, n, e.full, class)
		}
	}
}

var credentialParts = []string{"TOKEN", "SECRET", "PASSWORD", "CREDENTIAL", "PRIVATE"}

func badInputName(name string) string {
	suffix, ok := strings.CutPrefix(name, "ASSAY_INPUT_")
	if !ok || !inputSuffixRe.MatchString(suffix) {
		return "it is outside the path-input namespace: a path input name matches `ASSAY_INPUT_[A-Z][A-Z0-9_]{0,31}` and nothing else"
	}
	for _, part := range credentialParts {
		if strings.Contains(suffix, part) {
			return "it holds the credential-shaped part " + part + ", and a path input never names a credential"
		}
	}
	if strings.HasSuffix(name, "_KEY") {
		return "it ends in the credential-shaped part _KEY, and a path input never names a credential"
	}
	return ""
}

func (e rowEnv) pathInputs(r *report, path, where string) {
	seen := map[string]bool{}
	for _, entry := range e.names {
		name, kind, _ := strings.Cut(entry, "=")
		name, kind = strings.TrimSpace(name), strings.TrimSpace(kind)
		why := badInputName(name)
		if kind == "" {
			refused := ""
			if why != "" {
				refused = fmt.Sprintf(" As a path input %q would also be refused: %s.", name, why)
			}
			r.prob("%s: %s declares %q in environment %q without a kind, but only a `service:<name>` environment may carry declared names (`service:<name>:<NAME>[,<NAME>…]`); a %q environment carries only path inputs, each entry `<NAME>=<kind>` with <kind> `dir` or `map`.%s Move the name to a `service:<name>` row or add the kind — desk-containers/35, statusgen/50", path, where, entry, e.full, "host", refused)
		} else {
			if kind != "dir" && kind != "map" {
				r.prob("%s: %s declares path input %q in environment %q with kind %q, which is not a path-input kind — <kind> is `dir` (one directory) or `map` (a JSON object of lower-case aliases to directories); fix the kind — statusgen/50", path, where, name, e.full, kind)
			}
			if why != "" {
				r.prob("%s: %s declares path input %q in environment %q, which the path-input channel refuses: %s. Rename it into the namespace and read it in the row — statusgen/50", path, where, name, e.full, why)
			}
		}
		if seen[name] {
			r.prob("%s: %s declares path input %q twice in environment %q — each name is declared once; drop the duplicate — statusgen/50", path, where, name, e.full)
		}
		seen[name] = true
	}
}

func rowEnvCell(r *report, path, where string, row briefdoc.RowCells) {
	e := readRowEnv(row.Env)
	bareHost := func() {
		r.prob("%s: %s declares names in environment %q, but a bare `host` cell carries no names — path inputs are declared on a named host, `host:<name>:<NAME>=<kind>[,<NAME>=<kind>…]` with <kind> `dir` or `map`. Name the host or drop the names — statusgen/50", path, where, e.full)
	}
	switch {
	case e.declares && e.kind == "host" && e.env == "host:":
		bareHost()
		return
	case e.declares && e.kind == "host" && e.known:
		e.pathInputs(r, path, where)
		rowEnvFit(r, path, where, e, row)
		return
	case e.declares && e.kind != "service":
		r.prob("%s: %s declares names in environment %q, but only a `service:<name>` environment may carry declared names (`service:<name>:<NAME>[,<NAME>…]`); a %q environment receives nothing from the cell dev-env file. Move the names to a `service:<name>` row or drop them — desk-containers/35", path, where, e.full, e.kind)
		return
	case !e.known && e.kind == "host" && strings.Contains(e.env, "="):
		bareHost()
		return
	case !e.known:
		r.prob("%s: %s declares environment %q, which is not a defined Verify-row environment — the recognised forms are `tree` (the checkout alone, network-off: what CI re-executes), `host` or `host:<name>` (the witness's own machine), `service:<name>` (a named non-production service instance: a database, an API, a staging deployment) and `cluster:<name>` (a live cluster), where <name> is lower-case letters, digits, `.`, `_` or `-`. An environment the tool cannot resolve routes the row nowhere; fix the cell — issue #6065", path, where, e.env)
		return
	case e.declares:
		e.serviceNames(r, path, where)
	}
	if e.env == envPostgres && !in(envPostgresDSN, e.names...) {
		r.prob("%s: %s names environment %q but does not declare %s — the disposable-postgres service hands a row its database only through that declared name. Write the cell `service:%s:%s` — verifyrun-services/02", path, where, e.env, envPostgresDSN, "disposable-postgres", envPostgresDSN)
	}
	rowEnvFit(r, path, where, e, row)
}

// rowEnvFit checks the environment against the class: CI has only the checkout.
func rowEnvFit(r *report, path, where string, e rowEnv, row briefdoc.RowCells) {
	offTree := e.kind != "" && e.kind != "tree"
	switch class := rowClass(row.Classed, row.Class); {
	case offTree && !row.Classed:
		r.prob("%s: %s names environment %q in a table with no `Class` column — an unclassed row is legacy `check`, which the scheduled main re-run still executes in CI, where that environment does not exist. Add a `Class` column and class the row `check` (or `check:cluster` for a cluster probe) — issue #6065", path, where, e.env)
	case offTree && class == classCI:
		r.prob("%s: %s is classed `check:ci` but its Env cell names %q — a `check:ci` row is re-executed by CI network-off on the checkout alone, which reaches no host, service or cluster. Class it `check` (or `check:cluster` for a cluster probe) so a non-implementer witnesses it where that environment exists, or make it a tree-only command with Env `tree` — issue #6065", path, where, e.env)
	case e.kind == "" && row.Classed && in(class, classCheck, classCluster):
		r.prob("%s: %s is classed `%s` but names no environment — an env-bound row must say where a non-implementer witnesses it. Name it in the Env cell (`host`, `host:<name>`, `service:<name>` for a non-production service instance, or `cluster:<name>`), or class the row `check:ci` with Env `tree` if the checkout alone is enough — issue #6065", path, where, class)
	}
}

func verifyRowClasses(v *View) (r report) {
	for c := range v.cards(v.checked) {
		path := c.File.Path
		scripts := c.Row != nil && c.Row.Status != "todo" && c.Row.Status != ""
		briefdoc.VerifyTable(c.File.Verify, func(row briefdoc.RowCells) {
			where := whichRow(row)
			if sh := rowShell(row.Shell); !in(sh, rowShells...) {
				r.prob("%s: %s declares shell %q, which is not a defined Verify row shell — the recognised shells are `sh` (POSIX bash, the default when the `Shell` column is absent or the cell is empty), `cmd` (Windows cmd.exe) and `pwsh` (PowerShell). A row whose shell the tool cannot resolve routes nowhere; fix the marker or leave the cell empty for the default `sh` — issue #1424", path, where, sh)
			}
			class := rowClass(row.Classed, row.Class)
			if row.Classed {
				if !in(class, rowClasses...) {
					r.prob("%s: %s declares class %q, which is not a defined Verify row class — the recognised classes are `check:ci` (hermetic, CI re-executes network-off), `check` (env-bound, runner-executed), `gate:model` and `gate:human`. A row whose class the tool cannot resolve routes nowhere and is silently exempt from every gate; fix the class or drop the column (an unclassed table is legacy `check`) — verdict-lane/02", path, where, class)
					return
				}
				_, obligations := briefdoc.SplitRowClassCell(row.Class)
				for _, ob := range obligations {
					if !in(ob, rowObligations...) {
						r.prob("%s: %s declares obligation %q, which is not a defined Verify-row obligation — the recognised obligations are `+mutation`, `+flow`, `+dereference` and `+neighbour` (mistake-proofing/03). An obligation token the tool cannot resolve routes nowhere and is silently exempt from the obligation derivation; fix the token or drop it. This lint checks the PRESENCE of a typed obligation, not its adequacy, which stays the reviewer's call (spec §3 D7) — mistake-proofing/03", path, where, ob)
						return
					}
				}
			}
			if row.EnvCol {
				rowEnvCell(&r, path, where, row)
			}
			script := strings.TrimSpace(row.Command)
			if !scripts || class != classCI && class != classCheck || !verifyScriptRe.MatchString(script) {
				return
			}
			info, err := os.Stat(v.path(script))
			switch {
			case err != nil:
				r.prob("%s: %s is a `%s` scripted row whose script %s does not exist — a scripted row's Command IS the script a runner re-executes, and a row pointing at a missing file proves nothing. Create the script (executable, exit 0 = PASS) or make the row an inline command — verdict-lane/02", path, where, class, script)
			case info.IsDir():
				r.prob("%s: %s points its `%s` script cell at %s, which is a directory, not an executable file — verdict-lane/02", path, where, class, script)
			case info.Mode()&0o111 == 0:
				r.prob("%s: %s is a `%s` scripted row whose script %s is not executable (no +x bit) — a runner cannot re-execute it. `chmod +x` the script and commit the mode — verdict-lane/02", path, where, class, script)
			}
		})
		if id := sharedDeclaredRow(verifyRowsOf(c.File)); id != "" {
			r.prob("%s: Verify row %s declares names in its Env cell, and another Verify row carries the same ID — a witness is recorded and read back by row ID, so the declared values could not be traced to the row that received them. Give every row its own `#` — verifyrun-services/02", path, id)
		}
	}
	return r.sorted()
}

// sharedDeclaredRow is a row that declares names while another row has its ID.
func sharedDeclaredRow(rows []VerifyRow) string {
	for i, row := range rows {
		e := readRowEnv(row.EnvCell)
		if !e.declares || !e.known || e.env == "host:" || !in(e.kind, "service", "host") {
			continue
		}
		for j, other := range rows {
			if i != j && other.ID == row.ID {
				return row.ID
			}
		}
	}
	return ""
}

var changedScriptRe = regexp.MustCompile(`^docs/streams/[^/]+/verify\.d/`)

func changedScripts(v *View) (r report) {
	var scripts []string
	for _, p := range v.Changed {
		if p = strings.TrimSpace(p); changedScriptRe.MatchString(p) {
			scripts = append(scripts, p)
		}
	}
	if len(scripts) > 0 {
		slices.Sort(scripts)
		r.note("VERIFY-SCRIPT REVIEW: this PR changes %d verify.d script(s) — %s. These are executed VERBATIM by the verdict runner as the deterministic half of a verify verdict (verdict-lane), so a change here is a change to what the machine will trust. There is no freeze and no automated safety gate on them by design: the reviewer is the trust anchor. Read each diff as executable code, not as a docs edit, before approving — verdict-lane/02", len(scripts), strings.Join(scripts, ", "))
	}
	return r
}

var (
	probeScriptRe = regexp.MustCompile(`[A-Za-z0-9]([A-Za-z0-9._-]*)\.sh\b`)
	osMarkerRe    = regexp.MustCompile(`(?i)\bOS\s*:\s*(windows|linux|darwin|macos|posix)\b|\b(windows|linux|darwin|macos|posix)[ -]only\b`)
	shellCRe      = regexp.MustCompile(`(^|[^[:alnum:]_])(?:sh|bash)[[:space:]]+-c([[:space:]]|$)`)
	findstrRe     = regexp.MustCompile(`(?i)(^|[^[:alnum:]_])findstr([[:space:]]|$)`)
	tmpPathRe     = regexp.MustCompile("(^|[^[:alnum:]_])/tmp($|[/[:space:]\"'`])")
)

const podProbes = "docs/streams/.pod-probes"

func clusterRows(v *View) (r report) {
	probes := map[string]bool{}
	raw, err := v.read(v.path(podProbes))
	for line := range strings.SplitSeq(string(raw), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			probes[line[strings.LastIndexByte(line, '/')+1:]] = true
		}
	}
	for c := range v.cards(v.checked) {
		path := c.File.Path
		briefdoc.VerifyTable(c.File.Verify, func(row briefdoc.RowCells) {
			if rowClass(row.Classed, row.Class) != classCluster {
				return
			}
			found := probeScriptRe.FindAllString(row.Command, -1)
			switch where := whichRow(row); {
			case len(found) == 0:
				r.prob("%s: %s is a `check:cluster` row whose Command names no probe script — a cluster row is run by a pod-side probe (`*.sh`), and one that names none routes nowhere. Put the probe the pod runner executes in the Command cell — verdict-lane/07", path, where)
			case err != nil:
				r.prob("%s: %s is a `check:cluster` row naming probe %q, but no documented-probe registry (%s) exists to validate it against — a cluster row must resolve to a probe the pod runner actually provides. Add %s listing the documented probes — verdict-lane/07", path, where, found[len(found)-1], podProbes, podProbes)
			case !probes[found[len(found)-1]]:
				r.prob("%s: %s is a `check:cluster` row naming probe %q, which no documented probe provides (%s lists the pod runner's probes). A cluster row pointing at an undocumented probe can never be executed; fix the probe name or document it — verdict-lane/07", path, where, found[len(found)-1], podProbes)
			}
		})
	}
	return r.sorted()
}

func portability(v *View) (r report) {
	for c := range v.cards(v.checked) {
		briefdoc.VerifyTable(c.File.Verify, func(row briefdoc.RowCells) {
			cmd := strings.ReplaceAll(row.Command, "${TMPDIR:-/tmp}", "${TMPDIR}")
			if !osMarkerRe.MatchString(row.Command+" "+row.Expect) &&
				(tmpPathRe.MatchString(cmd) || shellCRe.MatchString(cmd) || findstrRe.MatchString(cmd)) {
				r.note("%s: Verify row %s [%s] OS-specific command without explicit OS marker; prefer Go tests or mktemp/${TMPDIR:-/tmp}", c.File.Path, rowNum(row.Num), "verify-row-portability")
			}
		})
	}
	return r
}

// verifySection asks only that a brief has at least one row with both a command and an expectation.
func verifySection(v *View) (r report) {
	for c := range v.cards(v.checked) {
		if !hasVerifyRow(c.File.Verify) {
			r.prob("%s: brief-v1 file needs a `## Verify` section with at least one table row (Command + Expect non-empty); this is a structure/presence check, not a judgement of the table's content — methodology/19", c.File.Path)
		}
	}
	return r.sorted()
}

var ruleLineRe = regexp.MustCompile(`^[\s:|-]+$`)

func isRuleLine(line string) bool { return ruleLineRe.MatchString(strings.Trim(line, "|")) }

func hasVerifyRow(section string) bool {
	cmd, exp := -1, -1
	for raw := range strings.SplitSeq(section, "\n") {
		line := strings.TrimSpace(raw)
		if !strings.HasPrefix(line, "|") {
			cmd, exp = -1, -1
			continue
		}
		if isRuleLine(line) {
			continue
		}
		cells := splitRow(line)
		if cmd < 0 || exp < 0 {
			for j, c := range cells {
				switch lower(c) {
				case "command":
					cmd = j
				case "expect":
					exp = j
				}
			}
			continue
		}
		if max(cmd, exp) < len(cells) && unmark(strings.TrimSpace(cells[cmd])) != "" && unmark(strings.TrimSpace(cells[exp])) != "" {
			return true
		}
	}
	return false
}
