package cellscratch

import "testing"

func TestMachineIdentity(t *testing.T) {
	out := "+-o J314sAP  <class IOPlatformExpertDevice>\n    {\n      \"IOPlatformUUID\" = \"0A1B2C3D-0000-1111-2222-333344445555\"\n      \"model\" = <\"x\">\n"
	if got := platformUUID(out); got != "0A1B2C3D-0000-1111-2222-333344445555" {
		t.Fatalf("%q", got)
	}
	if platformUUID("nothing") != "" || hashMachine("") != "" || hashMachine("00000000000000000000000000000000") != "" || hashMachine("uninitialized") != "" {
		t.Fatal("a machine without an identity was given one")
	}
	if a, b := hashMachine("86bc6de5ee66085fd19c8d780ef28d86"), hashMachine("86bc6de5ee66085fd19c8d780ef28d87"); a == "" || a == b {
		t.Fatal(a, b)
	}
}
