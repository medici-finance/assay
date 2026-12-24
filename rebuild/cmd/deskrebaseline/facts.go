package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/board"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	safeRename       = "safe:rename"
	safeCount        = "safe:count"
	safeIdiom        = "safe:idiom"
	riskBearing      = "refused:risk-bearing"
	gone             = "refused:gone"
	behaviourChanged = "refused:behaviour-changed"
	unclassified     = "refused:unclassified"
)

func safe(verdict string) bool { return strings.HasPrefix(verdict, "safe:") }

// facts is what git and a rerun of the row say. A judgement is "" when that rerun was not made.
type facts struct {
	path     string // the path the row pins
	exists   bool
	movedTo  string // where one rename took it
	moved    string // the judgement of the row at the new path
	idiom    retired
	reworded string // the judgement of the row with the idiom replaced
	probed   bool
	ran      bool
	fails    bool
	count    int    // the larger count the row now gives, or 0
	growth   string // the proof that its targets only grew, or ""
}

func classify(f facts, risk string) (verdict, reason string) {
	switch {
	case risk != "":
		return riskBearing, risk + " — a risk-bearing row is never re-baselined by the verb; file it"
	case f.path != "" && !f.exists:
		pinned := "pinned path " + f.path + " moved "
		switch {
		case f.movedTo == "":
			return gone, "pinned deliverable " + f.path + " is gone with no single rename hop — cannot prove the work survived; file it"
		case f.moved == board.RowPass:
			return safeRename, pinned + "by a single rename hop to " + f.movedTo + " and the re-run row passes its Expect — work intact, path stale"
		case f.moved == board.RowFail:
			return behaviourChanged, pinned + "to " + f.movedTo + " but the row re-run against it fails its Expect — file it"
		}
		return unclassified, pinned + "to " + f.movedTo + " but the re-run row produced no verdict — unproven; file it"
	case f.idiom.Idiom != "":
		switch f.reworded {
		case board.RowPass:
			return safeIdiom, "row pins tool idiom " + f.idiom.Idiom + ", retired by ruling " + f.idiom.Ruling +
				", and the row rewritten to the replacement passes its Expect — idiom stale, behaviour intact"
		case board.RowFail:
			return behaviourChanged, "row pins retired tool idiom " + f.idiom.Idiom + " but the row rewritten to the replacement fails its Expect — file it"
		}
		return unclassified, "row pins retired tool idiom " + f.idiom.Idiom + " but the rewritten row produced no verdict — unproven; file it"
	case f.count > 0 && f.growth != "" && f.ran:
		return safeCount, "count Expect grew and every target changed only by additions since the Evidence commit — growth, not a regression"
	case f.ran && f.fails:
		return behaviourChanged, "command still runs and returns a different result than the row pinned — a real behaviour change; file it"
	}
	return unclassified, "the facts do not positively place this row in any safe class — unproven is never re-baselined; file it"
}

// gitOutput runs the system git on dir with no configuration but the repository's own and no way to fetch.
func gitOutput(dir string, args ...string) (string, bool) {
	const system = "/usr/bin/git"
	if kit.TrustedExecutable(system) != nil {
		return "", false
	}
	cmd := exec.Command(system, args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + kit.SystemPath, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=", "GIT_NO_REPLACE_OBJECTS=1"}
	out, err := cmd.Output()
	return strings.TrimSuffix(string(out), "\n"), err == nil
}

// inRepo names root twice, as the old program did, so a relative --root finds a repository only when it is ".".
func inRepo(root string, args ...string) (string, bool) {
	return gitOutput(root, append([]string{"-C", root}, args...)...)
}

// runRow runs a row's command. A command the shell could not find or execute did not run.
func runRow(dir, command string) (ran bool, exit int, output string) {
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir, cmd.Env = dir, append(os.Environ(), "KUBECONFIG=/dev/null")
	out, err := cmd.CombinedOutput()
	var ended *exec.ExitError
	switch {
	case err == nil:
		return true, 0, string(out)
	case errors.As(err, &ended):
		return ended.ExitCode() != 126 && ended.ExitCode() != 127, ended.ExitCode(), string(out)
	}
	return false, -1, string(out)
}

func judge(dir, command, expect string) string {
	return board.ReadRowExpect(expect).Judge(runRow(dir, command))
}

func gather(root string, b brief, r row) (f facts) {
	f.path, f.exists, f.movedTo = pinnedPath(root, r.command)
	intact := f.path == "" || f.exists
	if r.runnable && !intact && f.movedTo != "" {
		if command := f.renamed(r.command); command != r.command {
			f.moved = judge(root, command, f.renamed(r.cellText))
		}
	}
	if old, ok := retiredIn(r.command); ok {
		f.idiom = old
		if command, ok := old.rewrite(r.command); ok && r.runnable && intact {
			f.reworded = judge(root, command, r.cellText)
		}
	}
	if r.runnable && intact {
		ran, exit, output := runRow(root, r.command)
		f.probed, f.ran = true, ran
		f.fails = board.ReadRowExpect(r.cellText).Judge(ran, exit, output) == board.RowFail
		if f.fails {
			if f.count = largerCount(r, exit, output); f.count > 0 {
				f.growth = onlyGrew(root, b, r)
			}
		}
	}
	return f
}

var pathRe = regexp.MustCompile(`[A-Za-z0-9_./-]*(?:/[A-Za-z0-9_./-]+|\.(?:go|md|ya?ml|json|sh|txt|toml))\b`)

func pathsIn(command string) (out []string) {
	for _, p := range pathRe.FindAllString(command, -1) {
		if p = strings.Trim(p, "./"); p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

func exists(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, rel))
	return err == nil
}

// pinnedPath is the first path in the command that is missing but was once tracked, or else the first that exists.
func pinnedPath(root, command string) (path string, there bool, movedTo string) {
	for _, p := range pathsIn(command) {
		if exists(root, p) {
			if path == "" {
				path = p
			}
		} else if out, ok := inRepo(root, "log", "HEAD", "--oneline", "-1", "--", p); ok && strings.TrimSpace(out) != "" {
			return p, false, renameOf(root, p)
		}
	}
	return path, path != "", ""
}

var plainPathRe = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_./-]*$`)

func plainPath(p string) bool {
	return plainPathRe.MatchString(p) && filepath.IsLocal(p) && filepath.ToSlash(filepath.Clean(p)) == p && p != "."
}

// renameOf is the one path that history renamed a missing one to, if it is still there.
func renameOf(root, missing string) string {
	out, ok := inRepo(root, "log", "HEAD", "-M", "--diff-filter=R", "--name-status", "--format=")
	if !ok {
		return ""
	}
	to := ""
	for line := range strings.SplitSeq(out, "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 3 || !strings.HasPrefix(f[0], "R") || f[1] != missing || f[2] == to {
			continue
		}
		if to != "" {
			return ""
		}
		to = f[2]
	}
	if !plainPath(to) || !exists(root, to) {
		return ""
	}
	return to
}
