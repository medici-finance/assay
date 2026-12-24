package board

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

// enterOffline becomes the command after its first argument, once it is sure that no network can be reached. The caller
// names its own network namespace, so that a sandbox which did not open is noticed.
func enterOffline(args []string) (why string) {
	if len(args) < 2 {
		return "the helper needs the caller's network namespace id and a command"
	}
	if err := raiseLoopback(); err != nil {
		return fmt.Sprintf("could not bring lo up inside the network namespace: %v", err)
	}
	own, _ := os.Readlink("/proc/self/ns/net")
	all, err := net.Interfaces()
	if err != nil {
		return fmt.Sprintf("could not read the namespace's interfaces: %v", err)
	}
	if why, err := stillOnline(own, args[0], all); err != nil {
		return fmt.Sprintf("could not read the namespace's interfaces: %v", err)
	} else if why != "" {
		return why
	}
	path, err := exec.LookPath(args[1])
	if err != nil {
		return fmt.Sprintf("cannot resolve the row's shell %q: %v", args[1], err)
	}
	return fmt.Sprintf("exec of the row's shell failed: %v", syscall.Exec(path, args[1:], os.Environ()))
}

func stillOnline(own, outside string, all []net.Interface) (why string, err error) {
	switch own {
	case "":
		return fmt.Sprintf("cannot establish the network namespace identity (own=%q caller=%q)", own, outside), nil
	case outside:
		return "still in the caller's network namespace (" + own + ") — no isolated namespace was entered", nil
	}
	if outside == "" {
		return fmt.Sprintf("cannot establish the network namespace identity (own=%q caller=%q)", own, outside), nil
	}
	addresses := make([]int, len(all))
	for i, at := range all {
		has, err := at.Addrs()
		if err != nil {
			return "", err
		}
		addresses[i] = len(has)
	}
	raised := false
	for i, at := range all {
		up := at.Flags&net.FlagUp != 0
		switch {
		case at.Name == "lo" && at.Flags&net.FlagLoopback != 0:
			raised = up
		case up:
			return "interface " + at.Name + " is up inside the namespace — it is not isolated", nil
		case addresses[i] > 0:
			return fmt.Sprintf("interface %s carries %d address(es) inside the namespace — it is not isolated", at.Name, addresses[i]), nil
		}
	}
	if !raised {
		return "lo is not up inside the namespace after bringing it up", nil
	}
	return "", nil
}

func raiseLoopback() error {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	lo, err := unix.NewIfreq("lo")
	if err != nil {
		return err
	}
	if err := unix.IoctlIfreq(fd, unix.SIOCGIFFLAGS, lo); err != nil {
		return err
	}
	lo.SetUint16(lo.Uint16() | unix.IFF_UP)
	return unix.IoctlIfreq(fd, unix.SIOCSIFFLAGS, lo)
}
