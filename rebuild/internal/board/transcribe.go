package board

import (
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/verdictsig"
)

// The three transcribers write to the board without a person at hand, so each does nothing until its ruling is signed
// off by the blessing authority in a comment that names the ruling.

type lane struct{ name, ruling, key, path string }

func (l lane) say(format string, a ...any) { fmt.Printf(l.name+": "+format+"\n", a...) }
func (l lane) fail(err error) int {
	fmt.Fprintf(os.Stderr, "statusgen --%s: %v\n", l.name, err)
	return 1
}
func (l lane) refuse(why string) (int, bool) { return refuseScan(l.name, why), false }

const floodLimit = 25

// armed goes through what every transcriber must have before it reads anything; ok is whether it may go on.
func (v *View) armed(l lane, dry bool, unconfigured string) (code int, ok bool) {
	if !v.cfg.Configured() {
		if unconfigured == "" {
			unconfigured = v.cfg.unconfigured().Error()
		}
		return l.refuse(unconfigured)
	}
	if !dry && !inCI() {
		if why := v.sharedCheckout(); why != "" {
			return l.refuse(why)
		}
	}
	why := v.unsigned(l.ruling)
	if why != "" {
		l.say("INERT — %s", why)
		l.say("evaluating no clause; the lane is disarmed until %s is signed", l.ruling)
		return 0, false
	}
	l.say("armed: %s sign-off resolves to the blessing authority", l.ruling)
	return 0, true
}

func (v *View) unsigned(ruling string) string {
	path := filepath.Join(v.root, "docs/streams/issue-flow/rulings.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Sprintf("cannot read %s: %v", path, err)
	}
	says, inside := "", false
	for line := range strings.SplitSeq(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "## "+ruling) {
			inside = true
		} else if inside && strings.HasPrefix(line, "## R-") {
			break
		} else if inside && strings.HasPrefix(line, "**Sign-off:**") {
			says = line
			break
		}
	}
	if says == "" {
		return ruling + " sign-off line not found in rulings.md"
	}
	at := strings.Index(says, "https://")
	if at < 0 {
		return ruling + " sign-off is empty — the lane evaluates no clause until an authorized acceptance URL lands on it"
	}
	address := says[at:]
	if end := strings.IndexAny(address, " \t)>]\"'"); end >= 0 {
		address = address[:end]
	}
	c, err := commentAt(address)
	switch {
	case err != nil:
		return fmt.Sprintf("%s sign-off URL %s could not be resolved: %v", ruling, address, err)
	case !strings.EqualFold(c.User.Login, v.cfg.BlessLogin) || c.User.ID == 0 || c.User.ID != v.cfg.BlessID:
		return fmt.Sprintf("%s sign-off author %s:%d is not the blessing authority %s:%d", ruling, c.User.Login, c.User.ID, v.cfg.BlessLogin, v.cfg.BlessID)
	case c.User.Type != "User":
		return fmt.Sprintf("%s sign-off author is type %q, not User — a non-User identity cannot arm the lane", ruling, c.User.Type)
	case !strings.Contains(c.Body, ruling):
		return fmt.Sprintf("%s sign-off comment body does not name %s", ruling, ruling)
	}
	return ""
}

// ghIssues lists the home repository's open issues through gh.
func ghIssues(repo string) (issues []forgeIssue, err error) {
	out, err := ghRead("gh issue list --repo "+repo, "issue", "list", "--repo", repo, "--state", "open", "--limit", "1000",
		"--json", "number,title,author,labels,url")
	if err != nil {
		return nil, err
	}
	type ghLabel struct {
		Name string `json:"name"`
	}
	type ghIssue struct {
		Number int       `json:"number"`
		Title  string    `json:"title"`
		Author ghAuthor  `json:"author"`
		Labels []ghLabel `json:"labels"`
		URL    string    `json:"url"`
	}
	var rows []ghIssue
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, fmt.Errorf("parsing gh output for %s: %w", repo, oldNames(err))
	}
	for _, r := range rows {
		i := forgeIssue{Number: r.Number, Title: r.Title, AuthorLogin: r.Author.Login, URL: r.URL}
		for _, l := range r.Labels {
			i.Labels = append(i.Labels, l.Name)
		}
		issues = append(issues, i)
	}
	return issues, nil
}

type laneSkip struct {
	issue       int
	clause, why string
}

