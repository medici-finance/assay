package main

import (
	"errors"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func scratchSecurity() (*windows.SECURITY_DESCRIPTOR, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	sid := user.User.Sid.String()
	return windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;OICI;FA;;;" + sid + ")")
}

func createScratch(path string) error {
	sd, err := scratchSecurity()
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	return windows.CreateDirectory(name, &sa)
}

// Scratch files inherit only this user's access. Inspect the pinned directory.
func verifyScratch(dir *os.Root) error {
	f, err := dir.Open(".")
	if err != nil {
		return err
	}
	sd, err := windows.GetSecurityInfo(windows.Handle(f.Fd()), windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	want, err := scratchSecurity()
	if err != nil {
		return err
	}
	if got := sd.String(); got == "" || got != want.String() {
		return errors.New("deskboard scratch does not have the expected owner-only ACL")
	}
	return nil
}
