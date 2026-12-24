package board

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The small subcommands. Each has flags of its own and prints to the streams it is given.

const (
	verbRefused = 5
	verbUnread  = 6
)

func verbFlags(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

type repeated []string

func (w *repeated) String() string { return strings.Join(*w, ",") }

func (w *repeated) Set(s string) error {
	*w = append(*w, s)
	return nil
}

// rootList is a repeatable --root.
type rootList []string

func (w *rootList) String() string { return strings.Join(*w, ", ") }

func (w *rootList) Set(s string) error {
	if s = strings.TrimSpace(s); s == "" {
		return errors.New("--root: empty value")
	}
	*w = append(*w, s)
	return nil
}

// distinct refuses a root given twice, and makes none the current directory.
func (w *rootList) distinct() error {
	for i, r := range *w {
		if in(r, (*w)[:i]...) {
			return fmt.Errorf("--root %q given twice — each root must be distinct", r)
		}
	}
	if len(*w) == 0 {
		*w = rootList{"."}
	}
	return nil
}

// HumanName prints the neutral name an account's login stands for.
func HumanName(args []string, stdout, stderr io.Writer) int {
	fs := verbFlags("human-name", stderr)
	login := fs.String("login", "", "the account login to resolve to its neutral name")
	if fs.Parse(args) != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "statusgen human-name: unexpected argument %q (the login is passed as --login)\n", fs.Arg(0))
		return 2
	}
	if strings.TrimSpace(*login) == "" {
		fmt.Fprintln(stderr, "statusgen human-name: --login is required")
		return 2
	}
	cfg := LoadConfig(os.Getenv("GITHUB_ACTIONS") == "true")
	if n := len(cfg.Problems); n > 0 {
		fmt.Fprintf(stderr, "statusgen human-name: could-not-check — the roster (%s) has %d problem(s), so no name map was read\n", cfg.Source, n)
		return verbUnread
	}
	var names []string
	for name, mapped := range cfg.HumanLogins {
		if mapped == lower(*login) {
			names = append(names, name)
		}
	}
	if len(names) == 0 || slices.Min(names) == "" {
		fmt.Fprintf(stderr, "statusgen human-name: %s maps no name to this login\n", envHumans)
		return 1
	}
	if _, err := fmt.Fprintln(stdout, slices.Min(names)); err != nil {
		return verbUnread
	}
	return 0
}

// Phantoms runs the check on work merged in a sibling repository by itself: 1 when a row is held, 2 when one could not be told.
func Phantoms(args []string, stdout, stderr io.Writer) int {
	fs := verbFlags("phantoms", stderr)
	root := fs.String("root", ".", "repository root")
	class := fs.String("class", "", `phantom class to check — only "sibling-merge-unreconciled" is a dedicated exit-code verb today`)
	var siblings repeated
	fs.Var(&siblings, "sibling-root", `sibling checkout "<owner>/<repo>=<path>" this verb may read (repeatable; also read from DESK_ROOTS); a sibling named by neither is could-not-check`)
	if fs.Parse(args) != nil {
		return 2
	}
	if *class != mergeSibling {
		fmt.Fprintf(stderr, "statusgen phantoms: --class %q is not a recognized dedicated-verb class; only %q is wired today\n", *class, mergeSibling)
		return 2
	}
	v := NewView(*root, LoadConfig(false), Options{Siblings: siblings, SiblingMerge: true})
	defer v.git.close()
	if err := v.open(true); err != nil {
		fmt.Fprintln(stderr, "could-not-check:", err)
		return 2
	}
	notices := mergedInSiblings(v).N
	held := 0
	for _, n := range notices {
		fmt.Fprintln(stdout, n)
		if strings.HasPrefix(n, "NON-DISPATCHABLE") {
			held++
		}
	}
	switch unclear := len(notices) - held - len(v.siblingRows().invalid); {
	case held > 0:
		return 1
	case unclear > 0:
		return 2
	}
	return 0
}

const outcomesUsage = "statusgen outcomes split — migrate the shared verify-outcomes log to one file per record.\n\nUsage:\n  statusgen outcomes split --root <dir> [--check]\n\nWrites one record file under docs/streams/verify-outcomes/<stream>/ per line of any\ndocs/streams/verify-outcomes*.jsonl (legacy log and rotation shards). Idempotent: a record\nalready present at the path its own bytes derive is left untouched. The log itself is never\nmodified or deleted.\n\n--check audits only: writes nothing, exits 1 and names every line with no record file yet\n(exit 0 when every line already has one).\n\nFlags:\n  --root <dir>   repo root to read/write (default: cwd)\n  --check        audit only, no write\n"