// TranscribeScan does the scan's work for the home repository, for issues whose author the forge itself vouches for.
func (v *View) TranscribeScan(dry bool) int {
	l := lane{name: "transcribe-scan", ruling: "R-7"}
	if code, ok := v.armed(l, dry, ""); !ok {
		return code
	}
	home := v.cfg.HomeRepo
	if home == "" {
		l.say("no home repo configured (ASSAY_HOME_REPO) — same-repo lane has nothing to do")
		return 0
	}
	if err := v.load(); err != nil {
		return l.fail(err)
	}
	v.attachPlaceholders()
	issues, err := ghIssues(home)
	if err != nil {
		return l.fail(fmt.Errorf("listing issues for %s: %w", home, err))
	}
	creates, skips, held := v.vouchedIssues(home, issues)
	outs := v.closeOuts(newIssueSet(home, issues), held, nil)
	unblocks, notices := v.planUnblock(ghIssueComments)
	unblocks = slices.DeleteFunc(unblocks, func(u unblockPlan) bool { return u.Repo != home })
	slices.SortFunc(creates, func(a, b newPlaceholder) int { return a.issue - b.issue })
	slices.SortFunc(outs, func(a, b closeOut) int { return a.issue - b.issue })
	slices.SortFunc(*skips, func(a, b laneSkip) int { return a.issue - b.issue })

	for _, s := range *skips {
		l.say("SKIP %s#%d — %s: %s", home, s.issue, s.clause, s.why)
	}
	for _, n := range notices {
		l.say("NOTICE — %s", n)
	}
	if len(creates) > floodLimit {
		l.say("FLOOD — clause-6 tripwire: %d CREATEs exceed the threshold of %d; refusing the run and filing a triage issue (nothing written)",
			len(creates), floodLimit)
		return 3
	}
	for _, p := range creates {
		l.say("CREATE %s  (%s#%d, gate:%s)", p.rel, p.repo, p.issue, p.gate)
	}
	for _, c := range outs {
		l.say("%s %s", strings.ToUpper(c.action), v.closeOutLine(c))
	}
	for _, u := range unblocks {
		l.say("AWAIT-FLIP %s  (%s#%d, block cleared)", u.Path, u.Repo, u.Issue)
	}
	if dry {
		if len(creates)+len(outs)+len(unblocks) == 0 {
			l.say("no changes — nothing to create, retire, or flip")
		}
		return 0
	}
	for _, u := range unblocks {
		if err := unblock(u.Path); err != nil {
			return l.fail(err)
		}
		l.say("flipped await %s", u.Path)
	}
	for _, c := range outs {
		if err := v.applyCloseOut(c); err != nil {
			return l.fail(err)
		}
		l.say("%s %s", closeOutWords[c.action].done, v.rel(c.path))
	}
	if err := v.create(creates, l.name+": "); err != nil {
		return l.fail(err)
	}
	return 0
}

// vouchedIssues plans placeholders for the issues of authorized or blessed authors, and says why others are left out.
func (v *View) vouchedIssues(home string, issues []forgeIssue) (creates []newPlaceholder, _ *[]laneSkip, held func(int, string) bool) {
	skips := &[]laneSkip{}
	skip := func(issue int, clause, format string, a ...any) {
		*skips = append(*skips, laneSkip{issue, clause, fmt.Sprintf(format, a...)})
	}
	held = func(issue int, action string) bool {
		h := v.labelHold(home, issue)
		if h.clause == "" {
			return false
		}
		if !slices.ContainsFunc(*skips, func(s laneSkip) bool { return s.issue == issue && s.clause == h.clause }) {
			skip(issue, h.clause, "NOT %s — %s", action, h.detail)
		}
		return true
	}
	const trust = "clause-1 (trust)"
	known := v.knownPlaceholders()
	for _, i := range issues {
		if _, there := known[issueKey(home, i.Number)]; there || readLabels(i.Labels).Excluded {
			continue
		}
		by, err := ghIssueAuthor(home, i.Number)
		if err != nil {
			skip(i.Number, trust, "author identity unreadable — %v", err)
			continue
		}
		if !v.cfg.authorized(by) {
			blessed, err := v.ghIssueBlessed(home, i.Number)
			if err != nil {
				skip(i.Number, trust, "author %q not authorized and blessing unverifiable — %v", by.Login, err)
			} else if !blessed {
				skip(i.Number, trust, "author %q (id %d, %s) is not a rostered authorized author and the issue carries no current blessing — left for the quarantine lane", by.Login, by.ID, by.Type)
			}
			if err != nil || !blessed {
				continue
			}
		}
		if p := v.newPlaceholder(home, i); !exists(p.path) && !held(i.Number, "created") {
			creates = append(creates, p)
		}
	}
	return creates, skips, held
}

// signedIssue is an issue that may carry a signed payload.
type signedIssue struct {
	account
	Body   string
	Edited bool
}

func (s signedIssue) carries() bool {
	_, _, err := verdictsig.Payload(s.Body)
	return err == nil || !strings.HasPrefix(err.Error(), "no ```") && !strings.HasPrefix(err.Error(), "unterminated")
}

func readSignedIssue(repo string, number int) (s signedIssue, err error) {
	out, err := ghRead(fmt.Sprintf("gh api issue %s#%d", repo, number), "api", fmt.Sprintf("repos/%s/issues/%d", repo, number),
		"--jq", "{"+accountFields+", body: .body, edited: (.last_edited_at != null)}")
	if err != nil {
		return s, err
	}
	var flat struct {
		Login  string `json:"login"`
		ID     int64  `json:"id"`
		Type   string `json:"type"`
		Body   string `json:"body"`
		Edited bool   `json:"edited"`
	}
	if err := json.Unmarshal(out, &flat); err != nil {
		return s, fmt.Errorf("parsing issue %s#%d: %w", repo, number, err)
	}
	return signedIssue{account{flat.Login, flat.ID, flat.Type}, flat.Body, flat.Edited}, nil
}

