package deskkit

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// TransportSettings is administrator-installed, outside both the checkout
// and the command's config search path. It never contains a token.
type TransportSettings struct {
	GitLabOrigin string `json:"gitlab_origin"`
	GitHubOrigin string `json:"github_origin"`
	FetchCA      string `json:"fetch_ca"`
	FetchProxy   string `json:"fetch_proxy"`
}

var loadTransportSettings = func() (TransportSettings, error) {
	return transportSettingsFor(runtime.GOOS)
}

func transportSettingsFor(platform string) (TransportSettings, error) {
	// Windows has no root-owned installation path. Keep GitHub's default
	// available and refuse operations that require installed GitLab policy.
	if platform == "windows" {
		return TransportSettings{}, nil
	}
	path := "/etc/assay/transport.json"
	if platform == "darwin" {
		path = "/private/etc/assay/transport.json"
	}
	data, err := readInstalled(path, HotfixRootOwned())
	if errors.Is(err, os.ErrNotExist) {
		return TransportSettings{}, nil
	}
	if err != nil {
		return TransportSettings{}, Unverifiable("cannot verify operator transport settings", err)
	}
	var settings TransportSettings
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&settings) != nil || d.Decode(new(any)) != io.EOF {
		return TransportSettings{}, Refused("invalid operator transport settings")
	}
	return settings, nil
}

// HTTPSOrigin compares endpoints in a common form. No request path, userinfo,
// query or fragment belongs in an instance origin, even an empty delimiter.
func HTTPSOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || !IsBareGitHost(u.Hostname()) || strings.ContainsAny(raw, "?#") || u.RawPath != "" || (u.Path != "" && u.Path != "/") || strings.HasSuffix(u.Host, ":") {
		return "", Refused("instance is not https or has an invalid origin")
	}
	host := strings.ToLower(u.Hostname())
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return "", Refused("invalid instance port")
		}
		if n != 443 {
			host += ":" + strconv.Itoa(int(n))
		}
	}
	return "https://" + host, nil
}

// GitLabOrigin is the single destination for this installation's PATs.
func GitLabOrigin() (string, error) {
	s, err := loadTransportSettings()
	if err != nil {
		return "", err
	}
	origin, err := HTTPSOrigin(s.GitLabOrigin)
	if err != nil {
		return "", Unverifiable("configure gitlab_origin in operator transport settings", err)
	}
	return origin, nil
}

// ApprovedGitLabAPIBase validates the full REST URL used by provisioning
// and rotation. Self-hosted deployments may mount GitLab under a subpath.
func ApprovedGitLabAPIBase(raw string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || strings.ContainsAny(raw, "?#") || !strings.HasSuffix(u.Path, "/api/v4") {
		return "", Unverifiable("GITLAB_API_BASE must be an HTTPS REST URL ending in /api/v4", nil)
	}
	origin, err := GitLabOrigin()
	if err != nil {
		return "", err
	}
	requested, err := HTTPSOrigin("https://" + u.Host)
	if err != nil || requested != origin {
		return "", Unverifiable("GITLAB_API_BASE differs from the approved GitLab endpoint", nil)
	}
	return origin + u.EscapedPath(), nil
}

// A launcher may assert the configured destination but cannot select one.
func gitlabAPIBase() (string, error) {
	origin, err := GitLabOrigin()
	if err != nil {
		return "", err
	}
	if raw := os.Getenv("GITLAB_API_BASE"); raw != "" {
		base, err := HTTPSOrigin(strings.TrimSuffix(strings.TrimSuffix(raw, "/"), "/api/v4"))
		if err != nil || base != origin {
			return "", Unverifiable("GITLAB_API_BASE differs from the approved GitLab endpoint", nil)
		}
	}
	return origin, nil
}

// ClaimInstance binds a roster entry to the operator's instance. The checkout
// can confirm the instance but cannot select a forge or a credential family.
func ClaimInstance(slug string) (ForgeKind, string, error) {
	kind := ForgeKind(EffectiveConfig().RepoForges[strings.ToLower(slug)])
	if !ValidRepoSlug(slug) || (kind != ForgeGitHub && kind != ForgeGitLab) {
		return "", "", Refused("configure the claim repository in " + EnvRepoForges)
	}
	var origin string
	if kind == ForgeGitLab {
		base, err := gitlabAPIBase()
		if err != nil {
			return "", "", err
		}
		origin = base
	} else {
		s, err := loadTransportSettings()
		if err != nil {
			return "", "", err
		}
		origin = s.GitHubOrigin
		if origin == "" {
			origin = "https://github.com"
		}
	}
	canonical, err := HTTPSOrigin(origin)
	if err != nil {
		return "", "", err
	}
	return kind, strings.TrimPrefix(canonical, "https://"), nil
}

// FetchTransport returns only settings with an administrator-controlled source.
func FetchTransport() (ca, proxy string, err error) {
	s, err := loadTransportSettings()
	if err != nil {
		return "", "", err
	}
	if s.FetchCA != "" {
		if !filepath.IsAbs(s.FetchCA) {
			return "", "", Refused("fetch_ca must be absolute")
		}
		if _, err := checkedFile(s.FetchCA, false, HotfixRootOwned()); err != nil {
			return "", "", Unverifiable("cannot verify operator fetch CA", err)
		}
	}
	if s.FetchProxy != "" {
		proxy, err = HTTPSOrigin(s.FetchProxy)
		if err != nil {
			return "", "", err
		}
	}
	return s.FetchCA, proxy, nil
}

// SetGitLabOriginForTest supplies only the public destination to a fixture.
// A production binary cannot replace the installation's transport policy.
func SetGitLabOriginForTest(origin string) func() {
	if !testing.Testing() {
		panic("test-only transport fixture")
	}
	prev := loadTransportSettings
	loadTransportSettings = func() (TransportSettings, error) { return TransportSettings{GitLabOrigin: origin}, nil }
	return func() { loadTransportSettings = prev }
}

// PushGuardEnv is the complete environment of an authenticated pre-push check.
// The guard must stop on a failed PR lookup before deskgit requests a token.
func PushGuardEnv(home string) []string {
	return []string{"PATH=" + DeskPath, "HOME=" + home, "GIT_TERMINAL_PROMPT=0", "DESKPUSHGUARD_REQUIRE_LOOKUP=1", "KUBECONFIG=" + os.DevNull}
}
