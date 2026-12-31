// Package servetest runs the live copy server for an owned test: the real caller
// authority controller, the real server composition and a real PostgreSQL database,
// over a fake forge the test supplies. No program imports it.
//
// What it does not prove: the authority's directories share one test user, so custody
// between separate processes is not exercised (forgeservice/auth's own packet does that).
package servetest

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/forgeread/mirror"
	"github.com/medici-finance/assay/forgeread/refresh"
	"github.com/medici-finance/assay/tools/desk/internal/celllaunch"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/auth"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/livecopy"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/serve"
	"github.com/medici-finance/assay/tools/desk/internal/socktest"
	"github.com/medici-finance/assay/workflow/pgtestfixture"
	"github.com/medici-finance/assay/workflow/store"
)

const (
	dsnEnv   = "ASSAY_TEST_POSTGRES_DSN"
	tlsCAEnv = "ASSAY_TEST_POSTGRES_TLS_CA"
	launchID = "fixture-launch"
	frame    = 32 << 10
	callerID = "fixture-reader"

	// Token is the read token the server starts with.
	Token = "fixture-read-token"
)

// Options describes one stack.
type Options struct {
	Repository string // owner/name, already bound to GitHub in the test's roster
	ForgeAddr  string // host:port of the fake forge, spoken to in plain HTTP
	MaxAge     time.Duration
	// Limits edits the caller policy before anything is provisioned.
	Limits func(*refresh.Limits)
	// Requests is the source's lifetime request count; zero means plenty.
	Requests int64
	// PerWindow is the source's request budget for one FillWindow; zero means plenty.
	PerWindow int64
	// Stopped leaves the server for the test to start.
	Stopped bool
}

// Stack is a running server and the levers a test pulls.
type Stack struct {
	ClientConfig string // forge-live-copy-v1 file for the reader
	ServerConfig serve.Config
	Policy       auth.GrantScope
	GrantSocket  string
	Started      string // what the server printed before it began to serve

	client     *http.Client
	open       func(context.Context, store.Config, store.RefreshRoleProfile) (*store.DB, error)
	controller *auth.Controller
	database   *link
	cancel     context.CancelFunc
	done       chan error
}

type wall struct{}

func (wall) Now() time.Time { return time.Now() }

