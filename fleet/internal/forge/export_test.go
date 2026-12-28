package forge

import "strings"

// GitOnly is the git side alone, which is the same code on every forge.
func GitOnly(s Site, token TokenSource) Git {
	g := newGit(s, token)
	return &g
}

// OnGitHub connects to a repository on a GitHub at these addresses.
func OnGitHub(apiURL, gitURL, repo string, token TokenSource) Forge {
	f, err := New(Site{Kind: GitHub, API: apiURL, Git: strings.TrimRight(gitURL, "/"), Repo: repo}, token)
	if err != nil {
		panic(err)
	}
	return f
}
