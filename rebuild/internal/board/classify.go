package board

import (
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// Which pull requests that name a brief delivered it: not one that only wrote or revised the brief, recorded a run of
// it, changed documentation where code was asked for, or is declared to deliver a part.

func cleanPath(p string) string {
	if p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/")); p == "" {
		return ""
	}
	return path.Clean(p)
}

func inRepo(p string) bool {
	return p != "" && !strings.HasPrefix(p, "/") && p != ".." && !strings.HasPrefix(p, "../")
}

var numberedBriefRe = regexp.MustCompile(`^brief-[0-9]+-.+\.md$`)

// authoringPath is whether a file is a brief, a stream's board or a changelog fragment.
func authoringPath(p string) bool {
	p = cleanPath(p)
	dir, base := path.Split(p)
	if dir == "changelog/" {
		return strings.HasSuffix(base, ".md") && base != ".md" && !strings.EqualFold(base, "README.md")
	}
	stream, ok := strings.CutPrefix(dir, "docs/streams/")
	stream = strings.TrimSuffix(stream, "/")
	return ok && stream != "" && !strings.Contains(stream, "/") && (base == "README.md" || numberedBriefRe.MatchString(base))
}

func isFileOf(p, stream, num string) bool {
	dir, base := path.Split(cleanPath(p))
	slug, ok := strings.CutPrefix(base, "brief-"+num+"-")
	return strings.EqualFold(dir, "docs/streams/"+stream+"/") && ok && strings.HasSuffix(slug, ".md") && slug != ".md"
}

// revisionPath is whether a file may change along with one brief's own.
func revisionPath(p, stream, num string) bool {
	dir, base := path.Split(cleanPath(p))
	return authoringPath(p) && (isFileOf(p, stream, num) || dir == "changelog/" ||
		base == "README.md" && strings.EqualFold(dir, "docs/streams/"+stream+"/"))
}

func docPath(p string) bool {
	p = cleanPath(p)
	return inRepo(p) && p != "." && (strings.HasPrefix(p, "docs/") || strings.HasPrefix(p, "changelog/") || strings.HasSuffix(p, ".md"))
}

func everyFile(files []changedFile, is func(p string) bool) bool {
	return len(files) > 0 && !slices.ContainsFunc(files, func(f changedFile) bool { return !is(f.Name) || f.Was != "" && !is(f.Was) })
}

// boardOnly is whether a pull request changed nothing but boards, briefs, run records and STATUS.md.
func (p *deliveredPull) boardOnly() bool {
	return len(p.files) > 0 && len(p.was) == 0 && !slices.ContainsFunc(p.files, func(f string) bool {
		return strings.Contains(f, "\\") || path.Clean(f) != f ||
			f != statusFile && !isOutcomeRecord(f) && !isBoardFile(f, "README.md") && !isBoardFile(f, "brief-*.md")
	})
}

var deliverableRe = regexp.MustCompile(`/|\.[a-z0-9]{1,5}$`)

// asksForCode is whether a brief names a file to deliver that is not documentation.
func asksForCode(bf *BriefFile) bool {
	if slices.ContainsFunc(bf.DeclaredPaths, func(p string) bool { return !docPath(p) }) {
		return true
	}
	return slices.ContainsFunc(backtickRe.FindAllStringSubmatch(briefdoc.Section(bf.Body, "Deliverables", true), -1), func(m []string) bool {
		s := strings.TrimSpace(m[1])
		return s != "" && !strings.ContainsAny(s, " \t") && !strings.Contains(s, "://") && deliverableRe.MatchString(s) && !docPath(s)
	})
}

// partials are the pull requests briefs declare to deliver only a part of them, in one repository.
type partials struct {
	byBrief map[string]map[int]bool
	doubts  map[string]string // by the brief's own ID
}

func (p partials) has(n int, brief string) bool { return p.byBrief[canonicalKey(brief)][n] }

func (p partials) unread() (out []string) {
	for _, why := range p.doubts {
		out = append(out, why)
	}
	slices.Sort(out)
	return out
}

