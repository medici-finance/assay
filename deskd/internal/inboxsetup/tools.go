package inboxsetup

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

var permissions = map[string]string{"metadata": "read", "issues": "read", "pull_requests": "read", "contents": "read"}
var errRegistrationUnavailable = errors.New("inbox registration unavailable")

type registration struct {
	url  string
	stop func()
}
type backend interface {
	registered(string) (string, error)
	begin(string, string) (*registration, error)
	verify(context.Context, string) error
}
type tools struct {
	profile *Profile
	dir     string
	ctx     context.Context
	wg      sync.WaitGroup
}
type row struct {
	App, Owner, State string
	ID                string `json:"app_id"`
}

func (b *tools) home(owner string) string {
	return filepath.Join(b.profile.Root, "org-"+strings.ToLower(owner))
}
func (b *tools) read(owner string) (row, error) {
	dir := b.home(owner)
	if e := privateDir(dir); e != nil {
		return row{}, e
	}
	raw, e := os.ReadFile(filepath.Join(dir, "apps.state.json"))
	if os.IsNotExist(e) {
		return row{}, nil
	}
	var state struct{ Apps []row }
	if e != nil || json.Unmarshal(raw, &state) != nil || len(state.Apps) != 1 {
		return row{}, errRegistrationUnavailable
	}
	a := state.Apps[0]
	if !strings.EqualFold(a.Owner, owner) || !login.MatchString(a.App) {
		return row{}, errRegistrationUnavailable
	}
	if a.State == "pending" || a.State == "posted" || a.State == "paused" {
		return row{}, nil
	}
	if a.State != "keyed" || !regexp.MustCompile("^[0-9]+$").MatchString(a.ID) {
		return row{}, errRegistrationUnavailable
	}
	st, e := os.Lstat(filepath.Join(dir, a.App+".pem"))
	if e != nil || !st.Mode().IsRegular() || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return row{}, errRegistrationUnavailable
	}
	return a, nil
}
func (b *tools) registered(org string) (string, error) { a, e := b.read(org); return a.App, e }

// Only operating-system plumbing reaches a child. Each registration and
// installation check has a private config home; never inherit desk credentials.
func childEnv(dir string) []string {
	env := []string{"ASSAY_CONFIG_HOME=" + dir, "KUBECONFIG=" + os.DevNull}
	for _, key := range []string{"HOME", "USERPROFILE", "PATH", "SystemRoot", "TMPDIR", "TEMP", "TMP", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "GH_CONFIG_DIR", "DBUS_SESSION_BUS_ADDRESS", "XDG_RUNTIME_DIR"} {
		if s := os.Getenv(key); s != "" {
			env = append(env, key+"="+s)
		}
	}
	return env
}
func (b *tools) begin(org, account string) (*registration, error) {
	if !b.profile.Roster.Human(account) {
		return nil, errRegistrationUnavailable
	}
	dir := b.home(org)
	if keys, e := filepath.Glob(filepath.Join(dir, "*.pem")); e != nil || len(keys) > 0 {
		return nil, errRegistrationUnavailable
	}
	// Select the account explicitly. Never switch the user's gh login.
	authCtx, cancelAuth := context.WithTimeout(b.ctx, 15*time.Second)
	defer cancelAuth()
	auth := exec.CommandContext(authCtx, "gh", "auth", "token", "--hostname", "github.com", "--user", account)
	auth.Env = childEnv(dir)
	raw, e := auth.Output()
	if e != nil || strings.TrimSpace(string(raw)) == "" {
		return nil, errRegistrationUnavailable
	}
	name := "inbox-" + strings.ToLower(rand.Text()[:12]) + "-app"
	doc, _ := json.Marshal(map[string]any{"name": name, "description": "Read decisions for the " + b.profile.Cell + " cell.", "url": "https://github.com/" + org, "public": false, "default_permissions": permissions, "default_events": []string{}})
	file, e := os.CreateTemp(dir, "manifest-*.json")
	if e != nil {
		return nil, e
	}
	_, e = file.Write(doc)
	closed := file.Close()
	if e != nil || closed != nil {
		return nil, errRegistrationUnavailable
	}
	ctx, cancel := context.WithCancel(b.ctx)
	cmd := exec.CommandContext(ctx, "deskapps", "init", "--manifest", file.Name(), "--org", org, "--no-browser", "--port", "0")
	cmd.Dir = dir
	cmd.Env = append(childEnv(dir), "GH_TOKEN="+strings.TrimSpace(string(raw)))
	pipe, e := cmd.StdoutPipe()
	if e != nil || cmd.Start() != nil {
		cancel()
		return nil, errRegistrationUnavailable
	}
	stop := func() { cancel(); _ = cmd.Wait(); _ = os.Remove(file.Name()) }
	line := make(chan string, 1)
	go func() {
		scan := bufio.NewScanner(pipe)
		if scan.Scan() {
			line <- scan.Text()
		} else {
			line <- ""
		}
		for scan.Scan() {
		}
	}()
	select {
	case s := <-line:
		u, e := url.Parse(s)
		if e == nil && u.Scheme == "http" && u.Hostname() == "127.0.0.1" && u.User == nil && u.Port() != "" && u.Port() != "0" && u.Path == "/run" && u.RawQuery == "" {
			return &registration{s, stop}, nil
		}
	case <-time.After(15 * time.Second):
	}
	stop()
	return nil, errRegistrationUnavailable
}

