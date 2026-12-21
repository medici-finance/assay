package priority

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/deskd/internal/adapter"
	"gopkg.in/yaml.v3"
)

type work struct {
	key, title, status, path, streamState, declared, gate, ruling string
	decision                                                      int
	depends, unblocks                                             []string
	partial                                                       map[int]bool
}
type board struct {
	repo     adapter.Repo
	snap     adapter.DeliverySnapshot
	files    map[string]string
	work     map[string]work
	failed   bool
	unlisted int
}

var simpleID = regexp.MustCompile(`^([a-z0-9][a-z0-9_-]*)/([0-9]+)$`)
var longID = regexp.MustCompile(`^(?:(?:[a-z0-9_-]+:)?[a-z0-9_-]+:)?([a-z0-9][a-z0-9_-]*):([0-9]+)$`)
var fileLink = regexp.MustCompile(`\]\((?:\./)?(brief-([0-9]+)-[A-Za-z0-9_.-]+\.md)\)`)
var partialNumber = regexp.MustCompile(`#([0-9]+)$`)

func short(ref string) string {
	ref = strings.ToLower(strings.TrimSpace(ref))
	if simpleID.MatchString(ref) {
		return ref
	}
	if m := longID.FindStringSubmatch(ref); m != nil {
		return m[1] + "/" + m[2]
	}
	return ""
}
func front(raw string, dst any) bool {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return false
	}
	fm, _, ok := strings.Cut(text[4:], "\n---")
	return ok && yaml.Unmarshal([]byte(fm), dst) == nil
}
func parseRow(text, key string) (work, bool) {
	var info struct{ Stream, Status, Repo string }
	stream, num, _ := strings.Cut(key, "/")
	if !front(text, &info) || info.Stream != stream {
		return work{}, false
	}
	if _, region, ok := strings.Cut(text, "<!-- statusgen:briefs:begin -->"); ok {
		before, _, closed := strings.Cut(region, "<!-- statusgen:briefs:end -->")
		if !closed {
			return work{}, false
		}
		text = before
	}
	var result work
	statusAt := -1
	hasTable := false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			statusAt = -1
			continue
		}
		fields := strings.Split(strings.ReplaceAll(strings.Trim(line, "|"), "\\|", " "), "|")
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		if len(fields) > 1 && fields[0] == "#" && strings.EqualFold(fields[1], "Brief") {
			statusAt = slices.Index(fields, "Status")
			hasTable = hasTable || statusAt >= 2
			continue
		}
		if fields[0] != num || statusAt < 2 || statusAt >= len(fields) {
			continue
		}
		if result.path != "" {
			return work{}, false
		}
		m := fileLink.FindStringSubmatch(fields[1])
		if m == nil || m[2] != num {
			return work{}, false
		}
		result = work{key: key, path: "docs/streams/" + stream + "/" + m[1], status: strings.ToLower(fields[statusAt]), streamState: info.Status}
	}
	if result.path == "" && hasTable && strings.Contains(text, "|") {
		return work{key: key, status: "unlisted"}, true
	}
	return result, result.path != ""
}
func parseWork(w work, text string) (work, bool) {
	var fm struct {
		Brief, Title, Gate, Ruling string
		Decision                   string `yaml:"decision-issue"`
		Depends, Unblocks          []string
		Delivery                   []struct{ In, Covers string }
	}
	if !front(text, &fm) || short(fm.Brief) != w.key {
		return work{}, false
	}
	w.declared, w.title, w.gate, w.ruling = fm.Brief, fm.Title, fm.Gate, fm.Ruling
	if fm.Decision != "" {
		n, err := strconv.Atoi(strings.TrimPrefix(fm.Decision, "#"))
		if err != nil || n < 1 {
			return work{}, false
		}
		w.decision = n
	}
	w.depends, w.unblocks = fm.Depends, fm.Unblocks
	w.partial = map[int]bool{}
	for _, d := range fm.Delivery {
		m := partialNumber.FindStringSubmatch(d.In)
		if m == nil {
			return work{}, false
		}
		n, _ := strconv.Atoi(m[1])
		if d.Covers != "full" {
			w.partial[n] = true
		}
	}
	return w, true
}

func (b *board) load(ctx context.Context, source adapter.DeliveryReader, ids []string) {
	if b.snap.Head == "" || len(ids) == 0 {
		return
	}
	read := func(paths []string) {
		slices.Sort(paths)
		paths = slices.Compact(paths)
		if len(paths) == 0 {
			return
		}
		if len(paths) > 96 {
			b.failed = true
			paths = paths[:96]
		}
		files, err := source.BoardFiles(ctx, b.repo, b.snap.Head, paths)
		if err != nil {
			b.failed = true
		}
		for _, path := range paths {
			b.files[path] = files[path]
			if files[path] == "" {
				b.failed = true
			}
		}
	}
	var paths []string
	for _, id := range ids {
		if !simpleID.MatchString(id) {
			continue
		}
		stream, _, _ := strings.Cut(id, "/")
		path := "docs/streams/" + stream + "/README.md"
		if _, ok := b.files[path]; !ok {
			paths = append(paths, path)
		}
	}
	read(paths)
	paths = nil
	var rows []work
	for _, id := range ids {
		if _, ok := b.work[id]; ok {
			continue
		}
		stream, _, _ := strings.Cut(id, "/")
		w, ok := parseRow(b.files["docs/streams/"+stream+"/README.md"], id)
		if !ok {
			b.failed = true
			continue
		}
		if w.status == "unlisted" {
			b.unlisted++
		}
		if !w.active() {
			b.work[id] = w
			continue
		}
		paths = append(paths, w.path)
		rows = append(rows, w)
	}
	read(paths)
	for _, w := range rows {
		record, ok := parseWork(w, b.files[w.path])
		if !ok {
			b.failed = true
			continue
		}
		b.work[w.key] = record
	}
}
func (w work) active() bool {
	switch w.status {
	case "todo", "in-progress", "blocked", "implemented", "verified":
		return w.streamState == "active"
	}
	return false
}
func (w work) holds(n int, markers []string) bool {
	if !w.active() || w.gate != "human" || w.ruling != "" {
		return false
	}
	if w.decision != 0 {
		return w.decision == n
	}
	for _, m := range markers {
		if m == w.declared || m == w.key {
			return true
		}
	}
	return false
}
func (b *board) link(w work) string {
	return fmt.Sprintf("https://github.com/%s/blob/%s/%s", b.repo.String(), b.snap.Head, w.path)
}
