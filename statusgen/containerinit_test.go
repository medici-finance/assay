package main

import (
	"slices"
	"strings"
	"testing"
)

// regression: #9215
func TestOpenPrintsInit(t *testing.T) {
	fx := newContainerFixture(t)
	putFile(t, fx.check, validCheck)
	ou, og := osGetuid, osGetgid
	// A root host prints no --user line; --init is printed on every host.
	osGetuid, osGetgid = func() int { return 0 }, func() int { return 0 }
	t.Cleanup(func() { osGetuid, osGetgid = ou, og })
	res, out := captureVerifyrunOut(t, fx.openArgs())
	if res.code != verifyrunExitPass || !strings.Contains(out, "container flags: --init\n") {
		t.Fatalf("open step: exit %d, want the --init flag:\n%s", res.code, out)
	}
}

// regression: #9215
func TestInContainerUsesInit(t *testing.T) {
	argv := composeDockerArgs(containerInvocation{pin: testPin(), root: "/r", inner: []string{"statusgen"}, uid: -1, gid: -1})
	image := slices.Index(argv, testPin().ref())
	if init := slices.Index(argv, "--init"); init < 0 || init > image {
		t.Fatalf("docker run has no --init before the image:\n%v", argv)
	}
}
