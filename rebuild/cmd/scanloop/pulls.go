package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const branchPrefix = "chore/intake-scan-"

// scanPR is an open pull request that carries placeholders.
type scanPR struct {
	number  int
	branch  string
	created time.Time
	state   string // draft, ready, or "" when it is not known
}

const defaultWindow = 20 * time.Minute

// decide says whether the scan goes into the open pull request pr or starts a new one, which is always safe.
func (o *options) decide(pr *scanPR) (into bool, decision, why string) {
	const fresh, unknown = "FRESH-PR", "COULD-NOT-CHECK"
	if pr == nil || pr.number <= 0 {
		return false, fresh, "no open scan PR by this App is known — cut a fresh branch and draft PR"
	}
	w, age, n := cmp.Or(o.window, defaultWindow), o.now.Sub(pr.created), pr.number
	switch {
	case w < 0:
		return false, fresh, fmt.Sprintf("coalescing is disabled by configuration — #%d is left sealed at its current head", n)
	case pr.state == "ready":
		return false, fresh, fmt.Sprintf("#%d has been flipped ready-for-human — a flipped scan PR is push-quiet, so a post-flip push would "+
			"re-signal the review loop; this batch opens the next scan PR and #%d is left sealed for merge", n, n)
	case pr.state == "":
		return false, unknown, fmt.Sprintf("#%d is open but its draft/ready state could not be read — a PR that may already be flipped is never "+
			"pushed to, so cutting a fresh PR is the bounded direction", n)
	case pr.created.IsZero():
		return false, unknown, fmt.Sprintf("#%d is open but its creation time could not be read — an unmeasurable age never coalesces; "+
			"cutting a fresh PR is the bounded direction", n)
	case age < 0:
		return false, unknown, fmt.Sprintf(
			"#%d reports a creation time in the future (clock skew) — the age is not measurable, so it does not coalesce", n)
	case age < w:
		return true, "COALESCE", fmt.Sprintf("#%d is %s old, inside the %s window — push into its branch and regenerate its title and body",
			n, age.Round(time.Second), w)
	}
	return false, fresh, fmt.Sprintf("#%d is %s old, at or past the %s window — it stays sealed at a stable head so it can be reviewed and land; "+
		"this batch opens the next window's PR", n, age.Round(time.Second), w)
}

// readPulls lists the open pull requests of the target, and finds the scans of this App among them.
func readPulls(target string) (list *forge.OpenChanges, own []scanPR, err error) {
	fail := func(why string, err error) (*forge.OpenChanges, []scanPR, error) {
		return nil, nil, kit.Unverifiable("scanloop: "+why, err)
	}
	role, _, err := cred.SessionRole("scanloop")
	if err != nil {
		return fail("cannot establish which App's open scan PR to look for on "+
			target+" — whether a scan PR is already open is could-not-check, and a fresh PR cut on that "+
			"reading would duplicate it", err)
	}
	login, ok := kit.RoleAppLogin(role)
	if !ok {
		return fail("the roster binds no App login to the "+role+" role, so its open scan PR on "+target+
			" cannot be recognised — refusing rather than cutting a possible duplicate", nil)
	}
	f, err := open(target)
	if err == nil {
		list, err = f.ListOpenChanges(forge.RepoOf(target))
	}
	if err != nil {
		return fail("cannot read the open scan PR on "+target+" — whether one is already open is could-not-check, and a fresh PR cut on "+
			"that reading would duplicate it", err)
	}
	if list == nil {
		return fail("the open-change read returned nothing at all — not an empty list", nil)
	}
	for _, c := range list.Changes {
		if !strings.HasPrefix(c.HeadRef, branchPrefix) || !strings.EqualFold(c.Author.Login, login) {
			continue
		}
		pr := scanPR{number: c.Number, branch: c.HeadRef, state: "ready", created: utc(c.CreatedAt)}
		if c.Draft {
			pr.state = "draft"
		}
		own = append(own, pr)
	}
	return list, own, nil
}

// utc reads a time, zero when it is unreadable.
func utc(s string) (t time.Time) {
	if at, err := time.Parse(time.RFC3339, strings.TrimSpace(s)); err == nil {
		t = at.UTC()
	}
	return t
}

// pulls are the open scans, as the arguments or the forge name them.
type pulls struct {
	latest func() (*scanPR, error)  // the one that may take the next scan
	all    func() ([]scanPR, error) // whose placeholders must not be written again
}

