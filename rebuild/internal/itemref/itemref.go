// Package itemref reads how people name an issue, a change or one comment, on either forge.
package itemref

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// Ref names an item. Repo and Kind are empty when the reference left them out.
type Ref struct {
	Repo   string
	Number int
	Kind   kit.TargetKind
}

func (r Ref) String() string { return fmt.Sprintf("%s%s%d", r.Repo, sigil(r.Kind), r.Number) }

func sigil(kind kit.TargetKind) string {
	if kind == kit.TargetChange {
		return "!"
	}
	return "#"
}

// Forms tells which spellings Parse takes.
const Forms = "the accepted forms are `!N` / `owner/repo!N` (a merge request or pull request), " +
	"`N`, `#N` / `owner/repo#N` (kind unstated — the forge resolves it, and refuses where a " +
	"project carries both an issue and a merge request at that number), or the object's web " +
	"URL (`…/issues/N`, `…/pull/N`, `…/-/merge_requests/N`). Where the number alone is " +
	"ambiguous, state the kind — `!N` for a change, or the verb's `--kind issue` flag"

var (
	short      = regexp.MustCompile(`^(?:([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+))?([#!]?)([0-9]+)$`)
	webURL     = regexp.MustCompile(`^(https?)://([^/]+)/(.+?)/(-/)?(issues|pull|pulls|merge_requests)/([0-9]+)/?$`)
	urlHost    = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?(:[0-9]{1,5})?$`)
	urlSegment = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	gitHubNote = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)/(issues|pull)/(\d+)#issuecomment-(\d+)$`)
	gitLabNote = regexp.MustCompile(`^note_([0-9]+)$`)
)

// Parse reads a whole reference: a number, a number with a repository, or a web URL.
func Parse(s string) (Ref, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Ref{}, kit.Refused("refused: an empty item reference names nothing — " + Forms)
	}
	if m := webURL.FindStringSubmatch(s); m != nil {
		return fromURL(s, m)
	}
	m := short.FindStringSubmatch(s)
	if m == nil {
		return Ref{}, kit.Refusedf("refused: cannot read %s as an item reference — %s", kit.StripControl(s), Forms)
	}
	r := Ref{Repo: m[1]}
	if m[2] == "!" {
		r.Kind = kit.TargetChange
	}
	var err error
	r.Number, err = number(s, m[3])
	if err != nil {
		return Ref{}, err
	}
	return r, nil
}

func fromURL(s string, m []string) (Ref, error) {
	if !urlHost.MatchString(m[2]) {
		return Ref{}, kit.Refused("refused: an item web URL's host must be a plain host name " +
			"(letters, digits, dots and hyphens, optionally :port); this one is not, and the value is not " +
			"repeated here — " + Forms)
	}
	segments := strings.Split(strings.Trim(m[3], "/"), "/")
	for _, seg := range segments {
		if !urlSegment.MatchString(seg) {
			return Ref{}, kit.Refused("refused: an item web URL's project path may hold only letters, " +
				"digits, `_`, `.` and `-` in each segment; this one does not, and the value is not repeated " +
				"here — " + Forms)
		}
	}
	n, err := number(s, m[6])
	if err != nil {
		return Ref{}, err
	}
	kind := kit.TargetChange
	if m[5] == "issues" {
		kind = kit.TargetIssue
	}
	if len(segments) != 2 {
		return Ref{}, kit.Refusedf("refused: cannot read an owner/repo coordinate out of %s — its project path is %q, which is "+
			"not the two segments a repository coordinate carries. Address it as owner/repo%s%d, or as "+
			"a bare %s%d against the repository the verb was given.",
			kit.StripControl(s), kit.StripControl(m[3]), sigil(kind), n, sigil(kind), n)
	}
	return Ref{Repo: strings.Join(segments, "/"), Number: n, Kind: kind}, nil
}

