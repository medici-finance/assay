package ownfile

import "fmt"

type aceKind int

const (
	aceAllow aceKind = iota
	aceDeny
	aceUnsupported
)

// ace is one entry of a Windows access list; inheritOnly entries do not bear on the object itself.
type ace struct {
	sid         string
	kind        aceKind
	inheritOnly bool
	inherited   bool
	write, read bool
}

type acl struct {
	owner, user string
	entries     []ace
	trusted     []string
}

// writeMask is every right that changes the data, the attributes, the owner or the list itself, or deletes.
const writeMask uint32 = 0x2 | 0x4 | 0x10 | 0x40 | 0x100 | 0x10000 | 0x40000 | 0x80000 | 0x10000000 | 0x40000000

// readMask is every right that lets the data, or the extended attributes that can hold it, out.
const readMask uint32 = 0x1 | 0x8 | 0x20 | 0x10000000 | 0x20000000 | 0x80000000

func (l acl) check(path string) error {
	switch {
	case l.owner == "":
		return fmt.Errorf("cannot determine the Windows owner of %s — refusing to read a roster whose ownership cannot be established", path)
	case l.user == "":
		return fmt.Errorf("cannot determine the invoking Windows user for %s — refusing to read a roster whose ownership cannot be established", path)
	case l.owner != l.user:
		return fmt.Errorf("roster config %s is owned by Windows SID %s, not by the invoking user (%s) — "+
			"refusing to take the trusted-identity list from a file this user does not own", path, l.owner, l.user)
	}
	trusted := map[string]bool{l.owner: true}
	for _, s := range l.trusted {
		trusted[s] = true
	}
	for i, e := range l.entries {
		switch {
		case e.kind == aceDeny:
		case e.kind == aceUnsupported:
			return fmt.Errorf("roster config %s has a Windows DACL entry (#%d) this tool cannot interpret — refusing rather than guessing its write scope", path, i)
		case e.write && !e.inheritOnly && !trusted[e.sid]:
			return fmt.Errorf("roster config %s grants write-capable Windows access to SID %s — "+
				"anything that can write it can name the accounts this tool trusts", path, e.sid)
		}
	}
	return nil
}
