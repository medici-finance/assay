package main

// Owner tests for toolvalidation's command line (desktools-v2/49, cli-contract.md §4).
// toolvalidation is a standalone module and cannot import the desk module, so the
// contract's fixture cases (tools/desk/internal/clicontract/fixtures.go) are copied here.
// Two Windows values are respelled with the same shape (see pathValues), so this public
// file names no user profile or network host.

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// run drives the full command line, so the pack tests exercise the Cobra tree too.
func run(args []string, stdout, stderr io.Writer) int {
	return runCLI(args, stdout, stderr, prodEnv())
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
	// Go-flag spellings: toolvalidation's parser was Go's flag package, and the release
	// workflow writes them, so they stay accepted.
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

var keys = []string{"root", "reports", "tag", "out", "date"}

// --- harness ---------------------------------------------------------------------------

// cliRec counts every effect one invocation reaches: handler calls, environment reads,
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
		pack: func(o options, _, _ io.Writer) int {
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

func field(o options, key string) string {
	return map[string]string{"root": o.Root, "reports": o.Reports, "tag": o.Tag, "out": o.Out, "date": o.Date}[key]
}

// --- TestCLIHelpOffline ----------------------------------------------------------------

// regression: #2111
func TestCLIHelpOffline(t *testing.T) {
	for _, mc := range malformedConfigs {
		// A reports dir whose only report is the malformed content (or absent), and an
		// out dir that must stay empty: help reads neither and writes nothing.
		reports := t.TempDir()
		if mc.Name != "absent" {
			if err := os.WriteFile(filepath.Join(reports, "bodycheck.report"), []byte(mc.Content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		out := filepath.Join(t.TempDir(), "out")
		env := map[string]string{"TOOLVALIDATION_REPORTS": reports}
		var cases [][]string
		for _, f := range helpForms {
			cases = append(cases, f)
			if f[0] != "help" {
				cases = append(cases, append(append([]string{}, f...), "-reports", reports, "-tag", "v0.0.0", "-out", out))
			}
		}
		for _, args := range append(cases, versionForms...) {
			rc, stdout, errs, rec := runFake(args, env)
			name := mc.Name + " " + strings.Join(args, " ")
			if rc != 0 {
				t.Errorf("%s: exit %d, want 0 (stderr %q)", name, rc, errs)
			}
			if rec.calls != 0 || len(rec.lookups) != 0 || rec.values != nil {
				t.Errorf("%s: effects before help/version: calls=%d env reads=%v resolved=%v",
					name, rec.calls, rec.lookups, rec.values != nil)
			}
			if stdout == "" || errs != "" {
				t.Errorf("%s: want output on stdout only, got stdout %q stderr %q", name, stdout, errs)
			}
			if args[0] == "--version" || args[0] == "-version" {
				if stdout != toolVersion()+"\n" {
					t.Errorf("%s: version printed %q, want the bare version", name, stdout)
				}
			} else if !strings.Contains(stdout, "toolvalidation --reports DIR --tag TAG --out DIR") {
				t.Errorf("%s: help does not show the usage line:\n%s", name, stdout)
			}
		}
	}

	// The production handler too: help beside a full set of flags writes no pack, where
	// the handler itself would write both formats and exit 3.
	out := filepath.Join(t.TempDir(), "out")
	var so, se bytes.Buffer
	if rc := run([]string{"-root", t.TempDir(), "-reports", t.TempDir(), "-tag", "v0.0.0", "-out", out, "--help"}, &so, &se); rc != 0 || se.Len() != 0 {
		t.Errorf("production --help: exit %d (stderr %q)", rc, se.String())
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("production --help created the out dir (stat err %v)", err)
	}
}

// --- TestCLIConfigFlow -----------------------------------------------------------------

// regression: #2111
func TestCLIConfigFlow(t *testing.T) {
	// Every setting is declared from a flag and a default only. toolvalidation has no
	// configuration file and reads no environment: row.Config has no input channel, and
	// row.Env is set under names the keys do NOT declare, which must never be read.
	defaults := map[string]string{"root": ".", "reports": "", "tag": "", "out": "", "date": ""}
	for _, key := range keys {
		for _, row := range precedence {
			env := map[string]string{}
			want, wantSrc := defaults[key], "default"
			if row.Env != nil {
				for _, k := range keys {
					env["TOOLVALIDATION_"+strings.ToUpper(k)] = *row.Env
				}
			}
			args := []string{}
			if row.Flag != nil {
				args = append(args, "--"+key+"="+*row.Flag)
				want, wantSrc = *row.Flag, "flag"
			}
			name := key + " " + row.Name
			rc, _, errs, rec := runFake(args, env)
			if rc != 0 || rec.calls != 1 {
				t.Errorf("%s: exit %d calls %d (stderr %q)", name, rc, rec.calls, errs)
				continue
			}
			if got := field(rec.opts, key); got != want {
				t.Errorf("%s: handler got %q, want %q", name, got, want)
			}
			if got := rec.values.source(key).String(); got != wantSrc {
				t.Errorf("%s: source %s, want %s", name, got, wantSrc)
			}
			if len(rec.lookups) != 0 {
				t.Errorf("%s: environment reads %v, want none", name, rec.lookups)
			}
		}
	}

	// Explicit-empty is the flag's and reaches the real handler, which refuses a
	// required flag left empty exactly as the old parser's check did.
	for _, key := range []string{"reports", "tag", "out"} {
		args := []string{"-reports", "r", "-tag", "t", "-out", "o", "-" + key + "="}
		var so, se bytes.Buffer
		rc := run(args, &so, &se)
		if rc != 1 || se.String() != "toolvalidation: -reports, -tag and -out are all required\n" {
			t.Errorf("-%s= : exit %d stderr %q, want 1 and the required-flags refusal", key, rc, se.String())
		}
	}
}

// --- TestCLILegacyForms ----------------------------------------------------------------

// regression: #2111
func TestCLILegacyForms(t *testing.T) {
	// Every form the consumers write (the release workflow and its staged copy build the
	// binary and pass `-root DIR -reports DIR -tag TAG -out DIR`; the tests add -date),
	// plus the long spellings, a repeated scalar (last wins) and "--" termination with
	// no positional after it.
	consumer := []struct {
		args []string
		want options
	}{
		{[]string{"-root", "/w", "-reports", "/t/tv-reports", "-tag", "v1.2.3", "-out", "/w"},
			options{Root: "/w", Reports: "/t/tv-reports", Tag: "v1.2.3", Out: "/w"}},
		{[]string{"-root", "r", "-reports", "p", "-tag", "v0.0.0-test", "-out", "o", "-date", "2026-09-01"},
			options{Root: "r", Reports: "p", Tag: "v0.0.0-test", Out: "o", Date: "2026-09-01"}},
		{[]string{"--reports=p", "--tag", "t", "--out", "o"}, options{Root: ".", Reports: "p", Tag: "t", Out: "o"}},
		{[]string{"-reports=p", "-tag=t", "-out=o", "-date=2026-01-02"}, options{Root: ".", Reports: "p", Tag: "t", Out: "o", Date: "2026-01-02"}},
		{[]string{"-tag", "a", "--tag=b", "-reports", "p", "-out", "o"}, options{Root: ".", Reports: "p", Tag: "b", Out: "o"}},
		{[]string{"-reports", "p", "-tag", "t", "-out", "o", "--"}, options{Root: ".", Reports: "p", Tag: "t", Out: "o"}},
	}
	for _, c := range consumer {
		rc, _, errs, rec := runFake(c.args, nil)
		if rc != 0 || rec.calls != 1 {
			t.Errorf("%q: exit %d calls %d (stderr %q)", c.args, rc, rec.calls, errs)
			continue
		}
		if !reflect.DeepEqual(rec.opts, c.want) {
			t.Errorf("%q: handler got %+v, want %+v", c.args, rec.opts, c.want)
		}
	}

	// Every path value reaches the handler byte-identical through every spelling.
	for _, form := range optionForms {
		for _, pv := range pathValues {
			for _, key := range []string{"root", "reports", "out"} {
				rc, _, errs, rec := runFake(form.Args(key, pv.Value), nil)
				if rc != 0 || rec.calls != 1 {
					t.Errorf("--%s %s/%s: exit %d (stderr %q)", key, form.Name, pv.Name, rc, errs)
					continue
				}
				if got := field(rec.opts, key); got != pv.Value {
					t.Errorf("--%s %s/%s: got %q, want %q", key, form.Name, pv.Name, got, pv.Value)
				}
			}
		}
	}

	// The real handler keeps its exits and messages: a missing required flag and a bad
	// -date are 1; an empty reports dir is an INCOMPLETE pack, 3.
	repo := t.TempDir()
	for _, c := range []struct {
		name string
		args []string
		exit int
		say  string
	}{
		{"none", nil, 1, "toolvalidation: -reports, -tag and -out are all required\n"},
		{"bad-date", []string{"-reports", "r", "-tag", "t", "-out", "o", "-date", "Sept"}, 1, `toolvalidation: invalid -date "Sept"`},
		{"incomplete", []string{"-root", repo, "-reports", t.TempDir(), "-tag", "v0.0.0", "-out", t.TempDir(), "-date", "2026-09-01"}, 3, ""},
	} {
		var so, se bytes.Buffer
		rc := run(c.args, &so, &se)
		if rc != c.exit || !strings.HasPrefix(se.String(), c.say) {
			t.Errorf("%s: exit %d stderr %q, want %d and %q", c.name, rc, se.String(), c.exit, c.say)
		}
	}

	// Unknown and malformed input and any positional exit 2, the contract's usage code,
	// before the handler runs or the environment is read.
	refused := []struct {
		args []string
		say  string
	}{
		{[]string{"--bogus"}, "unknown flag: --bogus"},
		{[]string{"-bogus"}, "unknown shorthand flag"},
		{[]string{"-tag"}, "needs an argument"},
		{[]string{"extra"}, `unknown command "extra"`},
		{[]string{"-tag", "t", "--", "extra"}, `unknown command "extra"`},
		{[]string{"-v"}, "unknown shorthand flag: 'v'"},
		{[]string{"version"}, `unknown command "version"`},
		{[]string{"__complete", "-tag", ""}, "unknown command"},
		{[]string{"__completeNoDesc", "x"}, "unknown command"},
		{[]string{"completion", "bash"}, "unknown command"},
	}
	for _, c := range refused {
		rc, _, errs, rec := runFake(c.args, map[string]string{"TOOLVALIDATION_TAG": "t"})
		if rc != exitUsage {
			t.Errorf("%q: exit %d, want 2 (stderr %q)", c.args, rc, errs)
		}
		if rec.calls != 0 || len(rec.lookups) != 0 {
			t.Errorf("%q: effects on refused input: calls=%d env reads=%v", c.args, rec.calls, rec.lookups)
		}
		if !strings.Contains(errs, c.say) || !strings.Contains(errs, "Run 'toolvalidation --help' for usage.") {
			t.Errorf("%q: stderr %q does not say %q with the help pointer", c.args, errs, c.say)
		}
	}
}
