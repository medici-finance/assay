package main

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/claimref"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

//go:embed references/*.md
var references embed.FS

var kitFiles = map[string]string{
	"review":           "review-prompt",
	"verifier":         "verifier-prompt",
	"worker":           "worker-prompt",
	"worker-objective": "worker-prompt-objective",
}

var kitNames = kit.SortedKeys(kitFiles)

func kitText(name string) (string, error) {
	file, ok := kitFiles[lowered(name)]
	if !ok {
		return "", kit.Refused("unknown --kit " + name + " (want one of: " + strings.Join(kitNames, ", ") + ")")
	}
	return readKit(name, file)
}

func readKit(name, file string) (string, error) {
	b, err := references.ReadFile("references/" + file + ".md")
	if err != nil {
		return "", kit.Unverifiable("kit "+name+" is not embedded in this binary — it was built "+
			"without the clause set it advertises; do not dispatch on it", err)
	}
	text := strings.TrimSpace(string(b))
	if text == "" {
		return "", kit.Unverifiable("kit "+name+" is EMPTY — an agent dispatched with an empty "+
			"clause set looks like a successful dispatch and is not one", nil)
	}
	return text, nil
}

// cutter keeps the stretches of a kit that are for one lane, or one kind of run, by the marker lines around them.
type cutter struct {
	kit, by string
	names   []string
}

const (
	implementing = "implementing"
	shepherding  = "shepherding"
)

var (
	reviewKit = cutter{"review", "lane", reviewLanes}
	workerKit = cutter{"worker", "kind", []string{implementing, shepherding}}

	marker = regexp.MustCompile(`^<!-- (?:lane|kind):([a-z-]+):(begin|end) -->$`)
)

const (
	copyBegin = "<!-- common-clauses:begin -->"
	copyEnd   = "<!-- common-clauses:end -->"
)

// cut gives the kit for one name. The copy of the common clauses that a worker kit carries for its readers is left out. A
// review without a lane gets the correctness lane.
func (c cutter) cut(text, name string) (string, error) {
	if name == "" && c.by == "lane" {
		name = correctness
	} else if !slices.Contains(c.names, name) {
		why := c.kit + " kit has no " + c.by + " " + name
		if c.by == "lane" {
			why += " — want one of: " + strings.Join(c.names, ", ")
		}
		return "", kit.Unverifiable(why, nil)
	}
	bounds := " — do not dispatch on a kit whose " + c.by + " boundaries cannot be read"
	var out []string
	open, inCopy, copies := "", false, 0
	for i, line := range strings.Split(text, "\n") {
		bad := func(why string) (string, error) {
			return "", kit.Unverifiable(fmt.Sprintf("%s kit line %d %s%s", c.kit, i+1, why, bounds), nil)
		}
		if edge := strings.TrimSpace(line); c.by == "kind" && edge == copyBegin {
			if inCopy || open != "" || copies > 0 {
				return bad("opens a common-clause copy inside another stretch, or a second one")
			}
			inCopy = true
			copies++
			continue
		} else if c.by == "kind" && edge == copyEnd {
			if !inCopy {
				return bad("closes a common-clause copy that was never opened")
			}
			inCopy = false
			continue
		}
		if strings.Contains(line, "<!-- "+c.by+":") {
			m := marker.FindStringSubmatch(line)
			switch {
			case m == nil:
				return bad("is not a whole-line `<!-- " + c.by + ":<name>:begin|end -->` marker")
			case !slices.Contains(c.names, m[1]) && c.by == "lane":
				return bad("names lane " + m[1] + ", which the review kit is not cut for")
			case !slices.Contains(c.names, m[1]):
				return bad("names kind " + m[1] + ", which a worker kit is not cut for")
			case inCopy:
				return bad("sits inside the common-clause copy")
			case m[2] == "begin" && open != "":
				return bad("opens " + m[1] + " inside the open " + open + " stretch")
			case m[2] == "end" && open != m[1]:
				return bad("closes " + m[1] + " with no matching begin")
			}
			if open = ""; m[2] == "begin" {
				open = m[1]
			}
			continue
		}
		blank := strings.TrimSpace(line) == "" && len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == ""
		if inCopy || open != "" && open != name || blank {
			continue
		}
		out = append(out, line)
	}
	kept := strings.TrimSpace(strings.Join(out, "\n"))
	switch {
	case open != "":
		return "", kit.Unverifiable(c.kit+" kit "+strings.TrimPrefix(c.by+" ", "lane ")+"marker for "+open+" is never closed"+bounds, nil)
	case inCopy:
		return "", kit.Unverifiable("worker kit common-clause copy is never closed — do not dispatch on a kit whose boundaries cannot be read", nil)
	case kept == "":
		after := " EMPTY after the lane cut"
		if c.by == "kind" {
			after = " EMPTY after the cut for " + name
		}
		return "", kit.Unverifiable(c.kit+" kit is"+after+
			" — an agent dispatched with an empty clause set looks like a successful dispatch and is not one", nil)
	}
	return kept, nil
}

