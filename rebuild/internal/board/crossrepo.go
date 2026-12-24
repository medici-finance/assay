package board

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// A brief may be kept in one repository and delivered in another. Its runs then name both: the source they ran on, and
// the commit of this repository the brief was read at.

var (
	crossAttestedRe = regexp.MustCompile(`^Verification-Attestation: (\S+)#([0-9]+) run=(\S+) source-repo=(\S+) source=(\S+) tracking-source=(\S+) brief=(\S+) model=(\S+) tier=(\S+)$`)
	runIDRe         = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// attestation is the line that binds a run to its admission. sourceRepo and tracking are empty for a run made here.
type attestation struct{ repo, issue, run, sourceRepo, source, tracking, brief, model, tier string }

func parseAttestation(line string) (a attestation, ok bool) {
	if m := attestedRe.FindStringSubmatch(line); m != nil {
		return attestation{repo: m[1], issue: m[2], run: m[3], source: m[4], brief: m[5], model: m[6], tier: m[7]}, true
	}
	m := crossAttestedRe.FindStringSubmatch(line)
	if m == nil || !repoSlugRe.MatchString(m[1]) || !repoSlugRe.MatchString(m[4]) || strings.EqualFold(m[1], m[4]) {
		return a, false
	}
	return attestation{m[1], m[2], m[3], m[4], m[5], m[6], m[7], m[8], m[9]}, true
}

func (a attestation) crosses() bool { return a.sourceRepo != "" }

// injectedConfig is whether the environment hands git settings that could rename a repository.
func injectedConfig() bool {
	return os.Getenv("GIT_CONFIG_COUNT") != "" && alteredGit() != "" || os.Getenv("GIT_CONFIG_PARAMETERS") != "" || os.Getenv("GIT_CONFIG") != ""
}

// recordRepo is the repository a brief's records must name.
func (v *View) recordRepo() (string, error) {
	if injectedConfig() {
		return "", errors.New("injected Git configuration cannot supply the repository a record must be in")
	}
	repo := repoOn(v.git.line("remote", "get-url", "origin"), "github.com")
	if repo == "" {
		return "", errors.New("the brief's repository needs a github.com origin to name the repository its record must be in: origin must be the repository's plain https or ssh address on github.com")
	}
	return repo, nil
}

// bases are the best merge bases of two commits; none when they share no history.
func (v *View) bases(a, b string) ([]string, error) {
	if !objectIDRe.MatchString(a) || !objectIDRe.MatchString(b) {
		return nil, fmt.Errorf("git merge-base: operands must be commit object ids, got %q and %q", a, b)
	}
	out, err := v.history("merge-base", "--all", "--end-of-options", a, b)
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && exit.ExitCode() == 1 && strings.TrimSpace(out) == "" {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("git merge-base %s %s: %v", a, b, err)
	}
	return strings.Fields(out), nil
}

// crossRun is the attestation that binds a run to another repository, nil when the run was made here.
func crossRun(evidence string, p passRun) (bound *attestation, err error) {
	here := false
	for _, m := range markers(p.text, attestationLead) {
		a, ok := parseAttestation(m.text)
		has := map[string]bool{}
		for f := range strings.FieldsSeq(m.text) {
			if name, _, named := strings.Cut(f, "="); named {
				has[name] = true
			}
		}
		if !has["source-repo"] && !has["tracking-source"] {
			here = here || m.literal && ok && !a.crosses()
			continue
		}
		switch {
		case !m.literal:
			return nil, errors.New("cross-repository attestation must be literal run metadata")
		case (!ok || !a.crosses()) && !has["tracking-source"]:
			return nil, errors.New("malformed cross-repository run attestation: it names no tracking-source=, the commit in this repository to read the brief version at (its source= is a deliverable-repository commit and is never read here)")
		case (!ok || !a.crosses()) && !has["source-repo"]:
			return nil, errors.New("malformed cross-repository run attestation: it names no source-repo=, the deliverable repository its source= belongs to")
		case !ok || !a.crosses():
			return nil, errors.New("malformed cross-repository run attestation")
		case !runIDRe.MatchString(a.run) || !fullSHARe.MatchString(a.source) || !fullSHARe.MatchString(a.tracking):
			return nil, errors.New("cross-repository attestation needs full run, source and tracking-source identifiers")
		case !sameCommit(p.sha, a.source):
			return nil, fmt.Errorf("attested source %s does not bind the run's source %s", a.source, p.sha)
		case bound != nil && *bound != a:
			return nil, errors.New("conflicting cross-repository attestations in the selected run")
		}
		bound = &a
	}
	switch {
	case bound == nil && crossAttested(evidence):
		return nil, errors.New("a cross-repository attestation in Evidence is not bound by literal selected-run metadata")
	case bound != nil && here:
		return nil, errors.New("selected run mixes same-repository and cross-repository attestations")
	}
	return bound, nil
}

// namesBrief refuses an attestation about another repository's brief, or another brief.
func (v *View) namesBrief(path string, a *attestation) error {
	at := NewView(filepath.Dir(path), v.cfg, Options{})
	repo, err := at.recordRepo()
	if err != nil {
		return err
	}
	if !strings.EqualFold(repo, a.repo) {
		return fmt.Errorf("attestation tracking repository %s is not the brief's repository", a.repo)
	}
	prefix, err := at.history("rev-parse", "--show-prefix")
	if err != nil {
		return errors.New("cannot resolve the tracking brief's repository-relative path")
	}
	if rel := strings.TrimSpace(prefix) + filepath.Base(path); a.brief != rel {
		return fmt.Errorf("attestation names brief %s, not %s", a.brief, rel)
	}
	return nil
}

// delivery is the tree without the change for a run made in another repository: where, and which commit.
type crossBase struct {
	view   *View
	commit string
}

const (
	remedyRoots = "Name the deliverable checkout in DESK_ROOTS (or --sibling-root <owner>/<repo>=<path>) with the attested source and origin/main fetched, or re-run `statusgen verifyrun --fail-first` with its default base, the deliverable merge-base"
	remedyMerge = "A cross-repository run accepts no other base, so no --base can fix this; run from a deliverable clone whose HEAD is the delivering change and whose origin/main does not yet hold it (binding the base to the delivering change is #2721)"
	remedyBind  = "Re-run the cross-repository verify for this brief so its selected PASS run records the binding attestation that run emits, and commit that run's Evidence"
)

// crossBase finds that commit; it is nil with no reason given when the latest PASS was made here.
func (v *View) crossBase(path, evidence string) (base *crossBase, why, remedy string) {
	p, err := v.latestPass(evidence)
	if err != nil {
		if crossAttested(evidence) {
			return nil, "its Evidence records a cross-repository attestation but no PASS run the gate can read binds it (" + err.Error() + ")", remedyBind
		}
		return nil, "", ""
	}
	a, err := crossRun(evidence, p)
	if err == nil && a == nil {
		return nil, "", ""
	}
	if err == nil {
		err = v.namesBrief(path, a)
	}
	if err != nil {
		return nil, "its cross-repository attestation cannot be bound: " + err.Error(), remedyBind
	}
	at, why := v.deliverable(a.sourceRepo)
	if why != "" {
		return nil, "could not check: " + why + ", so the base cannot be resolved", remedyRoots
	}
	fork, why := at.forkOf(a.source)
	switch {
	case why != "":
		return nil, "could not check: the deliverable merge-base cannot be resolved: " + why, remedyRoots
	case at.git.line("rev-parse", "--verify", "--quiet", a.source+"^{commit}") != a.source:
		return nil, "its cross-repository attestation cannot be bound: the attested source " + a.source[:12] + " is not a commit object in the configured deliverable checkout (a tag or other object id never stands for the delivering commit)", remedyBind
	case fork == a.source:
		return nil, "could not check: the deliverable merge-base of the attested source and origin/main is the source itself (" + a.source[:12] + "): origin/main already holds this change, so the base rows would run on the changed tree and cannot show it failing", remedyMerge
	}
	return &crossBase{at, fork}, "", remedyRoots
}

// deliverable is the one checkout configured for a repository.
func (v *View) deliverable(repo string) (at *View, why string) {
	paths := map[string]bool{}
	for name, p := range v.siblings() {
		if siblingRepo(name) && strings.EqualFold(name, repo) {
			paths[p] = true
			at = NewView(p, v.cfg, Options{})
		}
	}
	switch len(paths) {
	case 0:
		return nil, "the deliverable repository " + repo + " has no configured checkout"
	case 1:
		return at, ""
	}
	return nil, fmt.Sprintf("the deliverable repository %s has %d configured checkouts, under names that differ only in letter case; configure exactly one", repo, len(paths))
}

func (v *View) forkOf(source string) (fork, why string) {
	tip := v.git.refCommit(remoteMain)
	if tip == "" {
		return "", "origin/main does not resolve in the configured deliverable checkout"
	}
	bases, err := v.bases(tip, source)
	if err != nil {
		return "", "the configured deliverable checkout cannot answer it (" + err.Error() + "); fetch the attested source into it"
	}
	if len(bases) != 1 || !objectIDRe.MatchString(bases[0]) {
		return "", fmt.Sprintf("the attested source and origin/main have %d best merge-bases in the configured deliverable checkout, not exactly one", len(bases))
	}
	return bases[0], ""
}

// holds says why a recorded base is not that commit.
func (b *crossBase) holds(base string) string {
	if !commitPrefixRe.MatchString(base) {
		return "it is not a commit id"
	}
	switch full := b.view.git.line("rev-parse", "--verify", "--quiet", base+"^{commit}"); {
	case !objectIDRe.MatchString(full):
		return "it names no commit in the configured deliverable checkout"
	case full != b.commit:
		return "it is not the deliverable merge-base " + b.commit[:12] + " of the attested source and origin/main (an older commit predates the change; a later commit carries part of it)"
	}
	return ""
}
