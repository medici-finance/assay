// Package brief turns the briefs on main into fleet jobs. What a brief says, how far it is and whether it may start is the answer of
// statusgen, whose packages read both the present and the older form of a brief. This package adds only what the fleet itself needs:
// which checks a worker without logins can run, which files a job may change, and when a person must look.
package brief

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/deskcore/riskpath"
	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/statusgen/board"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Board is every brief at one commit, with what statusgen decides about it.
type Board struct {
	Commit  string
	Notes   []string // what statusgen could not read, though it still has an answer
	tree    *tree.Tree
	board   *board.Board
	unread  map[string]string  // a brief's path -> what of it cannot be read
	lost    map[fact.ID]string // the briefs that are not on the board, because their file cannot be read at all, and its path
	unclear map[string]bool    // the paths of the briefs of which nobody can say which text counts, see unsure
	// Unnamed are the files that look like briefs and are none by their name or place, so that nothing can be held for them.
	Unnamed []string
}

// Read asks statusgen about the commit in the repository at dir, which may be bare. repo is its owner/name; "" takes it from the
// remote. branches are the open ones on the forge: one named after a brief is somebody's claim on it. With nil, claims are not known.
// What cannot be read of one brief, be it the whole file, holds that brief. Any other part that the board would be wrong without is an
// error, and so is a git that fails or does not have all history: nothing is taken in then, because a brief that is not seen would look
// withdrawn, and one whose landing is not seen would be built again.
func Read(ctx context.Context, dir, commit, repo string, branches []string) (*Board, error) {
	commit, err := git(ctx, dir, "rev-parse", "--verify", "--end-of-options", commit+"^{commit}")
	if err != nil {
		return nil, err
	}
	t, err := tree.Load(ctx, tree.Options{Root: dir, Rev: commit, Repo: repo})
	if err != nil {
		return nil, err
	}
	switch {
	case t.Git.Err != nil:
		return nil, fmt.Errorf("git history: %w", t.Git.Err)
	case t.Git.Shallow:
		return nil, errors.New("the clone is shallow, so what has landed is not known")
	}
	if branches != nil { // for the queue alone: nothing else of the forge was asked for
		t.Heads = &tree.Forge{Branches: tree.Read(branches...), At: t.Now, Missing: map[string]string{"prs": tree.NotAsked, "issues": tree.NotAsked, "cards": tree.NotAsked}}
	}
	b := &Board{Commit: commit, tree: t, unread: map[string]string{}, lost: map[fact.ID]string{}, unclear: map[string]bool{}}
	files, err := listed(ctx, dir, commit)
	if err != nil {
		return nil, err
	}
	// Git has no object for a submodule, and says so as if the repository were damaged. That is about this one path.
	ofGit := func(g tree.Gap) bool { return ofGit(g.Why) && files[g.Path] != submodule }
	about := map[string]string{} // a file that cannot be read -> the brief's file, or what stands for it where there is none
	gaps := slices.Clone(t.Gaps)
	for i, g := range gaps {
		id := idOf(g.Path)
		if id == "" {
			continue
		}
		to := b.lost[id]
		if br := t.ByID[id]; br != nil {
			to = br.Path
		} else if to == "" {
			to = g.Path
			b.lost[id] = to
		}
		gaps[i].Why = b.whyLost(files, g.Path, g.Why)
		if about[g.Path] = to; to != g.Path && path.Ext(g.Path) == ".md" { // the second file with this number
			b.unclear[to] = true
			gaps[i].Why = secondFile + g.Path + ": " + gaps[i].Why
		}
	}
	gaps = append(gaps, b.unseen(files, about)...)
	torn, err := b.torn(ctx, dir, about)
	if err != nil {
		return nil, err
	}
	gaps = append(gaps, torn...)
	var bad []error
	for _, g := range gaps {
		say := strings.TrimPrefix(g.Path+": "+g.Why, ": ")
		of := about[g.Path]
		if g.Blocks && of != "" && !ofGit(g) {
			b.unread[of] = strings.TrimPrefix(b.unread[of]+"; "+g.Why, "; ")
		} else if g.Blocks {
			bad = append(bad, errors.New(say))
		}
		b.Notes = append(b.Notes, say)
	}
	if len(bad) > 0 {
		return nil, errors.Join(bad...)
	}
	// As in statusgen's own queue: work that landed and that no record mentions yet is not handed out again.
	landed, unproven := gate.Reconcile(t, fact.Actor{})
	b.board = board.Build(t, board.Options{Landed: landed, Unproven: unproven})
	return b, nil
}

