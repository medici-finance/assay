package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/medici-finance/assay/forgeread/service"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/auth"
	"github.com/medici-finance/assay/workflow/store"
)

// MirrorPageRoute is the one route the query server mounts.
const MirrorPageRoute = "/" + service.MirrorPageSchema

// stopWait bounds how long a stopping server waits for a read already in progress.
const stopWait = 5 * time.Second

// maxReads bounds reads in progress at once. Every waiter on a fill polls the gate, and
// each poll locks the same admission row over a four-connection pool, so letting a crowd
// in makes the one fill they all wait for slower. The rest queue here and then find the
// copy filled. The queue grants nothing: each read still authorizes itself.
const maxReads = 8

// ServeHTTP answers mirror page queries and nothing else. It takes the grant from
// its header, so the query body stays a claim. Refusals carry a status and no detail.
func (h *MirrorQueryHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != MirrorPageRoute || r.URL.RawQuery != "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	grant, err := auth.DecodeGrantHeader(r.Header.Get(auth.GrantHeader))
	if err != nil || len(r.Header.Values(auth.GrantHeader)) != 1 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	// Take the body off the connection before queueing: its read deadline is short, and
	// net/http notices a caller that has gone only once the body is read.
	body, err := readMirrorBody(r)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	wait := time.NewTimer(h.policy.Caller.Limits.WaitTimeout)
	defer wait.Stop()
	select {
	case h.reads <- struct{}{}:
		defer func() { <-h.reads }()
	case <-wait.C:
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	case <-r.Context().Done():
		return
	}
	data, err := h.HandlePage(r, grant)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if held(data) {
		// The one lasting cause a reader cannot tell from an outage. It is a request
		// count, not repository data, and a permission refusal never carries it.
		if a, err := h.Allowance(r.Context()); err == nil {
			w.Header().Set(auth.AllowanceHeader, fmt.Sprintf("%d/%d", a.Left, a.Limit))
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func held(data []byte) bool {
	var reply struct {
		Metadata struct {
			State service.State `json:"state"`
		} `json:"metadata"`
	}
	return json.Unmarshal(data, &reply) == nil && reply.Metadata.State == service.Unavailable
}

// Allowance is what is left of the source's lifetime request count.
func (h *MirrorQueryHandler) Allowance(ctx context.Context) (store.RefreshAllowance, error) {
	return h.db.RefreshAllowance(ctx, h.policy.SourceID)
}

// Serve answers on ln until ctx ends. The caller owns the choice of listener; this
// package opens none. Reads already in progress get a short time to finish.
func (h *MirrorQueryHandler) Serve(ctx context.Context, ln net.Listener) error {
	wait := h.policy.Caller.Limits.WaitTimeout
	s := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      2*wait + 15*time.Second, // the queue, then the read
		IdleTimeout:       10 * time.Second,
		MaxHeaderBytes:    256 << 10,
	}
	stopped := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(stopped)
		end, cancel := context.WithTimeout(context.Background(), stopWait)
		defer cancel()
		_ = s.Shutdown(end)
	})
	err := s.Serve(ln)
	if !stop() {
		<-stopped
		return nil
	}
	return err
}
