package ruling

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	recordSchema = "human-decision-v1"
	recordsFile  = "decision-records.jsonl"
	driver       = "driver" // the role of whoever rules, never a login
	noOption     = "none"

	Ambiguous = "ambiguous"
	Unparsed  = "unparsed"

	Direct   = "direct"
	Ratified = "ratified-relay"

	Unedited     = "unedited"
	Edited       = "edited"
	Unverifiable = "unverifiable"

	fromBody  = "body"
	fromRelay = "relay"
)

type OfferedOption struct {
	ID         string `json:"id"`
	TextSHA256 string `json:"text_sha256"`
}

// Record is one human decision: what was offered, what was picked and how long it took.
type Record struct {
	Schema              string          `json:"schema"`
	Repo                string          `json:"repo"`
	Issue               int             `json:"issue"`
	Tracker             string          `json:"tracker"`
	Brief               string          `json:"brief,omitempty"`
	Options             []OfferedOption `json:"options"`
	OptionsSource       string          `json:"options_source"`
	Recommended         string          `json:"recommended"`
	Picked              string          `json:"picked"`
	PickedVia           string          `json:"picked_via"`
	PickedIsRecommended bool            `json:"picked_is_recommended"`
	EditState           string          `json:"edit_state"`
	Ruler               string          `json:"ruler"`
	RulingSHA256        string          `json:"ruling_sha256"`
	OpenedAt            string          `json:"opened_at"`
	AskedAt             string          `json:"asked_at"`
	RuledAt             string          `json:"ruled_at"`
	RecordedAt          string          `json:"recorded_at"`
	OpenedToRuledS      int64           `json:"opened_to_ruled_s"`
	AskedToRuledS       int64           `json:"asked_to_ruled_s"`
	ToolSHA             string          `json:"tool_sha"`
}

// Case is what a record is made from. Ruling must be among Comments. BodyEditedAt is empty for a body never
// edited, which counts only when BodyEditKnown.
type Case struct {
	Repo, Tracker, Body, CreatedAt string
	Issue                          int
	Comments                       []forge.Comment
	Ruling                         forge.Comment
	Now                            time.Time
	BodyEditedAt                   string
	BodyEditKnown                  bool
}

func fromTrustedApp(c forge.Comment) bool {
	login := strings.ToLower(c.Author.Login)
	return (strings.HasSuffix(login, "[bot]") || strings.HasPrefix(login, "app/")) &&
		!c.Minimized && c.Author.ID != 0 && kit.TrustedAuthorID(c.Author.Login, c.Author.ID)
}

// LastQuestion is the index of the newest comment in which a trusted App offers options, or -1.
func LastQuestion(comments []forge.Comment) int {
	for i := len(comments) - 1; i >= 0; i-- {
		if fromTrustedApp(comments[i]) && ParseOptions(comments[i].Body, false).Stated() {
			return i
		}
	}
	return -1
}

// IndexOf finds a comment again in a list read later, or gives -1.
func IndexOf(comments []forge.Comment, c forge.Comment) int {
	for i, x := range comments {
		if c.DatabaseID != 0 && x.DatabaseID == c.DatabaseID || c.ID != "" && x.ID == c.ID {
			return i
		}
	}
	return -1
}

