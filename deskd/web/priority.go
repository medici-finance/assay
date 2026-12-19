package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/medici-finance/assay/deskd/internal/domain"
	"github.com/medici-finance/assay/deskd/internal/identity"
	"github.com/medici-finance/assay/deskd/internal/index"
	"github.com/medici-finance/assay/deskd/internal/priority"
)

type priorityVM struct {
	priority.List
	Viewer           identity.ViewerInfo
	Cell, CheckedAgo string
	Count            int
	Entries          []priorityEntry
}
type priorityEntry struct {
	priority.Pick
	Age, Reason, Alternatives string
}

func describe(p priority.Pick, now time.Time) priorityEntry {
	e := priorityEntry{Pick: p, Age: humanAge(int64(now.Sub(p.Filed).Seconds()))}
	switch {
	case len(p.Impact.Briefs) > 0 || len(p.Impact.Held) > 0:
		var nouns []string
		for _, item := range []struct {
			n    int
			name string
		}{{len(p.Impact.Briefs), "brief"}, {len(p.Impact.Held), "PR"}} {
			if item.n == 0 {
				continue
			}
			name := item.name
			if item.n > 1 {
				name += "s"
			}
			nouns = append(nouns, fmt.Sprintf("%d %s", item.n, name))
		}
		e.Reason = "Your ruling would clear a decision hold on " + strings.Join(nouns, " and ") + "."
	case len(p.Links) > 0:
		e.Reason = "The issue mentions " + p.Links[0] + ". No current hold was confirmed."
	default:
		if p.Urgent {
			e.Reason = "Marked urgent."
		} else {
			e.Reason = "Prioritized by age."
		}
	}
	var options []string
	for _, text := range p.Choices[:min(len(p.Choices), 2)] {
		text, _, _ = strings.Cut(text, " — ")
		text = strings.Join(strings.Fields(text), " ")
		if len([]rune(text)) > 90 {
			text = string([]rune(text)[:88]) + "…"
		}
		options = append(options, text)
	}
	e.Alternatives = strings.Join(options, "  ·  ")
	if n := len(p.Choices) - 2; n > 0 {
		e.Alternatives += fmt.Sprintf("  ·  +%d more", n)
	}
	return e
}
func (s *Server) servePriority(w http.ResponseWriter, r *http.Request, f filterVM, rows []rowVM) {
	w.Header().Set("Cache-Control", "private, no-store")
	if s.deps.Viewer == nil || s.deps.Decisions == nil {
		http.NotFound(w, r)
		return
	}
	viewer := s.deps.Viewer.SurfaceViewer(r)
	if !viewer.Authenticated {
		http.Error(w, "Sign in to see your decisions.", http.StatusUnauthorized)
		return
	}
	vm := priorityVM{Cell: f.Cell, Viewer: viewer}
	eligible := map[string]priority.Candidate{}
	permissions := map[string]bool{}
	for _, row := range rows {
		if row.Kind != string(domain.KindNeedsDecision) || row.Answered || row.Closed || row.Unparsed || row.Reference == "" {
			continue
		}
		owner, name := ownerNameFromURL(row.PlatformURL)
		key := owner + "/" + name
		if _, ok := permissions[key]; !ok {
			v := s.deps.Viewer.ViewerFor(r, owner, name)
			permissions[key] = v.Authenticated && (v.CanAnswer || (s.deps.Decisions.CellRoster != nil && v.CanComment)) && v.Login == viewer.Login
		}
		if !permissions[key] {
			continue
		}
		c := priority.Candidate{ID: row.ID, Repo: key, URL: row.PlatformURL, Title: row.Title, Reference: row.Reference, Cell: row.Cell, Gold: row.Gold}
		for _, opt := range row.Options {
			c.Typed = append(c.Typed, opt.Label)
		}
		eligible[c.URL] = c
	}
	now := s.deps.Now()
	vm.Count = len(eligible)
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()
	roster := s.deps.Decisions.CellRoster
	if roster == nil {
		local, err := priority.LocalRoster(ctx)
		if err == nil && strings.EqualFold(local.Ratifier, viewer.Login) {
			roster = &local
		}
	}
	if roster == nil || !roster.Human(viewer.Login) {
		vm.Unavailable = true
	} else {
		var scope []string
		if s.deps.Config != nil {
			allowed := s.deps.Viewer.SurfaceAuthorizer(r)
			for _, cell := range s.deps.Config.Cells {
				if f.Cell != "" && cell.Name != f.Cell {
					continue
				}
				for _, repo := range cell.Repos {
					owner, name, ok := strings.Cut(repo, "/")
					if ok && allowed(owner, name) {
						scope = append(scope, repo)
					}
				}
			}
		} else {
			for repo, ok := range permissions {
				if ok {
					scope = append(scope, repo)
				}
			}
		}
		vm.List = s.deps.Decisions.Rank(ctx, now, *roster, eligible, scope...)
	}
	age, state := s.deps.DB.IndexAge(now)
	vm.Partial = state.Confidence != domain.CheckedClean || age < 0 || age > 5*index.DefaultInterval
	if !vm.Checked.IsZero() {
		vm.CheckedAgo = humanAge(int64(now.Sub(vm.Checked).Seconds()))
	}
	for _, p := range vm.Picks {
		vm.Entries = append(vm.Entries, describe(p, now))
	}
	if err := s.tmpl.ExecuteTemplate(w, "priority.html", vm); err != nil {
		http.Error(w, "Unable to display the shortlist.", 500)
	}
}
