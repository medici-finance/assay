package comms

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// RemoveStale refuses anything but a local pipe. A pipe disappears with its gateway, so there is nothing to remove.
func RemoveStale(address string) error {
	name, ok := strings.CutPrefix(address, `\\.\pipe\`)
	if !ok || name == "" || strings.ContainsAny(name, `/\`) {
		return errors.New(`comms endpoint must be a local named pipe (\\.\pipe\name)`)
	}
	return nil
}

func currentUser() (*windows.SID, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return user.User.Sid, nil
}

// Listen opens a pipe that names this user as its owner and lets nobody else in.
func Listen(address string) (net.Listener, error) {
	if err := RemoveStale(address); err != nil {
		return nil, err
	}
	user, err := currentUser()
	if err != nil {
		return nil, err
	}
	sid := user.String()
	return winio.ListenPipe(address, &winio.PipeConfig{SecurityDescriptor: "O:" + sid + "D:P(A;;GA;;;" + sid + ")"})
}

func Dial(address string, timeout time.Duration) (net.Conn, error) {
	user, err := currentUser()
	if err != nil {
		return nil, err
	}
	if err := RemoveStale(address); err != nil {
		return nil, err
	}
	conn, err := winio.DialPipe(address, &timeout)
	if err != nil {
		return nil, err
	}
	if err := ownedBy(conn, user); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func ownedBy(conn net.Conn, want *windows.SID) error {
	f, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		return errors.New("comms endpoint handle unavailable; refusing an unverified pipe")
	}
	sd, err := windows.GetSecurityInfo(windows.Handle(f.Fd()), windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("comms endpoint owner unreadable: %w", err)
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil || !owner.Equals(want) {
		return errors.New("comms endpoint is not owned by the current user")
	}
	return nil
}
