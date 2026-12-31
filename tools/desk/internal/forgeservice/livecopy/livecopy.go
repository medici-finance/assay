// Package livecopy is the desk commands' reader for the live copy server. A command
// uses it only for repositories an explicit configuration file names; every other
// repository keeps its direct read.
//
// For a named repository the server is the only source. An outage, a partial copy, an
// answer older than allowed or a withdrawn grant is an error the command reports as
// could-not-check. The reader never falls back to the forge, retries it or treats a
// missing answer as an empty one.
package livecopy

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/forgeread/client"
	"github.com/medici-finance/assay/forgeread/mirror"
	"github.com/medici-finance/assay/forgeread/service"
	"github.com/medici-finance/assay/tools/desk/internal/celllaunch"
	"github.com/medici-finance/assay/tools/desk/internal/commstransport"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/auth"
)

// ConfigSchema names the one accepted configuration shape.
const ConfigSchema = "forge-live-copy-v1"

const (
	maxConfigBytes = 64 << 10
	// maxPages bounds one traversal. At the wire's 256 rows a page this is far above
	// the page guard of the direct reads it stands in for.
	maxPages = 512
	// maxTraversals bounds restarts when a refresh replaces the copy mid-traversal.
	maxTraversals = 3
)

// Config lists the repositories to read from a live copy. There are no defaults.
type Config struct {
	Schema       string       `json:"schema"`
	Repositories []Repository `json:"repositories"`
}

// Repository is one repository's server and this caller's own grant channel.
type Repository struct {
	Repository  string `json:"repository"`  // GitHub owner/name
	Socket      string `json:"socket"`      // the forgeserve socket
	GrantSocket string `json:"grantSocket"` // the caller authority's per-launch socket
	MaxAgeMS    int64  `json:"maxAgeMs"`    // the oldest complete copy to accept
	TimeoutMS   int64  `json:"timeoutMs"`   // bound of one request, at most a minute
}

// Reader answers for the configured repositories.
type Reader struct{ repositories map[string]Repository }

// Load reads one closed configuration document. A present but unusable file is an
// error: an operator who asked for the live copy never silently gets direct reads.
func Load(path string) (*Reader, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("live copy configuration must be an absolute path")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("live copy configuration cannot be opened")
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxConfigBytes+1))
	if err != nil || len(raw) > maxConfigBytes {
		return nil, errors.New("live copy configuration cannot be read or is too large")
	}
	var c Config
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF || c.Schema != ConfigSchema || len(c.Repositories) == 0 {
		return nil, errors.New("live copy configuration is not one " + ConfigSchema + " document naming a repository")
	}
	r := &Reader{repositories: map[string]Repository{}}
	for i, entry := range c.Repositories {
		key := strings.ToLower(entry.Repository)
		if _, seen := r.repositories[key]; seen || !deskkit.ValidRepoSlug(entry.Repository) ||
			!filepath.IsAbs(entry.Socket) || !filepath.IsAbs(entry.GrantSocket) ||
			entry.MaxAgeMS <= 0 || entry.TimeoutMS <= 0 || entry.TimeoutMS > time.Minute.Milliseconds() {
			return nil, fmt.Errorf("live copy configuration entry %d is invalid or repeated", i+1)
		}
		r.repositories[key] = entry
	}
	return r, nil
}

// Serves reports whether repo is configured. A nil Reader serves nothing.
func (r *Reader) Serves(repo string) bool {
	if r == nil {
		return false
	}
	_, ok := r.repositories[strings.ToLower(repo)]
	return ok
}

// OpenIssue is what the copy can say about one open issue. The copy holds no creation
// time and no page link, so a command that prints either cannot use it.
type OpenIssue struct {
	Number    int
	UpdatedAt string // RFC 3339, spelled as the forge spells it
}

// OpenIssues is one complete listing and when the server finished observing it.
// InventoryAt is the last walk of the whole open list: an issue deleted or moved to
// another repository since then can still be listed.
type OpenIssues struct {
	Issues                  []OpenIssue
	ObservedAt, InventoryAt time.Time
}

