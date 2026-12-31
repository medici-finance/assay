package serve

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/medici-finance/assay/forgeread/mirror"
	"github.com/medici-finance/assay/tools/desk/internal/celllaunch"
	"github.com/medici-finance/assay/tools/desk/internal/commstransport"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/auth"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/server"
	"github.com/medici-finance/assay/workflow/store"
)

// Fixture replaces the two things an owned test cannot supply for real. No field is
// reachable from a configuration file, and the program passes the zero value.
type Fixture struct {
	Client      *http.Client
	OpenRuntime func(context.Context, store.Config, store.RefreshRoleProfile) (*store.DB, error)
}

// MaxInventoryInterval is the longest a policy may leave between full walks. Only a full
// walk shows that an issue was deleted or moved away, so a reader never sees one later
// than this interval plus the age it accepts.
const MaxInventoryInterval = 15 * time.Minute

type wallClock struct{}

func (wallClock) Now() time.Time { return time.Now() }

// Run serves until ctx ends. Every check that needs no I/O comes first, then the
// authority's public record, then the database, and the listener last, so a refusal
// never leaves an endpoint behind. status receives nonsecret progress lines.
func Run(ctx context.Context, c Config, status io.Writer, fixture Fixture) error {
	if err := c.validate(); err != nil {
		return err
	}
	verifier, err := openVerifier(c.Authority)
	if err != nil {
		return err
	}
	policy := verifier.Policy()
	admission := &tokenAdmission{id: policy.Scope.AdmissionID, repository: policy.Scope.Repository, path: c.TokenFile}
	open := func() (*deskkit.MirrorReadSource, error) {
		token, err := readSecret(c.TokenFile)
		if err != nil {
			return nil, err
		}
		owner, name, _ := strings.Cut(c.Repository, "/")
		return deskkit.NewMirrorServingSource(deskkit.ForgeRepo{Owner: owner, Name: name}, token, fixture.Client)
	}
	source, err := open()
	if err != nil {
		return fmt.Errorf("forgeserve: source: %w", err)
	}
	if source.RepositoryID() != policy.Scope.Repository {
		return refuse("repository is not the one the caller authority admits")
	}
	if every := policy.Caller.Limits.Refresh.FullInventoryInterval; every > MaxInventoryInterval {
		return fmt.Errorf("%w: the caller policy leaves %s between full walks; at most %s is served", ErrConfig, every, MaxInventoryInterval)
	}
	connection, err := c.Database.connection()
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(status, "forgeserve: UNQUALIFIED read-only server for %s %ss; database %s at %s:%d as %s; socket %s\n",
		c.Repository, policy.Scope.Kind, c.Database.Name, c.Database.Host, c.Database.Port, c.Database.RuntimeRole, c.Socket)
	caller := policy.Caller
	handler, err := server.OpenMirrorQuery(ctx, server.MirrorQueryConfig{
		Connection: connection,
		Roles:      store.RefreshRoleProfile{Database: c.Database.Name, Operator: c.Database.OperatorRole, Runtime: c.Database.RuntimeRole},
		Profile: store.RefreshConfig{SourceID: policy.SourceID, AdmissionID: caller.AdmissionID, AccessEpoch: caller.AccessEpoch,
			ConfigEpoch: caller.ConfigEpoch, PolicyClass: caller.PolicyClass, PolicyEpoch: caller.PolicyEpoch, Limits: caller.Limits,
			Native: c.Limits.native(caller.Limits.FillWindow), PollInterval: milliseconds(c.Limits.PollIntervalMS)},
		Limits:     store.MirrorLimits{MaxRecords: c.Limits.MaxRecords, MaxBytes: c.Limits.MaxBytes},
		Provenance: c.Provenance, Verifier: verifier, Admission: admission, Source: source, OpenSource: open,
		OpenRuntime: fixture.OpenRuntime,
	})
	if err != nil {
		return fmt.Errorf("forgeserve: open: %w", err)
	}
	defer func() { _ = handler.Close() }()
	standing, err := handler.Standing(ctx)
	if err != nil {
		return fmt.Errorf("forgeserve: this source has no provisioned request allowance: %w", err)
	}
	_, _ = fmt.Fprintf(status, "forgeserve: %d of %d lifetime forge requests left for this source; at 0 every refresh is held until an operator acts\n", standing.Left, standing.Limit)
	if why, lasting := standing.Cause.Text(); lasting {
		_, _ = fmt.Fprintf(status, "forgeserve: STOPPED: this source will not be refreshed until an operator acts: %s\n", why)
	}
	records, bytes, err := handler.Usage(ctx)
	if err != nil {
		return fmt.Errorf("forgeserve: stored copy: %w", err)
	}
	_, _ = fmt.Fprintf(status, "forgeserve: the copy holds %d of at most %d issues, closed ones included, in %d of at most %d bytes; past either limit every refresh fails\n",
		records, c.Limits.MaxRecords, bytes, c.Limits.MaxBytes)
	if err := commstransport.RemoveStale(c.Socket); err != nil {
		return fmt.Errorf("forgeserve: socket: %w", err)
	}
	ln, err := commstransport.Listen(c.Socket)
	if err != nil {
		return fmt.Errorf("forgeserve: socket: %w", err)
	}
	defer func() { _ = ln.Close() }()
	_, _ = fmt.Fprintln(status, "forgeserve: serving")
	return handler.Serve(ctx, ln)
}

