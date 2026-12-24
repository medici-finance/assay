package handoff

import (
	"regexp"
	"slices"
	"strings"
)

const (
	ManifestSchema = "amendment-manifest-v1"
	ruleUnbound    = "amend-unbound"
)

// Manifest binds each amendment obligation of a receipt to the work that meets it.
type Manifest struct {
	Schema     string  `json:"schema" is:"manifest"`
	DeclaredBy string  `json:"declared_by" is:"qid"`
	Handoff    string  `json:"handoff" is:"digest"`
	Entries    []Entry `json:"entries"`
}

type Entry struct {
	Obligation      string   `json:"obligation" is:"name"`
	Brief           string   `json:"brief" is:"qid"`
	Action          string   `json:"action" is:"amend|split|replace|retire"`
	DeliveryPaths   []string `json:"delivery_paths" min:"1" is:"path"`
	ContractVersion *string  `json:"contract_version" is:"locator"`
	Depends         []string `json:"depends" is:"qid"`
	TestCommands    []string `json:"test_commands" is:"text"`
	ActiveWork      string   `json:"active_work" is:"text"`
	Effort          string   `json:"effort" is:"S|M|L"`
	Binding         Binding  `json:"binding"`
}

// Binding is where an obligation is met: a patch, or another brief.
type Binding struct {
	Patch    *Patch
	FollowUp *string
}

func DecodeManifest(data []byte) (*Manifest, error) {
	v, err := parse(data)
	if err != nil {
		return nil, err
	}
	m := &Manifest{}
	if err := new(reader).record(v, "$", m); err != nil {
		return nil, err
	}
	return m, m.check()
}

// binding leaves what is empty for fault, which names the obligation it leaves unbound.
func (r *reader) binding(v any, path string, b *Binding) error {
	if v == nil {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return refuse(ruleUnbound, path, "binding is %s, not a patch or follow-up binding", kindOf(v))
	}
	if err := known(m, path, "patch", "follow_up"); err != nil {
		return err
	}
	str := func(v any, path string) (string, error) {
		s, ok := v.(string)
		if !ok && v != nil {
			return "", refuse(ruleUnbound, path, "want string, got %s", kindOf(v))
		}
		return s, nil
	}
	if v, ok := m["patch"]; ok {
		p, ok := v.(map[string]any)
		if !ok {
			return refuse(ruleUnbound, path+".patch", "patch is %s, not a base revision and patch digest", kindOf(v))
		}
		err := known(p, path+".patch", "base_revision", "digest")
		b.Patch = &Patch{}
		if err == nil {
			b.Patch.BaseRevision, err = str(p["base_revision"], path+".patch.base_revision")
		}
		if err == nil {
			b.Patch.Digest, err = str(p["digest"], path+".patch.digest")
		}
		if err != nil {
			return err
		}
	}
	if v, ok := m["follow_up"]; ok {
		if v == nil {
			return refuse(ruleUnbound, path+".follow_up", "follow-up must be a brief reference, not null")
		}
		s, err := str(v, path+".follow_up")
		if err == nil && s != "" {
			s, err = r.text(s, path+".follow_up", "qid")
		}
		b.FollowUp = &s
		return err
	}
	return nil
}

var schemeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

func isDelivery(p string) bool {
	return p != "" && !strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "~") && !strings.Contains(p, "\\") && !schemeRe.MatchString(p) &&
		!slices.Contains(strings.Split(p, "/"), "..") && !strings.ContainsFunc(p, func(c rune) bool {
		return c < 0x20 || c >= 0x7f && c <= 0x9f || c == 0x061c || c == 0x200e || c == 0x200f || c >= 0x202a && c <= 0x202e || c >= 0x2066 && c <= 0x2069
	})
}

func (m *Manifest) check() error {
	seen := map[string]bool{}
	for i, e := range m.Entries {
		where := at("$.entries", i)
		if seen[e.Obligation] {
			return refuse(ruleTwice, where+".obligation", "obligation %q has more than one entry", e.Obligation)
		}
		seen[e.Obligation] = true
		if why := e.Binding.fault(); why != "" {
			return refuse(ruleUnbound, where+".binding", "%q obligation %q is unbound: %s", e.Action, e.Obligation, why)
		}
	}
	return nil
}

func (b Binding) fault() string {
	switch {
	case b.Patch != nil && b.FollowUp != nil:
		return "a binding is exactly one of a patch or a follow-up brief, not both"
	case b.Patch == nil && b.FollowUp == nil:
		return "no patch and no follow-up brief"
	case b.Patch != nil && (!is("revision", b.Patch.BaseRevision) || !is("digest", b.Patch.Digest)):
		return "the patch binding needs a base revision (7-64 lower-case hex) and a patch digest (sha256:<64 hex>)"
	case b.Patch != nil:
	case *b.FollowUp == "":
		return "the follow-up reference is empty"
	default:
		if _, err := qualified(*b.FollowUp, nil); err != nil {
			return "the follow-up reference is not a four-segment brief ID: " + err.Error()
		}
	}
	return ""
}

// checkManifest holds a manifest to the handoff it says it carries out.
func (m *Manifest) of(h *Handoff) error {
	fault := func(where, format string, a ...any) error { return refuse("manifest-mismatch", where, format, a...) }
	if d := h.Digest(); m.Handoff != d {
		return fault("$.handoff", "manifest names handoff %s, but the handoff's canonical digest is %s", m.Handoff, d)
	}
	if m.DeclaredBy != h.DeclaredBy {
		return fault("$.declared_by", "manifest is declared by %s, the handoff by %s", m.DeclaredBy, h.DeclaredBy)
	}
	entries, obligations := map[string]int{}, map[string]bool{}
	for i, e := range m.Entries {
		entries[e.Obligation] = i
	}
	for i, a := range h.Amendments {
		obligations[a.ID] = true
		j, ok := entries[a.ID]
		if !ok {
			return fault(at("$.amendments", i), "amendment obligation %q has no manifest entry", a.ID)
		}
		if e := m.Entries[j]; e.Brief != a.Subject || e.Action != a.Action {
			return fault(at("$.entries", j), "entry for %q says %s %s, the obligation says %s %s", a.ID, e.Action, e.Brief, a.Action, a.Subject)
		}
	}
	for i, e := range m.Entries {
		if !obligations[e.Obligation] {
			return fault(at("$.entries", i)+".obligation", "entry names %q, which is not an obligation of this handoff", e.Obligation)
		}
	}
	return nil
}
