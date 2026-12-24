package board

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/git"
)

// A consumer receipt lets a brief start before the one it depends on is verified: the producer's delivery is on main, and
// its verifier has recorded a pass of the one row the consumer needs, on that delivery or on a later commit of main.

type consumerReceipt struct {
	Schema   string `json:"schema"`
	Producer struct {
		ID      string `json:"id"`
		Version string `json:"version"`
	} `json:"producer"`
	Consumer struct {
		ID    string `json:"id"`
		Needs string `json:"needs"`
	} `json:"consumer"`
	Delivery struct {
		PR          int    `json:"pr"`
		Landing     string `json:"landing_commit"`
		FirstParent string `json:"first_parent"`
	} `json:"delivery"`
	Contract struct {
		Row    string `json:"row"`
		Result string `json:"result"`
		Source string `json:"source"`
		Runner string `json:"runner"`
	} `json:"contract"`
	MainHead string `json:"main_head"`
	Digest   string `json:"digest"`
}

// receiptAnswer is a receipt, or the code of what holds it back, or of what could not be read.
type receiptAnswer struct {
	Receipt       *consumerReceipt `json:"receipt,omitempty"`
	Hold          string           `json:"hold,omitempty"`
	CouldNotCheck string           `json:"could_not_check,omitempty"`
	Why           string           `json:"why,omitempty"`
}

const (
	awaitingDelivery    = "awaiting-delivery"
	awaitingContractRun = "awaiting-contract-run"
	contractFailed      = "contract-failed"
	receiptStale        = "receipt-stale"
	wrongConsumer       = "receipt-wrong-consumer"
)

var holdOwners = map[string]string{awaitingDelivery: "producer's worker", awaitingContractRun: "verifier", contractFailed: "producer's repair",
	receiptStale: "producer", wrongConsumer: "producer's author"}

func holding(code, format string, a ...any) *receiptAnswer {
	return &receiptAnswer{Hold: code, Why: fmt.Sprintf(format, a...)}
}

func unreadReceipt(code, format string, a ...any) *receiptAnswer {
	return &receiptAnswer{CouldNotCheck: code, Why: fmt.Sprintf(format, a...)}
}

func Receipt(args []string, stdout, stderr io.Writer) int {
	flags := verbFlags("receipt", stderr)
	root := flags.String("root", ".", "repository root")
	producer := flags.String("producer", "", "producer brief as <stream>/<NN>")
	consumer := flags.String("consumer", "", "consumer brief as <stream>/<NN>")
	asked := flags.Bool("json", false, "print the outcome as JSON")
	if err := flags.Parse(args); err == flag.ErrHelp {
		return 0
	} else if err != nil {
		return 2
	}
	if *producer == "" || *consumer == "" || flags.NArg() != 0 {
		fmt.Fprintln(stderr, "receipt: usage: statusgen receipt --producer <stream>/<NN> --consumer <stream>/<NN> [--json]")
		return 2
	}
	v := NewView(*root, LoadConfig(false), Options{})
	defer v.git.close()
	if err := v.open(true); err != nil {
		fmt.Fprintln(stderr, "receipt: could-not-check:", err)
		return 2
	}
	stream, num, _ := strings.Cut(*producer, "/")
	i := slices.IndexFunc(v.streams, func(s *Stream) bool { return s.Name == stream })
	if i < 0 || num == "" {
		fmt.Fprintf(stderr, "receipt: could-not-check: no stream %q in %s\n", stream, *root)
		return 2
	}
	a := v.receipt(v.streams[i], num, *consumer)
	code, line := 2, fmt.Sprintf("could-not-check %s — %s\n", a.CouldNotCheck, a.Why)
	if r := a.Receipt; r != nil {
		code, line = 0, fmt.Sprintf("%s %s -> %s  digest=%s  landing=%s  first-parent=%s  pr=#%d  contract=row %s %s (%s)\n",
			r.Schema, r.Producer.ID, r.Consumer.ID, r.Digest, r.Delivery.Landing, r.Delivery.FirstParent, r.Delivery.PR,
			r.Contract.Row, r.Contract.Result, r.Contract.Source)
	} else if a.Hold != "" {
		code, line = 1, fmt.Sprintf("hold %s (owner: %s) — %s\n", a.Hold, holdOwners[a.Hold], a.Why)
	}
	if *asked {
		raw, _ := json.MarshalIndent(a, "", "  ")
		line = string(raw) + "\n"
	}
	if _, err := io.WriteString(stdout, line); err != nil {
		return 2
	}
	return code
}

