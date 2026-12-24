package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// area is the part of a repository that a human has opted in to the lane.
type area struct{ repo, glob, login string }

func (a area) String() string { return a.repo + ":" + a.glob + ":" + a.login }

type config struct {
	areas        []area
	ejectLine    int
	floor        float64 // of the first-pass yield
	dailyCap     int
	signOffIssue int // 0 when not set
}

func (c config) areasIn(repo string) (out []area) {
	for _, a := range c.areas {
		if strings.EqualFold(a.repo, repo) {
			out = append(out, a)
		}
	}
	return out
}

const rulingsGlob = "docs/streams/**/rulings.md"

var (
	briefGlobs = []string{"docs/streams/**/brief-*.md"}
	neverGlobs = []string{rulingsGlob, ".assay-surfaces", "**/.assay-surfaces", "CLAUDE.md", "**/CLAUDE.md", "AGENTS.md", "**/AGENTS.md",
		"**/SKILL.md", ".claude/**", "**/.claude/**", ".mcp.json", "**/.mcp.json"}

	repoSlug = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
)

func anyGlob(globs []string, path string) bool {
	return slices.ContainsFunc(globs, func(g string) bool { return change.MatchGlob(g, path) })
}

const closed = "refused: config — the lane is CLOSED: no ASSAY_AUTOAPPROVE_* key is set in the roster (the shipped state). Nothing is admitted, " +
	"ejected or merged."

// loadConfig reads the lane's settings from the roster. Without any of them the lane is closed.
func loadConfig() (c config, problem string) {
	roster := kit.EffectiveConfig()
	raw := roster.AutoLaneRaw
	get := func(key string) string { return strings.TrimSpace(raw[key]) }
	var missing []string
	keys := []string{kit.EnvAutoApproveAreas, kit.EnvAutoApproveEjectLine, kit.EnvAutoApproveFPYFloor, kit.EnvAutoApproveDailyCap}
	for _, key := range keys {
		if get(key) == "" {
			missing = append(missing, key)
		}
	}
	if len(raw) == 0 {
		return c, closed
	}
	if !roster.Configured() {
		return c, "the trust roster is not configured, so no opt-in login can be checked — the lane is closed"
	}
	if len(missing) == len(keys) {
		return c, closed
	}
	if missing != nil {
		return c, "refused: partial lane config — " + strings.Join(missing, ", ") + " unset. The lane opens only with all four keys set; " +
			"a subset is never read as a partial lane"
	}
	var err error
	line := get(kit.EnvAutoApproveEjectLine)
	if c.ejectLine, err = strconv.Atoi(line); err != nil || c.ejectLine < 0 || c.ejectLine >= len(signals) {
		return c, fmt.Sprintf("refused: %s=%q must be an integer in [0, %d] — a line at or above the signal count could never be exceeded, "+
			"which switches the ejector off", kit.EnvAutoApproveEjectLine, line, len(signals)-1)
	}
	floor := get(kit.EnvAutoApproveFPYFloor)
	if c.floor, err = strconv.ParseFloat(floor, 64); err != nil || !(c.floor > 0 && c.floor <= 1) {
		return c, fmt.Sprintf("refused: %s=%q must be a decimal in (0, 1] — a floor of 0 never fires, which switches the kill signal off",
			kit.EnvAutoApproveFPYFloor, floor)
	}
	daily := get(kit.EnvAutoApproveDailyCap)
	if c.dailyCap, err = strconv.Atoi(daily); err != nil || c.dailyCap < 1 || c.dailyCap > 100 {
		return c, fmt.Sprintf("refused: %s=%q must be an integer in [1, 100]", kit.EnvAutoApproveDailyCap, daily)
	}
	for _, entry := range kit.SplitList(get(kit.EnvAutoApproveAreas)) {
		a, err := parseArea(entry)
		if err != nil {
			return c, fmt.Sprintf("refused: %s entry %q: %v", kit.EnvAutoApproveAreas, kit.StripControl(entry), err)
		}
		if !kit.IsAllowedRepo(a.repo) {
			return c, fmt.Sprintf("refused: area repo not allowed: %s entry %q names %s, which is not in %s",
				kit.EnvAutoApproveAreas, a, a.repo, kit.EnvAllowedRepos)
		}
		if kit.LooksLikeBot(a.login) || !kit.IsBlessAuthority(a.login) && !kit.TrustedHumanAuthor(a.login) {
			return c, fmt.Sprintf("refused: opt-in login not trusted: %s entry %q names %s, which is neither the blessing authority nor a "+
				"trusted human — an area only a human may opt in", kit.EnvAutoApproveAreas, a, kit.StripControl(a.login))
		}
		if !slices.ContainsFunc(c.areas, func(b area) bool { return strings.EqualFold(a.String(), b.String()) }) {
			c.areas = append(c.areas, a)
		}
	}
	if c.areas == nil {
		return c, "refused: " + kit.EnvAutoApproveAreas + " names no entries"
	}
	if thread, ok := raw[kit.EnvAutoApproveSignOff]; ok {
		thread = strings.TrimSpace(thread)
		if c.signOffIssue, err = strconv.Atoi(thread); err != nil || c.signOffIssue <= 0 || thread[0] == '+' {
			return c, fmt.Sprintf("refused: %s=%q must be the positive issue or PR number of the one thread the acceptance comment sits on",
				kit.EnvAutoApproveSignOff, kit.StripControl(thread))
		}
	}
	return c, ""
}