// roleApp is the bot account a role writes as; it is not known without its numeric ID.
func (v *View) roleApp(role string) (account, bool) {
	slug := v.cfg.RoleBots[role]
	id := v.cfg.Bots[slug]
	return account{slug + "[bot]", id, "Bot"}, slug != "" && id != 0
}

func (a account) is(b account) bool {
	return strings.EqualFold(a.Login, b.Login) && a.ID != 0 && a.ID == b.ID && a.Type == b.Type
}

func verdictKey(path, flag, name, role string) (*rsa.PublicKey, error) {
	val := strings.TrimSpace(os.Getenv(name))
	switch {
	case strings.TrimSpace(path) != "":
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading --%s %s: %w", flag, path, err)
		}
		return verdictsig.PublicKey(raw)
	case val != "":
		raw, err := verdictsig.DecodeVar(val)
		if err != nil {
			return nil, errors.New(strings.Replace(err.Error(), verdictsig.VerifierVar, name, 1))
		}
		return verdictsig.PublicKey(raw)
	}
	return nil, fmt.Errorf("no %s public key: pass --%s <file> or set %s (a missing key is could-not-check, never trust)", role, flag, name)
}

type deltaEntry struct {
	Repo        string `json:"repo"`
	Issue       int    `json:"issue"`
	AuthorLogin string `json:"author_login"`
	AuthorID    int64  `json:"author_id"`
	AuthorType  string `json:"author_type"`
	TrustBasis  string `json:"trust_basis"`
	Class       string `json:"class"`
	Body        string `json:"body"`
}

const issueLoopKey = "ASSAY_ISSUE_LOOP_PUBKEY"

// TranscribeScanDelta writes the placeholders of other repositories' issues, as the issue loop's signed issues list them.
func (v *View) TranscribeScanDelta(dry bool, keyPath string) int {
	l := lane{name: "transcribe-scan-delta", ruling: "R-7"}
	if code, ok := v.armed(l, dry, ""); !ok {
		return code
	}
	app, ok := v.roleApp("issue-loop")
	if !ok {
		return refuseScan(l.name, "no `issue-loop=` App bound in ASSAY_TRUSTED_BOT_SLUGS with a numeric id — "+
			"there is no issue-loop identity whose scan-delta issues could be trusted.")
	}
	home := v.cfg.HomeRepo
	if home == "" {
		l.say("no home repo configured (ASSAY_HOME_REPO) — nothing to sweep")
		return 0
	}
	key, err := verdictKey(keyPath, "scan-delta-pubkey", issueLoopKey, "issue-loop")
	if err != nil {
		l.say("could-not-check — no usable issue-loop public key: %v", err)
	}
	if err := v.load(); err != nil {
		return l.fail(err)
	}
	v.attachPlaceholders()
	known := v.knownPlaceholders()
	issues, err := ghIssues(home)
	if err != nil {
		return l.fail(err)
	}
	slices.SortFunc(issues, func(a, b forgeIssue) int { return a.Number - b.Number })
	var creates []newPlaceholder
	var refused, notices []string
	seen := 0
	for _, i := range issues {
		s, err := readSignedIssue(home, i.Number)
		if err != nil {
			notices = append(notices, fmt.Sprintf("%s#%d could not be read: %v", home, i.Number, err))
			continue
		}
		if !s.carries() {
			continue
		}
		seen++
		entries, clause, why := deltaEntries(s, app, key)
		if clause != "" {
			l.say("REFUSE %s#%d — %s: %s", home, i.Number, clause, why)
			continue
		}
		var some []newPlaceholder
		for _, e := range entries {
			state, clause, why := e.judge(home)
			at := issueKey(e.Repo, e.Issue)
			if state != "" {
				refused = append(refused, fmt.Sprintf("%s %s — %s: %s", state, at, clause, why))
				continue
			}
			if why != "" {
				notices = append(notices, why)
			}
			p := newPlaceholder{repo: e.Repo, issue: e.Issue, rel: scanDir + "/" + v.placeholderName(e.Repo, e.Issue) + ".md", content: e.Body}
			p.path = v.path(p.rel)
			if _, there := known[at]; there {
				notices = append(notices, at+": a placeholder already exists on the board — skipped, never duplicated")
			} else if exists(p.path) {
				notices = append(notices, fmt.Sprintf("%s: a file already occupies %s — skipped, never overwritten", at, p.path))
			} else {
				some = append(some, p)
			}
		}
		if len(some) > floodLimit {
			l.say("FLOOD %s#%d — clause-6 tripwire: %d CREATEs exceed the threshold of %d; refusing this issue's delta (nothing written for it)",
				home, i.Number, len(some), floodLimit)
			continue
		}
		slices.SortFunc(some, func(a, b newPlaceholder) int { return byIssue(a.repo, a.issue, b.repo, b.issue) })
		for _, p := range some {
			known[issueKey(p.repo, p.issue)] = nil
		}
		creates = append(creates, some...)
	}
	l.say("swept %d open issue(s), %d carried a scan-delta payload block", len(issues), seen)
	for _, r := range refused {
		l.say("%s", r)
	}
	for _, n := range notices {
		l.say("NOTICE — %s", n)
	}
	for _, p := range creates {
		l.say("CREATE %s  (%s#%d)", p.rel, p.repo, p.issue)
	}
	if dry {
		if len(creates) == 0 {
			l.say("no changes — nothing to create")
		}
		return 0
	}
	if err := v.create(creates, l.name+": "); err != nil {
		return l.fail(err)
	}
	return 0
}

