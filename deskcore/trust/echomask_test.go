package trust

import (
	"strings"
	"testing"
)

// Placeholder values only: each is a distinctive probe string that must never survive masking.
var echoProbeValues = []string{
	"probe-name-qx", "probe-login-qx", "probe-app-qx", "example-org/probe-repo-qx",
	"/opt/probe-callout-qx", "probe-bad-entry-qx",
}

func echoProbeBlock() []string {
	return []string{
		"assay-config: class=read-only source=environment configured=true",
		"assay-config: ASSAY_BLESS_LOGIN=probe-login-qx:9001",
		"assay-config: role-bindings=worker=probe-app-qx",
		"assay-config: ASSAY_ALLOWED_REPOS=example-org/probe-repo-qx:ci:public",
		"assay-config: ASSAY_HUMAN_LOGIN_MAP=probe-name-qx=probe-login-qx,other-qx=probe-login-qx",
		"assay-config: ASSAY_OS_USER_LOGIN_MAP=",
		"assay-config: ASSAY_RISK_CALLOUT=(unset — pattern classification only)",
		"assay-config: ASSAY_OUTBOUND_CALLOUT=/opt/probe-callout-qx (INVALID — outward writes REFUSE: x)",
		"assay-config: ASSAY_STREAM_CAP=(unset)",
		"assay-config: unrecognised-keys=ASSAY_FUTURE_KEY (IGNORED)",
		`assay-config: REFUSED — ASSAY_HUMAN_LOGIN_MAP: cannot parse entry "probe-bad-entry-qx" — expected name:login`,
		`assay-config: NOTICE — ASSAY_HUMAN_LOGIN_MAP: entry "probe-name-qx \"x\"" is NOT applied`,
		"assay-config: DROPPED ASSAY_BLESS_LOGIN — not applied: discarded with the refused roster",
		"assay-config: free text probe-name-qx with no key",
	}
}

// regression: #8360
func TestMaskEchoNoValue(t *testing.T) {
	in := echoProbeBlock()
	out := MaskEchoLines(in)
	if len(out) != len(in) {
		t.Fatalf("masking changed the line count: %d -> %d", len(in), len(out))
	}
	joined := strings.Join(out, "\n")
	for _, v := range echoProbeValues {
		if strings.Contains(joined, v) {
			t.Errorf("masked block still carries a configured value:\n%s", joined)
		}
	}
	for _, want := range []string{
		"assay-config: class=read-only source=environment configured=true",
		"assay-config: ASSAY_HUMAN_LOGIN_MAP=(2 entr(ies), masked in CI)",
		"assay-config: role-bindings=(1 entr(ies), masked in CI)",
		"assay-config: ASSAY_OS_USER_LOGIN_MAP=",
		"assay-config: ASSAY_RISK_CALLOUT=(unset — pattern classification only)",
		"assay-config: ASSAY_STREAM_CAP=(unset)",
		"assay-config: ASSAY_OUTBOUND_CALLOUT=(1 entr(ies), masked in CI)",
		"assay-config: unrecognised-keys=ASSAY_FUTURE_KEY (IGNORED)",
		`assay-config: REFUSED — ASSAY_HUMAN_LOGIN_MAP: cannot parse entry "masked in CI" — expected name:login`,
		`assay-config: NOTICE — ASSAY_HUMAN_LOGIN_MAP: entry "masked in CI" is NOT applied`,
		"assay-config: DROPPED ASSAY_BLESS_LOGIN — not applied: discarded with the refused roster",
		"assay-config: (line masked in CI)",
	} {
		if !strings.Contains(joined+"\n", want+"\n") {
			t.Errorf("masked block lacks line %q:\n%s", want, joined)
		}
	}
	if strings.Join(in, "\n") != strings.Join(echoProbeBlock(), "\n") {
		t.Error("MaskEchoLines modified its input")
	}
}

// regression: #8360
func TestMaskQuotedUnterminated(t *testing.T) {
	got := MaskQuotedSpans(`KEY: entry "probe-name-qx and the rest`)
	if strings.Contains(got, "probe-name-qx") {
		t.Fatalf("an unterminated quoted span leaked: %q", got)
	}
}

// regression: #8360
func TestEchoRunsInCI(t *testing.T) {
	for _, c := range []struct {
		ci, gha string
		want    bool
	}{
		{"", "", false}, {"true", "", true}, {"1", "", true}, {"", "true", true}, {"false", "false", false},
	} {
		env := map[string]string{"CI": c.ci, "GITHUB_ACTIONS": c.gha}
		if got := EchoRunsInCI(func(k string) string { return env[k] }); got != c.want {
			t.Errorf("CI=%q GITHUB_ACTIONS=%q: EchoRunsInCI()=%t, want %t", c.ci, c.gha, got, c.want)
		}
	}
}
