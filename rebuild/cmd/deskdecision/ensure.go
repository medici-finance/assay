package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/ruling"
)

const queueLabel = "needs-decision"

// ensure is one run. target is the repository, once it is known.
type ensure struct {
	file, repo, at, role string
	held, dryRun         bool

	target string
	on     forge.Repo
	forge  forge.Forge
	brief  brief
}

type brief struct {
	id, title, core string
	front           ruling.Front
}

type outcome struct {
	code      int
	state     string
	number    int
	attempted bool
}

func say(format string, a ...any)  { fmt.Printf("decision-issue: "+format+"\n", a...) }
func warn(format string, a ...any) { fmt.Fprintf(os.Stderr, "decision-issue: "+format+"\n", a...) }

func done(state, format string, a ...any) outcome {
	say(format, a...)
	return outcome{state: state}
}

func refused(format string, a ...any) outcome {
	warn("refused: "+format, a...)
	return outcome{code: kit.ExitRefused, state: "refused"}
}

func unverifiable(cause error, format string, a ...any) outcome {
	warn("unverifiable: "+format, a...)
	if cause != nil {
		warn("cause: %s", kit.StripControl(cause.Error()))
	}
	return outcome{code: kit.ExitUnverifiable, state: "unverifiable"}
}

var (
	stages     = []string{"creation", "start", "spec"}
	number     = regexp.MustCompile(`^[0-9]+$`)
	link       = regexp.MustCompile(`\]\(|https?://`)
	repoPath   = regexp.MustCompile(`docs/streams/|\.\./`)
	gateMarker = regexp.MustCompile(`decision-gate:\s*([^\s>]+)`)
	oldMarker  = regexp.MustCompile(`<!--\s*needs-decision:\s*([^\s>]+)`)
)

