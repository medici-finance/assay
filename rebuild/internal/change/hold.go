package change

import (
	"errors"
	"fmt"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// OpenDraft opens a draft pull request together with the thread that holds its merge, on a forge that has one. When
// only the second fails, the pull request is returned too.
func OpenDraft(f forge.Forge, repo forge.Repo, in forge.DraftChangeInput) (*forge.PullRef, error) {
	ref, err := f.CreateDraftChange(repo, in)
	if err != nil {
		return nil, err
	}
	if ref == nil || ref.Number <= 0 {
		return ref, kit.Unverifiable(fmt.Sprintf("could-not-check: the draft change opened on %s from %s came back with no number, so its "+
			"merge-hold marker thread could not be opened — the change may exist WITHOUT its server-side merge gate armed", repo.Slug(), in.Head), nil)
	}
	if _, err := f.OpenMergeHold(repo, ref.Number); err != nil && !errors.Is(err, forge.ErrHoldNotApplicable) {
		at := ref.URL
		if at == "" {
			at = fmt.Sprintf("change #%d in %s", ref.Number, repo.Slug())
		}
		return ref, kit.Unverifiable(fmt.Sprintf("%s was created, but opening its merge-hold marker thread failed: %v — the change exists "+
			"WITHOUT its server-side merge gate armed, and a ready-flip will refuse it. Open one by hand before the change is reviewed.", at, err), err)
	}
	return ref, nil
}
