package main

// Owner tests for loopresolve's command line (desktools-v2/48, cli-contract.md §4).
// loopresolve is a standalone module and cannot import the desk module, so the contract's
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
	// Go-flag spellings: loopresolve's parser was Go's flag package, so they stay accepted.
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

// cliRec counts every effect one invocation reaches: resolve calls, environment reads,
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
		resolve: func(o options, _, _ io.Writer) int {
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

func writeFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "cells.yaml")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// required is the three required flags, set, for cases that vary something else.
func required(extra ...string) []string {
	return append([]string{"--cells", "c.yaml", "--cell", "demo", "--role", "review"}, extra...)
}

// --- TestCLIHelpOffline ----------------------------------------------------------------

// regression: #2111
func TestCLIHelpOffline(t *testing.T) {
	for _, mc := range malformedConfigs {
		// cells.yaml is the malformed content (or absent): the real resolve would exit 1.
		cells := filepath.Join(t.TempDir(), "absent.yaml")
		if mc.Name != "absent" {
			cells = writeFile(t, mc.Content)
		}
		env := map[string]string{"LOOPRESOLVE_CELLS": cells, "ASSAY_CELL": "demo"}
		var cases [][]string
		for _, f := range helpForms {
			cases = append(cases, f)
			if f[0] != "help" {
				cases = append(cases, append(append([]string{}, f...), "--cells="+cells, "--cell", "demo", "--role", "review"))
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
			} else if !strings.Contains(out, "loopresolve --cells <cells.yaml> --cell <name> --role <role> [--prefix P]") {
				t.Errorf("%s: help does not show the usage line:\n%s", name, out)
			}

			// The production resolve too: help beside the malformed file exits 0 and never
			// opens it.
			var pout, perr bytes.Buffer
			if rc := runCLI(args, &pout, &perr, cliEnv{lookupEnv: os.LookupEnv, resolve: resolveMain}); rc != 0 || perr.Len() != 0 || pout.String() != out {
				t.Errorf("%s production: exit %d stderr %q", name, rc, perr.String())
			}
		}
	}
}

// --- TestCLIConfigFlow -----------------------------------------------------------------

// regression: #2111
func TestCLIConfigFlow(t *testing.T) {
	// All four settings are declared from a flag and a default only. loopresolve has no
	// configuration of its own and reads no environment: row.Config has no input channel,
	// and row.Env is set under names the keys do NOT declare (including the output
	// prefix's own spelling), which must never be read.
	for _, row := range precedence {
		args := required()
		env := map[string]string{}
		want, wantSrc := "ASSAY_", "default"
		if row.Env != nil {
			env["LOOPRESOLVE_PREFIX"] = *row.Env
			env["ASSAY_PREFIX"] = *row.Env
		}
		if row.Flag != nil {
			args = append(args, "--prefix="+*row.Flag)
			want, wantSrc = *row.Flag, "flag"
		}
		rc, _, errs, rec := runFake(args, env)
		if rc != 0 || rec.calls != 1 {
			t.Errorf("%s: exit %d calls %d (stderr %q)", row.Name, rc, rec.calls, errs)
			continue
		}
		if rec.opts.Prefix != want {
			t.Errorf("%s: resolve got prefix %q, want %q", row.Name, rec.opts.Prefix, want)
		}
		if got := rec.values.source("prefix").String(); got != wantSrc {
			t.Errorf("%s: prefix source %s, want %s", row.Name, got, wantSrc)
		}
		for _, k := range []string{"cells", "cell", "role"} {
			if got := rec.values.source(k).String(); got != "flag" {
				t.Errorf("%s: %s source %s, want flag", row.Name, k, got)
			}
		}
		if len(rec.lookups) != 0 {
			t.Errorf("%s: environment reads %v, want none", row.Name, rec.lookups)
		}
	}

	// A required flag that is absent or explicitly empty is missing, refused with the old
	// usage line on stderr and exit 2, before cells.yaml is opened.
	for _, args := range [][]string{
		{},
		{"--cell", "demo", "--role", "review"},
		{"--cells", "c.yaml", "--role", "review"},
		{"--cells", "c.yaml", "--cell", "demo"},
		{"--cells=", "--cell", "demo", "--role", "review"},
		{"--cells", "c.yaml", "--cell=", "--role", "review"},
		{"--cells", "c.yaml", "--cell", "demo", "--role="},
	} {
		rc, out, errs, rec := runFake(args, map[string]string{"LOOPRESOLVE_CELL": "demo"})
		if rc != 2 || rec.calls != 0 || out != "" {
			t.Errorf("%q: exit %d calls %d stdout %q, want 2, no resolve, no stdout", args, rc, rec.calls, out)
		}
		if !strings.HasPrefix(errs, "usage: loopresolve --cells <cells.yaml> --cell <name> --role <role> [--prefix P]\n") ||
			!strings.Contains(errs, "--prefix string") {
			t.Errorf("%q: stderr %q, want the usage line and the flag defaults", args, errs)
		}
	}

	// An explicit empty --prefix is the flag's and reaches the resolve, as before.
	rc, _, _, rec := runFake(required("--prefix="), nil)
	if rc != 0 || rec.opts.Prefix != "" || rec.values.source("prefix").String() != "flag" {
		t.Errorf("--prefix= : exit %d prefix %q", rc, rec.opts.Prefix)
	}
}

