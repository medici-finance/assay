// Package staged holds what the controller and the in-pod helper agree on: paths,
// exit codes and the result messages the helper leaves for the kubelet to report.
package staged

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	// Helper is the in-pod program's path in the runner image.
	Helper = "/usr/local/bin/verifypod"
	// Volume is where the staging volume is mounted; Src, Mod and Fixtures are inside it.
	Volume   = "/stage"
	Src      = "src"
	Mod      = "mod"
	Fixtures = "fixtures"
	// Workspace is where the witness sees the sources.
	Workspace = "/src"
	// ExitInput means a declared input does not exist; any other failure is infrastructure.
	ExitInput = 20
	// CredentialDir holds the source token, in the source container only.
	CredentialDir = "/run/source-credential"
	// MessageFile is the kubelet's termination message path.
	MessageFile = "/dev/termination-log"
)

// Message is what a helper container reports. Error is set on failure.
type Message struct {
	Digest string   `json:"digest,omitempty"`
	Egress []string `json:"egress,omitempty"`
	Error  string   `json:"error,omitempty"`
}

// Digest covers every path, file content, link target and owner-execute bit under
// root. Other mode bits are left out because volume ownership handling may change them.
func Digest(root string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		kind, sum := "dir", ""
		switch {
		case d.IsDir():
		case d.Type()&fs.ModeSymlink != 0:
			kind = "link"
			if sum, err = os.Readlink(p); err != nil {
				return err
			}
		case d.Type().IsRegular():
			info, err := d.Info()
			if err != nil {
				return err
			}
			kind = "file"
			if info.Mode()&0o100 != 0 {
				kind = "exec"
			}
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			fh := sha256.New()
			_, err = io.Copy(fh, f)
			_ = f.Close()
			if err != nil {
				return err
			}
			sum = hex.EncodeToString(fh.Sum(nil))
		default:
			return fmt.Errorf("%s is not a file, directory or link", rel)
		}
		_, _ = fmt.Fprintf(h, "%s %q %q\n", kind, rel, sum)
		return nil
	})
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), err
}
