package scan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"unicode"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// houseCheck asks the operator's own program about the write. A program that does not answer refuses.
func houseCheck(w Write) error {
	c := kit.EffectiveConfig()
	required, problem := c.OutboundCalloutRequired, c.OutboundCalloutProblem
	if raw := strings.TrimSpace(os.Getenv(kit.EnvOutboundCalloutRequired)); raw != "" {
		required = true
		if !strings.EqualFold(raw, kit.OutboundRequiredPublic) && problem == "" {
			problem = fmt.Sprintf("%s=%q (environment) is not %q. Set it to %q or unset it",
				kit.EnvOutboundCalloutRequired, raw, kit.OutboundRequiredPublic, kit.OutboundRequiredPublic)
		}
	}
	h := house{w: w}
	switch {
	case problem != "":
		return h.refuse("broken", "the house callout configuration is malformed: "+problem+" Fix or unset it; this refusal is not overridable")
	case c.OutboundCallout == "" && required && w.visibility != kit.VisibilityPrivate:
		return h.refuse("required-absent", kit.EnvOutboundCalloutRequired+"="+
			kit.OutboundRequiredPublic+" but no house callout is configured ("+kit.EnvOutboundCallout+
			" is unset, or the roster that carried it failed validation) — a public or unknown-visibility "+
			"write is refused rather than leaving with the compiled checks alone")
	case c.OutboundCallout == "":
		return nil
	}
	payload, err := houseRequest(w)
	if err != nil {
		return h.refuse("broken", "the callout request could not be encoded: "+err.Error())
	}
	env := []string{}
	for _, k := range []string{"PATH", "HOME", "TMPDIR", "LANG"} {
		if v := os.Getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	res, err := kit.Callout{Path: c.OutboundCallout, Timeout: c.OutboundCalloutTimeout, Env: env}.Run(payload)
	h.stderr = clip(res.Stderr)
	switch {
	case err != nil:
		h.answer = clip(res.Stdout)
		return h.refuse("broken", "the house callout did not answer: "+err.Error())
	case res.Truncated:
		return h.refuse("broken", fmt.Sprintf("the house callout printed more than %d bytes — "+
			"output that does not fit one answer line is not an answer", kit.CalloutOutputLimit))
	}
	verdict, reason := strings.TrimSpace(res.Stdout), ""
	if i := strings.IndexFunc(verdict, unicode.IsSpace); i >= 0 {
		verdict, reason = verdict[:i], strings.TrimSpace(verdict[i:])
	}
	h.answer = clip(res.Stdout)
	switch verdict {
	case "":
		return h.refuse("broken", "the house callout printed nothing — it must print `allow` or `block <reason>`")
	case "allow":
		h.sayStderr()
		return nil
	case "block":
		h.answer = ""
		say("refused: %s at %s — %s\n", RuleHouseCallout, h.field(), first(clip(reason), "(the callout gave no reason)"))
		return h.refuse("block", "blocked by the configured house callout; its reason was printed to stderr and is "+
			"deliberately not logged or sent to the forge. Reword the write or change the callout's rules")
	}
	return h.refuse("broken", "the house callout's answer is neither `allow` nor "+
		"`block` (its first word must be exactly one of them, in lower case); what it printed went to stderr only")
}

func houseRequest(w Write) (string, error) {
	type field struct {
		Name string `json:"name"`
		Text string `json:"text"`
	}
	req := struct {
		Version    int     `json:"version"`
		Verb       string  `json:"verb"`
		Role       string  `json:"role"`
		Repo       string  `json:"repo"`
		Visibility string  `json:"visibility"`
		Kind       string  `json:"kind"`
		Fields     []field `json:"fields"`
	}{1, strings.TrimSpace(w.Tool + " " + w.Verb), w.Role, w.Repo, "unknown", w.Kind, []field{}}
	switch w.visibility {
	case kit.VisibilityPublic, kit.VisibilityInternal:
		req.Visibility = "public"
	case kit.VisibilityPrivate:
		req.Visibility = "private"
	}
	for _, f := range w.Fields {
		if f.Text != "" {
			req.Fields = append(req.Fields, field(f))
		}
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(req)
	return strings.TrimSuffix(b.String(), "\n"), err
}

type house struct {
	w              Write
	answer, stderr string // what the callout printed, clipped
}

func (h house) sayStderr() {
	if h.stderr != "" {
		say("house callout stderr: %s\n", h.stderr)
	}
}

// field names the one field that was written, when there is only one.
func (h house) field() string {
	name, n := "", 0
	for _, f := range h.w.Fields {
		if f.Text != "" {
			name = f.Name
			n++
		}
	}
	if n == 1 {
		return name
	}
	return "(write)"
}

func (h house) refuse(outcome, detail string) error {
	if h.answer != "" {
		say("house callout answered: %s\n", h.answer)
	}
	h.sayStderr()
	w, field := h.w, h.field()
	var all strings.Builder
	for _, f := range w.Fields {
		if f.Text != "" {
			all.WriteString(f.Name + "\x00" + f.Text + "\x00")
		}
	}
	_ = kit.Log(kit.Entry{Tool: w.Tool, Verb: "outbound_callout", Result: kit.ResultRefused, Repo: w.Repo,
		Detail: kit.StripControl(fmt.Sprintf("outbound callout: rule=%s outcome=%s kind=%s field=%s visibility=%s",
			RuleHouseCallout, outcome, w.Kind, field, w.visibility)),
		BodyDigest: kit.Sha256Hex([]byte(all.String())), ArgsDigest: kit.ArgsDigest(os.Args[1:])})
	return kit.Refusedf("refused: %s at %s — %s (%s write to %s, visibility %s). %s is not overridable: %s does not apply.",
		RuleHouseCallout, field, detail, w.Kind, w.Repo, w.visibility, RuleHouseCallout, context().OverrideForm.Name())
}

func clip(s string) string {
	const most = 300
	s = strings.Join(strings.Fields(kit.StripControl(s)), " ")
	if r := []rune(s); len(r) > most {
		return string(r[:most]) + "…"
	}
	return s
}
