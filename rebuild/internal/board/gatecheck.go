package board

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// The decision-gate hold again, this time reading each recorded ruling on the forge. It serves a mode of its own,
// the corroboration of pull requests, and the sign-off that marks a brief done.

const briefRulingSpec = "lifecycle-v1 §4.5; registers-v1 §7.5"

type gateVerdict struct {
	board, detail string
	refused       bool
}

func (g gateVerdict) String() string {
	if g.refused {
		return g.board + " REFUSED — " + g.detail
	}
	return g.board + " RULED — " + g.detail
}

func gateRefused(vs []gateVerdict) bool {
	return slices.ContainsFunc(vs, func(g gateVerdict) bool { return g.refused })
}

func boardRefused(format string, a ...any) []gateVerdict {
	return []gateVerdict{{"(board)", fmt.Sprintf(format, a...) + " — fail-closed (" + gateSpec + ")", true}}
}

// reviewedRepo is this repository on the forge the reviewer role is bound to, or "".
func (v *View) reviewedRepo() string {
	repo := repoOn(v.git.line("remote", "get-url", "origin"), v.cfg.rosterHost())
	if v.cfg.rosterHost() == "" || v.cfg.reviewerForge() != "gitlab" && !repoSlugRe.MatchString(repo) {
		return ""
	}
	return repo
}

// plainOrigin says what kind of address a repository can be read from.
func plainOrigin(host string) string {
	if host == "" {
		return "the roster's forge host could not be read"
	}
	return "origin must be the repository's plain https or ssh address on " + host
}

// gateJudge reads the rulings of one board change; markers and subjects are resolved with the registry at rev.
type gateJudge struct {
	*rulings
	rev     string
	aliases func() []string
}

func (v *View) gateJudge(repo, rev string) gateJudge {
	registry := func() (*aliasRegistry, error) { return v.aliasesAt(rev) }
	return gateJudge{v.rulings(repo), rev, func() []string {
		return once(v, "gate aliases "+rev+" "+repo, func() []string {
			reg, err := registry()
			if err != nil {
				fmt.Fprintf(os.Stderr, "statusgen: decision-gate: could-not-check: alias registry unreadable, "+
					"decision-gate markers are matched by repository name only: %v\n", err)
				return nil
			}
			return reg.names(repo)
		})
	}}
}

func (j gateJudge) registry() (*aliasRegistry, error) { return j.v.aliasesAt(j.rev) }

func (j gateJudge) judge(faults []gateFault) (out []gateVerdict) {
	if slices.ContainsFunc(faults, func(f gateFault) bool { return f.ruled != nil }) {
		j.github()
		j.aliases()
	}
	for _, f := range faults {
		say := func(refused bool, format string, a ...any) {
			out = append(out, gateVerdict{f.board, fmt.Sprintf(format, a...), refused})
		}
		if f.ruled == nil {
			say(true, "this change %s, but %s (%s)", f.what, f.missing, gateSpec)
			continue
		}
		if j.repo == "" {
			say(true, "this change %s; the repository could not be determined from the origin remote, so the ruling link %s cannot be checked against it (%s)",
				f.what, f.ruled.ruling, gateSpec)
			continue
		}
		var names, ids []string
		for _, g := range append([]*gateRecord{f.gateRecord}, f.was...) {
			for _, n := range g.names {
				addOnce(&names, n)
			}
			if g.brief != "" {
				addOnce(&ids, g.brief)
			}
		}
		if found := j.findBrief(f.ruled, f.ruled.ruling, names, ids, j.aliases(), j.registry); found.stands() {
			say(false, "ruled by %s (%s)", found.author, found.detail)
		} else {
			say(true, "this change %s; the recorded ruling %s does not stand as a human ruling on decision issue #%d: %s — %s (%s)",
				f.what, f.ruled.ruling, f.ruled.issue, found.reason, found.detail, gateSpec)
		}
	}
	return out
}

