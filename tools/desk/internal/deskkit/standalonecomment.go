package deskkit

import (
	"errors"
	"fmt"
	"strings"
)

// OutboundBodyMaxBytes is the size cap for outward comment and review bodies.
const OutboundBodyMaxBytes = 16 * 1024

const standaloneWithheldNotice = "NOTICE: withheld identifiers could not be checked because publication policy supplied none"

type StandalonePublication struct {
	Number        int
	Head          string
	Body          string
	MaxVisibility string // operator-authorized private, internal or public
	// AlreadyPosted records a prior success for this exact change, head and body.
	// The caller serializes the lookup and records successful writes.
	AlreadyPosted       bool
	HumanLogins         []string
	PrivateRepositories []string
	WithheldIdentifiers []string
}

func (c *StandaloneChanges) PublishComment(in StandalonePublication) error {
	audit := StandaloneAuditRecord{Operation: AuditOpComment, Number: in.Number, Head: in.Head}
	return c.publishToChange(standaloneChangeWrite{
		number: in.Number, head: in.Head, maxVisibility: in.MaxVisibility,
		validate: func() error {
			if strings.TrimSpace(in.Body) == "" || len(in.Body) > OutboundBodyMaxBytes {
				return fmt.Errorf("comment body must contain between 1 and %d bytes of text", OutboundBodyMaxBytes)
			}
			return nil
		},
		scan:    func(configured Visibility) error { return c.checkComment(in.Number, in.Body, in, configured) },
		refused: c.singleRefusal(audit),
		write: func() error {
			if in.AlreadyPosted {
				audit.Result = AuditPresent
				c.record(audit)
				return nil
			}
			ref, err := c.forge.PostCommentTyped(c.repo, in.Number, TargetChange, in.Body)
			if err != nil {
				err = standaloneOperationError("post comment", err)
			} else if ref == nil || ref.DatabaseID < 1 {
				err = errors.New("forge did not confirm the posted comment")
			}
			if err != nil {
				audit.Result, audit.Reason = AuditFailed, auditReason(err)
				c.record(audit)
				return err
			}
			audit.Result, audit.ForgeID = AuditPosted, ref.DatabaseID
			c.record(audit)
			return nil
		},
	})
}

// singleRefusal records a guard refusal for a verb that makes one write.
func (c *StandaloneChanges) singleRefusal(rec StandaloneAuditRecord) func(error) {
	return func(err error) {
		rec.Result, rec.Reason = AuditRefused, auditReason(err)
		c.record(rec)
	}
}

// standaloneChangeWrite is one outward write to a change. Every standalone
// write verb goes through publishToChange so that each one gets the same
// visibility scope and head pin.
type standaloneChangeWrite struct {
	number        int
	head          string
	maxVisibility string
	// validate checks the verb's own input before any network access.
	validate func() error
	// scan checks verb content against the configured publication scope after
	// the live visibility is known to be inside it. Nil means no free text.
	scan func(configured Visibility) error
	// refused records a refusal by the guard itself, before write runs. Nil records nothing.
	refused func(error)
	// write runs only after every check passed for the current head. It records its own
	// outcome.
	write func() error
}

// publishToChange runs the shared publication guard and then the write: a full
// reviewed head, the verb's input check, the live repository visibility within
// the operator-authorized scope, the verb's content scan, and an open change
// whose current head is the reviewed head.
func (c *StandaloneChanges) publishToChange(w standaloneChangeWrite) error {
	if err := c.guardChange(w); err != nil {
		if w.refused != nil {
			w.refused(err)
		}
		return err
	}
	return w.write()
}

func (c *StandaloneChanges) guardChange(w standaloneChangeWrite) error {
	if !standaloneSHAPattern.MatchString(w.head) {
		return errors.New("a full reviewed head is required to publish")
	}
	if w.validate != nil {
		if err := w.validate(); err != nil {
			return err
		}
	}
	configured, err := c.visibilityWithin(w.maxVisibility)
	if err != nil {
		return err
	}
	if w.scan != nil {
		if err := w.scan(configured); err != nil {
			return err
		}
	}
	return c.changeAtHead(w.number, w.head)
}

// visibilityWithin reads the live repository visibility and refuses unless it is inside
// the operator-authorized scope. It returns the parsed scope for the content scan.
func (c *StandaloneChanges) visibilityWithin(maxVisibility string) (Visibility, error) {
	configured := ParseVisibility(maxVisibility)
	visibility, err := c.forge.RepoVisibility(c.repo)
	if err != nil {
		return configured, standaloneOperationError("read repository visibility", err)
	}
	liveRank := visibilityExposure(ParseVisibility(visibility))
	if liveRank < 0 || visibilityExposure(configured) < liveRank {
		return configured, errors.New("repository visibility exceeds the configured publication scope or could not be verified")
	}
	return configured, nil
}

// changeAtHead reads the change and refuses unless it is open at the reviewed head. A
// verb that makes several writes calls it again before each one.
func (c *StandaloneChanges) changeAtHead(number int, head string) error {
	change, err := c.Change(number)
	if err != nil {
		return err
	}
	if change.State != "open" && change.State != "opened" {
		return errors.New("change is no longer open")
	}
	if change.HeadSHA != head {
		return fmt.Errorf("reviewed head %s differs from current head %s", head, change.HeadSHA)
	}
	return nil
}

// checkComment scans a comment body. publishToChange has already checked that
// the live visibility is inside the configured scope.
func (c *StandaloneChanges) checkComment(number int, body string, in StandalonePublication, configured Visibility) error {
	configuredRank := visibilityExposure(configured)
	humans := splitWithheldIdentifiers(strings.Join(in.HumanLogins, ","))
	scanners := outboundScanners{
		rulingClaim: func(surface string, text []byte) error {
			if name, found := impersonatedRulingBy(markerSurface(string(text)), humans); found {
				return impersonationRefusal(surface, name)
			}
			return nil
		},
		personalData: func(text string) []piiFinding { return scanPersonalData(text, defaultEmailAllowed) },
	}
	repo := c.repo.Slug()
	missingWithheld := false
	if configuredRank > 0 {
		private := make(map[string]bool, len(in.PrivateRepositories))
		shorts := make(map[string]bool, len(in.PrivateRepositories))
		_, selfName := splitRepo(repo)
		for _, name := range splitWithheldIdentifiers(strings.Join(in.PrivateRepositories, ",")) {
			addPrivateRepoNames(private, shorts, repo, selfName, name)
		}
		withheld := splitWithheldIdentifiers(strings.Join(in.WithheldIdentifiers, ","))
		missingWithheld = len(withheld) == 0
		if missingWithheld {
			c.notice(standaloneWithheldNotice)
		}
		scanners.selfContain = func(surface, text string, opts SelfContainOpts) ([]scFinding, []string) {
			return scanSelfContainment(surface, text, opts, private, shorts, withheld)
		}
	}
	write := OutboundWrite{Repo: repo, Kind: OutboundKindComment, NumberHint: number, Visibility: configured}
	findings, notices := scanOutboundField(write, OutboundField{Name: "body", Text: body}, scanners)
	if len(findings) != 0 {
		first := findings[0]
		// Logs may be shared with a wider audience than the comment being checked.
		return fmt.Errorf("comment body refused by %s at line %d", first.rule, first.line)
	}
	// Desk notices can quote matched text. Report additional notices without
	// excerpts, excluding the missing-withheld diagnostic already sent above.
	if len(notices) > 1 || (len(notices) == 1 && !missingWithheld) {
		c.notice("NOTICE: publication scan flagged a possible private reference or personal-data shape")
	}
	return nil
}
