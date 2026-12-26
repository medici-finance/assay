// Package scaffold writes a repository's first board: the streams directory, the version pin
// and the CI job that lints changes and publishes the board. It only ever creates files.
package scaffold

import (
	"bytes"
	"cmp"
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/tree"
)

//go:embed files
var files embed.FS

func text(name string) string {
	b, err := files.ReadFile("files/" + name)
	if err != nil {
		panic(err) // the names are constants of this package
	}
	return string(b)
}

// paths are the files of a new board, in the order they are reported. CI stands before CLAUDE.md.
var paths = [][2]string{
	{"docs/streams/README.md", "streams.tmpl"},
	{"docs/streams/findings/F-first-example.md", "finding.tmpl"},
	{"docs/streams/intake/I-first-example.md", "idea.tmpl"},
	{"docs/streams/RETRO.md", "retro.tmpl"},
	{"docs/streams/{{stream}}/README.md", "stream.tmpl"},
	{"docs/streams/{{stream}}/brief-01-first-brief.md", "brief.tmpl"},
	{".assay-versions", "versions.tmpl"},
	{"CLAUDE.md", "claude.tmpl"},
	{"AGENTS.md", "agents.tmpl"},
}

const gitlabFile = ".gitlab-ci.yml"

// ci is each forge's job file and its template.
var ci = map[string][2]string{
	"github": {".github/workflows/assay-statusgen.yml", "github.tmpl"},
	"gitlab": {gitlabFile, "gitlab.tmpl"},
}

// Init scaffolds one repository.
type Init struct {
	Root    string
	Forge   string // github or gitlab; "" = ask the origin remote
	DryRun  bool
	Version string // of this build
	Out     io.Writer
	Err     io.Writer
}

// say has nowhere to report its own failure; the caller watches its own output.
func say(w io.Writer, format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }

// Forge reads a --forge value.
func Forge(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if _, ok := ci[s]; !ok && s != "" {
		return "", fmt.Errorf("unknown --forge %q: expected github or gitlab", s)
	}
	return s, nil
}

// Run returns 0 when everything is in place, and 1 when the repository would not take it.
func (n Init) Run() int {
	put := func(format string, a ...any) { say(n.Out, format, a...) }
	stream, forge, host := streamName(n.Root), n.Forge, ""
	if forge == "" {
		raw, err := tree.GitCmd(context.Background(), n.Root, "remote", "get-url", "origin").Output()
		host = hostOf(string(raw))
		if forge = forgeOf(host); err != nil {
			forge = "github" // no remote yet
		}
	}
	job, hasCI := ci[forge]
	list := slices.Clone(paths)
	if hasCI {
		list = slices.Insert(list, len(list)-2, job)
	}
	if !n.boardCanBeStaged() {
		return 1
	}
	fill := strings.NewReplacer("{{stream}}", stream, "{{cifile}}", job[0], "{{host}}", cmp.Or(host, "(unreadable)")).Replace
	var created, kept []string
	for _, f := range list {
		p, body := fill(f[0]), strings.ReplaceAll(expand(text(f[1])), "{{stream}}", stream)
		if n.DryRun {
			rule := strings.Repeat("-", 40)
			put("would create  %s\n%s\n%s\n%s\n", p, rule, body, rule)
			continue
		}
		switch err := create(filepath.Join(n.Root, filepath.FromSlash(p)), body); {
		case errors.Is(err, fs.ErrExist):
			kept = append(kept, p)
		case err != nil:
			say(n.Err, "statusgen init: %v\n", err)
			return 1
		default:
			created = append(created, p)
		}
	}
	if n.DryRun {
		return 0
	}
	for _, p := range created {
		put("  created  %s\n", p)
	}
	for _, p := range kept {
		put("  exists   %s (unchanged)\n", p)
		if p == gitlabFile && forge == "gitlab" {
			n.stale()
		}
	}
	switch {
	case len(created) == 0:
		put("\nNothing to create — the streams structure is already in place.\n")
	case !hasCI:
		put("%s", fill(text("next-noci.tmpl")))
	default:
		put("%s", fill(text("next.tmpl")))
		if forge == "gitlab" {
			put("%s", text("runner-note.tmpl"))
		}
	}
	return 0
}

func create(p, body string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(body)
	return errors.Join(err, f.Close())
}

