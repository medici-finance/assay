package ownfile

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func OwnedBy(path string, _ uint32) error {
	return fmt.Errorf("%s: the hotfix overlay is not supported on Windows", path)
}

// CheckRoster refuses a roster file, or its directory, that somebody else could have written.
// purpose is "read a roster" or "act on a file".
func CheckRoster(path string, _ os.FileInfo, purpose string) error {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("cannot read the Windows owner/DACL of %s — refusing to %s whose permissions cannot be established: %w", path, purpose, err)
	}
	var l acl
	if owner, _, err := sd.Owner(); err == nil && owner != nil {
		l.owner = owner.String()
	}
	if u, err := windows.GetCurrentProcessToken().GetTokenUser(); err == nil && u != nil && u.User.Sid != nil {
		l.user = u.User.Sid.String()
	}
	const system, administrators, everyone = "S-1-5-18", "S-1-5-32-544", "S-1-1-0"
	l.trusted = []string{system, administrators}
	dacl, _, err := sd.DACL()
	if err != nil {
		return fmt.Errorf("cannot establish a Windows DACL for %s — refusing to %s whose write access cannot be bounded: %w", path, purpose, err)
	}
	if dacl == nil { // no list at all lets everyone write
		l.entries = []ace{{sid: everyone, write: true}}
		return l.check(path)
	}
	for i := range dacl.AceCount {
		var raw *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, uint32(i), &raw); err != nil || raw == nil {
			return fmt.Errorf("cannot inspect Windows DACL entry %d for %s — refusing rather than reading past an unreadable ACE: %w", i, path, err)
		}
		e := ace{
			sid:         (*windows.SID)(unsafe.Pointer(&raw.SidStart)).String(),
			kind:        aceUnsupported,
			inheritOnly: raw.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0,
			write:       uint32(raw.Mask)&writeMask != 0,
		}
		switch raw.Header.AceType {
		case windows.ACCESS_ALLOWED_ACE_TYPE:
			e.kind = aceAllow
		case windows.ACCESS_DENIED_ACE_TYPE:
			e.kind = aceDeny
		}
		l.entries = append(l.entries, e)
	}
	return l.check(path)
}
