package main

// Owner tests for freshness's command line (desktools-v2/48, cli-contract.md §4).
// freshness is a standalone module and cannot import the desk module, so the contract's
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
	// Go-flag spellings: freshness's parser was Go's flag package, so they stay accepted.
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

// --- TestCLIHelpOffline ----------------------------------------------------------------

// regression: #2111
func TestCLIHelpOffline(t *testing.T) {
	for _, mc := range malformedConfigs {
		// freshness.yaml under --root is the malformed content (or absent): the real check
		// would refuse it with exit 2.
		root := t.TempDir()
		if mc.Name != "absent" {
			if err := os.WriteFile(filepath.Join(root, "freshness.yaml"), []byte(mc.Content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		env := map[string]string{"FRESHNESS_ROOT": root}
		var cases [][]string
		for _, f := range helpForms {
			cases = append(cases, f)
			if f[0] != "help" {
				cases = append(cases, append(append([]string{}, f...), "--root="+root, "--only", "nope.md", "--as-of", "never"))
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
			} else if !strings.Contains(out, "freshness [--root DIR] [--as-of YYYY-MM-DD] [--only PATH]...") {
				t.Errorf("%s: help does not show the usage line:\n%s", name, out)
			}

			// The production entry point too: the same arguments through run, beside the
			// malformed manifest, still exit 0 and never reach the manifest.
			var pout, perr bytes.Buffer
			if rc := run(args, &pout, &perr); rc != 0 || perr.Len() != 0 || pout.String() != out {
				t.Errorf("%s production: exit %d stderr %q", name, rc, perr.String())
			}
		}
	}
}

// --- TestCLIConfigFlow -----------------------------------------------------------------

// regression: #2111
func TestCLIConfigFlow(t *testing.T) {
	// All three settings are declared from a flag and a default only. freshness has no
	// configuration and reads no environment: row.Config has no input channel, and row.Env
	// is set under names the keys do NOT declare, which must never be read.
	for _, row := range precedence {
		args := []string{}
		env := map[string]string{}
		want, wantSrc := ".", "default"
		if row.Env != nil {
			env["FRESHNESS_ROOT"] = *row.Env
			env["FRESHNESS_AS_OF"] = *row.Env
		}
		if row.Flag != nil {
			args = append(args, "--root="+*row.Flag, "--as-of="+*row.Flag)
			want, wantSrc = *row.Flag, "flag"
		}
		rc, _, errs, rec := runFake(args, env)
		if rc != 0 || rec.calls != 1 {
			t.Errorf("%s: exit %d calls %d (stderr %q)", row.Name, rc, rec.calls, errs)
			continue
		}
		wantAsOf := ""
		if row.Flag != nil {
			wantAsOf = *row.Flag
		}
		if rec.opts.Root != want || rec.opts.AsOf != wantAsOf || len(rec.opts.Only) != 0 {
			t.Errorf("%s: check got %+v, want root %q as-of %q", row.Name, rec.opts, want, wantAsOf)
		}
		for _, k := range []string{"root", "as-of"} {
			if got := rec.values.source(k).String(); got != wantSrc {
				t.Errorf("%s: %s source %s, want %s", row.Name, k, got, wantSrc)
			}
		}
		if got := rec.values.source("only").String(); got != "default" {
			t.Errorf("%s: only source %s, want default", row.Name, got)
		}
		if len(rec.lookups) != 0 {
			t.Errorf("%s: environment reads %v, want none", row.Name, rec.lookups)
		}
	}

	// An explicit empty --as-of is the flag's and means "today", as an unset one did; an
	// explicit empty --only selects nothing and so checks the whole manifest, as before.
	rc, _, _, rec := runFake([]string{"--as-of=", "--only="}, nil)
	if rc != 0 || rec.opts.AsOf != "" || len(rec.opts.Only) != 0 ||
		rec.values.source("as-of").String() != "flag" || rec.values.source("only").String() != "flag" {
		t.Errorf("explicit empty: exit %d opts %+v", rc, rec.opts)
	}
}

// --- TestCLILegacyForms ----------------------------------------------------------------

// regression: #2111
func TestCLILegacyForms(t *testing.T) {
	// Every form the callers write (the scheduled workflow's `--root ..`, the briefs'
	// `--root ../..`, `--as-of 2027-01-01 --root ../..` and `--only <path>`), the Go flag
	// package's spellings, --only's repeat and comma forms, a repeated scalar (last wins)
	// and "--" termination with no positional after it.
	consumer := []struct {
		args []string
		want options
	}{
		{[]string{}, options{Root: "."}},
		{[]string{"--root", ".."}, options{Root: ".."}},
		{[]string{"--root", "../.."}, options{Root: "../.."}},
		{[]string{"--as-of", "2027-01-01", "--root", "../.."}, options{Root: "../..", AsOf: "2027-01-01"}},
		{[]string{"--only", "docs/a.md"}, options{Root: ".", Only: []string{"docs/a.md"}}},
		{[]string{"-root", "../..", "-as-of=2027-01-01", "-only", "a.md"}, options{Root: "../..", AsOf: "2027-01-01", Only: []string{"a.md"}}},
		{[]string{"--only", "a.md,b.md"}, options{Root: ".", Only: []string{"a.md", "b.md"}}},
		{[]string{"--only", "a.md", "--only=b.md"}, options{Root: ".", Only: []string{"a.md", "b.md"}}},
		{[]string{"--only", " a.md , ,b.md,", "-only", "c.md"}, options{Root: ".", Only: []string{"a.md", "b.md", "c.md"}}},
		{[]string{"--root=a", "-root", "b", "--as-of=x", "--as-of", "y"}, options{Root: "b", AsOf: "y"}},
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

	// Every path value reaches the check byte-identical through every spelling. --only
	// keeps its old comma split, so its comparison is the old split of the same value.
	for _, form := range optionForms {
		for _, pv := range pathValues {
			rc, _, errs, rec := runFake(form.Args("root", pv.Value), nil)
			if rc != 0 || rec.calls != 1 || rec.opts.Root != pv.Value {
				t.Errorf("--root %s/%s: exit %d root %q (stderr %q)", form.Name, pv.Name, rc, rec.opts.Root, errs)
			}
			rc, _, errs, rec = runFake(form.Args("only", pv.Value), nil)
			if want := splitOnly([]string{pv.Value}); rc != 0 || !reflect.DeepEqual(rec.opts.Only, want) {
				t.Errorf("--only %s/%s: exit %d only %q, want %q (stderr %q)", form.Name, pv.Name, rc, rec.opts.Only, want, errs)
			}
		}
	}

	// The real check through the command line keeps its exits: 0 fresh, 1 stale, 2 for a
	// bad --as-of or an unknown --only path.
	root := t.TempDir()
	writeManifest(t, root)
	for _, c := range []struct {
		args     []string
		wantExit int
	}{
		{[]string{"-root", root, "-as-of", "2026-08-08", "-only", "fresh.md"}, 0},
		{[]string{"--root=" + root, "--as-of=2026-08-08"}, 1},
		{[]string{"--root", root, "--as-of", "08/08/2026"}, 2},
		{[]string{"--root", root, "--only", "nope.md"}, 2},
	} {
		var out, errb bytes.Buffer
		if rc := run(c.args, &out, &errb); rc != c.wantExit {
			t.Errorf("%q: exit %d, want %d (stderr %q)", c.args, rc, c.wantExit, errb.String())
		}
	}

	// Unknown and malformed input, and any positional, exits 2 before the check (so before
	// the manifest or git) and before any environment read.
	refused := []struct {
		args []string
		say  string
	}{
		{[]string{"--bogus"}, "unknown flag: --bogus"},
		{[]string{"-bogus"}, "unknown shorthand flag"},
		{[]string{"--root"}, "needs an argument"},
		{[]string{"--only"}, "needs an argument"},
		{[]string{"extra"}, `unknown command "extra"`},
		{[]string{"--root", ".", "--", "extra"}, `unknown command "extra"`},
		{[]string{"-v"}, "unknown shorthand flag: 'v'"},
		{[]string{"version"}, `unknown command "version"`},
		{[]string{"__complete", "--root", ""}, "unknown command"},
		{[]string{"__completeNoDesc", "x"}, "unknown command"},
		{[]string{"completion", "bash"}, "unknown command"},
	}
	for _, c := range refused {
		rc, _, errs, rec := runFake(c.args, map[string]string{"FRESHNESS_ROOT": "."})
		if rc != 2 {
			t.Errorf("%q: exit %d, want 2 (stderr %q)", c.args, rc, errs)
		}
		if rec.calls != 0 || len(rec.lookups) != 0 {
			t.Errorf("%q: effects on refused input: calls=%d env reads=%v", c.args, rec.calls, rec.lookups)
		}
		if !strings.Contains(errs, c.say) || !strings.Contains(errs, "Run 'freshness --help' for usage.") {
			t.Errorf("%q: stderr %q does not say %q with the help pointer", c.args, errs, c.say)
		}
	}
}
