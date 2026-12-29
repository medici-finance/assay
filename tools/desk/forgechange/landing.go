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
	// LandingAccount is the answer of Landing.Who.
	LandingAccount = deskkit.StandaloneLandingAccount
	// RateLimited asks for a pause before any further write. Find it with errors.As.
	RateLimited = deskkit.StandaloneRateLimited
	// TokenSource is asked for the credential of every request, by several goroutines at a time.
	TokenSource = deskkit.StandaloneTokenSource
)

// The outcomes of a request, for errors.Is. An error that is neither of them nor RateLimited leaves the outcome
// unknown: look before trying again.
var (
	// ErrMoved: the ref or change is not at the expected commit. Nothing was written, except by Approve on GitLab, which may
	// have withdrawn an older approval.
	ErrMoved = deskkit.ErrStandaloneMoved
	// ErrRefused: the forge definitely rejected the request. Nothing was written, except by Approve on GitLab, which takes several
	// requests: the ones before may have been carried out.
	ErrRefused = deskkit.ErrStandaloneRefused
)

// TokenFunc is a TokenSource. For GitLab, which has no short-lived tokens for an account, reading a mounted secret
// file here takes a new token up as soon as it is there.
type TokenFunc func(context.Context) (string, error)

func (f TokenFunc) Token(ctx context.Context) (string, error) { return f(ctx) }

// LandingConfig names one repository and one account. It has no policy for texts, unlike Config: see NewLanding.
type LandingConfig struct {
	Forge string // github or gitlab
	// URL is, on GitHub, the root of its REST API: https://api.github.com. On GitLab it is the address of the server, with its
	// port and path: https://gitlab.example.com:8443/git.
	URL string
	// Repository is owner/name. On GitLab the project may be in subgroups: group/subgroup/name.
	Repository string
	Tokens     TokenSource
	// HTTPClient brings the transport, with a proxy or an authority of its own if need be. Without one it is Go's default,
	// which takes the proxy from the environment. Nothing else is read from the environment or the disk.
	HTTPClient *http.Client
	// AllowHTTP lets the credential travel unencrypted to an http:// address, whatever host that is. It is meant for a server
	// inside the same cluster and for a fake in a test. A proxy on the way sees the credential too.
	AllowHTTP bool
}

// NewLanding makes no request. Its client doesn't check texts, as the other writers in this package do: the caller makes sure that a
// title or body may be seen by everybody who can see the repository.
func NewLanding(cfg LandingConfig) (*Landing, error) {
	return deskkit.NewStandaloneLanding(deskkit.StandaloneLandingConfig{
		Kind: deskkit.ForgeKind(cfg.Forge), URL: cfg.URL, Repository: cfg.Repository, Tokens: cfg.Tokens,
		HTTPClient: cfg.HTTPClient, AllowHTTP: cfg.AllowHTTP,
	})
}
