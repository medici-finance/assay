package scan

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// What is being written, for Write.Kind.
const (
	KindIssue   = "issue"
	KindChange  = "change"
	KindComment = "comment"
	KindReview  = "review"
	KindLabel   = "label"
	KindFile    = "file"
	KindCommit  = "commit"
	KindRef     = "ref"
)

// CommitMessageField is the field of a KindFile write that holds the commit message.
const CommitMessageField = "commit"

const (
	RuleEmail              = "pii.email"
	RulePhone              = "pii.phone"
	RulePhoneAmbiguous     = "pii.phone-ambiguous" // a notice, never a refusal
	RuleRulingClaim        = "voice.ruling-claim"
	RuleWithheldIdentifier = "withheld.identifier"
	RuleHouseCallout       = "house.callout"
)

type Field struct{ Name, Text string }

// Write is one write about to leave this machine.
type Write struct {
	Tool, Verb  string // the context's when empty
	Role, Repo  string
	Kind        string
	Fields      []Field
	NumberHint  int
	FileSources map[string]string // whole files, by field name, when the fields hold only added lines
	visibility  kit.Visibility
}

// OverrideForm is the way an operator hands a tool the reason for overriding a scan.
type OverrideForm int

const (
	OverrideByFlag OverrideForm = iota
	OverrideByEnv
)

const (
	OverrideFlag = "force-scan-override"
	EnvOverride  = "DESKPUSHGUARD_SCAN_OVERRIDE"
	OverrideHelp = "override an outbound-check refusal (credential, personal-data or " +
		"self-containment), stating why in at least 12 characters; writes an audit row holding the " +
		"rule id and a digest of the content. A withheld-identifier or ruling-claim refusal is NOT overridable"
)

func (f OverrideForm) Name() string {
	if f == OverrideByEnv {
		return EnvOverride
	}
	return "--" + OverrideFlag
}

// Hint is the sentence that ends an overridable refusal.
func (f OverrideForm) Hint() string {
	if f == OverrideByEnv {
		return " If this is a false positive, re-run the push with " + EnvOverride +
			"=\"<why>\" in its environment — the push proceeds and an audit row records the tool, " +
			"the surface digest, your reason and your identity. Exit 5 without that variable " +
			"remains a STOP: never route around it by skipping the hook."
	}
	return " If this is a false positive, re-run with --" + OverrideFlag +
		" \"<why>\" — the write proceeds and an audit row records the tool, the surface " +
		"digest, your reason and your identity. Exit 5 without that flag remains a STOP: " +
		"never route around it with raw git/gh."
}

func (f OverrideForm) Validate(reason string) error {
	const least = 12
	switch r := strings.TrimSpace(reason); {
	case r == "":
		return kit.Refused("refused: " + f.Name() + " requires a reason argument")
	case len(r) < least:
		return kit.Refusedf("refused: %s reason is %d characters; at least %d are required — the audit row "+
			"has to say WHY the scan was wrong, in words a reviewer can act on", f.Name(), len(r), least)
	case kit.StripControl(r) != r:
		return kit.Refused("refused: " + f.Name() + " reason contains control characters")
	}
	return nil
}

// Context is what the running command said about itself; Check reads it because writes happen far below main.
type Context struct {
	Tool, Verb     string
	OverrideReason string
	OverrideForm   OverrideForm
}

var outbound struct {
	sync.Mutex
	Context
	said    map[string]bool // notices and override rows already written
	notices io.Writer       // os.Stderr when nil
}

func SetContext(c Context) {
	outbound.Lock()
	defer outbound.Unlock()
	c.OverrideReason = strings.TrimSpace(c.OverrideReason)
	outbound.Context, outbound.said = c, nil
}

func SetNoticeWriter(w io.Writer) {
	outbound.Lock()
	defer outbound.Unlock()
	outbound.notices = w
}

func context() Context {
	outbound.Lock()
	defer outbound.Unlock()
	c := outbound.Context
	if c.Tool == "" {
		c.Tool = filepath.Base(os.Args[0])
	}
	return c
}

