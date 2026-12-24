// deskclaim hands out the claims that stop two desk sessions acting on the same item.
package main

import (
	"cmp"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/claim"
	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
	"github.com/medici-finance/assay/rebuild/internal/readercaps"
)

type options struct{ kind, item, branch, owner, repo string }

func main() {
	verbs := map[string]func(options) error{"acquire": acquire, "release": release, "list": list, "stale": stale}
	kit.Main(kit.Command{
		Name: "deskclaim", Usage: usage, Report: kit.PrintError,
		Admit: func(args []string) error { return readercaps.RefuseTree("deskclaim", args, os.Stderr) },
		RunMeasured: func(args []string, selected func(perfrec.Context)) error {
			verb := args[0]
			run := verbs[verb]
			if run == nil {
				return kit.Refused("refused: unknown verb " + verb + " (want one of: acquire, release, list, stale)")
			}
			var o options
			fs := flag.NewFlagSet(verb, flag.ContinueOnError)
			done := cli.GoPerformance(fs, selected)
			defer done()
			bind(fs, verb, &o)
			if err := fs.Parse(args[1:]); err != nil {
				return kit.Refused(verb + ": " + err.Error())
			}
			done()
			if o.item == "" && verb != "list" {
				return kit.Refused(verb + " requires --item")
			}
			return run(o)
		},
	})
}

func bind(fs *flag.FlagSet, verb string, o *options) {
	const repo = "git repo whose worktrees prove a --branch is live (default: cwd if it is a git repo)"
	switch verb {
	case "acquire":
		fs.StringVar(&o.kind, "kind", "", "claim kind: dispatch|route|file|close|verify")
		fs.StringVar(&o.item, "item", "", "item id to claim (the lock key)")
		fs.StringVar(&o.branch, "branch", "", "optional branch protecting the claim from age-only reclaim")
		fs.StringVar(&o.owner, "owner", "", "claim owner (default: session id)")
		fs.StringVar(&o.repo, "repo", "", repo)
	case "stale":
		fs.StringVar(&o.item, "item", "", "item id to probe")
		fs.StringVar(&o.repo, "repo", "", repo)
	case "release":
		fs.StringVar(&o.item, "item", "", "item id to release")
	}
}

func audit(verb, result, item, detail string) {
	if err := kit.Log(kit.Entry{Tool: "deskclaim", Verb: verb, Result: result, Detail: detail, Title: item}); err != nil {
		fmt.Fprintf(os.Stderr, "deskclaim: WARNING: could not write audit line: %v\n", err)
	}
}

func dash(s string) string { return cmp.Or(s, "-") }

func minutes(d time.Duration) int { return int(d.Round(time.Minute) / time.Minute) }

func acquire(o options) error {
	if o.kind == "" {
		return kit.Refused("acquire requires --kind (one of dispatch, route, file, close, verify)")
	}
	if !slices.Contains(claim.Kinds, o.kind) {
		return kit.Refused("acquire: unknown --kind " + o.kind + " (want one of dispatch, route, file, close, verify)")
	}
	dir, err := claim.Default()
	if err != nil {
		return err
	}
	live := probe{repo: repoOr(o.repo), owner: claim.Read(dir.File(o.item)).Owner}
	dir.Active = live.active
	owner := cmp.Or(o.owner, os.Getenv("DESK_SESSION"))
	if owner == "" {
		owner = kit.SessionTag()
	}
	g, err := dir.Acquire(claim.Claim{Kind: o.kind, Item: o.item, Owner: owner, Branch: o.branch})
	switch {
	case err != nil:
		audit("acquire", kit.ResultUnverifiable, o.item, err.Error())
		return err
	case !g.Acquired:
		msg := "refused: item " + o.item + " is already claimed by a live holder — do not proceed"
		audit("acquire", kit.ResultRefused, o.item, msg)
		return kit.Refused(msg)
	case g.Reclaimed:
		age, prior := minutes(g.Age), dash(g.PriorOwner)
		audit("acquire", kit.ResultOK, o.item, fmt.Sprintf("reclaimed age=%dm ttl=%dm prior-owner=%s because=%s kind=%s owner=%s",
			age, minutes(claim.StaleAfter), prior, noLiveSignal, o.kind, owner))
		fmt.Printf("deskclaim: reclaimed %s (age=%dm prior-owner=%s kind=%s owner=%s)\n", o.item, age, prior, o.kind, owner)
	default:
		audit("acquire", kit.ResultOK, o.item, "fresh kind="+o.kind+" owner="+owner)
		fmt.Printf("deskclaim: acquired %s (fresh, kind=%s owner=%s)\n", o.item, o.kind, owner)
	}
	return nil
}

