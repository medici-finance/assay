package release

import (
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

type MarkerState int

const (
	MarkerKnown MarkerState = iota
	MarkerInconsistent
	MarkerUnknown
)

func (s MarkerState) String() string {
	return [...]string{"known", "known-inconsistent", "could-not-determine"}[s]
}

func (s MarkerState) ExitCode() int {
	return [...]int{kit.ExitOK, kit.ExitRefused, kit.ExitUnverifiable}[s]
}

// Marker says which release a repository runs, and which of its pins disagree with that.
type Marker struct {
	State          MarkerState
	Umbrella       string
	Artifacts      []CompositionArtifact
	Disagreements  []string
	NotPinned      []string // shipped by the release but not installed here
	Origin         string
	NoUmbrellaLine bool
	Err            error
	Reason         string
}

func ReadMarker(root string, src Source) Marker {
	unknown := func(umbrella, reason string, err error) Marker {
		return Marker{State: MarkerUnknown, Umbrella: umbrella, Reason: reason, Err: err}
	}
	umbrella, present, err := kit.UmbrellaPin(root)
	if err != nil {
		return unknown("", "could-not-determine: "+err.Error(), nil)
	}
	if !present {
		m := unknown("", "no umbrella pin: the pin file carries no `assay` umbrella line (a valid, expected state — the "+
			"per-artifact lines stay authoritative; the consumer is simply not recorded against a suite version)", nil)
		m.NoUmbrellaLine = true
		return m
	}
	comp, found, err := src.Load(umbrella)
	if err != nil {
		return unknown(umbrella, "could-not-determine: "+err.Error(), err)
	}
	if !found {
		return unknown(umbrella, "could-not-determine: no composition for umbrella "+umbrella+" — no manifest, no materialised "+
			"checksums, and the release home does not publish it (looked in: "+src.Describe(umbrella)+")", nil)
	}
	m := Marker{Umbrella: umbrella, Origin: comp.Origin, Reason: "known: umbrella " + umbrella}
	disagree := func(format string, a ...any) { m.Disagreements = append(m.Disagreements, fmt.Sprintf(format, a...)) }
	for _, a := range comp.Artifacts {
		name := a.Name()
		if name == "" {
			disagree("composition entry %q names no artifact and no namespaced tag", a.Tag)
			continue
		}
		tag, pinned, err := kit.ComponentPinTag(root, name)
		switch {
		case err != nil:
			disagree("umbrella %s names %s %s, but the pin file has no readable %s line (%v)", umbrella, name, a.Tag, name, err)
		case !pinned && comp.Derived:
			m.NotPinned = append(m.NotPinned, name)
		case !pinned:
			disagree("umbrella %s names %s %s, but the pin file has no %s line of any shape", umbrella, name, a.Tag, name)
		default:
			m.Artifacts = append(m.Artifacts, CompositionArtifact{name, tag})
			if tag != a.Tag {
				disagree("%s pin is %s but umbrella %s composition names %s %s", name, tag, umbrella, name, a.Tag)
			}
		}
	}
	slices.SortFunc(m.Artifacts, func(a, b CompositionArtifact) int { return strings.Compare(a.Artifact, b.Artifact) })
	slices.Sort(m.NotPinned)
	if comp.Derived && len(m.Artifacts) == 0 && len(m.NotPinned) > 0 {
		disagree("umbrella %s names %s, but the pin file pins none of them under any line shape", umbrella, strings.Join(m.NotPinned, ", "))
		m.NotPinned = nil
	}
	if n := len(m.Disagreements); n > 0 {
		slices.Sort(m.Disagreements)
		m.State, m.Reason = MarkerInconsistent, fmt.Sprintf("known-inconsistent: %d record(s) disagree with umbrella %s", n, umbrella)
	}
	return m
}

func (m Marker) Report() string {
	var b strings.Builder
	line := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	line("state: %s", m.State)
	if m.State != MarkerUnknown || m.Umbrella != "" {
		line("umbrella: %s", m.Umbrella)
	}
	switch m.State {
	case MarkerKnown:
		line("made of:")
		for _, a := range m.Artifacts {
			line("  - %s %s", a.Artifact, a.Tag)
		}
	case MarkerInconsistent:
		line("disagreements:")
		for _, d := range m.Disagreements {
			line("  - %s", d)
		}
	}
	if len(m.NotPinned) > 0 {
		line("not pinned here (the release ships them; this repo installs none): %s", strings.Join(m.NotPinned, ", "))
	}
	if m.Origin != "" {
		line("composition derived from: %s", m.Origin)
	}
	line("%s", m.Reason)
	return b.String()
}
