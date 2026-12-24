package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func openForge(repo string) (forge.Forge, forge.Repo, error) {
	if !strings.Contains(repo, "/") {
		return nil, forge.Repo{}, kit.Unverifiable("bad repo "+repo, nil)
	}
	on := forge.RepoOf(repo)
	role, _, err := cred.SessionRole("deskroster")
	if err != nil {
		return nil, on, kit.Unverifiable("cannot resolve the deskroster App role to read "+repo+
			" — the roster's typed PR reads authenticate as a minted App token, never an ambient gh identity", err)
	}
	forge.Minter = func(role string, on forge.Repo) (string, error) {
		token, _, err := cred.RoleToken(role, on.Slug())
		return token, err
	}
	f, _, err := forge.Open(on, role)
	return f, on, err
}

// liveness asks the forge about every trusted login and prints a notice for each that is not what the roster expects.
func liveness(args []string) error {
	fs := flagSet("liveness", os.Stderr)
	repo := fs.String("repo", "", "OWNER/NAME — resolves a minted token to read GitHub with (host-level read, any configured repo works)")
	if asksHelp(args) {
		fmt.Println(livenessUsage)
		fs.SetOutput(os.Stdout)
		fs.PrintDefaults()
		return nil
	}
	if err := fs.Parse(args); err != nil {
		return kit.Refused("liveness: " + err.Error())
	}
	if fs.NArg() > 0 {
		return kit.Refusedf("refused: `liveness` takes no positional arguments (got %q)", fs.Arg(0))
	}
	if strings.TrimSpace(*repo) == "" {
		return kit.Refused("liveness requires --repo OWNER/NAME to resolve a minted token to read GitHub with")
	}
	cfg := kit.EffectiveConfig()
	if !cfg.Configured() {
		return kit.Refused("liveness: the roster is unconfigured — nothing was checked. " +
			"This is a refusal, not a clean 0-finding run: configure ASSAY_BLESS_LOGIN/ASSAY_TRUSTED_LOGINS " +
			"(or the equivalent config-home file) before running the liveness check.")
	}
	f, _, err := openForge(*repo)
	if err != nil {
		return kit.Unverifiable("liveness: cannot resolve a Forge for "+*repo, err)
	}
	ids := identities(cfg, forge.IsGitLab(f))
	notices := 0
	for _, id := range ids {
		if n := id.check(f); n != "" {
			notices++
			fmt.Println("NOTICE: " + n)
		}
	}
	fmt.Fprintf(os.Stderr, "liveness: %d identities, %d notices\n", len(ids), notices)
	return nil
}

// trusted is one login of the roster and the id it is pinned to, 0 without.
type trusted struct {
	source, login string
	id            int64
	gitlab        bool
}

func identities(cfg kit.Config, gitlab bool) (out []trusted) {
	if gitlab {
		for _, b := range cfg.BotIdents {
			if b.Forge == kit.ForgeGitLab {
				out = append(out, trusted{"bot", b.Slug, b.ID, true})
			}
		}
		slices.SortFunc(out, func(a, b trusted) int { return strings.Compare(a.login, b.login) })
		return out
	}
	for _, login := range kit.SortedKeys(cfg.Humans) {
		out = append(out, trusted{"human", login, cfg.Humans[login], false})
	}
	if cfg.Bless.Login != "" {
		out = append(out, trusted{"bless", cfg.Bless.Login, cfg.Bless.ID, false})
	}
	for _, login := range kit.SortedKeys(cfg.Bots) {
		out = append(out, trusted{"bot", login, cfg.Bots[login], false})
	}
	return out
}

func (t trusted) check(f forge.Forge) string {
	host, login := "GitHub", t.login
	if t.gitlab {
		host = "GitLab"
	} else if t.source == "bot" && !strings.HasSuffix(login, "[bot]") {
		login += "[bot]"
	}
	who := fmt.Sprintf("trusted %s login %q", t.source, t.login)
	a, err := forge.AccountOf(f, login)
	if errors.Is(err, forge.ErrNoAccount) && t.gitlab {
		return fmt.Sprintf("DELETED — %s returned no matching account on GitLab. login %q returned no matching GitLab account — it was pinned to id %d. "+
			"GitLab hides blocked, banned, and ldap_blocked accounts from a "+
			"non-admin token's user search entirely, so this means the account "+
			"was deleted, OR that it is blocked/banned/ldap_blocked and simply "+
			"hidden from this token — not distinguishable from this read alone", who, login, t.id)
	} else if errors.Is(err, forge.ErrNoAccount) {
		return fmt.Sprintf("DELETED — %s no longer exists on GitHub. login %q no longer resolves to any GitHub account — it was pinned to id %d",
			who, login, t.id)
	} else if err != nil {
		return fmt.Sprintf("could-not-check — %s: could not verify login %q against %s: %v", who, login, host, err)
	}
	state := strings.ToLower(strings.TrimSpace(a.State))
	switch {
	case t.id != 0 && a.ID != t.id:
		return fmt.Sprintf("RECLAIMED — %s now points at a DIFFERENT %s account. "+
			"login %q now resolves to id %d, not the pinned id %d — a DIFFERENT account now answers to this login", who, host, login, a.ID, t.id)
	case t.gitlab && state == "":
		return fmt.Sprintf("could-not-check — %s: login %q resolved on GitLab with no state field in the response — GitLab's users "+
			"API always reports one, so a missing state is treated as a partial/malformed "+
			"read, never as confirmation the account is active", who, login)
	case t.gitlab && state != "active":
		return fmt.Sprintf("SUSPENDED — %s is not active on its forge. login %q resolves to id %d, but its current forge-reported state is %q, not active — "+
			"never reported as alive", who, login, a.ID, state)
	case t.id == 0:
		return fmt.Sprintf("unpinned — %s: login %q currently resolves to id %d, but the roster pins no id for it — "+
			"identity continuity cannot be checked", who, login, a.ID)
	case !strings.EqualFold(a.Login, login):
		return fmt.Sprintf("renamed — %s: id %d (configured as login %q) now has canonical login %q", who, t.id, login, a.Login)
	}
	return ""
}