func deltaEntries(s signedIssue, app account, key *rsa.PublicKey) (entries []deltaEntry, clause, why string) {
	if !s.is(app) {
		return nil, "clause-4 (author)", fmt.Sprintf("issue author %s:%d (%s) is not the issue-loop App %s:%d — an author login alone is spoofable; only the API-read issue-loop identity is trusted", s.Login, s.ID, s.Type, app.Login, app.ID)
	}
	const signature = "clause-4 (signature)"
	raw, _, err := verdictsig.Payload(s.Body)
	if err != nil {
		return nil, signature, "could not check: " + err.Error()
	}
	if role := verdictsig.Declared(s.Body); role != "issue-loop" {
		return nil, signature, fmt.Sprintf("refused: signed block declares role %q, but the scan-delta lane requires role %q", role, "issue-loop")
	}
	if key == nil {
		return nil, signature, "could not check: no issue-loop public key configured (" + issueLoopKey + ")"
	}
	if state, why := verdictsig.Verify(s.Body, key, "issue-loop"); state != verdictsig.Verified {
		return nil, signature, why
	}
	if s.Edited {
		return nil, "clause-4 (body-unedited)", "the scan-delta issue body was edited after creation — refused; the signature is trustworthy only for the ORIGINAL body GitHub's last_edited_at reports as unedited"
	}
	type scanDeltaPayload struct {
		Schema  string       `json:"schema"`
		TS      string       `json:"ts"`
		Entries []deltaEntry `json:"entries"`
	}
	var p scanDeltaPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, "clause-4 (payload)", fmt.Sprintf("scan-delta payload does not parse as JSON: %v", oldNames(err))
	}
	if want := "scan-delta-v1"; p.Schema != want {
		return nil, "clause-4 (schema)", fmt.Sprintf("unrecognized scan-delta schema %q (want %q) — refused rather than guessed", p.Schema, want)
	}
	return p.Entries, "", ""
}

// judge is why an entry is left out, or with no state a remark on one that is taken.
func (e deltaEntry) judge(home string) (state, clause, why string) {
	const unchecked = "COULD-NOT-CHECK"
	switch {
	case e.Repo == "" || e.Issue <= 0:
		return unchecked, "clause-4 (structure)", "entry carries no repo or a non-positive issue number"
	case e.Class != "create":
		return unchecked, "clause-4 (class)", fmt.Sprintf("unsupported delta class %q — this lane handles \"create\" only", e.Class)
	case strings.EqualFold(e.Repo, home):
		return "REFUSE", "clause-4 (same-repo)", fmt.Sprintf("entry targets %s, this transcriber's OWN home repo — same-repo entries have their own lane (R-7 cl.2a) and are refused here so a signed artifact can never bypass that lane's independent re-derivation", e.Repo)
	case e.TrustBasis != "rostered" && !strings.HasPrefix(e.TrustBasis, "blessed:"):
		return unchecked, "clause-4 (trust-basis)", fmt.Sprintf("unrecognized trust basis %q (want \"rostered\" or \"blessed:<comment-id>\")", e.TrustBasis)
	case e.AuthorLogin == "" || e.AuthorID == 0 || e.AuthorType == "":
		return unchecked, "clause-4 (per-entry author)", "entry carries no author identity triple (login/id/type) to check"
	}
	by, err := ghIssueAuthor(e.Repo, e.Issue)
	if err != nil {
		return "", "", fmt.Sprintf("%s#%d: author identity not API-readable from here (%v) — resting on the signed producer body (R-7 cl.4 two-tier honesty)", e.Repo, e.Issue, err)
	}
	if !by.is(account{e.AuthorLogin, e.AuthorID, e.AuthorType}) {
		return "REFUSE", "clause-4 (per-entry author contradicted)",
			fmt.Sprintf("%s#%d: entry declares author %s:%d:%s but the API reads %s:%d:%s — contradicted, refused",
				e.Repo, e.Issue, e.AuthorLogin, e.AuthorID, e.AuthorType, by.Login, by.ID, by.Type)
	}
	return "", "", ""
}

