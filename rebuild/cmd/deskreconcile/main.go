// deskreconcile flips merged briefs' board Status cells in an isolated worktree and carries them as one draft pull request.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	defaultBranch = "board/reconcile"
	prTitle       = "chore(board): reconcile"
	base          = "refs/remotes/origin/main"
)

func main() { cli.Main("deskreconcile", command) }

func command() *cobra.Command {
	root := cli.Single("deskreconcile", "flip merged briefs' board Status cells and carry them as one draft PR", usage, run,
		cli.Binding{Key: "root", Flag: "root", Default: ".", Usage: "the target repo checkout to reconcile"},
		cli.Binding{Key: "worktree", Flag: "worktree", Usage: "the isolated linked worktree to run in (absolute, outside --root)"},
		cli.Binding{Key: "branch", Flag: "branch", Default: defaultBranch, Usage: "the fixed carry branch"},
		cli.Binding{Key: "issue", Kind: cli.Int, Flag: "issue", Default: 0, Usage: "the tracking issue for the fresh-create PR body trailer"},
		cli.Binding{Key: "repo", Flag: "repo", Usage: "owner/name (on GitLab, group/project) statusgen reads PRs or merge requests from " +
			"to witness a flip (default: the checkout's origin)"},
		cli.Binding{Key: "token-file", Flag: "token-file", Usage: "file holding the GitHub API token for the PR read (else GITHUB_TOKEN); " +
			"unused when the roster binds the repo to GitLab, whose merge requests statusgen reads through deskread"},
		cli.Binding{Key: "dry-run", Kind: cli.Bool, Flag: "dry-run", Default: false,
			Usage: "reconcile against origin/main and report the rows it would flip; write nothing"})
	root.Args = func(_ *cobra.Command, args []string) error {
		if len(args) > 0 {
			return errors.New("refused: deskreconcile takes no positional arguments")
		}
		return nil
	}
	return root
}

func run(_ *cobra.Command, v *cli.Values) error {
	if !kit.Startup(os.Stderr) {
		return kit.Exit(kit.ExitUnverifiable)
	}
	err := kit.Guard()
	if err == nil {
		err = kit.RequireLoopIdentity("deskreconcile")
	}
	if err == nil {
		kit.WarnIfUnpinned(os.Stderr)
		err = reconcile(v)
	}
	if err == nil {
		return nil
	}
	fmt.Fprintln(os.Stderr, err.Error())
	return kit.Exit(kit.ExitCodeOf(err))
}

// flip is one Status cell that statusgen changed.
type flip struct {
	ID      string `json:"id"`
	From    string `json:"from"`
	To      string `json:"to"`
	Path    string `json:"readme"`
	Witness string `json:"witness"`
}

func (f flip) String() string { return fmt.Sprintf("%s -> %s (witness %s)", f.From, f.To, f.Witness) }

// steps runs the commands of one reconcile and reports them all at the end.
type steps struct{ said []string }

func (s *steps) in(dir, name string, args ...string) (string, error) {
	s.said = append(s.said, "("+dir+") "+name+" "+strings.Join(args, " "))
	return launch(dir, name, args...)
}

