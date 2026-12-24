package kit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// AppIDForApp reads the id of an App by its name rather than by the role that acts as it.
func AppIDForApp(app string) (string, error) {
	if err := CellIdentityRefusal(); err != nil {
		return "", err
	}
	key := AppEnvPrefix(app) + "_APP_ID"
	if v := appsValue(key); v != "" {
		return v, nil
	}
	_, searched, _ := FindConfigFile(appsFile)
	return "", fmt.Errorf("no App ID for App %q: set %s, or add it to %s in one of: %s", app, key, appsFile, strings.Join(searched, ", "))
}

// ToolKey names this program as the audit log does.
func ToolKey() string { return canonicalToolOr(toolName()) }

// RotateDaily names a state file last written on an earlier UTC day after that day.
func RotateDaily(dir, name string, now time.Time) {
	path := filepath.Join(dir, name)
	fi, err := os.Stat(path)
	if err != nil {
		return
	}
	if day := fi.ModTime().UTC().Format(time.DateOnly); day < now.UTC().Format(time.DateOnly) {
		_ = os.Rename(path, unusedPath(path+"."+day))
	}
}