// failingMain is why the verdict lane waits: a recent issue says that main fails its checks.
func (v *View) failingMain() (held string, err error) {
	repo, limit := v.cfg.HomeRepo, 6*time.Hour
	if repo == "" {
		return "", nil
	}
	out, err := ghRead("gh issue list --repo "+repo, "issue", "list", "--repo", repo, "--state", "open", "--limit", "200", "--json", "number,title,createdAt")
	if err != nil {
		return "", err
	}
	var issues []struct {
		Number    int    `json:"number"`
		Title     string `json:"title"`
		CreatedAt string `json:"createdAt"`
	}
	if err := json.Unmarshal(out, &issues); err != nil {
		return "", fmt.Errorf("parsing gh output for %s: %w", repo, oldNames(err))
	}
	for _, i := range issues {
		if !strings.HasPrefix(lower(i.Title), "ci-failure:") {
			continue
		}
		at, err := time.Parse(time.RFC3339, i.CreatedAt)
		if err != nil {
			return fmt.Sprintf("open ci-failure issue %s#%d has an unparseable createdAt %q — holding (fail closed)", repo, i.Number, i.CreatedAt), nil
		}
		if age := v.now.Sub(at); age < limit {
			return fmt.Sprintf("open ci-failure issue %s#%d is %s old (< %s) — main is red or freshly-red", repo, i.Number, age.Round(time.Minute), limit), nil
		}
	}
	return "", nil
}

// verdictEntry is one row the verifier passed.
type verdictEntry struct {
	Brief    string          `json:"brief"`
	Row      int             `json:"row"`
	Class    string          `json:"class"`
	Result   string          `json:"result"`
	Evidence string          `json:"evidence"`
	Session  *verdictSession `json:"session,omitempty"`
}

type verdictSession struct {
	ID     string `json:"id"`
	SHA    string `json:"transcript_sha256"`
	Runner string `json:"runner"`
}

type verdictTarget struct {
	stream *Stream
	bf     *BriefFile
	num    string
	rows   map[int]briefdoc.RowCells
	passed map[int]bool
	from   []int // the issues whose verdicts it took
}

type verdictLine struct {
	brief, path, line string
	row               int
}

type verifiedFlip struct{ brief, num, readme, stamp string }

// TranscribeVerdict adds the verifier's signed verdicts to the briefs' Evidence and marks fully passed ones verified.
func (v *View) TranscribeVerdict(dry bool, keyPath string) int {
	l := lane{name: "transcribe-verdict", ruling: "R-6"}
	if code, ok := v.armed(l, dry, "the trust roster is NOT CONFIGURED, so no verifier identity is trusted "+
		"and no bless authority can arm the lane (fail closed)."); !ok {
		return code
	}
	if held, err := v.failingMain(); err != nil {
		l.say("HELD — main-health signal unreadable, pausing the lane (fail closed): %v", err)
		return 0
	} else if held != "" {
		l.say("HELD — %s", held)
		l.say("landing nothing while main is red or freshly-red; resume by fixing main, not by overriding the lane")
		return 0
	}
	app, ok := v.roleApp("verifier")
	if !ok {
		return refuseScan(l.name, "no `verifier=` App bound in ASSAY_TRUSTED_BOT_SLUGS with a numeric id — "+
			"there is no verifier identity whose verdicts could be trusted.")
	}
	home := v.cfg.HomeRepo
	if home == "" {
		l.say("no home repo configured (ASSAY_HOME_REPO) — the lane has nothing to sweep")
		return 0
	}
	key, err := verdictKey(keyPath, "pubkey", verdictsig.VerifierVar, "verifier")
	if err != nil {
		l.say("could-not-check — no usable verifier public key: %v", err)
	}
	if err := v.load(); err != nil {
		return l.fail(err)
	}
	issues, err := ghIssues(home)
	if err != nil {
		return l.fail(fmt.Errorf("listing issues for %s: %w", home, err))
	}
	slices.SortFunc(issues, func(a, b forgeIssue) int { return a.Number - b.Number })
	targets := v.verdictTargets()
	var lines []verdictLine
	var notices, refusals, consumed []string
	carried := 0
	for _, i := range issues {
		s, err := readSignedIssue(home, i.Number)
		if err != nil {
			notices = append(notices, fmt.Sprintf("%s#%d could not be read: %v", home, i.Number, err))
			continue
		}
		if !s.carries() {
			continue
		}
		carried++
		entries, clause, why := verdictEntries(s, app, key, home)
		var some []verdictLine
		for _, e := range entries {
			rel := filepath.ToSlash(strings.TrimSpace(e.Brief))
			if clause, why = v.badEntry(e, rel, targets[rel]); clause != "" {
				break
			}
			some = append(some, verdictLine{rel, targets[rel].bf.Path, strings.TrimRight(e.Evidence, "\n"), e.Row})
		}
		if clause != "" {
			refusals = append(refusals, fmt.Sprintf("%s#%d — %s: %s", home, i.Number, clause, why))
			continue
		}
		consumed = append(consumed, issueKey(home, i.Number))
		lines = append(lines, some...)
		for _, e := range some {
			t := targets[e.brief]
			t.passed[e.row], t.from = true, append(t.from, i.Number)
		}
	}
	if limit := 20; carried > limit {
		l.say("FLOOD — clause-9 tripwire: %d unconsumed verdict issues exceed the threshold of %d; refusing the run (nothing written)", carried, limit)
		return 3
	}
	slices.SortStableFunc(lines, func(a, b verdictLine) int {
		if c := strings.Compare(a.path, b.path); c != 0 {
			return c
		}
		return a.row - b.row
	})
	flips := v.verifiedFlips(targets, home, app)
	for _, n := range notices {
		l.say("NOTICE — %s", n)
	}
	for _, r := range refusals {
		l.say("REFUSE %s", r)
	}
	for _, c := range consumed {
		l.say("CONSUME %s", c)
	}
	for _, e := range lines {
		l.say("EVIDENCE %s row %d += %s", e.brief, e.row, e.line)
	}
	for _, f := range flips {
		l.say("FLIP %s implemented→verified — %s", f.brief, f.stamp)
	}
	if dry {
		if len(lines)+len(flips) == 0 {
			l.say("no changes — nothing to append or flip")
		}
		return 0
	}
	files, err := v.applyVerdicts(lines, flips)
	if err != nil {
		return l.fail(err)
	}
	if err := v.verdictsApplied(lines, flips, files); err != nil {
		return l.fail(fmt.Errorf("POSTCONDITION FAILED — %w", err))
	}
	l.say("applied — %d file(s) touched (%d Evidence append(s), %d flip(s))", files, len(lines), len(flips))
	return 0
}

