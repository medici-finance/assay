package credential

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// CachedAdmission names what the installation token cached at path was granted: the App, the
// account, the installation and the permissions the forge reported at the mint. Two tokens with
// the same admission may read exactly the same things.
//
// Like every answer in this package that lets a caller skip the forge it fails closed: "" unless
// the file still holds token, its name carries the installation id, the .owner sidecar names the
// App and account, and the .perms sidecar was written for this token and not for the one before.
// (A mint writes the token, then .perms, then .owner, under one lock.)
func CachedAdmission(path, token string) string {
	_, install, ok := strings.Cut(filepath.Base(path), "-token-")
	if !ok || !allDigits(install) {
		return ""
	}
	app, owner, ok := readOwnerSidecar(path)
	if !ok {
		return ""
	}
	perms, err := os.Stat(PermsPath(path))
	if err != nil {
		return ""
	}
	raw, err := os.ReadFile(PermsPath(path))
	var granted map[string]string
	if err != nil || json.Unmarshal(raw, &granted) != nil || len(granted) == 0 {
		return ""
	}
	// The token last: a mint that came between shows here.
	minted, err := os.Stat(path)
	if err != nil || perms.ModTime().Before(minted.ModTime()) {
		return ""
	}
	if held, err := os.ReadFile(path); err != nil || token == "" || strings.TrimSpace(string(held)) != token {
		return ""
	}
	canonical, err := json.Marshal(granted) // sorted by key
	if err != nil {
		return ""
	}
	return strings.Join([]string{"github", app, strings.ToLower(owner), install, string(canonical)}, "\n")
}
