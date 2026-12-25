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

// identities reads the accounts that write evidence and approve pull requests: VERIFIER and REVIEWER as "<app>:<account number>",
// as in the roster, each with a forge credential of its own under the same prefix. One that is not set is nil. It is an error if
// two of the three accounts are the same: the tools that read the board trust these records because they are not.
func identities(forgeURL, gitURL, principal string) (verifier, reviewer *control.Identity, err error) {
	seen := map[string]string{}
	taken := func(prefix, what, value string) error {
		who := "the account that lands code"
		if prefix != "" {
			who = strings.TrimSuffix(prefix, "_")
		}
		if other, ok := seen[what+value]; ok && value != "" {
			return fmt.Errorf("%s and %s have the same %s; they must be different accounts", who, other, what)
		}
		seen[what+value] = who
		return nil
	}
	credential := func(prefix string) error {
		if tok := strings.TrimSpace(os.Getenv(prefix + "FORGE_TOKEN")); tok != "" {
			return taken(prefix, "token", tok)
		}
		return taken(prefix, "App", os.Getenv(prefix+"FORGE_APP_ID"))
	}
	if err := credential(""); err != nil {
		return nil, nil, err
	}
	read := func(name string) (*control.Identity, error) {
		v := os.Getenv(name)
		if v == "" {
			return nil, nil
		}
		slug, num, _ := strings.Cut(v, ":")
		id, nerr := strconv.ParseInt(num, 10, 64)
		if !slugRE.MatchString(slug) || nerr != nil || id <= 0 {
			return nil, fmt.Errorf("%s must be <app>:<account number>, as in the roster", name)
		}
		if !nameRE.MatchString(principal) {
			return nil, errors.New("FLEET_ON_BEHALF_OF must be the roster name (not the login) of the person the fleet works for")
		}
		if err := errors.Join(taken(name+"_", "name", slug), credential(name+"_")); err != nil {
			return nil, err
		}
		tokens, err := forge.TokenFor(name+"_", forgeURL)
		if err != nil {
			return nil, err
		}
		return &control.Identity{Login: slug + "[bot]", ID: id, Forge: forge.NewGitHub(forgeURL, gitURL, tokens)}, nil
	}
	v, err1 := read("VERIFIER")
	r, err2 := read("REVIEWER")
	return v, r, errors.Join(err1, err2)
}