var (
	briefMark    = regexp.MustCompile(`^<!-- (?:needs-decision|decision-gate): (\S+) -->$`)
	boardID      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}/[0-9]{1,4}$`)
	commentStart = regexp.MustCompile(`^[ \t]*<!--`)
)

// markedBrief is the board id of the one brief an issue is marked with, or "".
func markedBrief(body string) string {
	brief := ""
	for _, l := range textLines(body) {
		m := briefMark.FindStringSubmatch(trim(l))
		if m == nil {
			continue
		}
		id := m[1]
		if slash := OtherSpelling(id); slash != "" {
			id = slash
		}
		if !boardID.MatchString(id) || brief != "" && brief != id {
			return ""
		}
		brief = id
	}
	return brief
}

func contentLines(body string) (out []string) {
	for _, l := range textLines(body) {
		if !commentStart.MatchString(l) && !blank(l) {
			out = append(out, printable(plain(trim(l)), false))
		}
	}
	return out
}

var (
	pickLetter    = regexp.MustCompile(`^(?:[Oo]ption\s+)?([A-D1-4])(?:$|[.)!:,]|\s*[—–-])`)
	pickBare      = regexp.MustCompile(`^([a-d])[.!]?$`)
	pickLabel     = regexp.MustCompile(`^Ruling: +([A-D1-4])\.(?:\s|$)`)
	pickRatify    = regexp.MustCompile(`(?i)^(?:i\s+)?(?:ratif(?:y|ied)|approved?)\b`)
	anyLetter     = regexp.MustCompile(`\b[A-D1-4]\b`)
	relayedAnswer = regexp.MustCompile(`\b[Aa]nswer:\s*`)
	answerLetter  = regexp.MustCompile(`^([A-D1-4])(?:$|[^A-Za-z0-9])`)
	conditional   = regexp.MustCompile(`(?i)\b(?:if|once|when|whenever|until|till|provided|providing|` +
		`assuming|subject\s+to|conditional(?:ly)?|depending|depends|only|after|before|contingent|` +
		`as\s+long\s+as|so\s+long\s+as|on\s+(?:the\s+)?condition|given\s+that|in\s+case)\b`)
	negated = regexp.MustCompile(`(?i)\b(?:no|not|none|neither|nor|don'?t|didn'?t|won'?t|hold|wait|later|` +
		`undecided|unsure|pending|reject(?:s|ed|ing)?|except|instead|unless|rather|but|however|actually)\b|n't\b`)
)

// RulingLabel is the option named by a reply that starts "Ruling: X.".
func RulingLabel(reply string) (string, bool) {
	if m := pickLabel.FindStringSubmatch(reply); m != nil {
		return m[1], true
	}
	return "", false
}

// relayedAnswers lists the letters after each "Answer:" in a relay, "" for one that names none.
func relayedAnswers(body string) (letters []string) {
	for _, l := range contentLines(body) {
		if strings.HasPrefix(l, ">") {
			continue
		}
		for _, at := range relayedAnswer.FindAllStringIndex(l, -1) {
			letter := ""
			if m := answerLetter.FindStringSubmatch(l[at[1]:]); m != nil {
				letter = m[1]
			}
			letters = append(letters, letter)
		}
	}
	return letters
}

// lettering is a way a reader may have matched letters to option texts.
type lettering map[string]string

func (o Options) asWritten() lettering {
	l := lettering{}
	for i, letter := range o.Letters {
		if _, twice := l[letter]; !twice {
			l[letter] = o.Texts[i]
		}
	}
	return l
}

func (o Options) asWalked() lettering {
	l := lettering{}
	for k, i := range o.Walk() {
		l["ABCD"[k:k+1]] = o.Texts[i]
	}
	return l
}

// resolve gives the letter back when every lettering takes it for the same text.
func resolve(letter string, asked lettering, others []lettering) string {
	want, ok := asked[letter]
	for _, other := range others {
		if got, has := other[letter]; has != ok || got != want {
			return Ambiguous
		}
	}
	if !ok {
		return Unparsed
	}
	return letter
}

type pick struct {
	picked, via string
	relay       int // the comment whose answer was ratified, or -1
}

