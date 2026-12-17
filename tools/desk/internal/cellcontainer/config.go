// Package cellcontainer implements the local Docker runtime used by cellctl.
package cellcontainer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Config struct {
	Schema     string          `json:"schema"`
	DockerHost string          `json:"docker_host"`
	Image      string          `json:"image"`
	Platform   string          `json:"platform"`
	Cells      map[string]Cell `json:"cells"`
	// RoleSecrets is not part of the file: cellctl sets it (SetRoleSecrets) from the cell's own
	// role-secret map once it has verified the files and the surface. Keyed by cell name, then
	// by desk role (Roles' values).
	RoleSecrets map[string]map[string][]SecretBind `json:"-"`
}

// SecretBind is one project secret bound to a role: the service it is for and the operator's
// owner-only host file holding it. Only the PATH reaches a container, as a read-only file bind.
type SecretBind struct {
	Service, Source, EnvName string
}

// RoleSecretTargetPrefix is where a bound secret file appears inside a holding container.
const RoleSecretTargetPrefix = "/run/secrets/role-"

// RoleSecretHolders are the container role keys that may hold a role secret: the worker and the
// verifier. Every other role is refused a binding.
var RoleSecretHolders = map[string]bool{"worker": true, "verifier": true}

// SetRoleSecrets installs the verified bindings and re-validates the configuration, so every
// directory bind is compared against the secret files as protected paths too.
func (c *Config) SetRoleSecrets(m map[string]map[string][]SecretBind) error {
	for cell, roles := range m {
		if _, ok := c.Cells[cell]; !ok {
			return fmt.Errorf("role secrets name cell %q, which the container config does not define", cell)
		}
		for role, binds := range roles {
			for _, b := range binds {
				if !absolute(b.Source) || !secretServiceRE.MatchString(b.Service) || !secretEnvRE.MatchString(b.EnvName) {
					return fmt.Errorf("invalid role secret binding for %s/%s", cell, role)
				}
			}
			// A binding written under the review role's retired name binds review-desk, so
			// the holders-only check below sees it rather than silently dropping it.
			if role == "pr-review-desk" {
				if _, both := roles["review-desk"]; both {
					return fmt.Errorf("role secrets for %s name the review role twice (review-desk and pr-review-desk)", cell)
				}
				roles["review-desk"] = binds
				delete(roles, role)
			}
		}
	}
	c.RoleSecrets = m
	return c.Validate()
}

var secretServiceRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
var secretEnvRE = regexp.MustCompile(`^ASSAY_ROLE_SECRET_[A-Z0-9_]+_FILE$`)

type Cell struct {
	Repo     string          `json:"repo"`
	Incoming string          `json:"incoming"`
	HostLock string          `json:"host_lock,omitempty"`
	Roles    map[string]Role `json:"roles"`
}
type Role struct {
	Harness          string            `json:"harness"`
	Models           map[string]string `json:"models"`
	Volume           string            `json:"volume"`
	Config           string            `json:"config"`
	AppKey           string            `json:"app_key"`
	ClaudeToken      string            `json:"claude_token,omitempty"`
	StartupAction    string            `json:"startup_action,omitempty"`
	Sandbox          string            `json:"codex_sandbox,omitempty"`
	BoundaryApproval string            `json:"container_boundary_approved_by,omitempty"`
	// A migration can explicitly identify one already-running, unlabelled container.
	// Its image, mounts, runtime restrictions and requested model are still checked.
	AdoptID string `json:"adopt_container_id,omitempty"`
}

var Roles = map[string]string{"desk": "the-desk", "worker": "worker-desk", "reviewer": "review-desk", "verifier": "verify-desk", "intake-loop": "intake-desk", "issue-loop": "intake-desk"}
var nameRE = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
var volumeRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
var imageRE = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var idRE = regexp.MustCompile(`^[0-9a-f]{64}$`)
var repoRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

func absolute(p string) bool { return filepath.IsAbs(p) && !strings.ContainsAny(p, ",\n\r\x00") }

// validModel refuses every control byte (C0 and DEL), not just line breaks: a model pin is
// operator data that reaches a console command line and the container environment.
func validModel(m string) bool {
	if m == "" {
		return false
	}
	for i := 0; i < len(m); i++ {
		if m[i] < 0x20 || m[i] == 0x7f {
			return false
		}
	}
	return true
}

// wellKnownSockets are refused as mount content even when docker_host names another socket.
var wellKnownSockets = []string{"/var/run/docker.sock", "/run/docker.sock"}