func stale(o options) error {
	dir, err := claim.Default()
	if err != nil {
		return err
	}
	path := dir.File(o.item)
	line := func(age string, c claim.Claim, verdict, because string) {
		fmt.Printf("item=%s age=%sm ttl=%dm branch=%s holder=%s verdict=%s because=%s\n",
			o.item, age, minutes(claim.StaleAfter), dash(c.Branch), dash(c.Owner), verdict, because)
	}
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		line("-", claim.Claim{}, "unreadable", "no-claim")
		audit("stale", kit.ResultUnverifiable, o.item, "no claim")
		return kit.Unverifiable("stale: no claim for "+o.item, nil)
	} else if err != nil {
		line("-", claim.Claim{}, "unreadable", "stat-error")
		audit("stale", kit.ResultUnverifiable, o.item, "cannot stat claim: "+err.Error())
		return kit.Unverifiable("stale: cannot stat claim for "+o.item, err)
	}
	c := claim.Read(path)
	age := time.Since(info.ModTime())
	live := probe{repo: repoOr(o.repo), owner: c.Owner}
	dir.Active = live.active
	reclaimable, err := dir.IsStale(o.item)
	if err != nil {
		line(fmt.Sprint(minutes(age)), c, "unreadable", "read-error")
		audit("stale", kit.ResultUnverifiable, o.item, err.Error())
		return err
	}
	because := live.because
	if because == "" {
		if because = noLiveSignal; age <= claim.StaleAfter {
			because = "age-under-ttl"
		}
	}
	verdict := "live"
	if reclaimable {
		verdict = "stale"
	}
	line(fmt.Sprint(minutes(age)), c, verdict, because)
	audit("stale", kit.ResultOK, o.item, "verdict="+verdict+" because="+because)
	if !reclaimable {
		return kit.Refused("stale: " + o.item + " is live (because=" + because + ") — do not reclaim")
	}
	return nil
}

func release(o options) error {
	dir, err := claim.Default()
	if err != nil {
		return err
	}
	if err := dir.Release(o.item); err != nil {
		audit("release", kit.ResultUnverifiable, o.item, err.Error())
		return err
	}
	audit("release", kit.ResultOK, o.item, "released")
	fmt.Printf("deskclaim: released %s\n", o.item)
	return nil
}

func list(options) error {
	dir, err := claim.Default()
	if err != nil {
		return err
	}
	claims, err := dir.List()
	if len(claims) > 0 {
		slices.SortFunc(claims, func(a, b claim.Claim) int {
			return cmp.Or(strings.Compare(a.Kind, b.Kind), strings.Compare(a.Item, b.Item))
		})
		const row = "%-10s %-28s %-16s %s\n"
		fmt.Printf(row, "KIND", "ITEM", "OWNER", "BRANCH")
		fmt.Printf(row, "----", "----", "-----", "------")
		for _, c := range claims {
			fmt.Printf(row, dash(c.Kind), c.Item, dash(c.Owner), dash(c.Branch))
		}
	}
	if err != nil {
		audit("list", kit.ResultUnverifiable, "", err.Error())
		return err
	}
	if len(claims) == 0 {
		fmt.Println("(no claims)")
	}
	audit("list", kit.ResultOK, "", fmt.Sprintf("%d claims", len(claims)))
	return nil
}
