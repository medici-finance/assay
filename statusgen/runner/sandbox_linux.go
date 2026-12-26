package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// helperName is argv[0] of this same program when it is started as the first process of a
// sandbox. The check is in init, so a program that imports the package cannot forget it.
const helperName = "statusgen-sandbox-helper"

func init() {
	if len(os.Args) == 1 && os.Args[0] == helperName {
		os.Exit(helperMain())
	}
}

// Fixed descriptors of the helper: the order in, the report out.
const (
	fdOrder  = 3
	fdReport = 4
)

type order struct {
	Spec
	Contain bool // build the private root and network; otherwise only own the processes
	Offline bool // refuse unless the network is loopback only
	HostNet string
}

// report is the only thing the parent believes about the check. The check itself never
// holds this descriptor, so it cannot write one.
type report struct {
	Refused string `json:"refused,omitempty"`
	Ran     bool   `json:"ran"`
	Exit    int    `json:"exit"`
}

// Netns runs a check in its own user, network, process and mount namespaces: loopback only,
// a private root holding system directories read-only plus the check's own files, no
// capabilities, and no process that outlives it.
type Netns struct{}

func (Netns) Name() string   { return "netns" }
func (Netns) Traits() Traits { return Traits{Offline: true, Layers: true, OwnRoot: true} }

func (n Netns) Ready(ctx context.Context) error {
	o := n.Exec(ctx, Spec{Argv: []string{shell, "-c", "exit 0"}, Dir: "/"})
	if o.Blocked != nil {
		return errors.New(o.Blocked.Ref)
	}
	if o.Exit != 0 {
		return fmt.Errorf("the sandbox probe exited %d", o.Exit)
	}
	return nil
}

func (Netns) Exec(ctx context.Context, s Spec) Outcome {
	hostNet, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		return Outcome{Exit: -1, Blocked: environment("cannot name the host network namespace: %v", err)}
	}
	uid, gid := os.Getuid(), os.Getgid()
	attr := &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWUSER | syscall.CLONE_NEWNET | syscall.CLONE_NEWPID |
			syscall.CLONE_NEWNS | syscall.CLONE_NEWIPC | syscall.CLONE_NEWUTS,
		// Never uid 0 inside: file modes then mean to the check what they mean to a user.
		UidMappings: []syscall.SysProcIDMap{{ContainerID: orPlain(uid), HostID: uid, Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: orPlain(gid), HostID: gid, Size: 1}},
		// For building the root only; all are gone before the check starts.
		AmbientCaps: []uintptr{unix.CAP_SYS_ADMIN, unix.CAP_NET_ADMIN, unix.CAP_DAC_OVERRIDE},
		Setpgid:     true,
		Pdeathsig:   syscall.SIGKILL,
	}
	return runHelper(ctx, order{Spec: s, Contain: true, Offline: true, HostNet: hostNet}, attr, syscall.SIGKILL)
}

func orPlain(id int) int {
	if id == 0 {
		return 1000
	}
	return id
}

func execReaped(ctx context.Context, s Spec, offline bool) Outcome {
	attr := &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
	return runHelper(ctx, order{Spec: s, Offline: offline}, attr, syscall.SIGTERM)
}

func runHelper(ctx context.Context, o order, attr *syscall.SysProcAttr, stop syscall.Signal) Outcome {
	fail := func(err error) Outcome {
		return Outcome{Exit: -1, Blocked: environment("could not set up the sandbox: %v", err)}
	}
	body, err := json.Marshal(o)
	if err != nil {
		return fail(err)
	}
	orderR, orderW, err := os.Pipe()
	if err != nil {
		return fail(err)
	}
	defer func() { _ = orderR.Close() }()
	reportR, reportW, err := os.Pipe()
	if err != nil {
		_ = orderW.Close()
		return fail(err)
	}
	defer func() { _ = reportR.Close() }()
	cmd := &exec.Cmd{Path: "/proc/self/exe", Args: []string{helperName}, Env: []string{}, Dir: "/",
		ExtraFiles: []*os.File{orderR, reportW}, SysProcAttr: attr}
	go func() {
		_, _ = orderW.Write(body)
		_ = orderW.Close()
	}()
	got := make(chan report, 1)
	go func() {
		var r report
		b, _ := io.ReadAll(io.LimitReader(reportR, 1<<16))
		_ = json.Unmarshal(b, &r)
		got <- r
	}()
	res := proc{cmd: cmd, stop: func() { _ = cmd.Process.Signal(stop) }, after: func() { _ = reportW.Close() }}.run(ctx)
	r := <-got
	switch {
	case res.Blocked != nil:
	case r.Refused != "":
		res = Outcome{Exit: -1, Blocked: environment("sandbox refused: %s", r.Refused)}
	case !r.Ran:
		res.Exit, res.Blocked = -1, environment("the sandbox ended without reporting the check's exit")
	default:
		res.Exit = r.Exit
	}
	return res
}

