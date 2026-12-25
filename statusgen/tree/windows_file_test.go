package tree

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeWindows is as much of golang.org/x/sys/windows as config_windows.go uses, with made-up files.
const fakeWindows = `package windows

import (
	"errors"
	"fmt"
	"unsafe"
)

const (
	FILE_WRITE_DATA           = 0x2
	FILE_APPEND_DATA          = 0x4
	FILE_WRITE_EA             = 0x10
	FILE_WRITE_ATTRIBUTES     = 0x100
	DELETE                    = 0x10000
	WRITE_DAC                 = 0x40000
	WRITE_OWNER               = 0x80000
	GENERIC_ALL               = 0x10000000
	GENERIC_WRITE             = 0x40000000
	SE_FILE_OBJECT            = 1
	OWNER_SECURITY_INFORMATION = 1
	DACL_SECURITY_INFORMATION  = 4
	ACCESS_ALLOWED_ACE_TYPE   = 0
	ACCESS_DENIED_ACE_TYPE    = 1
	INHERIT_ONLY_ACE          = 8
	WinLocalSystemSid           = 22
	WinBuiltinAdministratorsSid = 26
)

type SID struct{ ID uint32 }

func (s *SID) Equals(o *SID) bool        { return s.ID == o.ID }
func (s *SID) IsWellKnown(kind int) bool { return int(s.ID) == kind }
func (s *SID) String() string            { return fmt.Sprint("account ", s.ID) }

type ACE_HEADER struct {
	AceType, AceFlags uint8
	AceSize           uint16
}
type ACCESS_ALLOWED_ACE struct {
	Header   ACE_HEADER
	Mask     uint32
	SidStart uint32
}
type ACL struct {
	AceCount uint16
	aces     []*ACCESS_ALLOWED_ACE // nil: this one does not read
}
type File struct {
	By                         *SID
	List                       *ACL
	Unread, NoOwner, NoList    error
}

func (f *File) Owner() (*SID, bool, error) { return f.By, false, f.NoOwner }
func (f *File) DACL() (*ACL, bool, error)  { return f.List, false, f.NoList }

func List(aces ...*ACCESS_ALLOWED_ACE) *ACL { return &ACL{uint16(len(aces)), aces} }
func Ace(kind, flags uint8, mask, who uint32) *ACCESS_ALLOWED_ACE {
	return &ACCESS_ALLOWED_ACE{ACE_HEADER{kind, flags, 0}, mask, who}
}

var (
	Files = map[string]*File{}
	Me    error // why nobody knows who runs this
	_     unsafe.Pointer
)

func GetNamedSecurityInfo(p string, object, what int) (*File, error) {
	if object != SE_FILE_OBJECT || what != OWNER_SECURITY_INFORMATION|DACL_SECURITY_INFORMATION {
		return nil, errors.New("it asks for something else")
	}
	return Files[p], Files[p].Unread
}

type User struct{ User struct{ Sid *SID } }
type Token struct{}

func GetCurrentProcessToken() Token { return Token{} }
func (Token) GetTokenUser() (*User, error) {
	u := &User{}
	u.User.Sid = &SID{1}
	return u, Me
}
func GetAce(l *ACL, i uint32, to **ACCESS_ALLOWED_ACE) error {
	if *to = l.aces[i]; *to == nil {
		return errors.New("it does not read")
	}
	return nil
}
`

// 1 is who runs this, 22 the system, 26 the administrators, 7 somebody else and 9 everybody.
const windowsCases = `package main

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
)

func main() {
	me, other := &windows.SID{ID: 1}, &windows.SID{ID: 7}
	ace, list := windows.Ace, windows.List
	no := errors.New("no answer")
	mine := ace(0, 0, 0x1f01ff, 1)
	check := func(name string, f *windows.File, want string) {
		windows.Files["x"] = f
		got := ownFile("x")
		if (got == nil) != (want == "") || got != nil && !strings.Contains(got.Error(), want) {
			fmt.Printf("%s: %v, want %q\n", name, got, want)
		}
	}
	check("only mine", &windows.File{By: me, List: list(mine)}, "")
	check("the system and administrators", &windows.File{By: me, List: list(mine, ace(0, 0, 0x1f01ff, 22), ace(0, 0, 0x1f01ff, 26))}, "")
	check("everybody may read", &windows.File{By: me, List: list(mine, ace(0, 0, 0x1200a9, 9))}, "")
	check("another may not write", &windows.File{By: me, List: list(ace(1, 0, 0x1f01ff, 7), mine)}, "")
	check("only for files inside", &windows.File{By: me, List: list(mine, ace(0, 8, 0x1f01ff, 7))}, "")
	check("nobody may do anything", &windows.File{By: me, List: list()}, "")
	for _, bit := range []uint32{0x2, 0x4, 0x10, 0x40, 0x100, 0x10000, 0x40000, 0x80000, 0x10000000, 0x40000000} {
		check(fmt.Sprintf("another holds %#x", bit), &windows.File{By: me, List: list(mine, ace(0, 0, bit, 7))}, "can be written by account 7")
	}
	check("everybody may write", &windows.File{By: me, List: list(mine, ace(0, 0, 0x1f01ff, 9))}, "can be written by account 9")
	check("another, after one that is refused", &windows.File{By: me, List: list(ace(1, 0, 0x2, 7), ace(0, 0, 0x2, 7))}, "can be written by account 7")
	check("inherited", &windows.File{By: me, List: list(ace(0, 0x10, 0x2, 7))}, "can be written by account 7")
	check("no list", &windows.File{By: me}, "can be written by anyone")
	check("an entry of another kind", &windows.File{By: me, List: list(mine, ace(5, 0, 0, 7))}, "does not know")
	check("an entry that does not read", &windows.File{By: me, List: list(mine, nil)}, "access entry 1: it does not read")
	check("of another", &windows.File{By: other, List: list(mine)}, "does not belong to the user")
	check("of the administrators", &windows.File{By: &windows.SID{ID: 26}, List: list(mine)}, "does not belong to the user")
	check("no owner", &windows.File{List: list(mine)}, "does not belong to the user")
	check("nothing reads", &windows.File{By: me, List: list(mine), Unread: no}, "no answer")
	check("the owner does not read", &windows.File{By: me, List: list(mine), NoOwner: no}, "no answer")
	check("the list does not read", &windows.File{By: me, List: list(mine), NoList: no}, "no answer")
	windows.Me = no
	check("nobody knows who runs this", &windows.File{By: me, List: list(mine)}, "no answer")
	fmt.Println("all tried")
}
`

// On Windows a file that somebody else could have written is refused, and so is one about which that
// cannot be found out. The code is the real one, built here against made-up files and access lists.
func TestWhoMayWriteAFileOnWindows(t *testing.T) {
	code, err := os.ReadFile("config_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, text := range map[string]string{
		"go.mod":             "module app\n\ngo 1.25\n\nrequire golang.org/x/sys v0.0.0\n\nreplace golang.org/x/sys => ./sys\n",
		"sys/go.mod":         "module golang.org/x/sys\n\ngo 1.25\n",
		"sys/windows/all.go": fakeWindows,
		"main.go":            windowsCases,
		"own.go":             strings.Replace(string(code), "package tree\n", "package main\n", 1),
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "run", ".")
	cmd.Dir, cmd.Env = dir, append(os.Environ(), "GOWORK=off", "GOFLAGS=", "GOPROXY=off")
	if out, err := cmd.CombinedOutput(); err != nil || string(out) != "all tried\n" {
		t.Errorf("%v\n%s", err, out)
	}
}
