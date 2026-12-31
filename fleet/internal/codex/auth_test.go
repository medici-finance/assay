package codex_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/codex"
	"github.com/medici-finance/assay/fleet/internal/fakes"
)

func TestRead(t *testing.T) {
	ai := &fakes.OpenAI{}
	good := ai.ChatGPT("kim")
	// change sets a field of the login, given by its path; nil takes it away.
	change := func(path string, v any) string {
		var f map[string]any
		_ = json.Unmarshal([]byte(good), &f)
		at := f
		steps := strings.Split(path, ".")
		for _, s := range steps[:len(steps)-1] {
			at = at[s].(map[string]any)
		}
		if at[steps[len(steps)-1]] = v; v == nil {
			delete(at, steps[len(steps)-1])
		}
		b, _ := json.Marshal(f)
		return string(b)
	}
	for name, c := range map[string]struct{ text, kind, err string }{
		"a ChatGPT login":             {good, codex.ChatGPT, ""},
		"an API key":                  {ai.Key("one"), codex.Key, ""},
		"an API key without a mode":   {`{"OPENAI_API_KEY":"Made-Up-Key-Number-1-of-kim"}`, codex.Key, ""},
		"with a key from the browser": {change("OPENAI_API_KEY", "Made-Up-Key-Number-1-of-kim"), codex.ChatGPT, ""},
		"of the right issuer":         {change("tokens.oauth_provenance", map[string]string{"issuer": "https://auth.openai.com"}), codex.ChatGPT, ""},
		"of another issuer":           {change("tokens.oauth_provenance", map[string]string{"issuer": "https://auth.openai.com.example.invalid"}), "", "not made by auth.openai.com"},
		"no JSON":                     {"auth", "", "no auth.json"},
		"nothing":                     {"{}", "", "neither"},
		"a key of another mode":       {`{"auth_mode":"agent","OPENAI_API_KEY":"Made-Up-Key-Number-1-of-kim"}`, "", "neither"},
		"two kinds":                   {change("auth_mode", "apikey"), "", "two kinds"},
		"several sessions":            {change("other_sessions", []string{"x"}), "", "more than one login"},
		"an agent's":                  {change("agent_identity", map[string]string{"a": "b"}), "", "only a ChatGPT login or an API key"},
		"no refresh token":            {change("tokens.refresh_token", nil), "", "no access token or no refresh token"},
		"an access token of no kind":  {change("tokens.access_token", "Made-Up-Access-Token-00001"), "", "whose it is"},
		"another account_id":          {change("tokens.account_id", "acct-bo"), "", "different accounts"},
		"a refresh token in words":    {change("tokens.refresh_token", "medici-finance/assay/fleet/internal"), "", "no access token or no refresh token"},
		"a key in words":              {`{"OPENAI_API_KEY":"the-name-of-a-branch-in-this-repository"}`, "", "does not look like one"},
		"a key twice, far inside":     {strings.Replace(good, "{", `{"x":[{"a":1,"A":2}],`, 1), "", "no auth.json"},
		"another name's case":         {strings.Replace(good, "{", `{"To\u212Aens":null,`, 1), "", "no auth.json"},
		"more after it":               {good + "{}", "", "no auth.json"},
		"nobody's":                    {change("tokens.id_token", "x"), "", "whose it is"},
		"far too long":                {good + strings.Repeat(" ", 256<<10), "", "no auth.json"},
	} {
		l, err := codex.Read(c.text)
		if (err == nil) != (c.err == "") || err != nil && !strings.Contains(err.Error(), c.err) || l.Kind != c.kind {
			t.Errorf("%s: %q %v", name, l.Kind, err)
		}
		if err != nil && strings.Contains(err.Error(), "made-up") {
			t.Errorf("%s: the error repeats a secret", name)
		}
	}
	first, _ := codex.Read(good)
	renewed, err := ai.Renew(good)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := codex.Read(renewed)
	other, _ := codex.Read(ai.ChatGPT("bo"))
	if first.Account != second.Account || first.Account == other.Account || first.Renews == second.Renews {
		t.Error("whose login it is does not follow from it")
	}
	if slices.Equal(first.Prints, second.Prints) || slices.ContainsFunc(first.Secrets, func(v string) bool { return strings.Contains(strings.Join(first.Prints, " "), v) }) {
		t.Error("the fingerprints")
	}
	if len(first.Secrets) != 3 || !slices.Contains(first.Secrets, first.Renews) {
		t.Errorf("%d secrets", len(first.Secrets))
	}
}
