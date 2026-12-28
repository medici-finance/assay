package runner

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/medici-finance/assay/statusgen/gowatch"
)

// began is the file beside gowatch.Notes that is empty until bash starts on the check. Without a
// word in it nothing was tested, whatever the exit: a launcher without its bash, a container tool
// that gave up and a folder that was never shown all end with a number too.
const began = "began"

// inFront is read by the shell of every check before the check. An image of its own may have no
// go, or not run this program; the check then goes without.
const inFront = `{ echo yes >"${BASH_ENV%/*}/` + began + `"; } 2>/dev/null
if "${BASH_ENV%/*}/` + gowatch.Name + `" version >/dev/null 2>&1; then export PATH="${BASH_ENV%/*}:$PATH"; fi
unset BASH_ENV
`

// watchGo puts this program in front of the check's go. dir is the check's own directory for it,
// which it sees at the place at.
func (s *session) watchGo(box Sandbox, dir, at string) (Mount, string, error) {
	m := Mount{Host: filepath.Join(s.dir, "gowatch"), At: filepath.Join(s.dir, "gowatch")}
	if box.Traits().OwnRoot {
		m.At = "/gowatch"
	}
	if _, err := os.Stat(m.Host); errors.Is(err, fs.ErrNotExist) {
		if err := errors.Join(os.Mkdir(m.Host, 0o755), copySelf(filepath.Join(m.Host, gowatch.Name))); err != nil {
			return m, "", err
		}
	}
	const file = "env"
	return m, "BASH_ENV=" + at + "/" + file, errors.Join(os.Mkdir(dir, 0o755),
		os.Symlink(filepath.Join(m.At, gowatch.Name), filepath.Join(dir, gowatch.Name)),
		os.WriteFile(filepath.Join(dir, gowatch.Notes), nil, 0o644),    //nolint:gosec // no secret
		os.WriteFile(filepath.Join(dir, began), nil, 0o644),            //nolint:gosec // no secret
		os.Chmod(filepath.Join(dir, began), 0o666),                     //nolint:gosec // the user inside may have another number
		os.WriteFile(filepath.Join(dir, file), []byte(inFront), 0o644)) //nolint:gosec // no secret
}

// A copy, since the directory of the program itself may hold what no check should see.
func copySelf(to string) error {
	from, err := os.Executable()
	if err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755) //nolint:gosec // it is a program
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}
