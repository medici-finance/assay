// deskrestamp re-applies a change's dispatched-* stamp under the dispatcher's identity.
package main

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func main() {
	kit.Main(kit.Command{Name: "deskrestamp", Usage: usage, Trace: true, Run: restamp})
}

func parse(args []string) (repo string, pr int, dryRun bool, err error) {
	fs := flag.NewFlagSet("deskrestamp", flag.ContinueOnError)
	fs.BoolVar(&dryRun, "dry-run", false, "read the PR and its label timeline, print the plan, write nothing")
	refuse := func(format string, a ...any) (string, int, bool, error) {
		return "", 0, false, kit.Refusedf("deskrestamp: "+format, a...)
	}
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return refuse("%s", err)
		}
		if args = fs.Args(); len(args) == 0 {
			break
		}
		pos, args = append(pos, args[0]), args[1:]
	}
	if len(pos) != 2 {
		return refuse("want exactly two positionals <owner/repo> <pr>, got %d", len(pos))
	}
	repo = strings.TrimSpace(pos[0])
	if owner, name, _ := strings.Cut(repo, "/"); owner == "" || name == "" || strings.Contains(name, "/") {
		return refuse("repo %q is not <owner/repo>", kit.StripControl(repo))
	}
	if pr, err = strconv.Atoi(strings.TrimLeft(strings.TrimSpace(pos[1]), "#!")); err != nil || pr <= 0 {
		return refuse("number %q is not a positive integer", kit.StripControl(pos[1]))
	}
	return repo, pr, dryRun, nil
}

func dispatcherRole() (string, error) {
	role, _, err := cred.SessionRole("deskrestamp")
	if err != nil {
		return "", kit.Refused("refused: deskrestamp could not resolve which App role this session acts under (" + err.Error() +
			") — a re-stamp must be written under a bound dispatcher identity read from the SESSION, " +
			"and no flag asserts one. Run inside a booted desk window (DESK_LOOP set) whose role is one " +
			"of the dispatching roles.")
	}
	return role, nil
}

