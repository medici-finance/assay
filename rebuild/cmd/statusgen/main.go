// Command statusgen checks the streams of a repository and writes its board.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/board"
)

// Set at link time.
var (
	statusgenVersion       = "dev"
	statusgenBuiltAt       = ""
	statusgenHotfixExpires = ""
)

type list []string

func (l *list) String() string     { return strings.Join(*l, ", ") }
func (l *list) Set(v string) error { *l = append(*l, v); return nil }

// args are the parsed command line; set holds the flags that were given.
type args struct {
	roots, budget                                      list
	lint, check, record, writeAndRecord                bool
	json, all, allowEmpty, requireClaims               bool
	changed, scope, diffBase, recordBase               string
	span, overflow, standingAge, flood, staleIssueDays int
	set                                                map[string]bool
}

func parse(argv []string) (*args, error) {
	a := &args{set: map[string]bool{}}
	fs := flag.NewFlagSet("statusgen", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Var(&a.roots, "root", "")
	fs.Var(&a.budget, "budget", "")
	fs.BoolVar(&a.lint, "lint", false, "")
	fs.BoolVar(&a.check, "check", false, "")
	fs.BoolVar(&a.record, "record", false, "")
	fs.BoolVar(&a.writeAndRecord, "write-and-record", false, "")
	fs.BoolVar(&a.json, "json", false, "")
	fs.BoolVar(&a.all, "all", false, "")
	fs.BoolVar(&a.allowEmpty, "allow-empty-root", false, "")
	fs.BoolVar(&a.requireClaims, "require-claims", false, "")
	fs.StringVar(&a.changed, "changed", "", "")
	fs.StringVar(&a.scope, "scope", "", "")
	fs.StringVar(&a.diffBase, "diff-base", "", "")
	fs.StringVar(&a.recordBase, "record-base", "", "")
	fs.IntVar(&a.span, "span", 20, "")
	fs.IntVar(&a.overflow, "overflow-threshold", -1, "")
	fs.IntVar(&a.standingAge, "standing-age-days", 7, "")
	fs.IntVar(&a.flood, "flood-threshold", 7, "")
	fs.IntVar(&a.staleIssueDays, "stale-issue-days", 7, "")
	err := fs.Parse(argv)
	fs.Visit(func(f *flag.Flag) { a.set[f.Name] = true })
	return a, err
}

func gapExit(what ...string) int {
	for _, w := range what {
		fmt.Fprintln(os.Stderr, "statusgen: not rebuilt yet:", w)
	}
	return board.NotRebuilt
}

func fail(code int, format string, a ...any) int {
	fmt.Fprintf(os.Stderr, "statusgen: "+format+"\n", a...)
	return code
}

func main() {
	checkHotfix()
	board.Version = statusgenVersion
	code := 0
	if missing := board.Guard(func() { code = run(os.Args[1:]) }); missing != "" {
		code = gapExit(missing)
	}
	os.Exit(code)
}

func run(argv []string) int {
	if len(argv) == 1 && (argv[0] == "--version" || argv[0] == "version") {
		fmt.Println(board.Version)
		return 0
	}
	if len(argv) > 0 && argv[0] == "migrate" {
		return board.Migrate(argv[1:], os.Stdout, os.Stderr)
	}
	if len(argv) > 0 && !strings.HasPrefix(argv[0], "-") {
		return gapExit("the subcommand " + argv[0])
	}
	a, err := parse(argv)
	if err != nil {
		return gapExit("this command line (" + err.Error() + ")")
	}
	cfg := board.LoadConfig(os.Getenv("GITHUB_ACTIONS") == "true")
	for _, line := range cfg.Lines() {
		fmt.Fprintln(os.Stderr, line)
	}
	if a.lint && len(cfg.Problems) > 0 {
		fmt.Println("LINT: REFUSED configuration; trust-dependent checks could-not-check")
		return fail(5, "configuration REFUSED; trust-dependent checks could-not-check")
	}
	seen := map[string]bool{}
	for _, r := range a.roots {
		if seen[r] {
			return fail(2, "--root %q given twice — each root must be distinct", r)
		}
		seen[r] = true
	}
	if len(a.roots) == 0 {
		a.roots = list{"."}
	}
	return a.checkRoots(cfg)
}

func (a *args) checkRoots(cfg *board.Config) int {
	switch {
	case a.recordBase != "" && (!a.lint || a.diffBase != ""):
		return fail(2, "--record-base is set by --diff-base on its inner --lint runs; it does not combine with --diff-base or another mode")
	case a.all && !a.lint:
		return fail(2, "--all is only valid with --lint")
	case a.lint && a.json && (len(a.roots) > 1 || a.diffBase != ""):
		return fail(2, "--lint --json reports one root's findings; it does not combine with --diff-base or multiple roots")
	}
	for _, spec := range a.budget {
		if _, _, err := board.ParseBudget(spec); err != nil {
			return fail(2, "%v", err)
		}
	}
	mode := "write"
	switch {
	case a.lint:
		mode = "lint"
	case a.check:
		mode = "check"
	case a.record:
		mode = "record"
	case a.writeAndRecord:
		mode = "write-and-record"
	}
	if !slices.Contains([]string{"", "example-app", "example-service", "assay", "platform"}, a.scope) {
		return fail(2, "--scope %q is not a known product (example-app|example-service|assay|platform)", a.scope)
	}
	var changed []string
	if a.changed != "" {
		raw, err := os.ReadFile(a.changed)
		if err != nil {
			return fail(2, "--changed: %v", err)
		}
		for line := range strings.SplitSeq(string(raw), "\n") {
			if p := strings.TrimSpace(line); p != "" {
				changed = append(changed, p)
			}
		}
	}
	if a.diffBase != "" && mode != "lint" {
		return fail(2, "--diff-base is only valid with --lint")
	}
	if code, why := board.CheckReadable(a.roots); code != 0 {
		return fail(code, "reader capabilities: %s", why)
	}
	if a.diffBase != "" {
		d := board.DiffLint{Config: cfg, Base: a.diffBase, All: a.all}
		if a.all {
			d.Pass = append(d.Pass, "--all")
		}
		for _, b := range a.budget {
			d.Pass = append(d.Pass, "--budget", b)
		}
		if a.changed != "" {
			d.Pass = append(d.Pass, "--changed", a.changed)
		}
		if a.scope != "" {
			d.Pass = append(d.Pass, "--scope", a.scope)
		}
		return d.Run(a.roots)
	}
	for _, n := range []*int{&a.standingAge, &a.flood, &a.staleIssueDays} {
		if *n < 0 {
			*n = 7
		}
	}
	if a.span <= 0 {
		a.span = 20
	}
	if a.overflow < 0 {
		a.overflow = a.span
	}
	opts := board.Options{Mode: mode, Budget: a.budget, Changed: changed, Scope: a.scope,
		AllowEmptyRoot: a.allowEmpty, RequireClaims: a.requireClaims, RecordBase: a.recordBase, ShowAll: a.all, JSON: a.json,
		StaleIssueDays: a.staleIssueDays, Span: a.span, Overflow: a.overflow, StandingAge: a.standingAge, Flood: a.flood}
	if len(a.roots) > 1 {
		code, missing := board.RunRoots(a.roots, cfg, opts)
		if len(missing) > 0 {
			return gapExit(missing...)
		}
		return code
	}
	v := board.NewView(a.roots[0], cfg, opts)
	code := v.Run()
	if missing := v.Unbuilt(); len(missing) > 0 {
		return gapExit(missing...)
	}
	return code
}
