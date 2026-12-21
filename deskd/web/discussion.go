package web

import (
	"context"
	"encoding/json"
	"github.com/medici-finance/assay/deskd/internal/adapter"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Like the item page this is behind the item-scoped capability guard. Resolve
// the destination from the same indexed issue, never from query parameters.
func (s *Server) serveDiscussion(w http.ResponseWriter, r *http.Request, platform string) {
	d, ok := s.readThread(w, r, platform, r.URL.Query().Get("before"))
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_ = json.NewEncoder(w).Encode(d)
}

func (s *Server) readThread(w http.ResponseWriter, r *http.Request, platform, before string) (adapter.Discussion, bool) {
	u, err := url.Parse(platform)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil {
		http.NotFound(w, r)
		return adapter.Discussion{}, false
	}
	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(parts) != 4 || parts[2] != "issues" || parts[0] == "" || parts[1] == "" {
		http.NotFound(w, r)
		return adapter.Discussion{}, false
	}
	n, err := strconv.Atoi(parts[3])
	if err != nil || n < 1 {
		http.NotFound(w, r)
		return adapter.Discussion{}, false
	}
	if s.deps.Viewer == nil || !s.deps.Viewer.SurfaceAuthorizer(r)(parts[0], parts[1]) {
		http.Error(w, "Access denied", http.StatusForbidden)
		return adapter.Discussion{}, false
	}
	if s.deps.Discussion == nil {
		http.Error(w, "Discussion unavailable", http.StatusServiceUnavailable)
		return adapter.Discussion{}, false
	}

	if len(before) > 1024 {
		http.Error(w, "Invalid page", http.StatusBadRequest)
		return adapter.Discussion{}, false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	d, err := s.deps.Discussion.ReadDiscussion(ctx, adapter.Repo{Owner: parts[0], Name: parts[1]}, n, before)
	if err != nil {
		http.Error(w, "Discussion unavailable", http.StatusBadGateway)
		return adapter.Discussion{}, false
	}
	return d, true
}