func openVerifier(c AuthorityConfig) (*auth.Verifier, error) {
	root, err := os.OpenRoot(c.BootstrapDir)
	if err != nil {
		return nil, fmt.Errorf("forgeserve: caller authority: %w", auth.ErrHeld)
	}
	defer func() { _ = root.Close() }()
	cfg, err := auth.LoadVerifierConfig(root, c.LaunchID, celllaunch.MaxRecordBytes)
	if err != nil {
		return nil, fmt.Errorf("forgeserve: caller authority: %w", err)
	}
	current, err := auth.NewCurrentClient(auth.CurrentConfig{Path: c.CurrentSocket, Bootstrap: cfg.Bootstrap,
		MaxFrameBytes: cfg.MaxFrameBytes, IOTimeout: milliseconds(c.IOTimeoutMS)}, wallClock{})
	if err != nil {
		return nil, fmt.Errorf("forgeserve: caller authority: %w", err)
	}
	verifier, err := auth.NewVerifier(cfg, current, wallClock{})
	if err != nil {
		return nil, fmt.Errorf("forgeserve: caller authority: %w", err)
	}
	return verifier, nil
}

// tokenAdmission is the server's own standing to hold a repository's rows: the
// operator's token file, present and owner-only. Removing the file withdraws access,
// and the store then refuses stored rows as well as new reads. It is separate from the
// caller's grant, which the verifier checks.
type tokenAdmission struct {
	id         string
	repository mirror.RepositoryID
	path       string
}

func (a *tokenAdmission) ID() string { return a.id }

func (a *tokenAdmission) Authorize(ctx context.Context, repository mirror.RepositoryID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if repository != a.repository {
		return mirror.ErrPermission
	}
	if _, err := readSecret(a.path); err != nil {
		return mirror.ErrPermission
	}
	return nil
}

var errSecret = errors.New("forgeserve: a credential file is missing, empty, a link or not owner-only")

// readSecret reads an owner-only file under the shared custody rule. Its error names
// no path and no content.
func readSecret(path string) (string, error) {
	target, info, err := deskkit.LstatCustody(path, deskkit.CustodyNoLinks)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16<<10 || deskkit.VerifyCustodyOwnerOnly(target, info) != nil {
		return "", errSecret
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		return "", errSecret
	}
	value := strings.TrimSpace(string(raw))
	if value == "" || strings.ContainsAny(value, " \t\r\n") {
		return "", errSecret
	}
	return value, nil
}

func (c DatabaseConfig) connection() (store.Config, error) {
	password, err := readSecret(c.PasswordFile)
	if err != nil {
		return store.Config{}, err
	}
	pem, err := os.ReadFile(c.CAFile)
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(pem) {
		return store.Config{}, refuse("database.caFile holds no certificate")
	}
	return store.Config{Host: c.Host, Port: c.Port, User: c.RuntimeRole, Database: c.Name, Password: password,
		TLS: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}, Timeout: milliseconds(c.TimeoutMS)}, nil
}