// idOf is the brief that a file is about by its name, "" when it is about none.
func idOf(p string) fact.ID {
	m := aboutBrief.FindStringSubmatch(p)
	if m == nil {
		return ""
	}
	num := m[2] + m[3]
	if n, ok := strings.CutPrefix(num, "brief-"); ok {
		num, _, _ = strings.Cut(n, "-")
	}
	if !fact.BriefNum(num) {
		return ""
	}
	return fact.ID(m[1] + "/" + num)
}

var aboutBrief = regexp.MustCompile(`^docs/(?:streams|archive)/([^/]+)/(?:(?:done/)?((?:brief-|[^/]*issue-)[^/]+)\.md|records/([^/]+)(?:/.*)?)$`)

// ofGit: git failed, which says nothing about the brief that was being read.
func ofGit(why string) bool {
	return strings.HasPrefix(why, "git ") || strings.HasSuffix(why, "no such object")
}

const (
	submodule = "160000"
	link      = "120000"
	directory = "directory"
)

// listed are the files of the streams at the commit, and the directories that are named as files, with their mode.
func listed(ctx context.Context, dir, commit string) (map[string]string, error) {
	out, err := git(ctx, dir, "ls-tree", "-r", "-z", commit, "--", "docs/streams/", "docs/archive/")
	if err != nil {
		return nil, err
	}
	modes := map[string]string{}
	for _, l := range strings.Split(strings.TrimSuffix(out, "\x00"), "\x00") {
		meta, p, _ := strings.Cut(l, "\t")
		mode, _, _ := strings.Cut(meta, " ")
		modes[p] = mode
		parts := strings.Split(p, "/")
		for i := 3; i < len(parts)-1; i++ {
			if strings.HasSuffix(parts[i], ".md") {
				modes[strings.Join(parts[:i+1], "/")] = directory
			}
		}
		// Without these the stream would look empty, or as if nothing in it had ever been done.
		stream := len(parts) == 3 && path.Ext(p) == "" && (mode == submodule || mode == link)
		if stream || len(parts) == 4 && parts[3] == "records" {
			return nil, fmt.Errorf("%s is no directory", p)
		}
	}
	return modes, nil
}

// likeBrief is a file that somebody means for a brief: near enough to brief-NN-words.md to be a slip.
var likeBrief = regexp.MustCompile(`(?i)^brief(?:[-_ .]*0*(\d+[a-z]?)(?:[-_ .].*)?|[-_ ].*)\.(?:md|markdown|mdown|mkdn?|mdx)$`)

// unseen are the files of the streams on the board that look like briefs and that statusgen passes over without a word: it takes them for
// notes, or for the second file of a brief of which it has read another. Each is held under its number.
func (b *Board) unseen(files, about map[string]string) (gaps []tree.Gap) {
	streams := map[string]bool{}
	for _, s := range b.tree.Streams {
		streams[s.Name] = true
		for _, br := range s.Briefs {
			if b.tree.ByID[br.ID] == br {
				about[br.Path] = br.Path
			}
		}
	}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		parts := strings.Split(p, "/")
		if len(parts) < 4 || !streams[parts[2]] || about[p] != "" || parts[3] == "records" {
			continue
		}
		m := likeBrief.FindStringSubmatch(parts[len(parts)-1])
		if m == nil {
			continue
		}
		old := parts[1] == "archive" || len(parts) == 5 && parts[3] == "done" // here only what stands beside an open brief matters
		if !old && len(parts) > 4 {
			b.Unnamed = append(b.Unnamed, p)
			continue
		}
		num := strings.ToLower(m[1])
		if len(strings.TrimRight(num, "abcdefghijklmnopqrstuvwxyz")) == 1 {
			num = "0" + num
		}
		id := fact.ID(parts[2] + "/" + num)
		if old && (len(parts) > 5 || b.tree.ByID[id] == nil || b.tree.ByID[id].Path == "") {
			continue
		}
		if !fact.BriefNum(num) {
			b.Unnamed = append(b.Unnamed, p)
			continue
		}
		why := b.whyLost(files, p, "")
		if idOf(p) != id {
			why = "its name must be brief-" + num + "-<words>.md"
		}
		to := b.lost[id]
		if br := b.tree.ByID[id]; br != nil {
			if to = br.Path; to == "" { // held already, as a row of the board without a file
				b.Unnamed = append(b.Unnamed, p)
				continue
			}
			b.unclear[to] = true
			why = secondFile + p
		} else if to == "" || !strings.HasSuffix(to, ".md") { // only its records were known
			b.lost[id], to = p, p
		} else {
			why = secondFile + p
		}
		about[p] = to
		gaps = append(gaps, tree.Gap{Path: p, Why: why, Blocks: true})
	}
	return gaps
}

