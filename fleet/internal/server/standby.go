package server

import (
	"context"
	"net"
	"net/http"
	"net/http/httputil"
	"strings"
	"time"
)

type leaderKey struct{}

const forwarded = "X-Fleet-Forwarded"

// standby lets any controller take a request. Refs that workers fetch, and the loop, exist only in the one that leads, so another one
// passes requests on to it. A stop, and a worker's question whether it may go on, are answered by whichever controller gets them: they
// need the database, not the leader.
func (s *Server) standby(own http.Handler) http.Handler {
	if s.C.Cfg.Self == "" {
		return own
	}
	pass := &httputil.ReverseProxy{
		FlushInterval: -1,
		Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: 2 * time.Second}).DialContext, MaxIdleConnsPerHost: 100,
			IdleConnTimeout: time.Minute, DisableCompression: true}, // no proxy from the environment: this stays in the cluster
		Rewrite: func(p *httputil.ProxyRequest) {
			p.Out.URL.Scheme, p.Out.URL.Host = "http", p.In.Context().Value(leaderKey{}).(string)
			p.Out.Host = p.In.Host
			p.Out.Header.Set(forwarded, "1")
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) { s.noLeader(w) },
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, needs := r.URL.Path, false
		for _, of := range []string{"/attempt", "/git/", "/model/", "/api/"} {
			needs = needs || strings.HasPrefix(p, of)
		}
		if !needs || p == "/api/stop" || p == "/attempt/heartbeat" || s.C.Leads() {
			own.ServeHTTP(w, r)
			return
		}
		var leader string
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		err := s.C.DB.QueryRow(ctx, `SELECT leader FROM control`).Scan(&leader)
		cancel()
		if err != nil || leader == "" || leader == s.C.Cfg.Self || r.Header.Get(forwarded) != "" {
			s.noLeader(w)
			return
		}
		pass.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), leaderKey{}, leader)))
	})
}

func (s *Server) noLeader(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "1")
	http.Error(w, "no controller leads at the moment; try again", http.StatusServiceUnavailable)
}