func parseArea(entry string) (a area, err error) {
	repo, rest, _ := strings.Cut(entry, ":")
	split := strings.LastIndex(rest, ":")
	if split < 0 {
		return a, errors.New("want <owner>/<repo>:<glob>:<login>")
	}
	a = area{strings.TrimSpace(repo), strings.TrimSpace(rest[:split]), strings.TrimSpace(rest[split+1:])}
	if !repoSlug.MatchString(a.repo) {
		return a, fmt.Errorf("repo %q is not a full owner/name slug (a pattern is never an area)", a.repo)
	}
	if a.login == "" || strings.ContainsAny(a.login, " \t/") {
		return a, fmt.Errorf("login %q is not a login", a.login)
	}
	return a, checkGlob(a.glob)
}

func checkGlob(g string) error {
	if g == "" {
		return errors.New("empty glob")
	}
	if g[0] == '/' || g[0] == '!' {
		return fmt.Errorf("glob %q: a leading '/' or '!' is outside the .assay-surfaces subset", g)
	}
	if strings.ContainsAny(g, "?[]{}\\ \t,") {
		return fmt.Errorf("glob %q uses syntax outside the .assay-surfaces subset (only '*' and a whole-segment '**')", g)
	}
	segments := strings.Split(strings.TrimSuffix(g, "/"), "/")
	for _, s := range segments {
		if s == "" || s == "." || s == ".." {
			return fmt.Errorf("glob %q has an empty or relative segment", g)
		}
		if strings.Contains(s, "**") && s != "**" {
			return fmt.Errorf("glob %q: '**' is only valid as a whole segment", g)
		}
	}
	if strings.Contains(segments[0], "*") {
		return fmt.Errorf("glob %q starts matching at the repo root — an area must name a literal first segment", g)
	}
	if strings.Count(g, "**") > 3 {
		return fmt.Errorf("glob %q carries more than three '**' segments", g)
	}
	return nil
}