// newLinks reads every ruling link the change adds to a brief, whether or not it moves the brief.
func (j gateJudge) newLinks(base, head gateBoard) (out []gateVerdict) {
	files := func(g *gateRecord) string {
		if g == nil {
			return ""
		}
		of := slices.DeleteFunc(slices.Clone(g.prints), func(p string) bool { return strings.HasPrefix(p, "row ") })
		slices.Sort(of)
		return strings.Join(of, "\n")
	}
	for _, k := range head.keys() {
		h, b := head[k], base[k]
		if h.scope() || h.path == "" || h.unreadable != "" || b != nil && b.print() == h.print() {
			continue
		}
		refuse := func(format string, a ...any) {
			out = append(out, gateVerdict{h.board, h.path + ": " + fmt.Sprintf(format, a...) + " (" + briefRulingSpec + ")", true})
		}
		link, wellFormed := parseRuling(h.ruling)
		switch {
		case h.garbled:
			if files(b) != files(h) {
				refuse("the brief's frontmatter does not parse, so whether this change adds a ruling link cannot be judged — fail-closed")
			}
			continue
		case h.ambiguous != "":
			for _, l := range h.links {
				if b == nil || !slices.Contains(b.links, l) {
					refuse("this change cites ruling: %s on board id %s, which resolves to more than one record (%s), so no single brief's decision issue "+
						"can bind the link — fail-closed", l, h.board, h.ambiguous)
					break
				}
			}
			continue
		case h.ruling == "" || !addsLink(base, head, h):
			continue
		case h.issue == 0:
			refuse("this change cites ruling: %s, but no decision issue is recorded (frontmatter decision-issue: is absent), so the link has no issue to rule on",
				h.ruling)
			continue
		case !wellFormed:
			refuse("this change cites ruling: %q, which is not an issue-comment URL of the form %s — %s", h.ruling, rulingForms, rulingMalformed)
			continue
		case link.issue != h.issue:
			refuse("this change cites ruling: %s, a comment on #%d, not on the recorded decision issue #%d — %s", h.ruling, link.issue, h.issue, rulingElsewhere)
			continue
		case j.repo == "":
			refuse("this change cites ruling: %s; the repository could not be determined from the origin remote, so the link cannot be resolved — %s",
				h.ruling, rulingUnresolvable)
			continue
		}
		var ids []string
		if h.brief != "" {
			ids = []string{h.brief}
		}
		if found := j.findBrief(h, h.ruling, h.names, ids, j.aliases(), j.registry); found.stands() {
			out = append(out, gateVerdict{h.board, fmt.Sprintf("%s: ruling: link added or changed by this change, ruled by %s (%s)", h.path, found.author, found.detail), false})
		} else {
			refuse("this change cites ruling: %s, which does not stand as a human ruling on decision issue #%d: %s — %s", h.ruling, h.issue, found.reason, found.detail)
		}
	}
	return out
}

// addsLink is whether no brief at the base carried this link: neither the same one, nor one this change renumbers.
func addsLink(base, head gateBoard, h *gateRecord) bool {
	had := func(g *gateRecord) bool {
		return g.path != "" && g.ambiguous == "" && g.unreadable == "" && !g.garbled && g.ruling == h.ruling && g.issue == h.issue
	}
	if b := base[h.key]; b != nil && b.path != "" {
		return !had(b)
	}
	for _, k := range base.keys() {
		if (head[k] == nil || head[k].path == "") && had(base[k]) {
			return false
		}
	}
	return true
}

func (v *View) gateSince(repo, rev string, links bool) (out []gateVerdict) {
	was, err := v.gatesAt(rev)
	if err != nil {
		return boardRefused("the board at the base %s could not be read (%v), so no gate: human brief's move or ruling link can be judged", rev, err)
	}
	head, j := v.gatesOnDisk("", nil), v.gateJudge(repo, rev)
	var added []gateVerdict
	if links {
		added = j.newLinks(was, head)
	}
	return append(v.gateJudge(repo, rev).judge(judgeGates(was, head)), added...)
}