// whyLost says why a brief file cannot be read, so that its owner sees what to do. why is what statusgen says.
func (b *Board) whyLost(files map[string]string, p, why string) string {
	switch files[p] {
	case submodule:
		return "it is a submodule"
	case link:
		return "it is a symbolic link"
	case directory:
		return "it is a directory"
	}
	text, err := b.tree.Read(p)
	switch {
	case err != nil:
		return cmp.Or(why, err.Error())
	case len(text) == 0:
		return "it is empty"
	case conflict.Match(text):
		return inConflict
	case bytes.HasPrefix(text, []byte("\xef\xbb\xbf")), bytes.HasPrefix(text, []byte("\xff\xfe")), bytes.HasPrefix(text, []byte("\xfe\xff")):
		return "it starts with a byte order mark; it must be plain UTF-8"
	case bytes.HasPrefix(text, []byte("---\r")) && !bytes.Contains(text, []byte("\n")):
		return "its lines end in CR alone"
	case why != "":
		return why
	case !bytes.HasPrefix(text, []byte("---")):
		return "it has no frontmatter"
	}
	return "its frontmatter names no schema, as in schema: brief-v2"
}

// conflict is what git leaves in a file that it could not merge.
var conflict = regexp.MustCompile(`(?ms)^<{7} .*^={7}\r?$.*^>{7} `)

// unsure is a brief that can be read, and still nobody can say which text counts: another file has its number too, or both sides of a
// merge are in it. Its records may be about the other one, so it does not count as done either.
func (b *Board) unsure(id fact.ID) bool {
	br := b.tree.ByID[id]
	return br != nil && b.unclear[br.Path]
}