func (v *View) partials(repo string) partials {
	out := partials{map[string]map[int]bool{}, map[string]string{}}
	reg, regErr := v.aliases()
	for _, b := range v.foldBriefs() {
		if b.file == nil {
			continue
		}
		claimed := map[string]map[int]bool{"full": {}, "partial": {}}
		for _, c := range b.file.Delivery {
			covers := strings.TrimSpace(c.Covers)
			if claimed[covers] == nil {
				continue
			}
			n, here, why := claimedPull(c.In, repo, reg, regErr)
			if why == "" && here {
				claimed[covers][n] = true
			} else if why != "" && covers == "partial" && out.doubts[b.id] == "" {
				out.doubts[b.id] = claimDoubt(c.In, b.id, why)
			}
		}
		for n := range claimed["partial"] {
			if claimed["full"][n] {
				continue
			}
			key := canonicalKey(b.id)
			if out.byBrief[key] == nil {
				out.byBrief[key] = map[int]bool{}
			}
			out.byBrief[key][n] = true
		}
	}
	return out
}

func claimDoubt(in, brief, why string) string {
	return fmt.Sprintf("could-not-check the delivery: claim %q of %s: %s — %s derives unknown, not a witnessed implemented", in, brief, why, brief)
}

type fileList struct {
	files []changedFile
	err   error
}

// classifier judges the pull requests of one repository; each is read once.
type classifier struct {
	forge  pullForge
	shapes closingForge
	repo   string
	log    io.Writer
	mu     sync.Mutex
	lists  map[int]fileList
	bodies map[int]*deliveredPull
	parts  partials
	coded  map[string]bool // briefs that ask for code
}

func (c *classifier) notice(format string, a ...any) {
	fmt.Fprintf(c.log, "reconcile: NOTICE — "+format+"\n", a...)
}

func (c *classifier) known(n int) (l fileList, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, ok = c.lists[n]
	return l, ok
}

func (c *classifier) files(n int) fileList {
	l, ok := c.known(n)
	if !ok {
		l.files, l.err = c.forge.pullFiles(c.repo, n)
		c.mu.Lock()
		c.lists[n] = l
		c.mu.Unlock()
	}
	return l
}

// prefetch reads file lists six at a time.
func (c *classifier) prefetch(numbers []int) {
	slices.Sort(numbers)
	work := make(chan int)
	var done sync.WaitGroup
	for range min(6, len(numbers)) {
		done.Go(func() {
			for n := range work {
				c.files(n)
			}
		})
	}
	for _, n := range slices.Compact(numbers) {
		work <- n
	}
	close(work)
	done.Wait()
}

// notDelivery is whether a pull request that names a brief did something other than implement it.
func (c *classifier) notDelivery(n int, brief string) (bool, error) {
	l := c.files(n)
	if l.err != nil {
		return false, l.err
	}
	if stream, num, ok := briefKey(strings.TrimSpace(brief)); ok {
		added := func(f changedFile) bool { return lower(f.Status) == "added" && isFileOf(f.Name, stream, num) }
		if everyFile(l.files, authoringPath) && slices.ContainsFunc(l.files, added) {
			c.notice("PR #%d names %s but only AUTHORED it (it adds the brief's file and touches only stream board READMEs, brief files and changelog fragments), so it is not a witness that the brief is implemented", n, brief)
			return true, nil
		}
		if everyFile(l.files, func(p string) bool { return revisionPath(p, stream, num) }) &&
			slices.ContainsFunc(l.files, func(f changedFile) bool { return isFileOf(f.Name, stream, num) }) {
			c.notice("PR #%d names %s but only REVISED it (it changes only the brief's own file, its stream board README and changelog fragments), so it is not a witness that the brief is implemented", n, brief)
			return true, nil
		}
	}
	if only, err := c.recordsOnly(n, l.files); err != nil || only {
		if only {
			c.notice("PR #%d names %s but only changes Evidence or status bookkeeping, so it is not an implementation witness", n, brief)
		}
		return only, err
	}
	if c.coded[canonicalKey(brief)] && everyFile(l.files, docPath) {
		c.notice("PR #%d names %s, a brief whose deliverables include code, but changes only documentation (docs/, changelog/ and .md files), so it is not a witness that the brief is implemented", n, canonicalKey(brief))
		return true, nil
	}
	return false, nil
}

