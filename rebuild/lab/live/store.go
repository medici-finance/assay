package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Record has the fields of the comparer's Case (lab/tape/run.go), so a saved run replays as it is, plus what the live run did.
type Record struct {
	ID     string            `json:"id"`
	Tool   string            `json:"tool"`
	Args   []string          `json:"args"`
	Stdin  string            `json:"stdin,omitempty"`
	Env    map[string]string `json:"env,omitempty"`
	Commit string            `json:"commit,omitempty"`
	Dir    string            `json:"dir,omitempty"`
	Home   map[string]string `json:"home,omitempty"`
	Setup  string            `json:"setup,omitempty"`
	Source string            `json:"source"`
	Note   string            `json:"note,omitempty"`
	Clock  int64             `json:"clock,omitempty"`
	Tape   []Exchange        `json:"tape,omitempty"`
	Live   Live              `json:"live"`
}

// Live is what else is known of the real run.
type Live struct {
	Unpushed bool `json:"unpushed,omitempty"` // the checkout's commit is not on the remote
	Dirty    bool `json:"dirty,omitempty"`    // the checkout had local changes, which are not saved
	Omitted  int  `json:"omitted,omitempty"`  // settings files that were there and are not saved
	Tunnels  int  `json:"tunnels,omitempty"`  // how many other hosts the command reached; their traffic was not read
}

var repoName = regexp.MustCompile(`^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)+$`)

func install(args []string) error {
	if runtime.GOOS != "linux" {
		return errors.New("only Linux is supported; nothing was changed")
	}
	var real, shims, repos, hosts, days, most list
	for i := 0; i < len(args); i++ {
		f, ok := map[string]*list{"--real": &real, "--shim": &shims, "--repo": &repos, "--host": &hosts, "--days": &days, "--max": &most}[args[i]]
		if !ok {
			return fmt.Errorf("unknown option %q", args[i])
		}
		if err := f.take(args, &i); err != nil {
			return err
		}
	}
	if len(real) != 1 || len(shims) != 1 || len(repos) == 0 {
		return errors.New("install needs --real DIR, --shim DIR and at least one --repo OWNER/NAME")
	}
	c := Config{Hosts: append([]string{"api.github.com", "github.com"}, hosts...), Max: 200}
	d := 5
	for _, v := range []struct {
		in  list
		out *int
	}{{days, &d}, {most, &c.Max}} {
		if len(v.in) > 0 {
			n, err := strconv.Atoi(v.in[len(v.in)-1])
			if err != nil || n < 1 {
				return errors.New("--days and --max need a whole number above zero")
			}
			*v.out = n
		}
	}
	if d > 30 {
		return errors.New("--days is at most 30")
	}
	c.Until = time.Now().Add(time.Duration(d) * 24 * time.Hour).UTC().Truncate(time.Second)
	for _, r := range repos {
		if !repoName.MatchString(r) {
			return fmt.Errorf("%q is not OWNER/NAME", r)
		}
		c.Repos = append(c.Repos, strings.ToLower(r))
	}
	var err error
	if c.Real, err = filepath.Abs(real[0]); err != nil {
		return err
	}
	if c.Shim, err = filepath.Abs(shims[0]); err != nil {
		return err
	}
	if c.Real == c.Shim {
		return errors.New("the links need a directory of their own")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if self, err = filepath.EvalSymlinks(self); err != nil {
		return err
	}
	es, err := os.ReadDir(c.Real)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(c.Shim, 0o755); err != nil {
		return err
	}
	if old, _ := os.ReadDir(c.Shim); len(old) > 0 {
		for _, e := range old {
			if e.Type()&os.ModeSymlink == 0 && e.Name() != settings && e.Name() != realDir {
				return fmt.Errorf("%s holds files that are not links; choose an empty directory", c.Shim)
			}
		}
	}
	for _, d := range []string{"runs", "tmp"} {
		if err := os.MkdirAll(filepath.Join(store(), d), 0o700); err != nil {
			return err
		}
	}
	if c.Store, err = filepath.Abs(store()); err != nil {
		return err
	}
	if _, err := readSalt(); err != nil {
		b := make([]byte, 32)
		rand.Read(b)
		if err := replace(filepath.Join(store(), "salt"), b); err != nil {
			return err
		}
	}
	if err := os.Chmod(store(), 0o700); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(store(), "ON")); err != nil && !os.IsNotExist(err) {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	if err := replace(filepath.Join(c.Shim, realDir), []byte(c.Real)); err != nil {
		return err
	}
	for _, p := range []string{filepath.Join(store(), "config.json"), filepath.Join(c.Shim, settings)} {
		if err := replace(p, b); err != nil {
			return err
		}
	}
	n := 0
	for _, e := range es {
		p := filepath.Join(c.Real, e.Name())
		fi, err := os.Stat(p)
		if err != nil || !fi.Mode().IsRegular() || fi.Mode()&0o111 == 0 || strings.HasPrefix(e.Name(), "assay-record") || slices.Contains(never, e.Name()) {
			continue
		}
		l := filepath.Join(c.Shim, e.Name())
		if t, err := os.Readlink(l); err == nil && t == self {
			n++
			continue
		}
		if err := os.Symlink(self, l); err != nil {
			return err
		}
		n++
	}
	fmt.Printf("%d commands linked in %s. Recording is off.\nPut that directory first on PATH, then run: assay-record on\n", n, c.Shim)
	return nil
}

// unlink removes only links that point at this program.
func unlink(dir string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if self, err = filepath.EvalSymlinks(self); err != nil {
		return err
	}
	es, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	n := 0
	for _, e := range es {
		if t, err := os.Readlink(filepath.Join(dir, e.Name())); err == nil && t == self {
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
			n++
		}
	}
	os.Remove(filepath.Join(dir, settings))
	os.Remove(filepath.Join(dir, realDir))
	fmt.Printf("%d links removed. Take %s off PATH. Saved runs are still in %s.\n", n, dir, store())
	return nil
}

func keysOf[V any](m map[string]V) iter.Seq[string] { return maps.Keys(m) }

func saved(runs string) (ids []string) {
	m, _ := filepath.Glob(filepath.Join(runs, "*.json.gz"))
	for _, p := range m {
		ids = append(ids, strings.TrimSuffix(filepath.Base(p), ".json.gz"))
	}
	slices.Sort(ids)
	return ids
}

func load(p string) (Record, error) {
	var r Record
	b, err := os.ReadFile(p)
	if err != nil {
		return r, err
	}
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return r, err
	}
	return r, json.NewDecoder(z).Decode(&r)
}