// torn finds the briefs that can be read although a merge was left unfinished in them.
func (b *Board) torn(ctx context.Context, dir string, about map[string]string) (gaps []tree.Gap, err error) {
	out, err := git(ctx, dir, "grep", "-l", "-z", "-E", "^<{7} ", b.Commit, "--", "docs/streams", "docs/archive")
	var none *exec.ExitError
	if errors.As(err, &none) && none.ExitCode() == 1 {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, p := range strings.Split(out, "\x00") {
		p = strings.TrimPrefix(p, b.Commit+":")
		if about[p] != p || b.lost[idOf(p)] == p {
			continue
		}
		if text, err := b.tree.Read(p); err == nil && conflict.Match(text) {
			b.unclear[p] = true
			gaps = append(gaps, tree.Gap{Path: p, Why: inConflict, Blocks: true})
		}
	}
	return gaps, nil
}

const (
	inConflict = "it holds an unresolved merge conflict"
	secondFile = "there is a second file with its number, "
)

// Job mirrors control.NewJob.
type Job struct {
	Key       string      `json:"key"`
	Title     string      `json:"title"`
	BriefPath string      `json:"brief_path"`
	Brief     string      `json:"brief"`
	Checks    []api.Check `json:"checks"`
	Gate      string      `json:"gate"`
	Depends   []string    `json:"depends"`
	Done      string      `json:"done,omitempty"`   // commit that delivered it
	Built     bool        `json:"built,omitempty"`  // landed, not verified: only its checks are owed
	Hold      string      `json:"hold,omitempty"`   // why it waits for the owner
	Waits     bool        `json:"waits,omitempty"`  // not startable yet, only because of other briefs
	Unread    bool        `json:"unread,omitempty"` // its file cannot be read: nothing here is what the brief says, and Hold tells why
}

// Jobs turns the briefs into fleet jobs. mine are the briefs whose work the fleet has landed itself: they count as done before main says
// so. A withdrawn brief gets no job, and nothing that depends on it runs, also when the fleet landed it before. The same goes for a brief
// that cannot be read, since it may be withdrawn; it gets a job that is held.
//
// The fleet lets a job start once every key in Depends is done. A dependency that statusgen counts as satisfied although it is not
// verified, for example because only a signature is missing, is therefore left out. A brief that has only landed is marked built: it is
// not built again, its checks run on main, and its dependants wait for that.
func (b *Board) Jobs(mine ...string) []Job {
	out := []Job{}
	mine = slices.DeleteFunc(slices.Clone(mine), func(id string) bool {
		br := b.tree.ByID[fact.ID(id)]
		return br != nil && (br.State.Status == fact.Withdrawn || b.unsure(br.ID)) || b.lost[fact.ID(id)] != ""
	})
	seen := map[fact.ID]bool{}
	for _, d := range b.board.Decisions {
		br := b.tree.ByID[d.ID]
		if seen[d.ID] { // two files with one number: one job, which is held
			continue
		}
		seen[d.ID] = true
		if br.State.Status == fact.Withdrawn || br.Placeholder {
			continue
		}
		out = append(out, b.job(d, br, mine))
	}
	for _, id := range slices.Sorted(maps.Keys(b.lost)) {
		at := b.lost[id]
		text, _ := b.tree.Read(at)
		out = append(out, Job{Key: string(id), Title: string(id), BriefPath: at, Brief: cmp.Or(clean(string(text)), string(id)), Checks: []api.Check{}, Gate: "human", Depends: []string{},
			Hold: at + " cannot be read: " + first(b.unread[at], 300), Unread: true})
	}
	circles(out)
	return out
}

// circles holds the briefs that wait for themselves by way of others: none of them could ever start, and "waits" would not say so.
func circles(jobs []Job) {
	waits := map[string]*Job{}
	for i := range jobs {
		if j := &jobs[i]; j.Waits && j.Hold == "" {
			waits[j.Key] = j
		}
	}
	const open, over = 1, 2
	state := map[string]int{}
	var way []string
	var walk func(key string)
	walk = func(key string) {
		j := waits[key]
		if j == nil || state[key] == over {
			return
		}
		if state[key] == open {
			ring := way[slices.Index(way, key):]
			for _, k := range ring {
				waits[k].Hold, waits[k].Waits = "it waits for itself: "+strings.Join(append(slices.Clone(ring), key), " -> "), false
			}
			return
		}
		state[key] = open
		way = append(way, key)
		for _, d := range j.Depends {
			walk(d)
		}
		way = way[:len(way)-1]
		state[key] = over
	}
	for i := range jobs {
		walk(jobs[i].Key)
	}
}

// mayHold: d, read as a folder, may have something of the risk path p in it, or lies in p itself. Nothing in a name says whether it is a folder.
func mayHold(d, p string) bool {
	split := func(s string) []string { return strings.Split(strings.Trim(strings.ToLower(s), "/"), "/") }
	ds, ps := split(d), split(p)
	for i := range min(len(ds), len(ps)) {
		if ok, err := path.Match(ds[i], ps[i]); !ok && err == nil && !strings.ContainsAny(ps[i], "*?[") {
			return false
		}
	}
	return true
}

// risky: the brief may touch a risk path of this repository. A folder or pattern counts when a risk path may lie in it, and any name may be
// that of a folder.
func (b *Board) risky(br *tree.Brief, text string) bool {
	declared, err := files(text)
	if err != nil || slices.ContainsFunc(b.tree.Gaps, func(g tree.Gap) bool { return g.Path == topology }) {
		return true
	}
	repo := b.tree.Repo
	if br.Stream != nil {
		repo = cmp.Or(br.Stream.Repo, repo)
	}
	all := [][]string{riskpath.Base()}
	for slug, l := range b.tree.RiskPaths {
		if strings.EqualFold(slug, repo) {
			all = append(all, l)
		}
	}
	if b.tree.Config != nil {
		all = append(all, b.tree.Config.RiskPaths)
	}
	fixed := func(p string) string { // what stands before the first wildcard
		if i := strings.IndexAny(p, "*?["); i >= 0 {
			p = p[:i]
		}
		return strings.TrimPrefix(p, "/")
	}
	return slices.ContainsFunc(declared, func(d string) bool {
		if b.tree.RiskPath(repo, d) != "" {
			return true
		}
		wide := strings.HasSuffix(d, "/") || fixed(d) != strings.TrimPrefix(d, "/")
		return slices.ContainsFunc(riskpath.Union(all...), func(p string) bool {
			a, b := fixed(d), fixed(p)
			return wide && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a)) || mayHold(d, p)
		})
	})
}

