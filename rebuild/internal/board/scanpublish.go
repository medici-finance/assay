package board

import (
	"bufio"
	"cmp"
	"encoding"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/issueflow"
)

// A scan may also publish what a role judged about an issue: the latest line of its private log becomes a file beside
// the placeholder. In a public repository only a judgment without a word of free text leaves the log.

func (v *View) finishScan(o ScanOptions, partial bool) int {
	if err := v.publishJudgments(o); err != nil {
		emitNotices([]string{"scan-issues: handoffs: " + err.Error()})
		return 2
	}
	if partial {
		return 2
	}
	return 0
}

const slugRefPart = `[A-Za-z0-9_.-]{1,64}`

var (
	typedRefRe = regexp.MustCompile(`^(?:[a-z0-9][a-z0-9-]*/[0-9]{2,4}|(?:[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+)?#[1-9][0-9]*|F-[A-Za-z0-9][A-Za-z0-9-]*)$`)
	itemRefRe  = regexp.MustCompile(`^` + slugRefPart + `/` + slugRefPart + `#[1-9][0-9]{0,8}$`)
	heirRefRe  = regexp.MustCompile(`^((` + slugRefPart + `/` + slugRefPart + `)?#[1-9][0-9]{0,8}|[a-z0-9][a-z0-9-]{0,39}/[0-9]{1,4})$`)
	repoRefRe  = regexp.MustCompile(`^` + slugRefPart + `/` + slugRefPart + `$`)
	roleRefRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	opaqueRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$`)
	versionRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,31}$`)

	verdicts    = []issueflow.Disposition{"unresolved", issueflow.NeedsScoping, issueflow.Repair, issueflow.External, issueflow.Duplicate}
	outsideRole = []string{"", "human", "operator", "brief-author", "verifier"}
)

// publicFields is every field of a judgment that notPublic looks at, with its shape. A field that is not here, or has
// another shape, keeps judgments private until somebody adds a rule for it.
var publicFields = map[string]string{
	"schema": "string", "item": "string", "opened": "string", "revision": "int", "deciding_role": "string",
	"disposition": "string", "delivered": "bool", "route": "string", "successor": "string", "author_tier": "string",
	"external_role": "string", "required_action": "string", "wake_condition": "string", "evidence": "string",
	"verification.schema": "string", "verification.disposition": "string", "verification.deciding_role": "string",
	"verification.successor": "string", "verification.external_role": "string", "verification.required_action": "string",
	"verification.observed_at": "time", "verification.fresh_until": "time",
	"verification.source.repo": "string", "verification.source.brief": "string", "verification.source.source_version": "string",
	"verification.source.source_revision": "string", "verification.source.receipt_id": "string",
	"verification.source.case_id": "string", "verification.source.rows": "[]int", "verification.source.blocker_ref": "string",
}

var uncovered = sync.OnceValue(func() []string {
	t := reflect.TypeFor[issueflow.IntakeHandoff]()
	if shapeOf(t) == "marshaler" {
		return []string{"the record itself (shape marshaler)"}
	}
	return uncoveredIn(t, "", publicFields)
})

func uncoveredIn(t reflect.Type, prefix string, known map[string]string) (out []string) {
	for i := range t.NumField() {
		f := t.Field(i)
		inner, tag := f.Type, f.Tag.Get("json")
		if inner.Kind() == reflect.Pointer {
			inner = inner.Elem()
		}
		if tag == "-" || !f.IsExported() && !(f.Anonymous && inner.Kind() == reflect.Struct) {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		shape := shapeOf(inner)
		under := prefix
		if !f.Anonymous || name != "" || shape != "struct" {
			under += cmp.Or(name, f.Name)
		}
		if shape == "struct" {
			if under != prefix {
				under += "."
			}
			out = append(out, uncoveredIn(inner, under, known)...)
		} else if want, ok := known[under]; !ok {
			out = append(out, under)
		} else if shape != want {
			out = append(out, fmt.Sprintf("%s (shape %s, listed as %s)", under, shape, want))
		}
	}
	return out
}

func shapeOf(t reflect.Type) string {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	asPointer := reflect.PointerTo(t)
	switch {
	case t == reflect.TypeFor[time.Time]():
		return "time"
	case asPointer.Implements(reflect.TypeFor[json.Marshaler]()), asPointer.Implements(reflect.TypeFor[encoding.TextMarshaler]()):
		return "marshaler"
	}
	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		return "[]" + shapeOf(t.Elem())
	case reflect.Map:
		return "map[" + shapeOf(t.Key()) + "]" + shapeOf(t.Elem())
	}
	return t.Kind().String()
}

