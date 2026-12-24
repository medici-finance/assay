package deskkit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// WithheldRef stands in a stored record for a reference that the readers of its repository may
// not see. It is no digest: a repository name and a small number can be guessed and tried.
const WithheldRef = "withheld"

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

// HideReferences returns the record raw as repository register may hold it: every value, at any
// depth and under any name, that refers to another repository is kept only when that repository
// is exactly public. All other bytes stay as they are, and a private register keeps everything.
// Names of members are not values; they are left alone. A nil visibility is one that can read
// nothing.
func HideReferences(raw []byte, register string, visibility func(ForgeRepo) (string, error)) ([]byte, error) {
	if !json.Valid(raw) {
		return nil, Refused("refused: the record is not JSON")
	}
	h := refHider{register: register, visibility: visibility, public: map[string]bool{}}
	var out bytes.Buffer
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
		if after := bytes.TrimLeft(rest, " \t\r\n"); len(after) > 0 && after[0] == ':' {
			out.Write(word)
			continue
		}
		var s string
		if err := json.Unmarshal(word, &s); err != nil {
			return nil, err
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

type refHider struct {
	register   string
	visibility func(ForgeRepo) (string, error)
	private    *bool // the register is private; nil before anybody asked
	public     map[string]bool
	err        error
}

func (h *refHider) text(s string) string {
	if refSlugRe.MatchString(s) && !refBriefRe.MatchString(s) {
		if h.shown(s) {
			return s
		}
		return WithheldRef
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
		return WithheldRef
	})
}

// shown reports whether repo may be named. Whatever cannot be read may be private.
func (h *refHider) shown(repo string) bool {
	repo = strings.ToLower(repo)
	switch {
	case h.err != nil || repo == strings.ToLower(h.register):
		return true
	case h.visibility == nil:
		return false
	}
	is := func(slug, want string) (bool, error) {
		cut := strings.LastIndexByte(slug, '/')
		v, err := h.visibility(ForgeRepo{Owner: slug[:cut], Name: slug[cut+1:]})
		return strings.EqualFold(strings.TrimSpace(v), want), err
	}
	if h.private == nil {
		private, err := is(h.register, "private")
		if err != nil {
			h.err = Unverifiable(fmt.Sprintf("could-not-check: cannot read the visibility of %s, so whether it may name another repository is unknown", h.register), err)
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