func (b *Board) job(d *board.Decision, br *tree.Brief, mine []string) Job {
	j := Job{Key: string(br.ID), Title: br.Title, BriefPath: br.Path, Gate: "model", Depends: []string{}, Checks: []api.Check{}}
	var hold []string
	if br.Path == "" {
		hold, j.Unread = append(hold, "the board lists it but there is no brief file"), true
	} else if text, err := b.tree.Read(br.Path); err != nil {
		hold = append(hold, "its file cannot be read: "+err.Error())
	} else {
		j.Brief = clean(string(text))
	}
	if why := b.unread[br.Path]; why != "" {
		hold = append(hold, "a part of it cannot be read: "+first(why, 300))
		j.Unread = br.Meta == nil || len(br.Checks) == 0
	}
	j.Unread = j.Unread || b.unsure(br.ID)
	if _, said, ok := strings.Cut(briefKey(br.Name), "/"); ok && said != br.ID.Num() && strings.TrimLeft(said, "0") == strings.TrimLeft(br.ID.Num(), "0") {
		hold = append(hold, "its file says number "+br.ID.Num()+" and its text "+said+", so what depends on "+said+" does not find it")
	}
	if br.BlockedBy != "" {
		hold = append(hold, "blocked by "+first(br.BlockedBy, 200))
	}
	if j.Brief == "" {
		j.Brief = br.Title
	}
	seen := map[string]bool{}
	for i, c := range br.Checks {
		if c.ID == "" || seen[c.ID] { // both stay; the second gets its own id, so that its evidence cannot stand for the first
			hold = append(hold, fmt.Sprintf("two checks have the id %q", c.ID))
			c.ID = fmt.Sprintf("%s (check %d)", c.ID, i+1)
		}
		seen[c.ID] = true
		if br.Meta["checks"] == nil && c.Run != "" && c.Text != "" { // the older form: here statusgen leaves the words that no matcher covers
			c.Unmatched = append(slices.Clone(c.Unmatched), c.Text)
		}
		j.Checks = append(j.Checks, c)
	}
	if br.Gate != "model" || !br.RiskSet || gate.NeedsStrong(br) || Unread(j.Checks) != "" || b.risky(br, j.Brief) {
		j.Gate = "human" // unknown is not permission
	}

	status := br.State.Status
	done := func(id string) bool {
		o := b.tree.ByID[fact.ID(id)]
		return slices.Contains(mine, id) || o != nil && !b.unsure(o.ID) && (o.State.Status == fact.Verified || o.State.Status == fact.Done)
	}
	unmet := map[string]bool{}
	waits := false
	var after []string // also what is in no list of the brief, as a handover is
	for _, r := range d.Reasons {
		switch r.Code {
		case board.StreamCap, board.SerialUnknown, board.SpanCap, board.DriveCap, board.NotOpen, board.NoBrief, board.Environment:
			continue // a cap of the old queue, or said elsewhere
		case board.Depends, board.Gate, board.Handoff:
			if slices.Contains(mine, r.Ref) {
				continue
			}
			unmet[r.Ref] = true
			if at := b.lost[fact.ID(r.Ref)]; at != "" {
				r.Detail = at + " cannot be read"
			}
			o := b.tree.ByID[fact.ID(r.Ref)]
			if o != nil && r.State == fact.Fail && r.Owner != "human" && !done(r.Ref) && o.State.Status != fact.Withdrawn && !o.Archived {
				if !r.Advisory {
					waits = true
					after = append(after, r.Ref)
				}
				continue
			}
		}
		if !r.Advisory && (status != fact.Implemented || !edge(r.Code)) { // landed work waits for nothing any more
			hold = append(hold, say(r))
		}
	}
	for _, dep := range slices.Concat(br.Depends, edges(br.Gates), after) {
		if o := b.tree.ByID[fact.ID(dep)]; o != nil && (done(dep) || unmet[dep]) && !slices.Contains(j.Depends, dep) {
			j.Depends = append(j.Depends, dep)
		}
		if b.unsure(fact.ID(dep)) && status != fact.Implemented {
			hold = append(hold, "waits for "+dep+", of which it is not clear what it says")
		}
	}
	for _, h := range d.Holds {
		hold = append(hold, "a person must rule on this first: "+first(h.Why, 300))
	}
	if len(br.Bad) > 0 {
		hold = append(hold, "these fields cannot be read: "+strings.Join(br.Bad, ", "))
	}
	hold = append(hold, cannotStart(j.Checks)...)

	switch {
	case done(j.Key):
		j.Unread = false  // its text is needed no more
		j.Done = b.Commit // when who delivered it is not known, this is still true of this commit
		if s := br.State.Delivery; s != nil && !slices.Contains(mine, j.Key) && len(s.Commit) == 40 {
			j.Done = s.Commit
		}
		return j
	case status == fact.Implemented:
		j.Built = true
		for _, w := range b.board.Waiting {
			if w.ID == br.ID && (w.Bucket == board.HumanGate || w.Bucket == board.OnlyYou) {
				hold = append(hold, "it waits for a person under the old tools: "+w.Act.String())
			}
		}
	case status == fact.InProgress:
		hold = append([]string{"in progress under the old tools"}, hold...)
	case status != fact.Todo:
		hold = append([]string{"the board says it is " + string(status)}, hold...)
	default:
		j.Waits = waits
	}
	slices.Sort(hold[min(1, len(hold)):])
	j.Hold = strings.Join(slices.Compact(hold), "; ")
	return j
}

