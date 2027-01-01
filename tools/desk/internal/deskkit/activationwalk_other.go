//go:build !linux

package deskkit

// manifestLister lists one directory at a time; each scanning goroutine owns one.
type manifestLister struct{}

func newManifestLister() manifestLister { return manifestLister{} }

func (manifestLister) list(dir string) (manifestDir, error) { return listManifestDir(dir) }
