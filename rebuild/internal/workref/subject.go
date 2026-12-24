package workref

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Subject is what an approval is for: one piece of work at one revision.
type Subject struct {
	LogicalKey string
	Revision   uint64
	kind       Kind
}

func (s Subject) String() string {
	if s.Revision == 0 {
		return s.LogicalKey
	}
	return s.LogicalKey + "@" + strconv.FormatUint(s.Revision, 10)
}

func SubjectOf(r Result) Subject { return Subject{r.LogicalKey, r.Revision, r.Kind} }

func SameSubject(approved, presented Subject) bool {
	return approved == presented && approved.LogicalKey != "" && approved.kind != ""
}

// BriefSubject is a brief at the version it declares, 0 when it declares none.
func BriefSubject(declared string, version uint64, declaring *Context, registry Registry) (Subject, error) {
	r, err := Resolve(declared, declaring, registry, Brief)
	if err != nil {
		return Subject{}, err
	}
	if r.Revision != 0 {
		return Subject{}, errors.New("a declared brief identity carries no revision selector")
	}
	r.Revision = version
	return SubjectOf(r), nil
}

// RulingSubjectPrefix opens the line in which a ruling names what it rules on.
const RulingSubjectPrefix = "Ruling-Subject:"

// Rulings made before RulingSubjectCutover needed no such line.
const RulingSubjectCutover = "2026-12-01T00:00:00Z"

var (
	cutover           = func() time.Time { t, _ := time.Parse(time.RFC3339, RulingSubjectCutover); return t }()
	rulingSubjectLine = regexp.MustCompile(`^Ruling-Subject: (\S+) card=(none|sha256:[0-9a-f]{64})$`)
)

type RulingSubjectLine struct {
	Reference string
	Card      string // CardDigest of the card the human saw, or "none"
}

// ParseRulingSubject is nil when the comment has no such line.
func ParseRulingSubject(comment string) (found *RulingSubjectLine, err error) {
	for line := range strings.SplitSeq(strings.ReplaceAll(comment, "\r\n", "\n"), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), RulingSubjectPrefix) {
			continue
		}
		m := rulingSubjectLine.FindStringSubmatch(line)
		if m == nil {
			return nil, errors.New("malformed " + RulingSubjectPrefix + " line")
		}
		if found != nil {
			return nil, errors.New("more than one " + RulingSubjectPrefix + " line")
		}
		found = &RulingSubjectLine{m[1], m[2]}
	}
	return found, nil
}

func CardDigest(block string) string {
	sum := sha256.Sum256([]byte(block))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Card is the decision card as the issue carries it now.
type Card struct {
	Present bool
	Block   string
	Brief   string
	Version uint64
	Err     error
}

type RulingEvidence struct {
	Comment   string
	CreatedAt string
	Card      Card
}

// Whether a ruling is bound to a subject.
type BindingState string

const (
	Bound         BindingState = "bound"
	Refused       BindingState = "checked-failed"
	CouldNotCheck BindingState = "could-not-check"
)

// Why it is not.
const (
	ReasonSubjectLine  = "subject-line"
	ReasonSubject      = "subject"
	ReasonBriefVersion = "brief-version"
	ReasonCard         = "card"
	ReasonCutover      = "cutover"
)

type RulingBinding struct {
	State  BindingState
	Reason string
	Detail string
	Legacy bool // bound only because it predates the cutover
}

// BindRulingSubject checks that a ruling is about the brief presented, at its version, and that the card the human
// ruled on has not changed since.
func BindRulingSubject(e RulingEvidence, presented Subject, declaring *Context, registry Registry) RulingBinding {
	not := func(state BindingState, reason, format string, a ...any) RulingBinding {
		return RulingBinding{State: state, Reason: reason, Detail: fmt.Sprintf(format, a...)}
	}
	line, err := ParseRulingSubject(e.Comment)
	if err != nil {
		return not(Refused, ReasonSubjectLine, "the ruling comment's subject line is not usable: %v", err)
	}
	if line == nil {
		created, err := time.Parse(time.RFC3339, strings.TrimSpace(e.CreatedAt))
		if err != nil {
			return not(CouldNotCheck, ReasonCutover, "the ruling comment carries no %s line and its creation time %q could not be read, "+
				"so whether it predates the %s cutover could not be checked", RulingSubjectPrefix, e.CreatedAt, RulingSubjectCutover)
		}
		if !created.Before(cutover) {
			return not(Refused, ReasonCutover, "the ruling comment carries no %s line and was created at or after the %s cutover — "+
				"a ruling now names the subject it rules on", RulingSubjectPrefix, RulingSubjectCutover)
		}
		return RulingBinding{State: Bound, Legacy: true, Detail: "historical ruling: no subject line, created before the cutover"}
	}
	r, err := Resolve(line.Reference, declaring, registry, Brief)
	ruled := SubjectOf(r)
	switch {
	case err != nil:
		return not(Refused, ReasonSubject, "the ruling comment's subject %q does not resolve: %v", line.Reference, err)
	case ruled.Revision == 0:
		return not(Refused, ReasonSubjectLine, "the ruling comment's subject %q names no revision", line.Reference)
	case presented.Revision == 0:
		return not(Refused, ReasonBriefVersion, "the judged brief declares no explicit version:, so it cannot carry a ruling on revision %d",
			ruled.Revision)
	case !SameSubject(ruled, presented):
		return not(Refused, ReasonSubject, "the ruling comment rules on %s revision %d, not on the judged brief %s revision %d",
			ruled.LogicalKey, ruled.Revision, presented.LogicalKey, presented.Revision)
	}
	card := func(format string, a ...any) RulingBinding { return not(CouldNotCheck, ReasonCard, format, a...) }
	c := e.Card
	switch {
	case c.Err != nil:
		return card("the decision issue's card could not be read: %v", c.Err)
	case line.Card == "none" && c.Present:
		return card("the ruling comment declared card=none, but the decision issue now carries a card")
	case line.Card == "none":
		return RulingBinding{State: Bound}
	case !c.Present:
		return card("the ruling comment declared card %s, but the decision issue carries no card", line.Card)
	case CardDigest(c.Block) != line.Card:
		return card("the decision issue's card is not the card the ruling declared (%s)", line.Card)
	}
	shown, err := BriefSubject(c.Brief, c.Version, declaring, registry)
	if err != nil {
		return card("the decision issue's card brief %q does not resolve: %v", c.Brief, err)
	}
	if c.Version == 0 || !SameSubject(shown, ruled) {
		return card("the decision issue's card names %s revision %d, not the ruled subject", shown.LogicalKey, c.Version)
	}
	return RulingBinding{State: Bound}
}
