package board

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// The issue scan gives every open issue that nobody handles a placeholder on the board, and puts the placeholders of
// issues that are settled away.

const (
	scanStream  = "issue-loop"
	scanDir     = "docs/streams/" + scanStream
	scanReadme  = scanDir + "/README.md"
	archiveName = "done"
	streamHead  = "---\nstream: " + scanStream + "\nstatus: active\npriority: P2\ntrack: platform\n---\n\n# " + scanStream + "\n\n"
	briefTable  = "## Briefs\n\n| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|-------|------|--------|--------|----------|----------|\n"
	scanIntro   = "Placeholders for open issues, written by the `statusgen` issue scan. Each\n" +
		"placeholder file stands for one issue, and the issue body is the spec. Retired\n" +
		"placeholders move to `done/`. The scanner writes this README only when it is absent\n" +
		"and never rewrites it, so it may be edited freely.\n\n"
)

func emitNotices(notices []string) {
	slices.Sort(notices)
	for _, n := range notices {
		fmt.Fprintln(os.Stderr, "NOTICE:", n)
	}
}

// sharedCheckout is why the root may not be written by a scan: it is a repository's main checkout.
func (v *View) sharedCheckout() string {
	if truthy(os.Getenv("STATUSGEN_SCAN_PRIMARY_OK")) {
		return ""
	}
	root, err := filepath.Abs(v.root)
	if err != nil {
		return ""
	}
	where := func(which string) string {
		out, err := exec.Command("git", "-C", root, "rev-parse", "--"+which).Output()
		if err != nil {
			return ""
		}
		dir := strings.TrimSpace(string(out))
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(root, dir)
		}
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		return filepath.Clean(dir)
	}
	own := where("absolute-git-dir")
	if own == "" || where("git-common-dir") != own {
		return ""
	}
	return fmt.Sprintf("--root %s is the PRIMARY checkout of its repository (git dir == git common dir), not an isolated linked worktree.\n--scan-issues writes under the root (placeholder files, close-out and un-block edits in docs/streams/%s/ — --dry-run included), and against a live shared checkout that leaves uncommitted dirt and lets a stale base resurrect superseded placeholder content (2026-08-13 incident).\nSanctioned flow: git fetch origin && git worktree add <abs-sibling-path> -b <branch> refs/remotes/origin/main, run the scan there, then commit docs/streams/%s/ and open a draft PR.\nA HUMAN deliberately scanning a primary checkout (e.g. a fresh dedicated clone) can override with %s=1.", root, scanStream, scanStream, "STATUSGEN_SCAN_PRIMARY_OK")
}

type newPlaceholder struct {
	repo, path, rel, gate, content string
	issue                          int
}

// closeOut is one change to a placeholder that exists: retire, retire-label, sweep or reactivate.
type closeOut struct {
	repo, path, dest, action, gate string
	issue                          int
	labels                         []string
}

var closeOutWords = map[string]struct{ why, done, resolved string }{
	"retire":       {"issue closed", "retired", "issue-close"},
	"retire-label": {"gained excluded label", "retired (label-excluded)", "label-excluded"},
	"sweep":        {"already retired — archived to done/", "archived", ""},
	"reactivate":   {"issue open, no longer excluded", "reactivated", ""},
}

func (v *View) placeholderName(repo string, issue int) string {
	name := fmt.Sprintf("issue-%d", issue)
	if v.cfg.HomeRepo == "" || repo != v.cfg.HomeRepo {
		name = repo[strings.LastIndex(repo, "/")+1:] + "-" + name
	}
	return name
}

func flowList(items []string) string {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, it := range items {
		seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: it})
	}
	out, err := yaml.Marshal(seq)
	if err != nil {
		quoted := make([]string, len(items))
		for i, it := range items {
			quoted[i] = strconv.Quote(it)
		}
		return "[" + strings.Join(quoted, ", ") + "]"
	}
	return strings.TrimRight(string(out), "\n")
}