// expand puts a script in the place of its `{{>name}}` line, as deep as that line stands.
func expand(s string) string {
	var out strings.Builder
	for l := range strings.Lines(s) {
		name, ok := strings.CutPrefix(strings.TrimSpace(l), "{{>")
		if !ok {
			out.WriteString(l)
			continue
		}
		deep := l[:strings.Index(l, "{{>")]
		for l := range strings.Lines(strings.TrimRight(text(strings.TrimSuffix(name, "}}")+".sh"), "\n")) {
			if l = strings.TrimRight(l, "\n"); strings.TrimSpace(l) != "" {
				out.WriteString(deep + l)
			}
			out.WriteByte('\n')
		}
	}
	return out.String()
}

// streamName turns the directory's name into a stream's, clear of the register directories.
func streamName(root string) string {
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	words := strings.FieldsFunc(strings.ToLower(filepath.Base(root)), func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') })
	name := cmp.Or(strings.Join(words, "-"), "example")
	if briefdoc.ReservedRegisterNames()[name] {
		return name + "-stream"
	}
	return name
}

// hostOf reads the host of a remote, a web address or the short ssh form with a colon.
func hostOf(remote string) string {
	remote = strings.TrimSpace(remote)
	if strings.Contains(remote, "://") {
		if u, err := url.Parse(remote); err == nil {
			return strings.ToLower(u.Hostname())
		}
		return ""
	}
	host, _, _ := strings.Cut(remote[strings.LastIndex(remote, "@")+1:], ":")
	return strings.ToLower(host)
}

// forgeOf knows a forge by a label of its host. An unknown host gets no CI half rather than a
// wrong one.
func forgeOf(host string) string {
	for _, l := range strings.Split(host, ".") {
		if _, ok := ci[l]; ok {
			return l
		}
	}
	return ""
}

// staged are the paths the board job adds on every push to main.
var staged = []string{"STATUS.md", "docs/streams"}

// ErrNoRepo: nothing ignores a file where git does not work.
var ErrNoRepo = errors.New("it is not a git work tree")

// Ignored says which of the paths the board job stages git would refuse, and the rule that is
// in the way.
func Ignored(root string) (out []string, err error) {
	for _, p := range staged {
		_, err := tree.GitCmd(context.Background(), root, "add", "--dry-run", "--ignore-missing", "--", p).Output()
		var exit *exec.ExitError
		switch {
		case err == nil:
			continue
		case !errors.As(err, &exit):
			return nil, err
		case bytes.Contains(exit.Stderr, []byte(tree.NoRepo)), bytes.Contains(exit.Stderr, []byte("must be run in a work tree")):
			return nil, ErrNoRepo
		case exit.ExitCode() != 1:
			said, _, _ := strings.Cut(string(exit.Stderr), "\n")
			return nil, fmt.Errorf("git add --dry-run -- %s exited %d: %s", p, exit.ExitCode(), said)
		}
		why, _ := tree.GitCmd(context.Background(), root, "check-ignore", "-v", "--no-index", "--", p).Output()
		rule, _, _ := strings.Cut(string(why), "\t")
		switch {
		case rule == "":
			out = append(out, fmt.Sprintf("%s cannot be staged: git add refuses it, but git check-ignore names no rule; run \"git add --dry-run -- %s\" to see why", p, p))
		case strings.Contains(p, "/"):
			out = append(out, fmt.Sprintf("%s is ignored by %s; add \"!%s\" to .gitignore, or narrow that rule if it ignores a parent directory (git cannot re-include a path under an ignored directory)", p, rule, p))
		default:
			out = append(out, fmt.Sprintf("%s is ignored by %s; add \"!%s\" to .gitignore", p, rule, p))
		}
	}
	return out, nil
}

func (n Init) boardCanBeStaged() bool {
	names := strings.Join(staged, " and ")
	hits, err := Ignored(n.Root)
	switch {
	case errors.Is(err, ErrNoRepo):
		say(n.Err, "statusgen init: note — %s is not a git work tree, so the .gitignore check on %s did not run; statusgen --lint runs it once the tree is a repository.\n", n.Root, names)
	case err != nil:
		say(n.Err, "statusgen init: could-not-check whether .gitignore stops the regen job staging %s (%v) — not a pass; statusgen --lint runs the same check.\n", names, err)
	case len(hits) > 0:
		say(n.Err, "statusgen init: refusing — the scaffolded regen job stages these paths on every push to main, and git would refuse them:\n  %s\n"+
			"Nothing was written. init never edits .gitignore and the workflow never force-adds over your ignore rules: fix the rule, then re-run statusgen init.\n", strings.Join(hits, "\n  "))
		return false
	}
	return true
}