// protected lists every path a directory bind must never expose: each configured credential in
// the file (for any cell or role), the engine socket and the operator's home directory. cellctl
// adds the cell's own directory to a launch plan.
func (c *Config) protected() []string {
	out := append([]string{strings.TrimPrefix(c.DockerHost, "unix://")}, wellKnownSockets...)
	if home := os.Getenv("HOME"); filepath.IsAbs(home) {
		out = append(out, home)
	}
	for _, cell := range c.Cells {
		for _, r := range cell.Roles {
			out = append(out, r.AppKey)
			if r.ClaudeToken != "" {
				out = append(out, r.ClaudeToken)
			}
		}
	}
	for _, roles := range c.RoleSecrets {
		for _, binds := range roles {
			for _, b := range binds {
				out = append(out, b.Source)
			}
		}
	}
	return out
}

// within reports whether path equals dir or lies beneath it. Both must be clean absolute paths.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// checkDirectoryMount refuses a directory bind source that is the host root or that contains a
// protected path. Callers pass either lexical or symlink-resolved paths, consistently.
func checkDirectoryMount(dir string, protected []string) error {
	dir = filepath.Clean(dir)
	if dir == string(filepath.Separator) {
		return fmt.Errorf("directory mount %s is the host root", dir)
	}
	for _, p := range protected {
		if within(dir, filepath.Clean(p)) {
			return fmt.Errorf("directory mount %s contains a protected path (a credential, the engine socket, the home directory or the cell directory)", dir)
		}
	}
	return nil
}

// checkMountIdentity refuses a directory bind source that is, by file identity, the host root
// or any protected path or one of its ancestors. Identity (device and inode) folds every
// spelling of a directory that a string comparison cannot: symlinks, case-insensitive or
// normalising filesystems and filesystem aliases. Each protected path is walked from its
// symlink-resolved form up to the root; components that do not exist yet are skipped, so a socket or
// credential that is not present is still compared through its existing parents. A source that
// does not exist is left to CheckFiles, which refuses it before launch.
func checkMountIdentity(dir string, protected []string) error {
	st, err := os.Stat(dir)
	if err != nil {
		return nil
	}
	if root, err := os.Stat(string(filepath.Separator)); err == nil && os.SameFile(st, root) {
		return fmt.Errorf("directory mount %s is the host root", dir)
	}
	for _, p := range protected {
		for a := resolve(p); ; a = filepath.Dir(a) {
			if at, err := os.Stat(a); err == nil && os.SameFile(st, at) {
				return fmt.Errorf("directory mount %s contains a protected path (a credential, the engine socket, the home directory or the cell directory)", dir)
			}
			if a == filepath.Dir(a) {
				break
			}
		}
	}
	return nil
}

