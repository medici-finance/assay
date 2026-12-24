//go:build !unix

package main

import "strings"

func rootIdentity(at string) string { return "path:" + strings.ToLower(at) }
