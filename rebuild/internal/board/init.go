package board

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

const (
	pushcredNote = "# Classify a failed board push (statusgen/pushcred.sh, embedded verbatim): only a\n" +
		"# moved default branch reads as a race; an expired, revoked, under-scoped or\n" +
		"# otherwise refused credential gets its own message and no retry.\n"
	boardaddNote = "# Stage the board, or name the .gitignore rule that stops git staging it\n" +
		"# (statusgen/boardadd.sh, embedded verbatim). Never a force-add.\n"
	staleAnchorNote = "  STALE    %s: its embedded %s anchor differs from this statusgen's (%s) copy.\n" +
		"           init never overwrites the file, so the pipeline runs the script the file\n" +
		"           holds, not this release's, and its board-push fixes do not reach it.\n" +
		"           Refresh it with `%s`.\n"
)

var notInNameRe = regexp.MustCompile(`[^a-z0-9]+`)

// starterStream is the target directory's name as a stream name, so that two new repositories do not share one.
func starterStream(root string) string {
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	name := strings.Trim(notInNameRe.ReplaceAllString(strings.ToLower(filepath.Base(root)), "-"), "-")
	if name == "" {
		return "example"
	}
	if briefdoc.ReservedRegisterNames[name] {
		return name + "-stream"
	}
	return name
}

// Init lays down what a repository needs to start, never over a file that is there.
func Init(args []string, stdout, stderr io.Writer) int {
	fs := verbFlags("init", stderr)
	var roots rootList
	fs.Var(&roots, "root", "repository root to scaffold")
	dryRun := fs.Bool("dry-run", false, "print what would be scaffolded (paths + bodies) without writing anything")
	forge := fs.String("forge", "", "which forge's CI half to scaffold: github | gitlab (default: auto-detect from the origin remote; an unrecognised host writes no CI half rather than defaulting to github)")
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	bad := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "statusgen: "+format+"\n", a...)
		return 2
	}
	s := scaffold{forge: lower(*forge), out: stdout, err: stderr}
	if !in(s.forge, "", "github", "gitlab") {
		return bad("unknown --forge %q: expected github or gitlab", *forge)
	}
	if fs.NArg() > 0 {
		if len(roots) > 0 || fs.NArg() > 1 {
			return bad("init takes exactly one target — a single --root or a single positional DIR, not both/several")
		}
		roots = rootList{fs.Arg(0)}
	}
	if err := roots.distinct(); err != nil {
		return bad("%v", err)
	}
	if len(roots) > 1 {
		return bad("init accepts exactly one --root; got %d — scaffold one repo at a time", len(roots))
	}
	s.root = roots[0]
	return s.run(*dryRun)
}

type scaffold struct {
	root, forge, host string // forge is "" when the origin names none
	ci                string // the pipeline file written, "" for none
	out, err          io.Writer
}