// resolve follows symlinks in p. A missing leaf is resolved through its parent so that a socket
// or credential that is not present yet is still compared in the same namespace.
func resolve(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	if r, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
		return filepath.Join(r, filepath.Base(p))
	}
	return filepath.Clean(p)
}
func Load(path string) (*Config, error) {
	if !absolute(path) {
		return nil, fmt.Errorf("container config must be an absolute path")
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("container config must be a regular file")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&c); err != nil {
		return nil, err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("container config has trailing data")
	}
	if err = c.Validate(); err != nil {
		return nil, err
	}
	return &c, nil
}
func (c *Config) Validate() error {
	if c.Schema != "cell-containers-v1" {
		return fmt.Errorf("unsupported container configuration schema")
	}
	if !strings.HasPrefix(c.DockerHost, "unix:///") || !absolute(strings.TrimPrefix(c.DockerHost, "unix://")) {
		return fmt.Errorf("docker_host must name an explicit local Unix socket")
	}
	if !imageRE.MatchString(c.Image) {
		return fmt.Errorf("container image must be an immutable sha256 image ID")
	}
	if c.Platform == "" {
		c.Platform = "linux/amd64"
	}
	volumes := map[string]bool{}
	protected := c.protected()
	for name, cell := range c.Cells {
		if !nameRE.MatchString(name) || !repoRE.MatchString(cell.Repo) || !absolute(cell.Incoming) {
			return fmt.Errorf("invalid cell name, repository or incoming path for %q", name)
		}
		if err := checkDirectoryMount(cell.Incoming, protected); err != nil {
			return err
		}
		if err := checkMountIdentity(cell.Incoming, protected); err != nil {
			return err
		}
		if cell.HostLock != "" && !absolute(cell.HostLock) {
			return fmt.Errorf("host_lock must be absolute")
		}
		for role, r := range cell.Roles {
			if Roles[role] == "" || (r.Harness != "codex" && r.Harness != "claude") {
				return fmt.Errorf("invalid role or harness for %s/%s", name, role)
			}
			if !volumeRE.MatchString(r.Volume) || volumes[r.Volume] {
				return fmt.Errorf("each role needs a distinct valid volume: %s/%s", name, role)
			}
			volumes[r.Volume] = true
			if !absolute(r.Config) || !absolute(r.AppKey) || (r.ClaudeToken != "" && !absolute(r.ClaudeToken)) {
				return fmt.Errorf("role mount paths must be absolute")
			}
			if err := checkDirectoryMount(r.Config, protected); err != nil {
				return err
			}
			if err := checkMountIdentity(r.Config, protected); err != nil {
				return err
			}
			if r.StartupAction != "" && r.StartupAction != "paused" && r.StartupAction != "handoff" {
				return fmt.Errorf("startup_action must be paused or handoff")
			}
			if r.StartupAction == "handoff" && role != "desk" {
				return fmt.Errorf("handoff is coordinator-only")
			}
			if r.Sandbox != "" && r.Sandbox != "workspace-write" && r.Sandbox != "container" {
				return fmt.Errorf("invalid codex_sandbox")
			}
			if r.Sandbox == "container" && r.BoundaryApproval == "" {
				return fmt.Errorf("container-only sandbox needs an approval record")
			}
			if r.AdoptID != "" && !idRE.MatchString(r.AdoptID) {
				return fmt.Errorf("adopt_container_id must be a full container ID")
			}
			for h, m := range r.Models {
				if h != "codex" && h != "claude" {
					return fmt.Errorf("invalid model pin harness")
				}
				if !validModel(m) {
					return fmt.Errorf("invalid model pin")
				}
			}
		}
	}
	return nil
}
func (c *Config) RoleKey(name, role string) (string, error) {
	cell, ok := c.Cells[name]
	if !ok {
		return "", fmt.Errorf("cell %q is absent from container config", name)
	}
	key := ""
	for k := range cell.Roles {
		if Roles[k] == role {
			if key != "" {
				return "", fmt.Errorf("role %s is ambiguous; configure only one intake role per cell", role)
			}
			key = k
		}
	}
	if key == "" {
		return "", fmt.Errorf("role %s is not configured", role)
	}
	return key, nil
}

type Mount struct {
	Type, Source, Target string
	ReadOnly             bool
}
type Plan struct {
	Name, CellName, RoleKey, Harness, Model, Action, Image, Host, Platform, Network, HostLock, AdoptID string
	Env                                                                                                map[string]string
	Mounts                                                                                             []Mount
	// Protected paths that no directory mount may expose (see CheckFiles).
	Protected []string
}

// Fixed runtime limits. A fresh launch applies them and an existing container must match them.
// They are deliberately not configurable: the image's work volume is owned by this user.
const (
	ContainerUser = "501:501"
	PidsLimit     = 256
	MemoryBytes   = 4 * 1024 * 1024 * 1024
	NanoCPUs      = 2 * 1000 * 1000 * 1000
	TmpfsOptions  = "rw,nosuid,nodev,size=512m,mode=1777"
)

// ContainerName is the Docker name of one role's container.
func ContainerName(cell, key string) string { return "assay-" + cell + "-" + key }

// SelectionKeys are the per-launch values a desk --harness/--model override may change.
var SelectionKeys = []string{"CELL_HARNESS", "CELL_MODEL"}

