package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// relaunch starts the lasting helper in a session of its own and leaves, so that it is no child of the command.
func relaunch(name string) {
	ownFiles() // the caller's locks and pipes must not live on in the helper
	self, err := os.Executable()
	if err != nil {
		os.Exit(1)
	}
	c := exec.Command(self, os.Args[1:]...)
	c.Args[0] = "assay-record"
	c.Env = append(slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, role+"=") }), role+"=serve "+strconv.Itoa(os.Getppid())+" "+name)
	c.SysProcAttr = detached
	c.ExtraFiles = []*os.File{os.NewFile(3, "ready"), os.NewFile(4, "begin")}
	if readsInput(name, os.Args[1:]) {
		c.ExtraFiles = append(c.ExtraFiles, os.NewFile(5, "input"))
	}
	if c.Start() != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

// serve passes on the traffic of one command, for as long as any process of that run exists, and then saves the run.
func serve(pid int, name string) {
	ownFiles() // nor in the git commands it runs
	out := os.NewFile(3, "ready")
	say := func(r ready) {
		b, _ := json.Marshal(r)
		out.Write(append(b, '\n'))
		out.Close()
	}
	c, err := readConfig()
	if err != nil {
		say(ready{Why: "no settings"})
		return
	}
	if count(name) >= c.Max {
		note("enough runs of this command")
		say(ready{Why: "enough"})
		return
	}
	r, err := prepare(c, name)
	if err != nil {
		note(err.Error())
		say(ready{Why: err.Error()})
		return
	}
	defer os.Remove(r.bundle)
	in := &limited{}
	if readsInput(name, os.Args[1:]) { // read beside the command, without moving its place in the file
		f := os.NewFile(5, "input")
		at, err := f.Seek(0, io.SeekCurrent)
		if err == nil {
			_, err = io.Copy(in, io.LimitReader(io.NewSectionReader(f, at, 1<<62), most+1))
		}
		f.Close()
		if err != nil {
			r.proxy.spoil("input that cannot be read")
		}
	}
	text, whole := in.get()
	why := ""
	if !whole {
		why = "too large"
	} else if !utf8.Valid(text) {
		why = "input that is not text"
	} else {
		why = r.foreign(string(text))
	}
	if why != "" {
		note(why)
		say(ready{Why: why})
		return
	}
	os.Chdir("/") // so that the command's directory is not held
	say(ready{ID: r.rec.ID, Addr: r.proxy.addr(), Bundle: r.bundle})
	// One byte, and then the end of the pipe: the command has taken the shim's place, under the same process number.
	if b, err := io.ReadAll(os.NewFile(4, "begin")); err != nil || len(b) != 1 {
		note("the command ran without the recorder")
		return
	}
	for alive(pid) {
		time.Sleep(20 * time.Millisecond)
	}
	for began := time.Now(); r.proxy.open.Load() > 0 || lingers(r.rec.ID, strings.TrimPrefix(r.proxy.addr(), "http://")); time.Sleep(250 * time.Millisecond) {
		if time.Since(began) > 10*time.Minute {
			r.proxy.spoil("a child kept running")
		}
	}
	r.proxy.close()
	yield()
	defer func() {
		if recover() != nil {
			note("the recorder failed")
		}
	}()
	if why := r.finish(in); why != "" {
		note(why)
	}
}

func alive(pid int) bool {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	i := bytes.LastIndexByte(b, ')')
	return i < 0 || i+2 >= len(b) || b[i+2] != 'Z' && b[i+2] != 'X'
}

func carries(pid int, id string) bool {
	b, _ := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
	return bytes.Contains(b, []byte(id))
}

// lingers reports whether some process still has this run in its environment, through the marker, the certificate file or the proxy's address.
func lingers(id, addr string) bool {
	es, _ := os.ReadDir("/proc")
	return slices.ContainsFunc(es, func(e os.DirEntry) bool {
		pid, err := strconv.Atoi(e.Name())
		return err == nil && pid != os.Getpid() && (carries(pid, id) || carries(pid, addr))
	})
}

func count(name string) int {
	m, _ := filepath.Glob(filepath.Join(store(), "runs", name+"-live-*.json.gz"))
	return len(m)
}

// finish cleans the run and saves it, or says why it did not. Only this process ever holds the uncleaned run.
func (r *recording) finish(in *limited) string {
	p, c, v := r.proxy, r.clean, &r.rec
	p.mu.Lock()
	defer p.mu.Unlock()
	stdin, _ := in.get()
	if p.bad != "" {
		return p.bad
	}
	for _, e := range p.seen { // what was minted during the run must be known before anything is cleaned
		e.learn(c)
	}
	if r.top != "" { // asked only now: what the command itself pushed can be fetched
		on, err := git(r.top, "branch", "-r", "--contains", v.Commit)
		v.Live.Unpushed = err != nil || on == ""
	}
	known := &nodes{}
	for i := range v.Args {
		v.Args[i] = c.text(v.Args[i])
	}
	v.Stdin = c.text(string(stdin))
	for _, m := range []map[string]string{v.Env, v.Home} {
		for k, s := range m {
			if s != "$LAB_TOKEN" {
				m[k] = c.text(s)
			}
		}
	}
	for _, e := range p.seen {
		if why := e.finish(r.cfg, c, known); why != "" {
			return why
		}
		v.Tape = append(v.Tape, e.Exchange)
	}
	v.Live.Tunnels = len(p.tunnels)
	if c.short {
		return "a secret too short to remove safely"
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "could not be written"
	}
	if c.leaks(b.Bytes()) {
		return "a secret or an unlisted repository was still there after cleaning"
	}
	if save(*v, b.Bytes()) != nil {
		return "could not be written"
	}
	return ""
}