// recordsOnly reads the patches of a pull request whose files leave it open whether it only recorded a run.
func (c *classifier) recordsOnly(n int, files []changedFile) (bool, error) {
	listed := &deliveredPull{}
	for _, f := range files {
		listed.files = append(listed.files, f.Name)
		if f.Was != "" {
			listed.was = append(listed.was, f.Was)
		}
	}
	if !listed.boardOnly() || listed.recordsOnly() {
		return listed.boardOnly(), nil
	}
	p := c.bodies[n]
	if p == nil {
		p = &deliveredPull{}
		p.shape = c.shapes.readShape(c.repo, n, p)
		c.bodies[n] = p
	}
	if p.shape != nil {
		return false, p.shape
	}
	if len(p.files) == 0 {
		return false, fmt.Errorf("PR #%d shape has no changed files", n)
	}
	for _, f := range p.files {
		if !p.boardOnly() || !isBoardFile(f, "README.md") && !isBoardFile(f, "brief-*.md") {
			continue
		}
		if strings.TrimSpace(p.patches[f]) == "" {
			return false, fmt.Errorf("the forge reported no patch for %s, so its hunks cannot be shown to be Evidence-only", f)
		}
		if _, ok := p.heads[f]; !ok {
			return false, fmt.Errorf("%s was not read at the PR's head, so its hunks cannot be placed", f)
		}
		if _, err := patchEdits(p.patches[f]); err != nil {
			return false, fmt.Errorf("unreadable patch for %s: %w", f, err)
		}
	}
	return p.recordsOnly(), nil
}

func unreadDelivery(n int, brief string, err error) string {
	return fmt.Sprintf("could-not-check whether PR #%d implemented %s (%v) — %s derives unknown, not a witnessed implemented", n, brief, err, brief)
}

// admit keeps the pull requests that bear on a brief's state and adds those merged in other checkouts. What could not be
// read comes back twice: by brief, and as lines.
func (c *classifier) admit(v *View, onBoard bool, in *lifecycleInput) (doubts map[string]string, unread []string) {
	ids := map[string][]string{}
	for _, b := range in.briefs {
		ids[canonicalKey(b.id)] = append(ids[canonicalKey(b.id)], b.id)
	}
	if onBoard {
		c.parts, c.coded = v.partials(c.repo), map[string]bool{}
		for _, b := range in.briefs {
			if b.file != nil && asksForCode(b.file) {
				c.coded[canonicalKey(b.id)] = true
			}
		}
	}
	judged := func(p namingPull) bool {
		return p.state != pullClosed && ids[canonicalKey(p.brief)] != nil && !c.parts.has(p.number, p.brief)
	}
	var reads []int
	for _, p := range in.pulls {
		if judged(p) {
			reads = append(reads, p.number)
		}
	}
	c.prefetch(reads)
	doubts = map[string]string{}
	kept := slices.DeleteFunc(in.pulls, func(p namingPull) bool {
		if !judged(p) {
			return false
		}
		key := canonicalKey(p.brief)
		only, err := c.notDelivery(p.number, key)
		if err != nil {
			why := unreadDelivery(p.number, key, err)
			unread = append(unread, why)
			for _, id := range ids[key] {
				doubts[id] = why
			}
		}
		return only
	})
	c.markPartial(kept, c.parts)
	for id, why := range c.parts.doubts {
		if doubts[id] == "" {
			doubts[id] = why
		}
	}
	unread = append(unread, c.parts.unread()...)
	x := v.landedElsewhere(c.repo)
	for _, n := range x.notices {
		fmt.Fprintf(c.log, "reconcile: %s\n", n)
	}
	elsewhere := map[string][]namingPull{}
	var order []string
	for _, pr := range x.prs {
		for _, id := range pr.delivers {
			if ids[canonicalKey(id)] == nil {
				continue
			}
			addOnce(&order, pr.repo)
			elsewhere[pr.repo] = append(elsewhere[pr.repo], namingPull{brief: id, number: pr.number, state: pullMerged, merge: pr.sha, repo: pr.repo})
		}
	}
	for _, repo := range order {
		c.markPartial(elsewhere[repo], v.partials(repo))
		kept = append(kept, elsewhere[repo]...)
	}
	in.pulls = kept
	for _, m := range unread {
		fmt.Fprintf(c.log, "reconcile: %s\n", m)
	}
	return doubts, unread
}

