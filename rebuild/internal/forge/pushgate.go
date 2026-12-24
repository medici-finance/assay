package forge

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// PushGate stops a session that acts as an App from pushing over ssh, where a human's key
// would sign for it. It judges the url git will push to, after its rewrites.
type PushGate struct {
	Tool, Verb, Dir string
	Config          func() (string, error) // git config --list -z
	PushURLs        func() (string, error) // git remote get-url --push --all origin
	Notices         io.Writer
}

const gateRemote = "origin"

type gitConfig map[string][]string

func parseConfigZ(out string) gitConfig {
	cfg := gitConfig{}
	for rec := range strings.SplitSeq(out, "\x00") {
		key, val, _ := strings.Cut(rec, "\n")
		if key = strings.TrimSpace(key); key != "" {
			cfg[key] = append(cfg[key], val)
		}
	}
	return cfg
}

func (g PushGate) dir() string {
	if strings.TrimSpace(g.Dir) == "" {
		return "."
	}
	return g.Dir
}

// Check refuses an ssh push. Over https it only gives notice when no App helper is configured.
func (g PushGate) Check() error {
	raw := strings.TrimSpace(os.Getenv("DESK_LOOP"))
	if raw == "" {
		return nil
	}
	if g.Notices == nil {
		g.Notices = io.Discard
	}
	who := strings.TrimSpace(g.Tool + " " + g.Verb)
	role, loop, err := cred.SessionRole(g.Tool)
	if err != nil {
		fmt.Fprintf(g.Notices, "%s: NOTICE $DESK_LOOP=%q does not resolve to an App role, so whether this session "+
			"pushes as a bot COULD NOT BE ESTABLISHED and the push-transport gate did NOT run — "+
			"that is could-not-check, never a pass (%v)\n", who, raw, err)
		return nil
	}
	if g.Config == nil {
		return unknown("%s: no git-config reader wired for the push-transport gate, so the push transport for %q "+
			"cannot be established", who, gateRemote)
	}
	out, err := g.Config()
	if err != nil {
		return kit.Unverifiable(fmt.Sprintf("%s: cannot read git config in %s, so whether the push to %q would go out over SSH under the "+
			"%s App's identity cannot be established", who, g.dir(), gateRemote, role), err)
	}
	cfg := parseConfigZ(out)
	key := "remote." + gateRemote + ".pushurl"
	configured, explicit := cfg[key], len(cfg[key]) > 0
	if !explicit {
		key = "remote." + gateRemote + ".url"
		configured = cfg[key]
	}
	if g.PushURLs == nil {
		return unknown("%s: no push-URL reader wired for the push-transport gate, so the URL git would push %q to "+
			"(after url.<base>.insteadOf / pushInsteadOf rewrites) cannot be established", who, gateRemote)
	}
	if out, err = g.PushURLs(); err != nil {
		return kit.Unverifiable(fmt.Sprintf("%s: cannot resolve the push URL of %q in %s (git remote get-url --push --all), so whether the "+
			"push would go out over SSH under the %s App's identity cannot be established", who, gateRemote, g.dir(), role), err)
	}
	var urls []string
	for line := range strings.SplitSeq(out, "\n") {
		if u := strings.TrimSpace(line); u != "" {
			urls = append(urls, u)
		}
	}
	if len(urls) == 0 || strings.TrimSpace(strings.Join(configured, "")) == "" && len(urls) == 1 && urls[0] == gateRemote {
		return kit.Unverifiable(fmt.Sprintf("%s: remote %q has no url or pushurl configured in %s (git resolves it only to its bare name), so "+
			"the push transport cannot be established", who, gateRemote, g.dir()), nil)
	}
	for _, u := range urls {
		if SSHTransport(u) {
			return g.refuse(cfg, key, configured, explicit, u, who, role, loop)
		}
	}
	if slices.ContainsFunc(urls, overHTTP) {
		g.noticeHelpers(cfg, urls, who, role)
	}
	return nil
}