func restamp(args []string) error {
	repo, pr, dryRun, err := parse(args)
	if err != nil {
		return err
	}
	if !kit.IsAllowedRepo(repo) {
		return kit.Refusedf("repo %q is outside the desk-tools repo set", kit.StripControl(repo))
	}
	role, err := dispatcherRole()
	if err != nil {
		return err
	}
	audit := func(result, detail string) {
		_ = kit.Log(kit.Entry{Tool: "deskrestamp", Verb: "restamp", ArgsDigest: kit.ArgsDigest(os.Args[1:]), Repo: repo, PR: &pr,
			Result: result, Detail: kit.StripControl(detail)})
	}
	fail := func(step string, cause error, format string, a ...any) error {
		err := kit.Unverifiable(fmt.Sprintf(format, a...), cause)
		audit(kit.ResultUnverifiable, step+": "+err.Error())
		return err
	}
	if !slices.Contains(change.DispatcherRoles, role) {
		err := kit.Refusedf("refused: this session's App role is %q, which is not one of the dispatching roles (%s) — "+
			"a re-stamp must be written under an identity the model-capability floor accepts, and "+
			"the role is read from the session, never from a flag.", kit.StripControl(role), strings.Join(change.DispatcherRoles, " | "))
		audit(kit.ResultRefused, "role: "+err.Error())
		return err
	}
	f, res, err := forge.OpenAs("deskrestamp", role, repo)
	if err != nil {
		return err
	}
	at := fmt.Sprintf("%s#%d", repo, pr)
	ch, err := f.GetPullRequest(res.Repo, pr)
	if err != nil {
		return fail("read-labels", err, "could-not-check: cannot read the labels currently on %s (%s) — whether this PR already "+
			"carries a stamp, and which one, is unknown, and a re-stamp preserves content rather than "+
			"inventing it, so there is nothing safe to write.", at, firstLine(err))
	}
	events, err := f.ListLabelEvents(res.Repo, pr)
	if err != nil {
		return fail("read-events", err, "could-not-check: cannot read the label history of %s (%s) — WHO applied the stamp this "+
			"PR carries cannot be established, so a foreign application could not be replaced.", at, firstLine(err))
	}
	tl := change.Timeline{Present: ch.Labels, Events: events}
	stamp, state := change.Dispatched.Read(ch.Labels)
	if state != change.Stamped {
		audit(kit.ResultRefused, "content: "+state.String())
		return kit.Refusedf("refused: the dispatched-* labels on %s do not read as ONE complete (model, tier) pair "+
			"(state: %s) — deskrestamp preserves a stamp's content and never invents it. A conflicting, "+
			"malformed or half stamp is repaired by re-running the dispatch ceremony, which validates "+
			"an explicit --model/--tier and re-stamps to THAT.", at, state)
	}
	want, err := change.Dispatched.Labels(stamp.Model, stamp.Tier)
	if err != nil {
		return kit.Unverifiable(fmt.Sprintf("the stamp on %s read as (%s, %s) but will not rebuild as labels (%v) — the two reads "+
			"of the same content disagree", at, stamp.Model, stamp.Tier, err), err)
	}
	pair := strings.Join(want, " + ")
	remove := change.Dispatched.Removals(tl, want, change.IsStampAuthority)
	previous := orNone(change.Dispatched.ForeignAppliers(tl, change.IsStampAuthority))
	if len(remove) == 0 {
		fmt.Printf("noop: %s already carries %s standing under an accepted label authority — no label provenance to repair. Claim liveness is not checked; this does not establish current review authority or renew a released dispatch\n",
			at, pair)
		audit(kit.ResultNoop, strings.Join(want, ","))
		return nil
	}
	var foreign []string
	for _, label := range remove {
		if ok, who := change.RestampVouches(tl, label); !ok {
			foreign = append(foreign, who)
		}
	}
	slices.Sort(foreign)
	if foreign = slices.Compact(foreign); len(foreign) > 0 {
		audit(kit.ResultRefused, "foreign-applier: "+orNone(foreign))
		return kit.Refusedf("refused: %s's standing %s stamp was applied by %s, and this verb vouches only for "+
			"the roster's own driver login applied before %s (the #336 legacy backlog, the "+
			"driver's ruling on PR #1727)— deskrestamp preserves a stamp's content, but re-attesting "+
			"content a non-driver applier applied, or that the driver applied AFTER the cutoff, "+
			"under the dispatcher is exactly the laundering the model-capability floor exists to "+
			"refuse. Re-run the dispatch ceremony instead, which validates an explicit "+
			"--model/--tier.", at, pair, orNone(foreign), change.RestampCutoff)
	}
	if dryRun {
		fmt.Printf("dry-run: would remove %s and re-apply %s on %s as the %s App (previous applier(s): %s)\n", orNone(remove), pair, at, role, previous)
		audit(kit.ResultDryRun, strings.Join(want, ","))
		return nil
	}
	if err := kit.AllowWrite("deskrestamp", repo, pr); err != nil {
		return err
	}
	if _, err := f.ApplyLabels(res.Repo, pr, forge.LabelChange{Target: forge.TargetChange, Remove: remove}); err != nil {
		return fail("remove", err, "could not remove the stamp label(s) %s from %s (%s) — re-applying the pair on top "+
			"would be a no-op, leaving the PR carrying the stamp the floor refuses.", strings.Join(remove, " + "), at, firstLine(err))
	}
	edit := forge.LabelChange{Target: forge.TargetChange}
	for _, l := range want {
		edit.Add = append(edit.Add, forge.LabelSpec{Name: l, Color: "ededed",
			Description: "Dispatch attestation: the model/tier the dispatcher launched for this change, applied under the dispatcher's own identity"})
	}
	if _, err := f.ApplyLabels(res.Repo, pr, edit); err != nil {
		return fail("apply", err, "could not apply %s to %s (%s) — an INCOMPLETE or absent stamp reads as indeterminate, "+
			"and one half of a stamp is worse than no stamp at all.", pair, at, firstLine(err))
	}
	comment := fmt.Sprintf("Re-stamped under the %s App: removed %s (previously applied by %s) and re-applied the same "+
		"(model, tier) pair — %s — under this dispatcher identity, so the model-capability floor "+
		"reads the stamp as this App's attestation (#336). This comment is the record of both actors.", role, orNone(remove), previous, pair)
	if _, err := f.PostCommentTyped(res.Repo, pr, forge.TargetChange, comment); err != nil {
		audit(kit.ResultUnverifiable, "comment: "+firstLine(err))
		return kit.Unverifiable(fmt.Sprintf("the re-stamp on %s LANDED (%s now stands under the %s App) but the record comment "+
			"could not be posted (%s) — post it by hand: %s", at, pair, role, firstLine(err), comment), err)
	}
	fmt.Printf("re-stamped: removed %s and applied %s on %s as the %s App (previous applier(s): %s); the record comment is posted\n",
		orNone(remove), pair, at, role, previous)
	audit(kit.ResultOK, strings.Join(want, ","))
	return nil
}

func firstLine(err error) string {
	line, _, _ := strings.Cut(err.Error(), "\n")
	return line
}

func orNone(xs []string) string {
	if len(xs) == 0 {
		return "(none)"
	}
	return kit.StripControl(strings.Join(xs, " + "))
}