func (o *options) pulls() pulls {
	type answer struct {
		list *forge.OpenChanges
		own  []scanPR
		err  error
	}
	read := sync.OnceValue(func() (a answer) {
		a.list, a.own, a.err = readPulls(o.target)
		return a
	})
	none := func() (*scanPR, error) { return nil, nil }
	all := func() ([]scanPR, error) {
		a := read()
		if a.err == nil && a.list.TruncatedAtCap {
			return nil, kit.Unverifiable(fmt.Sprintf("scanloop: the open-change read stopped at its cap of %d — an open scan carrier may be "+
				"among the changes not returned, and its placeholders would be written again", a.list.Cap), nil)
		}
		return a.own, a.err
	}
	switch named := o.named(); {
	case named != nil:
		fmt.Printf("open scan PR: #%d, as named by --scan-pr (the forge is not read for it)\n", named.number)
		fmt.Printf("open scan carriers: ONLY #%d, as named by --scan-pr — other open carriers are NOT read, "+
			"and a fresh scan may repeat their placeholders\n", named.number)
		return pulls{func() (*scanPR, error) { return named, nil }, func() ([]scanPR, error) { return []scanPR{*named}, nil }}
	case o.offline:
		fmt.Println("open scan PR: NOT READ (--offline) — only a --scan-pr can be coalesced into")
		fmt.Println("open scan carriers: NOT READ (--offline) — a scan dispatch is refused")
		return pulls{none, func() ([]scanPR, error) {
			return nil, kit.Unverifiable("scanloop: --offline — the open scan carriers are not read", nil)
		}}
	case o.window < 0:
		fmt.Println("open scan PR: not read — coalescing is disabled by configuration")
		fmt.Printf("open scan carriers: read from %s at the scan dispatch — their placeholders are left out\n", o.target)
		return pulls{none, all}
	}
	fmt.Printf("open scan PR: read from %s at the scan dispatch — any open scan PR by this App, from any session\n", o.target)
	fmt.Printf("open scan carriers: read from %s at the scan dispatch — their placeholders are left out\n", o.target)
	return pulls{func() (*scanPR, error) {
		a := read()
		if a.err != nil {
			return nil, a.err
		}
		return o.latest(a.list, a.own)
	}, all}
}

// latest prefers a draft, then the youngest.
func (o *options) latest(list *forge.OpenChanges, own []scanPR) (*scanPR, error) {
	if len(own) > 0 {
		rank := func(pr scanPR) int { return strings.Index("draft ready", pr.state) }
		own = slices.Clone(own)
		slices.SortStableFunc(own, func(a, b scanPR) int { return cmp.Or(rank(a)-rank(b), b.created.Compare(a.created)) })
		return &own[0], nil
	}
	if !list.TruncatedAtCap {
		return nil, nil
	}
	// The list starts with the youngest, so one that reaches back beyond the window missed nothing that still counts.
	var oldest time.Time
	for _, c := range list.Changes {
		if at := utc(c.CreatedAt); !at.IsZero() && (oldest.IsZero() || at.Before(oldest)) {
			oldest = at
		}
	}
	if w := cmp.Or(o.window, defaultWindow); oldest.IsZero() || o.now.Sub(oldest) < w {
		return nil, kit.Unverifiable(fmt.Sprintf("scanloop: the open-change read stopped at its cap of %d inside the %s coalesce window — "+
			"an open scan PR may be among the changes not returned", list.Cap, w), nil)
	}
	return nil, nil
}

// carried maps each placeholder that another open scan holds to the number of that pull request.
func (o *options) carried(p pulls, writing string) (map[string]int, error) {
	all, err := p.all()
	if err != nil {
		return nil, kit.Unverifiable("scanloop: cannot read the open scan carriers on "+o.target+
			" — which placeholders they already carry is could-not-check, and a fresh scan written on that "+
			"reading would duplicate them", err)
	}
	slices.SortFunc(all, func(a, b scanPR) int { return a.number - b.number })
	out := map[string]int{}
	for _, pr := range all {
		if pr.branch == writing {
			continue
		}
		f, err := open(o.target)
		var files []forge.ChangedFile
		if err == nil {
			files, err = f.ListChangedFiles(forge.RepoOf(o.target), pr.number)
		}
		if err != nil {
			return nil, kit.Unverifiable(fmt.Sprintf("scanloop: cannot read the files open scan carrier #%d "+
				"carries — writing the scan without excluding them would duplicate its placeholders", pr.number), err)
		}
		for _, file := range files {
			for _, path := range []string{file.Filename, file.PreviousFilename} {
				if _, seen := out[path]; !seen && strings.HasPrefix(path, scanDir+"/") {
					out[path] = pr.number
				}
			}
		}
	}
	return out, nil
}
