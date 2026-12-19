package main

// Owner tests for harnessgen's command line (desktools-v2/49, cli-contract.md §4).
// harnessgen is a standalone module and cannot import the desk module, so the contract's
// fixture cases (tools/desk/internal/clicontract/fixtures.go) are copied here. Two Windows
// values are respelled with the same shape (see pathValues), so this public file names no
// user profile or network host.

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The generator tests drive each verb through the full command line, so every one of
// them also exercises the Cobra tree; os.Stdout and os.Stderr are read at call time so
// captureStderr still sees the output.
func residentCmd(args []string) int { return runVerbArgs("resident", args) }
func codexCmd(args []string) int    { return runVerbArgs("codex", args) }
func cursorCmd(args []string) int   { return runVerbArgs("cursor", args) }

func runVerbArgs(verb string, args []string) int {
	return runCLI(append([]string{verb}, args...), os.Stdout, os.Stderr, prodEnv())
}

// --- fixture cases copied from tools/desk/internal/clicontract/fixtures.go -------------

func opt(s string) *string { return &s }

var pathValues = []struct{ Name, Value string }{
	{"posix-abs", "/var/lib/assay/cell.env"},
	{"posix-space", "/tmp/a dir/with space.txt"},
	{"posix-rel", "./rel/../x"},
	// The contract's win-drive and win-unc values name a profile directory and a host; the
	// shapes are kept (drive-absolute with backslashes; a UNC host and share) with
	// placeholder components.
	{"win-drive", `C:\ProgramData\op\cell.env`},
	{"win-drive-space", `C:\Program Files\assay\x y.txt`},
	{"win-unc", `\\<host>\<share>\dir\f.md`},
	{"win-rel", `..\rel\x`},
	{"win-forward", "C:/mixed/sep/f"},
	{"dash-leading", "-not-a-flag"},
	{"equals-comma", "a=b,c=d"},
	{"unicode", "dossier/übersicht-ß.md"},
}

var optionForms = []struct {
	Name string
	Args func(flag, value string) []string
}{
	{"long-equals", func(f, v string) []string { return []string{"--" + f + "=" + v} }},
	{"long-space", func(f, v string) []string { return []string{"--" + f, v} }},
	// Go-flag spellings: harnessgen's parser was Go's flag package, so they stay accepted.
	{"go-equals", func(f, v string) []string { return []string{"-" + f + "=" + v} }},
	{"go-space", func(f, v string) []string { return []string{"-" + f, v} }},
}

type precedenceCase struct {
	Name              string
	Flag, Env, Config *string
}

// precedence is the contract's matrix for order flag > env > config > default. Its
// expected values are recomputed below from the sources the key declares.
var precedence = []precedenceCase{
	{Name: "nothing-set"},
	{Name: "config-only", Config: opt("cfg")},
	{Name: "env-over-config", Env: opt("env"), Config: opt("cfg")},
	{Name: "flag-over-all", Flag: opt("flg"), Env: opt("env"), Config: opt("cfg")},
	{Name: "empty-config-beats-default", Config: opt("")},
	{Name: "empty-env-beats-config", Env: opt(""), Config: opt("cfg")},
	{Name: "empty-flag-beats-env", Flag: opt(""), Env: opt("env")},
	{Name: "unset-env-falls-through", Config: opt("cfg")},
}

var verbs = []string{"resident", "codex", "cursor"}

// helpForms are the contract's help forms for a root with verbs, plus the Go-flag
// spelling.
func helpForms() [][]string {
	f := [][]string{{"-h"}, {"--help"}, {"help"}, {"-help"}}
	for _, v := range verbs {
		f = append(f, []string{"help", v}, []string{v, "--help"}, []string{v, "-h"}, []string{v, "-help"})
	}
	return f
}

var versionForms = [][]string{{"--version"}, {"-version"}}

var malformedConfigs = []struct{ Name, Content string }{
	{"absent", ""},
	{"not-key-value", "this is not a config\x00\n"},
	{"unterminated-quote", "KEY=\"open\n"},
}

// --- harness ---------------------------------------------------------------------------