// notPublic names the first field of a judgment that could carry free text.
func notPublic(h issueflow.IntakeHandoff) string {
	type check struct {
		field string
		ok    bool
	}
	heir := func(s string) bool { return s == "" || heirRefRe.MatchString(s) }
	first := func(checks ...check) string {
		if i := slices.IndexFunc(checks, func(c check) bool { return !c.ok }); i >= 0 {
			return checks[i].field + " is not a closed shape"
		}
		return ""
	}
	if u := uncovered(); len(u) > 0 {
		return u[0] + " is not covered by the public allowlist"
	}
	if _, err := time.Parse(time.RFC3339, h.Opened); err != nil {
		return "opened is not a closed shape"
	}
	switch {
	case !typedRefRe.MatchString(h.Evidence) || len(h.Evidence) > 96:
		return "evidence is not a typed reference"
	case h.RequiredAction != "":
		return "required_action is free text"
	case h.WakeCondition != "":
		return "wake_condition is free text"
	}
	if why := first(check{"schema", h.Schema == issueflow.Schema}, check{"item", itemRefRe.MatchString(h.Item)},
		check{"deciding_role", roleRefRe.MatchString(h.DecidingRole)}, check{"disposition", in(h.Disposition, verdicts...)},
		check{"route", in(h.Route, "", "authoring", "repair", "qualification", "duplicate", "external")},
		check{"successor", heir(h.Successor)}, check{"author_tier", in(h.AuthorTier, "", "any", "strong")},
		check{"external_role", in(h.ExternalRole, outsideRole...)}); why != "" || h.Verification == nil {
		return why
	}
	r := *h.Verification
	if r.RequiredAction != "" {
		return "verification.required_action is free text"
	}
	from := r.Source
	why := first(check{"schema", r.Schema == issueflow.VerificationSchema}, check{"source.repo", repoRefRe.MatchString(from.Repo)},
		check{"source.brief", heirRefRe.MatchString(from.Brief)}, check{"source.source_version", versionRe.MatchString(from.SourceVersion)},
		check{"source.source_revision", opaqueRe.MatchString(from.SourceRevision)}, check{"source.receipt_id", opaqueRe.MatchString(from.ReceiptID)},
		check{"source.case_id", opaqueRe.MatchString(from.CaseID)}, check{"source.blocker_ref", heirRefRe.MatchString(from.BlockerRef)},
		check{"source.rows", len(from.Rows) <= 64}, check{"disposition", in(r.Disposition, verdicts...)},
		check{"deciding_role", roleRefRe.MatchString(r.DecidingRole)}, check{"successor", heir(r.Successor)},
		check{"external_role", in(r.ExternalRole, outsideRole...)})
	if why != "" {
		why = "verification." + why
	}
	return why
}

