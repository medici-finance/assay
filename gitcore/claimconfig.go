package gitcore

import (
	"os"
	"regexp"
	"strconv"
	"strings"
)

// ClaimOriginURLs checks the same repository and worktree scopes as
// PinnedRemoteURLs. Only the in-process claim transport can also use a
// checkout launched with the paired HTTPS transport settings below.
// It never invokes Git credential helpers or uses these scopes as destinations.
func (r *Repo) ClaimOriginURLs() (local []string, pinned string, err error) {
	return r.pinnedRemoteURLs("origin", claimOrigin)
}

type remoteReader int

const (
	ordinaryRemote remoteReader = iota
	claimOrigin
)

// These are configuration key components, not URLs to fetch. Require two
// distinct HTTPS hosts and the same path. Exclude ports, userinfo, URL
// parameters, whitespace and control characters.
var claimScope = regexp.MustCompile(`^credential\.https://([a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)*)/([a-zA-Z0-9._/-]+)\.helper$`)

// pairedClaimTransport recognizes only two complete, ordered groups. In
// particular no slot can introduce a remote URL, rewrite, include or repository
// location. The helper binding is opaque: it is neither evaluated nor logged.
// This says nothing about safety for native Git transport or approval readers.
func pairedClaimTransport() bool {
	if os.Getenv("GIT_CONFIG_COUNT") != "10" {
		return false
	}
	if _, ok := os.LookupEnv("GIT_CONFIG"); ok {
		return false
	}
	if _, ok := os.LookupEnv("GIT_CONFIG_PARAMETERS"); ok {
		return false
	}
	first := claimScope.FindStringSubmatch(os.Getenv("GIT_CONFIG_KEY_0"))
	second := claimScope.FindStringSubmatch(os.Getenv("GIT_CONFIG_KEY_5"))
	if first == nil || second == nil || strings.EqualFold(first[1], second[1]) || first[2] != second[2] {
		return false
	}
	return claimTransportGroup(0, first[1]+"/"+first[2]) && claimTransportGroup(5, second[1]+"/"+second[2])
}

func claimTransportGroup(start int, scope string) bool {
	cred, http := "credential.https://"+scope+".", "http.https://"+scope+"."
	matches := func(index int, key, value string) bool {
		n := strconv.Itoa(start + index)
		got, ok := os.LookupEnv("GIT_CONFIG_VALUE_" + n)
		return ok && got == value && os.Getenv("GIT_CONFIG_KEY_"+n) == key
	}
	helper := strconv.Itoa(start + 1)
	return matches(0, cred+"helper", "") &&
		os.Getenv("GIT_CONFIG_KEY_"+helper) == cred+"helper" && os.Getenv("GIT_CONFIG_VALUE_"+helper) != "" &&
		matches(2, cred+"useHttpPath", "true") && matches(3, http+"proactiveAuth", "auto") &&
		matches(4, http+"followRedirects", "false")
}
