package deskkit

import "testing"

func TestLabelDoubt(t *testing.T) {
	put := func(n string) LabelEvent { return LabelEvent{Name: n} }
	off := func(n string) LabelEvent { return LabelEvent{Name: n, Removed: true} }
	for _, c := range []struct {
		name    string
		events  []LabelEvent
		counted int // -1: not said
		carried []string
		want    string
	}{
		{"whole", []LabelEvent{put("a"), put("b"), off("a")}, 3, []string{"b"}, ""},
		{"put on twice", []LabelEvent{put("a"), put("a"), off("a"), put("b")}, 4, []string{"b"}, ""},
		{"all taken off", []LabelEvent{put("a"), off("a")}, 2, nil, ""},
		{"fewer than counted", []LabelEvent{put("b")}, 3, []string{"b"}, labelsCount},
		{"more than counted", []LabelEvent{put("b")}, 0, []string{"b"}, labelsCount},
		{"not counted", []LabelEvent{put("b")}, -1, []string{"b"}, labelsCount},
		{"a label without an event", []LabelEvent{put("b")}, 1, []string{"b", "c"}, labelsOther},
		{"a label that the issue has not", []LabelEvent{put("b"), put("c")}, 2, []string{"b"}, labelsOther},
		{"another spelling", []LabelEvent{put("B")}, 1, []string{"b"}, labelsOther},
		{"no events, a label", nil, 0, []string{"b"}, labelsOther},
		{"nothing at all", nil, 0, nil, labelsNothing},
	} {
		counted := &c.counted
		if c.counted < 0 {
			counted = nil
		}
		if got := labelDoubt(&LabelHistory{Events: c.events, Complete: true}, counted, c.carried); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestLabelsAlone(t *testing.T) {
	ResetForgeUse()
	defer ResetForgeUse()
	NoteLabelsAlone(labelsNothing, 0)
	if got := LabelsAlone(); got != "" {
		t.Errorf("nothing was counted, but it says %q", got)
	}
	NoteLabelsAlone(labelsCount, 1)
	NoteLabelsAlone(labelsOther, 2)
	NoteLabelsAlone(labelsCount, 2)
	want := "5 label histories were not taken from a shared answer: 3: " + labelsCount + "; 2: " + labelsOther
	if got := LabelsAlone(); got != want {
		t.Errorf("%q, want %q", got, want)
	}
	ResetForgeUse()
	if got := LabelsAlone(); got != "" {
		t.Errorf("a new run says %q", got)
	}
}
