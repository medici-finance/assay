// Package avatar draws the App avatars of an organisation, and proves they can be told apart at 20 pixels.
package avatar

import (
	"errors"
	"fmt"
	"hash/fnv"
	"regexp"
	"slices"
	"strings"
)

const MaxRenderSize = 4096

const (
	ground    = "#0A0A0A"
	bodyDark  = "#10141B"
	innerEdge = "#05070A"
	glyphLite = "#EAF0FF"
	inkDark   = "#0A0A0A"
)

// The glyphs, with the colour left out.
const (
	ring   = `<circle cx="256" cy="256" r="112" fill="none" stroke="%s" stroke-width="36"/>`
	check  = `<path d="M176 262 l56 60 l112 -140" fill="none" stroke="%s" stroke-width="42" stroke-linecap="round" stroke-linejoin="round"/>`
	hammer = `<g fill="%s"><rect x="150" y="150" width="150" height="64" rx="10" transform="rotate(45 256 256)"/>` +
		`<rect x="236" y="150" width="40" height="220" rx="12" transform="rotate(45 256 256)"/></g>`
	disc   = `<circle cx="256" cy="256" r="124" fill="%s"/>`
	star   = `<polygon points="256,138 293,227 388,234 315,296 338,389 256,338 174,389 197,296 124,234 219,227" fill="%s"/>`
	ticket = `<rect x="132" y="178" width="248" height="156" rx="28" fill="%s"/>`
	funnel = `<polygon points="156,172 356,172 300,258 300,344 212,344 212,258" fill="%s"/>`
	pen    = `<g fill="%s"><rect x="208" y="132" width="96" height="208" rx="24"/><polygon points="208,340 304,340 256,396"/></g>`
)

var (
	reOrg = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)

	familyRoles = []struct{ slug, glyph, accent string }{
		{"reviewer", disc, "#00CC66"},
		{"worker", ticket, "#F08A2D"},
		{"verifier", hammer, "#E6E9F2"},
		{"desk", check, "#5C85FF"},
		{"issue-loop", funnel, "#D46BFF"},
		{"intake-loop", ring, "#2DD4BF"},
		{"board-writer", pen, "#E5484D"},
	}
)

// Options: Avatar is an optional PNG of the organisation, drawn behind the glyph instead of its initials.
type Options struct {
	Sizes  []int
	Avatar []byte
}

type Avatar struct {
	App, Role string
	SVG       []byte
	PNGs      map[int][]byte
}

// Generate draws the "team" tier (read, act, review) or the "family" tier (one per role).
func Generate(org, tier string, opts Options) ([]Avatar, error) {
	if strings.TrimSpace(org) == "" {
		return nil, errors.New("avatar: org login is required")
	}
	if !reOrg.MatchString(org) {
		return nil, fmt.Errorf("avatar: org %q is not a valid login (want %s — ASCII alphanumeric and hyphen, ≤39 chars, no leading hyphen)", org, reOrg)
	}
	sizes := slices.Sorted(slices.Values(opts.Sizes))
	if len(sizes) == 0 {
		sizes = []int{512}
	}
	for _, size := range sizes {
		if size < 1 || size > MaxRenderSize {
			return nil, fmt.Errorf("avatar: size %d out of range (want 1..%d)", size, MaxRenderSize)
		}
	}
	tiles, err := tilesFor(org, tier)
	if err != nil {
		return nil, err
	}
	for i := range tiles {
		tiles[i].initials, tiles[i].avatar = initials(org), opts.Avatar
	}
	if err := prove(tiles); err != nil {
		return nil, err
	}
	var out []Avatar
	for _, t := range tiles {
		a := Avatar{App: t.app, Role: strings.TrimPrefix(t.app, org+"-"), SVG: []byte(t.svg()), PNGs: map[int][]byte{}}
		for _, size := range sizes {
			if a.PNGs[size], err = t.png(size); err != nil {
				return nil, fmt.Errorf("avatar %s @%dpx: %w", t.app, size, err)
			}
		}
		out = append(out, a)
	}
	return out, nil
}

type tile struct {
	app, glyph        string
	body, frame, mark rgb
	initials          string
	avatar            []byte
}

func tilesFor(org, tier string) (tiles []tile, err error) {
	dark, lite, ink := hex(bodyDark), hex(glyphLite), hex(inkDark)
	switch tier {
	case "team":
		h := fnv.New32a()
		h.Write([]byte(org))
		hue := float64(h.Sum32() % 360)
		accent := hsl(hue, 0.72, 0.58)
		return []tile{
			{app: org + "-read", glyph: star, body: dark, frame: accent, mark: accent},
			{app: org + "-act", glyph: star, body: accent, frame: hsl(hue, 0.72, 0.40), mark: ink},
			{app: org + "-review", glyph: disc, body: mix(accent, dark, 0.55), frame: accent, mark: lite},
		}, nil
	case "family":
		for _, r := range familyRoles {
			accent := hex(r.accent)
			body := mix(accent, dark, 0.55)
			tiles = append(tiles, tile{app: org + "-" + r.slug, glyph: r.glyph, body: body, frame: accent, mark: readable(body)})
		}
		return tiles, nil
	}
	return nil, fmt.Errorf(`avatar: unknown tier %q (want "team" or "family")`, tier)
}

// readable is the ink that shows on a body colour.
func readable(body rgb) rgb {
	if body.luminance() >= 0.5 {
		return hex(inkDark)
	}
	return hex(glyphLite)
}

func (t tile) identColor() rgb { return mix(t.body, readable(t.body), 0.16) }

func initials(org string) string {
	var out strings.Builder
	for _, word := range strings.FieldsFunc(org, func(r rune) bool { return r == '-' }) {
		if out.Len() < 2 {
			out.WriteString(strings.ToUpper(word[:1]))
		}
	}
	return out.String()
}

func wrap(inner ...string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" width="512" height="512">` + strings.Join(inner, "") + `</svg>`
}

func (t tile) base() string {
	return fmt.Sprintf(`<rect x="0" y="0" width="512" height="512" rx="96" fill="%s"/>`, ground) +
		fmt.Sprintf(`<polygon points="136,16 376,16 496,136 496,376 376,496 136,496 16,376 16,136" fill="%s" stroke="%s" `+
			`stroke-width="20" stroke-linejoin="round"/>`, t.body.hex(), t.frame.hex()) +
		fmt.Sprintf(`<polygon points="140,30 372,30 482,140 482,372 372,482 140,482 30,372 30,140" fill="none" stroke="%s" `+
			`stroke-width="4" stroke-linejoin="round"/>`, innerEdge)
}

func (t tile) mainGlyph() string { return fmt.Sprintf(t.glyph, t.mark.hex()) }

func (t tile) svg() string {
	text := ""
	if len(t.avatar) == 0 && t.initials != "" {
		text = fmt.Sprintf(`<text x="256" y="322" font-family="Georgia, 'Times New Roman', serif" font-size="176" font-weight="600" `+
			`text-anchor="middle" fill="%s">%s</text>`, t.identColor().hex(), t.initials)
	}
	return wrap(t.base(), text, t.mainGlyph())
}