func (g PushGate) refuse(cfg gitConfig, key string, configured []string, explicit bool, u, who, role, loop string) error {
	const harm = "authenticates with whatever key this machine's agent holds — a human's key — so the forge records the HUMAN as the " +
		"branch author and the App's permission envelope is bypassed, however the commits are authored. Fetch over SSH stays allowed; " +
		"only the push transport is gated. Remedy: "
	rule, from, found := attribute(cfg, configured, explicit, u)
	if found {
		shown := RedactConfigKey(rule.key())
		return kit.Refused(fmt.Sprintf("refused: %s would push to %q over an SSH transport: %s = %s is rewritten by the rule %s = %s "+
			"into %s, and git pushes to the REWRITTEN url. This session acts as the %s App (DESK_LOOP=%s); an SSH push %s%s\n"+
			"  (find where the rule is set: git -C %s config --show-origin --get-all %s)",
			who, gateRemote, key, RedactURL(from), shown, RedactURL(rule.prefix), RedactURL(u), role, loop,
			harm, g.escape(cfg, rule, from, u, role), g.dir(), shown))
	}
	shown := RedactURL(u)
	if !slices.Contains(configured, u) {
		was := RedactURL(strings.Join(configured, ", "))
		if was == "" {
			was = "(no " + key + " in git config — a legacy remotes file?)"
		}
		shown = fmt.Sprintf("%s, which git resolves to %s through a url rewrite this gate could not attribute — run "+
			"`git -C %s config --show-origin --get-regexp '^url\\.'` to find it", was, shown, g.dir())
	}
	target, replace := u, ""
	if len(configured) == 1 && SSHTransport(configured[0]) {
		target = configured[0]
	}
	if slices.Contains(configured, target) {
		replace = target
	}
	return kit.Refused(fmt.Sprintf("refused: %s would push to %q over an SSH transport (%s = %s), but this session acts as the %s App "+
		"(DESK_LOOP=%s). An SSH push %s%s", who, gateRemote, key, shown, role, loop, harm,
		g.remedy(cfg, httpsTarget(target, u), replace, role, "", false)))
}

// rewrite is one url.<base>.insteadOf or pushInsteadOf value.
type rewrite struct {
	base, prefix string
	push         bool
}

func (r rewrite) key() string {
	if r.push {
		return "url." + r.base + ".pushInsteadOf"
	}
	return "url." + r.base + ".insteadOf"
}

// longest applies the rule git would: the longest prefix, and of equals the first base in order.
func longest(cfg gitConfig, push bool, u string) (r rewrite, out string, ok bool) {
	suffix, rules := strings.ToLower(rewrite{push: push}.key()[len("url."):]), map[string][]string{}
	for key, prefixes := range cfg {
		if name, isRule := strings.CutSuffix(key, suffix); isRule && strings.HasPrefix(name, "url.") {
			rules[name[len("url."):]] = prefixes
		}
	}
	for _, base := range kit.SortedKeys(rules) {
		for _, p := range rules[base] {
			if p != "" && strings.HasPrefix(u, p) && (!ok || len(p) > len(r.prefix)) {
				r, ok = rewrite{base, p, push}, true
			}
		}
	}
	return r, r.base + strings.TrimPrefix(u, r.prefix), ok
}

// attribute finds the configured url and the rule that turn into the url git uses.
func attribute(cfg gitConfig, configured []string, explicit bool, u string) (r rewrite, from string, ok bool) {
	for _, c := range configured {
		if !explicit {
			if r, out, ok := longest(cfg, true, c); ok {
				if out == u {
					return r, c, true
				}
				continue
			}
		}
		if r, out, ok := longest(cfg, false, c); ok && out == u {
			return r, c, true
		}
	}
	return r, "", false
}

func (g PushGate) escape(cfg gitConfig, r rewrite, from, u, role string) string {
	lead := "the rule matches only the configured url, and an explicit push url of a spelling it does not match escapes it, so set one"
	if r.push {
		lead = "an explicit push url is never pushInsteadOf-rewritten, so set one"
	}
	target := httpsTarget(from, u)
	return g.remedy(cfg, target, from, role, lead, !r.push && from == target)
}

