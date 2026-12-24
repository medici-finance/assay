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
	l, err := readACL(path, purpose)
	if err != nil {
		return err
	}
	return l.check(path)
}

func readACL(path, purpose string) (l acl, err error) {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return acl{}, fmt.Errorf("cannot read the Windows owner/DACL of %s — refusing to %s whose permissions cannot be established: %w", path, purpose, err)
	}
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
		return acl{}, fmt.Errorf("cannot establish a Windows DACL for %s — refusing to %s whose write access cannot be bounded: %w", path, purpose, err)
	}
	if dacl == nil { // no list at all lets everyone write
		l.entries = []ace{{sid: everyone, write: true, read: true}}
		return l, nil
	}
	for i := range dacl.AceCount {
		var raw *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, uint32(i), &raw); err != nil || raw == nil {
			return acl{}, fmt.Errorf("cannot inspect Windows DACL entry %d for %s — refusing rather than reading past an unreadable ACE: %w", i, path, err)
		}
		e := ace{
			sid:         (*windows.SID)(unsafe.Pointer(&raw.SidStart)).String(),
			kind:        aceUnsupported,
			inheritOnly: raw.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0,
			inherited:   raw.Header.AceFlags&windows.INHERITED_ACE != 0,
			write:       uint32(raw.Mask)&writeMask != 0,
			read:        uint32(raw.Mask)&readMask != 0,
		}
		switch raw.Header.AceType {
		case windows.ACCESS_ALLOWED_ACE_TYPE:
			e.kind = aceAllow
		case windows.ACCESS_DENIED_ACE_TYPE:
			e.kind = aceDeny
		}
		l.entries = append(l.entries, e)
	}
	return l, nil
}

const actOnFile = "act on a file"

func ownerOnly(path string, _ os.FileInfo) error {
	l, err := readACL(path, actOnFile)
	if err != nil {
		return err
	}
	return l.checkCustody(path)
}

func classify(path string, _ os.FileInfo) Verdict {
	l, err := readACL(path, actOnFile)
	if err != nil {
		return Verdict{Inconclusive, err}
	}
	return l.classify(path)
}
