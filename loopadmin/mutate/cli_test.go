package main

// Owner tests for mutate's command line (desktools-v2/48, cli-contract.md §4). mutate's
// loopadmin module cannot import the desk module, so the contract's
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
	// Go-flag spellings: mutate's parser was Go's flag package, so they stay accepted.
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

// cliRec counts every effect one invocation reaches: gate calls, environment reads, and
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
		gate: func(o options, _, _ io.Writer) int {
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

const defaultMap = "testdata/mutations.json"

// --- TestCLIHelpOffline ----------------------------------------------------------------

// regression: #2111
func TestCLIHelpOffline(t *testing.T) {
	for _, mc := range malformedConfigs {
		// The mutation map is the malformed content (or absent): the real gate would fail
		// with exit 1 before copying anything.
		mapPath := filepath.Join(t.TempDir(), "mutations.json")
		if mc.Name != "absent" {
			if err := os.WriteFile(mapPath, []byte(mc.Content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		env := map[string]string{"MUTATE_MAP": mapPath}
		var cases [][]string
		for _, f := range helpForms {
			cases = append(cases, f)
			if f[0] != "help" {
				cases = append(cases, append(append([]string{}, f...), "-map", mapPath, "-test", "TestX"))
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
			} else if !strings.Contains(out, "mutate [--map FILE] [--test NAME]") {
				t.Errorf("%s: help does not show the usage line:\n%s", name, out)
			}

			// The production gate too: help beside the malformed map exits 0 and never
			// reads it (the gate would report it on stderr and exit 1).
			var pout, perr bytes.Buffer
			if rc := runCLI(args, &pout, &perr, cliEnv{lookupEnv: os.LookupEnv, gate: gateMain}); rc != 0 || perr.Len() != 0 || pout.String() != out {
				t.Errorf("%s production: exit %d stderr %q", name, rc, perr.String())
			}
		}
	}
}

// --- TestCLIConfigFlow -----------------------------------------------------------------

// regression: #2111
func TestCLIConfigFlow(t *testing.T) {
	// Both settings are declared from a flag and a default only. mutate has no
	// configuration and reads no environment: row.Config has no input channel, and
	// row.Env is set under names the keys do NOT declare, which must never be read.
	for _, row := range precedence {
		args := []string{}
		env := map[string]string{}
		want, wantSrc := defaultMap, "default"
		if row.Env != nil {
			env["MUTATE_MAP"] = *row.Env
			env["MAP"] = *row.Env
		}
		if row.Flag != nil {
			args = append(args, "--map="+*row.Flag)
			want, wantSrc = *row.Flag, "flag"
		}
		rc, _, errs, rec := runFake(args, env)
		if rc != 0 || rec.calls != 1 {
			t.Errorf("%s: exit %d calls %d (stderr %q)", row.Name, rc, rec.calls, errs)
			continue
		}
		if rec.opts.Map != want || rec.opts.Test != "" {
			t.Errorf("%s: gate got %+v, want map %q and no test", row.Name, rec.opts, want)
		}
		if got := rec.values.source("map").String(); got != wantSrc {
			t.Errorf("%s: map source %s, want %s", row.Name, got, wantSrc)
		}
		if got := rec.values.source("test").String(); got != "default" {
			t.Errorf("%s: test source %s, want default", row.Name, got)
		}
		if len(rec.lookups) != 0 {
			t.Errorf("%s: environment reads %v, want none", row.Name, rec.lookups)
		}
	}

	// An explicit empty --test is the flag's and means "every mutation", as before.
	rc, _, _, rec := runFake([]string{"-test="}, map[string]string{"MUTATE_TEST": "TestX"})
	if rc != 0 || rec.opts.Test != "" || rec.values.source("test").String() != "flag" {
		t.Errorf("-test= : exit %d test %q", rc, rec.opts.Test)
	}
}

// --- TestCLILegacyForms ----------------------------------------------------------------

// regression: #2111
func TestCLILegacyForms(t *testing.T) {
	// Every form the callers write (the staged workflow's and the README's
	// `go run ./mutate -map testdata/mutations.json`, the test comments'
	// `-map testdata/mutations.json -test <TestName>`), the long spellings, a repeated
	// scalar (last wins) and "--" termination with no positional after it.
	consumer := []struct {
		args []string
		want options
	}{
		{[]string{}, options{Map: defaultMap}},
		{[]string{"-map", "testdata/mutations.json"}, options{Map: defaultMap}},
		{[]string{"-map", "testdata/mutations.json", "-test", "TestLaunch"}, options{Map: defaultMap, Test: "TestLaunch"}},
		{[]string{"-map=m.json", "-test=TestLaunch"}, options{Map: "m.json", Test: "TestLaunch"}},
		{[]string{"--map", "m.json", "--test", "TestLaunch"}, options{Map: "m.json", Test: "TestLaunch"}},
		{[]string{"--map=a.json", "-map", "b.json"}, options{Map: "b.json"}},
		{[]string{"-test", "TestA", "--"}, options{Map: defaultMap, Test: "TestA"}},
	}
	for _, c := range consumer {
		rc, _, errs, rec := runFake(c.args, nil)
		if rc != 0 || rec.calls != 1 {
			t.Errorf("%q: exit %d calls %d (stderr %q)", c.args, rc, rec.calls, errs)
			continue
		}
		if !reflect.DeepEqual(rec.opts, c.want) {
			t.Errorf("%q: gate got %+v, want %+v", c.args, rec.opts, c.want)
		}
	}

	// Every path value reaches the gate byte-identical through every spelling.
	for _, form := range optionForms {
		for _, pv := range pathValues {
			rc, _, errs, rec := runFake(form.Args("map", pv.Value), nil)
			if rc != 0 || rec.calls != 1 || rec.opts.Map != pv.Value {
				t.Errorf("--map %s/%s: exit %d map %q (stderr %q)", form.Name, pv.Name, rc, rec.opts.Map, errs)
			}
		}
	}

	// The real gate through the command line keeps its failure exit and message: an
	// absent or empty map is exit 1 with "mutate: " on stderr, before any copy.
	empty := filepath.Join(t.TempDir(), "empty.json")
	if err := os.WriteFile(empty, []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-map", filepath.Join(t.TempDir(), "absent.json")},
		{"--map=" + empty},
	} {
		var out, errb bytes.Buffer
		rc := runCLI(args, &out, &errb, cliEnv{lookupEnv: os.LookupEnv, gate: gateMain})
		if rc != 1 || !strings.HasPrefix(errb.String(), "mutate: ") {
			t.Errorf("%q: exit %d stderr %q, want 1 and the gate's message", args, rc, errb.String())
		}
	}

	// Unknown and malformed input, and any positional, exits 2 before the gate (so before
	// any copy or test run) and before any environment read.
	refused := []struct {
		args []string
		say  string
	}{
		{[]string{"--bogus"}, "unknown flag: --bogus"},
		{[]string{"-bogus"}, "unknown shorthand flag"},
		{[]string{"-map"}, "needs an argument"},
		{[]string{"TestLaunch"}, `unknown command "TestLaunch"`},
		{[]string{"-map", "m.json", "--", "extra"}, `unknown command "extra"`},
		{[]string{"-v"}, "unknown shorthand flag: 'v'"},
		{[]string{"version"}, `unknown command "version"`},
		{[]string{"__complete", "--map", ""}, "unknown command"},
		{[]string{"__completeNoDesc", "x"}, "unknown command"},
		{[]string{"completion", "bash"}, "unknown command"},
	}
	for _, c := range refused {
		rc, _, errs, rec := runFake(c.args, map[string]string{"MUTATE_MAP": "m.json"})
		if rc != 2 {
			t.Errorf("%q: exit %d, want 2 (stderr %q)", c.args, rc, errs)
		}
		if rec.calls != 0 || len(rec.lookups) != 0 {
			t.Errorf("%q: effects on refused input: calls=%d env reads=%v", c.args, rec.calls, rec.lookups)
		}
		if !strings.Contains(errs, c.say) || !strings.Contains(errs, "Run 'mutate --help' for usage.") {
			t.Errorf("%q: stderr %q does not say %q with the help pointer", c.args, errs, c.say)
		}
	}
}
