package deskkit

import (
	"sync"

	"github.com/medici-finance/assay/tools/desk/internal/credential"
)

// githubadmission.go — what a GitHub token of this process was granted, for what is kept on this
// machine: two callers that differ in it must never see each other's answers.

// githubAdmissions maps a token this process holds to what it was granted.
var githubAdmissions sync.Map

func githubAdmissionOf(token string) string {
	id, _ := githubAdmissions.Load(token)
	s, _ := id.(string)
	return s
}

// NoteGitHubTokenFile records which App, installation and permissions token was granted, from the
// files the credential provider keeps beside its cache at path. When they do not say so beyond
// doubt nothing is recorded, and the token's answers are kept for that token alone.
func NoteGitHubTokenFile(token, path string) {
	if id := credential.CachedAdmission(path, token); id != "" {
		githubAdmissions.Store(token, id)
	}
}
