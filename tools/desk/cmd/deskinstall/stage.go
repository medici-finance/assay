package main

// stage.go — MODE 4, what `cellctl upgrade` needs beside mode 3: a user fetches a pinned release
// once, checked like every install, and the root step then takes the same files. No file kept in
// the folder is trusted: whoever reads it compares its hash with the pin again, and a kept
// attestation counts only as far as it verifies.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
)

// kept is a folder of release files. With save it also puts there what it downloads.
type kept struct {
	dir      string
	pins     []pin
	save     bool
	progress io.Writer
	get      Fetcher // nil: the network
}

// fetch answers with the kept file when it is the pinned one, and else downloads. An attestation
// has no pin, so the kept one is only the answer where the network has none.
func (k kept) fetch(url string) ([]byte, error) {
	file := filepath.Join(k.dir, path.Base(url))
	for _, p := range k.pins {
		if assetURL(p) != url {
			continue
		}
		if b, err := readKept(file, maxAssetBytes); err == nil && sha256Hex(b) == p.sha256 {
			return b, nil
		}
		return k.download(url, file, maxAssetBytes)
	}
	b, err := k.download(url, file, releaseattest.MaxBundleBytes)
	if err != nil {
		if old, kerr := readKept(file, releaseattest.MaxBundleBytes); kerr == nil {
			return old, nil
		}
	}
	return b, err
}

func (k kept) download(url, file string, limit int64) ([]byte, error) {
	if k.get != nil {
		b, err := k.get(url)
		if err == nil && k.save {
			err = keep(file, b)
		}
		return b, err
	}
	if !k.save {
		return httpGet(url, limit)
	}
	resp, err := (&http.Client{Timeout: downloadTime}).Get(url)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: status %s", url, resp.Status)
	}
	b, err := readBounded(&counted{r: resp.Body, of: resp.ContentLength, name: path.Base(url), out: k.progress}, limit)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	return b, keep(file, b)
}

// keep puts b at file. What is there before, such as a link or a file without write permission, is
// replaced and never written to.
func keep(file string, b []byte) error {
	part := file + ".part"
	if err := os.Remove(part); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return errors.Join(os.WriteFile(part, b, 0o600), os.Rename(part, file))
}

// counted shows how far a large download is, on one line.
type counted struct {
	r       io.Reader
	n, of   int64
	name    string
	out     io.Writer
	written time.Time
}

func (c *counted) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	const mb = 1 << 20
	if c.of > 50*mb && (err == nil && time.Since(c.written) > time.Second || err == io.EOF) {
		c.written = time.Now()
		_, _ = fmt.Fprintf(c.out, "\r  %s: %d of %d MB", c.name, c.n/mb, c.of/mb)
		if err != nil {
			_, _ = fmt.Fprintln(c.out)
		}
	}
	return n, err
}

func readKept(file string, limit int64) ([]byte, error) {
	fi, err := os.Lstat(file)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a plain file", file)
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return readBounded(f, limit)
}

// stageRelease puts the release that pinFile names for platform into dir: its files as published
// in dir/assets, its programs in dir/bin. The programs are unpacked and checked anew every time.
func stageRelease(dir, pinFile, platform string, k kept, o Options) error {
	body, err := os.ReadFile(pinFile)
	if err != nil {
		return err
	}
	if k.pins, err = releasePins(body, platform); err != nil {
		return err
	}
	bin := filepath.Join(dir, "bin")
	k.dir, k.save = filepath.Join(dir, "assets"), true
	if err := os.RemoveAll(bin); err != nil {
		return err
	}
	if err := os.MkdirAll(k.dir, 0o700); err != nil {
		return err
	}
	o.DestDir, o.pins, o.noHooks, o.Fetch = bin, k.pins, true, k.fetch
	return installFn(o)
}