// receiptReader derives one receipt from main as this checkout knows it.
type receiptReader struct {
	*View   // of the whole checkout
	repo    *git.Repo
	rel     string // the producer's file
	pull    int
	history map[string]git.Commit
	line    []string // main's first-parent chain, newest first
	landing int      // where on it the delivery came in
}

func (r *receiptReader) landed() string { return r.line[r.landing] }

func (v *View) receipt(s *Stream, num, consumer string) *receiptAnswer {
	const unreadable, noMain = "producer-unreadable", "main-unreadable"
	id := s.Name + "/" + num
	path := v.briefFile(s, num)
	if path == "" {
		return unreadReceipt(unreadable, "no brief file for %s under %s", id, s.Dir)
	}
	repo, top, odd, err := git.OpenPlain(v.root)
	if err != nil {
		return unreadReceipt(noMain, "%s is not a readable git repository: %v", v.root, err)
	} else if odd != "" {
		return unreadReceipt(noMain, "the repository profile is outside the library's qualified reads: %s", odd)
	}
	rel, err := relUnder(top, path)
	if err != nil {
		return unreadReceipt(unreadable, "%s", err)
	}
	refs := []string{remoteMain, "refs/heads/main"}
	at := slices.IndexFunc(refs, func(ref string) bool { _, err := repo.CommitID(ref); return err == nil })
	if at < 0 {
		return unreadReceipt(noMain, "neither %s nor %s resolves", refs[0], refs[1])
	}
	raw, err := repo.FileAt(refs[at], rel)
	if err != nil {
		return unreadReceipt(unreadable, "%s is not on main: %v", rel, err)
	}
	bf, err := parseBrief(filepath.Join(top, filepath.FromSlash(rel)), raw, v.pinnedVersion)
	if err != nil || bf == nil {
		return unreadReceipt(unreadable, "the producer brief at main does not parse: %v", err)
	}
	r := &receiptReader{View: NewView(top, v.cfg, v.Options), repo: repo, rel: rel}
	defer r.git.close()
	commit, stop := r.delivery(v, s, id, bf)
	h := slices.IndexFunc(bf.Handoffs, func(h Handoff) bool { return h.Consumer == consumer })
	if h < 0 {
		return holding(wrongConsumer, "%s declares no handoff naming %s", id, consumer)
	} else if stop != nil {
		return stop
	}
	return r.derive(refs[at], commit, id, bf.Handoffs[h])
}

// delivery is the commit that delivered the producer, as the auto-flip would credit it but whatever its Evidence says.
func (r *receiptReader) delivery(board *View, s *Stream, id string, bf *BriefFile) (commit string, stop *receiptAnswer) {
	asked := *bf
	asked.Brief, asked.Evidence = id, ""
	c := r.newCloser("")
	got := c.approval(s, &asked)
	switch none := strings.HasPrefix(got.reason, "no merged pull request") || strings.HasPrefix(got.reason, "no PR touches"); {
	case got.state == closeRefused:
		return "", holding(awaitingDelivery, "no approved delivery: %s", got.reason)
	case got.state != closeDone && none:
		return "", holding(awaitingDelivery, "%s", got.reason)
	case got.state != closeDone:
		return "", unreadReceipt("delivery-unreadable", "%s", got.reason)
	}
	if partial, _ := board.partOf(canonicalKey(id), got.pull, c.repo); partial {
		return "", holding(awaitingDelivery, "PR #%d is declared a partial delivery of %s", got.pull, id)
	}
	r.pull = got.pull
	var p deliveredPull
	if err := c.forge.readShape(c.repo, got.pull, &p); err == nil && p.merge != "" {
		return p.merge, nil
	}
	return got.sha, nil
}

