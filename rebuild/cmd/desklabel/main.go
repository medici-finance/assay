// desklabel sets or clears one label on an issue or change, as the session's own App role.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

func main() {
	kit.Main(kit.Command{Name: "desklabel", Usage: usage, Run: kit.Named("desklabel", run)})
}

func run(args []string) error {
	switch args[0] {
	case "add", "rm":
		return change(args[0], args[1:])
	case "vocabulary":
		for _, w := range vocabulary {
			fmt.Printf("%s\t%s\t%s\n", w.label, w.owner, w.why)
		}
		return nil
	}
	fmt.Fprintf(os.Stderr, "desklabel: unknown subcommand %q\n\n%s\n", args[0], usage)
	return kit.Exit(kit.ExitRefused)
}

type request struct {
	verb, repo, label string
	number            int
	kind              forge.Target
	dryRun            bool
}

func parse(verb string, args []string) (r request, err error) {
	refuse := func(format string, a ...any) (request, error) { return r, kit.Refusedf(verb+": "+format, a...) }
	fs := flag.NewFlagSet(verb, flag.ContinueOnError)
	kind := fs.String("kind", "", "issue | mr (pr is an alias) — the target's kind; needed only where a bare number is ambiguous")
	dryRun := fs.Bool("dry-run", false, "validate the ownership check and read the target, then stop before the write")
	override, _ := scan.RegisterOverride(fs, "desklabel", verb)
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
	if err := override(); err != nil {
		return r, err
	}
	if len(pos) != 3 {
		return refuse("want exactly three positionals <owner/repo> <number> <label>, got %d", len(pos))
	}
	r = request{verb: verb, repo: strings.TrimSpace(pos[0]), label: strings.TrimSpace(pos[2]), dryRun: *dryRun}
	owner, name, _ := strings.Cut(r.repo, "/")
	if owner == "" || name == "" || strings.Contains(name, "/") {
		return refuse("repo %q is not <owner/repo>", kit.StripControl(r.repo))
	}
	if r.number, err = strconv.Atoi(strings.TrimLeft(strings.TrimSpace(pos[1]), "#!")); err != nil || r.number <= 0 {
		return refuse("number %q is not a positive integer", kit.StripControl(pos[1]))
	}
	if r.label == "" {
		return refuse("the label is empty")
	}
	if strings.TrimSpace(*kind) != "" {
		r.kind, err = kit.ParseTargetKind(*kind)
	}
	return r, err
}

func change(verb string, args []string) error {
	r, err := parse(verb, args)
	if err != nil {
		return err
	}
	if !kit.IsAllowedRepo(r.repo) {
		return kit.Refusedf("repo %q is outside the desk-tools repo set", kit.StripControl(r.repo))
	}
	role, _, err := cred.SessionRole("desklabel")
	if err != nil {
		return kit.Refused("refused: desklabel could not resolve which App role this session acts under (" + err.Error() +
			") — the label vocabulary is keyed on the SESSION role and no flag asserts one. Run inside a " +
			"booted desk window (DESK_LOOP set) whose role the roster binds to an App.")
	}
	audit := func(result, detail string) {
		_ = kit.Log(kit.Entry{Tool: "desklabel", Verb: verb, ArgsDigest: kit.ArgsDigest(os.Args[1:]), Repo: r.repo, PR: &r.number,
			Result: result, Detail: kit.StripControl(detail)})
	}
	label, err := authorize(r.label, role)
	if err != nil {
		audit(kit.ResultRefused, r.label+": "+err.Error())
		return err
	}
	f, res, err := forge.OpenAs("desklabel", role, r.repo)
	if err != nil {
		return err
	}
	var target *forge.Issue
	if r.kind != "" {
		target, err = f.GetIssueTyped(res.Repo, r.number, r.kind)
	} else {
		target, err = f.GetIssue(res.Repo, r.number)
	}
	if err != nil {
		var de *kit.DeskError
		if !errors.As(err, &de) {
			err = kit.Unverifiable(fmt.Sprintf("could-not-check: cannot read %s#%d before writing — refusing to label a target whose kind "+
				"and current labels are unknown", r.repo, r.number), err)
		}
		audit(kit.ResultUnverifiable, "read: "+err.Error())
		return err
	}
	kind := r.kind
	if kind == "" {
		if kind = forge.TargetIssue; target.IsPullRequest {
			kind = forge.TargetChange
		}
	}
	present := slices.ContainsFunc(target.Labels, func(l string) bool { return strings.EqualFold(strings.TrimSpace(l), label) })
	word, already, edit := "add", "carries", forge.LabelChange{Target: kind, Add: []forge.LabelSpec{{Name: label}}}
	if verb == "rm" {
		word, already, edit = "remove", "lacks", forge.LabelChange{Target: kind, Remove: []string{label}}
	}
	at := fmt.Sprintf("%s#%d", r.repo, r.number)
	if present == (verb == "add") {
		fmt.Printf("noop: %s (%s) already %s %q\n", at, kind, already, label)
		audit(kit.ResultNoop, label)
		return nil
	}
	if r.dryRun {
		fmt.Printf("dry-run: would %s label %q on %s (%s) as the %s role\n", word, label, at, kind, role)
		audit(kit.ResultDryRun, label)
		return nil
	}
	if err := kit.AllowWrite("desklabel", r.repo, r.number); err != nil {
		return err
	}
	done, err := f.ApplyLabels(res.Repo, r.number, edit)
	if err != nil {
		audit(kit.ResultUnverifiable, "write: "+err.Error())
		if kit.IsRefused(err) {
			return err
		}
		return kit.Unverifiable(fmt.Sprintf("%s: cannot %s %q on %s", verb, word, label, at), err)
	}
	audit(kit.ResultOK, label)
	if verb == "add" {
		fmt.Printf("added: %s on %s (%s) as the %s role\n", strings.Join(done.Added, ","), at, kind, role)
	} else {
		fmt.Printf("removed: %s from %s (%s) as the %s role\n", strings.Join(done.Removed, ","), at, kind, role)
	}
	return nil
}
