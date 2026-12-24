package board

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A PostgreSQL server made for one row of the witness job and removed after it.

const (
	witnessJob   = "witness-job"
	serverAdmin  = "lane_bootstrap"
	serverRole   = "fixture_row"
	serverAuth   = "scram-sha-256"
	serverUser   = "postgres"
	serverBinDir = "/usr/lib/postgresql/15/bin"
	serverWait   = 60 * time.Second
	serverStep   = 2 * time.Minute
)

type rowServer struct {
	dir, data, unshare  string
	bin                 map[string]string
	uid, gid            string
	port                int
	adminWord, roleWord string
	dsn, version        string
	started             bool
}

func (p *rowRunner) runWithServer(root string, r VerifyRow, wrapper []string) rowResult {
	if !p.servers {
		return unrun("could-not-check: the row's Env cell is %s, and this run was not started with --sandbox=%s --service-lane %s: the disposable-PostgreSQL lane runs only in the witness Job, so the row cannot run here", envPostgres, sandboxNetns, witnessJob)
	}
	if !p.approved {
		return unrun("could-not-check: the run's loopback-only namespace was not approved before this row, so no server was started for it")
	}
	s := &rowServer{}
	var res rowResult
	down := ""
	why := s.open(p.admitted.scratch)
	if why != "" {
		res = unrun("could-not-check: %s", why)
	} else {
		res = p.runGiven(root, r, wrapper, []string{envPostgresDSN + "=" + s.dsn}, s.secrets()[1:])
		if down = s.close(); down != "" {
			res.unrun, res.why = true, "could-not-check: "+down
		}
	}
	if own := (&rowGiven{hidden: s.secrets()}).redactor(); own != nil {
		if why != "" || down != "" {
			res.why = own.Replace(res.why)
		}
		if res.redact == nil {
			res.redact = own
		}
	}
	version, image, end := s.version, p.image, "confirmed"
	if version == "" {
		version = "unknown"
	}
	if image == "" {
		image = "unknown"
	}
	if down != "" {
		end = "not confirmed"
	} else if !s.started {
		end = "no server started"
	}
	res.serviced = true
	res.service = "service-lane: " + version + "; Container-Image " + image + "; teardown " + end
	return res
}

// secrets are the address, which holds one of the passwords, and the passwords.
func (s *rowServer) secrets() (all []hiddenText) {
	for _, h := range []hiddenText{hideAs(envPostgresDSN, s.dsn), hideAs("fixture role password", s.roleWord), hideAs("bootstrap password", s.adminWord)} {
		if h.value != "" {
			all = append(all, h)
		}
	}
	return all
}

func (s *rowServer) open(scratch string) string {
	live, err := serverProcesses()
	if err != nil {
		return "cannot list the server processes, so the row's server could not be told apart from another: " + err.Error()
	}
	if len(live) > 0 {
		return fmt.Sprintf("a PostgreSQL server process (pid %d) is already running before this row's server started", live[0])
	}
	if why := s.find(); why != "" {
		return why
	}
	why := s.start(scratch)
	if why != "" {
		if down := s.close(); down != "" {
			why += "; " + down
		}
	}
	return why
}

func (s *rowServer) find() string {
	var err error
	if s.unshare, err = exec.LookPath("unshare"); err != nil {
		return "no `unshare` on PATH, so the server's nested user namespace cannot be entered"
	}
	s.bin = map[string]string{}
	var missing []string
	for _, name := range []string{"initdb", "pg_ctl", "postgres", "psql"} {
		path, err := exec.LookPath(name)
		if err == nil {
			path, err = filepath.Abs(path)
		}
		if err != nil {
			path = filepath.Join(serverBinDir, name)
			if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
				missing = append(missing, name)
				continue
			}
		}
		s.bin[name] = path
	}
	if len(missing) > 0 {
		return "the server binaries are missing (" + strings.Join(missing, ", ") + " not on PATH or in " + serverBinDir + ")"
	}
	account, err := user.Lookup(serverUser)
	if err != nil {
		return "no `" + serverUser + "` account to map in the server's user namespace: " + err.Error()
	}
	s.uid, s.gid = account.Uid, account.Gid
	for _, id := range []string{s.uid, s.gid} {
		if n, err := strconv.ParseUint(id, 10, 32); err != nil || n == 0 {
			return fmt.Sprintf("the `%s` account's uid %q / gid %q is not a non-zero id, and the server never runs as uid 0", serverUser, s.uid, s.gid)
		}
	}
	return ""
}

