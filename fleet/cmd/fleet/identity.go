package main

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/fleet/internal/control"
	"github.com/medici-finance/assay/fleet/internal/forge"
)

var (
	slugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
)

const reviewerPrefix = "REVIEWER_"

// reviewer reads the account that approves pull requests: REVIEWER as "<app>:<account number>", as in the roster, with a forge credential
// of its own under the same prefix. It is nil if it is not set, and an error if it is the account that lands code: an approval says that
// somebody else looked.
func reviewer(forgeURL, gitURL, repo, principal string) (*control.Identity, error) {
	v := os.Getenv("REVIEWER")
	if v == "" {
		return nil, nil
	}
	slug, num, _ := strings.Cut(v, ":")
	id, err := strconv.ParseInt(num, 10, 64)
	if !slugRE.MatchString(slug) || err != nil || id <= 0 {
		return nil, errors.New("REVIEWER must be <app>:<account number>, as in the roster")
	}
	if !nameRE.MatchString(principal) {
		return nil, errors.New("FLEET_ON_BEHALF_OF must be the roster name (not the login) of the person the fleet works for")
	}
	for what, name := range map[string]string{"token": "FORGE_TOKEN", "App": "FORGE_APP_ID"} {
		if own := strings.TrimSpace(os.Getenv(reviewerPrefix + name)); own != "" && own == strings.TrimSpace(os.Getenv(name)) {
			return nil, fmt.Errorf("REVIEWER and the account that lands code have the same %s; they must be different accounts", what)
		}
	}
	tokens, err := forge.TokenFor(reviewerPrefix, forgeURL, repo)
	if err != nil {
		return nil, err
	}
	return &control.Identity{Login: slug + "[bot]", Forge: forge.NewGitHub(forgeURL, gitURL, tokens)}, nil
}