func (r *receiptReader) derive(ref, commit, id string, h Handoff) *receiptAnswer {
	const noMain = "main-unreadable"
	head, err := r.repo.CommitID(ref)
	if err != nil {
		return unreadReceipt(noMain, "%s does not name a commit", ref)
	}
	if err := r.land(head, commit); err != nil {
		return unreadReceipt("landing-unresolved", "%v", err)
	}
	landing := r.landed()
	if r.landing+1 >= len(r.line) {
		return unreadReceipt("landing-unresolved", "landing commit %s has no first parent: %s is a root commit", short12(landing), short12(landing))
	}
	now, err := r.repo.FileAt(head, r.rel)
	then := ""
	if err == nil {
		then, err = r.repo.FileAt(landing, r.rel)
	}
	if err != nil {
		return unreadReceipt("producer-unreadable", "%v", err)
	}
	version := frontmatterLine(now, "version")
	if was := frontmatterLine(then, "version"); was != version {
		return holding(receiptStale, "producer version changed from %q at landing %s to %q on main", was, short12(landing), version)
	}
	if why, err := r.undone(); err != nil {
		return unreadReceipt(noMain, "%v", err)
	} else if why != "" {
		return holding(receiptStale, "%s", why)
	}
	who, why := r.cfg.actors()
	if why != "" {
		return unreadReceipt("verifier-unavailable", "%s", why)
	} else if who.gitlab || who.id == 0 {
		return unreadReceipt("verifier-not-id-pinned", "%s", who.strength())
	}
	run, stale, ignored, err := r.contractRow(who, now, h.Contract)
	switch {
	case err != nil:
		return unreadReceipt("evidence-unreadable", "%v", err)
	case run == nil && stale != "":
		return holding(receiptStale, "the contract row ran at %s, an earlier delivery; a later delivery landed at %s", stale, short12(landing))
	case run == nil:
		note := ""
		if len(ignored) > 0 {
			note = " (ignored: " + strings.Join(ignored, "; ") + ")"
		}
		return holding(awaitingContractRun, "no verifier-owned Evidence row %s at landing commit %s or a later mainline commit%s", h.Contract, short12(landing), note)
	case run.state() == stateFail:
		return holding(contractFailed, "Evidence row %s reads %s", h.Contract, run.result)
	case run.state() != statePass:
		return holding(awaitingContractRun, "Evidence row %s reads %s", h.Contract, run.result)
	}
	out := &consumerReceipt{Schema: "consumer-receipt-v1", MainHead: head}
	out.Producer.ID, out.Producer.Version = id, version
	out.Consumer.ID, out.Consumer.Needs = h.Consumer, h.Needs
	out.Delivery.PR, out.Delivery.Landing, out.Delivery.FirstParent = r.pull, landing, r.line[r.landing+1]
	out.Contract.Row, out.Contract.Result, out.Contract.Source, out.Contract.Runner = h.Contract, run.result, "evidence-row", run.runner
	raw, _ := json.Marshal(out)
	out.Digest = "cr1-" + hexSum(string(raw))[:24]
	return &receiptAnswer{Receipt: out}
}

// land finds the commit of main's own line that brought the delivery in.
func (r *receiptReader) land(head, commit string) error {
	if commit == "" {
		return fmt.Errorf("the resolver named no delivery commit")
	}
	full, err := r.repo.CommitID(commit)
	if err != nil {
		return fmt.Errorf("delivery commit %s is not in this repository: %s does not name a commit", short12(commit), commit)
	}
	if r.history, err = r.repo.History(head); err != nil {
		return err
	}
	holds := r.reaching(full)
	r.landing = -1
	for id := head; id != ""; {
		if holds[id] && r.landing == len(r.line)-1 {
			r.landing = len(r.line)
		}
		r.line = append(r.line, id)
		parents := r.history[id].Parents
		if id = ""; len(parents) > 0 {
			id = parents[0]
		}
	}
	if r.landing < 0 {
		return fmt.Errorf("delivery commit %s has not landed on main", short12(full))
	}
	return nil
}

