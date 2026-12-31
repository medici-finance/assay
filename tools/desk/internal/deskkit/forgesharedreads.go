package deskkit

// forgesharedreads.go — puts the shared read layer (internal/forgereads) under every GitHub
// backend ResolveForge builds, and says which commands may take an answer another process fetched.
//
// EVERY resolved backend revalidates through the layer, stores what it reads and tells the rest of
// the host about its writes. TAKING another process's answer is for the commands of
// sharedReadCommands only: they read and report. Every other command, and every verb not named
// there, asks the forge each time, so a check before a write is always live. A command that writes
// after all goes live from that moment (forgereads.Process).

import (
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"sync"

	"github.com/medici-finance/assay/tools/desk/internal/credential"
	"github.com/medici-finance/assay/tools/desk/internal/forgereads"
)

// sharedReads names the verbs of one command that only read: those in only, or all but never.
type sharedReads struct{ only, never []string }

// sharedReadCommands is the whole list. A command on it with no `only` must make no forge write
// (TestSharedReadCommandsOnlyRead).
var sharedReadCommands = map[string]sharedReads{
	"deskboard":   {},
	"deskinbox":   {never: []string{"merge"}}, // merges as the person at the keyboard
	"deskmonitor": {},
	"deskread":    {},
	"issueboard":  {},
	"reviewloop":  {only: []string{"plan"}},
	"scanloop":    {only: []string{"plan"}},
	"verifyloop":  {only: []string{"plan"}},
	"fanoutloop":  {only: []string{"plan"}},
}

// mayShareReads says whether this invocation may take answers other processes fetched.
func mayShareReads(tool string, args []string) bool {
	s, ok := sharedReadCommands[tool]
	if !ok || slices.ContainsFunc(args, func(a string) bool { return slices.Contains(s.never, a) }) {
		return false
	}
	return len(s.only) == 0 || len(args) > 0 && slices.Contains(s.only, args[0])
}

// SharedReadDir is where the layer keeps its files. It is the directory deskboard's own cache had
// before the layer replaced it, so its old entries age out here.
func SharedReadDir() (string, error) {
	dir, err := StateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "deskboard-cache"), nil
}

func sharedReadTransport(next http.RoundTripper) http.RoundTripper {
	return forgereads.New(forgereads.Options{
		Next: next, Root: SharedReadDir, Identity: githubAdmissionOf,
		TryLock: TryLockExclusive, Unlock: UnlockFile, IsBusy: func(err error) bool { return errors.Is(err, ErrLockBusy) },
	})
}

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
