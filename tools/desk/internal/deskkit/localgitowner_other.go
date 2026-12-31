//go:build !unix

package deskkit

// gitTrustsOwner is always false here: git compares more than a user id, so git is asked.
func gitTrustsOwner(string, int) bool { return false }