func say(format string, a ...any) {
	outbound.Lock()
	defer outbound.Unlock()
	w := outbound.notices
	if w == nil {
		w = os.Stderr
	}
	fmt.Fprintf(w, format, a...)
}

// firstTime reports whether key is new since SetContext, and remembers it.
func firstTime(key string) bool {
	outbound.Lock()
	defer outbound.Unlock()
	if outbound.said[key] {
		return false
	}
	if outbound.said == nil {
		outbound.said = map[string]bool{}
	}
	outbound.said[key] = true
	return true
}

// RegisterOverride adds the override flag to fs; the returned function validates it and sets the context.
func RegisterOverride(fs interface {
	String(name, value, usage string) *string
}, tool, verb string) (apply func() error, reason *string) {
	r := fs.String(OverrideFlag, "", OverrideHelp)
	return func() error { return applyContext(Context{tool, verb, *r, OverrideByFlag}) }, r
}

// PushGuardContext takes the override from the environment, as a git hook has no flags.
func PushGuardContext(tool, verb string) (reason string, err error) {
	reason = strings.TrimSpace(os.Getenv(EnvOverride))
	return reason, applyContext(Context{tool, verb, reason, OverrideByEnv})
}

func applyContext(c Context) error {
	if strings.TrimSpace(c.OverrideReason) != "" {
		if err := c.OverrideForm.Validate(c.OverrideReason); err != nil {
			return err
		}
	}
	SetContext(c)
	return nil
}

type finding struct {
	rule, field string
	line        int
	detail      string
	digest      string
	scan        *kit.ScanFinding
}

func (f finding) overridable() bool {
	return f.rule != RuleRulingClaim && f.rule != RuleWithheldIdentifier
}

func whyNotOverridable(rule string) string {
	if rule == RuleWithheldIdentifier {
		return "a withheld identifier on a public or unknown-visibility target is reworded, or a " +
			"human changes the configured " + kit.EnvWithheldIdentifiers + " set; a written reason does not publish one."
	}
	return "that refusal is about WHOSE VOICE the text is in, and rewording it is always available."
}

// Check refuses a write that holds a credential, personal data, a ruling in a human's voice or, on a public repo, a
// reference outsiders cannot follow; then it asks the house's own callout.
func Check(w Write) error {
	ctx := context()
	w.Tool, w.Verb = first(w.Tool, ctx.Tool), first(w.Verb, ctx.Verb)
	w.visibility = kit.RepoVisibility(w.Repo)
	var found []finding
	var notices []string
	for _, f := range w.Fields {
		if f.Text != "" {
			refusals, n := scanField(w, f)
			found, notices = append(found, refusals...), append(notices, n...)
		}
	}
	for _, n := range notices {
		if firstTime(n) {
			say("NOTICE: %s\n", n)
		}
	}
	refusal := func(f finding) string {
		return fmt.Sprintf("refused: %s at %s:%d — %s (%s write to %s, visibility %s).",
			f.rule, f.field, f.line, f.detail, w.Kind, w.Repo, w.visibility)
	}
	if i := slices.IndexFunc(found, func(f finding) bool { return !f.overridable() }); i >= 0 {
		msg := refusal(found[i])
		if ctx.OverrideReason != "" {
			msg += " " + ctx.OverrideForm.Name() + " does not apply to " + found[i].rule + ": " + whyNotOverridable(found[i].rule)
		}
		return kit.RefusedFinding(msg, found[i].scan)
	}
	if len(found) > 0 && ctx.OverrideReason == "" {
		return kit.RefusedFinding(refusal(found[0])+ctx.OverrideForm.Hint(), found[0].scan)
	}
	for _, f := range found {
		if err := logOverride(w, f, ctx.OverrideReason); err != nil {
			return err
		}
	}
	return houseCheck(w)
}

// secretRule names the rule of a secret-scan refusal; one that names none still refuses.
func secretRule(err error) (rule string, line int, f *kit.ScanFinding) {
	if errors.As(err, &f) && f != nil {
		return "secret." + f.Rule, f.Line, f
	}
	return "secret.unclassified", 1, nil
}

