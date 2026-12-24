package ownfile

import (
	"fmt"
	"io/fs"
	"os"
	"slices"
)

// OwnerOnly refuses a credential file that others can read: mode 0600 on unix, the access list on Windows.
func OwnerOnly(path string, fi os.FileInfo) error { return ownerOnly(path, fi) }

// State says what is known about who can read a credential file just written.
type State int

const (
	Verified State = iota + 1
	Refused
	Inconclusive
)

func (s State) String() string {
	if s < Verified || s > Inconclusive {
		return fmt.Sprintf("CustodyState(%d)", int(s))
	}
	return [...]string{"verified", "refused", "inconclusive"}[s-Verified]
}

type Verdict struct {
	State State
	Err   error
}

// Classify is OwnerOnly for a caller that must tell a refusal from an answer that could not be had.
func Classify(path string) Verdict {
	fi, err := os.Lstat(path)
	switch {
	case err != nil:
		return Verdict{Inconclusive, fmt.Errorf("cannot read the metadata of custody file %s: %w", path, err)}
	case fi.Mode()&fs.ModeSymlink != 0:
		return Verdict{Refused, fmt.Errorf("custody path %s is a symbolic link, not the regular file this run wrote", path)}
	case !fi.Mode().IsRegular():
		return Verdict{Refused, fmt.Errorf("custody path %s is not a regular file", path)}
	}
	return classify(path, fi)
}

func (l acl) checkCustody(path string) error {
	switch {
	case l.owner == "":
		return fmt.Errorf("cannot determine the Windows owner of custody file %s — refusing to read a "+
			"credential whose ownership cannot be established", path)
	case l.user == "":
		return fmt.Errorf("cannot determine the invoking Windows user for custody file %s — refusing to read "+
			"a credential whose ownership cannot be established", path)
	case l.owner != l.user:
		return fmt.Errorf("custody file %s is owned by Windows SID %s, not by the invoking user (%s) — "+
			"refusing to read a credential from a file this user does not own", path, l.owner, l.user)
	}
	for i, e := range l.entries {
		who := e.sid
		if e.inherited {
			who += " (inherited from a parent folder)"
		}
		switch {
		case e.kind == aceUnsupported:
			return fmt.Errorf("custody file %s has a Windows DACL entry (#%d) this tool cannot "+
				"interpret — refusing rather than guessing its access scope", path, i)
		case e.kind == aceDeny || e.inheritOnly || e.sid == l.owner || slices.Contains(l.trusted, e.sid):
		case e.write:
			return fmt.Errorf("custody file %s grants write-capable Windows access to SID %s — "+
				"anything that can write it can substitute the credential this tool trusts", path, who)
		case e.read:
			return fmt.Errorf("custody file %s grants read-capable Windows access to SID %s — "+
				"a credential file must be readable only by its owner, matching the unix 0600 rule", path, who)
		}
	}
	return nil
}

// classify refuses only on what could be read; an entry that could not be read leaves the answer open.
func (l acl) classify(path string) Verdict {
	err := l.checkCustody(path)
	if err == nil {
		return Verdict{State: Verified}
	}
	if l.owner == "" || l.user == "" {
		return Verdict{Inconclusive, err}
	}
	known := l
	known.entries = slices.DeleteFunc(slices.Clone(l.entries), func(e ace) bool { return e.kind == aceUnsupported })
	if err := known.checkCustody(path); err != nil {
		return Verdict{Refused, err}
	}
	return Verdict{Inconclusive, err}
}
