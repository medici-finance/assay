// Package inboxsetup hosts the attended local GitHub registration flow.
// Only a matching cell, explicit local operator and successful checks start it.
package inboxsetup

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/deskd/config/schema"
	"github.com/medici-finance/assay/deskd/internal/priority"
)

//go:embed setup.html
var page string
var view = template.Must(template.New("inbox").Parse(page))
var login = regexp.MustCompile("^[A-Za-z0-9]+(-[A-Za-z0-9]+)*$")
var repoName = regexp.MustCompile("^[a-zA-Z0-9_.-]+$")
var oauthValue = regexp.MustCompile("^[A-Za-z0-9_.-]{8,256}$")

type Profile struct {
	Cell, Addr, Base, Root, Harness, Answerer string
	Roster                                    priority.Roster
	Repos, Owners                             []string
	ByOwner                                   map[string][]string
}

func New(file *schema.File, cell, addr, root, roster, harness string) (*Profile, error) {
	host, port, err := net.SplitHostPort(addr)
	n, _ := strconv.Atoi(port)
	if err != nil || host != "127.0.0.1" || n < 1 || n > 65535 || strconv.Itoa(n) != port {
		return nil, errors.New("choose a 127.0.0.1 address and a fixed port")
	}
	if file == nil || len(file.Cells) != 1 || file.Cells[0].Name != cell || !regexp.MustCompile("^[a-z0-9][a-z0-9-]*$").MatchString(cell) || !filepath.IsAbs(root) || !filepath.IsAbs(roster) {
		return nil, errors.New("select one matching cell and absolute inbox and roster paths")
	}
	c := file.Cells[0]
	r, err := priority.ReadRoster(roster)
	if err != nil {
		return nil, err
	}
	answerer := c.AnswerAs
	if answerer == "" {
		answerer = r.Ratifier
	}
	if c.AllowAnonymousRead || !r.Human(answerer) {
		return nil, errors.New("local inbox requires private access and a consistent cell answerer")
	}
	p := &Profile{Answerer: answerer, Cell: cell, Addr: addr, Base: "http://" + addr, Root: root, Harness: harness, Roster: r, Repos: slices.Clone(c.Repos), ByOwner: map[string][]string{}}
	for _, slug := range p.Repos {
		org, name, ok := strings.Cut(slug, "/")
		if !ok || !login.MatchString(org) || len(org) > 39 || !repoName.MatchString(name) || name == "." || name == ".." {
			return nil, errors.New("expected GitHub owner/repo names")
		}
		if _, exists := p.ByOwner[org]; !exists {
			for _, other := range p.Owners {
				if strings.EqualFold(other, org) {
					return nil, errors.New("inconsistent GitHub owner casing")
				}
			}
			p.Owners = append(p.Owners, org)
		}
		p.ByOwner[org] = append(p.ByOwner[org], slug)
	}
	if len(p.Repos) == 0 {
		return nil, errors.New("the selected cell has no repositories")
	}
	sort.Strings(p.Owners)
	return p, nil
}

func privateDir(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return errors.New("choose a private directory for this cell")
	}
	return nil
}

type Settings struct{ ClientID, Secret, Tokens string }
type wizard struct {
	*Profile
	mu           sync.Mutex
	settings     Settings
	done         chan struct{}
	nonce        string
	index        int
	finished     bool
	registration *registration
	backend      backend
}

type screen struct {
	*Profile
	Nonce, Org, App, Error, OAuthURL string
	Stage                            int
	HasOAuth                         bool
	Selected                         []string
}

func (p *Profile) wizard(s Settings, b backend) *wizard {
	return &wizard{Profile: p, settings: s, backend: b, nonce: rand.Text(), done: make(chan struct{})}
}
func (w *wizard) current() (screen, error) {
	v := screen{Profile: w.Profile, Nonce: w.nonce, HasOAuth: w.settings.ClientID != "" && w.settings.Secret != ""}
	if w.index < len(w.Owners) {
		v.Stage = 1
		v.Org = w.Owners[w.index]
		v.Selected = w.ByOwner[v.Org]
		name, err := w.backend.registered(v.Org)
		if err != nil {
			return v, err
		}
		if name != "" {
			v.App = name
			v.Stage = 2
		}
	} else {
		v.Stage = 3
		if v.HasOAuth {
			v.Stage = 4
		}
		q := url.Values{}
		for key, value := range map[string]string{"name": "Assay Inbox " + w.Cell, "url": w.Base, "callback_url": w.Base + "/auth/callback", "description": "Review and answer decisions in the " + w.Cell + " cell."} {
			q.Set("oauth_application["+key+"]", value)
		}
		v.OAuthURL = "https://github.com/settings/applications/new?" + q.Encode()
	}
	return v, nil
}