// rosterHost is the forge host the reviewer role lives on, or "" when the roster does not settle one.
func (c *Config) rosterHost() string {
	slug := lower(c.RoleBots["reviewer"])
	ident, ok := c.BotIdents[slug]
	switch {
	case slug == "" || !ok || ident.Forge == "github":
		return "github.com"
	case ident.Forge != "gitlab":
		return ""
	}
	base := strings.TrimSpace(os.Getenv("GITLAB_API_BASE"))
	if base == "" {
		return "gitlab.com"
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Port() != "" || u.User != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// shownRemote is a remote address with nothing in it that could be a secret.
func shownRemote(raw string) string {
	const unread = "an address in a form this check does not read"
	raw = strings.TrimSpace(raw)
	var shown string
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return unread
		}
		shown = u.Scheme + "://" + u.Host + u.EscapedPath()
	} else {
		host, path, ok := strings.Cut(raw, ":")
		if !ok || strings.ContainsAny(host, `/\`) {
			return "a local path"
		}
		shown = host[strings.LastIndex(host, "@")+1:] + ":" + path
	}
	if strings.ContainsAny(shown, "@?#%") {
		return unread
	}
	return fmt.Sprintf("%q", shown)
}

// targetPublic is whether what is written here may be read by anybody, taken to be so unless the roster calls the
// target private and origin pushes there alone. fix says how to settle a doubt.
func (v *View) targetPublic(target string) (public bool, fix string) {
	target = strings.TrimSpace(target)
	if policy, ok := v.cfg.Repos[target]; !ok || !strings.HasSuffix(policy, ":private") {
		return true, ""
	}
	out, err := v.git.run("remote", "get-url", "--push", "--all", "origin")
	to, host := strings.Fields(out), v.cfg.rosterHost()
	if err == nil && len(to) == 1 {
		if repo := repoOn(to[0], host); host != "" && repoSlugRe.MatchString(repo) && strings.EqualFold(repo, target) {
			return false, ""
		}
	}
	if host == "" {
		return true, "; the roster's forge host could not be read"
	}
	read, command := fmt.Sprintf("%d addresses", len(to)), "git config --replace-all remote.origin.pushurl"
	if err != nil {
		read, command = "no origin remote", "git remote add origin"
	} else if len(to) == 1 {
		read = shownRemote(to[0])
	}
	return true, fmt.Sprintf("; the origin push address was read as %s, expected %s on %s; to correct it, run in that checkout: %s https://%s/%s.git", read, target, host, command, host, target)
}

// readJudgments is the log's lines by item, and what is wrong with the rest; absent when there is no log.
func readJudgments(path string) (byItem map[string][]issueflow.IntakeHandoff, bad []string, absent bool, err error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil, true, nil
	}
	if err != nil {
		return nil, nil, false, err
	}
	defer f.Close()
	byItem = map[string][]issueflow.IntakeHandoff{}
	lines := bufio.NewScanner(f)
	lines.Buffer(make([]byte, 1<<16), 1<<20)
	for n := 1; lines.Scan(); n++ {
		text := strings.TrimSpace(lines.Text())
		if text == "" {
			continue
		}
		h, err := issueflow.Decode([]byte(text))
		if err != nil {
			bad = append(bad, fmt.Sprintf("judgment log line %d does not decode strictly", n))
			continue
		}
		if _, err := time.Parse(time.RFC3339, h.Opened); err != nil {
			bad = append(bad, fmt.Sprintf("judgment log line %d has no RFC 3339 event time", n))
			continue
		}
		byItem[strings.ToLower(h.Item)] = append(byItem[strings.ToLower(h.Item)], h)
	}
	return byItem, bad, false, lines.Err()
}

func openedAt(h issueflow.IntakeHandoff) time.Time {
	t, _ := time.Parse(time.RFC3339, h.Opened)
	return t
}

func (v *View) publishJudgments(o ScanOptions) error {
	if o.Judgments == "" {
		return nil
	}
	byItem, notices, absent, err := readJudgments(o.Judgments)
	if err != nil {
		return fmt.Errorf("cannot read the judgment log: %w", err)
	}
	if absent {
		fmt.Println("scan-issues: handoffs: no judgment log recorded — nothing to publish")
		return nil
	}
	for i := range notices {
		notices[i] = "scan-issues: handoff unpublished — " + notices[i]
	}
	public, fix := v.targetPublic(o.Target)
	published, same := 0, 0
	delete(v.dirs, v.path(scanDir)) // the scan may have written there since it was read
	for _, path := range v.placeholderFiles(v.path(scanDir)) {
		p, err := v.readPlaceholder(path)
		if err != nil || p == nil || p.Status == "done" {
			continue
		}
		item := issueKey(p.Repo, p.Issue)
		all := byItem[strings.ToLower(item)]
		if len(all) == 0 {
			continue
		}
		latest := all[0]
		for _, h := range all[1:] {
			if d := openedAt(h).Compare(openedAt(latest)); d > 0 || d == 0 && h.Revision > latest.Revision {
				latest = h
			}
		}
		why := ""
		if public {
			if why = notPublic(latest); why != "" {
				why += "; the text stays local in a public repository" + fix
			}
		}
		done := false
		if why == "" {
			done, why = v.publish(p, latest, o.DryRun)
		}
		switch {
		case why != "":
			notices = append(notices, fmt.Sprintf("scan-issues: handoff unpublished — %s: %s", item, why))
		case done:
			published++
			fmt.Printf("%s %s  (%s, revision %d)\n", map[bool]string{false: "published", true: "would publish"}[o.DryRun], p.companion(), item, latest.Revision)
		default:
			same++
		}
	}
	emitNotices(notices)
	fmt.Printf("scan-issues: handoffs: %d published, %d unchanged, %d unpublished\n", published, same, len(notices))
	return nil
}

func (p *Placeholder) companion() string { return p.num() + ".handoff.json" }

// publish writes one judgment beside its placeholder; it does not when the same is there, or a later one.
func (v *View) publish(p *Placeholder, h issueflow.IntakeHandoff, dry bool) (done bool, why string) {
	dir, name := filepath.Dir(p.Path), p.companion()
	read := func(in string) (issueflow.IntakeHandoff, bool) {
		raw, err := readBeside(in, name)
		if err != nil {
			return issueflow.IntakeHandoff{}, false
		}
		was, err := issueflow.Decode(raw)
		_, badTime := time.Parse(time.RFC3339, was.Opened)
		return was, err == nil && badTime == nil
	}
	switch p.Handoff {
	case name:
		if was, ok := read(dir); ok {
			switch order := openedAt(was).Compare(openedAt(h)); {
			case order > 0:
				return false, "the published judgment is for a later event than the log's latest"
			case order == 0 && was.Revision > h.Revision:
				return false, "the published judgment is a later revision than the log's"
			case reflect.DeepEqual(was, h) && p.HandoffOpened == h.Opened:
				return false, ""
			}
		}
	case "":
		for _, in := range []string{dir, filepath.Join(dir, archiveName)} {
			if was, ok := read(in); ok && !openedAt(was).Before(openedAt(h)) {
				return false, "a reactivation already spent this event's judgment; record one for the new event"
			}
		}
	default:
		return false, "the placeholder already points at another companion and is not replaced"
	}
	if dry {
		return true, ""
	}
	raw, err := json.Marshal(h)
	if err != nil {
		return false, "the judgment could not be encoded"
	}
	body, err := os.ReadFile(p.Path)
	if err != nil {
		return false, "the placeholder could not be read"
	}
	next := editFront(string(body), func(line, _, key string) []string {
		if in(key, "handoff", "handoff-opened") {
			return nil
		}
		return []string{line}
	}, func() []string { return []string{"handoff: " + name, `handoff-opened: "` + h.Opened + `"`} })
	if next != string(body) {
		if err := os.WriteFile(p.Path, []byte(next), 0o644); err != nil {
			return false, "the placeholder could not be written"
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false, "the stream directory could not be opened"
	}
	defer root.Close()
	if err := root.WriteFile(name, append(raw, '\n'), 0o644); err != nil {
		return false, "the companion could not be written"
	}
	return true, ""
}