func (c *classifier) markPartial(pulls []namingPull, parts partials) {
	for i := range pulls {
		p := &pulls[i]
		if p.state == pullMerged && parts.has(p.number, p.brief) {
			p.partial = true
			c.notice("%s names %s, but the brief's delivery: list declares it a partial delivery, so it is work in progress, not a witness that the brief is implemented", p.ref(), canonicalKey(p.brief))
		}
	}
}

// Backfill: a merged pull request that names the brief in its branch or text, for want of a trailer.

func namesBriefIn(text, stream, num string) bool {
	return strings.Contains(text, stream+"/"+num) || strings.Contains(text, stream+"-"+num)
}

func mentioning(pulls []listedPull, stream, num string) (out []listedPull) {
	for _, p := range pulls {
		if p.landed() && (namesBriefIn(p.Head.Ref, stream, num) || namesBriefIn(p.Body, stream, num)) {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(a, b listedPull) int { return b.Number - a.Number })
	return out
}

// aboutOther is whether the trailers of a pull request that mentions a brief say it is about something else.
func aboutOther(body, brief string) bool {
	trailers, briefs := workref.ScanTrailers(body), []string(nil)
	for _, t := range trailers {
		if t.Kind == workref.TrailerBrief {
			briefs = append(briefs, canonicalKey(strings.TrimRight(t.Value, ".,;:")))
		}
	}
	if len(briefs) == 0 {
		return slices.ContainsFunc(trailers, func(t workref.Trailer) bool {
			return t.Kind == workref.TrailerIssue || t.Kind == workref.TrailerAuthors
		})
	}
	return !slices.Contains(briefs, canonicalKey(brief))
}

// mentioned is the newest merged pull request that mentions a brief and is not about something else, or nil.
func (c *classifier) mentioned(pulls []listedPull, stream, num string) (*listedPull, error) {
	id := stream + "/" + num
	for _, p := range mentioning(pulls, stream, num) {
		only := c.parts.has(p.Number, id)
		if only {
			c.notice("PR #%d matches %s, but the brief's delivery: list declares it a partial delivery, so it is not a witness that the brief is implemented", p.Number, canonicalKey(id))
		} else {
			var err error
			if only, err = c.notDelivery(p.Number, id); err != nil {
				return nil, errors.New(unreadDelivery(p.Number, id, err))
			}
		}
		if !only && !aboutOther(p.Body, id) {
			return &p, nil
		}
	}
	return nil, nil
}

// prefetchMentioned reads what mentioned will need, one wave of file lists after the other.
func (c *classifier) prefetchMentioned(pulls []listedPull, briefs [][2]string) {
	type walk struct {
		id   string
		left []listedPull
	}
	var walks []*walk
	for _, b := range briefs {
		walks = append(walks, &walk{b[0] + "/" + b[1], mentioning(pulls, b[0], b[1])})
	}
	for {
		var wave []int
		for _, w := range walks {
			for len(w.left) > 0 {
				p := w.left[0]
				if c.parts.has(p.Number, w.id) {
					w.left = w.left[1:]
					continue
				}
				if _, read := c.known(p.Number); !read {
					wave = append(wave, p.Number)
					break
				}
				if only, err := c.notDelivery(p.Number, w.id); err != nil || !only && !aboutOther(p.Body, w.id) {
					w.left = nil
					break
				}
				w.left = w.left[1:]
			}
		}
		if len(wave) == 0 {
			return
		}
		c.prefetch(wave)
	}
}

func (v *View) newClassifier(forge pullForge, repo, token string, log io.Writer) *classifier {
	return &classifier{forge: forge, shapes: v.newCloser(token).forge, repo: repo, log: log, lists: map[int]fileList{}, bodies: map[int]*deliveredPull{}}
}
