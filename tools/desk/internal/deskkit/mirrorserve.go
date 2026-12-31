package deskkit

import "net/http"

// NewMirrorServingSource binds the incremental GitHub reads to one repository and
// one already issued token for the read-only serving process. It mints nothing and
// resolves no role. The roster alone says which forge serves the repository: the
// working directory's remote is not asked, because a server has no meaningful one.
//
// GitLab is refused. Its listing stamps carry fractions of a second that the stored
// copy does not keep in the forge's own spelling, so an answer read from the copy
// could differ from a direct read. A GitLab repository keeps today's direct reads.
//
// client is nil in production (the backend's own default transport).
func NewMirrorServingSource(repo ForgeRepo, token string, client *http.Client) (*MirrorReadSource, error) {
	if !ValidRepoSlug(repo.Slug()) || token == "" {
		return nil, Refused("a live-copy source needs one owner/name repository and an issued token")
	}
	res, err := resolveForgeKindWithHost(repo, "")
	if err != nil {
		return nil, err
	}
	if res.Kind != ForgeGitHub {
		return nil, Refused("the live copy serves GitHub repositories only; " + repo.Slug() + " is read directly")
	}
	backend, err := newStandaloneChangeBackend(ForgeGitHub, repo, token, "", client)
	if err != nil {
		return nil, err
	}
	return NewMirrorReadSource(ReadOnly(backend), res)
}
