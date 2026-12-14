package deskkit

import (
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// ripgrep and the other Debian row tools in the verify-runner image (#4811).
//
// Rows run with no network, so a tool a row shells out to has to be in the
// image already. Many Verify rows end with an `rg -q` named-PASS guard; the
// image had no rg, so each such row exited 127 and was recorded could-not-run
// even when the command it guarded passed.
//
// The class is a row tool the image's capability probe (check.py ROW_TOOLS)
// expects that the Dockerfile does not install with a reviewed exact pin, or a
// pinned row tool the probe no longer runs. The image is built only on release
// and the PR runners have no Docker daemon, so this static check is what makes
// either half go red on a PR. yq is not a Debian package; its own pin and
// check are held by verifyrunner_yq_test.go.

const verifyRunnerCheckPyPath = fixtureRepoRoot + "/images/verify-runner/check.py"

// debianRowTools maps each probed row tool to the Debian package that ships
// it. A tool added to ROW_TOOLS needs a row here, and a reviewed risk summary.
var debianRowTools = map[string]string{
	"jq":         "jq",
	"shellcheck": "shellcheck",
	"tmux":       "tmux",
	"rg":         "ripgrep",
}

// nonDebianRowTools are probed row tools installed some other way, each with
// its own guard.
var nonDebianRowTools = map[string]string{"yq": "verifyrunner_yq_test.go"}

// baseRowTools maps each probed row tool that the base image already ships to
// the Debian package that ships it. The Dockerfile installs nothing for these;
// check.py must probe each one and require its version line to name that
// package, so a release on a base that drops or replaces it stops. One line
// per tool.
var baseRowTools = map[string]string{
	"unshare": "util-linux",
}

// reviewedRowToolPins holds the exact versions whose risk summary this change
// recorded (ripgrep: #8867). jq, shellcheck and tmux (#4771) need only an
// exact pin here; a reviewed bump of those does not touch this file.
var reviewedRowToolPins = map[string]string{"ripgrep": "13.0.0-4+b2"}

// rowToolKeyRe finds a ROW_TOOLS entry's key and the line it starts.
var rowToolKeyRe = regexp.MustCompile(`(?m)^    '([A-Za-z0-9_-]+)': \((.*)$`)

// checkPyRowTools returns ROW_TOOLS's keys and each entry's first line, or why
// the dict could not be read.
func checkPyRowTools(checkPy string) (map[string]string, string) {
	start := strings.Index(checkPy, "\nROW_TOOLS = {\n")
	if start < 0 {
		return nil, "check.py has no `ROW_TOOLS = {` dict, so no row tool is probed"
	}
	body := checkPy[start+len("\nROW_TOOLS = {\n"):]
	end := strings.Index(body, "\n}\n")
	if end < 0 {
		return nil, "check.py's ROW_TOOLS dict is not closed by a `}` line"
	}
	out := map[string]string{}
	for _, m := range rowToolKeyRe.FindAllStringSubmatch(body[:end], -1) {
		out[m[1]] = m[2]
	}
	return out, ""
}

// verifyRunnerRowToolsProblem returns why the Dockerfile and check.py do not
// agree on the Debian row tools, or "". It requires that:
//   - every ROW_TOOLS key is a known Debian, base or non-Debian row tool;
//   - every known Debian and base row tool is in ROW_TOOLS, and rg's probe
//     runs `-q`;
//   - each base row tool's version line must name the package that ships it;
//   - each Debian row tool's package is apt-installed exactly once, in the
//     final stage, with an exact `=version` pin, which is the reviewed one
//     where reviewedRowToolPins names it.
func verifyRunnerRowToolsProblem(dockerfile, checkPy string) string {
	probed, p := checkPyRowTools(checkPy)
	if p != "" {
		return p
	}
	keys := make([]string, 0, len(probed))
	for k := range probed {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if _, ok := debianRowTools[k]; ok {
			continue
		}
		if _, ok := baseRowTools[k]; ok {
			continue
		}
		if _, ok := nonDebianRowTools[k]; !ok {
			return "check.py probes row tool " + k + ", which debianRowTools does not map to a reviewed package"
		}
	}
	tools := make([]string, 0, len(debianRowTools))
	for k := range debianRowTools {
		tools = append(tools, k)
	}
	sort.Strings(tools)
	for _, k := range tools {
		if _, ok := probed[k]; !ok {
			return "check.py's ROW_TOOLS does not probe " + k + ", so a release whose runner lacks it would not stop"
		}
	}
	if !strings.Contains(probed["rg"], "'-q'") {
		return "check.py's rg probe does not run `rg -q`, the guard Verify rows end with"
	}
	marks := ""
	for _, line := range strings.Split(checkPy, "\n") {
		if strings.HasPrefix(line, "ROW_TOOL_VERSION_MARK = {") {
			marks = line
		}
	}
	base := make([]string, 0, len(baseRowTools))
	for k := range baseRowTools {
		base = append(base, k)
	}
	sort.Strings(base)
	for _, k := range base {
		if _, ok := probed[k]; !ok {
			return "check.py's ROW_TOOLS does not probe " + k + ", so a release on a base image without it would not stop"
		}
		if !strings.Contains(marks, "'"+k+"': b'"+baseRowTools[k]+"'") {
			return "check.py's ROW_TOOL_VERSION_MARK does not require " + k + "'s version line to name " + baseRowTools[k]
		}
	}

	ins := parseDockerfile(dockerfile)
	lastFrom := -1
	for i, in := range ins {
		if in.op == "FROM" {
			lastFrom = i
		}
	}
	if lastFrom < 0 {
		return "no FROM"
	}
	for _, k := range tools {
		pkg := debianRowTools[k]
		found, version := 0, ""
		for i, in := range ins {
			if in.op != "RUN" {
				continue
			}
			for _, w := range aptInstallWords(in.args) {
				name, ver, pinned := strings.Cut(w, "=")
				if name != pkg {
					continue
				}
				if i < lastFrom {
					return "an earlier stage apt-installs " + pkg + "; only the final stage's pin reaches the image"
				}
				if !pinned || ver == "" {
					return "the Dockerfile apt-installs " + pkg + " with no exact `=version` pin"
				}
				found++
				version = ver
			}
		}
		switch {
		case found == 0:
			return "the Dockerfile does not apt-install " + pkg + ", so rows that call " + k + " cannot run offline"
		case found > 1:
			return "the Dockerfile apt-installs " + pkg + " more than once"
		}
		if want, ok := reviewedRowToolPins[pkg]; ok && version != want {
			return "the Dockerfile pins " + pkg + "=" + version + ", not the reviewed " + want + "; another version needs a new risk summary"
		}
	}
	return ""
}

// regression: #4811
func TestVerifyRunnerImageInstallsRg(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Dockerfile is a Linux build input; its mutant anchors assume an LF checkout")
	}
	skipIfFixtureAbsent(t, verifyRunnerDockerfilePath, "images/ is not part of this repository's published file set")
	df := readVerifyRunnerFixture(t, verifyRunnerDockerfilePath)
	py := readVerifyRunnerFixture(t, verifyRunnerCheckPyPath)
	if p := verifyRunnerRowToolsProblem(df, py); p != "" {
		t.Fatalf("images/verify-runner: %s", p)
	}

	rgPin := "      ripgrep=13.0.0-4+b2 \\\n"
	jqPin := "      jq=1.6-2.1+deb12u3 \\\n"
	tmuxPin := "      tmux=3.3a-3 \\\n"
	fromFinal := "FROM ${RUNNER_BASE}\n"
	requireAnchors(t, df, "the Dockerfile", rgPin, jqPin, tmuxPin, fromFinal)
	rgProbe := "    'rg': (['-q', '--', '^--- PASS: TestProbe '], b'--- PASS: TestProbe (0.00s)\\n', b'',\n" +
		"           ['--version']),\n"
	jqProbe := "    'jq': (['-n', '-c', '{\"sum\": (1 + 1)}'], b'', b'{\"sum\":2}\\n', ['--version']),\n"
	unshareProbe := "    'unshare': (['--version'], b'', None, ['--version']),\n"
	unshareMark := ", 'unshare': b'util-linux'}"
	requireAnchors(t, py, "check.py", rgProbe, jqProbe, unshareProbe, unshareMark)

	dfSwap := func(old, repl string) string { return strings.Replace(df, old, repl, 1) }
	pySwap := func(old, repl string) string { return strings.Replace(py, old, repl, 1) }
	type mutant struct{ df, py, rule string }
	mutants := map[string]mutant{
		// The reported instance: the recipe before this change, with no ripgrep.
		"ripgrep pin removed (old recipe)": {dfSwap(rgPin, ""), py, "does not apt-install ripgrep"},
		"ripgrep unpinned":                 {dfSwap(rgPin, "      ripgrep \\\n"), py, "no exact `=version` pin"},
		"ripgrep other version":            {dfSwap(rgPin, "      ripgrep=14.1.1-1 \\\n"), py, "not the reviewed 13.0.0-4+b2"},
		"ripgrep installed twice":          {dfSwap(tmuxPin, tmuxPin+rgPin), py, "more than once"},
		"rg probe removed":                 {df, pySwap(rgProbe, ""), "does not probe rg"},
		"rg probe without -q":              {df, pySwap(rgProbe, strings.Replace(rgProbe, "'-q', ", "", 1)), "does not run `rg -q`"},
		"unmapped tool probed":             {df, pySwap(rgProbe, rgProbe+"    'fd': (['--version'], b'', None, ['--version']),\n"), "does not map"},
		"unshare probe removed":            {df, pySwap(unshareProbe, ""), "does not probe unshare"},
		"unshare mark removed":             {df, pySwap(unshareMark, "}"), "name util-linux"},
		"unshare mark other package":       {df, pySwap(unshareMark, ", 'unshare': b'busybox'}"), "name util-linux"},
		// The class at a site this change does not touch: another Debian row
		// tool dropped from the image or from the probe must go red too.
		"plant: jq pin removed":   {dfSwap(jqPin, ""), py, "does not apt-install jq"},
		"plant: jq unpinned":      {dfSwap(jqPin, "      jq \\\n"), py, "no exact `=version` pin"},
		"plant: jq probe removed": {df, pySwap(jqProbe, ""), "does not probe jq"},
		"plant: earlier-stage ripgrep": {dfSwap(fromFinal,
			"FROM ${RUNNER_BASE} AS rgstage\nRUN apt-get install -y ripgrep=13.0.0-4+b2\n"+fromFinal), py, "earlier stage"},
	}
	for name, m := range mutants {
		if m.df == df && m.py == py {
			t.Fatalf("mutant %q changed nothing", name)
		}
		p := verifyRunnerRowToolsProblem(m.df, m.py)
		if p == "" {
			t.Errorf("mutant %q: the broken row tool was not caught", name)
			continue
		}
		t.Logf("mutant %q caught: %s", name, p)
		if !strings.Contains(p, m.rule) {
			t.Errorf("mutant %q: caught, but not by its own rule (want %q in %q)", name, m.rule, p)
		}
	}
}
