package forge

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/medici-finance/assay/forgeread"
	"github.com/medici-finance/assay/statusgen/fact"
)

// Self asks deskread whose credential it reads the repository with. No token passes through here,
// and no flag, variable or git setting can answer in the forge's place. A nil do runs the installed
// read verb.
func Self(ctx context.Context, repo string, do func(ctx context.Context, name string, args ...string) ([]byte, error)) (fact.Actor, error) {
	if do == nil {
		do = run
	}
	var env struct {
		Schema int `json:"schema"`
		Repos  []struct {
			Repo string `json:"repo"`
			Self struct {
				Login string `json:"login"`
				ID    int64  `json:"id"`
				Type  string `json:"type"`
			} `json:"self"`
		} `json:"repos"`
		Partial []forgeread.Unavailable `json:"partial"`
	}
	raw, err := do(ctx, "deskread", "self", "--repo", repo)
	if err == nil {
		err = decode(raw, &env, &env.Schema)
	}
	if err != nil {
		return fact.Actor{}, err
	}
	for _, u := range env.Partial {
		return fact.Actor{}, errors.New(u.Reason)
	}
	if len(env.Repos) != 1 || !strings.EqualFold(env.Repos[0].Repo, repo) {
		return fact.Actor{}, errors.New("the forge named no account for this repository")
	}
	me := env.Repos[0].Self
	kind := map[string]string{"User": "human", "Bot": "app"}[me.Type]
	if me.Login == "" || me.ID <= 0 || kind == "" {
		return fact.Actor{}, fmt.Errorf("the forge named no whole account: login %q, id %d, type %q", me.Login, me.ID, me.Type)
	}
	return fact.Actor{Login: me.Login, UID: me.ID, Kind: kind}, nil
}
