package board

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// EvidenceRef is one thing a success criterion of a mission cites: a path, an issue or pull request, or an address.
// A planned path is one that need not be there yet.
type EvidenceRef struct {
	Kind, Repo, Path, URL string
	Number                int
	Planned               bool
}

var (
	forgeEvidenceRe = regexp.MustCompile(`^([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)#([1-9][0-9]*)$`)
	addressRe       = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
)

func readEvidenceRef(n *yaml.Node) (ref EvidenceRef, err error) {
	raw, mapping := "", n.Kind == yaml.MappingNode
	switch {
	case mapping:
		seen := map[string]bool{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			key, val := n.Content[i].Value, n.Content[i+1]
			if seen[key] {
				return ref, fmt.Errorf(": duplicate key %q", key)
			}
			seen[key] = true
			switch key {
			case "path":
				raw = strings.TrimSpace(val.Value)
			case "planned":
				ref.Planned, err = strconv.ParseBool(strings.TrimSpace(val.Value))
				if val.Kind != yaml.ScalarNode || err != nil {
					return ref, errors.New(".planned: must be true or false")
				}
			default:
				return ref, fmt.Errorf(": unknown key %q (want path, planned)", key)
			}
		}
		if !seen["path"] {
			return ref, errors.New(".path: is required in the mapping form")
		}
	case n.Kind == yaml.ScalarNode:
		raw = strings.TrimSpace(n.Value)
	default:
		return ref, errors.New(": must be a reference string or {path, planned}")
	}
	switch {
	case raw == "":
		return ref, errors.New(": is empty")
	case !mapping && strings.HasPrefix(raw, "https://"):
		return EvidenceRef{Kind: "url", URL: raw}, badAddress(raw)
	case addressRe.MatchString(raw):
		return ref, fmt.Errorf(": %q — only https URLs, <owner>/<name>#<number> and repository-relative paths are accepted", raw)
	case strings.HasPrefix(raw, "#"):
		return ref, fmt.Errorf(": bare %q is ambiguous — qualify it as <owner>/<name>%s", raw, raw)
	case !mapping && strings.Contains(raw, "#"):
		m := forgeEvidenceRe.FindStringSubmatch(raw)
		if m == nil {
			return ref, fmt.Errorf(": %q is not <owner>/<name>#<number>", raw)
		}
		number, _ := strconv.Atoi(m[2])
		if owner, name, _ := strings.Cut(m[1], "/"); in(owner, ".", "..") || in(name, ".", "..") {
			return ref, fmt.Errorf(": evidence forge ref: want <owner>/<name>#<number>, got %q#%d", m[1], number)
		}
		return EvidenceRef{Kind: "forge", Repo: m[1], Number: number}, nil
	}
	ref.Kind, ref.Path = "path", raw
	return ref, badEvidencePath(raw)
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

func badAddress(raw string) error {
	if hasControl(raw) || strings.ContainsAny(raw, " <>()[]\"'`\\{}|^") {
		return fmt.Errorf(": evidence url %q: only https URLs are accepted, with whitespace, control and delimiter characters percent-encoded", raw)
	}
	if u, err := url.Parse(raw); err != nil || u.Scheme != "https" || u.Host == "" || u.Opaque != "" || u.User != nil {
		return fmt.Errorf(": evidence url %q: only https URLs with a host (and no user info) are accepted", raw)
	}
	return nil
}

func badEvidencePath(p string) error {
	switch {
	case strings.HasPrefix(p, "/") || strings.Contains(p, `\`):
		return fmt.Errorf(": evidence path: path %q is not repository-relative", p)
	case hasControl(p):
		return fmt.Errorf(": evidence path: path %q contains a control character", p)
	case slices.ContainsFunc(strings.Split(p, "/"), func(s string) bool { return in(s, "", ".", "..") }):
		return fmt.Errorf(": evidence path: path %q has an empty, '.' or '..' segment", p)
	}
	return nil
}
