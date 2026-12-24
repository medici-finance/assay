package change

import (
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func TestTrailerAbsentAppAnomaly(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv(kit.EnvConfigHome, t.TempDir())
	t.Setenv(kit.EnvBlessLogin, "ada:2001")
	t.Setenv(kit.EnvTrustedBotSlugs, "worker=github:example-worker:3006,reviewer=github:example-reviewer:3004")
	kit.SetToolClass(kit.ClassReadOnly)
	const worker = "Example-Worker[bot]"
	for _, c := range []struct {
		author, body string
		app, odd     bool
	}{
		{worker, "no link\n", true, true},
		{"app/example-reviewer", "no link\n", true, true},
		{worker, "Brief: s/04\n", true, false},
		{worker, "Issue: #123\n", true, false},
		{worker, "Brief: a/01\nBrief: b/02\n", true, false},
		{"example-worker", "no link\n", false, false},
		{"example-verifier[bot]", "no link\n", false, false},
		{"ada", "no link\n", false, false},
		{"", "no link\n", false, false},
	} {
		if app, odd := kit.AuthorIsRoleApp(c.author), TrailerAbsentAppAnomaly(c.author, c.body); app != c.app || odd != c.odd {
			t.Errorf("%q, %q: app %v, anomaly %v", c.author, c.body, app, odd)
		}
	}
	t.Setenv(kit.EnvBlessLogin, "")
	t.Setenv(kit.EnvTrustedBotSlugs, "")
	kit.SetToolClass(kit.ClassReadOnly)
	if kit.AuthorIsRoleApp(worker) {
		t.Error("an App without a roster")
	}
}