func (s *scaffold) run(dryRun bool) int {
	if s.forge == "" {
		if out, err := (&gitReader{root: s.root, memo: map[string]gitResult{}}).run("remote", "get-url", "origin"); err != nil {
			s.forge = "github" // no origin yet
		} else {
			s.host, _ = splitRemote(out)
			s.forge = forgeOf(s.host)
		}
	}
	stream := starterStream(s.root)
	dir := "docs/streams/" + stream
	files := [][2]string{{"docs/streams/README.md", scaffoldStreams}, {"docs/streams/FINDINGS.md", scaffoldFindings},
		{"docs/streams/INTAKE.md", scaffoldIntake}, {"docs/streams/RETRO.md", scaffoldRetro}, {dir + "/README.md", scaffoldStream},
		{dir + "/brief-01-first-brief.md", scaffoldBrief}, {".assay-versions", scaffoldPins}}
	switch s.forge {
	case "github":
		s.ci = ".github/workflows/assay-statusgen.yml"
		files = append(files, [2]string{s.ci, githubCI})
	case "gitlab":
		s.ci = pipelineFile
		files = append(files, [2]string{s.ci, gitlabCI})
	}
	files = append(files, [2]string{"CLAUDE.md", scaffoldClaude}, [2]string{"AGENTS.md", scaffoldAgents})
	host := s.host
	if strings.TrimSpace(host) == "" {
		host = "(unreadable)"
	}
	fill := strings.NewReplacer("´", "`", "{{stream}}", stream, "{{cifile}}", s.ci, "{{host}}", host,
		"{{checkout}}\n", checkoutStep, "{{install}}\n", installStep, "{{roster}}\n", rosterStep, "{{runner}}\n", runnerNote,
		"{{boardadd}}", indented(boardaddScript, "          "),
		"{{anchors}}", pushcredNote+anchorText("statusgen-pushcred", pushcredScript)+"\n\n"+
			boardaddNote+anchorText("statusgen-boardadd", boardaddScript)+"\n\n").Replace

	if s.boardIgnored() {
		return 1
	}
	if dryRun {
		for _, f := range files {
			const rule = "----------------------------------------"
			fmt.Fprintf(s.out, "would create  %s\n%s\n%s\n%s\n", f[0], rule, fill(f[1]), rule)
		}
		return 0
	}
	var created, kept []string
	for _, f := range files {
		path := filepath.Join(s.root, filepath.FromSlash(f[0]))
		_, err := os.Stat(path)
		if err == nil {
			kept = append(kept, f[0])
			continue
		}
		if os.IsNotExist(err) {
			if err = os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
				err = os.WriteFile(path, []byte(fill(f[1])), 0o644)
			}
		}
		if err != nil {
			fmt.Fprintln(s.err, "statusgen init:", err)
			return 1
		}
		created = append(created, f[0])
	}
	for _, p := range created {
		fmt.Fprintf(s.out, "  created  %s\n", p)
	}
	for _, p := range kept {
		fmt.Fprintf(s.out, "  exists   %s (unchanged)\n", p)
		if p == pipelineFile {
			s.anchorDrift()
		}
	}
	switch {
	case len(created) == 0:
		fmt.Fprintln(s.out, "\nNothing to create — the streams structure is already in place.")
	case s.ci == "":
		fmt.Fprint(s.out, fill(nextStepsNoCI+nextStepsEnd))
	default:
		fmt.Fprint(s.out, fill(nextSteps+nextStepsEnd))
		if s.forge == "gitlab" {
			fmt.Fprint(s.out, gitlabRunnerNote)
		}
	}
	return 0
}

// anchorDrift says which script copies of a kept pipeline file are not this build's.
func (s *scaffold) anchorDrift() {
	raw, err := os.ReadFile(filepath.Join(s.root, pipelineFile))
	if err != nil {
		fmt.Fprintf(s.out, "  note     %s: could not read it to compare its embedded anchors: %v\n", pipelineFile, err)
		return
	}
	stale, _ := staleAnchors(strings.Split(normalizeLF(raw), "\n"))
	for _, name := range stale {
		fmt.Fprintf(s.out, staleAnchorNote, pipelineFile, name, Version, refreshAnchor)
	}
}

// boardIgnored refuses a target whose ignore rules would stop the scaffolded job from staging the board.
func (s *scaffold) boardIgnored() bool {
	hits, err := ignoredBoard(s.root)
	if errors.Is(err, errNoWorkTree) {
		fmt.Fprintf(s.err, "statusgen init: note — %s is not a git work tree, so the .gitignore check on STATUS.md and docs/streams did not run; statusgen --lint runs it once the tree is a repository.\n", s.root)
	} else if err != nil {
		fmt.Fprintf(s.err, "statusgen init: could-not-check whether .gitignore stops the regen job staging STATUS.md and docs/streams (%v) — not a pass; statusgen --lint runs the same check.\n", err)
	}
	if len(hits) == 0 {
		return false
	}
	fmt.Fprintln(s.err, "statusgen init: refusing — the scaffolded regen job stages these paths on every push to main, and git would refuse them:")
	for _, h := range hits {
		fmt.Fprintln(s.err, "  "+h)
	}
	fmt.Fprintln(s.err, "Nothing was written. init never edits .gitignore and the workflow never force-adds over your ignore rules: fix the rule, then re-run statusgen init.")
	return true
}
