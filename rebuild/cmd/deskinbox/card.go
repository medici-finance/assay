package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/ruling"
)

// detail is what an item's own page says. An item whose detail was not read is unread, never empty.
type detail struct {
	read     bool
	body     string
	comments []comment
	brief    string
}

type comment struct{ author, body string }

func readDetail(it item) detail {
	f, repo, err := openForge(it.repo)
	if err != nil {
		return detail{}
	}
	is, err := f.GetIssueTyped(repo, it.Number, forge.TargetIssue)
	if err != nil {
		return detail{}
	}
	cs, ok := listComments(repo, it.Number)
	if !ok {
		return detail{}
	}
	return detail{true, is.Body, cs, ruling.ReadBrief(f, repo, is.Body)}
}

// listComments reads a thread over GitHub's REST lists, whole or not at all.
func listComments(repo forge.Repo, number int) (out []comment, ok bool) {
	role, _, err := cred.SessionRole("deskinbox")
	if err != nil {
		return nil, false
	}
	if res, err := forge.KindFor(repo); err == nil && res.Kind != forge.KindGitHub {
		return nil, false // there is no reader for another forge yet
	}
	token, _, err := forge.AppToken(role, repo.Slug())
	if err != nil {
		return nil, false
	}
	client := &http.Client{Timeout: 30 * time.Second}
	const mostPages, perPage = 100, 100
	for page := 1; page <= mostPages; page++ {
		req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/repos/%s/issues/%d/comments?per_page=%d&page=%d",
			forge.GitHubAPI, repo.Slug(), number, perPage, page), nil)
		if err != nil {
			return nil, false
		}
		req.Header.Set("Authorization", "token "+token)
		req.Header.Set("Accept", "application/vnd.github+json")
		resp, err := client.Do(req)
		if err != nil {
			return nil, false
		}
		raw, err := forge.ReadBody(resp.Body, "GET issues/comments")
		resp.Body.Close()
		var chunk []struct {
			User struct{ Login string }
			Body string
		}
		if err != nil || resp.StatusCode/100 != 2 || json.Unmarshal(raw, &chunk) != nil {
			return nil, false
		}
		for _, c := range chunk {
			out = append(out, comment{strings.TrimSuffix(c.User.Login, "[bot]"), c.Body})
		}
		if len(chunk) < perPage {
			return out, true
		}
	}
	return nil, false
}

// card is one item in the five-part decision format.
type card struct {
	item                 item
	index, total         int
	read                 bool
	context              []string
	options              []choice
	reply, command, then string
}

type choice struct {
	letter, text string
	recommended  bool
}

var (
	contextHeading = regexp.MustCompile(`(?i)^[ \t]*#{1,6}[ \t]*(Context|Situation|Ask|Summary|Problem)\b`)
	commentLine    = regexp.MustCompile(`^[ \t]*<!--`)
	anyHeading     = regexp.MustCompile(`^[ \t]*#{1,6}[ \t]`)
	unblocks       = regexp.MustCompile(`(?i)^(unblocks|blocks|depends|gates)\b`)
	deskAuthor     = regexp.MustCompile(`(?i)\[bot\]$|desk`)
)

func trim(s string) string { return strings.Trim(s, " \t\n\v\f\r") }

func isBlank(s string) bool { return trim(s) == "" }

// without drops the lines that skip matches.
func without(lines []string, skip func(string) bool) []string {
	return slices.DeleteFunc(slices.Clone(lines), skip)
}

func bodyLines(body string) []string { return without(ruling.TextLines(body), commentLine.MatchString) }

func shown(line string) string { return ruling.Clean(ruling.Plain(trim(line))) }

// contextOf is the first two lines of the issue's own context section, or of its text.
func contextOf(lines []string) (out []string) {
	section, _ := ruling.Section(lines, contextHeading)
	if section = without(section, isBlank); len(section) == 0 {
		section = without(without(lines, anyHeading.MatchString), isBlank)
	}
	for _, l := range section {
		if s := shown(l); !strings.HasPrefix(s, "|") && !strings.HasPrefix(s, ">") && len(out) < 2 {
			out = append(out, s)
		}
	}
	return out
}

