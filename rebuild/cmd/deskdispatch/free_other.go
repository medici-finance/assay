//go:build !darwin && !linux

package main

import "errors"

func freeBytes(string) (uint64, error) {
	return 0, errors.New("dispatch free-space measurement requires macOS or Linux")
}