func scanField(w Write, fd Field) (found []finding, notices []string) {
	text := StripWorkpadMarkerLine(fd.Text)
	surface := strings.TrimSpace(w.Kind + " " + fd.Name)
	digest := kit.Sha256Hex([]byte(fd.Text))
	add := func(rule string, line int, detail string, f *kit.ScanFinding) {
		found = append(found, finding{rule, fd.Name, max(line, 1), detail, digest, f})
	}
	source, hasSource := w.FileSources[fd.Name]
	var prev previousLine
	if w.Kind == KindFile {
		prev = previousInFile(source)
	}
	bare := func(err error) string { return strings.TrimPrefix(err.Error(), "refused: ") }
	if err := scanSource(surface, []byte(text), false, prev, nil); err != nil {
		rule, line, f := secretRule(err)
		add(rule, line, bare(err), f)
	}
	if err := RulingClaim(surface, []byte(text)); err != nil {
		line := slices.IndexFunc(strings.Split(text, "\n"), func(l string) bool { return RulingClaim(surface, []byte(l)) != nil })
		add(RuleRulingClaim, line+1, bare(err), nil)
	}
	for _, p := range personalData(text) {
		line := lineOf(text, p.at)
		switch p.rule {
		case RulePhoneAmbiguous:
			notices = append(notices, fmt.Sprintf("%s at %s:%d — %q is shaped like a telephone "+
				"number with no country prefix; it is not refused (an id or a count can look the same), "+
				"but check it is not one", p.rule, fd.Name, line, p.text))
		case RuleEmail:
			add(p.rule, line, fmt.Sprintf("%s contains the e-mail address %q, which is outside the "+
				"allow-list (forge no-reply addresses, the reserved example domains and the roster's "+
				"own bot addresses)", surface, p.text), nil)
		default:
			add(p.rule, line, fmt.Sprintf("%s contains %q, a telephone number in international shape", surface, p.text), nil)
		}
	}
	if !SelfContainApplies(w.Repo) {
		return found, notices
	}
	opts := SelfContainOpts{Repo: w.Repo, NumberHint: w.NumberHint}
	if w.Kind == KindFile {
		opts.InFile = fd.Name != CommitMessageField
		if hasSource {
			opts.FilePath, opts.FileSource = fd.Name, source
		}
	}
	refs, said := strangers(surface, text, opts)
	for _, n := range said {
		if strings.Contains(n, "NOT CHECKED") {
			n = strings.TrimPrefix(n, surface+": ")
		}
		notices = append(notices, n)
	}
	for _, r := range refs {
		rule := "selfcontain." + strings.ReplaceAll(r.category, " ", "-")
		if r.withheld {
			rule = RuleWithheldIdentifier
		}
		add(rule, lineOf(text, r.at), fmt.Sprintf("%s names %s %q, which %s", surface, r.category, r.text, r.why), nil)
	}
	return found, notices
}

func logOverride(w Write, f finding, reason string) error {
	key := "\x00" + f.rule + "\x00" + w.Kind + "\x00" + f.field + "\x00" + f.digest
	outbound.Lock()
	done := outbound.said[key]
	outbound.Unlock()
	if done {
		return nil
	}
	if err := recordOverride(kit.Entry{Tool: w.Tool, Repo: w.Repo, BodyDigest: f.digest,
		Detail: fmt.Sprintf("outbound override: rule=%s kind=%s field=%s visibility=%s by %s: %s",
			f.rule, w.Kind, f.field, w.visibility, OverrideIdentity(), reason)}); err != nil {
		return err
	}
	firstTime(key)
	say("scan-override RECORDED: tool=%s verb=%s rule=%s kind=%s field=%s digest=%s identity=%s\n",
		w.Tool, w.Verb, f.rule, w.Kind, f.field, f.digest[:12], OverrideIdentity())
	return nil
}

func recordOverride(e kit.Entry) error {
	e.Verb, e.Result, e.Detail, e.ArgsDigest = kit.ScanOverrideVerb, kit.ResultLocal, kit.StripControl(e.Detail), kit.ArgsDigest(os.Args[1:])
	if err := kit.Log(e); err != nil {
		return kit.Unverifiable("cannot record the scan-override audit row — refusing rather than taking an UNLOGGED bypass", err)
	}
	return nil
}
