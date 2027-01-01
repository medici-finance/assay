package deskkit

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/medici-finance/assay/deskcore/hiderefs"
)

// WithheldRef stands in a stored record for a reference that the readers of its repository may
// not see.
const WithheldRef = hiderefs.Withheld

// hideRoster is what the roster tells hiderefs. statusgen's record.Readable reads the same keys.
func hideRoster() hiderefs.Roster {
	c := EffectiveConfig()
	repos := append([]string{c.HomeRepo, c.ReleaseRepo}, c.ScanRepos...)
	repos = slices.AppendSeq(repos, maps.Keys(c.Repos))
	repos = slices.AppendSeq(repos, maps.Keys(c.RepoForges))
	for _, owner := range c.RepoPatterns {
		repos = append(repos, owner+"/*")
	}
	return hiderefs.NewRoster(repos, gitlabAPIBaseOverride())
}

// HideReferences is hiderefs.Hide, which statusgen's writer uses too, for a caller that asks a
// forge which repositories are public.
func HideReferences(raw []byte, register string, visibility func(ForgeRepo) (string, error)) ([]byte, error) {
	var see hiderefs.Visibility
	if visibility != nil {
		see = func(slug string) (string, error) {
			cut := strings.LastIndexByte(slug, '/')
			return visibility(ForgeRepo{Owner: slug[:cut], Name: slug[cut+1:]})
		}
	}
	out, err := hiderefs.Hide(raw, register, hideRoster(), see)
	var unread *hiderefs.RegisterError
	switch {
	case errors.Is(err, hiderefs.ErrNotJSON):
		return nil, Refused("refused: " + err.Error())
	case errors.As(err, &unread):
		return nil, Unverifiable("could-not-check: "+err.Error(), err)
	}
	return out, err
}