// samples are paths that a pattern matches, to test two patterns against each other.
func samples(glob string) (out []string) {
	paths := [][]string{nil}
	for s := range strings.SplitSeq(strings.Trim(glob, "/"), "/") {
		choices := [][]string{{s}}
		if s == "**" {
			choices = [][]string{{}, {"x"}, {"x", "y"}}
		} else if strings.Contains(s, "*") {
			choices[0][0] = strings.ReplaceAll(s, "*", "x")
			if bare := strings.ReplaceAll(s, "*", ""); bare != "" {
				choices = append(choices, []string{bare})
			}
		}
		var next [][]string
		for _, p := range paths {
			for _, c := range choices {
				next = append(next, slices.Concat(p, c))
			}
		}
		paths = next[:min(len(next), 512)]
	}
	for _, p := range paths {
		if path := strings.Join(p, "/"); path != "" && !slices.Contains(out, path) {
			out = append(out, path)
		}
	}
	return out
}

// overlap finds a path that both patterns match, or "".
func overlap(a, b string) string {
	for _, pair := range [][2]string{{a, b}, {b, a}} {
		for _, s := range samples(pair[0]) {
			if change.MatchGlob(pair[1], s) {
				return s
			}
		}
	}
	return ""
}

// surfaceProblem refuses areas that reach into what the repository declares as its core surface.
func (c config) surfaceProblem(repo string, surfaces []string) string {
	for _, a := range c.areasIn(repo) {
		for _, s := range surfaces {
			if path := overlap(a.glob, s); path != "" {
				return fmt.Sprintf("refused: area overlaps declared surface: entry %q overlaps .assay-surfaces glob %q (both match %q)", a, s, path)
			}
		}
	}
	return ""
}

// areaProblem refuses areas that could let in a path that the lane must never merge.
func (c config) areaProblem(repo string) string {
	areas := c.areasIn(repo)
	for _, a := range areas {
		for _, s := range samples(a.glob) {
			if change.PathRisk(repo, []string{s}) != "" {
				return fmt.Sprintf("refused: area matches a risk-classed path: entry %q matches %q, which the risk classifier classes (or "+
					"could not classify) for %s", a, s, repo)
			}
		}
	}
	for _, a := range areas {
		for _, g := range briefGlobs {
			if path := overlap(a.glob, g); path != "" {
				return fmt.Sprintf("refused: area can admit a stream brief file: entry %q matches %q", a, path)
			}
		}
	}
	for _, a := range areas {
		const never = "refused: area can admit a never-admit path: entry %q matches %q "
		for _, g := range neverGlobs {
			if path := overlap(a.glob, g); path != "" {
				return fmt.Sprintf(never+"(a rulings register, .assay-surfaces or an agent-instruction file)", a, path)
			}
		}
		for _, s := range append([]string{""}, samples(a.glob)...) {
			path := strings.TrimPrefix(s+"/rulings.md", "/")
			if change.MatchGlob(a.glob, path) && change.MatchGlob(rulingsGlob, path) {
				return fmt.Sprintf(never+"(a rulings register — a lane merge could edit its own enactment line)", a, path)
			}
		}
	}
	return ""
}

func (l *lane) configure() error {
	problem := ""
	if l.config, problem = loadConfig(); problem == closed {
		return kit.Refused(closed)
	}
	if err := l.refuseConfig(problem); err != nil {
		return err
	}
	if data, err := os.ReadFile(filepath.Join(l.root, ".assay-surfaces")); err == nil {
		if err := l.refuseConfig(l.surfaceProblem(l.slug, change.ParseSurfaces(data))); err != nil {
			return err
		}
	}
	var repos []string
	for _, a := range l.areas {
		repos = append(repos, strings.ToLower(a.repo))
	}
	slices.Sort(repos)
	for _, repo := range slices.Compact(repos) {
		if err := l.refuseConfig(l.areaProblem(repo)); err != nil {
			return err
		}
	}
	l.ok("config", ": %d area(s), eject line %d, fpy floor %.2f, daily cap %d", len(l.areas), l.ejectLine, l.floor, l.dailyCap)
	return nil
}

func (l *lane) refuseConfig(problem string) error {
	if problem == "" {
		return nil
	}
	l.log("autolane:config", kit.ResultRefused, problem)
	return kit.Refused(problem)
}