// deskNote is the start of the latest comment a desk wrote, or of the latest one.
func deskNote(cs []comment) []string {
	if len(cs) == 0 {
		return nil
	}
	last := cs[len(cs)-1]
	for _, c := range slices.Backward(cs) {
		if deskAuthor.MatchString(c.author) {
			last = c
			break
		}
	}
	lines := without(ruling.TextLines(last.body), isBlank)
	lines = lines[:min(len(lines), 2)]
	for i, l := range lines {
		lines[i] = ruling.Plain(trim(l))
	}
	if last.author == "" {
		last.author = "?"
	}
	return []string{"latest desk note (" + ruling.Clean(last.author) + "): " + firstRunes(ruling.Clean(strings.Join(lines, " ")), 180)}
}

func newCard(it item, d detail, index, total int) card {
	c := card{item: it, index: index, total: total, read: d.read, command: "not derivable — desk to fill"}
	lines := bodyLines(d.body)
	c.context = contextOf(lines)
	switch {
	case !d.read:
		c.context = []string{"could-not-check: this issue's body and comments could not be read (detail fetch failed) — the item is UNREAD, not empty"}
	case len(c.context) == 0:
		c.context = []string{"context not stated in the issue body — desk to fill before asking"}
	}
	stated := slices.Clone(c.context)
	labels := cleanAll(it.Labels)
	gates := without(labels, func(l string) bool { return !slices.Contains(escalation, l) })
	if len(gates) == 0 {
		gates = []string{"no escalation label"}
	}
	c.context = append(c.context, "blocked on the driver: carries "+strings.Join(gates, ", "))
	for _, l := range lines {
		if s := shown(l); unblocks.MatchString(s) && !slices.Contains(stated, s) {
			c.context = append(c.context, s)
			break
		}
	}
	c.context = append(c.context, deskNote(d.comments)...)
	c.context = append(c.context, "gate: "+strings.Join(labels, ", ")+" · age "+it.age("unknown")+" · "+ruling.Clean(it.URL))

	options := ruling.ParseOptions(d.body, false)
	var letters []string
	for i, at := range options.Walk() {
		letters = append(letters, string(rune('A'+i)))
		c.options = append(c.options, choice{letters[i], options.Texts[at], i == 0 && options.Recommended >= 0})
	}
	c.reply = ruling.ReplyShape(d.body, d.brief)
	if c.reply == "" {
		c.reply = "reply with one letter (" + strings.Join(letters, "/") + ") — nothing else is needed."
		if !options.Stated() {
			c.reply = "reply with the ruling in one line; the desk restates it as lettered options before acting."
		}
	}
	if !options.Stated() {
		c.options = []choice{{"A", "options not yet stated — desk to fill", false}}
	}
	next := "reports the queue drained."
	if index < total {
		next = fmt.Sprintf("presents question %d of %d.", index+1, total)
	}
	c.then = "the desk records the ruling on " + it.id() + " as a relayed decision (never in the driver's voice), " +
		"moves the escalation label per the vocabulary, re-reads the issue to confirm the label moved, then " + next
	return c
}

func (c card) text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s — question %d of %d\n\nContext\n", c.item.id(), c.index, c.total)
	for _, l := range c.context {
		b.WriteString("  - " + l + "\n")
	}
	b.WriteString("\nOptions\n")
	for _, o := range c.options {
		b.WriteString("  " + o.letter + ". " + o.text)
		if o.recommended {
			b.WriteString("   [recommended]")
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "\nReply shape\n  %s\n  command: %s\n\nVerification\n  %s\n", c.reply, c.command, c.then)
	return b.String()
}

func (q queue) walk(at int) error {
	total := len(q.items)
	if total == 0 {
		fmt.Println(q.summary(incomplete))
		return q.exit()
	}
	if at > total {
		return refuse("deskinbox: --item %d is out of range (the queue holds %d item(s))", at, total)
	}
	it := q.items[at-1]
	fmt.Println(newCard(it, readDetail(it), at, total).text())
	fmt.Println(q.summary(incomplete))
	return q.exit()
}

