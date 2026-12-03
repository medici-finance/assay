//go:build unix

package process

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"
)

type inheritCustody struct{ files []*os.File }
type inheritAdmission struct{ files []*os.File }

func (c inheritCustody) Admit([]string) (Admission, error) { return inheritAdmission(c), nil }
func (a inheritAdmission) Finish(bool) error               { return nil }
func (a inheritAdmission) Inherit() []*os.File             { return a.files }

// regression: #8133
func TestRunInheritsAdmissionFiles(t *testing.T) {
	rd, wr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rd.Close() }()
	r, err := New(inheritCustody{[]*os.File{wr}})
	if err != nil {
		t.Fatal(err)
	}
	// A grandchild, not only the direct child, writes to the inherited fd 3.
	code, uncertain, err := r.Run(context.Background(), []string{"/bin/sh", "-c", `/bin/sh -c 'echo ok >&3'`}, os.Environ(), "", io.Discard, io.Discard)
	_ = wr.Close()
	if code != 0 || uncertain || err != nil {
		t.Fatal(code, uncertain, err)
	}
	b, err := io.ReadAll(rd)
	if err != nil || strings.TrimSpace(string(b)) != "ok" {
		t.Fatalf("descendant did not inherit the admission's file: %q %v", b, err)
	}
	// Without an Inheritor the launch passes no extra descriptor.
	code, _, _ = testRunner().Run(context.Background(), []string{"/bin/sh", "-c", `echo x >&3`}, os.Environ(), "", io.Discard, io.Discard)
	if code == 0 {
		t.Fatal("fd 3 open without an inheriting admission")
	}
}