// Start provisions a fresh database through the operator API, starts the authority and
// the server, and stops everything it started when the test ends. Without an explicit
// disposable database the test is skipped, which proves nothing.
func Start(t *testing.T, o Options) *Stack {
	t.Helper()
	if os.Getenv(dsnEnv) == "" {
		t.Skip("explicit disposable PostgreSQL fixture required; a skip is not a served read")
	}
	dir := socktest.Dir(t, "lc-", "bootstrap/current.sock")
	// Every timeout is generous: a slow machine must not read as a refusal.
	limits := refresh.Limits{CallerFillsPerWindow: 200, AdmissionFillsPerWindow: 200, FillWindow: time.Hour,
		MinFreshness: time.Millisecond, MaxFreshness: time.Hour, ActiveFills: 2, QueuedCallers: 100, AdmissionFills: 4, AdmissionWaiters: 200,
		FailureEntries: 10, WaitTimeout: 50 * time.Second, FillTimeout: 45 * time.Second, Cooldown: time.Minute, FailureTTL: time.Hour,
		Refresh: mirror.RefreshPolicy{Overlap: time.Minute, FullInventoryInterval: serve.MaxInventoryInterval}}
	if o.Limits != nil {
		o.Limits(&limits)
	}
	s := &Stack{Policy: auth.GrantScope{
		Scope: mirror.Scope{Repository: mirror.RepositoryID{Provider: mirror.GitHub, Host: "github.com", Path: strings.ToLower(o.Repository)}, Kind: mirror.Issues, AdmissionID: "fixture-admission"},
		Caller: refresh.Caller{ID: callerID, AdmissionID: "fixture-admission", AccessEpoch: "access-1", ConfigEpoch: "config-1",
			PolicyClass: "fixture", PolicyEpoch: "policy-1", Limits: limits},
		Actor: "fixture-actor", Role: "worker", Cell: "fixture-cell", SourceID: "fixture-source", CompositionID: "fixture-composition"}}
	s.client = &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{
		// The fake stands in for the real API host, so the source keeps its real identity.
		DialTLSContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", o.ForgeAddr)
		},
	}}
	s.startAuthority(t, dir)
	s.ServerConfig = serve.Config{Schema: serve.ConfigSchema, Repository: o.Repository, Provenance: deskkit.MirrorOpenIssuesProvenance,
		Socket: filepath.Join(dir, "serve", "forge.sock"), TokenFile: secret(t, dir, "token", Token),
		Authority: serve.AuthorityConfig{BootstrapDir: filepath.Join(dir, "bootstrap"), CurrentSocket: filepath.Join(dir, "current", "current.sock"), LaunchID: launchID, IOTimeoutMS: 20_000},
		Limits: serve.LimitsConfig{CallerPerWindow: 2000, AdmissionPerWindow: 2000, SourcePerWindow: 2000, PerFill: 150, Concurrent: 4,
			Reservations: 5000, PollIntervalMS: 200, MaxRecords: 5000, MaxBytes: 8 << 20}}
	if o.Requests > 0 {
		s.ServerConfig.Limits.Reservations = o.Requests
	}
	if n := o.PerWindow; n > 0 {
		l := &s.ServerConfig.Limits
		l.CallerPerWindow, l.AdmissionPerWindow, l.SourcePerWindow = n, n, n
	}
	if err := os.Mkdir(filepath.Join(dir, "serve"), 0o700); err != nil {
		t.Fatal(err)
	}
	s.provision(t, dir)
	entry := livecopy.Config{Schema: livecopy.ConfigSchema, Repositories: []livecopy.Repository{{Repository: o.Repository,
		Socket: s.ServerConfig.Socket, GrantSocket: s.GrantSocket, MaxAgeMS: o.MaxAge.Milliseconds(), TimeoutMS: 58_000}}}
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	s.ClientConfig = filepath.Join(dir, "client.json")
	if err := os.WriteFile(s.ClientConfig, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.StopServer(t) })
	if !o.Stopped {
		s.StartServer(t)
	}
	return s
}

// StartServer runs the production composition and waits for its serving line.
func (s *Stack) StartServer(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	status, writer := io.Pipe()
	s.cancel, s.done = cancel, make(chan error, 1)
	go func() {
		err := serve.Run(ctx, s.ServerConfig, writer, serve.Fixture{Client: s.client, OpenRuntime: s.open})
		_ = writer.CloseWithError(io.EOF)
		s.done <- err
	}()
	seen, buf := "", make([]byte, 1024)
	for !strings.Contains(seen, "forgeserve: serving") {
		n, err := status.Read(buf)
		seen += string(buf[:n])
		if err != nil {
			t.Fatalf("server did not start: %v\n%s", <-s.done, seen)
		}
	}
	s.Started = seen
	go func() { _, _ = io.Copy(io.Discard, status) }()
}