// Outcomes is `statusgen outcomes split`: every line of the shared outcome logs becomes a file named by its own bytes.
func Outcomes(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "split" {
		fmt.Fprint(stderr, outcomesUsage)
		return 2
	}
	fs := verbFlags("outcomes split", io.Discard)
	fs.Usage = func() {}
	root := fs.String("root", ".", "")
	check := fs.Bool("check", false, "")
	if err := fs.Parse(args[1:]); errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, outcomesUsage)
		return 0
	} else if err != nil {
		fmt.Fprint(stderr, outcomesUsage)
		return 2
	}
	missing, written, err := splitOutcomes(*root, *check)
	if err != nil {
		fmt.Fprintf(stderr, "statusgen outcomes split: %v\n", err)
		return 1
	}
	if !*check {
		fmt.Fprintf(stdout, "outcomes split: wrote %d new record file(s)\n", written)
		return 0
	}
	for _, m := range missing {
		fmt.Fprintln(stdout, "MISSING RECORD:", m)
	}
	if len(missing) > 0 {
		return 1
	}
	fmt.Fprintln(stdout, "outcomes split --check: every legacy line has its record file")
	return 0
}

func splitOutcomes(root string, check bool) (missing []string, written int, err error) {
	logs, err := filepath.Glob(filepath.Join(root, "docs", "streams", "verify-outcomes*.jsonl"))
	if err != nil {
		return nil, 0, err
	}
	for _, log := range logs {
		raw, err := os.ReadFile(log)
		if err != nil {
			return nil, 0, fmt.Errorf("cannot read %s: %v", log, err)
		}
		for i, line := range bytes.Split(raw, []byte("\n")) {
			if line = bytes.TrimSpace(line); len(line) == 0 {
				continue
			}
			o, digest, err := readOutcome(line)
			if err != nil {
				return nil, 0, fmt.Errorf("%s line %d: %v", log, i+1, err)
			}
			name, err := o.recordName(digest)
			if err != nil {
				return nil, 0, fmt.Errorf("%s line %d (brief %s): %v", log, i+1, o.Brief, err)
			}
			to := filepath.Join(root, filepath.FromSlash(name))
			if _, err := os.Stat(to); err == nil {
				continue
			} else if !os.IsNotExist(err) {
				return nil, 0, fmt.Errorf("cannot stat %s: %v", to, err)
			}
			if check {
				missing = append(missing, fmt.Sprintf("%s line %d (brief %s) -> %s", log, i+1, o.Brief, name))
				continue
			}
			if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
				return nil, 0, err
			}
			if err := os.WriteFile(to, append(slices.Clone(line), '\n'), 0o644); err != nil {
				return nil, 0, err
			}
			written++
		}
	}
	return missing, written, nil
}

var (
	outcomeStreamRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	outcomeNumRe    = regexp.MustCompile(`^[0-9]+$`)
)

// recordName is the path a record lands at, the same for the same bytes.
func (o *outcome) recordName(digest string) (string, error) {
	stream, num, ok := strings.Cut(o.Brief, "/")
	switch {
	case !ok:
		return "", fmt.Errorf("invalid brief key %q: want <stream>/<NN>", o.Brief)
	case !outcomeStreamRe.MatchString(stream):
		return "", fmt.Errorf("invalid brief stream %q in key %q", stream, o.Brief)
	case !outcomeNumRe.MatchString(num):
		return "", fmt.Errorf("invalid brief number %q in key %q", num, o.Brief)
	}
	at, err := time.Parse(time.RFC3339, o.TS)
	if err != nil {
		return "", fmt.Errorf("invalid verify-outcome record ts %q for brief %s: %w", o.TS, o.Brief, err)
	}
	return path.Join(outcomeDir, stream, fmt.Sprintf("%s-%s-%s.json", num, at.UTC().Format("20060102T150405Z"), digest)), nil
}

const aliasCheck = "citation-alias-resolution"

// NamedLint is `statusgen lint --check <name>`: one check by itself, over the whole tree.
func NamedLint(args []string, stdout, stderr io.Writer) int {
	fs := verbFlags("lint", stderr)
	root := fs.String("root", ".", "tree root carrying docs/streams/")
	var checks repeated
	fs.Var(&checks, "check", "a named check to run (repeatable): "+aliasCheck)
	if fs.Parse(args) != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "statusgen lint: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if len(checks) == 0 {
		fmt.Fprintf(stderr, "statusgen lint: --check is required (known: %s); the whole-corpus lint is `statusgen --lint`\n", aliasCheck)
		return 2
	}
	for _, c := range checks {
		if c != aliasCheck {
			fmt.Fprintf(stderr, "statusgen lint: unknown check %q (known: %s) — nothing was checked\n", c, aliasCheck)
			return 2
		}
	}
	code := 0
	for range checks { // named twice, it reports twice
		code = aliasCitations(*root, stdout, stderr)
	}
	return code
}