func (s *rowServer) start(scratch string) string {
	var err error
	if s.dir, err = os.MkdirTemp(scratch, "service-"); err != nil {
		return "cannot make the server's directory: " + err.Error()
	}
	s.data = filepath.Join(s.dir, "data")
	if err := os.Chmod(s.dir, 0o700); err != nil {
		return "cannot make the server's directory private: " + err.Error()
	}
	if strings.ContainsAny(s.dir, " \t\n'\"\\$`;&|<>*?") {
		return "the row scratch path " + strconv.Quote(s.dir) + " carries a character pg_ctl's option string would split"
	}
	if s.adminWord, err = newPassword(); err != nil {
		return "cannot generate the bootstrap password: " + err.Error()
	}
	if s.roleWord, err = newPassword(); err != nil {
		return "cannot generate the fixture role's password: " + err.Error()
	}
	out, err := s.asServer("postgres", "--version")
	if err != nil {
		return "the nested user namespace for the server was refused (" + lastSaid(out, err) + ")"
	}
	if s.version = strings.TrimSpace(out); s.version == "" || strings.ContainsAny(s.version, "\n|") {
		return "the server binary reported no usable version"
	}
	word := filepath.Join(s.dir, "bootstrap.pw")
	if err := writePrivate(word, []byte(s.adminWord+"\n")); err != nil {
		return "cannot write the bootstrap password file: " + err.Error()
	}
	out, err = s.asServer("initdb", "-D", s.data, "-U", serverAdmin, "--pwfile="+word, "-A", serverAuth, "--no-locale", "-E", "UTF8", "--no-sync")
	removed := os.Remove(word)
	if err != nil {
		return "initdb failed (" + lastSaid(out, err) + ")"
	}
	if removed != nil {
		return "cannot remove the bootstrap password file: " + removed.Error()
	}
	if why := openToOthers(filepath.Join(s.data, "pg_hba.conf")); why != "" {
		return why
	}
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "no loopback port for the server: " + err.Error()
	}
	s.port = free.Addr().(*net.TCPAddr).Port
	free.Close()
	s.started = true
	options := fmt.Sprintf("-c listen_addresses=127.0.0.1 -c port=%d -c unix_socket_directories=%s", s.port, s.dir)
	if out, err = s.control("-l", filepath.Join(s.dir, "server.log"), "-o", options, "start"); err != nil {
		return "the server did not start (" + lastSaid(out, err) + ")"
	}
	if why := s.ready(); why != "" {
		return why
	}
	if out, err = s.ask("CREATE ROLE " + serverRole + " LOGIN CREATEDB CREATEROLE NOSUPERUSER PASSWORD '" + s.roleWord + "';\n"); err != nil {
		return "cannot create the fixture role (" + lastSaid(out, err) + ")"
	}
	out, err = s.ask("", "-tA", "-c", "SELECT rolsuper FROM pg_roles WHERE rolname = '"+serverRole+"'")
	if err != nil {
		return "cannot read the fixture role back (" + lastSaid(out, err) + ")"
	}
	if strings.TrimSpace(out) != "f" {
		return "the fixture role is not NOSUPERUSER"
	}
	s.dsn = fmt.Sprintf("postgresql://%s@127.0.0.1:%d/postgres?sslmode=disable", url.UserPassword(serverRole, s.roleWord), s.port)
	return ""
}

func (s *rowServer) run(env, stdin string, argv ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), serverStep)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + s.dir, "LC_ALL=C"}, strings.Fields(env)...)
	killWithChildren(cmd)
	cmd.WaitDelay = 5 * time.Second
	cmd.Dir = s.dir
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		err = fmt.Errorf("timed out after %s", serverStep)
	}
	return string(out), err
}

// asServer runs one of the server's programs under the server's own user id.
func (s *rowServer) asServer(program string, args ...string) (string, error) {
	return s.run("", "", append([]string{s.unshare, "--user", "--map-user=" + s.uid, "--map-group=" + s.gid, s.bin[program]}, args...)...)
}

func (s *rowServer) control(args ...string) (string, error) {
	return s.asServer("pg_ctl", append([]string{"-D", s.data, "-w", "-t", strconv.Itoa(int(serverWait / time.Second))}, args...)...)
}

func (s *rowServer) ask(sql string, args ...string) (string, error) {
	return s.run("PGPASSWORD="+s.adminWord, sql, append([]string{s.bin["psql"], "-X", "-q", "-v", "ON_ERROR_STOP=1",
		"-h", s.dir, "-p", strconv.Itoa(s.port), "-U", serverAdmin, "-d", "postgres"}, args...)...)
}

