package forgelabels

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

type Response struct {
	Status int
	Body   []byte
}

type Transport interface {
	Do(method, path string, body any) (Response, error)
}

// Backend is the label list of one project.
type Backend struct {
	Forge, Target string
	t             Transport
	path, all     string
	hash          string // what the forge wants before a colour
}

func GitLab(t Transport, project string) Backend {
	return Backend{"gitlab", project, t, "/projects/" + url.PathEscape(project) + "/labels", "include_ancestor_groups=true&", "#"}
}

func GitHub(t Transport, repo string) Backend {
	owner, name, _ := strings.Cut(repo, "/")
	return Backend{"github", repo, t, "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/labels", "", ""}
}

type StatusError struct {
	Status  int
	Message string
}

func (e *StatusError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("HTTP %d: %s", e.Status, e.Message)
	}
	return fmt.Sprintf("HTTP %d", e.Status)
}

// Denied reports that the credential may not do this.
func Denied(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && (se.Status == 401 || se.Status == 403)
}

func statusError(resp Response) error {
	var m map[string]any
	_ = json.Unmarshal(resp.Body, &m)
	for _, k := range []string{"message", "error"} {
		if v, ok := m[k]; ok {
			s := strings.TrimSpace(fmt.Sprint(v))
			if len(s) > 300 {
				s = s[:300] + "…"
			}
			return &StatusError{resp.Status, s}
		}
	}
	return &StatusError{Status: resp.Status}
}

// Create makes one label, or reports that it was there.
func (b Backend) Create(l Label) (exists bool, err error) {
	resp, err := b.t.Do("POST", b.path, map[string]any{"name": l.Name, "color": b.hash + l.Color, "description": l.Description})
	if err != nil {
		return false, err
	}
	if b.Forge == "github" {
		var e struct{ Errors []struct{ Code string } }
		switch {
		case resp.Status == 201:
			return false, nil
		case resp.Status == 422 && json.Unmarshal(resp.Body, &e) == nil && slices.Contains(e.Errors, struct{ Code string }{"already_exists"}):
			return true, nil
		}
		return false, statusError(resp)
	}
	body := string(resp.Body)
	switch {
	case resp.Status == 200 || resp.Status == 201:
		return false, nil
	case resp.Status == 409, resp.Status == 400 && (strings.Contains(body, "already exists") || strings.Contains(body, "has already been taken")):
		return true, nil
	}
	return false, statusError(resp)
}

const (
	perPage  = 100
	maxPages = 50
)

func (b Backend) List() (names []string, err error) {
	for page := 1; page <= maxPages; page++ {
		resp, err := b.t.Do("GET", fmt.Sprintf("%s?%sper_page=%d&page=%d", b.path, b.all, perPage, page), nil)
		if err != nil {
			return nil, err
		}
		if resp.Status != 200 {
			return nil, statusError(resp)
		}
		var labels []struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(resp.Body, &labels); err != nil {
			return nil, fmt.Errorf("label list page %d: unreadable response: %v", page, err)
		}
		for _, l := range labels {
			names = append(names, l.Name)
		}
		if len(labels) < perPage {
			return names, nil
		}
	}
	return nil, fmt.Errorf("label list truncated at %d pages of %d — cannot tell which labels are missing", maxPages, perPage)
}

type Result struct {
	Label  Label
	Exists bool
	Err    error
}

func Ensure(b Backend, labels []Label) (out []Result) {
	for _, l := range labels {
		exists, err := b.Create(l)
		out = append(out, Result{l, exists, err})
	}
	return out
}

func Failed(rs []Result) (n int, denied bool) {
	for _, r := range rs {
		if r.Err != nil {
			n, denied = n+1, denied || Denied(r.Err)
		}
	}
	return n, denied
}

// Check names the labels the project lacks, ignoring case.
func Check(b Backend, labels []Label) (missing []string, err error) {
	names, err := b.List()
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, n := range names {
		have[strings.ToLower(strings.TrimSpace(n))] = true
	}
	for _, l := range labels {
		if !have[strings.ToLower(l.Name)] {
			missing = append(missing, l.Name)
		}
	}
	return missing, nil
}

// Command is the line an operator can run to do the same by hand.
func Command(forge, target string, roles []string, apiBase string, check bool) string {
	line := "deskfleet labels --forge " + forge + " --repo " + shellWord(target)
	if forge == "gitlab" {
		line = "GITLAB_API_BASE=" + shellWord(apiBase) + " deskfleet labels --forge gitlab --project " + shellWord(target)
	}
	if rs := NormalizeRoles(roles); len(rs) > 0 {
		line += " --roles " + shellWord(strings.Join(rs, ","))
	} else {
		line += " --roles <the roster's role= names, comma-separated>"
	}
	if check {
		line += " --check"
	}
	return line + " --token-file <FILE holding an operator credential that can write labels>"
}

func shellWord(s string) string {
	plain := func(r rune) bool {
		return r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:@%+=,", r))
	}
	if s != "" && strings.IndexFunc(s, func(r rune) bool { return !plain(r) }) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
