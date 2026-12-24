package scan

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// Override is one use of a scan override outside Check.
type Override struct {
	Tool, Verb, Repo string
	PR               *int
	Reason           string
	Surface          string
	Content          []byte
	Form             OverrideForm
}

// Handle turns a scan's refusal into nil when the operator gave a reason and the rule can be overridden.
func (o Override) Handle(scanErr error) error {
	if scanErr == nil || !kit.IsRefused(scanErr) {
		return scanErr
	}
	msg, reason := scanErr.Error(), strings.TrimSpace(o.Reason)
	fixed := ""
	switch {
	case strings.Contains(msg, "reads as a RULING/DECISION claim attributed to"):
		fixed = "the impersonation guard — that refusal is about WHOSE VOICE the text is in, " +
			"not about a credential shape, and rewording it is always available."
	case strings.Contains(msg, "withheld register identifier") || strings.Contains(msg, "refused: "+RuleWithheldIdentifier+" at "):
		fixed = RuleWithheldIdentifier + " — " + whyNotOverridable(RuleWithheldIdentifier)
	}
	switch {
	case fixed != "" && reason != "":
		return kit.Refused("refused: " + o.Form.Name() + " does not apply to " + fixed + " Original refusal: " + msg)
	case fixed != "" || reason == "" && (strings.Contains(msg, OverrideByFlag.Hint()) || strings.Contains(msg, OverrideByEnv.Hint())):
		return scanErr
	case reason == "":
		var f *kit.ScanFinding
		errors.As(scanErr, &f)
		return kit.RefusedFinding(msg+o.Form.Hint(), f)
	}
	return o.log(msg)
}

func (o Override) log(refusal string) error {
	if err := o.Form.Validate(o.Reason); err != nil {
		return err
	}
	digest, who, reason := kit.Sha256Hex(o.Content), OverrideIdentity(), strings.TrimSpace(o.Reason)
	if err := recordOverride(kit.Entry{Tool: o.Tool, Repo: o.Repo, PR: o.PR, BodyDigest: digest,
		Detail: fmt.Sprintf("scan override on %q by %s: %s | refusal: %s", o.Surface, who, reason, kit.StripControl(refusal))}); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "scan-override RECORDED: tool=%s verb=%s surface=%q digest=%s identity=%s reason=%q\n",
		o.Tool, o.Verb, o.Surface, digest[:12], who, reason)
	return nil
}

// OverrideIdentity names the operating-system user, by roster login when one is known, and the session.
func OverrideIdentity() string {
	name := ""
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	return operator(name, kit.EffectiveConfig()) + "/" + kit.SessionTag()
}

func operator(osUser string, c kit.Config) string {
	if osUser == "" {
		return "unknown"
	}
	lower := strings.ToLower(osUser)
	for _, login := range []string{c.OSUserLogins[lower], c.HumanLogins[lower], lower} {
		_, human := c.Humans[login]
		if _, bot := c.Bots[login]; login == "" || !human || bot {
			continue
		}
		if login == lower {
			return login
		}
		return login + "(os:" + osUser + ")"
	}
	return "os:" + osUser
}
