package gitcore

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func gatewayHome(t *testing.T, config string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	if err := os.WriteFile(filepath.Join(dir, ".gitconfig"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGatewayHeaders(t *testing.T) {
	const key = "\textraHeader = X-Key: k\n"
	at := func(u string) string { return "[http \"" + u + "\"]\n" }
	for name, tc := range map[string]struct {
		config, url string
		want        int
	}{
		"same host":          {at("https://git.example/") + key, "https://git.example/api/v4/user", 1},
		"no slash":           {at("https://git.example") + key, "https://git.example/o/n.git", 1},
		"port 443 and case":  {at("https://Git.example:443/") + key, "https://git.example/", 1},
		"two headers":        {at("https://git.example/") + key + "\textraHeader = X-Two: 2\n", "https://git.example/", 2},
		"Git's reset":        {at("https://git.example/") + key + "\textraHeader =\n", "https://git.example/", 0},
		"another host":       {at("https://git.example/") + key, "https://git.example.evil.test/", 0},
		"a subdomain":        {at("https://git.example/") + key, "https://a.git.example/", 0},
		"another port":       {at("https://git.example/") + key, "https://git.example:8443/", 0},
		"plain http":         {at("https://git.example/") + key, "http://git.example/", 0},
		"plain http setting": {at("http://git.example/") + key, "http://git.example/", 0},
		"no host in the key": {"[http]\n" + key, "https://git.example/", 0},
		"part of a host":     {at("https://git.example/team/") + key, "https://git.example/team/n.git", 0},
		"a user in the key":  {at("https://me@git.example/") + key, "https://git.example/", 0},
		"Authorization":      {at("https://git.example/") + "\textraHeader = AUTHORIZATION: basic eA\n", "https://git.example/", 0},
		"a GitLab token":     {at("https://git.example/") + "\textraHeader = Private-Token: x\n", "https://git.example/", 0},
		"acting as a user":   {at("https://git.example/") + "\textraHeader = Sudo: root\n", "https://git.example/", 0},
		"a hidden token":     {at("https://git.example/") + "\textraHeader = \"X-Key: k\\nAuthorization: Basic eA\"\n", "https://git.example/", 0},
		"an underscore":      {at("https://git.example/") + "\textraHeader = Private_Token: x\n", "https://git.example/", 0},
		"another's reset":    {at("https://git.example/") + key + at("https://b.example/") + "\textraHeader =\n", "https://git.example/", 1},
		"a file Git rejects": {"[http \"https://git.example/\"\n" + key, "https://git.example/", 0},
		"nothing configured": {"", "https://git.example/", 0},
	} {
		t.Run(name, func(t *testing.T) {
			gatewayHome(t, tc.config)
			u, err := url.Parse(tc.url)
			if err != nil {
				t.Fatal(err)
			}
			if got := GatewayHeaders(u); len(got) != tc.want {
				t.Fatalf("got %d headers, want %d", len(got), tc.want)
			}
		})
	}
}

func TestGatewayIgnoresIdentityHeaders(t *testing.T) {
	for _, name := range []string{"Authorization", "Proxy-Authorization", "Cookie", "Private-Token", "Job-Token", "Deploy-Token", "Sudo"} {
		gatewayHome(t, "[http \"https://git.example/\"]\n\textraHeader = "+name+": x\n")
		if got := readGatewayHeaders(); len(got) != 0 {
			t.Errorf("%s was taken", name)
		}
	}
}

func TestGatewayReadsGitsFiles(t *testing.T) {
	config := []byte("[http \"https://git.example/\"]\n\textraHeader = X-Key: k\n")
	for _, variable := range []string{"XDG_CONFIG_HOME", "GIT_CONFIG_GLOBAL"} {
		t.Run(variable, func(t *testing.T) {
			gatewayHome(t, "")
			dir := t.TempDir()
			file := filepath.Join(dir, "git", "config")
			if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, config, 0o600); err != nil {
				t.Fatal(err)
			}
			if variable == "GIT_CONFIG_GLOBAL" {
				dir = file
			}
			t.Setenv(variable, dir)
			if got := readGatewayHeaders(); len(got) != 1 {
				t.Fatalf("got %d headers, want 1", len(got))
			}
		})
	}
}

func TestGatewayHeaderStaysWithItsHost(t *testing.T) {
	var got http.Header
	other := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.Header }))
	defer other.Close()
	forge := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header
		if r.URL.Path == "/away" {
			http.Redirect(w, r, other.URL, http.StatusFound)
		}
	}))
	defer forge.Close()

	gatewayHome(t, "")
	base := forge.Client().Transport // it trusts both: httptest has one certificate
	if GatewayTransport(base) != base {
		t.Fatal("nothing is configured, and the transport changed")
	}
	gatewayHome(t, "[http \""+forge.URL+"/\"]\n\textraHeader = X-Key: k\n")
	client := &http.Client{Transport: GatewayTransport(base)}
	do := func(path, own string) string {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, forge.URL+path, nil)
		if own != "" {
			req.Header.Set("X-Key", own)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return got.Get("X-Key")
	}
	if v := do("/", ""); v != "k" {
		t.Errorf("the forge got %q", v)
	}
	if v := do("/", "own"); v != "own" {
		t.Errorf("a tool's own header became %q", v)
	}
	gatewayHome(t, "[http \""+forge.URL+"/\"]\n\textraHeader = X-Key: k\n\textraHeader = X-Key: two\n")
	client.Transport = GatewayTransport(base)
	req, _ := http.NewRequest(http.MethodGet, forge.URL, nil)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if v := got.Values("X-Key"); len(v) != 2 {
		t.Errorf("Git sends both values of one header, this sent %q", v)
	}
	if len(req.Header) != 0 {
		t.Errorf("the caller's request was changed: %v", req.Header)
	}
	if v := do("/away", ""); v != "" {
		t.Errorf("a redirect carried %q to another host", v)
	}
}
