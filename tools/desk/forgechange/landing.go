package forgechange

import (
	"context"
	"net/http"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

type (
	// Landing makes the calls of a service that opens, approves and lands changes by itself. Any number of
	// goroutines may use one.
	Landing = deskkit.StandaloneLanding
	// OpenPR is one row of Landing.OpenPRs.
	OpenPR = deskkit.StandaloneOpenPR
	// GitAccess is what one git command needs: see Landing.Git.
	GitAccess = deskkit.StandaloneGitAccess
	// RateLimited asks for a pause before any further write. Find it with errors.As.
	RateLimited = deskkit.StandaloneRateLimited
	// TokenSource is asked for the credential of every request, by several goroutines at a time.
	TokenSource = deskkit.StandaloneTokenSource
)

// The outcomes of a request, for errors.Is. An error that is neither of them nor RateLimited leaves the outcome
// unknown: look before trying again.
var (
	// ErrMoved: the ref or change is not at the expected commit. Nothing was written.
	ErrMoved = deskkit.ErrStandaloneMoved
	// ErrRefused: the forge definitely rejected the request. Nothing was written.
	ErrRefused = deskkit.ErrStandaloneRefused
)

// TokenFunc is a TokenSource. For GitLab, which has no short-lived tokens for an account, reading a mounted secret
// file here takes a new token up as soon as it is there.
type TokenFunc func(context.Context) (string, error)

func (f TokenFunc) Token(ctx context.Context) (string, error) { return f(ctx) }

// LandingConfig names one repository and one account.
type LandingConfig struct {
	Forge string // github or gitlab
	// URL is the web address of the installation, with its port and path: https://github.com,
	// https://gitlab.example.com:8443/git.
	URL string
	// APIURL is only needed where the API is not in its usual place.
	APIURL string
	// Repository is owner/name. On GitLab the project may be in subgroups: group/subgroup/name.
	Repository string
	Tokens     TokenSource
	// HTTPClient brings its own transport, which then has to know the proxy and the certificate authority. Without
	// one the proxy comes from the environment and the authority from CAFile and the system.
	HTTPClient *http.Client
	// CAFile is a PEM file with the installation's own certificate authority. git gets it too.
	CAFile string
	// AllowHTTP lets the credential travel unencrypted, to a fake in a test.
	AllowHTTP bool
}

// NewLanding makes no request.
func NewLanding(cfg LandingConfig) (*Landing, error) {
	return deskkit.NewStandaloneLanding(deskkit.StandaloneLandingConfig{
		Kind: deskkit.ForgeKind(cfg.Forge), URL: cfg.URL, APIURL: cfg.APIURL, Repository: cfg.Repository, Tokens: cfg.Tokens,
		HTTPClient: cfg.HTTPClient, CAFile: cfg.CAFile, AllowHTTP: cfg.AllowHTTP,
	})
}
