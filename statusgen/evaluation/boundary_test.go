package evaluation

import (
	"bytes"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/deskcore/archtest"
)

// What a verdict is made of can start no process, open no file and reach no network, not even
// through a package it imports. Package io is allowed for its reader type alone.
func TestVerdictsReachNothingOutside(t *testing.T) {
	const module = "github.com/medici-finance/assay/statusgen"
	policy := archtest.Policy{
		Module:       module,
		Pure:         []string{module + "/evaluation", module + "/fact", module + "/workref"},
		ForbiddenStd: []string{"net/...", "os/exec", "plugin"},
		AllowedStd: strings.Fields("bytes cmp crypto/sha256 encoding/hex encoding/json errors fmt io maps path regexp " +
			"slices sort strconv strings time unicode unicode/utf8"),
	}
	var why bytes.Buffer
	list := exec.Command("go", "list", "-e", "-json", "-deps", "./evaluation", "./fact", "./workref")
	list.Dir, list.Stderr = "..", &why
	out, err := list.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, &why)
	}
	pkgs, err := archtest.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range archtest.Check(pkgs, policy) {
		t.Errorf("%s", v)
	}
	// The same graph with one planted helper two imports away.
	for _, bad := range []string{"os/exec", "net/http", "net", "os", "os/user", "syscall", "io/ioutil", "path/filepath", "golang.org/x/oauth2"} {
		planted := slices.Clone(pkgs)
		for i, p := range planted {
			if p.ImportPath == module+"/fact" {
				planted[i].Imports = append(slices.Clone(p.Imports), module+"/helper")
			}
		}
		planted = append(planted, archtest.Package{ImportPath: module + "/helper", Imports: []string{module + "/deeper"}},
			archtest.Package{ImportPath: module + "/deeper", Imports: []string{"strings", bad}})
		got := archtest.Check(planted, policy)
		want := []string{module + "/fact", module + "/helper", module + "/deeper", bad}
		if len(got) != 1 || !slices.Equal(got[0].Chain, want) {
			t.Errorf("a planted import of %s: %v, want the one chain %v", bad, got, want)
		}
	}
}
