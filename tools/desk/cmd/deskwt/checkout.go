package main

// addCheckout is `git worktree add <args>`.
func addCheckout(dir string, args ...string) error {
	_, err := runGit(dir, append([]string{"worktree", "add"}, args...)...)
	return err
}
