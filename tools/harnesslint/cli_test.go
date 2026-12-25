package main

// Owner tests for harnesslint's command line (desktools-v2/49, cli-contract.md §4).
// harnesslint is a standalone module and cannot import the desk module, so the contract's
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

// run drives the full command line with the process streams, so the exit-code tests
// exercise the Cobra tree too.
func run(args []string) int { return runCLI(args, os.Stdout, os.Stderr, prodEnv()) }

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
	// Go-flag spellings: harnesslint's parser was Go's flag package, so they stay accepted.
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

var modes = []string{"bodies", "bindings"}

// helpForms are the contract's help forms for a root with verbs, plus the Go-flag
// spelling.
func helpForms() [][]string {
	f := [][]string{{"-h"}, {"--help"}, {"help"}, {"-help"}}
	for _, m := range modes {
		f = append(f, []string{"help", m}, []string{m, "--help"}, []string{m, "-h"}, []string{m, "-help"})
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

// cliRec counts every effect one invocation reaches: lint calls, environment reads, and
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
		lint: func(o options, _, _ io.Writer) int {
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
		vocab := filepath.Join(t.TempDir(), "README.md")
		if mc.Name != "absent" {
			if err := os.WriteFile(vocab, []byte(mc.Content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		env := map[string]string{"HARNESSLINT_VOCAB": vocab}
		var cases [][]string
		for _, f := range helpForms() {
			cases = append(cases, f)
			if f[0] != "help" {
				// The vocabulary-naming flag sits beside help; help reads no file.
				cases = append(cases, append([]string{"--vocab=" + vocab}, f...))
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
			} else if !strings.Contains(out, "harnesslint") || !strings.Contains(out, "--vocab") {
				t.Errorf("%s: help does not show the usage:\n%s", name, out)
			}
		}
	}

	// The production lint too: help beside a vocabulary that does not exist exits 0,
	// where the lint itself would report could-not-check and exit 2.
	missing := filepath.Join(t.TempDir(), "absent.md")
	for _, m := range modes {
		var out, errb bytes.Buffer
		if rc := runCLI([]string{"--vocab", missing, m, "--help", "x"}, &out, &errb, prodEnv()); rc != 0 || errb.Len() != 0 {
			t.Errorf("production %s --help: exit %d (stderr %q)", m, rc, errb.String())
		}
		if strings.Contains(out.String(), "could-not-check: ") || strings.Contains(out.String(), "checked-clean:") {
			t.Errorf("production %s --help ran the lint:\n%s", m, out.String())
		}
	}
}

// --- TestCLIConfigFlow -----------------------------------------------------------------

// regression: #2111
func TestCLIConfigFlow(t *testing.T) {
	// --vocab is declared from a flag and a default only. harnesslint has no
	// configuration file and reads no environment: row.Config has no input channel, and
	// row.Env is set under a name the key does NOT declare, which must never be read.
	const undeclared = "HARNESSLINT_VOCAB"
	for _, m := range modes {
		for _, row := range precedence {
			env := map[string]string{}
			want, wantSrc := defaultReadmePath, "default"
			if row.Env != nil {
				env[undeclared] = *row.Env
			}
			args := []string{}
			if row.Flag != nil {
				args = append(args, "--vocab="+*row.Flag)
				want, wantSrc = *row.Flag, "flag"
			}
			args = append(args, m, "dir")
			name := m + " " + row.Name
			rc, _, errs, rec := runFake(args, env)
			if rc != 0 || rec.calls != 1 {
				t.Errorf("%s: exit %d calls %d (stderr %q)", name, rc, rec.calls, errs)
				continue
			}
			if rec.opts.Vocab != want {
				t.Errorf("%s: lint got vocab %q, want %q", name, rec.opts.Vocab, want)
			}
			if got := rec.values.source("vocab").String(); got != wantSrc {
				t.Errorf("%s: source %s, want %s", name, got, wantSrc)
			}
			if len(rec.lookups) != 0 {
				t.Errorf("%s: environment reads %v, want none", name, rec.lookups)
			}
		}
	}

	// Explicit-empty is the flag's and reaches the real lint, which cannot read it and
	// reports could-not-check exactly as the old parser's lint did.
	var out, errb bytes.Buffer
	rc := runCLI([]string{"--vocab=", "bodies", filepath.Join("testdata", "skills")}, &out, &errb, prodEnv())
	if rc != exitCannot || !strings.HasPrefix(errb.String(), "could-not-check: ") {
		t.Errorf("--vocab= : exit %d stderr %q, want 2 and could-not-check", rc, errb.String())
	}
}

// --- TestCLILegacyForms ----------------------------------------------------------------

// regression: #2111
func TestCLILegacyForms(t *testing.T) {
	// Every form the consumers write (the CI harnesslint job and its patch: `go run .
	// --vocab README bodies DIR` and `… bindings DIR`; the docs' bare `harnesslint
	// bodies DIR`), plus the Go flag package's spellings, a repeated scalar (last wins),
	// --vocab after the mode, and "--" ending the options before the directory.
	const readme = "../../docs/streams/harness-portability/README.md"
	consumer := []struct {
		args []string
		want options
	}{
		{[]string{"--vocab", readme, "bodies", "../../plugins/assay/skills"}, options{Mode: "bodies", Dir: "../../plugins/assay/skills", Vocab: readme}},
		{[]string{"--vocab", readme, "bindings", "../../plugins/assay/references"}, options{Mode: "bindings", Dir: "../../plugins/assay/references", Vocab: readme}},
		{[]string{"bodies", "plugins/assay/skills"}, options{Mode: "bodies", Dir: "plugins/assay/skills", Vocab: defaultReadmePath}},
		{[]string{"bindings", "plugins/assay/references"}, options{Mode: "bindings", Dir: "plugins/assay/references", Vocab: defaultReadmePath}},
		{[]string{"-vocab", "v.md", "bodies", "d"}, options{Mode: "bodies", Dir: "d", Vocab: "v.md"}},
		{[]string{"-vocab=v.md", "bindings", "d"}, options{Mode: "bindings", Dir: "d", Vocab: "v.md"}},
		{[]string{"--vocab=a", "-vocab", "b", "bodies", "d"}, options{Mode: "bodies", Dir: "d", Vocab: "b"}},
		{[]string{"bodies", "--vocab", "v.md", "d"}, options{Mode: "bodies", Dir: "d", Vocab: "v.md"}},
		{[]string{"bodies", "--", "-d"}, options{Mode: "bodies", Dir: "-d", Vocab: defaultReadmePath}},
	}
	for _, c := range consumer {
		rc, _, errs, rec := runFake(c.args, nil)
		if rc != 0 || rec.calls != 1 {
			t.Errorf("%q: exit %d calls %d (stderr %q)", c.args, rc, rec.calls, errs)
			continue
		}
		if !reflect.DeepEqual(rec.opts, c.want) {
			t.Errorf("%q: lint got %+v, want %+v", c.args, rec.opts, c.want)
		}
	}

	// Every path value reaches the lint byte-identical through every spelling, both as
	// --vocab and as the mode's directory.
	for _, form := range optionForms {
		for _, pv := range pathValues {
			args := append(form.Args("vocab", pv.Value), "bodies", "--", pv.Value)
			rc, _, errs, rec := runFake(args, nil)
			if rc != 0 || rec.calls != 1 {
				t.Errorf("--vocab %s/%s: exit %d (stderr %q)", form.Name, pv.Name, rc, errs)
				continue
			}
			if rec.opts.Vocab != pv.Value || rec.opts.Dir != pv.Value {
				t.Errorf("%s/%s: got vocab %q dir %q, want %q", form.Name, pv.Name, rec.opts.Vocab, rec.opts.Dir, pv.Value)
			}
		}
	}

	// The real lint keeps its three-state exits and its output streams.
	vocab := filepath.Join("testdata", "vocab.md")
	for _, c := range []struct {
		args     []string
		wantExit int
		wantOut  string
		wantErr  string
	}{
		{[]string{"-vocab", vocab, "bodies", filepath.Join("testdata", "skills")}, exitClean, "checked-clean: bodies — no violations\n", ""},
		{[]string{"--vocab", vocab, "bindings", filepath.Join("testdata", "refs")}, exitClean, "checked-clean: bindings — no violations\n", ""},
		{[]string{"--vocab", filepath.Join("testdata", "vocab-nomarker.md"), "bodies", filepath.Join("testdata", "skills")}, exitCannot, "", "could-not-check: "},
	} {
		var out, errb bytes.Buffer
		rc := runCLI(c.args, &out, &errb, prodEnv())
		if rc != c.wantExit || out.String() != c.wantOut || !strings.HasPrefix(errb.String(), c.wantErr) {
			t.Errorf("%q: exit %d stdout %q stderr %q, want %d %q %q…", c.args, rc, out.String(), errb.String(), c.wantExit, c.wantOut, c.wantErr)
		}
	}

	// Unknown and malformed input, a missing or unknown mode and a wrong positional count
	// exit 2 before the lint runs or the environment is read.
	refused := []struct {
		args []string
		say  string
	}{
		{[]string{}, "a mode is required"},
		{[]string{"--vocab", "v.md"}, "a mode is required"},
		{[]string{"sideways", "x"}, `unknown command "sideways"`},
		{[]string{"bodies"}, "accepts 1 arg(s), received 0"},
		{[]string{"bindings", "a", "b"}, "accepts 1 arg(s), received 2"},
		{[]string{"--bogus", "bodies", "d"}, "unknown flag: --bogus"},
		{[]string{"bodies", "-bogus", "d"}, "unknown shorthand flag"},
		{[]string{"bodies", "d", "--vocab"}, "needs an argument"},
		{[]string{"-v"}, "unknown shorthand flag: 'v'"},
		{[]string{"version"}, `unknown command "version"`},
		{[]string{"bodies", "--version", "d"}, "unknown flag: --version"},
		{[]string{"__complete", "bodies", ""}, "unknown command"},
		{[]string{"__completeNoDesc", "x"}, "unknown command"},
		{[]string{"completion", "bash"}, "unknown command"},
	}
	for _, c := range refused {
		rc, _, errs, rec := runFake(c.args, map[string]string{"HARNESSLINT_VOCAB": "."})
		if rc != 2 {
			t.Errorf("%q: exit %d, want 2 (stderr %q)", c.args, rc, errs)
		}
		if rec.calls != 0 || len(rec.lookups) != 0 {
			t.Errorf("%q: effects on refused input: calls=%d env reads=%v", c.args, rec.calls, rec.lookups)
		}
		if !strings.Contains(errs, c.say) || !strings.Contains(errs, "Run 'harnesslint --help' for usage.") {
			t.Errorf("%q: stderr %q does not say %q with the help pointer", c.args, errs, c.say)
		}
	}
}
