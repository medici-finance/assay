//go:build !unix

package main

import "os"

func openOwnDir(string) (*os.File, error)              { return nil, nil }
func openIn(_ *os.File, path string) (*os.File, error) { return os.Open(path) }