// ---- inside the helper ----

func helperMain() int {
	runtime.LockOSThread() // capabilities belong to the thread that will fork the check
	syscall.CloseOnExec(fdOrder)
	syscall.CloseOnExec(fdReport)
	out := os.NewFile(fdReport, "report")
	say := func(r report) int {
		_ = json.NewEncoder(out).Encode(r)
		return 0
	}
	var o order
	if err := json.NewDecoder(os.NewFile(fdOrder, "order")).Decode(&o); err != nil {
		return say(report{Refused: "unreadable order: " + err.Error()})
	}
	if err := o.enter(); err != nil {
		return say(report{Refused: err.Error()})
	}
	code, err := o.runAndReap()
	if err != nil {
		return say(report{Refused: err.Error()})
	}
	return say(report{Ran: true, Exit: code})
}

func (o order) enter() error {
	if o.Contain {
		if err := loopbackUp(); err != nil {
			return fmt.Errorf("loopback: %w", err)
		}
		own, err := os.Readlink("/proc/self/ns/net")
		if err != nil || own == o.HostNet || o.HostNet == "" {
			return fmt.Errorf("not in a network namespace of its own (%s, %v)", own, err)
		}
	}
	if o.Offline {
		ifs, err := interfaces()
		if err != nil {
			return err
		}
		if why := onlyLoopback(ifs); why != "" {
			return errors.New(why)
		}
	}
	if o.Contain {
		if err := o.privateRoot(); err != nil {
			return err
		}
		if err := unix.Prctl(unix.PR_CAP_AMBIENT, unix.PR_CAP_AMBIENT_CLEAR_ALL, 0, 0, 0); err != nil {
			return fmt.Errorf("drop capabilities: %w", err)
		}
		return unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0)
	}
	return unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0)
}

type iface struct {
	Name     string
	Loopback bool
	Up       bool
	Addrs    int
}

func interfaces() ([]iface, error) {
	list, err := net.Interfaces()
	if err != nil {
		return nil, fmt.Errorf("list interfaces: %w", err)
	}
	var out []iface
	for _, i := range list {
		addrs, err := i.Addrs()
		if err != nil {
			return nil, fmt.Errorf("addresses of %s: %w", i.Name, err)
		}
		out = append(out, iface{i.Name, i.Flags&net.FlagLoopback != 0, i.Flags&net.FlagUp != 0, len(addrs)})
	}
	return out, nil
}

// onlyLoopback tolerates the tunnel devices a kernel creates down and unaddressed.
func onlyLoopback(ifs []iface) string {
	lo := false
	for _, i := range ifs {
		switch {
		case i.Loopback:
			lo = lo || i.Up
		case i.Up || i.Addrs > 0:
			return "interface " + i.Name + " could reach off the machine"
		}
	}
	if !lo {
		return "loopback is not up"
	}
	return ""
}

func loopbackUp() error {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(fd) }()
	ifr, err := unix.NewIfreq("lo")
	if err != nil {
		return err
	}
	if err := unix.IoctlIfreq(fd, unix.SIOCGIFFLAGS, ifr); err != nil {
		return err
	}
	ifr.SetUint16(ifr.Uint16() | unix.IFF_UP)
	return unix.IoctlIfreq(fd, unix.SIOCSIFFLAGS, ifr)
}

// privateRoot builds a new root on a tmpfs and moves into it. Anything not placed there does
// not exist for the check: home directories, sockets under /run, other checkouts.
func (o order) privateRoot() error {
	step := func(what string, err error) error {
		if err == nil {
			return nil
		}
		return fmt.Errorf("%s: %w", what, err)
	}
	if err := unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, ""); err != nil {
		return step("private mounts", err)
	}
	// Built where nothing that a check is shown can live.
	const root = "/sys"
	if err := unix.Mount("tmpfs", root, "tmpfs", unix.MS_NOSUID|unix.MS_NODEV, "mode=0755"); err != nil {
		return step("root", err)
	}
	for _, d := range systemDirs {
		if err := bindInto(root, d, d); err != nil {
			return step("bind "+d, err)
		}
	}
	writable := []string{"/tmp", "/run", "/var/tmp", "/dev/shm"}
	for _, d := range writable {
		if err := mountAt(root, d, "tmpfs", "tmpfs", unix.MS_NOSUID|unix.MS_NODEV, ""); err != nil {
			return step("tmpfs "+d, err)
		}
	}
	for _, m := range o.Mounts {
		if m.Write {
			writable = append(writable, m.At)
		}
		if m.Seed != "" {
			if err := seedOver(root, m); err != nil {
				return step("layer over "+m.Seed, err)
			}
			continue
		}
		if err := bindInto(root, m.Host, m.At); err != nil {
			return step("bind "+m.Host, err)
		}
	}
	if err := mountAt(root, "/proc", "proc", "proc", unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, ""); err != nil {
		return step("proc", err)
	}
	ro := unix.MountAttr{Attr_set: unix.MOUNT_ATTR_RDONLY}
	if err := unix.MountSetattr(unix.AT_FDCWD, root, unix.AT_RECURSIVE, &ro); err != nil {
		return step("read-only root", err)
	}
	rw := unix.MountAttr{Attr_clr: unix.MOUNT_ATTR_RDONLY}
	for _, d := range writable {
		if err := unix.MountSetattr(unix.AT_FDCWD, filepath.Join(root, d), 0, &rw); err != nil {
			return step("writable "+d, err)
		}
	}
	if err := unix.Chdir(root); err != nil {
		return err
	}
	if err := unix.PivotRoot(".", "."); err != nil {
		return step("pivot", err)
	}
	if err := unix.Unmount(".", unix.MNT_DETACH); err != nil {
		return step("detach the host root", err)
	}
	return unix.Chdir("/")
}

