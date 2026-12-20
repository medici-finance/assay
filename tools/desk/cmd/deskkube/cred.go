package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// expiryWarn is how close to expiry the token must be before deskkube warns once on stderr.
const expiryWarn = 24 * time.Hour

// cred is a kubeconfig that passed every check.
type cred struct {
	path   string
	raw    []byte
	user   string    // the kubeconfig's one user entry name
	server string    // the one cluster's server URL
	expiry time.Time // zero when the token carries no exp claim
}

// now is the clock the expiry check reads; tests pin it.
var now = time.Now

// checkCred applies the credential checks to the configured kubeconfig. Every failure is
// unverifiable (exit 6). The token's expiry is read in-process and never printed.
func checkCred(path string) (*cred, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, deskkit.Unverifiable("kubeconfig "+path+" is missing or unreadable", err)
	}
	if !fi.Mode().IsRegular() {
		return nil, deskkit.Unverifiable("kubeconfig "+path+" is not a regular file", nil)
	}
	if err := checkPrivate(path, fi, true); err != nil {
		return nil, deskkit.Unverifiable("kubeconfig: "+err.Error(), nil)
	}
	raw, err := os.ReadFile(path) // #nosec G304 -- the adopter-configured kubeconfig, checked above
	if err != nil {
		return nil, deskkit.Unverifiable("cannot read kubeconfig "+path, err)
	}
	kc, err := clientcmd.Load(raw)
	if err != nil {
		return nil, deskkit.Unverifiable("kubeconfig "+path+" does not parse", err)
	}
	if n := len(kc.Clusters); n != 1 {
		return nil, deskkit.Unverifiable(fmt.Sprintf("kubeconfig holds %d clusters, want exactly 1", n), nil)
	}
	if n := len(kc.AuthInfos); n != 1 {
		return nil, deskkit.Unverifiable(fmt.Sprintf("kubeconfig holds %d users, want exactly 1", n), nil)
	}
	if n := len(kc.Contexts); n != 1 {
		return nil, deskkit.Unverifiable(fmt.Sprintf("kubeconfig holds %d contexts, want exactly 1", n), nil)
	}
	c := &cred{path: path, raw: raw}
	var ai *clientcmdapi.AuthInfo
	for name, a := range kc.AuthInfos {
		c.user, ai = name, a
	}
	for name := range kc.Contexts {
		if kc.CurrentContext != name {
			return nil, deskkit.Unverifiable(fmt.Sprintf("kubeconfig current-context is %q, want its one context %q", kc.CurrentContext, name), nil)
		}
	}
	for _, cl := range kc.Clusters {
		c.server = cl.Server
		if why := clusterOverride(cl); why != "" {
			return nil, deskkit.Unverifiable("kubeconfig cluster sets "+why, nil)
		}
	}
	if why := notBearerOnly(ai); why != "" {
		return nil, deskkit.Unverifiable("kubeconfig user is not a bearer token alone: "+why, nil)
	}
	exp, err := tokenExpiry(ai.Token)
	if err != nil {
		return nil, deskkit.Unverifiable("kubeconfig token: "+err.Error(), nil)
	}
	if !now().Before(exp) {
		return nil, deskkit.Unverifiable("kubeconfig token has expired", nil)
	}
	c.expiry = exp
	return c, nil
}

// clusterOverride names the first cluster-entry field that would switch off TLS checks or send
// kubectl's traffic elsewhere: the kubeconfig forms of flags the argv policy refuses.
func clusterOverride(cl *clientcmdapi.Cluster) string {
	switch {
	case cl.InsecureSkipTLSVerify:
		return "insecure-skip-tls-verify"
	case cl.ProxyURL != "":
		return "proxy-url"
	case cl.TLSServerName != "":
		return "tls-server-name"
	}
	return ""
}

// notBearerOnly names the first credential kind on the user other than an inline bearer token,
// or "" when the user carries exactly that.
func notBearerOnly(a *clientcmdapi.AuthInfo) string {
	switch {
	case a == nil:
		return "no user entry"
	case a.ClientCertificate != "" || len(a.ClientCertificateData) > 0 || a.ClientKey != "" || len(a.ClientKeyData) > 0:
		return "client certificate"
	case a.Exec != nil:
		return "exec plugin"
	case a.AuthProvider != nil:
		return "auth provider"
	case a.Username != "" || a.Password != "":
		return "basic auth"
	case a.Impersonate != "" || a.ImpersonateUID != "" || len(a.ImpersonateGroups) > 0 || len(a.ImpersonateUserExtra) > 0:
		return "impersonation"
	case a.TokenFile != "":
		return "token file (inline the token)"
	case a.Token == "":
		return "no token"
	}
	return ""
}

// tokenExpiry reads the JWT exp claim. A token that is not a JWT cannot be checked and is
// refused, and so is a JWT with no exp (a non-expiring legacy service-account token).
func tokenExpiry(tok string) (time.Time, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return time.Time{}, fmt.Errorf("not a JWT, so its expiry cannot be checked")
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return time.Time{}, fmt.Errorf("JWT payload does not decode")
	}
	var claims struct {
		Exp *json.Number `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return time.Time{}, fmt.Errorf("JWT payload is not JSON")
	}
	if claims.Exp == nil {
		return time.Time{}, fmt.Errorf("JWT has no exp claim; use a credential that expires")
	}
	f, err := claims.Exp.Float64()
	if err != nil {
		return time.Time{}, fmt.Errorf("JWT exp is not a number")
	}
	return time.Unix(int64(f), 0), nil
}

// expiryLabel is the audit form of the expiry, RFC 3339; "" before the credential is checked.
func (c *cred) expiryLabel() string {
	if c == nil {
		return ""
	}
	return c.expiry.UTC().Format(time.RFC3339)
}

// soon reports whether the token expires within expiryWarn.
func (c *cred) soon() bool {
	return c.expiry.Sub(now()) < expiryWarn
}