// clauses are the kit's clauses for this dispatch, and the lane of a review.
func (p *plan) clauses(o *options) (text, lane string, err error) {
	if text, err = kitText(o.kit); err != nil {
		return "", "", err
	}
	switch {
	case o.review():
		lane = claimref.ReviewLane(p.claimKey, p.repo, o.pr)
		text, err = reviewKit.cut(text, lane)
	case o.worker():
		kind := implementing
		if o.resumes() {
			kind = shepherding
		}
		text, err = workerKit.cut(text, kind)
		text += "\n"
	}
	return text, lane, err
}

// rules are the instructions that the operator adds to every prompt of a kit.
type rules struct {
	kit, path, digest string
	text              []byte
}

const (
	envInstructions = "ASSAY_DISPATCH_INSTRUCTIONS"
	envCellDir      = "ASSAY_CELL_DIR"
	digestMark      = "@sha256:"
)

var sha256Text = regexp.MustCompile(`^[0-9a-f]{64}$`)

// parseInstructions reads <kit>=<absolute path>@sha256:<digest>, separated by commas.
func parseInstructions(v string) (all []rules, err error) {
	seen := map[string]bool{}
	for i, entry := range strings.Split(v, ",") {
		n := i + 1
		name, rest, ok := strings.Cut(entry, "=")
		if !ok || name == "" {
			return nil, fmt.Errorf("%s entry %d (%q) is not <kit>=<absolute path>@sha256:<digest>", envInstructions, n, entry)
		}
		if !slices.Contains(kitNames, name) {
			return nil, fmt.Errorf("%s entry %d names kit %q, which is not one of %s", envInstructions, n, name, strings.Join(kitNames, ", "))
		}
		if seen[name] {
			return nil, fmt.Errorf("%s names kit %q more than once", envInstructions, name)
		}
		seen[name] = true
		at := strings.LastIndex(rest, digestMark)
		if at < 0 {
			return nil, fmt.Errorf("%s entry %d (kit %s) carries no %s<digest> after its path", envInstructions, n, name, digestMark)
		}
		path, digest := rest[:at], rest[at+len(digestMark):]
		switch {
		case strings.Contains(path, digestMark):
			return nil, fmt.Errorf("%s entry %d (kit %s): the path %q contains %q, which %s cannot carry — rename the file",
				envInstructions, n, name, path, digestMark, envInstructions)
		case !filepath.IsAbs(path):
			return nil, fmt.Errorf("%s entry %d (kit %s): the path %q is not absolute", envInstructions, n, name, path)
		case !sha256Text.MatchString(digest):
			return nil, fmt.Errorf("%s entry %d (kit %s, file %s): the digest %q is not 64 lowercase hex", envInstructions, n, name, path, digest)
		}
		all = append(all, rules{kit: name, path: path, digest: digest})
	}
	return all, nil
}

