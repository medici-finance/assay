package change

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// Publish is a range of commits about to be published: those of Source that neither origin's Base nor the tip the
// remote branch stands at has. TipWhy tells why there is no RemoteTip.
type Publish struct {
	Dir, Role         string
	Source            string // HEAD when empty
	Base              string
	RemoteTip, TipWhy string
}

const trackingRefs = "refs/remotes/origin/"

var (
	objectID    = regexp.MustCompile(`^(?:[0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)
	plainRef    = regexp.MustCompile(`^[A-Za-z0-9/_.-]*$`)
	emailMerges = "noreply@github.com"
)

func gitIn(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).Output()
	return string(out), err
}

// commitID resolves a name to a commit, or gives "".
func commitID(dir, rev string) (string, error) {
	out, err := gitIn(dir, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if id := strings.TrimSpace(out); err == nil && objectID.MatchString(id) {
		return id, nil
	}
	return "", err
}

func tipSpelling(tip string) string {
	branch, tracked := strings.CutPrefix(tip, trackingRefs)
	switch {
	case objectID.MatchString(tip):
		return ""
	case !tracked || branch == "":
		return "it is neither a full object name nor a fully-qualified " + trackingRefs + "<branch> ref"
	case strings.Contains(tip, "..") || strings.HasSuffix(tip, "/") || strings.HasSuffix(tip, ".lock"):
		return "it is not a well-formed ref name"
	case !plainRef.MatchString(tip):
		return "it carries a character outside a plain ref name (revision syntax is not accepted)"
	}
	return ""
}

func unusedTip(tip, why string) string {
	return fmt.Sprintf("the offered remote tip %q was not used: %s", tip, why)
}

const tipUnresolved = "it does not resolve to a commit here (a first push, or a remote head not fetched yet — `git fetch origin` and retry)"

// TrackedTip is where origin's branch stood when it was last fetched, or why that is not known.
func TrackedTip(dir, branch string) (tip, why string) {
	ref := trackingRefs + branch
	if branch == "" || branch == "HEAD" {
		return "", unusedTip(ref, "it names no branch (an empty or detached HEAD)")
	}
	if why := tipSpelling(ref); why != "" {
		return "", unusedTip(ref, why)
	}
	if tip, _ = commitID(dir, ref); tip == "" {
		return "", unusedTip(ref, tipUnresolved)
	}
	return tip, ""
}

// usableTip is the remote tip when it narrows the range, else why the whole range is judged.
func (p Publish) usableTip(source string) (tip, widened string) {
	offered := strings.TrimSpace(p.RemoteTip)
	if offered == "" {
		return "", strings.TrimSpace(p.TipWhy)
	}
	if why := tipSpelling(offered); why != "" {
		return "", unusedTip(offered, why)
	}
	if tip, _ = commitID(p.Dir, offered); tip == "" {
		return "", unusedTip(offered, tipUnresolved)
	}
	if _, err := gitIn(p.Dir, "merge-base", "--is-ancestor", tip, source); err != nil {
		return "", unusedTip(offered, "it is not an ancestor of the checked source "+
			"(the remote branch was force-moved, or this branch diverged from it)")
	}
	return strings.ToLower(tip), ""
}

// CheckIdentity refuses to publish a commit that another identity than the role's own wrote or committed.
func (p Publish) CheckIdentity() error {
	role := strings.ToLower(strings.TrimSpace(p.Role))
	if role == "" {
		return kit.Unverifiable("publish-identity: no session role to check commits against — $DESK_LOOP resolves to no App role", nil)
	}
	ident, bound := kit.EffectiveConfig().RoleBotIdentity(role)
	if !bound {
		return kit.Refusedf("publish-identity: the roster binds no identity to role %q, so the commits about to be published "+
			"cannot be attributed to it — add %s=<forge>:<slug-or-login>[:<id>] to %s in %s", role, role, kit.EnvTrustedBotSlugs, kit.ConfigHomePath())
	}
	gitlab := ident.Forge == kit.ForgeGitLab
	if !gitlab && ident.CommitEmail() == "" {
		return kit.Unverifiable(fmt.Sprintf("publish-identity: the roster pins no bot USER id for %s, so a published commit's author cannot be "+
			"verified against it — pin it: %s entry %s=github:%s:<bot-user-id>", ident.Slug, kit.EnvTrustedBotSlugs, role, ident.Slug), nil)
	}
	source := p.Source
	if source == "" {
		source = "HEAD"
	} else if !objectID.MatchString(source) {
		return kit.Unverifiable("publish-identity: source must be a full commit object name", nil)
	}
	source, err := commitID(p.Dir, source)
	if source == "" {
		return kit.Unverifiable("publish-identity: cannot resolve the checked source", err)
	}
	tip, widened := p.usableTip(source)
	judged := trackingRefs + p.Base + ".." + shortCommit(source)
	revs := []string{source, "^" + trackingRefs + p.Base}
	if tip != "" {
		judged += " excluding the remote tip " + shortCommit(tip)
		revs = append(revs, "^"+tip)
	}
	commits, err := readCommits(p.Dir, revs)
	if err != nil {
		return kit.Unverifiable(fmt.Sprintf("publish-identity: cannot enumerate the commits %s would publish (%s) — "+
			"could-not-check, never clean", judged, kit.OneLine(err.Error())), err)
	}
	accepts := func(email string) bool {
		return gitlab && kit.GitLabSessionEmailAllowed(email) || ident.AcceptsCommitEmail(email)
	}
	for _, c := range commits {
		merged := func(email string) bool { return strings.EqualFold(strings.TrimSpace(email), emailMerges) }
		if len(strings.Fields(c.parents)) >= 2 && (merged(c.author.email) || merged(c.committer.email)) {
			continue
		}
		verb, who := "authored", c.author
		if accepts(who.email) {
			verb, who = "committed", c.committer
		}
		if accepts(who.email) {
			continue
		}
		expected := ident.PrimaryLogin() + " (" + ident.CommitEmail() + ")"
		if gitlab {
			expected = ident.PrimaryLogin() + " (the service-account noreply address " +
				"service_account_group_<group-id>_<suffix>@noreply.<host>, or an address listed in " + kit.EnvGitLabSessionEmails + ")"
		}
		remedy := fmt.Sprintf("Fix this worktree's identity and re-author: `git commit --amend --reset-author` "+
			"after correcting user.name/user.email, or re-create the worktree with `deskwt role-init --role %s`. ", role)
		if widened != "" {
			remedy = fmt.Sprintf("Note: %s, so the whole range was judged. The remote may already hold "+
				"this commit, and a published commit is never rewritten: make the narrower range usable (as the note "+
				"says) and retry. Only a commit the remote does not hold is fixed by correcting this worktree's identity "+
				"(`deskwt role-init --role %s`) and committing it again. ", widened, role)
		}
		return kit.Refusedf("publish-identity: commit %s (%q) is %s by %s, but role %q publishes as %s — a commit carrying "+
			"another identity would be published under the wrong actor. %sThere is no override. Range judged: %s.",
			shortCommit(c.id), c.subject, verb, who, role, expected, remedy, judged)
	}
	return nil
}

type person struct{ name, email string }

func (p person) String() string {
	name, email := strings.TrimSpace(p.name), strings.TrimSpace(p.email)
	switch {
	case name == "" && email == "":
		return "an empty identity"
	case name == "":
		return "<" + email + ">"
	case email == "":
		return name
	}
	return name + " <" + email + ">"
}

type commit struct {
	id, parents, subject string
	author, committer    person
}

func readCommits(dir string, revs []string) (out []commit, err error) {
	args := append([]string{"log", "--no-color", "-z", "--format=%H\x1f%P\x1f%an\x1f%ae\x1f%cn\x1f%ce\x1f%s"}, revs...)
	text, err := gitIn(dir, append(args, "--")...)
	if err != nil {
		return nil, err
	}
	for rec := range strings.SplitSeq(text, "\x00") {
		if strings.TrimSpace(rec) == "" {
			continue
		}
		f := strings.Split(rec, "\x1f")
		if len(f) < 7 {
			return nil, fmt.Errorf("unparseable git log record (%d fields): %q", len(f), rec)
		}
		out = append(out, commit{strings.TrimSpace(f[0]), f[1], f[6], person{f[2], f[3]}, person{f[4], f[5]}})
	}
	return out, nil
}