func (c card) html() []string {
	href := "#"
	if l := strings.ToLower(c.item.URL); strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://") {
		href = c.item.URL
	}
	out := []string{
		`<article class="card">`,
		markup(`<h2><a href="%s">%s#%s</a> — question %s of %s</h2>`, href, c.item.repo, strconv.Itoa(c.item.Number),
			strconv.Itoa(c.index), strconv.Itoa(c.total)),
		markup(`<p class="title">%s</p>`, ruling.Plain(ruling.Clean(c.item.Title))),
	}
	if !c.read {
		out = append(out, `<p class="unread">could-not-check: this item was not read</p>`)
	}
	out = append(out, "<h3>Context</h3>", "<ul>")
	for _, l := range c.context {
		out = append(out, markup("<li>%s</li>", l))
	}
	out = append(out, "</ul>", "<h3>Options</h3>", `<ul class="opts">`)
	for _, o := range c.options {
		mark := ""
		if o.recommended {
			mark = ` <span class="rec">recommended</span>`
		}
		out = append(out, markup("<li><b>%s.</b> %s", o.letter, o.text)+mark+"</li>")
	}
	return append(out, "</ul>", "<h3>Reply shape</h3>", markup("<p>%s</p>", c.reply),
		markup(`<p class="cmd">command: <code>%s</code></p>`, c.command),
		"<h3>Verification</h3>", markup("<p>%s</p>", c.then), "</article>")
}

// page writes the whole queue as cards, then the flow of the working directory's cell.
func (q queue) page(out, cwd string) error {
	var cards []string
	for i, it := range q.items {
		cards = append(cards, newCard(it, readDetail(it), i+1, len(q.items)).html()...)
	}
	readers, err := findReaders()
	if err != nil {
		return fail(err)
	}
	m := readers.collect([]cell{{cellName(cwd), "."}}, "")
	blind := func(what string) string {
		if m.failed == 0 {
			return ""
		}
		return fmt.Sprintf(what, m.failed)
	}
	lines := append(pageHead("Assay inbox — decisions waiting"), "<body>", "<main>", "<h1>Decisions waiting on the driver</h1>",
		markup(`<p class="meta">%s</p>`, q.summary("INCOMPLETE")+blind("; the Flow section below is INCOMPLETE (%d reader(s) could not be read)")))
	if len(q.items) == 0 {
		lines = append(lines, `<p class="empty">Nothing is waiting on the driver right now.</p>`)
	}
	lines = append(append(lines, cards...), m.html()...)
	if err := writePage(out, lines); err != nil {
		return err
	}
	fmt.Printf("deskinbox: wrote %d card(s) to %s\n", len(q.items), out)
	fmt.Println(q.summary(incomplete) + blind("; the Flow section is INCOMPLETE (%d reader(s) could not be read — see stderr)"))
	return q.exit()
}

func pageHead(title string) []string {
	return []string{"<!doctype html>", `<html lang="en">`, "<head>", `<meta charset="utf-8">`,
		`<meta name="viewport" content="width=device-width, initial-scale=1">`, "<title>" + title + "</title>",
		"<style>", pageStyleCSS, "</style>", "</head>"}
}

func writePage(path string, lines []string) error {
	text := strings.Join(append(lines, "</main>", "</body>", "</html>"), "\n") + "\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return refuse("deskinbox: failed to write %s: %v", path, err)
	}
	return nil
}

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "'", "&apos;", `"`, "&quot;")

func escape(s string) string {
	return escaper.Replace(strings.Map(func(r rune) rune { return r }, s)) // Map makes bad UTF-8 good
}

// markup fills a template with escaped values.
func markup(format string, values ...string) string {
	args := make([]any, len(values))
	for i, v := range values {
		args[i] = escape(v)
	}
	return fmt.Sprintf(format, args...)
}
