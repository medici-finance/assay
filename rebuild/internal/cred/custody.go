package cred

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// CheckCustody refuses a credential file others could read, and names the file behind an accepted link.
func CheckCustody(path string, sameDirLink bool) (string, error) {
	target, fi, err := Lstat(path, sameDirLink)
	var link *LinkError
	switch {
	case errors.As(err, &link):
		return "", kit.Refused(err.Error())
	case err != nil:
		return "", kit.Refusedf("cannot stat custody token file at %s: %v — re-provision it", path, err)
	case !fi.Mode().IsRegular():
		return "", kit.Refusedf("custody token at %s is not a regular file (mode %s); token custody requires a 0600 "+
			"regular file — re-provision it", target, fi.Mode())
	}
	if err := OwnerOnly(target, fi); err != nil {
		return "", kit.Refused(err.Error())
	}
	return target, nil
}

// GitLabRoleToken reads a role's provisioned token. It never rotates one.
func GitLabRoleToken(role string) (token, path string, err error) {
	if strings.TrimSpace(role) == "" {
		return "", "", kit.Refused("no App role named for the GitLab custody lookup — a token cannot be " +
			"obtained for an identity this process cannot name")
	}
	if err := kit.CellIdentityRefusal(); err != nil {
		return "", "", err
	}
	name := GitLabFile(role)
	path, searched, found := kit.FindConfigFile(name)
	if !found {
		return "", "", kit.Refusedf("gitlab token file not found: no %s on the App-credential search path. Searched: %s. "+
			"Provision the role's PAT there (0600) via a group owner, or set %s to the directory "+
			"that has it. ForgeFor never rotates or mints a GitLab credential on your behalf — it "+
			"only reads an already-provisioned custody file.", name, strings.Join(searched, ", "), kit.EnvConfigHome)
	}
	target, err := CheckCustody(path, true)
	if err != nil {
		return "", "", err
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		return "", "", kit.Refusedf("cannot read gitlab token file at %s: %v", target, err)
	}
	if token = strings.TrimSpace(string(raw)); token == "" {
		return "", "", kit.Refusedf("the gitlab token file at %s is empty", path)
	}
	return token, path, nil
}

// GitLabColdCustody checks without rotating that a fresh desktoken could use a role's GitLab token.
func GitLabColdCustody(role string) (path string, err error) {
	if err := kit.CellIdentityRefusal(); err != nil {
		return "", err
	}
	name := GitLabFile(role)
	path, searched, found := kit.FindConfigFile(name)
	if !found {
		return "", fmt.Errorf("gitlab token file not found: no %s on the App-credential search path (searched: %s)",
			name, strings.Join(searched, ", "))
	}
	target, fi, err := Lstat(path, true)
	var link *LinkError
	switch {
	case errors.As(err, &link):
		return "", err
	case err != nil:
		return "", fmt.Errorf("could not stat gitlab token file at %s: %v", path, err)
	case !fi.Mode().IsRegular():
		return "", fmt.Errorf("gitlab custody at %s is not a regular file (mode %s); custody requires a 0600 regular file", target, fi.Mode())
	}
	if err := ownerOnly(target, fi); err != nil {
		return "", err
	}
	raw, err := os.ReadFile(target)
	switch {
	case err != nil:
		return "", fmt.Errorf("could not read gitlab token file at %s: %v", target, err)
	case strings.TrimSpace(string(raw)) == "":
		return "", fmt.Errorf("the gitlab token file at %s is empty", path)
	case strings.TrimSpace(os.Getenv("GITLAB_API_BASE")) == "":
		return "", fmt.Errorf("GITLAB_API_BASE is not set — a fresh `desktoken --forge gitlab %s` rotate refuses "+
			"before contacting any host without it", role)
	}
	return path, nil
}
