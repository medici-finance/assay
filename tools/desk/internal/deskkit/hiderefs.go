package deskkit

import (
	"errors"
	"strings"

	"github.com/medici-finance/assay/deskcore/hiderefs"
)

// WithheldRef stands in a stored record for a reference that the readers of its repository may
// not see.
const WithheldRef = hiderefs.Withheld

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
	out, err := hiderefs.Hide(raw, register, see)
	var unread *hiderefs.RegisterError
	switch {
	case errors.Is(err, hiderefs.ErrNotJSON):
		return nil, Refused("refused: " + err.Error())
	case errors.As(err, &unread):
		return nil, Unverifiable("could-not-check: "+err.Error(), err)
	}
	return out, err
}