var citedAliasRe = regexp.MustCompile(`(?:^|[^A-Za-z0-9_./:#-])((?:[a-z0-9]+:)?[a-z0-9]+:[a-z][a-z0-9-]*/[0-9]+[a-z]?|[a-z0-9]+#[0-9]+)\b`)

// aliasCitations looks up the repository alias of every reference in a brief's sources, consumers and Evidence.
func aliasCitations(root string, stdout, stderr io.Writer) int {
	v := NewView(root, LoadConfig(false), Options{})
	defer v.git.close()
	if err := v.load(); err != nil {
		fmt.Fprintf(stderr, "%s: could-not-check: %v\n", aliasCheck, err)
		return verbUnread
	}
	reg, unread := v.aliases()
	refs, files := 0, 0
	var problems, unchecked []string
	for _, s := range v.streams {
		for _, p := range v.briefPaths(s) {
			bf, err := v.brief(p)
			if err != nil {
				unchecked = append(unchecked, fmt.Sprintf("%s: not parsed, its refs were not checked: %v", p, err))
			}
			if err != nil || bf == nil {
				continue
			}
			files++
			for _, f := range []struct {
				name string
				text []string
			}{{"sources", bf.Sources}, {"consumers", append(slices.Clone(bf.Consumers), bf.ConsumersProse)}, {"Evidence", []string{bf.Evidence}}} {
				for _, text := range f.text {
					for _, m := range citedAliasRe.FindAllStringSubmatch(text, -1) {
						refs++
						if unread != nil {
							problems = append(problems, fmt.Sprintf("%s: %s ref %q cannot be resolved — the alias registry is unreadable: %v", p, f.name, m[1], unread))
						} else if why := reg.badRef(m[1]); why != "" {
							problems = append(problems, fmt.Sprintf("%s: %s ref %s", p, f.name, why))
						}
					}
				}
			}
		}
	}
	slices.Sort(problems)
	slices.Sort(unchecked)
	for _, p := range problems {
		fmt.Fprintln(stderr, "PROBLEM:", p)
	}
	for _, u := range unchecked {
		fmt.Fprintln(stderr, "UNCHECKED:", u)
	}
	fmt.Fprintf(stdout, "citation-alias-resolution: %d aliased ref(s) in %d brief file(s) resolved through %s — %d problem(s), %d unchecked file(s)\n", refs, files, registryFile, len(problems), len(unchecked))
	switch {
	case len(problems) > 0:
		return 1
	case len(unchecked) > 0:
		return verbUnread
	}
	return 0
}

// VerifyGateClose is --close-verify for a brief named in any of the id forms, with a dry run.
func VerifyGateClose(args []string, stdout, stderr io.Writer) int {
	fs := verbFlags("verify-gate-close", stderr)
	root := fs.String("root", ".", "tree root carrying docs/streams/")
	ref := fs.String("ref", "", "the item to close: <stream>/<NN>, <alias>:<stream>/<NN>, <cell>:<alias>:<stream>/<NN> or <cell>:<alias>:<stream>:<NN>")
	dryRun := fs.Bool("dry-run", false, "resolve and compute the flip, write nothing")
	if fs.Parse(args) != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "statusgen verify-gate-close: unexpected argument %q (the item is passed as --ref)\n", fs.Arg(0))
		return 2
	}
	id := strings.TrimSpace(*ref)
	if id == "" {
		fmt.Fprintln(stderr, "statusgen verify-gate-close: --ref is required")
		return 2
	}
	v := NewView(*root, LoadConfig(false), Options{})
	defer v.git.close()
	stop := func(err error) int {
		fmt.Fprintln(stderr, "statusgen verify-gate-close:", err)
		var bad *refError
		switch {
		case !errors.As(err, &bad):
			return 1
		case bad.unchecked:
			return verbUnread
		}
		return verbRefused
	}
	readme, text, err := v.signedOff(id)
	if err == nil {
		err = v.gateClosing(v.rel(readme), text)
	}
	if err != nil {
		return stop(err)
	}
	local, _ := v.localRef(id)
	if local != id {
		fmt.Fprintf(stdout, "resolved %s -> %s through %s\n", id, local, registryFile)
	}
	if *dryRun {
		fmt.Fprintf(stdout, "would mark %s done (Reviewed: %s) — dry run, nothing written\n", local, signer)
		return 0
	}
	if err := os.WriteFile(readme, text, 0o644); err != nil {
		return stop(err)
	}
	fmt.Fprintf(stdout, "marked %s done (Reviewed: %s)\n", local, signer)
	return 0
}

