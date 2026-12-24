//go:build !unix

package main

import "os"

// openState compares the open file with the one it looked at, as opening cannot refuse a link here.
func openState(file string) (*os.File, error) {
	fi, err := os.Lstat(file)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, errNotRegular
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	if held, err := f.Stat(); err != nil || !os.SameFile(fi, held) {
		f.Close()
		return nil, errReplaced
	}
	return f, nil
}