// reaching is every commit of main from which target can be reached, target included.
func (r *receiptReader) reaching(target string) map[string]bool {
	children := map[string][]string{}
	for id, c := range r.history {
		for _, p := range c.Parents {
			children[p] = append(children[p], id)
		}
	}
	out, open := map[string]bool{}, []string{target}
	for len(open) > 0 {
		id := open[len(open)-1]
		open = open[:len(open)-1]
		if !out[id] {
			out[id], open = true, append(open, children[id]...)
		}
	}
	return out
}

// since is every commit of main that the landing commit does not hold.
func (r *receiptReader) since() (out []git.Commit) {
	seen := map[string]bool{}
	walk := func(from string, visit func(git.Commit)) {
		for open := []string{from}; len(open) > 0; {
			id := open[len(open)-1]
			open = open[:len(open)-1]
			if !seen[id] {
				seen[id] = true
				visit(r.history[id])
				open = append(open, r.history[id].Parents...)
			}
		}
	}
	walk(r.landed(), func(git.Commit) {})
	walk(r.line[0], func(c git.Commit) { out = append(out, c) })
	return out
}

// undone says how main took the delivery back, if it did.
func (r *receiptReader) undone() (string, error) {
	landing, before := r.landed(), r.line[r.landing+1]
	later := r.since()
	for _, c := range later {
		if strings.Contains(c.Message, "This reverts commit "+landing) ||
			r.pull > 0 && strings.Contains(c.Message, fmt.Sprintf("Revert \"Merge pull request #%d ", r.pull)) {
			return fmt.Sprintf("commit %s on main reverts the delivery", short12(c.ID)), nil
		}
	}
	undo, err := r.undo(landing, before)
	if err != nil || len(undo) == 0 {
		return "", err
	}
	for _, c := range later {
		if len(c.Parents) == 0 {
			continue
		}
		if inverse, err := r.inverts(c, landing, before, undo); err != nil {
			return "", err
		} else if inverse {
			return fmt.Sprintf("commit %s on main undoes the delivery's change", short12(c.ID)), nil
		}
	}
	left, err := r.changes(r.line[0], before)
	for p := range left {
		if undo[p] != "" {
			return "", err
		}
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("main at %s holds none of the delivery's changes", short12(r.line[0])), nil
}

// changes maps each path that differs to its letter.
func (r *receiptReader) changes(from, to string) (map[string]string, error) {
	list, err := r.repo.Changes(from, to)
	letters := map[string]string{}
	for _, c := range list {
		letters[c.Path] = c.Status
	}
	return letters, err
}

// undo is what would take the delivery back: its work, or when it has none its stream documents, its own brief, its changelog.
func (r *receiptReader) undo(landing, before string) (map[string]string, error) {
	changes, err := r.changes(landing, before)
	sets := [4]map[string]string{{}, {}, {}, {}}
	for p, letter := range changes {
		note, inLog := strings.CutPrefix(p, "changelog/")
		kind := 0
		switch {
		case p == r.rel:
			kind = 2
		case strings.HasPrefix(p, "docs/streams/"):
			kind = 1
		case inLog && note != "README.md" && strings.HasSuffix(note, ".md") && !strings.Contains(note, "/"):
			kind = 3
		}
		sets[kind][p] = letter
	}
	for _, set := range sets {
		if len(set) > 0 {
			return set, err
		}
	}
	return nil, err
}

func (r *receiptReader) inverts(c git.Commit, landing, before string, undo map[string]string) (bool, error) {
	parent := c.Parents[0]
	for p := range undo {
		if same, err := r.sameObject(p, parent, c.ID); err == nil && same {
			return false, nil
		}
	}
	got, err := r.changes(parent, c.ID)
	if err != nil {
		return false, err
	}
	for p, letter := range undo {
		if got[p] != letter {
			return false, nil
		}
		if letter == "D" {
			continue
		}
		same, err := r.sameObject(p, c.ID, before)
		if err == nil && letter == "M" {
			var was bool
			was, err = r.sameObject(p, parent, landing)
			same = same && was
		}
		if err != nil {
			return false, err
		} else if same {
			continue
		} else if letter != "M" {
			return false, nil
		}
		theirs, err := r.repo.FileDiff(parent, c.ID, p)
		if err != nil {
			return false, err
		}
		reversed, err := r.repo.FileDiff(landing, before, p)
		if err != nil || placeless(theirs) != placeless(reversed) {
			return false, err
		}
	}
	return true, nil
}

// sameObject is whether two commits hold the same thing at a path.
func (r *receiptReader) sameObject(path, a, b string) (bool, error) {
	x, err := r.repo.ObjectAt(a, path)
	if err != nil {
		return false, err
	}
	y, err := r.repo.ObjectAt(b, path)
	return x == y, err
}

var (
	patchIndexRe = regexp.MustCompile(`(?m)^index .*\n`)
	patchHunkRe  = regexp.MustCompile(`(?m)^@@.*$`)
)

// placeless is a patch without what says which versions, and where in them, it applies to.
func placeless(patch string) string {
	return patchHunkRe.ReplaceAllString(patchIndexRe.ReplaceAllString(patch, ""), "@@")
}

type contractRun struct {
	result, runner string
	at             int
	exact          bool
}

func (c *contractRun) state() string { s, _, _ := strings.Cut(c.result, " "); return s }

var (
	receiptRunnerRe = regexp.MustCompile(`^(.+?)\s+@\s+([0-9a-f]{12})(\+dirty|\+unknown)?( .*)?$`)
	runnerAtRe      = regexp.MustCompile(`\s+@\s+`)
	runnerTailRe    = regexp.MustCompile(`^(?: \(on-behalf-of human:[^\s()|]+\))?(?: \((?:forge-identity|ci-env|git-config)\))?$`)
)

// soundTail is whether what follows a Runner's commit is what the runner itself would write there.
func soundTail(tail string) bool {
	if strings.HasPrefix(tail, " (reads ") {
		at := readsTokenRe.FindStringSubmatchIndex(tail)
		if at == nil || at[0] != 0 {
			return false
		}
		if at[4] < 0 {
			if reason := tail[at[6]:at[7]]; reason == "" || reason != strings.TrimSpace(reason) || strings.ContainsAny(reason, "|`\r\n") {
				return false
			}
		}
		tail = tail[at[1]:]
	}
	return runnerTailRe.MatchString(tail)
}

// contractRow finds the run of a row that the verifier recorded for the delivery. stale is the commit of an older one.
func (r *receiptReader) contractRow(who actors, raw, contract string) (run *contractRun, stale string, ignored []string, err error) {
	start, end, ok := evidenceLines(raw)
	if !ok {
		return nil, "", nil, nil
	}
	lines := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
	cellsAt := func(n int) []string {
		cells := briefdoc.SplitRowEscaped(strings.TrimSpace(lines[n-1]))
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		return cells
	}
	landing := r.landed()
	var runs []contractRun
	num, result, runner, comment := -1, -1, -1, false
	for n := start; n <= end && n <= len(lines); n++ {
		line := strings.TrimSpace(lines[n-1])
		if comment || strings.HasPrefix(line, "<!--") {
			comment = !strings.Contains(line, "-->")
			continue
		}
		if !strings.HasPrefix(line, "|") {
			num, result, runner = -1, -1, -1
			continue
		}
		cells := cellsAt(n)
		if isRuleCells(cells) {
			continue
		}
		if n < len(lines) && isRuleCells(cellsAt(n+1)) {
			for i := range cells {
				cells[i] = lower(cells[i])
			}
			num, result, runner = lastIndex(cells, "#", "item", "row"), lastIndex(cells, "result"), lastIndex(cells, "runner")
			continue
		}
		if min(num, result, runner) < 0 || max(num, result, runner) >= len(cells) || briefdoc.NormalizeRowID(cells[num]) != contract {
			continue
		}
		skip := func(format string, a ...any) {
			ignored = append(ignored, fmt.Sprintf("line %d ", n)+fmt.Sprintf(format, a...))
		}
		foreign, err := r.foreign(who, n)
		if err != nil {
			return nil, stale, ignored, err
		} else if foreign != "" {
			skip("%s", foreign)
			continue
		}
		by := strings.Trim(cells[runner], "`")
		m := receiptRunnerRe.FindStringSubmatch(by)
		if m == nil || runnerAtRe.MatchString(m[1]) || !soundTail(m[4]) {
			skip("Runner %q is not `<identity> @ <12-char SHA>`", by)
			continue
		} else if m[3] != "" {
			skip("Runner SHA carries %s", m[3])
			continue
		}
		on := slices.IndexFunc(r.line, func(id string) bool { return strings.HasPrefix(id, m[2]) })
		switch {
		case on < 0:
			skip("Runner names %s, not the landing commit or a later mainline commit", m[2])
		case on > r.landing:
			stale = m[2]
		default:
			runs = append(runs, contractRun{strings.Trim(cells[result], "`"), by, on, strings.HasPrefix(landing, m[2])})
		}
	}
	return pickRun(runs), stale, ignored, nil
}

// foreign says why a line of the Evidence on main is not the verifier's own.
func (r *receiptReader) foreign(who actors, n int) (string, error) {
	head, at := r.line[0], fmt.Sprintf("%d,%d", n, n)
	out, err := historyGit(r.root, "blame", "--line-porcelain", "-L", at, head, "--", r.rel).Output()
	if err != nil {
		return "", fmt.Errorf("git blame -L %s %s %s: %w", at, head, r.rel, err)
	}
	lines := blamedLines(string(out))
	var by []author
	for _, l := range lines {
		a, doubt, err := r.authorOf(l.commit)
		if doubt != "" {
			err = fmt.Errorf("commit %.12s: %s", l.commit, doubt)
		}
		if err != nil {
			return "", err
		}
		by = append(by, a)
	}
	if len(lines) == 0 {
		return "was not blamed", nil
	}
	for i, l := range lines {
		if l.boundary {
			return "is a boundary line with no attributable commit", nil
		}
		if kind, why := who.judge(by[i]); kind != actorAccepted || why != "" {
			return why, nil
		}
	}
	return "", nil
}

// pickRun takes the last run at the landing commit, else the last of those at the newest commit; a later failure outweighs either.
func pickRun(runs []contractRun) *contractRun {
	pick := -1
	for i, r := range runs {
		if r.exact {
			pick = i
		}
	}
	if pick < 0 {
		for i, r := range runs {
			if pick < 0 || r.at <= runs[pick].at {
				pick = i
			}
		}
	}
	for i := pick + 1; i < len(runs); i++ {
		if runs[i].state() == stateFail {
			pick = i
		}
	}
	if pick < 0 {
		return nil
	}
	return &runs[pick]
}

// frontmatterLine is the value of a top-level key, read without parsing the rest.
func frontmatterLine(raw, key string) string {
	raw, opens := strings.CutPrefix(raw, "---\n")
	head, _, closes := strings.Cut(raw, "\n---")
	if !opens || !closes {
		return ""
	}
	for line := range strings.SplitSeq(head, "\n") {
		if value, ok := strings.CutPrefix(line, key+":"); ok {
			return strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	return ""
}

// relUnder is where path lies in top, with every link on the way followed.
func relUnder(top, path string) (string, error) {
	var real [2]string
	for i, p := range []string{top, path} {
		abs, err := filepath.Abs(p)
		if err == nil {
			real[i], err = filepath.EvalSymlinks(abs)
		}
		if err != nil {
			return "", err
		}
	}
	rel, err := filepath.Rel(real[0], real[1])
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("%s is outside %s", path, top)
	}
	return filepath.ToSlash(rel), nil
}
