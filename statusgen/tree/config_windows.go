package tree

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// canWrite are the access bits that let their holder change a file or who may change it.
const canWrite = windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA | windows.FILE_WRITE_EA | windows.FILE_WRITE_ATTRIBUTES |
	0x40 /* delete child */ | windows.DELETE | windows.WRITE_DAC | windows.WRITE_OWNER | windows.GENERIC_ALL | windows.GENERIC_WRITE

// ownFile refuses a roster someone else could have written. Whatever cannot be established refuses.
func ownFile(p string) error {
	sd, err := windows.GetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	if owner == nil || !owner.Equals(me.User.Sid) {
		return fmt.Errorf("%s does not belong to the user running this", p)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	if dacl == nil {
		return fmt.Errorf("%s can be written by anyone", p)
	}
	for i := range uint32(dacl.AceCount) {
		var a *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &a); err != nil {
			return fmt.Errorf("%s: access entry %d: %w", p, i, err)
		}
		switch a.Header.AceType {
		case windows.ACCESS_DENIED_ACE_TYPE:
			continue
		case windows.ACCESS_ALLOWED_ACE_TYPE:
		default:
			return fmt.Errorf("%s: access entry %d is of a kind this tool does not know", p, i)
		}
		sid := (*windows.SID)(unsafe.Pointer(&a.SidStart))
		if a.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 || uint32(a.Mask)&canWrite == 0 || sid.Equals(owner) ||
			sid.IsWellKnown(windows.WinLocalSystemSid) || sid.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
			continue
		}
		return fmt.Errorf("%s can be written by %s", p, sid)
	}
	return nil
}
