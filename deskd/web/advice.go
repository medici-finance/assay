package web

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/medici-finance/assay/deskd/internal/advice"
	"net/http"
	"time"
)

// ServeAdvice is mounted only under the loopback, answerer and live session
// guards. No draft, prompt, command or repo is accepted from the browser.
func (s *Server) ServeAdvice(w http.ResponseWriter, r *http.Request) {
	if r.Pattern != "POST /answer/{id}/advice" {
		http.NotFound(w, r)
		return
	}
	s.handleItem(w, r)
}
func (s *Server) suggest(w http.ResponseWriter, r *http.Request, vm itemVM) {
	row := vm.Row
	if vm.Adviser == "" || r.Header.Get("X-Assay-Provider") != vm.Adviser {
		http.Error(w, "Advice unavailable", http.StatusForbidden)
		return
	}
	if row.Unparsed || row.Answered || row.Closed || r.Header.Get("X-Assay-Revision") != row.OptionsRev || r.Header.Get("X-Assay-Updated") != row.Updated {
		http.Error(w, "Reload the issue", http.StatusConflict)
		return
	}
	d, ok := s.readThread(w, r, row.PlatformURL, "")
	if !ok {
		return
	}
	in := advice.Input{Title: row.Title, Situation: shorten(row.Situation, 16000), Reference: row.Reference, Irreversible: row.Gold, TotalComments: d.Total}
	for _, opt := range row.Options {
		in.Choices = append(in.Choices, advice.Choice{ID: opt.ID, Label: opt.Label, Consequence: opt.Consequence})
	}
	for _, comment := range d.Comments {
		if comment.Minimized {
			continue
		}
		who := "Deleted account"
		if comment.Author != nil {
			who = comment.Author.Login
		}
		in.Comments = append(in.Comments, advice.Comment{Author: who, Body: shorten(comment.Body, 2000)})
	}
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	result, err := s.deps.Advice.Suggest(ctx, row.Cell, in)
	switch {
	case errors.Is(err, advice.ErrBusy):
		http.Error(w, "Already running", http.StatusTooManyRequests)
	case errors.Is(err, context.DeadlineExceeded):
		http.Error(w, "Timed out", http.StatusGatewayTimeout)
	case errors.Is(err, advice.ErrFormat):
		http.Error(w, "Invalid options", http.StatusUnprocessableEntity)
	case err != nil:
		http.Error(w, "Advice unavailable", http.StatusServiceUnavailable)
	default:
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_ = json.NewEncoder(w).Encode(result)
	}
}
func shorten(text string, n int) string {
	runes := []rune(text)
	if len(runes) <= n {
		return text
	}
	return string(runes[:n]) + " … [truncated]"
}