// readPick reads which option a ruling picks. question is the relay it answers, or -1 for the issue's own text.
func readPick(c Case, question, at int) pick {
	unparsed := pick{Unparsed, Direct, -1}
	if at < 0 {
		return unparsed
	}
	own := ParseOptions(c.Body, false)
	asked := own
	var others []lettering
	if question >= 0 {
		asked = ParseOptions(c.Comments[question].Body, false)
		if own.Stated() {
			others = []lettering{own.asWritten(), own.asWalked()}
		}
	}
	reply := c.Ruling.Body
	if board := markedBrief(c.Body); board != "" {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(reply), board+":"); ok {
			reply = strings.TrimSpace(rest)
		}
	}
	lines := contentLines(reply)
	if len(lines) == 0 {
		return unparsed
	}
	first, whole := lines[0], strings.Join(lines, " ")
	letter, labelled := "", false
	if m := pickLetter.FindStringSubmatch(first); m != nil {
		letter = m[1]
	} else if m := pickBare.FindStringSubmatch(first); m != nil && len(lines) == 1 {
		letter = strings.ToUpper(m[1])
	} else {
		letter, labelled = RulingLabel(first)
	}
	if letter == "" && pickRatify.MatchString(first) {
		unparsed.via = Ratified
	}
	if strings.Contains(whole, "?") || negated.MatchString(whole) || labelled && conditional.MatchString(whole) {
		return unparsed
	}
	offered := asked.Letters
	if question >= 0 {
		offered = append(offered[:len(offered):len(offered)], own.Letters...)
	}
	named := map[string]bool{}
	for _, l := range anyLetter.FindAllString(whole, -1) {
		if in(l, offered) {
			named[l] = true
		}
	}
	if letter != "" {
		if len(named) > 1 || len(named) == 1 && !named[letter] {
			return unparsed
		}
		return pick{resolve(letter, asked.asWritten(), others), Direct, -1}
	}
	if unparsed.via != Ratified || len(named) > 0 {
		return unparsed
	}
	for i := at - 1; i >= max(question, 0); i-- {
		if !fromTrustedApp(c.Comments[i]) {
			continue
		}
		answers := relayedAnswers(c.Comments[i].Body)
		if len(answers) == 0 {
			continue
		}
		for _, a := range answers {
			if a == "" || a != answers[0] {
				return pick{Unparsed, Ratified, i}
			}
		}
		if i == question {
			others = nil
		} else {
			others = append(others, asked.asWalked())
		}
		return pick{resolve(answers[0], asked.asWritten(), others), Ratified, i}
	}
	return unparsed
}

