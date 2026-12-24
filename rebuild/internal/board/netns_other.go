//go:build !linux

package board

import "runtime"

func enterOffline([]string) string {
	return "the network-off sandbox is Linux-only and this host is " + runtime.GOOS
}
