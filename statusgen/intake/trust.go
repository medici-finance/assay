package intake

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/deskcore/trust"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// is matches two identities by login and by numeric id. A login alone proves nothing: it can be
// given up and registered again by someone else.
func is(want, got fact.Actor) bool {
	return want.UID != 0 && want.UID == got.UID && strings.EqualFold(want.Login, got.Login) && (want.Kind == "app") == (got.Kind == "app")
}

func among(list []fact.Actor, a fact.Actor) bool {
	return slices.ContainsFunc(list, func(w fact.Actor) bool { return is(w, a) })
}

// configured: without someone who may admit outside work, nothing is trusted.
func configured(c *tree.Config) bool { return c != nil && c.Bless.UID != 0 && len(c.Trusted) > 0 }

// authors may put work on the board. Unattended, only those named for that and the apps.
func authors(c *tree.Config, unattended bool) (out []fact.Actor) {
	for _, a := range c.Trusted {
		if !unattended || a.Kind == "app" {
			out = append(out, a)
		}
	}
	return append(out, people(c)...)
}

// people are the humans whose word about a label counts.
func people(c *tree.Config) []fact.Actor {
	out := []fact.Actor{c.Bless}
	for _, a := range c.Authors {
		out = append(out, a)
	}
	return out
}

// blessed: the blessing identity commented after the last thing anyone else wrote or changed.
func blessed(c *tree.Config, i *tree.Issue, now time.Time) bool {
	var evs []trust.Event
	said, read := i.Comments.All()
	if !read {
		return false
	}
	for _, m := range said {
		e := trust.Event{Authority: is(c.Bless, m.Author), Trusted: among(authors(c, false), m.Author), Created: m.At}
		if m.At.IsZero() {
			e.Authority, e.Created = false, now
		}
		if m.Edited { // the forge says that, not when
			e.Edited = now
		}
		evs = append(evs, e)
	}
	return trust.Blessed(i.BodyEdited, evs)
}

// lastWord is the time of the blessing identity's newest comment that a person typed.
func lastWord(c *tree.Config, i *tree.Issue) (at time.Time) {
	said, read := i.Comments.All()
	if !read {
		return time.Time{}
	}
	for _, m := range said {
		if is(c.Bless, m.Author) && !strings.Contains(m.Body, "<!-- desk-automation -->") && m.At.After(at) {
			at = m.At
		}
	}
	return at
}

// labelHold says why an issue stays out of dispatch although it carries no excluded label now.
// Taking such a label off is a person's decision, so a removal by anyone else does not count until
// the blessing identity has commented after it.
func labelHold(c *tree.Config, i *tree.Issue) string {
	var word time.Time
	said, heard := i.Comments.All()
	log, read := i.LabelLog.All()
	if !heard || !read {
		return "its comments or the history of its labels were not read; read them and scan again"
	}
	for _, m := range said {
		if is(c.Bless, m.Author) && m.At.After(word) {
			word = m.At
		}
	}
	released := func(at time.Time) bool { return !at.IsZero() && word.After(at) }
	who := func(a fact.Actor) string { return cmp.Or(a.Login, "an unidentified actor") }
	const release = "it is released when the blessing identity comments on the issue after that"
	for _, e := range log {
		if strings.TrimSpace(e.Label) == "" && !released(e.At) {
			return fmt.Sprintf("%s changed a label the forge no longer names, which may have been an excluded one; %s", who(e.By), release)
		}
	}
	for _, label := range tree.NotWork() {
		var last *tree.LabelEvent
		var applied time.Time
		seen := false // an application whose time is known or not
		for k := range log {
			e := &log[k]
			if !strings.EqualFold(strings.TrimSpace(e.Label), label) {
				continue
			}
			if last = e; !e.Removed {
				applied, seen = e.At, true
			}
		}
		switch {
		case last == nil:
		case !last.Removed:
			return fmt.Sprintf("the excluded label %q was last put on by %s and is gone with no removal on record; it is released only when a declared person puts it on and takes it off", label, who(last.By))
		case among(people(c), last.By):
		case seen && !released(applied), last.At.IsZero(), !seen && !released(last.At):
			return fmt.Sprintf("%s, who is not a declared person, took off the excluded label %q; %s", who(last.By), label, release)
		}
	}
	return ""
}

// SignOff is the comment that arms an unattended lane, as the forge returned it.
type SignOff struct {
	By      fact.Actor
	Body    string
	Edited  bool
	Missing string // why it was not read
}

// SignOffURL finds the acceptance link of one ruling in the rulings page.
func SignOffURL(rulings, rule string) string {
	in := false
	for l := range strings.Lines(rulings) {
		l = strings.TrimSpace(l)
		if h, ok := strings.CutPrefix(l, "## "); ok {
			word, _, _ := strings.Cut(h, " ")
			in = strings.TrimRight(word, ":.—-") == rule
		}
		if _, rest, ok := strings.Cut(l, "https://"); ok && in && strings.HasPrefix(l, "**Sign-off:**") {
			return "https://" + rest[:len(rest)-len(strings.TrimLeft(rest, urlBytes))]
		}
	}
	return ""
}

const urlBytes = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~/?#&=%+:"

// CommentOf reads a link to an issue or pull request comment.
func CommentOf(url string) (repo, id string, ok bool) {
	rest, here := strings.CutPrefix(url, "https://github.com/")
	page, id, frag := strings.Cut(rest, "#issuecomment-")
	p := strings.Split(page, "/")
	if !here || !frag || len(p) != 4 || p[0] == "" || p[1] == "" || p[2] != "issues" && p[2] != "pull" || id == "" || strings.Trim(id, "0123456789") != "" {
		return "", "", false
	}
	return p[0] + "/" + p[1], id, true
}

// Armed decides whether an unattended lane may run. Whatever is not certain leaves it off.
func Armed(c *tree.Config, rule, url string, s *SignOff) (bool, string) {
	switch {
	case !configured(c):
		return false, "the roster names nobody who could sign"
	case url == "":
		return false, rule + " has no sign-off link in rulings.md"
	case s == nil:
		return false, rule + "'s sign-off was not read"
	case s.Missing != "":
		return false, rule + "'s sign-off could not be read: " + s.Missing
	case s.By.Kind != "human":
		return false, fmt.Sprintf("%s was signed by %s, which the forge does not call a person", rule, s.By.Login)
	case !is(c.Bless, s.By):
		return false, fmt.Sprintf("%s was signed by %s (id %d), who may not sign it", rule, s.By.Login, s.By.UID)
	case s.Edited:
		return false, rule + "'s sign-off was edited after it was posted; post a new one"
	case !slices.Contains(strings.FieldsFunc(s.Body, func(r rune) bool {
		return r != '-' && (r < '0' || r > '9') && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z')
	}), rule):
		return false, "the comment signed does not name " + rule
	}
	return true, "armed: " + rule + " is signed by the blessing identity"
}
