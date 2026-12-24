package board

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// Beyond its own Verify rows a brief can owe the evidence of the pattern node it is bound to, and its rows can depend on
// more than their commands read. No flag names either yet: both are empty in every run.

type binding struct {
	pattern *patternFaults
	node    string
}

type manifest struct {
	complete bool
	deps     []dependency
}

type dependency struct {
	kind              string // source, policy, build or environment
	path, name        string
	recorded, current string
	rows              []string // none for every row
}

func (d dependency) String() string {
	if d.kind == "environment" {
		return fmt.Sprintf("%s dependency %q", d.kind, d.name)
	}
	return fmt.Sprintf("%s dependency %s", d.kind, d.path)
}

// owed are the claims of the pattern node the brief is bound to.
func (b binding) owed(plan []VerifyRow, revision string) (out []claim) {
	if b.pattern == nil || b.pattern.byID[b.node] == nil {
		return nil
	}
	for _, e := range b.pattern.byID[b.node].all("evidence") {
		c := claim{Claim: e.text("claim"), Kind: e.text("kind"), Result: resultUnknown, Revision: revision}
		if must, _ := e["mandatory"].(bool); !must {
			continue
		}
		switch source := e.text("source"); {
		case c.Kind != "observe":
			c.Reason = fmt.Sprintf("%s-kind pattern evidence %q is not corroborated by a binding mechanism yet (graph-execution/09)", c.Kind, c.Claim)
		case source == "":
			c.Reason = "observe evidence declares no `source` to read the signal from"
		default:
			c.Reason = fmt.Sprintf("observe source %q not corroborated by this run — no reader is wired for it yet", source)
		}
		out = append(out, c)
	}
	flows := func(r VerifyRow) bool { return in("flow", r.Obligations...) }
	if b.node == b.pattern.text("join") && !slices.ContainsFunc(plan, flows) {
		out = append(out, claim{Claim: "integration-check", Kind: "command", Result: resultMissing, Reason: fmt.Sprintf(
			"[%s] the pattern's join node requires at least one Verify row classed `+flow` — individually passing rows do not release the join", "coverage-join-missing-integration-check")})
	}
	return out
}

// scope narrows what the witness speaks for to what a complete manifest lists.
func (j *rowJudge) scope() {
	for _, d := range j.manifest.deps {
		if len(d.rows) > 0 && !in(j.row.ID, d.rows...) {
			continue
		}
		j.deps = append(j.deps, d)
		if d.kind == "source" {
			j.declared = declaredEntries(j.declared, []string{d.path})
		}
	}
	j.inputs, j.why = nil, ""
	if !j.manifest.complete {
		j.why = "the dependency manifest is incomplete"
	} else if len(j.declared) == 0 {
		j.why = "nothing is declared"
	}
}

// rescope drops a narrowed scope whose declarations at the witness's commit cannot be checked.
func (j *rowJudge) rescope(readable, found bool, base, target string) {
	if j.manifest == nil || j.why != "" {
		return
	}
	switch {
	case !readable:
		j.why = "the brief cannot be read at the witness's commit"
	case !found:
		j.why = "the brief declared no parseable files: at the witness's commit"
	default:
		names := func(d string) bool {
			return plainEntry(d) && slices.ContainsFunc([]string{base, target}, func(rev string) bool {
				listed, _ := j.v.git.run("ls-tree", "-r", "-z", "--name-only", "--full-tree", rev)
				return slices.ContainsFunc(strings.Split(listed, "\x00"), func(f string) bool {
					return f != "" && f != j.rel && !verifyWritten(f) && declares(d, f)
				})
			})
		}
		if i := slices.IndexFunc(j.declared, func(d string) bool { return !names(d) }); i >= 0 {
			j.why = fmt.Sprintf("the declared entry %q names no checkable file", j.declared[i])
		}
	}
}

// plainEntry is whether a declared path or pattern can be matched against a tree at all.
func plainEntry(d string) bool {
	_, err := path.Match(d, "x")
	return err == nil && !in(d, "", ".", "..") && !strings.HasPrefix(d, "/") && !strings.HasPrefix(d, "../") &&
		!strings.ContainsAny(d, "{}") && !strings.Contains(d, "**")
}

// fingerprints compares the dependencies that are not sources; seen counts them.
func (j *rowJudge) fingerprints(tree string) (result, reason string, seen int) {
	for _, d := range j.deps {
		if d.kind == "source" {
			continue
		}
		same, unknown := j.unchanged(d, cleanTree(tree), cleanTree(j.target))
		if unknown != "" {
			return resultUnknown, fmt.Sprintf("the %s could not be fingerprinted (%s) — a pass is never credited while a dependency of the claim is unknown", d, unknown), 0
		}
		if !same {
			return resultOldTree, fmt.Sprintf("the %s changed since the witness ran at %s; the claim is held until it is revalidated at %s, and the old receipt keeps its revision", d, tree, j.target), 0
		}
		seen++
	}
	return "", "", seen
}

func (j *rowJudge) unchanged(d dependency, base, target string) (same bool, unknown string) {
	switch d.kind {
	case "environment":
		if d.name == "" || d.recorded == "" || d.current == "" {
			return false, "no recorded or current value"
		}
		return d.recorded == d.current, ""
	case "policy", "build":
	default:
		return false, fmt.Sprintf("unknown dependency kind %q", d.kind)
	}
	p := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(d.path), "./"), "/")
	if !plainEntry(p) || strings.ContainsAny(p, "*?[") {
		return false, "not a plain repo-relative path"
	}
	var ids [2]string
	for i, rev := range []string{base, target} {
		if rev == "" || j.v.git.line("rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{tree}") == "" {
			return false, "git history unreadable"
		}
		ids[i] = j.v.git.line("rev-parse", "--verify", "--quiet", "--end-of-options", rev+":"+p)
	}
	if ids[0] == "" && ids[1] == "" {
		return false, "the path exists at neither revision"
	}
	return ids[0] == ids[1], ""
}
