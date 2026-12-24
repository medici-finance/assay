package main

import "testing"

func TestCounts(t *testing.T) {
	for cell, want := range map[string]int{"12": 12, "`12`": -1, "at least 12": -1, "": -1} {
		if n, ok := plainCount(cell); ok != (want >= 0) || ok && n != want {
			t.Errorf("plainCount(%q) = %d, %v", cell, n, ok)
		}
	}
	for path, plain := range map[string]bool{"docs/a.md": true, "/etc/x": false, "../x": false, "a/../../x": false} {
		if plainPath(path) != plain {
			t.Errorf("plainPath(%q) = %v", path, !plain)
		}
	}
}
