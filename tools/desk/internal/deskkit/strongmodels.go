package deskkit

import "strings"

// CheckStrongModel refuses to call a runner strong whose model the owner did not list. The list is
// the owner's: no desk tool writes it, and the refusal says where it is.
func CheckStrongModel(model string) error {
	cfg := EffectiveConfig()
	if cfg.StrongModels.Has(model) {
		return nil
	}
	why := cfg.StrongModels.Missing(strings.TrimSpace(model))
	if r := cfg.Ext[extKeyNames[EnvStrongModels]]; r.Status == ExtInvalid {
		why += " (" + r.Reason + ")"
	}
	return Refused(why)
}

// ModelTier is the tier a run by this model may be recorded with.
func ModelTier(model string) string {
	if CheckStrongModel(model) != nil {
		return NoStrengthClaimTier
	}
	return ModelFloorTier
}