// cliRec counts every effect one invocation reaches: generator calls, environment reads,
// and the settings the invocation resolved.
type cliRec struct {
	calls   int
	lookups []string
	opts    options
	values  *settingValues
}

func fakeCLI(rec *cliRec, env map[string]string) cliEnv {
	return cliEnv{
		lookupEnv: func(k string) (string, bool) {
			rec.lookups = append(rec.lookups, k)
			v, ok := env[k]
			return v, ok
		},
		run: func(o options, _, _ io.Writer) int {
			rec.calls++
			rec.opts = o
			return 0
		},
		observe: func(v *settingValues) { rec.values = v },
	}
}

func runFake(args []string, env map[string]string) (int, string, string, *cliRec) {
	rec := &cliRec{}
	var out, errb bytes.Buffer
	rc := runCLI(args, &out, &errb, fakeCLI(rec, env))
	return rc, out.String(), errb.String(), rec
}

// hostileBundle is a --bundle whose resident-rules source and plugin manifest hold the
// malformed config's content (or are absent): any generator would report could-not-check.
func hostileBundle(t *testing.T, content string, present bool) string {
	t.Helper()
	dir := t.TempDir()
	if present {
		for _, p := range []string{"resident-rules.md", ".claude-plugin/plugin.json"} {
			path := filepath.Join(dir, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return dir
}

// --- TestCLIHelpOffline ----------------------------------------------------------------

// regression: #2111
func TestCLIHelpOffline(t *testing.T) {
	for _, mc := range malformedConfigs {
		bundle := hostileBundle(t, mc.Content, mc.Name != "absent")
		env := map[string]string{"HARNESSGEN_ROOT": bundle}
		var cases [][]string
		for _, f := range helpForms() {
			cases = append(cases, f)
			if f[0] != "help" && len(f) == 2 && f[0] != "resident" {
				// The bundle-naming flag sits beside help; help reads no file.
				cases = append(cases, append(append([]string{}, f...), "--bundle="+bundle))
			}
		}
		for _, args := range append(cases, versionForms...) {
			rc, out, errs, rec := runFake(args, env)
			name := mc.Name + " " + strings.Join(args, " ")
			if rc != 0 {
				t.Errorf("%s: exit %d, want 0 (stderr %q)", name, rc, errs)
			}
			if rec.calls != 0 || len(rec.lookups) != 0 || rec.values != nil {
				t.Errorf("%s: effects before help/version: calls=%d env reads=%v resolved=%v",
					name, rec.calls, rec.lookups, rec.values != nil)
			}
			if out == "" || errs != "" {
				t.Errorf("%s: want output on stdout only, got stdout %q stderr %q", name, out, errs)
			}
			if args[0] == "--version" || args[0] == "-version" {
				if out != toolVersion()+"\n" {
					t.Errorf("%s: version printed %q, want the bare version", name, out)
				}
			} else if !strings.Contains(out, "--check") && !strings.Contains(out, "harnessgen <verb>") {
				t.Errorf("%s: help does not show a usage line:\n%s", name, out)
			}
		}
	}

	// The production generators too: help beside a --root that holds no bundle exits 0,
	// where each generator itself would report could-not-check and exit 2.
	root := t.TempDir()
	for _, v := range verbs {
		var out, errb bytes.Buffer
		if rc := runCLI([]string{v, "--check", "--help", "--root", root}, &out, &errb, prodEnv()); rc != 0 || errb.Len() != 0 {
			t.Errorf("production %s --help: exit %d (stderr %q)", v, rc, errb.String())
		}
		if strings.Contains(out.String(), "could-not-check:") || strings.Contains(out.String(), "clean —") {
			t.Errorf("production %s --help ran the generator:\n%s", v, out.String())
		}
	}
}

// --- TestCLIConfigFlow -----------------------------------------------------------------

// regression: #2111
func TestCLIConfigFlow(t *testing.T) {
	// --root, --bundle and --check are declared from a flag and a default only. harnessgen
	// has no configuration file and reads no environment: row.Config has no input
	// channel, and row.Env is set under names the keys do NOT declare, which must never
	// be read.
	undeclared := []string{"HARNESSGEN_ROOT", "HARNESSGEN_BUNDLE", "HARNESSGEN_CHECK"}
	for _, v := range verbs {
		for _, key := range []string{"root", "bundle"} {
			if key == "bundle" && v == "resident" {
				continue
			}
			for _, row := range precedence {
				args := []string{v}
				env := map[string]string{}
				want, wantSrc := ".", "default"
				if key == "bundle" {
					want = ""
				}
				if row.Env != nil {
					for _, n := range undeclared {
						env[n] = *row.Env
					}
				}
				if row.Flag != nil {
					args = append(args, "--"+key+"="+*row.Flag)
					want, wantSrc = *row.Flag, "flag"
				}
				name := v + " " + key + " " + row.Name
				rc, _, errs, rec := runFake(args, env)
				if rc != 0 || rec.calls != 1 {
					t.Errorf("%s: exit %d calls %d (stderr %q)", name, rc, rec.calls, errs)
					continue
				}
				got := rec.opts.Root
				if key == "bundle" {
					got = rec.opts.Bundle
				}
				if got != want || rec.opts.Verb != v {
					t.Errorf("%s: generator got %s %q verb %q, want %q", name, key, got, rec.opts.Verb, want)
				}
				if src := rec.values.source(key).String(); src != wantSrc {
					t.Errorf("%s: source %s, want %s", name, src, wantSrc)
				}
				if len(rec.lookups) != 0 {
					t.Errorf("%s: environment reads %v, want none", name, rec.lookups)
				}
			}
		}
		// --check: absent is the default false; present is the flag's true.
		for _, c := range []struct {
			args []string
			want bool
			src  string
		}{
			{nil, false, "default"},
			{[]string{"--check"}, true, "flag"},
			{[]string{"--check=false"}, false, "flag"},
		} {
			rc, _, errs, rec := runFake(append([]string{v}, c.args...), map[string]string{"HARNESSGEN_CHECK": "true"})
			if rc != 0 || rec.opts.Check != c.want || rec.values.source("check").String() != c.src || len(rec.lookups) != 0 {
				t.Errorf("%s %q: exit %d check %v source %s env reads %v (stderr %q)",
					v, c.args, rc, rec.opts.Check, rec.values.source("check"), rec.lookups, errs)
			}
		}
	}
}

// --- TestCLILegacyForms ----------------------------------------------------------------

// regression: #2111
func TestCLILegacyForms(t *testing.T) {
	// Every form the consumers write (the release workflow, the CI jobs, the plugin's
	// stamp script and the docs: `go run . <verb> [--check] --root ../..`, and the tests'
	// `--bundle DIR`), plus the Go flag package's spellings, a repeated scalar (last
	// wins) and "--" termination with no positional after it.
	consumer := []struct {
		args []string
		want options
	}{
		{[]string{"resident", "--check", "--root", "../.."}, options{Verb: "resident", Check: true, Root: "../.."}},
		{[]string{"resident", "--root", "../.."}, options{Verb: "resident", Root: "../.."}},
		{[]string{"codex", "--check", "--root", "../.."}, options{Verb: "codex", Check: true, Root: "../.."}},
		{[]string{"codex", "--root", "../.."}, options{Verb: "codex", Root: "../.."}},
		{[]string{"cursor", "--check", "--root", "../.."}, options{Verb: "cursor", Check: true, Root: "../.."}},
		{[]string{"cursor", "--root", "../.."}, options{Verb: "cursor", Root: "../.."}},
		{[]string{"codex", "--bundle", "b"}, options{Verb: "codex", Root: ".", Bundle: "b"}},
		{[]string{"cursor", "--check", "--bundle", "b"}, options{Verb: "cursor", Check: true, Root: ".", Bundle: "b"}},
		{[]string{"resident"}, options{Verb: "resident", Root: "."}},
		{[]string{"resident", "-check", "-root", "../.."}, options{Verb: "resident", Check: true, Root: "../.."}},
		{[]string{"codex", "-check=true", "-root=../.."}, options{Verb: "codex", Check: true, Root: "../.."}},
		{[]string{"cursor", "-bundle", "b", "-check"}, options{Verb: "cursor", Check: true, Root: ".", Bundle: "b"}},
		{[]string{"resident", "--root=a", "-root", "b"}, options{Verb: "resident", Root: "b"}},
		{[]string{"resident", "--root", "x", "--"}, options{Verb: "resident", Root: "x"}},
	}
	for _, c := range consumer {
		rc, _, errs, rec := runFake(c.args, nil)
		if rc != 0 || rec.calls != 1 {
			t.Errorf("%q: exit %d calls %d (stderr %q)", c.args, rc, rec.calls, errs)
			continue
		}
		if !reflect.DeepEqual(rec.opts, c.want) {
			t.Errorf("%q: generator got %+v, want %+v", c.args, rec.opts, c.want)
		}
	}

	// Every path value reaches the generator byte-identical through every spelling.
	for _, form := range optionForms {
		for _, pv := range pathValues {
			for _, key := range []string{"root", "bundle"} {
				rc, _, errs, rec := runFake(append([]string{"codex"}, form.Args(key, pv.Value)...), nil)
				if rc != 0 || rec.calls != 1 {
					t.Errorf("--%s %s/%s: exit %d (stderr %q)", key, form.Name, pv.Name, rc, errs)
					continue
				}
				got := rec.opts.Root
				if key == "bundle" {
					got = rec.opts.Bundle
				}
				if got != pv.Value {
					t.Errorf("--%s %s/%s: got %q, want %q", key, form.Name, pv.Name, got, pv.Value)
				}
			}
		}
	}

	// A real generator keeps its three-state exit: a root with no bundle is
	// could-not-check (2), reported by the generator itself.
	var out, errb bytes.Buffer
	if rc := runCLI([]string{"resident", "-check", "-root", t.TempDir()}, &out, &errb, prodEnv()); rc != exitCouldNotCheck ||
		!strings.Contains(errb.String(), "harnessgen resident: could-not-check:") {
		t.Errorf("empty root: exit %d stderr %q, want 2 and the generator's could-not-check", rc, errb.String())
	}

	// Unknown and malformed input, a missing verb and any positional exit 2 before a
	// generator runs or the environment is read.
	refused := []struct {
		args []string
		say  string
	}{
		{[]string{}, "a verb is required"},
		{[]string{"bogus"}, `unknown command "bogus"`},
		{[]string{"--bogus"}, "unknown flag: --bogus"},
		{[]string{"resident", "--bogus"}, "unknown flag: --bogus"},
		{[]string{"resident", "-bogus"}, "unknown shorthand flag"},
		{[]string{"resident", "--bundle", "b"}, "unknown flag: --bundle"},
		{[]string{"codex", "--root"}, "needs an argument"},
		{[]string{"codex", "--check=maybe"}, "invalid argument"},
		{[]string{"cursor", "extra"}, `unknown command "extra"`},
		{[]string{"cursor", "--root", ".", "--", "extra"}, `unknown command "extra"`},
		{[]string{"-v"}, "unknown shorthand flag: 'v'"},
		{[]string{"version"}, `unknown command "version"`},
		{[]string{"resident", "--version"}, "unknown flag: --version"},
		{[]string{"__complete", "resident", ""}, "unknown command"},
		{[]string{"__completeNoDesc", "x"}, "unknown command"},
		{[]string{"completion", "bash"}, "unknown command"},
	}
	for _, c := range refused {
		rc, _, errs, rec := runFake(c.args, map[string]string{"HARNESSGEN_ROOT": "."})
		if rc != 2 {
			t.Errorf("%q: exit %d, want 2 (stderr %q)", c.args, rc, errs)
		}
		if rec.calls != 0 || len(rec.lookups) != 0 {
			t.Errorf("%q: effects on refused input: calls=%d env reads=%v", c.args, rec.calls, rec.lookups)
		}
		if !strings.Contains(errs, c.say) || !strings.Contains(errs, "Run 'harnessgen --help' for usage.") {
			t.Errorf("%q: stderr %q does not say %q with the help pointer", c.args, errs, c.say)
		}
	}
}