func number(ref, digits string) (int, error) {
	n, err := strconv.Atoi(digits)
	if err != nil || n <= 0 || digits[0] == '0' {
		return 0, kit.Refusedf("refused: %s names item number %q, which is not a positive number", kit.StripControl(ref), digits)
	}
	return n, nil
}

// ResolveKind joins the kind that ref states with the one a flag states. what names the reference in the refusal.
func ResolveKind(what string, ref Ref, flag kit.TargetKind) (kit.TargetKind, error) {
	switch {
	case ref.Kind == "":
		return flag, nil
	case flag == "" || flag == ref.Kind:
		return ref.Kind, nil
	}
	return "", kit.Refusedf("refused: %s names %s, which states kind %q, but the kind flag states %q. The reference and the "+
		"flag disagree about which object is meant; this is not resolved in favour of either.",
		kit.StripControl(what), kit.StripControl(ref.String()), string(ref.Kind), string(flag))
}

// Comment is what the permalink of one comment names.
type Comment struct {
	Forge kit.ForgeKind
	Host  string
	Item  Ref
	ID    int64
}

const CommentForms = "GitHub https://github.com/<owner>/<repo>/issues|pull/<N>#issuecomment-<id>, or GitLab " +
	"https://<host>/<group>/<project>/-/issues|merge_requests/<N>#note_<id>"

// IsGitHubComment reports the shape of a GitHub permalink.
func IsGitHubComment(s string) bool { return gitHubNote.MatchString(strings.TrimSpace(s)) }

// ParseComment reads a permalink. A link to a whole thread is refused.
func ParseComment(s string) (Comment, error) {
	s = strings.TrimSpace(s)
	c := Comment{Forge: kit.ForgeGitHub, Host: "github.com"}
	id, err := "", error(nil)
	if m := gitHubNote.FindStringSubmatch(s); m != nil {
		c.Item, id = Ref{Repo: m[1], Kind: kit.TargetChange}, m[4]
		if m[2] == "issues" {
			c.Item.Kind = kit.TargetIssue
		}
		c.Item.Number, err = number(s, m[3])
	} else {
		c.Forge = kit.ForgeGitLab
		c.Host, c.Item, id, err = parseNote(s)
	}
	if err != nil {
		return Comment{}, err
	}
	if c.ID, err = strconv.ParseInt(id, 10, 64); err != nil || c.ID <= 0 {
		return Comment{}, kit.Refusedf("refused: %s names an invalid comment id", kit.StripControl(s))
	}
	return c, nil
}

func parseNote(s string) (host string, item Ref, id string, err error) {
	refuse := func(why string) error {
		return kit.Refusedf("refused: %s is not a comment link this desk accepts — %s. The accepted forms are %s",
			kit.StripControl(s), why, CommentForms)
	}
	base, anchor, _ := strings.Cut(s, "#")
	if anchor == "" {
		return "", Ref{}, "", kit.Refusedf("refused: %s has no comment anchor, so it names a whole thread — a thread is written by whoever "+
			"shows up and is not an authorization. Link the one comment: %s", kit.StripControl(s), CommentForms)
	}
	note, m := gitLabNote.FindStringSubmatch(anchor), webURL.FindStringSubmatch(base)
	switch {
	case note == nil:
		err = refuse("its comment anchor is not one this desk knows")
	case m == nil:
		err = refuse("it is not a link to a numbered issue or merge request")
	default:
		item, err = fromURL(base, m)
	}
	switch {
	case err != nil:
	case m[1] != "https":
		err = refuse("it is not https")
	case strings.Contains(m[2], ":"):
		err = refuse("its host carries a port or user info")
	case m[4] == "" || m[5] != "issues" && m[5] != "merge_requests":
		err = refuse("its path is not the GitLab shape a note anchor belongs to")
	}
	if err != nil {
		return "", Ref{}, "", err
	}
	return strings.ToLower(m[2]), item, note[1], nil
}