type openChange struct {
	Number int    `json:"number"`
	Branch string `json:"headRefName"`
	Head   string `json:"headRefOid"`
	Files  []struct {
		Path string `json:"path"`
	} `json:"files"`
}

type withdrawalHit struct {
	Basis      []string `json:"basis"`
	PR         int      `json:"pr"`
	Head       string   `json:"head"`
	Brief      string   `json:"brief"`
	Successors []string `json:"successors"`
	Treatment  string   `json:"treatment"`
}

var headCommitRe = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// WithdrawalAudit names the open changes, from a saved list, that still work on a withdrawn brief.
func WithdrawalAudit(args []string, stdout, stderr io.Writer) int {
	fs := verbFlags("withdrawal-audit", stderr)
	root := fs.String("root", ".", "candidate board root (offline)")
	list := fs.String("prs", "", "JSON snapshot: gh pr list --state open --limit <sufficient> --json number,headRefName,headRefOid,files")
	if fs.Parse(args) != nil {
		return 2
	}
	bad := func(a ...any) int {
		fmt.Fprintln(stderr, a...)
		return 2
	}
	if *list == "" || fs.NArg() != 0 {
		return bad("withdrawal-audit requires --prs FILE and optional --root DIR")
	}
	raw, err := os.ReadFile(*list)
	if err != nil {
		return bad(err)
	}
	var prs []openChange
	if json.Unmarshal(raw, &prs) != nil || prs == nil {
		return bad("withdrawal-audit: snapshot must be a JSON array of PR records")
	}
	for _, pr := range prs {
		if pr.Number < 1 || !headCommitRe.MatchString(pr.Head) || pr.Files == nil {
			return bad("withdrawal-audit: each PR needs a positive number, immutable headRefOid and files array")
		}
	}
	v := NewView(*root, LoadConfig(false), Options{})
	defer v.git.close()
	if err := v.open(false); err != nil {
		return bad(err)
	}
	hits := []withdrawalHit{}
	for _, pr := range prs {
		for _, s := range v.streams {
			for _, b := range s.Briefs {
				if basis, hit := pr.touches(s.Name, b.Num); b.Status == "withdrawn" && hit {
					id := s.Name + "/" + b.Num
					hits = append(hits, withdrawalHit{basis, pr.Number, pr.Head, id, append([]string{}, v.successors(id)...),
						"reconcile surviving work, evidence and active claim; rebase/retarget or propose disposition with independent confirmation; never auto-close"})
				}
			}
		}
	}
	slices.SortFunc(hits, func(a, b withdrawalHit) int {
		if a.PR != b.PR {
			return a.PR - b.PR
		}
		return strings.Compare(a.Brief, b.Brief)
	})
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	err = enc.Encode(struct {
		Schema   string          `json:"schema"`
		Coverage string          `json:"coverage"`
		PRs      int             `json:"snapshot_prs"`
		Affected []withdrawalHit `json:"affected"`
	}{"withdrawal-audit-v1", "snapshot-only; re-read heads and claims before acting; unlisted PRs and indirect consumers are could-not-check", len(prs), hits})
	if err != nil {
		return bad(err)
	}
	return 0
}

// touches is what ties a change to a brief: its branch's name, or a file of the brief, its evidence or its table.
func (c openChange) touches(stream, num string) (basis []string, hit bool) {
	basis = []string{}
	branch := regexp.MustCompile(`(^|[/_-])` + regexp.QuoteMeta(stream) + `[/_-]` + regexp.QuoteMeta(num) + `($|[/_-])`)
	if branch.MatchString(c.Branch) {
		basis = append(basis, "branch identity")
	}
	for _, f := range c.Files {
		tail, ok := strings.CutPrefix(filepath.ToSlash(filepath.Clean(f.Path)), "docs/streams/"+stream+"/")
		base := path.Base(tail)
		switch {
		case !ok:
		case tail == "README.md":
			basis = append(basis, "stream README (conservative overlap)")
		case base == "brief-"+num+".md" || strings.HasPrefix(base, "brief-"+num+"-") ||
			strings.HasPrefix(tail, "evidence/"+num+".") || strings.HasPrefix(tail, "evidence/"+num+"-"):
			basis = append(basis, "brief/evidence path")
		}
	}
	return basis, len(basis) > 0
}