// place makes the install directory ready for an install by this mode. What is not safe to install
// into, because it is a link or others can write there, is set aside whole. Root reads, starts and
// brings back nothing in it, so the upgrade that finds such a folder has no way back. may is asked
// before that, while the programs are still where they were.
func (p *pinnedInstall) place(may func() error) error {
	if err := finishRebuild(filepath.Dir(p.bin)); err != nil {
		return err
	}
	for _, dir := range []string{filepath.Dir(p.bin), p.bin} {
		if deskkit.OwnToolsFolder(dir, p.owned) {
			continue
		}
		if _, err := os.Lstat(dir); err == nil {
			if err := may(); err != nil {
				return err
			}
			if dir == p.bin { // what is kept beside it is of an earlier upgrade; with the parent it goes along
				if err := os.RemoveAll(p.bin + beforeExt); err != nil {
					return err
				}
			}
			if err := p.setAside(dir); err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.Mkdir(dir, 0o755); err != nil {
			return err
		}
		if err := os.Chmod(dir, 0o755); err != nil { // whatever the caller's umask
			return err
		}
	}
	return nil
}

// setAside renames dir, whatever it is, to a name that nothing here reads. A link moves without what
// it leads to.
func (p *pinnedInstall) setAside(dir string) error {
	for n, to := 2, dir+".old"; ; n++ {
		if _, err := os.Lstat(to); errors.Is(err, os.ErrNotExist) {
			_, _ = fmt.Fprintf(p.stdout, "%s was not a folder that only root can change; it is %s now, and you may delete it\n", dir, to)
			return move(dir, to)
		} else if err != nil {
			return err
		}
		to = fmt.Sprintf("%s.old%d", dir, n)
	}
}

// beforeExt names the folder of the programs that the last exchange replaced. It was root's own
// install directory until then.
const beforeExt = ".before"

var renameDir = os.Rename // tests use another one

// move renames a folder. In a container one that comes with the image cannot be renamed (EXDEV); one
// that was made since then can.
func move(from, to string) error {
	err := renameDir(from, to)
	if errors.Is(err, syscall.EXDEV) {
		if err = rebuild(from); err == nil {
			err = renameDir(from, to)
		}
	}
	return err
}

const rebuiltExt = ".rebuilt"

// rebuild makes dir anew where it is, with hard links to the same files; it opens none and follows no link.
func rebuild(dir string) error {
	part := dir + ".part"
	if err := os.RemoveAll(part); err != nil {
		return err
	}
	if out, err := exec.Command("/bin/cp", "-al", dir, part).CombinedOutput(); err != nil {
		return fmt.Errorf("copying %s: %w: %s", dir, err, strings.TrimSpace(string(out)))
	}
	if err := os.Rename(part, dir+rebuiltExt); err != nil {
		return err
	}
	return finishRebuild(dir)
}

// finishRebuild also ends a rebuild that was cut off: a folder of this name is whole.
func finishRebuild(dir string) error {
	if _, err := os.Lstat(dir + rebuiltExt); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.Rename(dir+rebuiltExt, dir)
}

// exchange swaps the installed programs with those in other, in one step.
func (p *pinnedInstall) exchange(other string) error {
	err := p.swap(other, p.bin)
	if errors.Is(err, syscall.EXDEV) { // it comes with the image of the container; see move
		if err = rebuild(p.bin); err == nil {
			err = p.swap(other, p.bin)
		}
	}
	return err
}

// back exchanges the installed programs with those that the last upgrade replaced.
func (p *pinnedInstall) back() error {
	before := p.bin + beforeExt
	if !deskkit.OwnToolsFolder(before, p.owned) {
		return fmt.Errorf("nothing was exchanged: there are no earlier programs in %s that only root can change", before)
	}
	if err := p.exchange(before); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(p.stdout, "%s has the programs of before the upgrade\n", p.bin)
	return nil
}

// release asks the installed deskinstall, which place left only as a file of root's own, for its
// release; "" when there is none.
func (p *pinnedInstall) release() (string, error) {
	program := filepath.Join(p.bin, "deskinstall")
	if _, err := os.Lstat(program); errors.Is(err, os.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, "--version")
	cmd.Dir = "/"
	said, err := cmd.Output()
	for _, w := range strings.Fields(string(said)) {
		if tag, ok := strings.CutPrefix(w, "releaseTag="); err == nil && ok && reTag.MatchString(tag) {
			return tag, nil
		}
	}
	return "", fmt.Errorf("%s does not say which release it is (%v), so it cannot be told whether the pinned one is older; to install all the same, move it away: sudo mv %s %s.old", program, err, p.bin, p.bin)
}