// StopServer ends the server and reports how it ended. It is safe to repeat.
func (s *Stack) StopServer(t *testing.T) {
	t.Helper()
	if s.cancel == nil {
		return
	}
	s.cancel()
	s.cancel = nil
	select {
	case err := <-s.done:
		if err != nil {
			t.Errorf("server ended with %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Error("server did not stop")
	}
}

// Grant reads the caller's grant as the reader does.
func (s *Stack) Grant(t *testing.T) auth.SignedGrant {
	t.Helper()
	g, err := auth.ReadGrant(context.Background(), s.GrantSocket, frame, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// RenewToken replaces the server's token file, as an operator's renewal does.
func (s *Stack) RenewToken(t *testing.T, value string) {
	t.Helper()
	secret(t, filepath.Dir(s.ServerConfig.TokenFile), filepath.Base(s.ServerConfig.TokenFile), value)
}

// Revoke withdraws the caller's current grant at the authority.
func (s *Stack) Revoke(t *testing.T) {
	t.Helper()
	var claims auth.GrantClaims
	if err := json.Unmarshal(s.Grant(t).Payload, &claims); err != nil {
		t.Fatal(err)
	}
	s.control(t, auth.ControlCommand{Operation: auth.Revoke, GrantID: claims.GrantID})
}

func (s *Stack) control(t *testing.T, c auth.ControlCommand) {
	t.Helper()
	state, err := s.controller.ControlState(context.Background())
	if err == nil {
		c.ExpectedVersion = state.Version
		_, err = s.controller.ApplyControl(context.Background(), c)
	}
	if err != nil {
		t.Fatalf("authority control %s: %v", c.Operation, err)
	}
}

func (s *Stack) startAuthority(t *testing.T, dir string) {
	t.Helper()
	root := func(name string) *os.Root {
		path := filepath.Join(dir, name)
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		r, err := os.OpenRoot(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = r.Close() })
		return r
	}
	launch := celllaunch.AuthorityLaunch{Schema: "cell-authority-launch-v1", LaunchID: launchID, Cell: s.Policy.Cell, Role: s.Policy.Role, Kind: celllaunch.AuthorityCaller,
		Container: celllaunch.ContainerIdentity{Endpoint: "unix:///fixture-owned-engine.sock", Engine: "fixture-engine", ID: strings.Repeat("c", 64), Cell: s.Policy.Cell, Role: "caller", PolicyDigest: strings.Repeat("d", 64)}}
	config := auth.ProducerConfig{Schema: auth.Schema, Profile: auth.Profile, Issuer: "fixture-issuer", Audience: "fixture-audience",
		MaxGrantLease: time.Hour, ClockSkew: time.Second, CurrentReadLease: 30 * time.Second, MaxRevocationBound: 30 * time.Second, IOTimeout: 20 * time.Second,
		MaxFrameBytes: frame, MaxGrants: 8, MaxConnections: 64, Launches: []auth.LaunchPolicy{{ID: launchID, GrantVolume: "fixture-grant", Scope: s.Policy, Launch: launch}}}
	grants := root("grant")
	controller, err := auth.NewController(config, auth.ProducerResources{Private: root("private"), Current: root("current"), Bootstrap: root("bootstrap"),
		Grants: map[string]*os.Root{launchID: grants}, Binding: auth.ProducerBinding{Engine: "fixture-engine", ContainerID: strings.Repeat("a", 64), PlanDigest: strings.Repeat("b", 64),
			Cell: s.Policy.Cell, PrivateVolume: "fixture-control", CurrentVolume: "fixture-current", BootstrapVolume: "fixture-bootstrap"}}, wall{})
	if err != nil {
		t.Fatal(err)
	}
	s.controller, s.GrantSocket = controller, filepath.Join(grants.Name(), "grant.sock")
	t.Cleanup(func() { _ = controller.Close() })
	s.control(t, auth.ControlCommand{Operation: auth.Initialize})
	permit, err := celllaunch.NewAuthorityPermit(launch)
	if err != nil {
		t.Fatal(err)
	}
	s.control(t, auth.ControlCommand{Operation: auth.Register, Lease: time.Hour, Launch: &auth.LaunchBinding{ID: launchID, Permit: permit,
		Observation: celllaunch.ContainerObservation{State: celllaunch.Owned, Scope: celllaunch.Scope{Cell: launch.Cell, Role: string(launch.Kind), LaunchID: launchID, OS: "linux"}, Identity: launch.Container}}})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 2)
	go func() { done <- controller.ServeCurrent(ctx, auth.CurrentChannel{}) }()
	go func() { done <- controller.ServeGrant(ctx, auth.GrantChannel{LaunchID: launchID}) }()
	t.Cleanup(func() {
		cancel()
		for range 2 {
			if err := <-done; err != nil {
				t.Error("authority channel", err)
			}
		}
	})
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, grantErr := auth.ReadGrant(context.Background(), s.GrantSocket, frame, time.Second)
		_, currentErr := os.Lstat(filepath.Join(dir, "current", "current.sock"))
		if grantErr == nil && currentErr == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("authority channels did not open", grantErr, currentErr)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// provision migrates an owned database and installs the profile through the operator
// API, as an operator would, under the two restricted roles.
func (s *Stack) provision(t *testing.T, dir string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	f := pgtestfixture.New(t)
	c := store.Config{Host: f.Config.Host, Port: f.Config.Port, User: f.Config.User, Password: f.Config.Password, Database: f.Config.Database, Timeout: 5 * time.Second}
	if err := store.Migrate(ctx, c); err != nil {
		t.Fatal(err)
	}
	admin, err := f.ConnectOwned(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = admin.Close() }()
	var version int
	var now time.Time
	if err := admin.QueryRowContext(ctx, `SELECT current_setting('server_version_num')::int, clock_timestamp()`).Scan(&version, &now); err != nil {
		t.Fatal(err)
	}
	roles := f.NewRoles(t)
	profile := store.RefreshRoleProfile{Database: c.Database, Operator: roles.Operator.User, Runtime: roles.Runtime.User}
	manifest, err := profile.SQL()
	if err != nil {
		t.Fatal(err)
	}
	hasMaintain := version >= 170000
	if !hasMaintain {
		// The production profile asks about a privilege PostgreSQL added in 17. An older
		// test server gets every other grant and check, and the plain opener below.
		manifest = strings.ReplaceAll(manifest, ",'MAINTAIN'", "")
	}
	if _, err := admin.ExecContext(ctx, manifest); err != nil {
		t.Fatal("role manifest refused", err)
	}
	c.User, c.Password = roles.Operator.User, roles.Operator.Password
	operator, err := store.Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = operator.Close() }()
	l, p := s.ServerConfig.Limits, s.Policy.Caller
	usage := store.RefreshInitialUsage{Known: true, WindowAt: now.UTC().Truncate(time.Microsecond), Provenance: "fixture-baseline"}
	if _, err := operator.ProvisionRefresh(ctx, store.RefreshProvision{
		Config: store.RefreshConfig{SourceID: s.Policy.SourceID, AdmissionID: p.AdmissionID, AccessEpoch: p.AccessEpoch, ConfigEpoch: p.ConfigEpoch, PolicyClass: p.PolicyClass, PolicyEpoch: p.PolicyEpoch, Limits: p.Limits,
			Native:       store.NativeLimits{CallerPerWindow: l.CallerPerWindow, AdmissionPerWindow: l.AdmissionPerWindow, SourcePerWindow: l.SourcePerWindow, PerFill: l.PerFill, Concurrent: l.Concurrent, Reservations: l.Reservations, Window: p.Limits.FillWindow},
			PollInterval: time.Duration(l.PollIntervalMS) * time.Millisecond},
		Source: store.RefreshInitialSource{Usage: usage, RetryKnown: true}, Admission: usage, Callers: []store.RefreshInitialCaller{{ID: callerID, Usage: usage}},
	}); err != nil {
		t.Fatal("operator provisioning refused", err)
	}
	ca := os.Getenv(tlsCAEnv)
	if ca == "" || !hasMaintain {
		withTLS := ca != ""
		s.open = func(ctx context.Context, c store.Config, _ store.RefreshRoleProfile) (*store.DB, error) {
			if !withTLS {
				c.TLS = nil // a loopback test container without a certificate
			}
			return store.Open(ctx, c)
		}
	}
	if ca == "" {
		ca = certificate(t, dir)
	}
	s.database = newLink(t, net.JoinHostPort(c.Host, strconv.Itoa(int(c.Port))))
	s.ServerConfig.Database = serve.DatabaseConfig{Host: "127.0.0.1", Port: s.database.port(), Name: c.Database, RuntimeRole: roles.Runtime.User, OperatorRole: roles.Operator.User,
		PasswordFile: secret(t, dir, "password", roles.Runtime.Password), CAFile: ca, TimeoutMS: 20_000}
}

func secret(t *testing.T, dir, name, value string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(value+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// certificate writes a throwaway CA so the configuration is complete when the test
// container has no TLS of its own.
func certificate(t *testing.T, dir string) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "fixture"}, NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