func edge(c board.Code) bool {
	return c == board.Depends || c == board.Gate || c == board.Handoff || c == board.Milestone || c == board.QueueBreached
}

func edges(l []fact.Edge) (out []string) {
	for _, e := range l {
		out = append(out, e.Ref)
	}
	return out
}

// say is a reason of statusgen's in words.
func say(r board.Reason) string {
	about := strings.TrimSpace(r.Ref + " " + r.Detail)
	switch r.Code {
	case board.StreamInactive:
		return "its stream is " + r.Detail
	case board.Finding:
		return "open finding " + r.Ref
	case board.HomedElsewhere:
		return "the work belongs in " + r.Ref
	case board.Delivered:
		return r.Ref + " already delivered it; only the board is behind"
	case board.Unproven:
		return "it may have landed already: " + r.Detail
	case board.NextDoor:
		return "it landed in another repository: " + about
	case board.Depends, board.Handoff:
		return "it depends on " + r.Ref + ": " + r.Detail
	case board.Gate, board.Milestone:
		return "it waits for " + r.Ref + ": " + r.Detail
	}
	return first(string(r.Code)+": "+about, 300)
}

func clean(s string) string { return strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "?") }

// summarize prints what could start now and what stops the rest.
func (b *Board) summarize(w io.Writer) {
	status := map[fact.Status]int{}
	var total, runs, free, approve, held, waiting int
	held = len(b.lost)
	for _, d := range b.board.Decisions {
		status[b.tree.ByID[d.ID].State.Status]++
	}
	for _, j := range b.Jobs() {
		total += len(j.Checks)
		runs += len(Runs(j.Checks))
		if b.lost[fact.ID(j.Key)] != "" {
			_, _ = fmt.Fprintln(w, "held:", j.Key+":", j.Hold)
			continue
		}
		switch {
		case b.tree.ByID[fact.ID(j.Key)].State.Status != fact.Todo:
		case j.Hold != "":
			held++
			_, _ = fmt.Fprintln(w, "held:", j.Key+":", j.Hold)
		case j.Waits:
			waiting++
		case j.Gate == "model":
			free++
			_, _ = fmt.Fprintln(w, "ready unattended:", j.Key)
		default:
			approve++
		}
	}
	for _, n := range b.Notes {
		_, _ = fmt.Fprintln(w, "note:", n)
	}
	for _, p := range b.Unnamed {
		_, _ = fmt.Fprintln(w, "left out:", p, "looks like a brief, and is none by its name or place")
	}
	_, _ = fmt.Fprintf(w, "%d briefs: %v\n", len(b.board.Decisions)+len(b.lost), status)
	_, _ = fmt.Fprintf(w, "%d checks, of which a worker can run and judge %d\n", total, runs)
	_, _ = fmt.Fprintf(w, "todo: %d run and land unattended, %d run and then need the owner's approval, %d wait for other briefs, %d need the owner first\n", free, approve, waiting, held)
}
