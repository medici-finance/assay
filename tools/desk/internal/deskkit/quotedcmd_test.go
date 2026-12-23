package deskkit

import (
	"errors"
	"strings"
	"testing"
)

// oddDirs are paths a shell splits or acts on when a printed command carries them bare.
var oddDirs = []string{"/w/a b", "/w/a;b"}

func wantIn(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("printed command lacks %q in:\n%s", w, got)
		}
	}
}

// regression: #9665
func TestSetPushURLQuoted(t *testing.T) {
	const target, old = "https://example.com/o/n.git", "git@example.com:o/n.git"
	two := map[string][]string{
		"remote.origin.pushurl":  {old, target},
		"remote.or;igin.pushurl": {old, target},
	}
	for _, dir := range oddDirs {
		git := "git -C '" + dir + "' "
		wantIn(t, setPushURLCommand(nil, dir, "origin", target, ""),
			git+"remote set-url --push origin "+target)
		wantIn(t, setPushURLCommand(nil, dir, "or;igin", target+";x", ""),
			git+"remote set-url --push 'or;igin' '"+target+";x'")
		wantIn(t, setPushURLCommand(two, dir, "or;igin", target, ""),
			git+"config --unset-all 'remote.or;igin.pushurl' && "+git+"remote set-url --push 'or;igin' "+target)
		wantIn(t, setPushURLCommand(two, dir, "origin", target, old),
			git+"remote set-url --push origin "+target+` '^git@example\.com:o/n\.git$'`)
		// The shaped placeholder is not a value: it stays as written.
		wantIn(t, setPushURLCommand(nil, dir, "origin", orSuggestHTTPS("", "origin"), ""),
			git+"remote set-url --push origin https://<host>/<owner>/<name>.git")
	}
}

// regression: #9665
func TestPushRefusalPathQuoted(t *testing.T) {
	t.Setenv("DESK_LOOP", "worker-desk")
	const https, ssh = "https://example.com/o/n.git", "git@example.com:o/n.git"
	for _, dir := range oddDirs {
		git := "git -C '" + dir + "' "

		// git resolves an SSH url that no configured rule explains.
		in := gateInput(t, configZ("remote.origin.url", https))
		in.Dir = dir
		in.PushURLs = func() (string, error) { return ssh, nil }
		err := CheckPushTransport(in)
		if err == nil {
			t.Fatal("want a refusal")
		}
		wantIn(t, err.Error(), "`"+git+`config --show-origin --get-regexp '^url\.'`+"`",
			git+"remote set-url --push origin ")

		// A rewrite rule the gate attributes.
		in = gateInput(t, configZ("remote.origin.url", https,
			"url.git@example.com:.insteadof", "https://example.com/"))
		in.Dir = dir
		in.PushURLs = func() (string, error) { return ssh, nil }
		if err = CheckPushTransport(in); err == nil {
			t.Fatal("want a refusal")
		}
		wantIn(t, err.Error(), git+"config --show-origin --get-all url.git@example.com:.insteadOf)",
			git+"config --show-origin --get-all url.git@example.com:.insteadOf).")

		// A rule whose key itself needs quoting.
		cfg := map[string][]string{"url.git@ex;ample.com:.insteadof": {"https://example.com/"}}
		wantIn(t, pushURLRemedy(cfg, dir, "origin", https, "", "worker", "", true),
			git+"config --show-origin --get-all 'url.git@ex;ample.com:.insteadOf').")
	}
}

// regression: #9665
func TestCommitEmailFixQuoted(t *testing.T) {
	withRoster(t, goldenRoster())
	emails := []string{
		"someone@example.com",
		pfAppIDEmail,
		pfBotUserID + "+another-app[bot]@users.noreply.github.com",
		"7+" + pfSlug + "[bot]@users.noreply.github.com",
		"", // nothing configured
	}
	for _, dir := range oddDirs {
		// The bot address carries `[bot]`, which zsh reads as a glob.
		want := "git -C '" + dir + "' config user.email '" + pfGoodEmail + "'"
		for _, email := range emails {
			p := okProbes()
			p.CommitEmail = func(string) (string, error) { return email, nil }
			c := checkCommitIdentity(p, pfRole, dir)
			if c.Remediation != want {
				t.Errorf("email %q: remediation = %q, want %q", email, c.Remediation, want)
			}
		}
	}
}

// regression: #9665
func TestAmbientListCmdQuoted(t *testing.T) {
	p := okProbes()
	p.CredHelperMatchesApp = func(Landing, string) (bool, string, error) { return false, "", errors.New("unreadable") }
	for _, dir := range oddDirs {
		c := checkAmbientTransport(p, Landing{Dir: dir, Remote: "or;igin"}, "/tmp/tok", "the worker App", "")
		git := "`git -C '" + dir + "' "
		wantIn(t, c.Remediation, git+`config --show-origin --get-regexp '^credential\.'`+"`",
			git+"remote get-url --push --all 'or;igin'`")
	}
}

// regression: #9665
func TestPinRemedyRootQuoted(t *testing.T) {
	for _, dir := range oddDirs {
		wantIn(t, PinRemedy("v1.0.2", "v1.0.1", dir, "reinstall"),
			"(upgrade-assay --root '"+dir+"' --to v1.0.2 --fetch)")
	}
}

// The lookup path ends in `[bot]`, which zsh reads as a glob.
//
// regression: #9665
func TestBotIdLookupQuoted(t *testing.T) {
	c := checkGitHubCommitIdentity(okProbes(), BotIdentity{Slug: pfSlug}, pfRole, "", "/w", "")
	wantIn(t, c.Remediation, "`gh api '/users/"+pfSlug+"[bot]'`")
}
