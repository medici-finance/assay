package main

// Owner tests for bugs-gc's command line (desktools-v2/48, cli-contract.md §4).
// bugs-gc is a standalone module and cannot import the desk module, so the contract's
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
	// Go-flag spellings: bugs-gc's parser was Go's flag package, so they stay accepted.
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

// cliRec counts every effect one invocation reaches: sweep calls, environment reads, and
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
		sweep: func(o options, _, _ io.Writer) int {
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

// countGh replaces the gh lookup with a counter that reports every issue CLOSED, so a
// sweep that ran would delete every carrier.
func countGh(t *testing.T) *int {
	t.Helper()
	n := 0
	orig := issueLister
	issueLister = func(string) string { n++; return "CLOSED" }
	t.Cleanup(func() { issueLister = orig })
	return &n
}

// writeBugsRoot is a --root whose bugs/ holds a closed-issue carrier with the malformed
// config's content (or no bugs/ at all).
func writeBugsRoot(t *testing.T, content string, present bool) (root, carrier string) {
	t.Helper()
	root = t.TempDir()
	carrier = filepath.Join(root, "bugs", "42.md")
	if present {
		if err := os.MkdirAll(filepath.Dir(carrier), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(carrier, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, carrier
}

// --- TestCLIHelpOffline ----------------------------------------------------------------

// regression: #2111
func TestCLIHelpOffline(t *testing.T) {
	gh := countGh(t)
	for _, mc := range malformedConfigs {
		root, carrier := writeBugsRoot(t, mc.Content, mc.Name != "absent")
		env := map[string]string{"BUGS_GC_ROOT": root, "BUGS_GC_DRY_RUN": "false"}
		var cases [][]string
		for _, f := range helpForms {
			cases = append(cases, f)
			if f[0] != "help" {
				cases = append(cases, append(append([]string{}, f...), "--root="+root, "--dry-run=false"))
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
			} else if !strings.Contains(out, "bugs-gc [--root DIR] [--dry-run]") {
				t.Errorf("%s: help does not show the usage line:\n%s", name, out)
			}

			// The production sweep too: help and version beside a closed-issue carrier
			// call no gh and delete nothing.
			var pout, perr bytes.Buffer
			if rc := runCLI(args, &pout, &perr, cliEnv{lookupEnv: os.LookupEnv, sweep: sweepMain}); rc != 0 || perr.Len() != 0 {
				t.Errorf("%s production: exit %d (stderr %q)", name, rc, perr.String())
			}
			if mc.Name != "absent" {
				if _, err := os.Stat(carrier); err != nil {
					t.Errorf("%s production: the carrier is gone: %v", name, err)
				}
			}
		}
	}
	if *gh != 0 {
		t.Errorf("help/version called gh %d times, want 0", *gh)
	}
}

// --- TestCLIConfigFlow -----------------------------------------------------------------

// regression: #2111
func TestCLIConfigFlow(t *testing.T) {
	// Both settings are declared from a flag and a default only. bugs-gc has no
	// configuration file and reads no environment: row.Config has no input channel, and
	// row.Env is set under names the keys do NOT declare, which must never be read.
	for _, row := range precedence {
		args := []string{}
		env := map[string]string{}
		want, wantSrc := ".", "default"
		if row.Env != nil {
			env["BUGS_GC_ROOT"] = *row.Env
			env["ROOT"] = *row.Env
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
		if rec.opts.Root != want || rec.opts.DryRun {
			t.Errorf("%s: sweep got %+v, want root %q and no dry run", row.Name, rec.opts, want)
		}
		if got := rec.values.source("root").String(); got != wantSrc {
			t.Errorf("%s: root source %s, want %s", row.Name, got, wantSrc)
		}
		if got := rec.values.source("dry-run").String(); got != "default" {
			t.Errorf("%s: dry-run source %s, want default", row.Name, got)
		}
		if len(rec.lookups) != 0 {
			t.Errorf("%s: environment reads %v, want none", row.Name, rec.lookups)
		}
	}

	// --dry-run's three spellings, and an explicit false that is the flag's, not the
	// default's.
	for _, c := range []struct {
		args    []string
		want    bool
		wantSrc string
	}{
		{[]string{"--dry-run"}, true, "flag"},
		{[]string{"--dry-run=true"}, true, "flag"},
		{[]string{"--dry-run=false"}, false, "flag"},
		{[]string{}, false, "default"},
	} {
		rc, _, errs, rec := runFake(c.args, map[string]string{"BUGS_GC_DRY_RUN": "true"})
		if rc != 0 || rec.calls != 1 {
			t.Errorf("%q: exit %d calls %d (stderr %q)", c.args, rc, rec.calls, errs)
			continue
		}
		if rec.opts.DryRun != c.want || rec.values.source("dry-run").String() != c.wantSrc {
			t.Errorf("%q: dry-run %v from %s, want %v from %s", c.args, rec.opts.DryRun,
				rec.values.source("dry-run"), c.want, c.wantSrc)
		}
	}
}

// --- TestCLILegacyForms ----------------------------------------------------------------

// regression: #2111
func TestCLILegacyForms(t *testing.T) {
	// Every form the callers write (the write-policy fixtures' bugs-gc lines and the
	// image's entry), plus the Go flag package's spellings, a repeated scalar (last wins)
	// and "--" termination with no positional after it.
	consumer := []struct {
		args []string
		want options
	}{
		{[]string{}, options{Root: "."}},
		{[]string{"--root", "/shared"}, options{Root: "/shared"}},
		{[]string{"--root=/shared"}, options{Root: "/shared"}},
		{[]string{"-root=/shared", "-dry-run=false"}, options{Root: "/shared"}},
		{[]string{"-root", "/shared", "-dry-run"}, options{Root: "/shared", DryRun: true}},
		{[]string{"--dry-run=true", "--root", "/shared"}, options{Root: "/shared", DryRun: true}},
		{[]string{"-dry-run", "-root", "."}, options{Root: ".", DryRun: true}},
		{[]string{"--root=a", "-root", "b"}, options{Root: "b"}},
		{[]string{"--dry-run", "--dry-run=false"}, options{Root: "."}},
		{[]string{"--root", "x", "--"}, options{Root: "x"}},
	}
	for _, c := range consumer {
		rc, _, errs, rec := runFake(c.args, nil)
		if rc != 0 || rec.calls != 1 {
			t.Errorf("%q: exit %d calls %d (stderr %q)", c.args, rc, rec.calls, errs)
			continue
		}
		if !reflect.DeepEqual(rec.opts, c.want) {
			t.Errorf("%q: sweep got %+v, want %+v", c.args, rec.opts, c.want)
		}
	}

	// Every path value reaches the sweep byte-identical through every spelling.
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

	// The real sweep through the command line: -dry-run keeps a closed carrier, the
	// default deletes it, as before.
	gh := countGh(t)
	root, carrier := writeBugsRoot(t, "closed", true)
	var out, errb bytes.Buffer
	if rc := runCLI([]string{"-root", root, "-dry-run"}, &out, &errb, cliEnv{lookupEnv: os.LookupEnv, sweep: sweepMain}); rc != 0 {
		t.Fatalf("dry run: exit %d (stderr %q)", rc, errb.String())
	}
	if _, err := os.Stat(carrier); err != nil {
		t.Fatalf("dry run deleted the carrier: %v", err)
	}
	if rc := runCLI([]string{"--root=" + root}, &out, &errb, cliEnv{lookupEnv: os.LookupEnv, sweep: sweepMain}); rc != 0 {
		t.Fatalf("sweep: exit %d (stderr %q)", rc, errb.String())
	}
	if _, err := os.Stat(carrier); !os.IsNotExist(err) {
		t.Errorf("sweep kept the closed carrier: %v", err)
	}
	if *gh != 2 {
		t.Errorf("gh called %d times, want 2", *gh)
	}

	// Unknown and malformed input, and any positional, exits 2 before the sweep (so
	// before gh or a deletion) and before any environment read.
	refused := []struct {
		args []string
		say  string
	}{
		{[]string{"--bogus"}, "unknown flag: --bogus"},
		{[]string{"-bogus"}, "unknown shorthand flag"},
		{[]string{"--root"}, "needs an argument"},
		{[]string{"--dry-run=maybe"}, "invalid argument"},
		{[]string{"-dry-run=yes"}, "invalid argument"},
		{[]string{"/shared"}, `unknown command "/shared"`},
		{[]string{"--root", ".", "--", "extra"}, `unknown command "extra"`},
		{[]string{"-v"}, "unknown shorthand flag: 'v'"},
		{[]string{"version"}, `unknown command "version"`},
		{[]string{"__complete", "--root", ""}, "unknown command"},
		{[]string{"__completeNoDesc", "x"}, "unknown command"},
		{[]string{"completion", "bash"}, "unknown command"},
	}
	for _, c := range refused {
		rc, _, errs, rec := runFake(c.args, map[string]string{"BUGS_GC_ROOT": "."})
		if rc != 2 {
			t.Errorf("%q: exit %d, want 2 (stderr %q)", c.args, rc, errs)
		}
		if rec.calls != 0 || len(rec.lookups) != 0 {
			t.Errorf("%q: effects on refused input: calls=%d env reads=%v", c.args, rec.calls, rec.lookups)
		}
		if !strings.Contains(errs, c.say) || !strings.Contains(errs, "Run 'bugs-gc --help' for usage.") {
			t.Errorf("%q: stderr %q does not say %q with the help pointer", c.args, errs, c.say)
		}
	}
}
