package cellscratch

import (
	"strings"
	"testing"
)

func TestMachineIdentity(t *testing.T) {
	out := "+-o J314sAP  <class IOPlatformExpertDevice>\n    {\n      \"IOPlatformUUID\" = \"0A1B2C3D-0000-1111-2222-333344445555\"\n      \"model\" = <\"x\">\n"
	if got := platformUUID(out); got != "0A1B2C3D-0000-1111-2222-333344445555" {
		t.Fatalf("%q", got)
	}
	if platformUUID("nothing") != "" || hashMachine("") != "" || hashMachine(strings.Repeat("0", 32)) != "" || hashMachine("uninitialized") != "" {
		t.Fatal("a machine without an identity was given one")
	}
	one := strings.Repeat("ab12", 8)
	if a, b := hashMachine(one), hashMachine(one[:31]+"3"); a == "" || a == b {
		t.Fatal(a, b)
	}
}