func (w *wizard) ServeHTTP(out http.ResponseWriter, r *http.Request) {
	out.Header().Set("Cache-Control", "no-store")
	out.Header().Set("Referrer-Policy", "same-origin")
	out.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self' http://127.0.0.1:*; frame-ancestors 'none'; base-uri 'none'")
	if r.Host != w.Addr {
		http.Error(out, "Invalid host", http.StatusForbidden)
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.finished {
		http.Error(out, "Starting inbox. Open /inbox shortly.", http.StatusServiceUnavailable)
		return
	}
	if r.Method == "GET" && r.URL.Path == "/go" {
		http.Redirect(out, r, "/", http.StatusSeeOther)
		return
	}
	if r.URL.Path != "/" && r.URL.Path != "/go" {
		http.NotFound(out, r)
		return
	}
	v, err := w.current()
	if err != nil {
		http.Error(out, "Cannot verify this cell’s existing GitHub App registration. Check the cell inbox directory.", http.StatusConflict)
		return
	}
	if r.Method == "POST" {
		r.Body = http.MaxBytesReader(out, r.Body, 4096)
		if r.URL.Path != "/go" || r.Header.Get("Origin") != w.Base || r.ParseForm() != nil || subtle.ConstantTimeCompare([]byte(w.nonce), []byte(r.PostForm.Get("nonce"))) != 1 || r.PostForm.Get("stage") != strconv.Itoa(v.Stage) {
			http.Error(out, "Setup step expired. Reload the setup page.", http.StatusForbidden)
			return
		}
		w.nonce = rand.Text()
		v.Nonce = w.nonce
		switch v.Stage {
		case 1:
			if w.registration != nil {
				w.registration.stop()
				w.registration = nil
			}
			reg, e := w.backend.begin(v.Org, r.PostForm.Get("account"))
			if e != nil {
				v.Error = "Could not start deskapps. Check the selected GitHub CLI login and the installed desk tools."
				break
			}
			w.registration = reg
			http.Redirect(out, r, reg.url, http.StatusSeeOther)
			return
		case 2:
			if e := w.backend.verify(r.Context(), v.Org); e != nil {
				v.Error = "Check the installation, all four read permissions and the selected repositories. No change was made to your registration."
				break
			}
			if w.registration != nil {
				w.registration.stop()
				w.registration = nil
			}
			w.index++
		case 3:
			id, secret := r.PostForm.Get("client"), r.PostForm.Get("secret")
			if !oauthValue.MatchString(id) || !oauthValue.MatchString(secret) {
				v.Error = "Check both OAuth fields and try again."
				break
			}
			w.settings.ClientID, w.settings.Secret = id, secret
		case 4:
			if r.PostForm.Get("enable") != "yes" {
				v.Error = "Confirm local sign-in before starting the inbox."
				break
			}
			// Registration and OAuth setup can outlast the readers minted
			// at stage 2. Start the refresh interval with fresh access.
			for _, org := range w.Owners {
				if err := w.backend.verify(r.Context(), org); err != nil {
					v.Error = "Could not refresh read access for " + org + ". Check the installation and try again."
					break
				}
			}
			if v.Error != "" {
				break
			}
			w.finished = true
			out.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprint(out, `<!doctype html><meta http-equiv="refresh" content="1;url=/auth/login?return_to=%2Finbox"><title>Opening Assay Inbox</title><a href="/auth/login?return_to=%2Finbox">Sign in to open your inbox</a>`)
			close(w.done)
			return
		}
		if v.Error == "" {
			http.Redirect(out, r, "/", http.StatusSeeOther)
			return
		}
	} else if r.Method != "GET" {
		http.Error(out, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	out.Header().Set("Content-Type", "text/html; charset=utf-8")
	if v.Error != "" {
		out.WriteHeader(http.StatusConflict)
	}
	_ = view.Execute(out, v)
}

// Run holds the listening socket throughout the handoff to the authenticated
// service. No other process can take the callback address during setup.
func (p *Profile) Run(ctx context.Context, ln net.Listener, id, secret string) (Settings, func(), error) {
	var zero Settings
	if ln.Addr().String() != p.Addr {
		return zero, nil, errors.New("wrong setup listener")
	}
	if err := privateDir(p.Root); err != nil {
		return zero, nil, err
	}
	dir, err := os.MkdirTemp(p.Root, "session-")
	if err != nil {
		return zero, nil, err
	}
	child, cancel := context.WithCancel(ctx)
	b := &tools{profile: p, dir: dir, ctx: child}
	w := p.wizard(Settings{ClientID: id, Secret: secret, Tokens: dir}, b)
	clean := func() {
		cancel()
		b.wg.Wait()
		removeSessionDir(dir)
	}
	server := http.Server{Handler: w, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second}
	exited := make(chan error, 1)
	go func() { exited <- server.Serve(keepOpen{ln}) }()
	fmt.Printf("Open %s/ to set up %s on this computer. GitHub access starts only after your confirmation.\n", p.Base, p.Cell)
	select {
	case <-ctx.Done():
		err = ctx.Err()
	case err = <-exited:
	case <-w.done:
	}
	flush, stop := context.WithTimeout(context.Background(), 3*time.Second)
	if shutdown := server.Shutdown(flush); shutdown != nil {
		_ = server.Close()
	}
	stop()
	if tcp, ok := ln.(*net.TCPListener); ok {
		_ = tcp.SetDeadline(time.Time{})
	}
	w.mu.Lock()
	if w.registration != nil {
		w.registration.stop()
	}
	settings := w.settings
	w.mu.Unlock()
	if err != nil {
		clean()
		return zero, nil, err
	}
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		timer := time.NewTicker(45 * time.Minute)
		defer timer.Stop()
		for {
			select {
			case <-child.Done():
				return
			case <-timer.C:
				for _, org := range p.Owners {
					if e := b.verify(child, org); e != nil {
						_ = os.Remove(filepath.Join(dir, strings.ToUpper(strings.ReplaceAll(org, "-", "_"))))
						fmt.Fprintf(os.Stderr, "Inbox read access unavailable for %s. Check the installation.\n", org)
					}
				}
			}
		}
	}()
	return settings, clean, nil
}

func removeSessionDir(dir string) {
	if err := os.RemoveAll(dir); err != nil {
		fmt.Fprintln(os.Stderr, "Could not remove the temporary inbox credentials in", dir)
	}
}

type keepOpen struct{ net.Listener }

func (l keepOpen) Close() error {
	if tcp, ok := l.Listener.(*net.TCPListener); ok {
		return tcp.SetDeadline(time.Now())
	}
	return nil
}