func launch(dir, name string, args ...string) (string, error) {
	if !slices.Contains([]string{"git", "statusgen", "deskpr"}, name) {
		return "", fmt.Errorf("deskreconcile: refusing to launch %q — the reconcile executor launches only its declared toolset (git, statusgen, deskpr)", name)
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	b, err := cmd.CombinedOutput()
	if err == nil {
		return string(b), nil
	}
	shown := make([]string, len(args))
	for i, a := range args {
		shown[i] = forge.RedactUserinfo(a)
	}
	return string(b), fmt.Errorf("%s %s: %w: %s", name, strings.Join(shown, " "), err, forge.RedactUserinfo(strings.TrimSpace(string(b))))
}

func reconcile(v *cli.Values) error {
	root, worktree, dry := v.String("root"), v.String("worktree"), v.Bool("dry-run")
	if err := isolated(root, worktree); err != nil {
		return err
	}
	branch := v.String("branch")
	if branch == "" {
		branch = defaultBranch
	}
	if !dry && v.Int("issue") <= 0 {
		return kit.Refused("refused: --issue is required for a real reconcile run — it becomes the PR body's `Issue: #<N>` trailer; pass --dry-run to preview without it")
	}
	repo := strings.TrimSpace(v.String("repo"))
	if repo == "" {
		origin, err := launch(root, "git", "config", "--get", "remote.origin.url")
		if err != nil {
			return kit.Unverifiable("cannot read the target checkout's origin remote to resolve --repo", err)
		}
		if repo = lastTwo(origin); repo == "" {
			return kit.Refused("refused: could not resolve owner/name from origin remote " + forge.RedactUserinfo(strings.TrimSpace(origin)) +
				" — pass --repo owner/name")
		}
	}
	s := &steps{}
	flipped, changed, err := s.reconcile(root, worktree, branch, repo, v)
	for _, line := range s.said {
		fmt.Fprintln(os.Stderr, line)
	}
	if err != nil {
		return err
	}
	if len(changed) == 0 {
		fmt.Println("nothing to reconcile — no stream README Status cell changed; no commit, no PR")
		return nil
	}
	verb := "flipped"
	if dry {
		verb = "would flip"
	}
	fmt.Printf("%s %d row(s):\n", verb, len(flipped))
	for _, f := range flipped {
		fmt.Printf("  %s: %s\n", f.ID, f)
	}
	if dry {
		fmt.Printf("dry-run: %d README file(s) would be committed on %s; nothing was written\n", len(changed), defaultBranch)
	} else {
		fmt.Printf("committed %d README file(s) on %s and opened/updated the draft PR\n", len(changed), defaultBranch)
	}
	return nil
}

// reconcile works in a worktree that it removes again, whatever happens.
func (s *steps) reconcile(root, worktree, branch, repo string, v *cli.Values) (flipped []flip, changed []string, err error) {
	if _, err := s.in(root, "git", "fetch", "origin"); err != nil {
		return nil, nil, err
	}
	start, open := base, false
	if !v.Bool("dry-run") {
		heads, err := s.in(root, "git", "ls-remote", "--heads", "origin", branch)
		if err != nil {
			return nil, nil, err
		}
		if open = strings.TrimSpace(heads) != ""; open {
			start = "refs/remotes/origin/" + branch
		}
	}
	if _, err := s.in(root, "git", "worktree", "add", "--detach", worktree, start); err != nil {
		return nil, nil, err
	}
	defer func() { _, _ = s.in(root, "git", "worktree", "remove", "--force", worktree) }()
	if _, err := s.in(worktree, "git", "checkout", "-B", branch); err != nil {
		return nil, nil, err
	}
	if open {
		if _, err := s.in(worktree, "git", "merge", "--no-edit", base); err != nil {
			return nil, nil, err
		}
	}
	args := []string{"reconcile", "--backfill", "--apply", "--root", ".", "--json", "--repo", repo}
	if file := v.String("token-file"); file != "" {
		args = append(args, "--token-file", file)
	}
	out, err := s.in(worktree, "statusgen", args...)
	if err != nil {
		return nil, nil, err
	}
	var applied struct{ Applied []flip }
	if out = strings.TrimSpace(out); out != "" {
		if err := json.Unmarshal([]byte(out), &applied); err != nil {
			return nil, nil, kit.Unverifiable("cannot parse statusgen reconcile --json output", err)
		}
	}
	status, err := s.in(worktree, "git", "status", "--porcelain")
	if err == nil {
		changed, err = readmes(status)
	}
	if err != nil || len(changed) == 0 || v.Bool("dry-run") {
		return applied.Applied, changed, err
	}
	if _, err = s.in(worktree, "git", append([]string{"add", "--"}, changed...)...); err == nil {
		_, err = s.in(worktree, "git", "commit", "-m", prTitle+" "+time.Now().Format("2006-01-02"))
	}
	if err == nil {
		err = s.carry(worktree, open, v.Int("issue"), applied.Applied)
	}
	return applied.Applied, changed, err
}

// carry updates the open pull request, or opens the one there is to be.
func (s *steps) carry(worktree string, open bool, issue int, flipped []flip) error {
	if !open {
		body := filepath.Join(worktree, ".reconcile-pr-body")
		if err := os.WriteFile(body, []byte(prBody(issue, flipped)), 0o600); err != nil {
			return kit.Unverifiable("cannot write the PR body file", err)
		}
		out, err := s.in(worktree, "deskpr", "create", "--title", prTitle, "--body-file", body)
		if err != nil || !strings.Contains(out, "noop: open PR already exists") {
			return err
		}
	}
	_, err := s.in(worktree, "deskpr", "update")
	return err
}

func prBody(issue int, flipped []flip) string {
	rows := "No rows flipped in this run.\n"
	if len(flipped) > 0 {
		rows = "Flipped:\n"
	}
	for _, f := range flipped {
		rows += fmt.Sprintf("- `%s`: %s\n", f.ID, f)
	}
	return prTitle + "\n\nAutomated board reconcile. Flips merged briefs' Status cells `todo`/`in-progress` -> `implemented` from a real merged-PR " +
		"witness, via `statusgen reconcile --backfill --apply`. Only stream README Status cells change; Verified/Reviewed and every other cell " +
		"are preserved byte-for-byte.\n\n" + rows + "\n" + fmt.Sprintf("Issue: #%d\n", issue)
}

var streamReadme = regexp.MustCompile(`^docs/streams/(?s:[^/]+)/README\.md$`)

// readmes lists what a reconcile changed, and refuses anything but stream READMEs.
func readmes(status string) ([]string, error) {
	var ours, foreign []string
	for _, line := range strings.Split(status, "\n") {
		if strings.TrimSpace(line) == "" || len(line) < 4 {
			continue
		}
		path := strings.TrimSpace(line[3:])
		if _, to, renamed := strings.Cut(path, " -> "); renamed {
			path = to
		}
		if path = strings.Trim(path, `"`); streamReadme.MatchString(path) {
			ours = append(ours, path)
		} else {
			foreign = append(foreign, path)
		}
	}
	if len(foreign) > 0 {
		slices.Sort(foreign)
		return nil, kit.Refused("refused: reconcile changed non-README paths — a reconcile writes ONLY stream README Status cells, so these are not " +
			"reconcile output and will not be committed: " + strings.Join(foreign, ", "))
	}
	slices.Sort(ours)
	return slices.Compact(ours), nil
}

func isolated(root, worktree string) error {
	if strings.TrimSpace(worktree) == "" {
		return kit.Refused("refused: no worktree path — deskreconcile runs in an isolated linked worktree, never in place")
	}
	if !filepath.IsAbs(worktree) {
		return kit.Refused("refused: worktree path " + worktree + " is not absolute — a relative worktree resolves against whatever directory the process happens to be in")
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return kit.Unverifiable("cannot resolve the target checkout path", err)
	}
	if worktree, err = filepath.Abs(worktree); err != nil {
		return kit.Unverifiable("cannot resolve the worktree path", err)
	}
	if worktree == absRoot || strings.HasPrefix(worktree, absRoot+string(filepath.Separator)) {
		return kit.Refused("refused: the reconcile worktree " + worktree + " is inside the target checkout " + absRoot + " — that is a shared-checkout write under another name")
	}
	return nil
}

// lastTwo is the owner/name at the end of a remote URL's path, or "".
func lastTwo(remote string) string {
	s := strings.TrimSuffix(strings.TrimSpace(remote), ".git")
	if _, rest, ok := strings.Cut(s, "://"); ok {
		_, s, _ = strings.Cut(rest, "/")
	} else if _, path, ok := strings.Cut(s, ":"); ok {
		s = path
	}
	parts := strings.Split(strings.Trim(s, "/"), "/")
	n := len(parts)
	if n < 2 || parts[n-2] == "" || parts[n-1] == "" {
		return ""
	}
	return parts[n-2] + "/" + parts[n-1]
}
