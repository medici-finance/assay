package reviewprofile

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"reflect"
	"sort"
	"strings"
)

// Result is the offline replay outcome of one kit case. A binding or decoding
// refusal is an error, never a Result; Match false means the candidate was a
// valid assessment of the right packet whose conclusion or observation kinds
// differ from the independent expected result.
type Result struct {
	CaseID     string
	Class      string
	Match      bool
	Mismatches []string
}

// Replay loads the kit at kitPath inside fsys and replays every case in order.
// Case files are resolved relative to the kit's directory. The first refusal
// stops the replay.
//
// Case paths are contained lexically: no absolute path, backslash, or ".",
// ".." or empty segment. A symlink inside fsys is followed as fsys follows
// it, and each case file is read whole. A caller replaying a kit the
// repository does not own passes a root-confined fs.FS (os.Root's FS) and
// bounds file sizes.
func Replay(fsys fs.FS, kitPath string) ([]Result, error) {
	raw, err := fs.ReadFile(fsys, kitPath)
	if err != nil {
		return nil, refuse(ErrBinding, kitPath, "kit unreadable: %v", err)
	}
	kit, err := DecodeKit(raw)
	if err != nil {
		return nil, err
	}
	dir := path.Dir(kitPath)
	var out []Result
	for _, c := range kit.Cases {
		r, err := replayKitCase(fsys, dir, kit, c)
		if err != nil {
			return out, fmt.Errorf("case %s: %w", c.ID, err)
		}
		out = append(out, r)
	}
	return out, nil
}

func replayKitCase(fsys fs.FS, dir string, kit Kit, c KitCase) (Result, error) {
	read := func(name, rel string) ([]byte, error) {
		b, err := fs.ReadFile(fsys, path.Join(dir, rel))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, refuse(ErrBinding, "kit.cases."+c.ID+"."+name, "missing %s %q", name, rel)
		}
		if err != nil {
			return nil, refuse(ErrBinding, "kit.cases."+c.ID+"."+name, "unreadable %s: %v", name, err)
		}
		return b, nil
	}
	pb, err := read("packet", c.Packet)
	if err != nil {
		return Result{}, err
	}
	p, err := DecodePacket(pb)
	if err != nil {
		return Result{}, err
	}
	eb, err := read("expected", c.Expected)
	if err != nil {
		return Result{}, err
	}
	e, err := DecodeExpected(eb)
	if err != nil {
		return Result{}, err
	}
	ab, err := read("assessment", c.Assessment)
	if err != nil {
		return Result{}, err
	}
	a, err := DecodeAssessment(ab)
	if err != nil {
		return Result{}, err
	}
	if p.CaseID != c.ID || e.CaseID != c.ID {
		return Result{}, refuse(ErrBinding, "kit.cases."+c.ID, "packet %q and expected %q must both name the kit case", p.CaseID, e.CaseID)
	}
	if e.Class != c.Class {
		return Result{}, refuse(ErrBinding, "kit.cases."+c.ID+".class", "kit says %s, expected result says %s", c.Class, e.Class)
	}
	return ReplayCase(kit, p, a, e)
}

// ReplayCase binds a decoded candidate assessment to its packet, expected result
// and kit, then compares it with the expected result.
func ReplayCase(kit Kit, p Packet, a Assessment, e Expected) (Result, error) {
	if p.CaseID != e.CaseID {
		return Result{}, refuse(ErrBinding, "expected.caseId", "%q is not packet case %q", e.CaseID, p.CaseID)
	}
	if e.Profile != p.Profile {
		return Result{}, refuse(ErrBinding, "expected.profile", "%s@%s is not the packet's %s@%s", e.Profile.ID, e.Profile.Version, p.Profile.ID, p.Profile.Version)
	}
	// The packet is checked for leaked later repairs before any candidate is
	// bound to it, so a leaking packet is refused whatever the candidate says.
	if e.RepairHead != nil {
		repair := *e.RepairHead
		if p.Subject.Head == repair || p.Subject.Base == repair {
			return Result{}, refuse(ErrBinding, "packet.subject", "the packet exposes the later repair")
		}
		for _, s := range p.Context.Sources {
			if s.Revision == repair {
				return Result{}, refuse(ErrBinding, "packet.context.sources", "source %q is read at the later repair", s.Path)
			}
		}
	}
	if a.Profile != p.Profile {
		return Result{}, refuse(ErrBinding, "assessment.profile", "%s@%s is not the packet's %s@%s", a.Profile.ID, a.Profile.Version, p.Profile.ID, p.Profile.Version)
	}
	if a.Subject != p.Subject {
		return Result{}, refuse(ErrBinding, "assessment.subject", "the candidate assessed a different change than the packet names")
	}
	if !reflect.DeepEqual(normalContext(a.Context), normalContext(p.Context)) {
		return Result{}, refuse(ErrBinding, "assessment.context", "the candidate's contract, architecture, stage or source scope differs from the packet")
	}
	if a.Run.Workload != p.Workload {
		return Result{}, refuse(ErrBinding, "assessment.run.workload", "%q is not the packet's workload %q", a.Run.Workload, p.Workload)
	}
	if p.Workload != "none" && !kit.hasBenchmark(p.Workload) {
		return Result{}, refuse(ErrBinding, "packet.workload", "%q is not a trusted benchmark in this kit", p.Workload)
	}
	r := Result{CaseID: p.CaseID, Class: e.Class}
	if a.Conclusion.Value != e.Conclusion {
		r.Mismatches = append(r.Mismatches, fmt.Sprintf("conclusion %s, expected %s", a.Conclusion.Value, e.Conclusion))
	}
	got := make([]string, 0, len(a.Observations))
	for _, o := range a.Observations {
		got = append(got, o.Kind)
	}
	want := append([]string{}, e.ObservationKinds...)
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		r.Mismatches = append(r.Mismatches, fmt.Sprintf("observation kinds [%s], expected [%s]", strings.Join(got, " "), strings.Join(want, " ")))
	}
	r.Match = len(r.Mismatches) == 0
	return r, nil
}

func (k Kit) hasBenchmark(ref string) bool {
	for _, b := range k.Benchmarks {
		if b.Ref() == ref {
			return true
		}
	}
	return false
}

// normalContext orders the order-free lists so two equal manifests compare equal.
func normalContext(c Context) Context {
	c.Sources = append([]Source{}, c.Sources...)
	sort.Slice(c.Sources, func(i, j int) bool { return c.Sources[i].Path < c.Sources[j].Path })
	c.Unavailable = append([]string{}, c.Unavailable...)
	sort.Strings(c.Unavailable)
	return c
}