func (g PushGate) remedy(cfg gitConfig, target, replace, role, lead string, ruleAlone bool) string {
	set := fmt.Sprintf("git -C %s remote set-url --push %s %s", g.dir(), gateRemote, RedactURL(target))
	if urls := cfg["remote."+gateRemote+".pushurl"]; len(urls) > 1 {
		if replace != "" && slices.Contains(urls, replace) {
			set += " " + kit.ShellSingleQuote("^"+regexp.QuoteMeta(RedactURL(replace))+"$")
		} else {
			set = fmt.Sprintf("git -C %s config --unset-all remote.%s.pushurl && %s", g.dir(), gateRemote, set)
		}
	}
	if r, out, ok := longest(cfg, false, target); ok && SSHTransport(out) {
		key := RedactConfigKey(r.key())
		msg := fmt.Sprintf("remove or narrow the rule %s = %s in the config file that sets it. An explicit https push url does NOT "+
			"escape it — git applies insteadOf to pushurl values too, and it would rewrite %s into %s — so `remote set-url --push` alone "+
			"would leave this refusal standing (find it: git -C %s config --show-origin --get-all %s).",
			key, RedactURL(r.prefix), RedactURL(target), RedactURL(out), g.dir(), key)
		if ruleAlone {
			return msg
		}
		return fmt.Sprintf("%s Removing the rule alone is not enough either — the push would still go out over SSH — so once it is gone, "+
			"point the push url at https (one line, in this worktree):\n  %s\nthen configure the %s App's credential helper for that URL.",
			msg, set, role)
	}
	if lead == "" {
		lead = "point the push url at https"
	}
	return fmt.Sprintf("%s (one line, in this worktree):\n  %s\nthen configure the %s App's credential helper for that URL.", lead, set, role)
}

// RedactConfigKey hides the credentials in a git setting's name, which holds a URL for url.<base>.insteadOf.
func RedactConfigKey(key string) string {
	if rest, ok := strings.CutPrefix(key, "url."); ok {
		return "url." + RedactURL(rest)
	}
	return RedactURL(key)
}

func overHTTP(u string) bool {
	u = strings.ToLower(strings.TrimSpace(u))
	return strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://")
}

func httpsTarget(configured, effective string) string {
	if overHTTP(configured) {
		return configured
	}
	for _, u := range []string{configured, effective} {
		if t := httpsEquivalent(u); t != "" {
			return t
		}
	}
	return "https://<host>/<owner>/<name>.git   # the https URL of " + gateRemote
}

func httpsEquivalent(u string) string {
	authority, path := "", ""
	if _, rest, ok := strings.Cut(strings.TrimSpace(u), "://"); ok {
		authority, path, _ = strings.Cut(rest, "/")
	} else if authority, path, ok = strings.Cut(strings.TrimSpace(u), ":"); !ok {
		return ""
	}
	host := authority[strings.LastIndexByte(authority, '@')+1:]
	if strings.HasPrefix(host, "[") {
		if name, _, closed := strings.Cut(host, "]"); closed {
			host = name + "]"
		}
	} else if port := strings.LastIndexByte(host, ':'); port >= 0 {
		host = host[:port]
	}
	path = strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(path, "/"), "~"), "/")
	if host == "" || path == "" {
		return ""
	}
	return "https://" + host + "/" + path
}

// machineHelpers are git's own helpers, which hold whatever credential the machine has.
var machineHelpers = []string{"osxkeychain", "manager", "manager-core", "wincred", "libsecret", "gnome-keyring", "store", "cache", "netrc"}

func (g PushGate) noticeHelpers(cfg gitConfig, urls []string, who, role string) {
	keys := []string{"credential.helper"}
	for _, key := range kit.SortedKeys(cfg) {
		if key != keys[0] && strings.HasPrefix(key, "credential.") && strings.HasSuffix(key, ".helper") {
			keys = append(keys, key)
		}
	}
	var named []string
	for _, key := range keys {
		for _, h := range cfg[key] {
			if words := strings.FieldsFunc(strings.TrimSpace(h), func(r rune) bool { return r == ' ' || r == '\t' }); len(words) == 0 {
				continue
			} else if !slices.Contains(machineHelpers, strings.ToLower(words[0])) {
				return
			}
			named = append(named, h)
		}
	}
	shown := "none configured"
	if len(named) > 0 {
		shown = strings.Join(named, ", ")
	}
	fmt.Fprintf(g.Notices, "%s: NOTICE the push URL for %q is https (%s) but no App credential helper is configured in %s "+
		"(credential.helper: %s) — the push will authenticate with whatever ambient credential this machine holds, which may not be the "+
		"%s App. That is could-not-check, not a pass: configure the %s App's credential helper for this URL, or confirm the one in place "+
		"is it.\n", who, gateRemote, RedactURL(strings.Join(urls, ", ")), g.dir(), shown, role, role)
}
