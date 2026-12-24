package main

import (
	"bytes"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/ruling"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

// action is who has to do what next on one issue.
type action struct {
	state, owner, title, url, act, evidence, verify string
	command                                         string
}

func (a action) next(state, owner, act string) action {
	a.state, a.owner, a.act = state, owner, act
	return a
}

func (a action) unknown(act string) action { return a.next("unknown", "desk", act) }
func (a action) prepare(act string) action { return a.next("prepare", "desk", act) }

func showCommand() *cobra.Command {
	return &cobra.Command{Use: "show owner/repo#issue", Short: "show who owns the next action on one issue", Args: cobra.ExactArgs(1),
		Long: `Look up the named issue in the current desk role. Reports a ready human action, desk or verifier preparation, a prior ruling, stale evidence, an unreadable observation, or closure.

Verification uses statusgen and a clean checkout at the observed default branch. DESK_ROOTS maps owner/repo to the checkout; a matching working directory can also supply it. For a prepared human act, link the reviewed Markdown as a standalone [Runsheet](https://github.com/owner/repo/blob/COMMIT/path.md) line. The file must name this issue and contain one complete human-runsheet entry.

Exit 6 means a required observation could not be checked.`,
		RunE: func(_ *cobra.Command, args []string) error { return runShow(args[0]) }}
}

func runShow(ref string) error {
	slug, raw, _ := strings.Cut(ref, "#")
	n, err := strconv.Atoi(raw)
	dots := func(part string) bool { return part == "." || part == ".." }
	if err != nil || n <= 0 || raw != strconv.Itoa(n) || !slugForm.MatchString(slug) || slices.ContainsFunc(strings.Split(slug, "/"), dots) {
		return kit.Exit(kit.ExitRefused)
	}
	if err := begin("show"); err != nil {
		return err
	}
	failed := func(what string, err error, code int) error {
		say("deskinbox: %s could-not-check: %s%s", ref, what, ruling.Clean(err.Error()))
		return kit.Exit(code)
	}
	a, err := readAction(slug, n)
	if err != nil {
		return failed("", err, kit.ExitCodeOf(err))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s — %s\nState: %s\nNext owner: %s\nNext action: %s\n", ref, a.title, a.state, a.owner, a.act)
	if a.command != "" {
		b.WriteString("Command:\n" + a.command + "\n")
	}
	for _, line := range [][2]string{{"Issue", a.url}, {"Evidence", a.evidence}, {"Desk verification", a.verify}} {
		if line[1] != "" {
			fmt.Fprintf(&b, "%s: %s\n", line[0], line[1])
		}
	}
	if _, err := fmt.Print(b.String()); err != nil {
		return failed("report write failed: ", err, kit.ExitUnverifiable)
	}
	if a.state == "unknown" {
		return kit.Exit(kit.ExitUnverifiable)
	}
	return nil
}

var runsheetLink = regexp.MustCompile(`(?im)^\s*\[runsheet\]\(([^)\s]+)\)\s*$`)

func readAction(slug string, number int) (action, error) {
	f, repo, err := openForge(slug)
	if err != nil {
		return action{}, err
	}
	is, err := f.GetIssueTyped(repo, number, forge.TargetIssue)
	if err != nil {
		return action{}, kit.Unverifiable("read named issue", err)
	}
	if is == nil || is.Number != number || is.IsPullRequest {
		return action{}, kit.Unverifiable("forge did not return the named issue", nil)
	}
	a := action{title: ruling.Clean(is.Title), url: ruling.Clean(is.URL)}
	queued, signOff := hasLabel(is.Labels, "needs-decision"), hasLabel(is.Labels, kit.VerifyGateLabel)
	switch state := strings.ToLower(is.State); {
	case state == "closed":
		return a.next("closed", "none", "Issue is closed."), nil
	case state != "open" && state != "opened":
		return a.unknown("Read the issue's current open or closed state."), nil
	case !signOff && !slices.ContainsFunc(escalation, func(l string) bool { return hasLabel(is.Labels, l) }):
		return a.prepare("No escalation or verification gate is present."), nil
	case !kit.EffectiveConfig().Configured():
		return a.unknown("Could not evaluate the issue's authority without a configured roster."), nil
	case signOff && queued:
		return a.prepare("Separate the unresolved decision from its verification sign-off card."), nil
	case !signOff && !trusted(is.Author):
		return a.prepare("Obtain the decision from a roster-trusted author."), nil
	}
	history, err := f.IssueTrustEvents(repo, number)
	if err != nil || history == nil || !history.BodyHistoryKnown {
		return a.unknown("Could not verify the issue body's edit history."), nil
	}
	if !history.BodyEdited.IsZero() {
		return a.prepare("Revalidate the edited issue packet and its authority."), nil
	}
	if signOff {
		return readSignOff(f, repo, is, a), nil
	}
	comments, err := f.ListCommentsTyped(repo, number, forge.TargetIssue)
	if err != nil {
		return a.unknown("Could not read the complete decision thread."), nil
	}
	brief := ruling.ReadBrief(f, repo, is.Body)
	out, needsPacket := screen(is, a, comments, brief)
	if links := runsheetLink.FindAllStringSubmatch(ruling.VisibleText(is.Body), -1); needsPacket && !queued && len(links) == 1 {
		return readRunsheet(f, repo, is, a, links[0][1]), nil
	}
	return out, nil
}

func trusted(who forge.Account) bool { return who.ID != 0 && kit.TrustedAuthorID(who.Login, who.ID) }

var (
	optionHeading = regexp.MustCompile(`(?i)^\s*#{1,6}\s*options?\b`)
	optionItem    = regexp.MustCompile(`^(?:[-*+]\s|(?:\*\*)?[A-Za-z0-9][.)])`)
	replyLetter   = regexp.MustCompile(`(?i)^(?:option\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-])`)
	replyRatifies = regexp.MustCompile(`(?i)^(?:i\s+)?(?:ratif(?:y|ied)|approved?)\b`)
	replyHolds    = regexp.MustCompile(`(?i)\?|\b(no|not|hold|wait|later|undecided|unsure|pending)\b|n['’]t\b`)
)

// question is the decision an issue asks now: the one in its body, or the last one a desk proposed.
type question struct {
	at          int    // index of the comment that proposed it, -1 for the body
	raw         string // the forge text it stands in
	text        string // what a reader sees of it
	shown, full ruling.Options
}

func (q question) sameOptions(text string) (bool, ruling.Options, ruling.Options) {
	same := func(a, b ruling.Options) bool {
		return !a.Stated() || slices.Equal(a.Letters, b.Letters) && slices.Equal(a.Texts, b.Texts)
	}
	shown, full := ruling.ParseOptions(text, false), ruling.ParseOptions(text, true)
	return same(shown, q.shown) && same(full, q.full), shown, full
}

// currentQuestion follows the desks' proposals. why is set when one of them cannot be relied on.
func currentQuestion(body string, comments []forge.Comment) (q question, why string) {
	q = question{at: -1, raw: body, text: ruling.VisibleText(body)}
	_, q.shown, q.full = q.sameOptions(q.text)
	for i, c := range comments {
		if c.Minimized || c.Author.Type != "Bot" && c.Author.Type != "" || !trusted(c.Author) {
			continue
		}
		text := ruling.VisibleText(c.Body)
		same, shown, full := q.sameOptions(text)
		switch {
		case same:
			continue
		case c.Author.Type == "":
			return q, "Reconcile the proposing identity: the forge reported no actor type for a newly proposed decision."
		case c.UpdatedAt == "" || c.UpdatedAt != c.CreatedAt:
			return q, "Reconcile the changed decision's edit history."
		}
		q = question{i, body + "\n" + c.Body, text, shown, full}
	}
	return q, ""
}

// answered looks for the ratifying human's latest reply to the question.
func answered(a action, q question, comments []forge.Comment) (action, bool) {
	for i := len(comments) - 1; i > q.at; i-- {
		c := comments[i]
		if c.Minimized || !kit.IsBlessAuthorityIDStrict(c.Author.Login, c.Author.ID) || c.Author.Type != "" && c.Author.Type != "User" {
			continue
		}
		if c.Author.Type == "" {
			return a.unknown("Reconcile the ratifying identity: the forge reported no actor type for its response."), true
		}
		spoke, err1 := time.Parse(time.RFC3339, c.CreatedAt)
		edited, err2 := time.Parse(time.RFC3339, c.UpdatedAt)
		if err1 != nil || err2 != nil || !spoke.Equal(edited) {
			return a.unknown("Reconcile the ratifying identity's edited or undated response."), true
		}
		lines := without(bodyLines(ruling.VisibleText(c.Body)), isBlank)
		if len(lines) > 0 && (q.at >= 0 || q.shown.Stated()) && !replyHolds.MatchString(strings.Join(lines, " ")) {
			first := strings.TrimSpace(ruling.Plain(lines[0]))
			letter := replyLetter.FindStringSubmatch(first)
			if replyRatifies.MatchString(first) || letter != nil && slices.Contains(q.shown.Letters, strings.ToUpper(letter[1])) {
				a.evidence = ruling.Clean(c.URL)
				return a.next("screened", "desk", "Already ruled. Record the ruling and update the issue."), true
			}
		}
		return a.prepare("Reconcile the ratifying identity's latest reply before asking again."), true
	}
	return a, false
}

// screen decides whether the decision is ready for the human. needsPacket means that nothing is asked in a
// form a human could answer, though a runsheet may still stand in.
func screen(is *forge.Issue, a action, comments []forge.Comment, brief string) (out action, needsPacket bool) {
	q, why := currentQuestion(is.Body, comments)
	if why != "" {
		return a.unknown(why), false
	}
	if out, ok := answered(a, q, comments); ok {
		return out, false
	}
	lines := bodyLines(q.text)
	listed, heading := ruling.Section(lines, optionHeading)
	listed = without(listed, func(l string) bool { return !optionItem.MatchString(strings.TrimSpace(l)) })
	fields := map[string][]string{}
	for _, l := range lines {
		if key, value, ok := strings.Cut(strings.TrimSpace(ruling.Plain(l)), ":"); ok {
			key = strings.ToLower(key)
			fields[key] = append(fields[key], strings.TrimSpace(value))
		}
	}
	// field is the one value given for a key, or "" for none, an empty one or several.
	field := func(key string) string {
		if len(fields[key]) != 1 {
			return ""
		}
		return fields[key][0]
	}
	said := q.raw + "\n" + q.text + "\n" + ruling.VisibleText(is.Body)
	for _, c := range comments {
		if kit.TrustedAuthorID(c.Author.Login, c.Author.ID) {
			said += "\n" + c.Body
		}
	}
	options := q.shown
	if !declaresRisk(said) {
		if heading && len(options.Texts) == 1 && len(listed) == 1 || !heading && field("option") != "" {
			return a.next("screened", "desk", "No fork. Proceed with the single stated option or route it to its owner."), false
		}
		caught, fallback := field("caught-by"), field("default")
		if caught != "" && !strings.HasPrefix(strings.ToLower(caught), "nothing") && fallback != "" {
			a.evidence = "Default: " + ruling.Clean(fallback) + "; caught by: " + ruling.Clean(caught)
			return a.next("screened", "desk", "Apply the documented reversible default."), false
		}
	}
	if !hasLabel(is.Labels, "needs-decision") || len(options.Texts) < 2 || len(options.Texts) != len(listed) || a.url == "" {
		return a.prepare("Prepare the unresolved decision and its options or link the verified human runsheet."), true
	}
	var choices []string
	for i, text := range options.Texts {
		if slices.Contains(options.Letters[:i], options.Letters[i]) {
			return a.prepare("Give each option a distinct reply letter."), false
		}
		if i == options.Recommended {
			text += " (recommended)"
		}
		choices = append(choices, options.Letters[i]+". "+ruling.Clean(text))
	}
	a.evidence = strings.Join(choices, " | ")
	a.verify = "The desk reads the authorized person's ruling on this issue, records it, and confirms the escalation label moved."
	if shape := ruling.ReplyShape(is.Body, brief); shape != "" {
		return a.next("ready", "human", "Reply on "+a.url+": "+shape), false
	}
	return a.next("ready", "human", "Reply on "+a.url+" with your chosen option ("+strings.Join(options.Letters, "/")+")."), false
}

var (
	fullCommit  = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
	placeholder = regexp.MustCompile(`<[[:alnum:]][[:alnum:]_./ -]*>`)
)

// readRunsheet checks the prepared command an issue links: committed, still current, about this issue, and one.
func readRunsheet(f forge.Forge, repo forge.Repo, is *forge.Issue, a action, target string) action {
	u, err := url.Parse(target)
	base := "/" + repo.Slug() + "/blob/"
	if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.Fragment != "" || u.RawQuery != "" ||
		!strings.HasPrefix(u.Path, base) || u.RawPath != "" {
		return a.prepare("Link the task's reviewed, commit-pinned runsheet in this repository.")
	}
	rev, file, _ := strings.Cut(strings.TrimPrefix(u.Path, base), "/")
	if !fullCommit.MatchString(rev) || path.Clean(file) != file || strings.HasPrefix(file, "/") || strings.HasPrefix(file, "../") ||
		!strings.HasSuffix(file, ".md") {
		return a.prepare("Link the current revision of the task's Markdown runsheet.")
	}
	branch, err := f.RepoDefaultBranch(repo)
	if err != nil || branch == "" {
		return a.unknown("Read the runsheet's default branch.")
	}
	regular := func(c *forge.FileContent) bool { return c.Exists && c.Kind == forge.FileRegular }
	pinned, err := f.ReadFile(repo, forge.ReadFileInput{File: file, Ref: rev})
	if err != nil || pinned == nil || !regular(pinned) {
		return a.unknown("Read the pinned runsheet as a committed regular file.")
	}
	current, err := f.ReadFile(repo, forge.ReadFileInput{File: file, Ref: branch})
	if err != nil || current == nil {
		return a.unknown("Read the current runsheet from the default branch.")
	}
	if !regular(current) || !bytes.Equal(current.Content, pinned.Content) {
		return a.next("stale", "desk", "Refresh the runsheet link to the current landed instructions.")
	}
	text := string(current.Content)
	command, count, at := "", 0, 0
	for i, l := range strings.Split(text, "\n") {
		if c, ok := strings.CutPrefix(l, "! "); ok {
			command, at = c, i+1
			count++
		}
	}
	words := strings.Fields(text)
	prose := strings.Join(words, " ")
	_, resume, _ := strings.Cut(text, "Resume:")
	if count != 1 || strings.TrimSpace(command) == "" || placeholder.MatchString(command) || strings.HasSuffix(strings.TrimRight(command, "\r"), `\`) ||
		!slices.Contains(words, fmt.Sprintf("%s#%d", repo.Slug(), is.Number)) || strings.TrimSpace(resume) == "" ||
		!strings.Contains(prose, "What the session did:") || !strings.Contains(prose, "Why:") {
		return a.prepare("Bind one complete human act, its authority and its post-act check to this issue in the runsheet.")
	}
	a.evidence = fmt.Sprintf("%s#L%d", target, at)
	hidden := func(r rune) bool { return !unicode.IsPrint(r) }
	if utf8.ValidString(command) && !strings.ContainsFunc(command, hidden) && scan.SurfaceSecrets("runsheet command", []byte(command)) == nil {
		a.command = command
	}
	a.verify = ruling.Clean(strings.Join(strings.Fields(resume), " "))
	return a.next("ready", "human", "Run the reviewed command at "+a.evidence+" using the authorized account.")
}