// gateOf judges the board change of a checked-out pull request.
func (p *pullRequest) gateOf() []gateVerdict {
	base := p.mergeBase()
	if base == "" {
		if slices.ContainsFunc(p.files, func(f pullFile) bool { return onBoard(f.Name) || onBoard(f.Was) }) {
			return boardRefused("the PR merge-base could not be resolved, so the status moves this PR makes to gate: human briefs cannot be judged; " +
				"the exact ref refs/remotes/origin/<base> must exist (fetch the base branch, fetch-depth: 0)")
		}
		n, err := p.count()
		if err != nil {
			return boardRefused("the PR merge-base could not be resolved and the forge's changed-file count could not be read (%v), "+
				"so a listing that names no board file cannot be shown complete", err)
		}
		if n != len(p.files) {
			return boardRefused("the PR merge-base could not be resolved and the forge listed %d of the PR's %d changed files, "+
				"so a truncated listing cannot show the PR leaves the board untouched", len(p.files), n)
		}
		return nil
	}
	top, err := p.v.top()
	if err != nil {
		return boardRefused("the repository top level could not be resolved (%v)", err)
	}
	if len(p.files) > 0 {
		same, err := top.matches(base)
		if err != nil {
			return boardRefused("the working tree could not be compared with the PR merge-base (%v)", err)
		}
		if same {
			return boardRefused("the working tree is identical to the resolved merge-base %s while the forge lists %d changed file(s), "+
				"so that base cannot be the PR's base", base, len(p.files))
		}
	}
	return top.gateSince(p.repo, base, true)
}

func onBoard(p string) bool {
	return strings.HasPrefix(p, "docs/streams/") || strings.HasPrefix(p, "docs/archive/")
}

// top is the view of the whole repository this one is in.
func (v *View) top() (*View, error) {
	out, err := exec.Command("git", "-C", v.root, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return nil, fmt.Errorf("git rev-parse --show-toplevel: %w", err)
	}
	dir := strings.TrimSpace(string(out))
	if dir == "" {
		return nil, errors.New("git rev-parse --show-toplevel printed nothing")
	}
	return once(v, "top", func() *View { return NewView(filepath.FromSlash(dir), v.cfg, v.Options) }), nil
}

// matches is whether the working tree is exactly what a commit holds.
func (v *View) matches(rev string) (bool, error) {
	err := exec.Command("git", "-C", v.root, "diff", "--quiet", "--no-ext-diff", rev, "--").Run()
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("git diff --quiet %s: %w", rev, err)
	}
	return true, nil
}

func printGate(vs []gateVerdict) {
	fmt.Print("# decision-gate hold (" + gateSpec + `)
# Scope: a gate: human brief this change moves to implemented, verified or done,
# relabels away from human, or drops needs a recorded ruling: link to an unedited
# comment, on its decision issue, by a login mapped to a human (never a bot),
# whose own text names the brief by its board id. It confirms THAT a human
# decided, not what they decided. It is never applied at a PR's ready-flip.
# On a pull request, any brief whose ruling: link the PR adds or changes has
# that link resolved the same way, move or no move; an unresolvable link is refused.

`)
	if len(vs) == 0 {
		fmt.Println("no gate: human brief moved, relabelled or dropped — clean")
	}
	for _, g := range vs {
		fmt.Println(g)
	}
}

// DecisionGate judges pull requests, or the working tree against a base.
func (v *View) DecisionGate(prs, base string) int {
	if (strings.TrimSpace(prs) == "") == (strings.TrimSpace(base) == "") {
		return failed(2, errors.New("--decision-gate needs exactly one of --pr <N[,N...]> or --decision-gate-base <rev>"))
	}
	repo := v.reviewedRepo()
	var vs []gateVerdict
	if base != "" {
		out, err := exec.Command("git", "-C", v.root, "rev-parse", "--verify", "--quiet", strings.TrimSpace(base)+"^{commit}").Output()
		if rev := strings.TrimSpace(string(out)); err != nil || rev == "" {
			vs = boardRefused("the base %q does not resolve to a commit, so no status move can be judged", base)
		} else {
			vs = v.gateSince(repo, rev, false)
		}
	} else {
		if repo == "" || v.cfg.rosterHost() != "github.com" {
			return failed(1, fmt.Errorf("--decision-gate --pr: cannot determine the GitHub repository from the origin remote: %s", plainOrigin("github.com")))
		}
		for raw := range strings.SplitSeq(prs, ",") {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			n, err := strconv.Atoi(raw)
			if err != nil || n <= 0 {
				return failed(2, fmt.Errorf("invalid PR number %q", raw))
			}
			p, err := v.pullRequest(repo, n)
			if err != nil {
				return failed(1, fmt.Errorf("PR #%d: %v", n, err))
			}
			vs = append(vs, p.gateOf()...)
		}
	}
	printGate(vs)
	if gateRefused(vs) {
		return 1
	}
	return 0
}