func (v *View) verdictTargets() map[string]*verdictTarget {
	out := map[string]*verdictTarget{}
	for _, s := range v.streams {
		for _, path := range v.briefPaths(s) {
			bf, err := v.brief(path)
			if err != nil || bf == nil {
				continue
			}
			num, _ := briefNum(path)
			t := &verdictTarget{stream: s, bf: bf, num: num, rows: map[int]briefdoc.RowCells{}, passed: map[int]bool{}}
			briefdoc.VerifyTable(bf.Verify, func(r briefdoc.RowCells) {
				if n, err := strconv.Atoi(strings.TrimSpace(r.Num)); err == nil {
					t.rows[n] = r
				}
			})
			out[v.rel(path)] = t
		}
	}
	return out
}

func verdictEntries(s signedIssue, app account, key *rsa.PublicKey, home string) (_ []verdictEntry, clause, why string) {
	const payload = "clause-2 (payload)"
	if !s.is(app) {
		return nil, "clause-1 (author)", fmt.Sprintf("issue author %s:%d (%s) is not the verifier App %s:%d — an author login alone is spoofable; only the API-read verifier identity is trusted", s.Login, s.ID, s.Type, app.Login, app.ID)
	}
	raw, _, err := verdictsig.Payload(s.Body)
	state := verdictsig.CouldNotCheck
	switch {
	case err != nil:
		why = "could not check: " + err.Error()
	case key == nil:
		why = "could not check: no verifier public key configured (" + verdictsig.VerifierVar + ")"
	default:
		state, why = verdictsig.Verify(s.Body, key, "verifier")
	}
	if state != verdictsig.Verified {
		return nil, "clause-2 (signature)", why
	}
	if s.Edited {
		return nil, "clause-2 (timeline)", "the issue body was edited after creation — an edited body is a refusal, never a skip-and-trust"
	}
	type verdictPayload struct {
		Schema  string         `json:"schema"`
		Repo    string         `json:"repo"`
		TS      string         `json:"ts"`
		Head    string         `json:"head"`
		Entries []verdictEntry `json:"entries"`
	}
	var p verdictPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, payload, "could not parse the verdict payload JSON: " + oldNames(err).Error()
	}
	switch {
	case p.Schema != "verdict-v1":
		return nil, "clause-2 (schema)", fmt.Sprintf("payload schema %q is not %q — a version this build does not recognise is refused, never guessed", p.Schema, "verdict-v1")
	case p.Repo != home:
		return nil, "clause-2 (repo)", fmt.Sprintf("payload repo %q is not this repo %q", p.Repo, home)
	case len(p.Entries) == 0:
		return nil, payload, "the verdict carries no entries"
	}
	return p.Entries, "", ""
}

// addsHeading is whether a text would open a new section of the document it is added to.
func addsHeading(text string) bool {
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if rest := strings.TrimLeft(line, "#"); rest != line && (rest == "" || rest[0] == ' ') {
			return true
		}
	}
	return false
}

