package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// The client sends the header of a gateway in front of GitLab. gitcore tests what it sends, and where.
func TestClientSendsTheGatewayHeader(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(file, []byte("[http \"https://git.example/\"]\n\textraHeader = X-Key: k\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", file)
	if got := fmt.Sprintf("%T", defaultEnv().http.Transport); got != "*gitcore.gatewayTransport" {
		t.Fatalf("the client's transport is %s", got)
	}
}
