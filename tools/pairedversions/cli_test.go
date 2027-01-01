package main

// Owner tests for pairedversions' command line (desktools-v2/49, cli-contract.md §4).
// pairedversions is a standalone module and cannot import the desk module, so the
// contract's fixture cases (tools/desk/internal/clicontract/fixtures.go) are copied here.
// Two Windows values are respelled with the same shape (see cliPathValues), so this public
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

// runReal drives the full command line with the production handlers.
func runReal(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	rc := runCLI(args, &out, &errb, prodEnv())
	return rc, out.String(), errb.String()
}

// --- fixture cases copied from tools/desk/internal/clicontract/fixtures.go -------------

func cliOpt(s string) *string { return &s }

var cliPathValues = []struct{ Name, Value string }{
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

var cliOptionForms = []struct {
	Name string
	Args func(flag, value string) []string
}{
	{"long-equals", func(f, v string) []string { return []string{"--" + f + "=" + v} }},
	{"long-space", func(f, v string) []string { return []string{"--" + f, v} }},
	// Go-flag spellings: pairedversions' parser was Go's flag package, so they stay
	// accepted.
	{"go-equals", func(f, v string) []string { return []string{"-" + f + "=" + v} }},
	{"go-space", func(f, v string) []string { return []string{"-" + f, v} }},
}

type cliPrecedenceCase struct {
	Name              string
	Flag, Env, Config *string
}

// cliPrecedence is the contract's matrix for order flag > env > config > default. Its
// expected values are recomputed below from the sources the key declares.
var cliPrecedence = []cliPrecedenceCase{
	{Name: "nothing-set"},
	{Name: "config-only", Config: cliOpt("cfg")},
	{Name: "env-over-config", Env: cliOpt("env"), Config: cliOpt("cfg")},
	{Name: "flag-over-all", Flag: cliOpt("flg"), Env: cliOpt("env"), Config: cliOpt("cfg")},
	{Name: "empty-config-beats-default", Config: cliOpt("")},
	{Name: "empty-env-beats-config", Env: cliOpt(""), Config: cliOpt("cfg")},
	{Name: "empty-flag-beats-env", Flag: cliOpt(""), Env: cliOpt("env")},
	{Name: "unset-env-falls-through", Config: cliOpt("cfg")},
}

var cliMalformedConfigs = []struct{ Name, Content string }{
	{"absent", ""},
	{"not-key-value", "this is not a config\x00\n"},
	{"unterminated-quote", "KEY=\"open\n"},
}

// cliCommands are the verbs and the string settings each declares.
var cliCommands = []struct {
	verb string
	keys []string
}{
	{"", []string{"root"}},
	{"stamp-candidate", []string{"root", "record", "checksums"}},
	{"offline", []string{"root"}},
}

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

func optField(o options, key string) string {
	return map[string]string{"root": o.Root, "record": o.Record, "checksums": o.Checksums}[key]
}

func withVerb(verb string, args ...string) []string {
	if verb == "" {
		return args
	}
	return append([]string{verb}, args...)
}

// --- TestCLIHelpOffline ----------------------------------------------------------------

// regression: #2111
func TestCLIHelpOffline(t *testing.T) {
	for _, mc := range cliMalformedConfigs {
		// A root whose manifests are the malformed content (or absent): help reads neither,
		// and resolves nothing.
		root := t.TempDir()
		if mc.Name != "absent" {
			for _, rel := range []string{manifestPath, pluginJSONPath} {
				p := filepath.Join(root, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(mc.Content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
		env := map[string]string{"PAIREDVERSIONS_ROOT": root, "GH_TOKEN": "x"}
		var cases [][]string
		for _, h := range [][]string{{"-h"}, {"--help"}, {"-help"}} {
			cases = append(cases, h, append(append([]string{}, h...), "-root", root))
			for _, verb := range []string{"stamp-candidate", "offline"} {
				cases = append(cases, withVerb(verb, h...), withVerb(verb, append([]string{"-root", root}, h...)...))
			}
		}
		cases = append(cases, []string{"help"}, []string{"help", "stamp-candidate"}, []string{"help", "offline"},
			[]string{"stamp-candidate", "--record", "r", "--checksums", "c", "--help"})
		for _, args := range append(cases, []string{"--version"}, []string{"-version"}) {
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
			} else if !strings.Contains(stdout, "pairedversions") || !strings.Contains(stdout, "--root") {
				t.Errorf("%s: help does not show the usage line:\n%s", name, stdout)
			}
		}
	}

	// The production handlers too: help beside a stamp writes no file, and help beside the
	// online check never reaches the network (the API URL points nowhere reachable).
	root := t.TempDir()
	t.Setenv("GITHUB_API_URL", "http://127.0.0.1:1")
	for _, args := range [][]string{
		{"--root", root, "--help"},
		{"offline", "--root", root, "-h"},
		{"stamp-candidate", "--root", root, "--record", "r", "--checksums", "c", "--help"},
	} {
		rc, so, se := runReal(args...)
		if rc != 0 || se != "" || strings.Contains(so, "FAIL") {
			t.Errorf("production %q: exit %d stdout %q stderr %q", args, rc, so, se)
		}
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Errorf("production help wrote into the root: %v %v", entries, err)
	}
}

// --- TestCLIConfigFlow -----------------------------------------------------------------

// regression: #2111
func TestCLIConfigFlow(t *testing.T) {
	// Every setting is declared from a flag and a default only. pairedversions has no
	// configuration file and its command line reads no environment: row.Config has no input
	// channel, and row.Env is set under names the keys do NOT declare, which must never be
	// read.
	defaults := map[string]string{"root": ".", "record": "", "checksums": ""}
	for _, c := range cliCommands {
		for _, key := range c.keys {
			for _, row := range cliPrecedence {
				env := map[string]string{}
				want, wantSrc := defaults[key], "default"
				if row.Env != nil {
					for _, k := range []string{"ROOT", "RECORD", "CHECKSUMS", "PATHS"} {
						env["PAIREDVERSIONS_"+k] = *row.Env
					}
				}
				args := withVerb(c.verb)
				if row.Flag != nil {
					args = append(args, "--"+key+"="+*row.Flag)
					want, wantSrc = *row.Flag, "flag"
				}
				name := c.verb + " " + key + " " + row.Name
				rc, _, errs, rec := runFake(args, env)
				if rc != 0 || rec.calls != 1 {
					t.Errorf("%s: exit %d calls %d (stderr %q)", name, rc, rec.calls, errs)
					continue
				}
				if rec.opts.Verb != c.verb {
					t.Errorf("%s: dispatched to %q", name, rec.opts.Verb)
				}
				if got := optField(rec.opts, key); got != want {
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
	}

	// The boolean --paths: default false, set by the flag in every bool spelling.
	for _, c := range []struct {
		args []string
		want bool
	}{{nil, false}, {[]string{"--paths"}, true}, {[]string{"-paths"}, true}, {[]string{"--paths=false"}, false}, {[]string{"-paths=true"}, true}} {
		rc, _, errs, rec := runFake(withVerb("stamp-candidate", c.args...), map[string]string{"PAIREDVERSIONS_PATHS": "true"})
		if rc != 0 || rec.opts.Paths != c.want || len(rec.lookups) != 0 {
			t.Errorf("stamp-candidate %q: exit %d paths %v env reads %v (stderr %q), want paths %v",
				c.args, rc, rec.opts.Paths, rec.lookups, errs, c.want)
		}
	}

	// Explicit-empty is the flag's and reaches the real handlers, which refuse it exactly as
	// the old parsers did: the adapter's empty --root, a stamp's empty --record, and the
	// online check's empty --root (not a directory).
	for _, c := range []struct {
		args []string
		exit int
		say  string
	}{
		{[]string{"offline", "--root="}, 2, "FAIL --root needs a directory\n"},
		{[]string{"stamp-candidate", "--record=", "--checksums", "c"}, 2, "stamp-candidate: --record and --checksums are required\n"},
		{[]string{"--root="}, 2, "pairedversions: --root \"\" is not a directory\n"},
	} {
		rc, _, se := runReal(c.args...)
		if rc != c.exit || se != c.say {
			t.Errorf("%q: exit %d stderr %q, want %d and %q", c.args, rc, se, c.exit, c.say)
		}
	}
}

// --- TestCLILegacyForms ----------------------------------------------------------------

// regression: #2111
func TestCLILegacyForms(t *testing.T) {
	// Every form the consumers write: the Makefile and the plugin-drift workflow run
	// `go run . --root ../..`; the release roll runs `stamp-candidate --root DIR --record F
	// --checksums F` and `stamp-candidate --paths`; check-paired-versions.sh runs `offline
	// --root REPO` followed by the caller's own `--root DIR` (last wins). Plus the Go-flag
	// spellings, a repeated scalar and "--" termination with no positional after it.
	consumer := []struct {
		args []string
		want options
	}{
		{[]string{"--root", "../.."}, options{Root: "../.."}},
		{[]string{"-root", "../.."}, options{Root: "../.."}},
		{[]string{"-root=../..", "--"}, options{Root: "../.."}},
		{[]string{"stamp-candidate", "--root", "d", "--record", "release-images.json", "--checksums", "checksums.txt"},
			options{Verb: "stamp-candidate", Root: "d", Record: "release-images.json", Checksums: "checksums.txt"}},
		{[]string{"stamp-candidate", "-record", "r", "-checksums=c"},
			options{Verb: "stamp-candidate", Root: ".", Record: "r", Checksums: "c"}},
		{[]string{"stamp-candidate", "--paths"}, options{Verb: "stamp-candidate", Root: ".", Paths: true}},
		{[]string{"stamp-candidate", "-paths"}, options{Verb: "stamp-candidate", Root: ".", Paths: true}},
		{[]string{"offline", "--root", "/repo"}, options{Verb: "offline", Root: "/repo"}},
		{[]string{"offline", "--root", "/repo", "--root", "/other"}, options{Verb: "offline", Root: "/other"}},
		{[]string{"offline", "--root", "/repo", "-root=/other", "--"}, options{Verb: "offline", Root: "/other"}},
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
	for _, form := range cliOptionForms {
		for _, pv := range cliPathValues {
			for _, c := range cliCommands {
				for _, key := range c.keys {
					rc, _, errs, rec := runFake(withVerb(c.verb, form.Args(key, pv.Value)...), nil)
					if rc != 0 || rec.calls != 1 {
						t.Errorf("%s --%s %s/%s: exit %d (stderr %q)", c.verb, key, form.Name, pv.Name, rc, errs)
						continue
					}
					if got := optField(rec.opts, key); got != pv.Value {
						t.Errorf("%s --%s %s/%s: got %q, want %q", c.verb, key, form.Name, pv.Name, got, pv.Value)
					}
				}
			}
		}
	}

	// The real handlers keep their exits and messages, all offline: a root that is not a
	// directory is 2; --paths lists the stamp's files; a missing record is 1.
	notDir := filepath.Join(t.TempDir(), "absent")
	t.Setenv("GITHUB_API_URL", "http://127.0.0.1:1")
	if rc, _, se := runReal("-root", notDir); rc != 2 || se != "pairedversions: --root \""+notDir+"\" is not a directory\n" {
		t.Errorf("not-a-dir root: exit %d stderr %q", rc, se)
	}
	if rc, so, se := runReal("stamp-candidate", "-paths"); rc != 0 || se != "" || so != strings.Join(candidatePaths(), "\n")+"\n" {
		t.Errorf("stamp-candidate -paths: exit %d stdout %q stderr %q", rc, so, se)
	}
	if rc, _, se := runReal("stamp-candidate", "-root", "../..", "-record", notDir, "-checksums", notDir); rc != 1 || !strings.HasPrefix(se, "stamp-candidate: ") {
		t.Errorf("stamp-candidate missing record: exit %d stderr %q", rc, se)
	}

	// Unknown and malformed input and any positional exit 2, the contract's usage code,
	// before the handler runs or the environment is read.
	refused := []struct {
		args []string
		say  string
	}{
		{[]string{"--bogus"}, "unknown flag: --bogus"},
		{[]string{"-bogus"}, "unknown shorthand flag"},
		{[]string{"-root"}, "needs an argument"},
		{[]string{"extra"}, `unknown command "extra"`},
		{[]string{"-root", "r", "--", "extra"}, `unknown command "extra"`},
		{[]string{"stamp-candidate", "extra"}, `unknown command "extra"`},
		{[]string{"stamp-candidate", "--record"}, "needs an argument"},
		{[]string{"stamp-candidate", "--paths=maybe"}, "invalid argument"},
		{[]string{"offline", "--bogus"}, "unknown flag: --bogus"},
		{[]string{"offline", "extra"}, `unknown command "extra"`},
		{[]string{"offline", "--root"}, "needs an argument"},
		{[]string{"-v"}, "unknown shorthand flag: 'v'"},
		{[]string{"version"}, `unknown command "version"`},
		{[]string{"__complete", "-root", ""}, "unknown command"},
		{[]string{"__completeNoDesc", "x"}, "unknown command"},
		{[]string{"completion", "bash"}, "unknown command"},
	}
	for _, c := range refused {
		rc, _, errs, rec := runFake(c.args, map[string]string{"PAIREDVERSIONS_ROOT": "r"})
		if rc != exitUsage {
			t.Errorf("%q: exit %d, want 2 (stderr %q)", c.args, rc, errs)
		}
		if rec.calls != 0 || len(rec.lookups) != 0 {
			t.Errorf("%q: effects on refused input: calls=%d env reads=%v", c.args, rec.calls, rec.lookups)
		}
		if !strings.Contains(errs, c.say) || !strings.Contains(errs, "Run 'pairedversions --help' for usage.") {
			t.Errorf("%q: stderr %q does not say %q with the help pointer", c.args, errs, c.say)
		}
	}
}
