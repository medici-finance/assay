package forge

// GitOnly is the git side alone, which is the same code on every forge.
func GitOnly(s Site, token TokenSource) Git {
	g := newGit(s, token)
	return &g
}