// --- TestCLILegacyForms ----------------------------------------------------------------

// regression: #2111
func TestCLILegacyForms(t *testing.T) {
	// The documented synopsis, the Go flag package's spellings, a repeated scalar (last
	// wins) and "--" termination with no positional after it.
	consumer := []struct {
		args []string
		want options
	}{
		{required(), options{Cells: "c.yaml", Cell: "demo", Role: "review", Prefix: "ASSAY_"}},
		{[]string{"--cells=c.yaml", "--cell=demo", "--role=review", "--prefix=X_"}, options{Cells: "c.yaml", Cell: "demo", Role: "review", Prefix: "X_"}},
		{[]string{"-cells", "c.yaml", "-cell", "demo", "-role", "review", "-prefix", "X_"}, options{Cells: "c.yaml", Cell: "demo", Role: "review", Prefix: "X_"}},
		{[]string{"-cells=c.yaml", "-cell=demo", "-role=review"}, options{Cells: "c.yaml", Cell: "demo", Role: "review", Prefix: "ASSAY_"}},
		{required("--role", "metrics", "-role=verify"), options{Cells: "c.yaml", Cell: "demo", Role: "verify", Prefix: "ASSAY_"}},
		{required("--"), options{Cells: "c.yaml", Cell: "demo", Role: "review", Prefix: "ASSAY_"}},
	}
	for _, c := range consumer {
		rc, _, errs, rec := runFake(c.args, nil)
		if rc != 0 || rec.calls != 1 {
			t.Errorf("%q: exit %d calls %d (stderr %q)", c.args, rc, rec.calls, errs)
			continue
		}
		if !reflect.DeepEqual(rec.opts, c.want) {
			t.Errorf("%q: resolve got %+v, want %+v", c.args, rec.opts, c.want)
		}
	}

	// Every path value reaches the resolve byte-identical through every spelling.
	for _, form := range optionForms {
		for _, pv := range pathValues {
			args := append(form.Args("cells", pv.Value), "--cell", "demo", "--role", "review")
			rc, _, errs, rec := runFake(args, nil)
			if rc != 0 || rec.calls != 1 || rec.opts.Cells != pv.Value {
				t.Errorf("--cells %s/%s: exit %d cells %q (stderr %q)", form.Name, pv.Name, rc, rec.opts.Cells, errs)
			}
		}
	}

	// The real resolve through the command line keeps its exits and its quoted output:
	// 0 resolved, 1 bad file, 2 unknown cell or role.
	good := writeFile(t, fixture)
	bad := writeFile(t, "cells: [\n")
	for _, c := range []struct {
		args     []string
		wantExit int
		wantOut  string
	}{
		{[]string{"-cells", good, "-cell", "demo", "-role", "review"}, 0, "ASSAY_SCHEDULE='*/10 * * * *'\n"},
		{[]string{"--cells=" + good, "--cell=demo", "--role=metrics", "--prefix=L_"}, 0, "L_MODEL=''\n"},
		{[]string{"--cells", bad, "--cell", "demo", "--role", "review"}, 1, ""},
		{[]string{"--cells", good, "--cell", "nope", "--role", "review"}, 2, ""},
		{[]string{"--cells", good, "--cell", "demo", "--role", "nope"}, 2, ""},
	} {
		var out, errb bytes.Buffer
		rc := runCLI(c.args, &out, &errb, cliEnv{lookupEnv: os.LookupEnv, resolve: resolveMain})
		if rc != c.wantExit || !strings.Contains(out.String(), c.wantOut) {
			t.Errorf("%q: exit %d stdout %q, want %d with %q (stderr %q)", c.args, rc, out.String(), c.wantExit, c.wantOut, errb.String())
		}
	}

	// Unknown and malformed input, and any positional, exits 2 before the resolve (so
	// before cells.yaml is opened) and before any environment read.
	refused := []struct {
		args []string
		say  string
	}{
		{required("--bogus"), "unknown flag: --bogus"},
		{required("-bogus"), "unknown shorthand flag"},
		{required("--prefix"), "needs an argument"},
		{required("extra"), `unknown command "extra"`},
		{required("--", "extra"), `unknown command "extra"`},
		{[]string{"-v"}, "unknown shorthand flag: 'v'"},
		{[]string{"version"}, `unknown command "version"`},
		{[]string{"__complete", "--cells", ""}, "unknown command"},
		{[]string{"__completeNoDesc", "x"}, "unknown command"},
		{[]string{"completion", "bash"}, "unknown command"},
	}
	for _, c := range refused {
		rc, _, errs, rec := runFake(c.args, map[string]string{"LOOPRESOLVE_CELLS": "c.yaml"})
		if rc != 2 {
			t.Errorf("%q: exit %d, want 2 (stderr %q)", c.args, rc, errs)
		}
		if rec.calls != 0 || len(rec.lookups) != 0 {
			t.Errorf("%q: effects on refused input: calls=%d env reads=%v", c.args, rec.calls, rec.lookups)
		}
		if !strings.Contains(errs, c.say) || !strings.Contains(errs, "Run 'loopresolve --help' for usage.") {
			t.Errorf("%q: stderr %q does not say %q with the help pointer", c.args, errs, c.say)
		}
	}
}