func (c *Config) Plan(name, key, harness, model string) (*Plan, error) {
	cell, ok := c.Cells[name]
	if !ok {
		return nil, fmt.Errorf("unknown container cell %q", name)
	}
	r, ok := cell.Roles[key]
	if !ok {
		return nil, fmt.Errorf("unknown role %q", key)
	}
	if harness == "" {
		harness = r.Harness
	}
	if harness != "codex" && harness != "claude" {
		return nil, fmt.Errorf("unsupported harness")
	}
	if model == "" {
		model = r.Models[harness]
	}
	if model == "" {
		return nil, fmt.Errorf("a model pin is required")
	}
	if !validModel(model) {
		return nil, fmt.Errorf("model pin contains a control character")
	}
	action := r.StartupAction
	if action == "" {
		action = "paused"
	}
	sandbox := r.Sandbox
	if sandbox == "" {
		sandbox = "workspace-write"
	}
	p := &Plan{Name: ContainerName(name, key), CellName: name, RoleKey: key, Harness: harness, Model: model, Action: action, Image: c.Image, Host: c.DockerHost, Platform: c.Platform, Network: "assay-product-" + name, AdoptID: r.AdoptID, Protected: c.protected()}
	if key == "desk" {
		p.HostLock = cell.HostLock
	}
	p.Mounts = []Mount{{"volume", r.Volume, "/work", false}, {"bind", r.Config, "/cell-config", true}, {"bind", cell.Incoming, "/incoming", true}}
	p.Env = map[string]string{"CELL_REPO": cell.Repo, "CELL_ROLE": key, "CELL_HARNESS": harness, "CELL_MODEL": model, "DESK_ROOTS": cell.Repo + "=/work/repo", "DESK_LOOP": Roles[key], "DESK_SESSION": "container-" + name + "-" + key, "ASSAY_DESK": Roles[key], "CODEX_EXECUTION_BOUNDARY": sandbox}
	if action == "handoff" {
		p.Mounts = append(p.Mounts, Mount{"bind", r.AppKey, "/run/secrets/app.pem", true})
		p.Env[strings.ToUpper(strings.ReplaceAll(name+"_"+key, "-", "_"))+"_PEM"] = "/run/secrets/app.pem"
		p.Env[strings.ToUpper(strings.ReplaceAll(key, "-", "_"))+"_PEM"] = "/run/secrets/app.pem"
	}
	// Role secrets: a read-only file bind per service, and one variable naming its path, for
	// the worker and the verifier only. A binding for any other role refuses the plan rather
	// than being dropped. The value is never read here.
	if binds := c.RoleSecrets[name][Roles[key]]; len(binds) > 0 {
		if !RoleSecretHolders[key] {
			return nil, fmt.Errorf("role %s may not hold a role secret, and %d are bound to it", key, len(binds))
		}
		for _, b := range binds {
			target := RoleSecretTargetPrefix + b.Service
			if _, dup := p.Env[b.EnvName]; dup {
				return nil, fmt.Errorf("role secret variable %s is bound twice", b.EnvName)
			}
			p.Mounts = append(p.Mounts, Mount{"bind", b.Source, target, true})
			p.Env[b.EnvName] = target
		}
	}
	if harness == "claude" {
		if r.ClaudeToken == "" {
			return nil, fmt.Errorf("Claude requires its own configured model token")
		}
		p.Mounts = append(p.Mounts, Mount{"bind", r.ClaudeToken, "/run/secrets/model-token", true})
	}
	if err := p.checkDirectoryIdentities(); err != nil {
		return nil, err
	}
	return p, nil
}

// checkDirectoryIdentities applies checkMountIdentity to every directory bind of the plan.
func (p *Plan) checkDirectoryIdentities() error {
	for _, m := range p.Mounts {
		if m.Type == "bind" && !strings.HasPrefix(m.Target, "/run/secrets/") {
			if err := checkMountIdentity(m.Source, p.Protected); err != nil {
				return err
			}
		}
	}
	return nil
}

// CheckFiles never reads credential contents or contacts Docker/the forge. Directory mounts are
// compared with the protected paths again, immediately before launch, by file identity, which
// sees every alternate spelling the lexical check in Config.Validate cannot.
func (p *Plan) CheckFiles() error {
	for _, m := range p.Mounts {
		if m.Type != "bind" {
			continue
		}
		st, err := os.Lstat(m.Source)
		if err != nil {
			return err
		}
		if strings.HasPrefix(m.Target, "/run/secrets/") {
			if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
				return fmt.Errorf("credential must be a private regular file: %s", m.Source)
			}
			continue
		}
		if !st.IsDir() {
			return fmt.Errorf("mount must be a directory: %s", m.Source)
		}
	}
	return p.checkDirectoryIdentities()
}
func (p *Plan) RunArgs() []string {
	a := []string{"run", "--rm", "--sig-proxy=false", "--pull", "never", "--platform", p.Platform, "--read-only", "--user", ContainerUser, "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--pids-limit", "256", "--memory", "4g", "--cpus", "2", "--tmpfs", "/tmp:" + TmpfsOptions, "--name", p.Name, "--network", p.Network, "--label", "io.assay.cell=" + p.CellName, "--label", "io.assay.role=" + p.RoleKey, "-it"}
	for _, m := range p.Mounts {
		s := "type=" + m.Type + ",src=" + m.Source + ",dst=" + m.Target
		if m.ReadOnly {
			s += ",readonly"
		}
		a = append(a, "--mount", s)
	}
	keys := make([]string, 0, len(p.Env))
	for k := range p.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		a = append(a, "--env", k+"="+p.Env[k])
	}
	return append(a, p.Image, p.Action)
}