// badEntry is why a verdict's entry, and with it the whole verdict, is refused.
func (v *View) badEntry(e verdictEntry, rel string, t *verdictTarget) (clause, why string) {
	const scope, rowCI, limit = "clause-4 (scope)", "clause-6 (check:ci)", 2048
	if !strings.EqualFold(e.Result, "PASS") {
		return "clause-8 (fail)", fmt.Sprintf("entry for %s row %d is %q, not PASS — a FAIL verdict transcribes nothing; the verdict issue stays open and the workflow files a brief-freshness triage issue", e.Brief, e.Row, e.Result)
	}
	if t == nil {
		return scope, fmt.Sprintf("entry names brief %q, which is not a brief file under this tree", e.Brief)
	}
	switch {
	case lower(t.bf.Risk["irreversible"]) == "yes":
		return "clause-5 (irreversible)", fmt.Sprintf("brief %s is risk.irreversible: yes — irreversible-brief landings remain verify-gate-close.yml's alone", rel)
	case strings.Contains(e.Evidence, "human:"):
		return "clause-5 (human-stamp)", fmt.Sprintf("the Evidence for %s row %d carries a `human:` stamp — the sole human: writer is verify-gate-close.yml; refusing", rel, e.Row)
	case strings.TrimSpace(e.Evidence) == "":
		return scope, fmt.Sprintf("entry for %s row %d carries no Evidence markdown to append", rel, e.Row)
	case len(e.Evidence) > limit:
		return scope, fmt.Sprintf("the Evidence for %s row %d is %d bytes, over the %d-byte per-entry bound — out of the byte-bounded docs-only append class", rel, e.Row, len(e.Evidence), limit)
	case addsHeading(e.Evidence):
		return scope, fmt.Sprintf("the Evidence for %s row %d contains a Markdown section heading — the lane appends Evidence rows, never new sections (a Verify-table edit riding the unattended lane is what cl.4 forbids)", rel, e.Row)
	}
	row, there := t.rows[e.Row]
	if !there {
		return "clause-6 (row)", fmt.Sprintf("brief %s has no Verify row %d to attest", rel, e.Row)
	}
	if rowClass(row.Classed, row.Class) != classCI {
		return "", ""
	}
	if first, why := briefdoc.ProseLedCommandWhy(row.Command); why != "" {
		return rowCI, fmt.Sprintf("check:ci row %d of %s is %s: its lifted command `%s` is %s, not a command, so it cannot be re-executed — a check that was never run established nothing; %s", e.Row, rel, "prose-led-command", first, why, briefdoc.ProseLedRemedy(why))
	}
	gap("running a check:ci row again for a signed verdict")
	return "", ""
}

// verifiedFlips are the implemented briefs whose every row a machine can run has now passed.
func (v *View) verifiedFlips(targets map[string]*verdictTarget, home string, app account) (flips []verifiedFlip) {
	for _, rel := range sortedPaths(targets) {
		t := targets[rel]
		row := t.stream.row(t.num)
		if len(t.passed) == 0 || t.num == "" || t.bf.Gate != "model" || row == nil || row.Status != "implemented" {
			continue
		}
		covered := true
		for n, r := range t.rows {
			covered = covered && (t.passed[n] || !in(rowClass(r.Classed, r.Class), classCI, classCheck))
		}
		if !covered {
			continue
		}
		slices.Sort(t.from)
		var refs []string
		for _, n := range slices.Compact(t.from) {
			refs = append(refs, issueKey(home, n))
		}
		flips = append(flips, verifiedFlip{t.stream.Name + "/" + t.num, t.num, filepath.Join(t.stream.Dir, "README.md"),
			fmt.Sprintf("%s %s (verdict %s)", v.now.Format("2006-01-02"), app.Login, strings.Join(refs, ", "))})
	}
	slices.SortFunc(flips, func(a, b verifiedFlip) int { return strings.Compare(a.brief, b.brief) })
	return flips
}

// evidenceBounds are the lines of a brief's Evidence section, from its heading to the next.
func evidenceBounds(lines []string) (head, end int) {
	head = slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == "## Evidence" })
	for end = head + 1; head >= 0 && end < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[end]), "## "); {
		end++
	}
	return head, end
}

func addEvidence(raw, line string) (string, error) {
	lines := strings.Split(raw, "\n")
	head, end := evidenceBounds(lines)
	if head < 0 {
		return "", errors.New("brief has no `## Evidence` section to append to")
	}
	for end > head+1 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	return strings.Join(slices.Insert(lines, end, line), "\n"), nil
}

// frontOf is a brief's frontmatter with its fences, and the body of its Verify section.
func frontOf(raw string) (front, verify string, ok bool) {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	end := strings.Index(strings.TrimPrefix(raw, "---\n"), "\n---")
	if !strings.HasPrefix(raw, "---\n") || end < 0 {
		return "", "", false
	}
	var body []string
	inside := false
	for line := range strings.SplitSeq(raw, "\n") {
		name, heading := strings.CutPrefix(strings.TrimSpace(line), "## ")
		if inside && heading {
			break
		}
		if inside {
			body = append(body, line)
		} else if heading && strings.HasPrefix(strings.TrimSpace(name), "Verify") {
			inside = true
		}
	}
	return raw[:len("---\n")+end], strings.Join(body, "\n"), true
}

