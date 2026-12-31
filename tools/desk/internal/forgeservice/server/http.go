package server

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/medici-finance/assay/forgeread/service"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/auth"
)

// MirrorPageRoute is the one route the query server mounts.
const MirrorPageRoute = "/" + service.MirrorPageSchema

// stopWait bounds how long a stopping server waits for a read already in progress.
const stopWait = 5 * time.Second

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
	data, err := h.HandlePage(r, grant)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

// Serve answers on ln until ctx ends. The caller owns the choice of listener; this
// package opens none. Reads already in progress get a short time to finish.
func (h *MirrorQueryHandler) Serve(ctx context.Context, ln net.Listener) error {
	wait := h.policy.Caller.Limits.WaitTimeout
	s := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      wait + 15*time.Second,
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