func mountAt(root, at, source, kind string, flags uintptr, data string) error {
	at = filepath.Join(root, at)
	if err := os.MkdirAll(at, 0o755); err != nil {
		return err
	}
	return unix.Mount(source, at, kind, flags, data)
}

// bindInto shows path at the given place under root. A symlink is copied as one, since the
// system directories of many distributions are links into /usr.
func bindInto(root, path, at string) error {
	st, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if st.Mode()&fs.ModeSymlink != 0 {
		to, err := os.Readlink(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, at)), 0o755); err != nil {
			return err
		}
		return os.Symlink(to, filepath.Join(root, at))
	}
	if !st.IsDir() {
		return fmt.Errorf("%s is not a directory", path)
	}
	return mountAt(root, at, path, "", unix.MS_BIND|unix.MS_REC, "")
}

// seedOver shows m.Seed at m.At with writes kept in m.Host, so checks start warm and can
// never write into the seed.
func seedOver(root string, m Mount) error {
	up, work := filepath.Join(m.Host, "up"), filepath.Join(m.Host, "work")
	opts := "userxattr"
	for _, d := range [][2]string{{"lowerdir", m.Seed}, {"upperdir", up}, {"workdir", work}} {
		if d[0] != "lowerdir" {
			if err := os.MkdirAll(d[1], 0o755); err != nil {
				return err
			}
		}
		f, err := os.Open(d[1])
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		opts += fmt.Sprintf(",%s=/proc/self/fd/%d", d[0], f.Fd()) // a path may hold the separators
	}
	return mountAt(root, m.At, "overlay", "overlay", unix.MS_NOSUID|unix.MS_NODEV, opts)
}

// runAndReap starts the check as a child, so signals mean to it what they normally do, and
// ends every process it left behind before answering.
func (o order) runAndReap() (int, error) {
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	null, err := os.Open(os.DevNull)
	if err != nil {
		return 0, err
	}
	pid, err := syscall.ForkExec(o.Argv[0], o.Argv, &syscall.ProcAttr{
		Dir: o.Dir, Env: o.Env, Files: []uintptr{null.Fd(), 1, 2}, Sys: &syscall.SysProcAttr{Setsid: true}})
	if err != nil {
		return 0, fmt.Errorf("start %s: %w", o.Argv[0], err)
	}
	go func() {
		for range term {
			if !o.Contain { // in a process namespace only the check can send this; the runner kills
				killAll()
				os.Exit(1)
			}
		}
	}()
	for {
		var ws syscall.WaitStatus
		got, err := syscall.Wait4(-1, &ws, 0, nil)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return 0, fmt.Errorf("lost the check: %w", err)
		}
		if got == pid {
			killAll()
			if ws.Signaled() {
				return 128 + int(ws.Signal()), nil
			}
			return ws.ExitStatus(), nil
		}
	}
}

// killAll ends every descendant. Orphans are re-parented here (pid 1 or subreaper), so
// killing children until there are none reaches all of them.
func killAll() {
	self := "/proc/self/task"
	for {
		n := 0
		tasks, _ := os.ReadDir(self)
		for _, t := range tasks {
			b, _ := os.ReadFile(filepath.Join(self, t.Name(), "children"))
			for _, f := range strings.Fields(string(b)) {
				if pid, err := strconv.Atoi(f); err == nil {
					_ = syscall.Kill(pid, syscall.SIGKILL)
					n++
				}
			}
		}
		for {
			got, err := syscall.Wait4(-1, nil, syscall.WNOHANG, nil)
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			if err != nil { // no children left
				return
			}
			if got == 0 {
				break
			}
		}
		if n == 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
}