// loadRules reads the kit's instructions: only the very file that was named at launch, where no agent can write.
func loadRules(o *options) (*rules, error) {
	value, name := os.Getenv(envInstructions), lowered(o.kit)
	if value == "" {
		return nil, nil
	}
	all, err := parseInstructions(value)
	if err != nil {
		return nil, refuse(stepPrompt, "malformed %s value %q (kit %s): %v. Nothing was claimed; relaunch the window so cellctl composes the value again.",
			envInstructions, value, name, err)
	}
	i := slices.IndexFunc(all, func(r rules) bool { return r.kit == name })
	if i < 0 {
		return nil, nil
	}
	r := all[i]
	bad := func(format string, a ...any) (*rules, error) {
		return nil, refuse(stepPrompt, "role dispatch instructions for kit %s (file %s): %s. Nothing was claimed.", name, r.path, fmt.Sprintf(format, a...))
	}
	const relaunch = "after a deliberate edit to the file, relaunch the window so cellctl records the new digest"
	cell, why := os.Getenv(envCellDir), ""
	if fi, err := os.Stat(cell); cell == "" {
		why = "unset or empty"
	} else if !filepath.IsAbs(cell) {
		why = fmt.Sprintf("the relative path %q", cell)
	} else if err != nil || !fi.IsDir() {
		why = fmt.Sprintf("%q, which names no existing directory", cell)
	}
	if why != "" {
		return bad("malformed %s value: %s is %s, so the file's custody cannot be checked; run deskdispatch from the window cellctl launched",
			envInstructions, envCellDir, why)
	}
	places, err := agentPlaces(strings.TrimSpace(o.root))
	if err != nil {
		return bad("cannot list the places a role session writes: %v", err)
	}
	if err := kit.RefuseSessionWritable(cell, r.path, places...); err != nil {
		return bad("%v", err)
	}
	if r.text, err = os.ReadFile(r.path); err != nil {
		return bad("the file cannot be read: %v; %s", err, relaunch)
	}
	if got := kit.Sha256Hex(r.text); got != r.digest {
		return bad("the file now hashes to sha256:%s, not the sha256:%s recorded at launch; %s", got, r.digest, relaunch)
	}
	return &r, nil
}

// agentPlaces are the trees that a dispatched agent may write: the root, this directory's tree and every worktree of the
// root's repository.
func agentPlaces(root string) (places []kit.Place, err error) {
	add := func(label, dir string) { places = append(places, kit.Place{Label: label + dir, Dir: dir}) }
	// ask gives "" outside a repository.
	ask := func(dir, what string, args ...string) (string, error) {
		r := call(dir, nil, "git", append([]string{"rev-parse"}, args...)...)
		if !r.Failed() {
			return strings.TrimSpace(r.Stdout), nil
		}
		if strings.Contains(r.Stderr, "not a git repository") {
			return "", nil
		}
		return "", fmt.Errorf("git rev-parse %s: %s", what, firstLine(kit.ToolMessage(r.Stderr)))
	}
	if root != "" {
		add("the run's --root ", root)
	}
	top, err := ask("", "--show-toplevel", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	if top != "" {
		add("the git work tree deskdispatch runs in ", top)
	}
	if root == "" {
		return places, nil
	}
	common, err := ask(root, "--git-common-dir in "+root, "--path-format=absolute", "--git-common-dir")
	if err != nil || common == "" {
		return places, err
	}
	const linked = "the target repository's worktree "
	if filepath.Base(common) == ".git" {
		add(linked, filepath.Dir(common))
	}
	entries, err := os.ReadDir(filepath.Join(common, "worktrees"))
	if os.IsNotExist(err) {
		return places, nil
	} else if err != nil {
		return nil, fmt.Errorf("list the linked work trees of %s: %v", root, err)
	}
	for _, e := range entries {
		dir := filepath.Join(common, "worktrees", e.Name())
		raw, err := os.ReadFile(filepath.Join(dir, "gitdir"))
		if err != nil {
			return nil, fmt.Errorf("read the gitdir of linked work tree %s: %v", e.Name(), err)
		}
		gitdir := strings.TrimSpace(string(raw))
		if gitdir == "" {
			continue
		}
		if !filepath.IsAbs(gitdir) {
			gitdir = filepath.Join(dir, gitdir)
		}
		add(linked, filepath.Dir(gitdir))
	}
	return places, nil
}
