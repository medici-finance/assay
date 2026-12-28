package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestInboxLaunchUsesCell(t *testing.T) {
	t.Setenv("GH_TOKEN", "do-not-forward")
	t.Setenv("DESKD_OAUTH_SECRET", "do-not-forward")
	for _, name := range []string{"north", "south"} {
		d := filepath.Join(t.TempDir(), name)
		c := &Cell{Dir: d, Config: filepath.Join(d, "config"), CellsCfg: filepath.Join(d, "cells.yaml"), Name: name, DeskdAddr: "127.0.0.1:4900"}
		args, env := c.inboxLaunch("deskd", "claude")
		command := strings.Join(args, " ")
		for _, want := range []string{"--setup-cell " + name, c.CellsCfg, filepath.Join(c.Config, "roster.env"), filepath.Join(d, "inbox"), "--terminal-attach=off", c.DeskdAddr} {
			if !strings.Contains(command, want) {
				t.Fatal(command)
			}
		}
		joined := strings.Join(env, " ")
		if strings.Contains(joined, "do-not-forward") || !strings.Contains(joined, "CELL_HARNESS=claude") {
			t.Fatal("ambient credentials or wrong harness")
		}
	}
}