func (b *tools) verify(parent context.Context, org string) error {
	ctx, cancel := context.WithTimeout(parent, 90*time.Second)
	defer cancel()
	a, e := b.read(org)
	if e != nil || a.ID == "" {
		return errRegistrationUnavailable
	}
	stage, e := os.MkdirTemp(b.dir, "check-")
	if e != nil {
		return e
	}
	defer removeSessionDir(stage)
	pem := filepath.Join(b.home(org), a.App+".pem")
	path := filepath.Join(stage, "read")
	prefix := strings.TrimSuffix(strings.ToUpper(strings.ReplaceAll(a.App, "-", "_")), "_APP")
	// desktoken's role slot is explicitly bound to this dedicated read App.
	cmd := exec.CommandContext(ctx, "desktoken", "worker", "--repo", b.profile.ByOwner[org][0], "--fresh")
	cmd.Dir = stage
	cmd.Env = append(childEnv(stage), "WORKER_APP="+a.App, prefix+"_APP_ID="+a.ID, prefix+"_PEM="+pem, prefix+"_TOKEN="+path)
	if cmd.Run() != nil {
		return errRegistrationUnavailable
	}
	raw, e := os.ReadFile(path + ".perms")
	var perms map[string]string
	if e != nil || json.Unmarshal(raw, &perms) != nil || !maps.Equal(perms, permissions) {
		return errRegistrationUnavailable
	}
	coverage := exec.CommandContext(ctx, "desktoken", "coverage", "worker", "--json")
	coverage.Dir = stage
	coverage.Env = append(childEnv(stage), "WORKER_APP="+a.App, "WORKER_APP_ID="+a.ID, "WORKER_PEM="+pem)
	data, e := coverage.Output()
	if e != nil || !matches(data, org, b.profile.ByOwner[org]) {
		return errRegistrationUnavailable
	}
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() == 0 || st.Size() > 65536 {
		return errRegistrationUnavailable
	}
	return os.Rename(path, filepath.Join(b.dir, strings.ToUpper(strings.ReplaceAll(org, "-", "_"))))
}
func matches(raw []byte, org string, want []string) bool {
	var data struct {
		Installations []struct {
			Account, Selection string
			Repos              []string
		}
	}
	if json.Unmarshal(raw, &data) != nil || len(data.Installations) != 1 {
		return false
	}
	i := data.Installations[0]
	if !strings.EqualFold(i.Account, org) || i.Selection != "selected" || len(i.Repos) != len(want) || len(want) == 0 {
		return false
	}
	expected := slices.Clone(want)
	slices.Sort(expected)
	slices.Sort(i.Repos)
	return slices.Equal(i.Repos, expected)
}
