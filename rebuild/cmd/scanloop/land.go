package main

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/issueflow"
	"github.com/medici-finance/assay/rebuild/internal/itemref"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// land records the exit that somebody chose for a parked issue. declared is the loop the session itself named.
func land(args []string, declared string) error {
	r := IntakeExitRecord{Schema: exitSchema, Source: "issue", DecidedBy: "judgment", SessionTag: ownSessionTag()}
	fs := flag.NewFlagSet("land", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	text := func(name string, to *string) {
		fs.Func(name, "", func(s string) error { *to = strings.TrimSpace(s); return nil })
	}
	text("item", &r.Item)
	text("exit", (*string)(&r.Exit))
	text("artifact", &r.Artifact)
	text("tier", &r.TriagerTier)
	text("detail", &r.Detail)
	text("kind", &r.Kind)
	text("dispatch-ref", &r.DispatchRef)
	text("opened", &r.Opened)
	file, reader := fs.String("handoff", "", ""), fs.String("handoff-reader", "", "")
	if err := fs.Parse(args); err != nil {
		return kit.Refused("scanloop land: bad flags: " + clip(err.Error(), 80))
	}
	if fs.NArg() != 0 {
		return kit.Refused("scanloop land: unexpected arguments: " + clip(strings.Join(fs.Args(), " "), 80))
	}
	declared = strings.TrimSpace(declared)
	role, known := kit.CanonicalLoopName(declared)
	if !known || role == "driver" || !slices.Contains(roles, role) {
		return kit.Refused("scanloop land: $DESK_LOOP is not a canonical desk loop name in the closed role set (" +
			strings.Join(roles[:len(roles)-1], ", ") + "); got " +
			clip(declared, len("pr-review-desk")) + ". Run it from a desk window that declares its loop.")
	}
	if !slices.Contains(exits, string(r.Exit)) {
		return kit.Refused("the item was emitted for routing and came back UNROUTED. " +
			"Emitting is not an exit — route it to one of: " + strings.Join(exits, ", "))
	}
	if *file == "" && (r.Exit == bug || r.Exit == placeholder) {
		return kit.Refused("scanloop land: --exit " + string(r.Exit) + " records a judgment, so it needs --handoff " +
			"<intake-handoff-v1 JSON> and --handoff-reader <version>; without one the issue is parked with nothing the board can assess")
	}
	if r.Opened != "" {
		at, err := time.Parse(time.RFC3339, r.Opened)
		if err != nil {
			return kit.Refused("scanloop land: --opened does not parse as an RFC 3339 time; got " + clip(r.Opened, 40))
		}
		r.Opened = at.UTC().Format(time.RFC3339)
	}
	if repo, _, ok := strings.Cut(r.Item, "#"); ok {
		r.Repo = repo
	}
	r.TriagerRole, r.Triaged = role, time.Now().UTC().Format(time.RFC3339)
	if *file != "" {
		return landHandoff(r, *file, *reader)
	}
	if *reader != "" {
		return kit.Refused("--handoff-reader requires --handoff")
	}
	wrote, err := r.save(func() error { return r.audit(routing) })
	switch {
	case err != nil:
		return err
	case !wrote:
		fmt.Printf("scanloop land: %s already left by %s; nothing written\n", r.Item, r.Exit)
		return nil
	}
	fmt.Printf("scanloop land: %s -> %s (%s) recorded as a %s-tier judgment by %s\n",
		r.Item, r.Exit, cmp.Or(r.Artifact, r.Detail), r.TriagerTier, role)
	if r.Exit == rejectedWatching && r.Opened == "" {
		fmt.Printf("scanloop land: NOTE %s was recorded without --opened, so it does not end replay of the issue; "+
			"land it again with the EMITTED line's --opened\n", r.Item)
	}
	return nil
}

func landHandoff(r IntakeExitRecord, file, reader string) error {
	if reader != issueflow.Schema {
		return kit.Refused("--handoff requires a supported --handoff-reader version")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return kit.Unverifiable("cannot read intake handoff", err)
	}
	h, err := issueflow.Decode(raw)
	if err != nil {
		return kit.Refused("invalid intake handoff: " + err.Error())
	}
	if err := r.check(); err != nil {
		return err
	}
	if h.Item != r.Item || h.Opened != r.Opened || h.DecidingRole != r.TriagerRole {
		return kit.Refused("handoff must bind this event and the acting role")
	}
	if h.Disposition == issueflow.NeedsScoping && r.TriagerTier != "strong" {
		return kit.Refused("authoring handoff requires a strong deciding session")
	}
	if a := h.AssessNew(r.Item, r.Opened, time.Now().UTC()); a.State != "observed" && a.State != "external-wait" {
		return kit.Refused("intake disposition: " + a.Reason)
	}
	if h.Disposition != issueflow.External {
		if err := checkSuccessor(h, r.Repo); err != nil {
			return err
		}
	}
	left, other := false, Exit("")
	if err := locked(func(dir string) error {
		all, err := readExits(filepath.Join(dir, exitFile))
		for _, prev := range all {
			if prev.sameEvent(r) {
				left = true
				if prev.Exit != r.Exit {
					other = prev.Exit
				}
			}
		}
		return err
	}); err != nil {
		return err
	}
	if !left {
		if _, err := r.save(func() error { return r.audit(routing) }); err != nil {
			return err
		}
	}
	if err := saveHandoff(h); err != nil {
		return err
	}
	if other != "" {
		fmt.Printf("scanloop land: %s already left by %s; that exit is immutable and --exit %s was NOT recorded\n", r.Item, other, r.Exit)
	}
	fmt.Printf("scanloop land: %s disposition revision %d recorded; successor admission remains independent\n", r.Item, h.Revision)
	return nil
}

// checkSuccessor makes sure that somebody still owes the work the judgment passes on: an open issue or a brief of this tree.
func checkSuccessor(h issueflow.IntakeHandoff, home string) error {
	repo, number, ok := strings.Cut(h.Successor, "#")
	if !ok {
		return checkBrief(h)
	}
	n, err := strconv.Atoi(number)
	if err != nil {
		return kit.Refused("invalid successor issue")
	}
	repo = cmp.Or(repo, home)
	f, err := open(repo)
	if err != nil {
		return err
	}
	at := forge.RepoOf(repo)
	issue, err := f.GetIssueTyped(at, n, kit.TargetIssue)
	if err != nil {
		return kit.Unverifiable("cannot read handoff successor", err)
	}
	if issue.State != "open" {
		own := strings.EqualFold(h.Item, fmt.Sprintf("%s#%d", at.Slug(), n))
		if issue.State != "closed" || !own || h.Disposition != issueflow.Repair || !h.Delivered || h.Route != "qualification" {
			return kit.Refused("successor is not open; retain successor-owed work")
		}
	}
	if a := (admission{event: event{repo: repo, number: n}}); a.judge() != admitted {
		return kit.Unverifiable("successor trust is not admitted", nil)
	}
	if issue.State == "closed" {
		return checkRepair(f, at, n, strings.TrimSpace(h.Evidence))
	}
	return nil
}

func checkBrief(h issueflow.IntakeHandoff) error {
	stream, number, ok := strings.Cut(h.Successor, "/")
	if !ok {
		return kit.Refused("successor has no typed owner")
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	dir, err := os.OpenRoot(filepath.Join(root, "docs", "streams", stream))
	if err != nil {
		return kit.Unverifiable("cannot read successor brief owner", err)
	}
	defer dir.Close()
	list, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer list.Close()
	names, err := list.Readdirnames(-1)
	if err != nil {
		return err
	}
	names = slices.DeleteFunc(names, func(name string) bool {
		rest, ok := strings.CutPrefix(name, "brief-"+number)
		return !ok || rest != ".md" && !strings.HasPrefix(rest, "-") || !strings.HasSuffix(rest, ".md")
	})
	if len(names) != 1 {
		return kit.Refused("successor brief is missing or ambiguous")
	}
	raw, err := dir.ReadFile(names[0])
	if err != nil {
		return kit.Unverifiable("cannot read successor brief", err)
	}
	front := briefdoc.Frontmatter(string(raw))
	fields, err := briefdoc.ParseFields(front)
	if front == "" || err != nil {
		return kit.Refused("successor lacks brief frontmatter")
	}
	id, tail := fields.Values["brief"], ":"+stream+":"
	if id != h.Successor && !strings.HasSuffix(id, tail+number) && !strings.HasSuffix(id, tail+"b-"+number) {
		return kit.Refused("successor file declares another brief")
	}
	if h.Disposition == issueflow.NeedsScoping && fields.Values["exec-tier"] != "strong" {
		return kit.Refused("successor authoring brief does not declare strong execution")
	}
	return nil
}

// checkRepair makes sure that a closed issue was closed by a repair which landed after the issue was last reopened: the
// one that evidence names, or else the change that closed the issue.
func checkRepair(f forge.Forge, repo forge.Repo, issue int, evidence string) error {
	ref, bad := itemref.Parse(evidence)
	isURL := strings.Contains(evidence, "://")
	if bad != nil && (isURL || len(strings.Fields(evidence)) == 1 && strings.ContainsAny(evidence, "#!")) {
		return kit.Refused("cannot identify the cited repair; provide its change reference or canonical change URL")
	}
	if bad == nil && (ref.Kind == kit.TargetIssue || ref.Repo != "" && !strings.EqualFold(ref.Repo, repo.Slug())) {
		return kit.Refused("the cited repair must name a change in the source repository")
	}
	history, err := f.IssueStateEvents(repo, issue)
	if err != nil || history == nil || !history.Complete {
		return kit.Unverifiable("cannot establish the closed source issue's full change history", err)
	}
	var reopened time.Time
	for _, e := range history.Events {
		if e.Kind != "reopened" {
			continue
		}
		at, err := time.Parse(time.RFC3339, e.CreatedAt)
		if err != nil || at.IsZero() {
			return kit.Unverifiable("cannot determine when the source issue reopened", err)
		}
		if at.After(reopened) {
			reopened = at
		}
	}
	if bad != nil {
		if !reopened.IsZero() {
			return kit.Unverifiable("closing links have no merge time; cite the change that delivered the repair after the latest reopen", nil)
		}
		for _, c := range history.ClosingChanges {
			if c.Merged && c.Number > 0 && c.Repo != "" {
				return closingLanded(f, c)
			}
		}
		return kit.Refused("no merged closing change; cite the merged repair in the source repository")
	}
	c, err := f.GetPullRequest(repo, ref.Number)
	if err != nil {
		return kit.Unverifiable("cannot read merged repair for qualification", err)
	}
	switch merged := c != nil && (c.Merged || c.MergedAt != ""); {
	case c == nil || c.Number != ref.Number:
		return kit.Unverifiable("cannot identify the cited repair change", nil)
	case isURL && strings.TrimSuffix(evidence, "/") != strings.TrimSuffix(c.URL, "/"):
		return kit.Unverifiable("the source forge did not confirm the cited change URL", nil)
	case c.State != "open" && c.State != "closed":
		return kit.Unverifiable("the cited repair has no recognized change state", nil)
	case c.State == "open" && merged:
		return kit.Unverifiable("the cited repair is open but carries a merge signal", nil)
	case !merged:
		return kit.Refused("the cited repair change has not merged; retain successor-owed work")
	}
	if !reopened.IsZero() || c.MergedAt != "" {
		if at, err := time.Parse(time.RFC3339, c.MergedAt); err != nil || !at.After(reopened) {
			return kit.Unverifiable("cannot place the cited repair's merge in the current issue cycle", err)
		}
	}
	if err := change.RequireDefaultBranchMerge(f, repo, c); err != nil {
		return err
	}
	links, err := workref.ParseTrailers(c.Body)
	if err != nil || len(links) != 1 || links[0].Kind != workref.TrailerIssue || links[0].Value != strconv.Itoa(issue) ||
		links[0].Repo != "" && !strings.EqualFold(links[0].Repo, repo.Slug()) {
		return kit.Refused("the merged repair must name the closed source issue in its work trailer; retain successor-owed work")
	}
	return nil
}

func closingLanded(f forge.Forge, c forge.ClosingChange) error {
	i := strings.LastIndex(c.Repo, "/")
	if i <= 0 || i == len(c.Repo)-1 {
		return kit.Unverifiable("cannot identify the closing change's repository", nil)
	}
	repo := forge.Repo{Owner: c.Repo[:i], Name: c.Repo[i+1:]}
	pr, err := f.GetPullRequest(repo, c.Number)
	if err != nil {
		return kit.Unverifiable("cannot read the merged closing change", err)
	}
	return change.RequireDefaultBranchMerge(f, repo, pr)
}
