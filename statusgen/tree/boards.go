package tree

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Board is the state of the board in the checkout of another repository, whose briefs this one waits for.
type Board struct {
	Dir   string `json:"dir"`
	State string `json:"state,omitempty"`
	Why   string `json:"why,omitempty"` // why nobody can say later whether it is still so
}

// BoardAt is that state now: which files there are, how long each is and when it was written. It reads no
// file, so it is cheap next to reading the board.
func BoardAt(dir string) Board {
	b, h := Board{Dir: dir}, sha256.New()
	for _, part := range []string{streamsDir, archiveDir} {
		if err := walkBoard(h, filepath.Join(dir, part)); err != nil {
			b.Why = err.Error()
			return b
		}
	}
	b.State = hex.EncodeToString(h.Sum(nil))
	return b
}

func walkBoard(h hash.Hash, top string) error {
	return filepath.WalkDir(top, func(p string, _ fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p == top {
			_, _ = fmt.Fprintf(h, "%q is not there\n", p)
			return nil
		}
		if err != nil {
			return err
		}
		is, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if is.Mode()&fs.ModeSymlink != 0 {
			to, err := os.Stat(p)
			switch {
			case errors.Is(err, fs.ErrNotExist):
			case err != nil:
				return err
			case to.IsDir():
				return fmt.Errorf("%s is a link to a directory", p)
			default:
				is = to
			}
		}
		_, _ = fmt.Fprintf(h, "%q %v %d %d\n", p, is.Mode(), is.Size(), is.ModTime().UnixNano())
		return nil
	})
}

// Boards are the boards of other repositories that this tree was judged with. Options.Boards asks for them.
func (t *Tree) Boards() (out []Board) {
	for _, a := range t.Reg.Aliases {
		if a.board != nil {
			out = append(out, *a.board)
		}
	}
	slices.SortFunc(out, func(a, b Board) int { return strings.Compare(a.Dir, b.Dir) })
	return slices.Compact(out)
}

// OriginDigest tells two addresses of origin apart without showing one, which may hold a password. It is of
// what Load read, or of nothing when the caller named the repository.
func (t *Tree) OriginDigest() string { return digest(t.origin) }

// OriginNow is the same of root as it is now.
func OriginNow(ctx context.Context, root string) (string, error) {
	raw, err := git(ctx, root, "config", "--local", "--get", "remote.origin.url")
	if err != nil && !absent(err) {
		return "", err
	}
	return digest(string(raw)), nil
}