func or(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func (e *ensure) run() outcome {
	if !slices.Contains(stages, e.at) {
		return refused("--at must be creation|start|spec (got '%s')", e.at)
	}
	fi, err := os.Stat(e.file)
	var raw []byte
	if err == nil && fi.Mode().IsRegular() {
		raw, err = os.ReadFile(e.file)
	} else {
		err = os.ErrNotExist
	}
	if err != nil {
		return refused("brief file not found: %s", e.file)
	}
	lines := ruling.Lines(string(raw))
	fm := ruling.Frontmatter(lines)
	if strings.Trim(strings.Join(fm, ""), "\n") == "" {
		return refused("%s has no frontmatter block — not a brief-v1 file", e.file)
	}
	id, block := fm.Scalar("brief"), ruling.Block(lines)
	e.brief = brief{id: id, title: fm.Scalar("title"), core: block, front: fm}
	if id == "" {
		return refused("frontmatter has no brief: id")
	}
	if gate := fm.Scalar("gate"); gate != "human" {
		return done("not-gated", "not-gated: %s gate=%s — no decision issue applies", id, or(gate, "<absent>"))
	}
	if !e.held && rowDone(e.file) {
		return done("not-needed", "not-needed: %s is already done on the board (if the decision-gate hold refused a change to it, "+
			"re-run with --held)", id)
	}
	trigger := or(fm.Scalar("decision-trigger"), "start")
	if !slices.Contains(stages, trigger) {
		return refused("%s decision-trigger must be creation|start|spec (got '%s')", id, trigger)
	}
	if trigger == "spec" {
		if out, waits := e.unripe(); waits {
			return out
		}
	} else if slices.Index(stages, e.at) < slices.Index(stages, trigger) {
		return done("deferred", "deferred: %s decision-trigger=%s — the %s stage owns the filing (this run is --at %s)", id, trigger, trigger, e.at)
	}
	repo := strings.TrimSpace(e.repo)
	if repo == "" {
		if wd, err := os.Getwd(); err == nil {
			repo, _ = forge.OriginSlug(wd)
		}
		if strings.TrimSpace(repo) == "" {
			return unverifiable(nil, "no --repo given and the cwd has no origin remote")
		}
	}
	owner, name, _ := strings.Cut(repo, "/")
	if owner == "" || name == "" {
		return refused("--repo must be owner/name (got '%s')", repo)
	}
	e.target, e.on = repo, forge.Repo{Owner: owner, Name: name}
	named := fm.Scalar("decision-issue")
	num := strings.TrimPrefix(named, "#")
	if named != "" && !number.MatchString(num) {
		return refused("%s frontmatter decision-issue: '%s' is not an issue number — set it to the bare number of the decision issue "+
			"(or remove it) so ensure does not have to guess whether one exists", id, named)
	}
	err = e.open()
	if named != "" {
		n, _ := strconv.Atoi(num)
		var item *forge.Issue
		if err == nil {
			item, err = e.forge.GetIssue(e.on, n)
		}
		if err != nil || item == nil || item.Number != n {
			return unverifiable(err, "%s frontmatter names decision-issue #%s, which could not be read on %s — refusing to create "+
				"(a duplicate gate issue is the expensive direction); retry next cycle", id, num, repo)
		}
		return e.exists(item, num, "named by the brief's frontmatter decision-issue: "+num)
	}
	if err == nil {
		hit, out := e.find()
		if hit == nil {
			return out
		}
		if hit.number > 0 {
			item, err := e.forge.GetIssue(e.on, hit.number)
			if err != nil || item == nil || item.Number != hit.number {
				return unverifiable(err, "candidate decision issue #%d for %s could not be read on %s — refusing to create; retry next cycle",
					hit.number, id, repo)
			}
			return e.exists(item, strconv.Itoa(hit.number), "matched marker "+hit.kind+": "+hit.id)
		}
		return e.create(trigger)
	}
	return unverifiable(err, sweepFailed, repo)
}

// resolve is replaced in tests, which run without a forge.
var resolve = forge.Open

func (e *ensure) open() (err error) {
	if resolve == nil {
		return kit.Unverifiable("no forge resolver", nil)
	}
	if e.forge, _, err = resolve(e.on, e.role); err == nil && e.forge == nil {
		err = kit.Unverifiable("the forge resolver returned no forge", nil)
	}
	return err
}

const sweepFailed = "could not sweep %s for existing decision issues — refusing to create (a duplicate gate issue is the expensive " +
	"direction); retry next cycle"

// unripe answers for a brief whose decision the spec step still has to write.
func (e *ensure) unripe() (outcome, bool) {
	id, block := e.brief.id, e.brief.core
	placeholder := block != "" && ruling.Placeholder(block)
	switch {
	case block != "" && !placeholder:
		return outcome{}, false
	case e.at == "spec" && placeholder:
		return refused("%s decision-trigger=spec but its '## Human decision' section is still only a placeholder (an HTML comment or a "+
			"'Decision-trigger: spec' marker line) — the spec step must author it (context, numbered options, a 'Default if no answer:' line) "+
			"before this stage can file (that authored section IS what ripens a spec-trigger brief)", id), true
	case e.at == "spec":
		return refused("%s decision-trigger=spec but the brief has no '## Human decision' section — the spec step must author it before "+
			"this stage can file (that authored section IS what ripens a spec-trigger brief)", id), true
	case placeholder:
		return done("deferred", "deferred: %s decision-trigger=spec — the '## Human decision' section is only a placeholder, not yet authored; "+
			"the executor authors it at the pickup design/plan step and commits it into the brief, then re-run with --at spec", id), true
	}
	return done("deferred", "deferred: %s decision-trigger=spec — Human decision section not yet authored; the pickup design/plan step "+
		"authors it, then re-run with --at spec", id), true
}

// rowDone reads the brief's row on the board beside it.
func rowDone(file string) bool {
	raw, _ := os.ReadFile(filepath.Join(filepath.Dir(file), "README.md"))
	for _, row := range ruling.Lines(string(raw)) {
		if strings.Contains(row, "]("+filepath.Base(file)+")") {
			cells := strings.SplitN(row, "|", 7)
			return len(cells) > 5 && strings.Trim(cells[5], " \t\n\v\f\r") == "done"
		}
	}
	return false
}

// exists reports the issue the brief already has. shown is its number as the brief spells it.
func (e *ensure) exists(item *forge.Issue, shown, how string) outcome {
	state := strings.ToUpper(strings.TrimSpace(item.State))
	if slices.Contains(item.Labels, "human-decided") {
		state += ", human-decided"
	}
	url := fmt.Sprintf("%s#%d", e.target, item.Number)
	if strings.TrimSpace(item.URL) != "" {
		url = kit.StripControl(item.URL)
	}
	out := done("exists", "exists: #%s (%s) — %s — %s — a brief that ever had a decision issue never gets a second one", shown, state, url, how)
	out.number = item.Number
	if e.dryRun {
		core := or(e.brief.core, e.brief.front.Synthesized())
		if reply := ruling.OlderReply(e.brief.front, e.brief.id, core, item.Number, item.State, item.Body); reply != "" {
			warn("%s", reply)
		}
	}
	return out
}

type marked struct {
	number   int
	kind, id string
}

// find looks for an issue that carries the brief's marker, in any state. Without one the hit's
// number is 0; a nil hit is a search that could not finish.
func (e *ensure) find() (*marked, outcome) {
	id, other := e.brief.id, ruling.OtherSpelling(e.brief.id)
	found := e.labelled()
	for _, s := range []struct {
		legacy      bool
		first, next string
	}{
		{false, sweepFailed, "could not sweep %s for existing decision issues under the legacy spelling %s — refusing to create; retry next cycle"},
		{true, "could not sweep %s for legacy needs-decision: decision issues — refusing to create; retry next cycle",
			"could not sweep %s for legacy needs-decision: decision issues under the spelling %s — refusing to create; retry next cycle"},
	} {
		query := forge.SearchIssuesInput{DecisionGateMarkers: true, DecisionGateLegacy: s.legacy, DecisionGateBrief: id}
		hits, err := e.forge.SearchIssues(e.on, query)
		if err != nil {
			return nil, unverifiable(err, s.first, e.target)
		}
		found = append(found, hits...)
		if other != "" {
			query.DecisionGateBrief = other
			if hits, err = e.forge.SearchIssues(e.on, query); err != nil {
				return nil, unverifiable(err, s.next, e.target, other)
			}
			found = append(found, hits...)
		}
		if hit := match(found, id); hit.number > 0 {
			return &hit, outcome{}
		}
		found = nil
	}
	return &marked{}, outcome{}
}

// labelled reads the queue's issues titled for the brief. The search index can lag behind them.
// What cannot be read here is left to the search.
func (e *ensure) labelled() (found []forge.IssueSearchResult) {
	list, err := e.forge.ListIssues(e.on, forge.IssueListQuery{State: "all", Label: queueLabel})
	if err != nil || list == nil {
		return nil
	}
	for _, s := range list.Issues {
		rest, ok := strings.CutPrefix(s.Title, "Decision: ")
		id, _, titled := strings.Cut(rest, " — ")
		if !ok || !titled || ruling.NormalID(strings.TrimSpace(id)) != ruling.NormalID(e.brief.id) {
			continue
		}
		if item, err := e.forge.GetIssue(e.on, s.Number); err == nil && item != nil {
			found = append(found, forge.IssueSearchResult{Number: s.Number, Body: item.Body})
		}
	}
	return found
}

func match(found []forge.IssueSearchResult, id string) marked {
	slices.SortStableFunc(found, func(a, b forge.IssueSearchResult) int { return a.Number - b.Number })
	for _, f := range found {
		if m := gateMarker.FindStringSubmatch(f.Body); m != nil && ruling.NormalID(m[1]) == ruling.NormalID(id) {
			return marked{f.Number, "decision-gate", m[1]}
		}
		if m := oldMarker.FindStringSubmatch(f.Body); m != nil && ruling.NormalID(m[1]) == ruling.NormalID(id) {
			return marked{f.Number, "needs-decision", m[1]}
		}
	}
	return marked{}
}

// compose writes the issue's text, or refuses one that a reader could not decide from alone.
func (e *ensure) compose() (string, *outcome) {
	b, core := e.brief, e.brief.core
	if core == "" {
		warn("NOTICE: no author default — blocks (no '## Human decision' section; falling back to the synthesized body, which the tool " +
			"composes with its own 'none' default — an author-written one is preferred)")
		core = b.front.Synthesized()
	} else if !ruling.HasDefault(core) {
		out := refused("%s has a '## Human decision' section with no parseable default — every author-written section must carry either "+
			"'Default if no answer: <text> after <YYYY-MM-DD>' or the literal 'Default if no answer: none — blocks until answered' "+
			"(a default written by the tool on the author's behalf is exactly what this forbids)", b.id)
		return "", &out
	}
	reply, problem := ruling.ReplyHelp(b.front, b.id, core, "this issue as filed")
	if problem != "" {
		warn("NOTICE: no Ruling-Subject line — %s; no reply on this issue can rule until that is fixed.", problem)
	}
	body := strings.TrimRight("<!-- decision-gate: "+b.id+" -->\n\n"+
		"A human decision is needed on work item `"+b.id+"` — **"+b.title+"**. Everything needed to\n"+
		"decide is in this issue.\n\n"+reply+"\n\n"+core, "\n")
	matching := func(re *regexp.Regexp) (out string) {
		for i, l := range strings.Split(body, "\n") {
			if re.MatchString(l) {
				out += fmt.Sprintf("%d:%s\n", i+1, l)
			}
		}
		return out
	}
	if bad := matching(link); bad != "" {
		out := refused("composed body is not self-contained — it carries a markdown link or URL. The reader must be able to decide from the " +
			"issue alone; inline the content instead (fix the brief's '## Human decision' section or its gate-why/why). Offending lines:")
		fmt.Fprint(os.Stderr, bad)
		return "", &out
	}
	if paths := matching(repoPath); paths != "" {
		warn("NOTICE: body mentions repo-relative paths — fine as prose about what the work touches, but the reader must not NEED to open them:")
		fmt.Fprint(os.Stderr, paths)
	}
	return body, nil
}

func (e *ensure) create(trigger string) outcome {
	body, stop := e.compose()
	if stop != nil {
		return *stop
	}
	title, repo := "Decision: "+e.brief.id+" — "+e.brief.title, e.target
	if e.dryRun {
		say("dry-run: would file on %s as:", repo)
		fmt.Printf("--- title ---\n%s\n--- body ---\n%s\n--- end ---\n", title, body)
		return done("dry-run", "dry-run: no existing decision issue for %s on %s — a real run would create one", e.brief.id, repo)
	}
	// The issue has no number yet, so the filing is charged to the repository's own budget.
	if err := kit.AllowWriteRepoWide("deskdecision", repo); err != nil {
		why := kit.StripControl(err.Error())
		switch kit.ExitCodeOf(err) {
		case kit.ExitRefused:
			return refused("issue create was not attempted on %s: %s", repo, why)
		case kit.ExitRateLimited:
			warn("rate-limited: issue create was not attempted on %s: %s", repo, why)
			return outcome{code: kit.ExitRateLimited, state: "rate-limited"}
		}
		return unverifiable(nil, "issue create was not attempted on %s: %s", repo, why)
	}
	labels, err := e.forge.ListLabels(e.on)
	labelled := err == nil && slices.ContainsFunc(labels, func(l string) bool { return strings.EqualFold(strings.TrimSpace(l), queueLabel) })
	if !labelled {
		warn("NOTICE: label '%s' does not exist on %s — filing UNLABELED (a reader of the %s queue will not see it); create the label on the "+
			"repo to route later filings", queueLabel, repo, queueLabel)
	}
	ref, err := e.forge.FileIssue(e.on, forge.IssueInput{Title: title, Body: body + "\n"})
	if err == nil && (ref == nil || ref.Number <= 0) {
		err = errors.New("the forge returned no issue")
	}
	if err != nil {
		if kit.ExitCodeOf(err) == kit.ExitRefused {
			return refused("issue create was refused on %s: %s", repo, kit.StripControl(err.Error()))
		}
		out := unverifiable(nil, "issue create failed on %s: %s", repo, kit.StripControl(err.Error()))
		out.attempted = true
		return out
	}
	url := or(kit.StripControl(ref.URL), fmt.Sprintf("%s#%d", repo, ref.Number))
	if labelled {
		_, err := e.forge.ApplyLabels(e.on, ref.Number, forge.LabelChange{Target: forge.TargetIssue,
			Add: []forge.LabelSpec{{Name: queueLabel, Color: "d93f0b", Description: "a human decision is needed"}}})
		if err != nil {
			warn("NOTICE: the issue was filed but the '%s' label could not be applied to it (%s) — label it by hand", queueLabel,
				kit.StripControl(err.Error()))
		}
	}
	out := done("created", "decision-issue: %s created for %s (trigger=%s, filed at %s)", url, e.brief.id, trigger, e.at)
	out.number, out.attempted = ref.Number, true
	return out
}