func issueLabels(i forgeIssue) (out []string) {
	for _, l := range i.Labels {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func (v *View) newPlaceholder(repo string, i forgeIssue) newPlaceholder {
	name, labels := v.placeholderName(repo, i.Number), issueLabels(i)
	p := newPlaceholder{repo: repo, issue: i.Number, rel: scanDir + "/" + name + ".md", gate: v.placeholderGate(labels, i.Title)}
	p.path = v.path(p.rel)
	shown := ""
	if len(labels) > 0 {
		shown = "labels: " + flowList(labels) + "\n"
	}
	p.content = fmt.Sprintf("---\nschema: placeholder-v1\nbrief: %s/%s\nissue: %d\nrepo: %s\nwave: 0\nstatus: todo\ngate: %s\n%s---\n\n"+
		"See issue #%d — the issue body is the spec.\n\nIntake: classification-needed until an accountable handoff companion is recorded.\n",
		scanStream, name, i.Number, repo, p.gate, shown, i.Number)
	return p
}

func issueKey(repo string, n int) string { return fmt.Sprintf("%s#%d", repo, n) }

// knownPlaceholders maps every issue on the board, or in an archive of it, to its live placeholders.
func (v *View) knownPlaceholders() map[string][]*Placeholder {
	known := map[string][]*Placeholder{}
	for _, s := range v.streams {
		for _, p := range s.Placeholders {
			known[issueKey(p.Repo, p.Issue)] = append(known[issueKey(p.Repo, p.Issue)], p)
		}
	}
	for _, p := range v.archivedIssues("") {
		known[issueKey(p.Repo, p.Issue)] = slices.Clip(known[issueKey(p.Repo, p.Issue)])
	}
	return known
}

// archivedIssues are the placeholders under done/ of one repository, or of every one.
func (v *View) archivedIssues(repo string) (out []*Placeholder) {
	for _, s := range v.streams {
		for _, path := range v.placeholderFiles(filepath.Join(s.Dir, archiveName)) {
			if p, err := v.readPlaceholder(path); err == nil && p != nil && (repo == "" || p.Repo == repo) {
				out = append(out, p)
			}
		}
	}
	return out
}

// issueSet is one repository's open issues, sorted into those a scan leaves alone and why.
type issueSet struct {
	repo                string
	open                map[int]forgeIssue
	excluded, addressed map[int]bool
}

func newIssueSet(repo string, issues []forgeIssue) *issueSet {
	set := &issueSet{repo, map[int]forgeIssue{}, map[int]bool{}, map[int]bool{}}
	for _, i := range issues {
		set.open[i.Number] = i
		set.excluded[i.Number] = readLabels(i.Labels).Excluded
	}
	return set
}

// closeOuts is what the open issues ask of the placeholders there are. held may refuse to bring one back; keep, when
// given, hears of those that closing or labels do not settle.
func (v *View) closeOuts(set *issueSet, held func(int, string) bool, keep func(int)) (out []closeOut) {
	back := func(p *Placeholder, dest string) {
		if held(p.Issue, "reactivated") {
			return
		}
		i := set.open[p.Issue]
		labels := issueLabels(i)
		out = append(out, closeOut{repo: set.repo, issue: i.Number, path: p.Path, action: "reactivate", dest: dest,
			gate: v.placeholderGate(labels, i.Title), labels: labels})
	}
	for _, s := range v.streams {
		for _, p := range s.Placeholders {
			if p.Repo != set.repo {
				continue
			}
			_, open := set.open[p.Issue]
			c := closeOut{repo: set.repo, issue: p.Issue, path: p.Path, dest: filepath.Join(filepath.Dir(p.Path), archiveName, filepath.Base(p.Path))}
			done, gone := p.Status == "done", !open || set.excluded[p.Issue]
			switch {
			case !done && gone && keep != nil && p.intake.State != "observed":
				keep(p.Issue)
				continue
			case done && (gone || set.addressed[p.Issue]):
				c.action = "sweep"
			case !open:
				c.action = "retire"
			case gone:
				c.action = "retire-label"
			case done:
				back(p, "")
				continue
			default:
				continue
			}
			out = append(out, c)
		}
	}
	for _, p := range v.archivedIssues(set.repo) {
		if _, open := set.open[p.Issue]; open && !set.excluded[p.Issue] && !set.addressed[p.Issue] {
			back(p, filepath.Join(filepath.Dir(filepath.Dir(p.Path)), filepath.Base(p.Path)))
		}
	}
	return out
}

// reactivatedGate never lowers what the file says to what the labels say.
func (v *View) reactivatedGate(c closeOut) string {
	if p, err := v.readPlaceholder(c.path); err != nil || p == nil || p.Gate != "model" {
		return "human"
	}
	return c.gate
}

func (v *View) closeOutLine(c closeOut) string {
	gate := ""
	if c.action == "reactivate" && c.gate != "" {
		gate = ", gate:" + v.reactivatedGate(c)
	}
	return fmt.Sprintf("%s  (%s#%d, %s%s)", v.rel(c.path), c.repo, c.issue, closeOutWords[c.action].why, gate)
}

// ScanOptions are the settings of --scan-issues.
type ScanOptions struct {
	DryRun            bool
	Judgments, Target string
}

func refuseScan(mode, why string) int {
	fmt.Fprintf(os.Stderr, "statusgen --%s REFUSED: %s\n", mode, why)
	return 2
}

type skippedRepo struct{ repo, why string }

func (v *View) planScan() (plans []newPlaceholder, outs []closeOut, notices []string, skipped []skippedRepo) {
	note := func(format string, a ...any) { notices = append(notices, fmt.Sprintf("scan-issues: "+format, a...)) }
	known := v.knownPlaceholders()
	for _, repo := range v.cfg.ScanRepos {
		issues, err := openIssues(repo)
		if err != nil {
			skipped = append(skipped, skippedRepo{repo, err.Error()})
			note("%s skipped — %v", repo, err)
			continue
		}
		held := func(issue int, action string) bool {
			h := v.labelHold(repo, issue)
			if h.clause != "" {
				addOnce(&notices, fmt.Sprintf("scan-issues: %s#%d NOT %s — %s: %s", repo, issue, action, h.clause, h.detail))
			}
			return h.clause != ""
		}
		set := newIssueSet(repo, issues)
		for _, i := range issues {
			labels, to := issueLabels(i), readLabels(i.Labels)
			set.addressed[i.Number] = to.Role != "" || to.Unknown
			if to.Unknown {
				note("%s#%d held: unknown addressee; no ordinary scan action", repo, i.Number)
			} else if to.Role != "" {
				note("%s#%d held in %s inbox; no ordinary scan action", repo, i.Number, to.Role)
			}
			if to.Excluded || set.addressed[i.Number] {
				continue
			}
			if on, there := known[issueKey(repo, i.Number)]; there {
				for _, p := range on {
					if p.Status != "done" && p.Gate == "model" && v.placeholderGate(labels, i.Title) == "human" {
						note("%s#%d derives gate: human but placeholder %s reads gate: model — the scan does not change it; "+
							"set gate: human in the file by hand", repo, i.Number, v.rel(p.Path))
					}
				}
				continue
			}
			if !v.cfg.Configured() || !v.cfg.Logins[strings.ToLower(i.AuthorLogin)] {
				blessed, err := v.issueBlessed(repo, i.Number)
				if err != nil {
					note("%s#%d NOT created — trust gate unverifiable: %v", repo, i.Number, err)
				} else if !blessed {
					note("%s#%d quarantined (trust gate): author %q is not a trusted desk identity and no current blessing exists — "+
						"a comment from the configured blessing authority admits it", repo, i.Number, i.AuthorLogin)
				}
				if err != nil || !blessed {
					continue
				}
			}
			if p := v.newPlaceholder(repo, i); !exists(p.path) && !held(i.Number, "created") {
				plans = append(plans, p)
			}
		}
		outs = append(outs, v.closeOuts(set, held, func(issue int) {
			note("%s#%d retained: classification-needed; closure or labels do not discharge intake", repo, issue)
		})...)
	}
	slices.SortFunc(plans, func(a, b newPlaceholder) int { return byIssue(a.repo, a.issue, b.repo, b.issue) })
	slices.SortFunc(outs, func(a, b closeOut) int { return byIssue(a.repo, a.issue, b.repo, b.issue) })
	slices.SortFunc(skipped, func(a, b skippedRepo) int { return strings.Compare(a.repo, b.repo) })
	return plans, outs, notices, skipped
}

func byIssue(repoA string, a int, repoB string, b int) int {
	if c := strings.Compare(repoA, repoB); c != 0 {
		return c
	}
	return a - b
}

// ScanIssues plans the changes to the board that the open issues ask for, and makes them unless it is a dry run.
func (v *View) ScanIssues(o ScanOptions) int {
	if err := v.cfg.unconfigured(); err != nil {
		return refuseScan("scan-issues", err.Error())
	}
	if why := v.sharedCheckout(); why != "" {
		return refuseScan("scan-issues", why)
	}
	if err := v.load(); err != nil {
		return failed(1, err)
	}
	v.attachPlaceholders()
	unblocks, notices := v.planUnblock(issueComments)
	plans, outs, more, skipped := v.planScan()
	emitNotices(append(notices, more...))
	total := len(v.cfg.ScanRepos)
	if len(skipped) == 0 {
		fmt.Printf("scan-issues: read %d of %d configured repos (0 skipped)\n", total, total)
	} else {
		parts := make([]string, len(skipped))
		for i, s := range skipped {
			parts[i] = s.repo + " (" + s.why + ")"
		}
		fmt.Printf("scan-issues: read %d of %d configured repos — COULD-NOT-CHECK: %d skipped: %s\n",
			total-len(skipped), total, len(skipped), strings.Join(parts, "; "))
	}
	if o.DryRun {
		for _, u := range unblocks {
			fmt.Printf("would unblock %s  (%s#%d, newest non-bot comment %s > blockedAt %s)\n", u.Path, u.Repo, u.Issue,
				u.newest.Format(time.RFC3339), u.since.Format(time.RFC3339))
		}
		if _, err := os.Stat(v.path(scanReadme)); len(plans) > 0 && os.IsNotExist(err) {
			fmt.Printf("would create %s  (stream README)\n", scanReadme)
		}
		for _, p := range plans {
			fmt.Printf("would create %s  (%s#%d, gate:%s)\n", p.rel, p.repo, p.issue, p.gate)
		}
		for _, c := range outs {
			fmt.Printf("would %s %s\n", c.action, v.closeOutLine(c))
		}
		if len(unblocks)+len(plans)+len(outs)+len(skipped) == 0 {
			fmt.Println("scan-issues: no changes — nothing to create or retire")
		}
		return v.finishScan(o, len(skipped) > 0)
	}
	for _, u := range unblocks {
		if err := unblock(u.Path); err != nil {
			emitNotices([]string{fmt.Sprintf("scan-issues: failed to unblock %s — %v", u.Path, err)})
			continue
		}
		fmt.Printf("unblocked %s (newest non-bot comment %s > blockedAt %s)\n", u.Path, u.newest.Format(time.RFC3339), u.since.Format(time.RFC3339))
	}
	for _, c := range outs {
		if err := v.applyCloseOut(c); err != nil {
			return failed(1, err)
		}
		fmt.Printf("%s %s\n", closeOutWords[c.action].done, v.rel(c.path))
	}
	if len(plans)+len(outs)+len(skipped) == 0 {
		fmt.Println("scan-issues: no unhandled open issues — nothing to create or retire")
	}
	if err := v.create(plans, ""); err != nil {
		return failed(1, err)
	}
	return v.finishScan(o, len(skipped) > 0)
}

// create writes the new placeholders, and the stream's README when there is none yet.
func (v *View) create(plans []newPlaceholder, prefix string) error {
	if len(plans) == 0 {
		return nil
	}
	if err := os.MkdirAll(v.path(scanDir), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(v.path(scanReadme), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil && !os.IsExist(err) {
		return err
	}
	if err == nil {
		_, err = f.WriteString(streamHead + scanIntro + briefTable)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
		fmt.Printf("%screated %s\n", prefix, scanReadme)
	}
	for _, p := range plans {
		if err := os.WriteFile(p.path, []byte(p.content), 0o644); err != nil {
			return err
		}
		fmt.Printf("%screated %s\n", prefix, p.rel)
	}
	return nil
}

// editFront rewrites the frontmatter of a file's text line by line: edit gets each line of it with its key and returns
// what replaces it, and atEnd what goes in before the closing fence.
func editFront(content string, edit func(line, trimmed, key string) []string, atEnd func() []string) string {
	var out []string
	fences := 0
	for line := range strings.SplitSeq(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if fences == 2 || trimmed != "---" && fences == 0 {
			out = append(out, line)
			continue
		}
		if trimmed == "---" {
			if fences++; fences == 2 {
				out = append(out, atEnd()...)
			}
			out = append(out, line)
			continue
		}
		key, _, _ := strings.Cut(trimmed, ":")
		out = append(out, edit(line, trimmed, strings.Trim(strings.TrimSpace(key), `"'`))...)
	}
	return strings.Join(out, "\n")
}

func (v *View) applyCloseOut(c closeOut) error {
	rel := v.rel(c.path)
	raw, err := os.ReadFile(c.path)
	if err != nil {
		return fmt.Errorf("%s: %w", rel, err)
	}
	if c.action == "sweep" {
		return v.moveCloseOut(c, raw)
	}
	back, resolved := c.action == "reactivate", closeOutWords[c.action].resolved
	status, gate, labels := "done", "", ""
	if back {
		status, gate = "todo", "gate: "+v.reactivatedGate(c)
		if len(c.labels) > 0 {
			labels = "labels: " + flowList(c.labels)
		}
	}
	if resolved != "" {
		resolved = "resolved: " + resolved
	}
	seen, inBlock := map[string]bool{}, false
	line := func(s string) []string {
		if s == "" {
			return nil
		}
		return []string{s}
	}
	body := editFront(strings.ReplaceAll(string(raw), "\r\n", "\n"), func(text, trimmed, key string) []string {
		if inBlock && (strings.HasPrefix(text, " ") || strings.HasPrefix(text, "\t") || strings.HasPrefix(trimmed, "- ")) {
			return nil
		}
		inBlock = false
		name, value, keyed := strings.Cut(trimmed, ":")
		value = strings.TrimSpace(value)
		if keyed {
			seen[name] = true
		} else {
			name = ""
		}
		switch {
		case back && in(key, "handoff", "handoff-opened"):
			return nil
		case name == "status":
			return line("status: " + status)
		case name == "resolved":
			return line(resolved)
		case back && name == "gate":
			inBlock = strings.HasPrefix(value, ">") || strings.HasPrefix(value, "|")
			return line(gate)
		case back && name == "labels":
			inBlock = value == "" || strings.HasPrefix(value, "[") && !strings.Contains(value, "]")
			return line(labels)
		}
		return []string{text}
	}, func() (add []string) {
		for _, kv := range [][2]string{{"resolved", resolved}, {"gate", gate}, {"labels", labels}} {
			if !seen[kv[0]] {
				add = append(add, line(kv[1])...)
			}
		}
		return add
	})
	if !seen["status"] {
		return fmt.Errorf("%s: no status field found in frontmatter", rel)
	}
	return v.moveCloseOut(c, []byte(body))
}

// moveCloseOut writes a placeholder's new text where it now belongs, and its handoff record with it.
func (v *View) moveCloseOut(c closeOut, body []byte) error {
	wrap := func(err error) error {
		if err != nil {
			err = fmt.Errorf("%s: %w", v.rel(c.path), err)
		}
		return err
	}
	if c.dest == "" || c.dest == c.path {
		return wrap(os.WriteFile(c.path, body, 0o644))
	}
	if err := os.MkdirAll(filepath.Dir(c.dest), 0o755); err != nil {
		return wrap(err)
	}
	if strings.Contains(string(body), "\nhandoff:") {
		p, err := v.readPlaceholder(c.path)
		if err != nil {
			return err
		}
		if p != nil && p.Handoff != "" {
			if err := copyHandoff(filepath.Dir(c.path), filepath.Dir(c.dest), p.Handoff); err != nil {
				return err
			}
		}
	}
	if err := os.WriteFile(c.dest, body, 0o644); err != nil {
		return wrap(err)
	}
	return wrap(os.Remove(c.path))
}

func copyHandoff(from, to, name string) error {
	if filepath.Base(name) != name || !strings.HasSuffix(name, ".json") {
		return fmt.Errorf("invalid handoff companion filename")
	}
	raw, err := readBeside(from, name)
	if err != nil {
		return err
	}
	dir, err := os.OpenRoot(to)
	if err != nil {
		return err
	}
	defer dir.Close()
	switch there, err := dir.ReadFile(name); {
	case os.IsNotExist(err):
		return dir.WriteFile(name, raw, 0o600)
	case err != nil:
		return err
	case string(there) != string(raw):
		return fmt.Errorf("handoff archive collision; preserve both source records")
	}
	return nil
}

// readBeside reads a file of a directory without following a link out of it.
func readBeside(in, name string) ([]byte, error) {
	dir, err := os.OpenRoot(in)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return dir.ReadFile(name)
}

type unblockPlan struct {
	*Placeholder
	newest, since time.Time
}

// planUnblock finds the waiting placeholders whose issue the authority has answered.
func (v *View) planUnblock(comments func(string, int) ([]issueComment, error)) (plans []unblockPlan, notices []string) {
	for _, s := range v.streams {
		for _, p := range s.Placeholders {
			if p.Blocked == "" {
				continue
			}
			since, err := time.Parse(time.RFC3339, p.BlockedAt)
			if err != nil {
				notices = append(notices, fmt.Sprintf("scan-issues: cannot parse blockedAt for %s#%d (%q) — leaving blocked; fix the placeholder file", p.Repo, p.Issue, p.BlockedAt))
				continue
			}
			said, err := comments(p.Repo, p.Issue)
			if err != nil {
				notices = append(notices, fmt.Sprintf("scan-issues: unblock check for %s#%d skipped — %v", p.Repo, p.Issue, err))
				continue
			}
			var newest time.Time
			for _, c := range said {
				bot := c.User.Type == "Bot" || strings.HasSuffix(c.User.Login, "[bot]") || strings.Contains(c.Body, "<!-- desk-automation -->")
				if at, err := time.Parse(time.RFC3339, c.CreatedAt); err == nil && !bot && v.cfg.authority(c.User.Login, c.User.ID) && at.After(newest) {
					newest = at
				}
			}
			if newest.After(since) {
				plans = append(plans, unblockPlan{p, newest, since})
			}
		}
	}
	return plans, notices
}

func unblock(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	body := editFront(strings.ReplaceAll(string(raw), "\r\n", "\n"), func(line, trimmed, _ string) []string {
		if strings.HasPrefix(trimmed, "blocked:") || strings.HasPrefix(trimmed, "blockedAt:") {
			return nil
		}
		return []string{line}
	}, func() []string { return nil })
	return os.WriteFile(path, []byte(body), 0o644)
}
