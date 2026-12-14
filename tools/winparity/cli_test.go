package main

// Owner tests for winparity's command line (desktools-v2/48, cli-contract.md §4).
// winparity is a standalone module and cannot import the desk module, so the contract's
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
	// Go-flag spellings: winparity's parser was Go's flag package, so they stay accepted.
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

// helpForms are the contract's help forms for a root with no verbs, plus the Go-flag
// spelling.
var helpForms = [][]string{{"-h"}, {"--help"}, {"help"}, {"-help"}}

var versionForms = [][]string{{"--version"}, {"-version"}}

var malformedConfigs = []struct{ Name, Content string }{
	{"absent", ""},
	{"not-key-value", "this is not a config\x00\n"},
	{"unterminated-quote", "KEY=\"open\n"},
}

// --- harness ---------------------------------------------------------------------------

// cliRec counts every effect one invocation reaches: check calls, environment reads, and
// the settings the invocation resolved.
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
		check: func(o options, _, _ io.Writer) int {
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

// writeHostileRoot is a --root whose Makefile and PowerShell script are the malformed
// config's content (or absent): the check would read both and report could-not-check.
func writeHostileRoot(t *testing.T, content string, present bool) string {
	t.Helper()
	root := t.TempDir()
	if present {
		if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{makefileRelPath, psRelPath} {
			if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(p)), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return root
}

// --- TestCLIHelpOffline ----------------------------------------------------------------

// regression: #2111
func TestCLIHelpOffline(t *testing.T) {
	for _, mc := range malformedConfigs {
		root := writeHostileRoot(t, mc.Content, mc.Name != "absent")
		env := map[string]string{"WINPARITY_ROOT": root}
		var cases [][]string
		for _, f := range helpForms {
			cases = append(cases, f)
			if f[0] != "help" {
				// The file-naming flag sits beside help; help still reads neither file.
				cases = append(cases, append(append([]string{}, f...), "--root="+root))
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
			} else if !strings.Contains(out, "winparity [--root DIR]") {
				t.Errorf("%s: help does not show the usage line:\n%s", name, out)
			}
		}
	}

	// The production check too: help beside a --root that holds neither file exits 0,
	// where the check itself would report could-not-check and exit 1.
	root := t.TempDir()
	var out, errb bytes.Buffer
	if rc := runCLI([]string{"--help", "--root", root}, &out, &errb, cliEnv{lookupEnv: os.LookupEnv, check: checkMain}); rc != 0 || errb.Len() != 0 {
		t.Errorf("production --help: exit %d (stderr %q)", rc, errb.String())
	}
	if strings.Contains(out.String(), "COULD-NOT-CHECK") || strings.Contains(out.String(), "PASS") {
		t.Errorf("production --help ran the check:\n%s", out.String())
	}
}

// --- TestCLIConfigFlow -----------------------------------------------------------------

// regression: #2111
func TestCLIConfigFlow(t *testing.T) {
	// --root is declared from a flag and a default only. winparity has no configuration
	// file and reads no environment: row.Config has no input channel, and row.Env is set
	// under a name the key does NOT declare, which must never be read.
	const undeclared = "WINPARITY_ROOT"
	for _, row := range precedence {
		args := []string{}
		env := map[string]string{}
		want, wantSrc := ".", "default"
		if row.Env != nil {
			env[undeclared] = *row.Env
		}
		if row.Flag != nil {
			args = append(args, "--root="+*row.Flag)
			want, wantSrc = *row.Flag, "flag"
		}
		rc, _, errs, rec := runFake(args, env)
		if rc != 0 || rec.calls != 1 {
			t.Errorf("%s: exit %d calls %d (stderr %q)", row.Name, rc, rec.calls, errs)
			continue
		}
		if rec.opts.Root != want {
			t.Errorf("%s: check got root %q, want %q", row.Name, rec.opts.Root, want)
		}
		if got := rec.values.source("root").String(); got != wantSrc {
			t.Errorf("%s: source %s, want %s", row.Name, got, wantSrc)
		}
		if len(rec.lookups) != 0 {
			t.Errorf("%s: environment reads %v, want none", row.Name, rec.lookups)
		}
	}

	// Explicit-empty is the flag's and reaches the real check, which refuses it as a
	// directory exactly as the old parser's check did.
	var out, errb bytes.Buffer
	rc := runCLI([]string{"--root="}, &out, &errb, cliEnv{lookupEnv: os.LookupEnv, check: checkMain})
	if rc != 2 || !strings.Contains(errb.String(), `winparity: --root "" is not a directory`) {
		t.Errorf("--root= : exit %d stderr %q, want 2 and the not-a-directory refusal", rc, errb.String())
	}
}

// --- TestCLILegacyForms ----------------------------------------------------------------

// regression: #2111
func TestCLILegacyForms(t *testing.T) {
	// Every form the consumers write: the workflows, the staged workflow, the Makefile
	// comment, the README and the Windows build script's preflight (`go run . --root
	// $RepoRoot`), plus the Go flag package's spellings, a repeated scalar (last wins)
	// and "--" termination with no positional after it.
	consumer := []struct {
		args []string
		want options
	}{
		{[]string{}, options{Root: "."}},
		{[]string{"--root", "../.."}, options{Root: "../.."}},
		{[]string{"--root", "."}, options{Root: "."}},
		{[]string{"--root", `C:\work\assay`}, options{Root: `C:\work\assay`}},
		{[]string{"-root", "../.."}, options{Root: "../.."}},
		{[]string{"-root=../.."}, options{Root: "../.."}},
		{[]string{"--root=a", "-root", "b"}, options{Root: "b"}},
		{[]string{"--root", "x", "--"}, options{Root: "x"}},
	}
	for _, c := range consumer {
		rc, _, errs, rec := runFake(c.args, nil)
		if rc != 0 || rec.calls != 1 {
			t.Errorf("%q: exit %d calls %d (stderr %q)", c.args, rc, rec.calls, errs)
			continue
		}
		if !reflect.DeepEqual(rec.opts, c.want) {
			t.Errorf("%q: check got %+v, want %+v", c.args, rec.opts, c.want)
		}
	}

	// Every path value reaches the check byte-identical through every spelling.
	for _, form := range optionForms {
		for _, pv := range pathValues {
			rc, _, errs, rec := runFake(form.Args("root", pv.Value), nil)
			if rc != 0 || rec.calls != 1 {
				t.Errorf("--root %s/%s: exit %d (stderr %q)", form.Name, pv.Name, rc, errs)
				continue
			}
			if rec.opts.Root != pv.Value {
				t.Errorf("--root %s/%s: got %q, want %q", form.Name, pv.Name, rec.opts.Root, pv.Value)
			}
		}
	}

	// The real check keeps its three-state exits: in parity 0, drift 1.
	for _, c := range []struct {
		name     string
		ps       []string
		wantExit int
	}{
		{"in-parity", []string{"a", "b"}, 0},
		{"drift", []string{"a"}, 1},
	} {
		root := writeRoot(t, []string{"a", "b"}, c.ps)
		var out, errb bytes.Buffer
		rc := runCLI([]string{"-root", root}, &out, &errb, cliEnv{lookupEnv: os.LookupEnv, check: checkMain})
		if rc != c.wantExit {
			t.Errorf("%s: exit %d, want %d (stdout %q stderr %q)", c.name, rc, c.wantExit, out.String(), errb.String())
		}
	}

	// Unknown and malformed input, and any positional, exits 2 before the check or any
	// environment read.
	refused := []struct {
		args []string
		say  string
	}{
		{[]string{"--bogus"}, "unknown flag: --bogus"},
		{[]string{"-bogus"}, "unknown shorthand flag"},
		{[]string{"--root"}, "needs an argument"},
		{[]string{"extra"}, `unknown command "extra"`},
		{[]string{"--root", ".", "--", "extra"}, `unknown command "extra"`},
		{[]string{"-v"}, "unknown shorthand flag: 'v'"},
		{[]string{"version"}, `unknown command "version"`},
		{[]string{"__complete", "--root", ""}, "unknown command"},
		{[]string{"__completeNoDesc", "x"}, "unknown command"},
		{[]string{"completion", "bash"}, "unknown command"},
	}
	for _, c := range refused {
		rc, _, errs, rec := runFake(c.args, map[string]string{"WINPARITY_ROOT": "."})
		if rc != 2 {
			t.Errorf("%q: exit %d, want 2 (stderr %q)", c.args, rc, errs)
		}
		if rec.calls != 0 || len(rec.lookups) != 0 {
			t.Errorf("%q: effects on refused input: calls=%d env reads=%v", c.args, rec.calls, rec.lookups)
		}
		if !strings.Contains(errs, c.say) || !strings.Contains(errs, "Run 'winparity --help' for usage.") {
			t.Errorf("%q: stderr %q does not say %q with the help pointer", c.args, errs, c.say)
		}
	}
}
