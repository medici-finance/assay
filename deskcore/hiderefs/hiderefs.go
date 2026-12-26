// Package hiderefs keeps the name of a repository out of a record that people may read who may not
// know of it. Both writers of records use it: statusgen and the desk tools.
package hiderefs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Withheld stands in a stored record for a reference that the readers of its repository may
// not see. It is no digest: a repository name and a small number can be guessed and tried.
const Withheld = "withheld"

var (
	// refRe finds, in any text, a page of a forge (1, 2), and owner/name followed by #1, !1 or
	// @commit (3). A project of nested groups has more than one slash.
	refRe = regexp.MustCompile(`https?://([^/\s"]+)/([\w.-]+(?:/[\w.-]+)+)[^\s"')\]>]*` +
		`|([\w.-]+(?:/[\w.-]+)+)(?:[#!][0-9]+|@[0-9a-f]{7,40}\b)`)
	refPageRe  = regexp.MustCompile(`^([\w.-]+/[\w.-]+)/(?:issues|pull|actions|commit|compare|tree|blob|releases)\b|^(.+?)/-(?:/|$)`)
	refSlugRe  = regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)
	refBriefRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/[0-9]+[a-z]?$`)
	forgeHost  = regexp.MustCompile(`(?i)github|gitlab`)
)

// Visibility says whether a repository, owner/name, is public, private or something else.
type Visibility func(slug string) (string, error)

// RegisterError is a register that did not say whether it is public.
type RegisterError struct {
	Register string
	Err      error
}

func (e *RegisterError) Error() string {
	return fmt.Sprintf("cannot read the visibility of %s, so whether it may name another repository is unknown: %v", e.Register, e.Err)
}
func (e *RegisterError) Unwrap() error { return e.Err }

// ErrNotJSON is a record that is not JSON.
var ErrNotJSON = errors.New("the record is not JSON")

// Hide returns the record raw as repository register may hold it: every value, at any
// depth and under any name, that refers to another repository is kept only when that repository
// is exactly public. All other bytes stay as they are, and a private register keeps everything.
// Names of members are not values; they are left alone, as is a model that is named vendor/model.
// A nil visibility is one that can read nothing.
func Hide(raw []byte, register string, visibility Visibility) ([]byte, error) {
	if !json.Valid(raw) {
		return nil, ErrNotJSON
	}
	h := hider{register: register, visibility: visibility, public: map[string]bool{}}
	var out bytes.Buffer
	member := ""
	for rest := raw; len(rest) > 0; {
		start := bytes.IndexByte(rest, '"')
		if start < 0 {
			out.Write(rest)
			break
		}
		end := start + 1
		for ; rest[end] != '"'; end++ {
			if rest[end] == '\\' {
				end++
			}
		}
		out.Write(rest[:start])
		word := rest[start : end+1]
		rest = rest[end+1:]
		var s string
		if err := json.Unmarshal(word, &s); err != nil {
			return nil, err
		}
		if after := bytes.TrimLeft(rest, " \t\r\n"); len(after) > 0 && after[0] == ':' {
			member = s
			out.Write(word)
			continue
		}
		if member == "model" && refSlugRe.MatchString(s) { // vendor/model, not owner/name
			out.Write(word)
			continue
		}
		if now := h.text(s); now != s {
			b, err := json.Marshal(now)
			if err != nil {
				return nil, err
			}
			word = b
		}
		out.Write(word)
	}
	if h.err != nil {
		return nil, h.err
	}
	return out.Bytes(), nil
}

type hider struct {
	register   string
	visibility Visibility
	private    *bool // the register is private; nil before anybody asked
	public     map[string]bool
	err        error
}

func (h *hider) text(s string) string {
	if refSlugRe.MatchString(s) && !refBriefRe.MatchString(s) {
		if h.shown(s) {
			return s
		}
		return Withheld
	}
	return refRe.ReplaceAllStringFunc(s, func(ref string) string {
		m := refRe.FindStringSubmatch(ref)
		repo := m[3]
		if m[2] != "" {
			page := refPageRe.FindStringSubmatch(strings.TrimPrefix(ref[strings.Index(ref, "://")+3:], m[1]+"/"))
			switch {
			case page != nil:
				repo = page[1] + page[2]
			case forgeHost.MatchString(m[1]):
				parts := strings.SplitN(m[2], "/", 3)
				repo = strings.TrimSuffix(parts[0]+"/"+parts[1], ".git")
			default:
				return ref
			}
		}
		if h.shown(repo) {
			return ref
		}
		return Withheld
	})
}

// shown reports whether repo may be named. Whatever cannot be read may be private.
func (h *hider) shown(repo string) bool {
	repo = strings.ToLower(repo)
	switch {
	case h.err != nil || repo == strings.ToLower(h.register):
		return true
	case h.visibility == nil:
		return false
	}
	is := func(slug, want string) (bool, error) {
		v, err := h.visibility(slug)
		return strings.EqualFold(strings.TrimSpace(v), want), err
	}
	if h.private == nil {
		private, err := is(h.register, "private")
		if err != nil {
			h.err = &RegisterError{h.register, err}
			return true
		}
		h.private = &private
	}
	if *h.private {
		return true
	}
	shown, known := h.public[repo]
	if !known {
		public, err := is(repo, "public")
		shown = public && err == nil
		h.public[repo] = shown
	}
	return shown
}