func save(r Record, plain []byte) error {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	z.Write(plain)
	z.Close()
	p := filepath.Join(store(), "runs", r.ID+".json.gz")
	return replace(p, b.Bytes())
}

// replace writes a file so that nobody ever sees half of it.
func replace(p string, b []byte) error {
	t := p + ".part" + strconv.Itoa(os.Getpid())
	if err := os.WriteFile(t, b, 0o600); err != nil {
		os.Remove(t)
		return err
	}
	return os.Rename(t, p)
}

// note counts why a run was not saved. It holds a reason and nothing about the run.
func note(why string) {
	f, err := os.OpenFile(filepath.Join(store(), "log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		fmt.Fprintf(f, "%s\t%s\n", time.Now().UTC().Format(time.RFC3339), why)
		f.Close()
	}
}

func newID(tool string) string {
	b := make([]byte, 5)
	rand.Read(b)
	return tool + "-live-" + hex.EncodeToString(b)
}

// pack splits the runs at random, about one in three to the sealed archive, so nobody chooses what the builders may see.
func pack(runs, dir string) error {
	ids := saved(runs)
	if len(ids) == 0 {
		return errors.New("no saved runs")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	groups := map[string][]string{}
	for _, id := range ids {
		k := "builders"
		if n, err := rand.Int(rand.Reader, big.NewInt(3)); err != nil {
			return err
		} else if n.Int64() == 0 {
			k = "sealed"
		}
		groups[k] = append(groups[k], id)
	}
	for _, k := range []string{"builders", "sealed"} {
		p := filepath.Join(dir, k+".tar.gz")
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		z := gzip.NewWriter(f)
		t := tar.NewWriter(z)
		for _, id := range groups[k] {
			in, err := os.Open(filepath.Join(runs, id+".json.gz"))
			if err != nil {
				return err
			}
			fi, err := in.Stat()
			if err == nil {
				err = t.WriteHeader(&tar.Header{Name: id + ".json.gz", Mode: 0o600, Size: fi.Size()})
			}
			if err == nil {
				_, err = io.Copy(t, in)
			}
			in.Close()
			if err != nil {
				return err
			}
		}
		if err := errors.Join(t.Close(), z.Close(), f.Close()); err != nil {
			return err
		}
		fmt.Printf("%s: %d runs\n", p, len(groups[k]))
	}
	return nil
}
