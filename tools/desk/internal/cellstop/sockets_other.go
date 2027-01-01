//go:build !darwin && !linux

package cellstop

func listeners([]int, string) map[int]string { return nil }
