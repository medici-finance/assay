package main

import (
	"slices"
	"testing"
)

func TestQueries(t *testing.T) {
	for title, want := range map[string][]string{
		"the count":         {"count"},
		"wrong count":       {"wrong count"},
		"tool prints wrong": {"tool prints wrong", "tool prints", "prints wrong"},
	} {
		if got := queries(words(title)); !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", title, got, want)
		}
	}
}

func TestActBlock(t *testing.T) {
	for body, want := range map[string]bool{
		"```sh\nls\n```":            true,
		"~~~ URL\nhttps://x\n~~~":   true,
		"```sh\n\n```":              false,
		"```sh\nls":                 false,
		"    ```sh\nls\n```":        false,
		"- a\n  ```sh\n  ls\n  ```": true,
		"```\n```sh\n```\n":         false,
	} {
		if hasActBlock(body) != want {
			t.Errorf("%q: want %v", body, want)
		}
	}
}

func TestQualify(t *testing.T) {
	for _, c := range []struct{ arg, declared, want string }{
		{"s/01", "", "s/01"},
		{"s/01", "assay:at:s:01", "assay:at:s:01"},
		{"at:s:01", "assay:at:s:01", "assay:at:s:01"},
		{"at:s:01", "s/02", "s/01"},
		{"zz:s:01", "assay:at:s:01", ""},
		{"at:s:01", "", ""},
	} {
		if got, err := qualify(c.arg, "s/01", c.declared); got != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%q against %q: got %q, %v", c.arg, c.declared, got, err)
		}
	}
}