func in(s string, list []string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func parseStamp(s string) (time.Time, error) { return time.Parse(time.RFC3339, strings.TrimSpace(s)) }

func utcStamp(s string) string {
	t, err := parseStamp(s)
	if err != nil {
		return s
	}
	return t.UTC().Format(time.RFC3339)
}

// Compose makes the record of a ruling. An edited question or ruling is recorded without its pick.
func Compose(c Case) Record {
	at := IndexOf(c.Comments, c.Ruling)
	question := LastQuestion(c.Comments[:max(at, 0)])
	sourceSHA, _ := kit.Version()
	r := Record{Schema: recordSchema, Repo: c.Repo, Issue: c.Issue, Tracker: c.Tracker, Brief: markedBrief(c.Body),
		Options: []OfferedOption{}, OptionsSource: fromBody, Recommended: noOption, Ruler: driver,
		RulingSHA256: kit.Sha256Hex([]byte(c.Ruling.Body)), OpenedAt: utcStamp(c.CreatedAt),
		RuledAt: utcStamp(c.Ruling.CreatedAt), RecordedAt: c.Now.UTC().Format(time.RFC3339), ToolSHA: sourceSHA}
	offered := ParseOptions(c.Body, false)
	r.AskedAt = r.OpenedAt
	if question >= 0 {
		offered = ParseOptions(c.Comments[question].Body, false)
		r.OptionsSource, r.AskedAt = fromRelay, utcStamp(c.Comments[question].CreatedAt)
	}
	for i, l := range offered.Letters {
		r.Options = append(r.Options, OfferedOption{l, kit.Sha256Hex([]byte(offered.Texts[i]))})
	}
	if offered.Recommended >= 0 {
		r.Recommended = offered.Letters[offered.Recommended]
	}
	p := readPick(c, question, at)
	r.Picked, r.PickedVia = p.picked, p.via
	r.EditState = editState(c, at, question, p.relay)
	if r.EditState == Edited {
		r.Picked, r.Recommended = Unparsed, noOption
	}
	r.PickedIsRecommended = r.Recommended != noOption && r.Picked == r.Recommended
	r.OpenedToRuledS, r.AskedToRuledS = secondsBetween(r.OpenedAt, r.RuledAt), secondsBetween(r.AskedAt, r.RuledAt)
	return r
}

func secondsBetween(from, to string) int64 {
	a, errA := time.Parse(time.RFC3339, from)
	b, errB := time.Parse(time.RFC3339, to)
	if errA != nil || errB != nil {
		return 0
	}
	return int64(b.Sub(a) / time.Second)
}

// editState tells whether anything the ruling rests on changed after it was given.
func editState(c Case, ruling int, read ...int) string {
	ruled, err := parseStamp(c.Ruling.CreatedAt)
	if err != nil || ruling < 0 {
		return Unverifiable
	}
	stamps := []string{c.Comments[ruling].UpdatedAt}
	for _, i := range read {
		if i >= 0 {
			stamps = append(stamps, c.Comments[i].UpdatedAt)
		}
	}
	if c.BodyEditKnown && strings.TrimSpace(c.BodyEditedAt) != "" {
		stamps = append(stamps, c.BodyEditedAt)
	}
	state := Unedited
	if !c.BodyEditKnown {
		state = Unverifiable
	}
	for _, s := range stamps {
		switch t, err := parseStamp(s); {
		case err != nil:
			state = Unverifiable
		case t.After(ruled):
			return Edited
		}
	}
	return state
}

// InvalidRecord names the first field that keeps a record from being written.
type InvalidRecord struct{ Field, Reason string }

func (e *InvalidRecord) Error() string {
	return fmt.Sprintf("human-decision-v1 record invalid (%s): %s", e.Field, e.Reason)
}

var (
	optionID = regexp.MustCompile(`^[A-D1-4]$`)
	hexSHA   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type fieldCheck struct {
	bad           bool
	field, reason string
}

// problem is the first field of r that breaks the schema.
func (r Record) problem() *InvalidRecord {
	var checks []fieldCheck
	add := func(bad bool, field, reason string) { checks = append(checks, fieldCheck{bad, field, reason}) }
	named := [][2]string{{"schema", r.Schema}, {"repo", r.Repo}, {"tracker", r.Tracker}, {"brief", r.Brief},
		{"options_source", r.OptionsSource}, {"recommended", r.Recommended}, {"picked", r.Picked},
		{"picked_via", r.PickedVia}, {"edit_state", r.EditState}, {"ruler", r.Ruler}, {"ruling_sha256", r.RulingSHA256},
		{"opened_at", r.OpenedAt}, {"asked_at", r.AskedAt}, {"ruled_at", r.RuledAt}, {"recorded_at", r.RecordedAt}, {"tool_sha", r.ToolSHA}}
	for _, o := range r.Options {
		named = append(named, [2]string{"options", o.ID}, [2]string{"options", o.TextSHA256})
	}
	for _, f := range named {
		add(strings.ContainsAny(f[1], "\r\n"), f[0], "contains a newline")
	}
	add(r.Schema != recordSchema, "schema", "must be "+recordSchema)
	add(r.Ruler != driver, "ruler", "must be the role string "+driver+", never a login or id")
	add(r.Repo == "", "repo", "empty")
	add(r.Issue <= 0, "issue", "must be a positive issue number")
	add(r.Tracker == "", "tracker", "empty")
	add(len(r.Options) > mostOptions, "options", fmt.Sprintf("%d options; at most %d", len(r.Options), mostOptions))
	add(r.Brief != "" && !boardID.MatchString(r.Brief), "brief",
		"must be a brief id <stream>/<NN> (lower-case stream, at most 64 characters) or absent")
	var ids []string
	for _, o := range r.Options {
		add(!optionID.MatchString(o.ID) || in(o.ID, ids), "options", "id must be one distinct letter A-D or digit 1-4")
		add(!hexSHA.MatchString(o.TextSHA256), "options", "text_sha256 must be a sha256 hex digest")
		ids = append(ids, o.ID)
	}
	oneOf := func(v string, allowed ...string) bool { return in(v, allowed) }
	add(!oneOf(r.OptionsSource, fromBody, fromRelay), "options_source", "must be body or relay")
	add(r.Recommended != noOption && !in(r.Recommended, ids), "recommended", "must be an offered id or none")
	add(!oneOf(r.Picked, Ambiguous, Unparsed) && !in(r.Picked, ids), "picked", "must be an offered id, ambiguous or unparsed")
	add(!oneOf(r.PickedVia, Direct, Ratified), "picked_via", "must be direct or ratified-relay")
	add(r.EditState == Edited && (r.Picked != Unparsed || r.Recommended != noOption), "edit_state",
		"an edited record carries picked unparsed and recommended none")
	add(!oneOf(r.EditState, Unedited, Edited, Unverifiable), "edit_state", "must be unedited, edited or unverifiable")
	add(r.PickedIsRecommended != (in(r.Picked, ids) && r.Picked == r.Recommended), "picked_is_recommended",
		"disagrees with picked and recommended")
	add(!hexSHA.MatchString(r.RulingSHA256), "ruling_sha256", "must be a sha256 hex digest")
	for _, f := range named[11:15] {
		t, err := time.Parse(time.RFC3339, f[1])
		add(err != nil || t.UTC().Format(time.RFC3339) != f[1], f[0], "must be an RFC3339 UTC timestamp")
	}
	for _, l := range []struct {
		field, from, since string
		got                int64
	}{{"opened_to_ruled_s", "opened_at", r.OpenedAt, r.OpenedToRuledS}, {"asked_to_ruled_s", "asked_at", r.AskedAt, r.AskedToRuledS}} {
		want := secondsBetween(l.since, r.RuledAt)
		add(l.got < 0 || want < 0, l.field, "negative latency")
		add(l.got != want, l.field, fmt.Sprintf("is %d but ruled_at - %s is %d", l.got, l.from, want))
	}
	add(r.ToolSHA == "", "tool_sha", "empty")
	for _, c := range checks {
		if c.bad {
			return &InvalidRecord{c.field, c.reason}
		}
	}
	return nil
}

// Encode gives the record as one line, or an InvalidRecord.
func (r Record) Encode() ([]byte, error) {
	if p := r.problem(); p != nil {
		return nil, p
	}
	return json.Marshal(r)
}

// RecordBlock is the hidden comment that carries an encoded record in an issue.
func RecordBlock(line []byte) string { return "<!-- " + recordSchema + " " + string(line) + " -->" }

// AppendRecord adds an encoded record to the local file, which must be a regular one that nobody swapped.
func AppendRecord(line []byte) error {
	const file = recordsFile
	if len(line) == 0 || strings.ContainsAny(string(line), "\r\n") || !json.Valid(line) {
		return kit.Refused("refusing to append a decision record that is not one JSON line")
	}
	dir, err := kit.StateDir()
	if err != nil {
		return kit.Unverifiable("cannot resolve the desk state directory for "+file, err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return kit.Unverifiable("cannot create the desk state directory", err)
	}
	path := filepath.Join(dir, file)
	if fi, err := os.Lstat(path); err == nil && !fi.Mode().IsRegular() {
		return kit.Refused("refusing to append to " + file + ": it is not a regular file (" + fi.Mode().Type().String() + ")")
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return kit.Unverifiable("cannot open "+file, err)
	}
	defer f.Close()
	named, err := os.Lstat(path)
	if err != nil || !named.Mode().IsRegular() {
		return kit.Refused("refusing to append to " + file + ": the path changed while it was opened")
	}
	if opened, err := f.Stat(); err != nil || !os.SameFile(named, opened) {
		return kit.Refused("refusing to append to " + file + ": the opened file is not the file at the path")
	}
	if err := f.Chmod(0o600); err != nil {
		return kit.Unverifiable("cannot set "+file+" to 0600", err)
	}
	if _, err := f.Write(append(append([]byte(nil), line...), '\n')); err != nil {
		return kit.Unverifiable("cannot append to "+file, err)
	}
	if err := f.Close(); err != nil {
		return kit.Unverifiable("cannot close "+file, err)
	}
	return nil
}
