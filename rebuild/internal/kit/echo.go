package kit

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// EnvConfigEcho set to "full" always prints the whole roster; otherwise it is printed only when it changed.
const EnvConfigEcho = "ASSAY_CONFIG_ECHO"

const (
	echoPrefix  = "assay-config: "
	maskedInCI  = "masked in CI"
	echoMaxSize = 512
)

// DefaultCalloutTimeout bounds a policy callout when the roster sets no other limit.
const DefaultCalloutTimeout = 5 * time.Second

func ident(login string, id int64) string {
	if id == 0 {
		return login
	}
	return login + ":" + strconv.FormatInt(id, 10)
}

func or(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// EffectiveConfigLines is the roster as this process applied it, one line per key.
func (c Config) EffectiveConfigLines() []string {
	equals := func(k, v string) string { return k + "=" + v }
	joined := func(items []string) string { return strings.Join(items, ",") }
	repos := SortedPairs(c.Repos, func(r string, p RepoPolicy) string {
		if p.CIRequired {
			return r + ":ci:" + p.Visibility.String()
		}
		return r + ":no-ci:" + p.Visibility.String()
	})
	for _, owner := range c.RepoPatterns {
		repos = append(repos, owner+"/*")
	}
	roleEmails := joined(SortedPairs(c.GitLabRoleEmails, equals))
	if c.GitLabRoleEmailsProblem != "" {
		roleEmails = "(INVALID — not applied; every GitLab role refuses to stamp: " + c.GitLabRoleEmailsProblem + ")"
	}
	timeout := "(unset — " + DefaultCalloutTimeout.String() + ")"
	if c.OutboundCalloutTimeout != 0 {
		timeout = c.OutboundCalloutTimeout.String()
	}
	lines := []string{fmt.Sprintf(echoPrefix+"class=%s source=%s configured=%t", c.Class, c.Source, c.Configured())}
	for _, kv := range [][2]string{
		{EnvBlessLogin, or(ident(c.Bless.Login, c.Bless.ID), "(unset)")},
		{EnvTrustedLogins, joined(SortedPairs(c.Humans, ident))},
		{EnvStampTrustedLogins, joined(SortedPairs(c.StampLogins, ident))},
		{EnvTrustedBotSlugs, joined(SortedPairs(c.BotIdents, func(_ string, b BotIdentity) string {
			return string(b.Forge) + ":" + ident(b.Slug, b.ID)
		}))},
		{"role-bindings", or(joined(SortedPairs(c.RoleBots, equals)), "(none bound — every role-gated identity check REFUSES)")},
		{EnvAllowedRepos, or(joined(sorted(repos)), "(EMPTY — no repo is in scope: reads are COULD-NOT-CHECK, writes REFUSE)")},
		{EnvScanRepos, joined(c.ScanRepos)},
		{EnvHumanLoginMap, joined(SortedPairs(c.HumanLogins, equals))},
		{EnvOSUserLoginMap, joined(SortedPairs(c.OSUserLogins, equals))},
		{EnvRiskPathTriggersExtra, joined(c.RiskExtra)},
		{EnvRiskCallout, or(c.RiskCallout, "(unset — pattern classification only)")},
		{EnvRepoAliases, joined(SortedPairs(c.RepoAliases, func(r string, a RepoAlias) string { return r + "=" + a.Short + ":" + a.Product }))},
		{EnvRepoForges, joined(SortedPairs(c.RepoForges, equals))},
		{EnvReleaseRepo, or(c.ReleaseRepo, "(unset — the consumer's shipped default)")},
		{EnvWriteguardCallout, or(c.WriteguardCallout, "(unset — compiled generic indicators only)")},
		{EnvOutboundCallout, c.outboundCalloutEcho()},
		{EnvOutboundCalloutRequired, c.outboundRequiredEcho()},
		{EnvOutboundCalloutTimeout, timeout},
		{EnvContributorLedger, or(c.ContributorLedgerPath, "(unset — every identity not in the roster resolves unknown)")},
		{EnvGitLabSessionEmails, joined(c.GitLabSessionEmails)},
		{EnvGitLabRoleEmails, roleEmails},
	} {
		lines = append(lines, echoPrefix+kv[0]+"="+kv[1])
	}
	if len(c.AssertedHumans) > 0 {
		lines = append(lines, echoPrefix+EnvAssertedHumans+"="+strings.Join(SortedPairs(c.AssertedHumans, func(l string, id int64) string {
			return fmt.Sprintf("%s:%d (name check waived for %s)", l, id, strings.Join(sorted(c.AssertionUses[l]), ","))
		}), ", "))
	}
	if len(c.UnknownKeys) > 0 {
		lines = append(lines, echoPrefix+"unrecognised-keys="+joined(c.UnknownKeys)+" (IGNORED)")
	}
	for _, group := range []struct {
		label string
		items []string
	}{{"REFUSED — ", c.Problems}, {"DROPPED ", c.Dropped}, {"NOTICE — ", c.Notices}} {
		for _, item := range group.items {
			lines = append(lines, echoPrefix+group.label+item)
		}
	}
	return lines
}

func (c Config) outboundCalloutEcho() string {
	if c.OutboundCalloutProblem != "" {
		return strings.TrimSpace(c.OutboundCallout + " (INVALID — outward writes REFUSE: " + c.OutboundCalloutProblem + ")")
	}
	return or(c.OutboundCallout, "(unset — compiled outbound checks only)")
}

func (c Config) outboundRequiredEcho() string {
	raw := strings.TrimSpace(os.Getenv(EnvOutboundCalloutRequired))
	switch env := raw != ""; {
	case c.OutboundCalloutRequiredInvalid || env && !strings.EqualFold(raw, OutboundRequiredPublic):
		return "(INVALID — read as " + OutboundRequiredPublic + "; outward writes REFUSE until it is fixed)"
	case c.OutboundCalloutRequired && env:
		return OutboundRequiredPublic + " (roster and environment)"
	case c.OutboundCalloutRequired:
		return OutboundRequiredPublic + " (roster)"
	case env:
		return OutboundRequiredPublic + " (environment)"
	}
	return "(unset — a missing callout does not refuse)"
}

// echoInCI also masks: CI logs are often public, so they get key names and counts but no values.
func echoInCI() bool { return in(lower(os.Getenv("CI")), "true", "1") || InCI() }

func problemText(problems []string, sep string) string {
	s := strings.Join(problems, sep)
	if echoInCI() {
		return maskQuoted(s)
	}
	return s
}

func shownValue(v string) string {
	if echoInCI() {
		return "(" + maskedInCI + ")"
	}
	return v
}

func shownConfigLines(lines []string) []string {
	if !echoInCI() {
		return lines
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = maskEchoLine(l)
	}
	return out
}

func hasAnyPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func maskEchoLine(l string) string {
	body := strings.TrimPrefix(l, echoPrefix)
	if hasAnyPrefix(body, "class=", "unrecognised-keys=", "DROPPED ") {
		return l
	}
	if hasAnyPrefix(body, "REFUSED — ", "NOTICE — ") {
		return echoPrefix + maskQuoted(body)
	}
	key, val, _ := strings.Cut(body, "=")
	switch {
	case val == "", val == "(unset)", strings.HasSuffix(val, ")") && hasAnyPrefix(val, "(unset — ", "(none bound — ", "(EMPTY — "):
		return l
	case strings.HasPrefix(val, "(INVALID"):
		return echoPrefix + key + "=(INVALID — detail " + maskedInCI + ")"
	}
	n := 0
	for part := range strings.SplitSeq(val, ",") {
		if strings.TrimSpace(part) != "" {
			n++
		}
	}
	return fmt.Sprintf("%s%s=(%d entr(ies), %s)", echoPrefix, key, n, maskedInCI)
}

// maskQuoted replaces every Go-quoted string; an unterminated one hides the rest of the text.
func maskQuoted(s string) string {
	var b strings.Builder
	for {
		before, rest, quoted := strings.Cut(s, `"`)
		b.WriteString(before)
		if !quoted {
			return b.String()
		}
		b.WriteString(`"` + maskedInCI + `"`)
		end := 0
		for end < len(rest) && rest[end] != '"' {
			if rest[end] == '\\' {
				end++
			}
			end++
		}
		if end >= len(rest) {
			return b.String()
		}
		s = rest[end+1:]
	}
}

// EchoEffectiveConfig prints the roster in full when it is new or needs attention, else one line with its digest.
func EchoEffectiveConfig(w io.Writer) {
	c := EffectiveConfig()
	lines := c.EffectiveConfigLines()
	sum := ConfigDigest(lines)
	state := filepath.Join(filepath.Dir(ConfigHomePath()), "config-echo.state")
	mode := lower(os.Getenv(EnvConfigEcho))
	attention := len(c.Problems)+len(c.UnknownKeys)+len(c.Notices) > 0 || echoInCI() || !in(mode, "", "compact")
	if !attention && readEchoState(state) == sum {
		asserted := ""
		if n := len(c.AssertedHumans); n > 0 {
			asserted = fmt.Sprintf(" asserted=%d", n)
		}
		fmt.Fprintf(w, echoPrefix+"class=%s source=%s configured=%t digest=sha256:%s humans=%d bots=%d roles=%d repos=%d%s (full: %s=full)\n",
			c.Class, c.Source, c.Configured(), sum[:12], len(c.Humans), len(c.BotIdents), len(c.RoleBots),
			len(c.Repos)+len(c.RepoPatterns), asserted, EnvConfigEcho)
		return
	}
	var failed error
	for _, l := range shownConfigLines(lines) {
		_, err := fmt.Fprintln(w, l)
		failed = errors.Join(failed, err)
	}
	if !attention && failed == nil && !nullSink(w) {
		_ = replaceFile(state, ".config-echo-*", []byte("sha256:"+sum+"\n"))
	}
}

// EchoEffectiveConfigUnsurfaced prints the full roster and does not count as having shown it to a person.
func EchoEffectiveConfigUnsurfaced(w io.Writer) {
	for _, l := range shownConfigLines(EffectiveConfig().EffectiveConfigLines()) {
		fmt.Fprintln(w, l)
	}
}

// EchoConfigHelpNotice says on a help screen that the roster has trouble, without any value.
func EchoConfigHelpNotice(w io.Writer) {
	c := EffectiveConfig()
	if n := len(c.Problems); n > 0 {
		fmt.Fprintf(w, echoPrefix+"REFUSED — %d problem(s); values are not shown on a help screen, run the verb to see them\n", n)
	}
	if len(c.UnknownKeys) > 0 {
		fmt.Fprintf(w, echoPrefix+"unrecognised-keys=%s (IGNORED)\n", strings.Join(c.UnknownKeys, ","))
	}
	if n := len(c.Notices); n > 0 {
		fmt.Fprintf(w, echoPrefix+"NOTICE — %d roster entr(ies) not applied; run the verb to see them\n", n)
	}
}

// ConfigDigest identifies a rendering of the roster.
func ConfigDigest(lines []string) string { return Sha256Hex([]byte(strings.Join(lines, "\n") + "\n")) }

// UnsurfacedEchoEnv makes a child print its roster in full: nobody sees a child's echo, so it must not mark it seen.
func UnsurfacedEchoEnv(env []string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if !strings.HasPrefix(kv, EnvConfigEcho+"=") {
			out = append(out, kv)
		}
	}
	return append(out, EnvConfigEcho+"=full")
}

func nullSink(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok || runtime.GOOS == "windows" { // where every device looks like the null device
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return true
	}
	null, err := os.Stat(os.DevNull)
	return err == nil && os.SameFile(fi, null)
}

func readEchoState(path string) string {
	f, err := OpenRegular(path, false)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, echoMaxSize+1))
	sum, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "sha256:")
	if _, hexErr := hex.DecodeString(sum); err != nil || !ok || hexErr != nil || len(b) > echoMaxSize || len(sum) != 64 {
		return ""
	}
	return sum
}