// ready waits until the server says so in its own file, and checks that it is on the row's port and no other address.
func (s *rowServer) ready() string {
	deadline, last := time.Now().Add(serverWait), "no postmaster.pid"
	for {
		if raw, err := os.ReadFile(filepath.Join(s.data, "postmaster.pid")); err == nil {
			f := strings.Split(string(raw), "\n")
			for i := range f {
				f[i] = strings.TrimSpace(f[i])
			}
			switch {
			case len(f) < 8:
				last = "postmaster.pid is incomplete"
			case f[3] != strconv.Itoa(s.port):
				return fmt.Sprintf("the server is not on the row's port %d (postmaster.pid says %q)", s.port, f[3])
			case f[5] != "127.0.0.1":
				return fmt.Sprintf("the server listens on %q, not 127.0.0.1 alone", f[5])
			case f[7] == "ready":
				return ""
			default:
				last = "status " + strconv.Quote(f[7])
			}
		}
		if time.Now().After(deadline) {
			return "the server was not ready within " + serverWait.String() + " (" + last + ")"
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// close stops the server and removes its data, and says what of that could not be confirmed.
func (s *rowServer) close() string {
	var left []string
	if s.started && exists(filepath.Join(s.data, "postmaster.pid")) {
		if out, err := s.control("-m", "immediate", "stop"); err != nil {
			left = append(left, "the immediate stop failed ("+lastSaid(out, err)+")")
		}
	}
	if s.dir != "" {
		removeScratch(s.dir)
		if _, err := os.Lstat(s.dir); !errors.Is(err, os.ErrNotExist) {
			left = append(left, "the server's data directory was not removed")
		}
	}
	live, err := serverProcesses()
	if err != nil {
		left = append(left, "cannot list the server processes to confirm none survived: "+err.Error())
	} else if len(live) > 0 {
		left = append(left, fmt.Sprintf("server process(es) %v survived the row", live))
		// There were none before this row's server started, so they are its own.
		for _, pid := range live {
			if p, err := os.FindProcess(pid); err == nil {
				p.Kill()
			}
		}
	}
	if len(left) == 0 {
		return ""
	}
	return "teardown not confirmed: " + strings.Join(left, "; ")
}

func newPassword() (string, error) {
	b := make([]byte, 24)
	_, err := rand.Read(b)
	return hex.EncodeToString(b), err
}

// openToOthers is why the server's access file lets someone in without the password.
func openToOthers(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "cannot read the cluster's pg_hba.conf: " + err.Error()
	}
	var reached []string
	for line := range strings.SplitSeq(string(raw), "\n") {
		line, _, _ = strings.Cut(line, "#")
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		from, at := f[0], 3
		if strings.HasPrefix(from, "host") && len(f) > 4 {
			from, at = f[3], 4
		}
		if len(f) <= at || at == 3 && from != "local" {
			return "pg_hba.conf carries an entry the lane cannot read: " + strconv.Quote(strings.Join(f, " "))
		}
		if f[at] != serverAuth {
			return fmt.Sprintf("pg_hba.conf admits a connection with %q, not %s alone", f[at], serverAuth)
		}
		reached = append(reached, from)
	}
	if !slices.Contains(reached, "local") || !slices.Contains(reached, "127.0.0.1/32") {
		return "pg_hba.conf has no " + serverAuth + " entry for the Unix socket and 127.0.0.1"
	}
	return ""
}

func serverProcesses() (pids []int, err error) {
	all, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	for _, e := range all {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		raw, _ := os.ReadFile(filepath.Join("/proc", e.Name(), "stat"))
		stat := string(raw)
		from, to := strings.IndexByte(stat, '('), strings.LastIndexByte(stat, ')')
		if from < 0 || to < from || to+2 >= len(stat) || stat[from+1:to] != serverUser || strings.ContainsRune("ZX", rune(stat[to+2])) {
			continue
		}
		pids = append(pids, pid)
	}
	return pids, nil
}

// lastSaid is an error with the last line the program printed.
func lastSaid(out string, err error) string {
	out = strings.TrimSpace(out)
	out = out[strings.LastIndexByte(out, '\n')+1:]
	if out = out[max(0, len(out)-200):]; out == "" {
		return err.Error()
	}
	return err.Error() + ": " + out
}
