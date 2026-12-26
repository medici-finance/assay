package legacy

import (
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// stamp is a cell that says who did something, such as a Runner cell:
// `<who> @ <commit>[+dirty] (qualifier) (qualifier)`.
type stamp struct {
	by          fact.Actor
	name        string // the identity as written
	commit      string
	dirty       string // "<commit>+dirty": the code that ran is not the commit
	model, tier string
	rest        string // words with no closed meaning
}

var (
	modelQualRe = regexp.MustCompile(`^(?:model verifier )?([a-z0-9][a-z0-9.\[\]-]*?)(?:[ -]verifier)?(?:, ([a-z]+) tier)?$`)
	sourceQuals = map[string]bool{"forge-identity": true, "git-config": true, "ci-env": true, "model verifier": true}
)

func parseStamp(cell string) (s stamp) {
	cell = strings.TrimSpace(cell)
	var quals []string
	outer := cell
	if i := strings.IndexByte(cell, '('); i >= 0 {
		outer = ""
		depth, from := 0, 0
		for i := 0; i < len(cell); i++ {
			switch cell[i] {
			case '(':
				if depth == 0 {
					outer += cell[from:i] + " "
					from = i + 1
				}
				depth++
			case ')':
				if depth--; depth == 0 {
					quals = append(quals, strings.TrimSpace(cell[from:i]))
					from = i + 1
				}
				depth = max(depth, 0)
			}
		}
		if depth == 0 {
			outer += cell[from:]
		}
	}
	who, tail, _ := strings.Cut(outer, " @ ")
	s.name = strings.Trim(who, " ,;·*_`")
	if f := strings.Fields(tail); len(f) > 0 {
		sha, mark, dirty := strings.Cut(f[0], "+")
		sha = strings.Trim(sha, ",;`")
		switch {
		case !isHex(sha, 7, 64):
			s.rest = strings.TrimSpace(tail)
		case dirty:
			s.dirty = sha + "+" + mark
			s.rest = strings.Join(f[1:], " ")
		default:
			s.commit = strings.ToLower(sha)
			s.rest = strings.Join(f[1:], " ")
		}
	}
	for _, q := range quals {
		if p, ok := strings.CutPrefix(q, "on-behalf-of human:"); ok {
			s.by.For = p
		} else if sourceQuals[q] {
			continue
		} else if m := modelQualRe.FindStringSubmatch(q); m != nil && strings.ContainsAny(m[1], "0123456789") {
			s.model, s.tier = m[1], m[2]
		} else {
			s.rest = strings.TrimSpace(s.rest + " (" + q + ")")
		}
	}
	switch human, isHuman := strings.CutPrefix(s.name, "human:"); {
	case isHuman:
		// A short name is not a forge login: it says who is meant and proves nothing.
		s.by.Kind, s.by.For = "human", strings.Fields(human + " ")[0:1][0]
	case strings.HasSuffix(s.name, "[bot]"):
		s.by.Kind, s.by.Login = "app", s.name
	case s.name != "":
		s.by.Kind = "unknown"
		if base := strings.TrimSuffix(strings.TrimSuffix(s.name, "-verifier"), " verifier"); base != s.name {
			s.by.Kind = "model"
			if s.model == "" {
				s.model = base
			}
		} else if s.model == "" {
			s.model = s.name
		}
	}
	return s
}

// same reports whether two stamps name one runner on one commit.
func (s stamp) same(o stamp) bool {
	return s.name == o.name && s.dirty == o.dirty && agree(s.commit, o.commit)
}

// agree compares abbreviated commit ids; an empty one agrees only with another empty one.
func agree(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	return a == b || len(a) >= 7 && strings.HasPrefix(strings.ToLower(b), strings.ToLower(a))
}

// leadDate reads a date at the start of a cell and returns the rest.
func leadDate(s string) (at time.Time, rest string, ok bool) {
	s = strings.TrimLeft(s, " *_`")
	if len(s) < 10 {
		return at, s, false
	}
	at, err := time.Parse(time.DateOnly, s[:10])
	if err != nil {
		return at, s, false
	}
	return at, strings.TrimLeft(s[10:], " ·/,;*_`—–-"), true
}

// anyDate reads the only date in a heading. Two dates are not one.
func anyDate(s string) (at time.Time, ok bool) {
	for i := 0; i+10 <= len(s); i++ {
		if s[i] != '2' || i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
			continue
		}
		if d, err := time.Parse(time.DateOnly, s[i:i+10]); err == nil {
			if ok && !d.Equal(at) {
				return time.Time{}, false
			}
			at, ok = d, true
			i += 9
		}
	}
	return at, ok
}