func (v *View) applyVerdicts(lines []verdictLine, flips []verifiedFlip) (files int, err error) {
	for len(lines) > 0 {
		path := lines[0].path
		was, err := os.ReadFile(path)
		if err != nil {
			return files, err
		}
		now := string(was)
		for len(lines) > 0 && lines[0].path == path {
			if now, err = addEvidence(now, lines[0].line); err != nil {
				return files, fmt.Errorf("%s: %w", path, err)
			}
			lines = lines[1:]
		}
		front, verify, ok := frontOf(string(was))
		front2, verify2, ok2 := frontOf(now)
		fault := ""
		switch {
		case !ok || !ok2:
			fault = "could not isolate the frontmatter block for comparison"
		case front != front2:
			fault = "the frontmatter block changed"
		case verify != verify2:
			fault = "the `## Verify` section changed"
		}
		if fault != "" {
			return files, fmt.Errorf("%s: cl.4 write-scope invariant: %s", path, fault)
		}
		if err := os.WriteFile(path, []byte(now), 0o644); err != nil {
			return files, err
		}
		files++
	}
	for _, f := range flips {
		raw, err := os.ReadFile(f.readme)
		if err != nil {
			return files, err
		}
		now, err := editBoardRow(string(raw), f.num, func(set func(column, to string), _ func(string) string) {
			set("status", "verified")
			set("verified", f.stamp)
		})
		if err != nil {
			return files, fmt.Errorf("%s: %w", f.readme, err)
		}
		if err := os.WriteFile(f.readme, []byte(now), 0o644); err != nil {
			return files, err
		}
		files++
	}
	return files, nil
}

// editBoardRow rewrites cells of one brief's row in a stream's table, keeping the blanks around them.
func editBoardRow(raw, num string, edit func(set func(column, to string), get func(string) string)) (string, error) {
	lines := strings.Split(raw, "\n")
	for i, line := range lines {
		if !isTableRow(line) {
			continue
		}
		at := map[string]int{}
		head := splitRow(line)
		for j, c := range head {
			at[lower(c)] = j
		}
		if _, ok := at["status"]; !ok || !slices.ContainsFunc(head, func(c string) bool { return lower(c) == "brief" }) {
			continue
		}
		key, ok := at["#"]
		if !ok {
			continue
		}
		for k := i + 2; k < len(lines) && isTableRow(lines[k]); k++ {
			cells := splitRow(lines[k])
			if len(cells) < len(head) || strings.TrimSpace(cells[key]) != num {
				continue
			}
			edit(func(column, to string) {
				if j, ok := at[column]; ok {
					c := cells[j]
					cells[j] = c[:len(c)-len(strings.TrimLeft(c, " "))] + to + c[len(strings.TrimRight(c, " ")):]
				}
			}, func(column string) string {
				if j, ok := at[column]; ok {
					return strings.TrimSpace(cells[j])
				}
				return ""
			})
			lines[k] = "|" + strings.Join(cells, "|") + "|"
			return strings.Join(lines, "\n"), nil
		}
		return "", fmt.Errorf("no row for #%s in briefs table", num)
	}
	return "", errors.New("no briefs table found")
}

// verdictsApplied reads everything written back from disk.
func (v *View) verdictsApplied(lines []verdictLine, flips []verifiedFlip, files int) error {
	paths := map[string]bool{}
	for _, e := range lines {
		paths[e.path] = true
	}
	if owed := len(paths) + len(flips); files != owed {
		return fmt.Errorf("the apply reported %d file(s) touched, but the delta owed %d (%d Evidence file(s), %d flip(s))", files, owed, len(paths), len(flips))
	}
	for _, e := range lines {
		raw, err := os.ReadFile(e.path)
		if err != nil {
			return fmt.Errorf("%s: cannot re-read the brief after the apply: %w", e.brief, err)
		}
		body := strings.Split(string(raw), "\n")
		head, end := evidenceBounds(body)
		if head < 0 || e.line == "" || !strings.Contains("\n"+strings.Join(body[head+1:end], "\n")+"\n", "\n"+e.line+"\n") {
			return fmt.Errorf("%s row %d: the Evidence line the lane owed is not in the brief's `## Evidence` section after the apply", e.brief, e.row)
		}
	}
	if len(flips) == 0 {
		return nil
	}
	after := NewView(v.root, v.cfg, v.Options)
	if err := after.load(); err != nil {
		return fmt.Errorf("the board no longer loads after the apply: %w", err)
	}
	for _, f := range flips {
		var row *Brief
		for _, s := range after.streams {
			if filepath.Join(s.Dir, "README.md") == filepath.Clean(f.readme) {
				row = s.row(f.num)
			}
		}
		switch {
		case row == nil:
			return fmt.Errorf("%s: the board loader finds no row #%s in %s after the apply", f.brief, f.num, f.readme)
		case row.Status != "verified":
			return fmt.Errorf("%s: the board loader reads status %q after the apply, not verified", f.brief, row.Status)
		case strings.TrimSpace(row.Verified) != strings.TrimSpace(f.stamp):
			return fmt.Errorf("%s: the board loader reads Verified %q after the apply, not the stamp the lane wrote (%q)", f.brief, row.Verified, f.stamp)
		}
	}
	return nil
}