// OpenIssues returns the issues a direct open-issue listing would return, from one
// stored version of the copy.
func (r *Reader) OpenIssues(ctx context.Context, repo string) (OpenIssues, error) {
	if !r.Serves(repo) {
		return OpenIssues{}, unavailable(repo, "it is not configured", nil)
	}
	entry := r.repositories[strings.ToLower(repo)]
	timeout := time.Duration(entry.TimeoutMS) * time.Millisecond
	grant, err := auth.ReadGrant(ctx, entry.GrantSocket, celllaunch.MaxRecordBytes, timeout)
	if err != nil {
		return OpenIssues{}, unavailable(repo, "this caller holds no current grant", err)
	}
	claimed, err := auth.ClaimedScope(grant)
	if err != nil {
		return OpenIssues{}, unavailable(repo, "this caller holds no usable grant", err)
	}
	id := claimed.Scope.Repository
	if id.Provider != mirror.GitHub || !strings.EqualFold(id.Path, repo) || claimed.Scope.Kind != mirror.Issues {
		return OpenIssues{}, unavailable(repo, "this caller's grant is for something else", nil)
	}
	scope := service.Scope{Repositories: []mirror.RepositoryID{id}, AdmissionID: claimed.Scope.AdmissionID,
		AccessEpoch: claimed.Caller.AccessEpoch, CallerID: claimed.Caller.ID, RepresentedActor: claimed.Actor}
	transport, err := newTransport(entry.Socket, timeout, grant)
	if err != nil {
		return OpenIssues{}, unavailable(repo, "this caller's grant cannot be carried", err)
	}
	defer transport.base.CloseIdleConnections()
	// The host is a placeholder: the transport dials the configured socket only.
	c, err := client.New(client.Config{Endpoint: "http://127.0.0.1/" + service.MirrorPageSchema, Transport: transport, Scope: scope, Timeout: timeout})
	if err != nil {
		return OpenIssues{}, unavailable(repo, "the request cannot be formed", err)
	}
	for attempt := 1; ; attempt++ {
		out, restart, err := traverse(ctx, c, scope, id, entry.MaxAgeMS)
		if err == nil {
			return out, nil
		}
		if !restart || attempt == maxTraversals {
			why := "the server gave no complete, current answer"
			if text, lasting := transport.cause.Text(); lasting {
				why = "the server has stopped refreshing its copy and an operator must act: " + text
			} else if text != "" {
				why += ": " + text
			}
			if used, limit, ok := strings.Cut(transport.allowance, "/"); ok {
				why += " (" + used + " of " + limit + " lifetime forge requests left)"
			}
			return OpenIssues{}, unavailable(repo, why, err)
		}
	}
}

// traverse reads every page of one stored version. Any page that is refused, held or
// replaced discards the whole traversal.
func traverse(ctx context.Context, c *client.Client, scope service.Scope, id mirror.RepositoryID, maxAge int64) (OpenIssues, bool, error) {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return OpenIssues{}, false, err
	}
	q := service.MirrorPageRequest{Schema: service.MirrorPageSchema, Limit: service.MaxItems, Query: service.Request{
		Schema: service.Schema, ID: "live-copy-" + hex.EncodeToString(nonce[:]), Scope: scope, Repository: id,
		Operation: service.MirrorQuery, Mirror: &service.MirrorRequest{Kind: mirror.Issues, MaxAgeMS: maxAge},
	}}
	out := OpenIssues{Issues: []OpenIssue{}}
	for range maxPages {
		reply, _, err := c.DoMirrorPage(ctx, q)
		if err != nil {
			if reason := reply.Metadata.Reason; reason != "" {
				err = fmt.Errorf("%w (%s)", err, reason)
			}
			return OpenIssues{}, reply.Restart, err
		}
		if reply.Page == nil || reply.Metadata.Source == nil || reply.Metadata.Source.Source != deskkit.MirrorOpenIssuesProvenance {
			return OpenIssues{}, false, service.ErrInvalid
		}
		out.ObservedAt, out.InventoryAt = reply.Page.Snapshot.Coverage.LastComplete, reply.Page.Snapshot.Coverage.LastInventory
		for _, row := range reply.Page.Snapshot.Records {
			// A row absent from the last full walk is not open any more, or was deleted or
			// moved, and a direct listing would not return it either.
			if row.State != "open" || !row.InInventory || deskkit.IsAttestationRecord(row.Title, row.Author.Login) {
				continue
			}
			if row.UpdatedAt.IsZero() || row.UpdatedAt.Nanosecond() != 0 || int64(int(row.ID.Number)) != row.ID.Number {
				return OpenIssues{}, false, errors.New("a stored row cannot be spelled as the forge spells it")
			}
			out.Issues = append(out.Issues, OpenIssue{Number: int(row.ID.Number), UpdatedAt: row.UpdatedAt.UTC().Format(time.RFC3339)})
		}
		if reply.Page.Next == nil {
			return out, false, nil
		}
		q.Cursor = reply.Page.Next
	}
	return OpenIssues{}, false, errors.New("the copy has more pages than one read may take")
}

func unavailable(repo, why string, cause error) error {
	return deskkit.Unverifiable("live copy unavailable for "+repo+": "+why+"; the forge was not read instead", cause)
}

// transport carries this caller's grant to the configured socket and nowhere else.
type transport struct {
	base      *http.Transport
	grant     string
	allowance string // the last answer's AllowanceHeader; one reader uses one transport
	cause     auth.Cause
}

func newTransport(socket string, timeout time.Duration, grant auth.SignedGrant) (*transport, error) {
	header, err := auth.EncodeGrantHeader(grant)
	if err != nil {
		return nil, err
	}
	return &transport{grant: header, base: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return commstransport.DialUnixContext(ctx, socket, timeout)
		},
		MaxIdleConns: 1, IdleConnTimeout: 5 * time.Second, DisableCompression: true,
	}}, nil
}

func (t *transport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set(auth.GrantHeader, t.grant)
	resp, err := t.base.RoundTrip(r)
	t.allowance, t.cause = "", ""
	if err == nil {
		t.cause = auth.Cause(resp.Header.Get(auth.CauseHeader)) // only a known one has a text
		if left := resp.Header.Get(auth.AllowanceHeader); allowanceShape.MatchString(left) {
			t.allowance = left
		}
	}
	return resp, err
}

var allowanceShape = regexp.MustCompile(`^[0-9]{1,19}/[0-9]{1,19}$`)
