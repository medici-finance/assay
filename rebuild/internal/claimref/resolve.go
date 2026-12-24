package claimref

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	File     = "file"
	Service  = "service"
	ForgeRef = "forge-ref"

	legacyRemoval = "N+1"

	LegacyNotice = "NOTICE: " + kit.EnvClaimStore + " is unset, so dispatch claims use the legacy " +
		ForgeRef + " store, which needs repository write; an unset " + kit.EnvClaimStore +
		" stops resolving in release " + legacyRemoval + ". " + kit.EnvClaimStore + "=" +
		File + " or " + kit.EnvClaimStore + "=" + Service + " (with " + kit.EnvClaimSingleHost +
		"=yes for " + File + ") may be set in the roster now: a build that does not ship the named store " +
		"keeps using " + ForgeRef + ", and the setting takes effect on upgrade to the release that ships it."
)

// shippedBy names the release in which each configurable store arrives.
var shippedBy = map[string]string{
	File:    "the release that ships the file store",
	Service: "the release that ships the served store",
}

// Resolution is the store of a repository's claims, and the notice to print about it.
type Resolution struct {
	Store  Store
	Notice string
}

// Label names the store. Every store there is today is the legacy one.
func (Resolution) Label() string { return ForgeRef + " (legacy)" }

type settings struct {
	single  string
	perRepo map[string]string
}

// Resolve reads the roster's claim store keys and opens the store. With open nil it only resolves.
func Resolve(repo string, open func(repo string) (Store, error)) (Resolution, error) {
	fail := func(why string, err error) (Resolution, error) {
		return Resolution{}, kit.Unverifiable("claim store for "+repo+why, err)
	}
	path := kit.ConfigHomePath()
	source := "config file " + path
	vals, err := kit.ReadRosterFile()
	if errors.Is(err, fs.ErrNotExist) {
		vals, source = nil, source+" (absent)"
	} else if err != nil {
		return fail(fmt.Sprintf(" cannot be resolved: the roster cannot be read (%s (unusable: %v)), so %s cannot be read — an "+
			"unreadable key is never treated as unset. Fix the roster and re-run", source, err, kit.EnvClaimStore), err)
	}
	keys, err := parse(vals)
	var value string
	if err == nil {
		value, err = keys.storeFor(repo)
	}
	if err != nil {
		return fail(fmt.Sprintf(" cannot be resolved: %v (from %s)", err, source), nil)
	}
	res := Resolution{Notice: LegacyNotice}
	if value != "" {
		res.Notice = "NOTICE: " + kit.EnvClaimStore + "=" + value + " is set, but this build does not ship the " + value +
			" store, so dispatch claims stay in the legacy " + ForgeRef + " store, which needs repository " +
			"write; " + kit.EnvClaimStore + "=" + value + " takes effect in " + shippedBy[value] + "."
	}
	if open == nil {
		return res, nil
	}
	if res.Store, err = open(repo); err != nil {
		return fail(": the "+ForgeRef+" store cannot be opened", err)
	}
	return res, nil
}

func checkValue(v string) error {
	if shippedBy[v] != "" {
		return nil
	}
	valid := File + " and " + Service
	if v == ForgeRef {
		return fmt.Errorf("%s=%s is refused: the %s store cannot be selected — it is only what an UNSET %s "+
			"resolves to until release %s. Valid values are %s", kit.EnvClaimStore, v, ForgeRef, kit.EnvClaimStore, legacyRemoval, valid)
	}
	return fmt.Errorf("%s=%q is not a claim store. Valid values are %s", kit.EnvClaimStore, v, valid)
}

// parse also refuses bad values of the two keys that only the unshipped stores will use.
func parse(vals map[string]string) (k settings, err error) {
	raw := strings.TrimSpace(vals[kit.EnvClaimStore])
	switch {
	case raw == "":
	case strings.Contains(raw, "="):
		k.perRepo, err = parsePerRepo(raw)
	case strings.ContainsAny(raw, ",; \t\n\r"):
		err = fmt.Errorf("%s=%q names more than one store; a cell-wide value is ONE of %s or %s, "+
			"and a per-repo value is owner/name=<store> entries", kit.EnvClaimStore, raw, File, Service)
	default:
		k.single, err = raw, checkValue(raw)
	}
	if err != nil {
		return k, err
	}
	if raw := strings.TrimSpace(vals[kit.EnvClaimDir]); raw != "" {
		if strings.ContainsAny(raw, ",;\t\n\r") {
			return k, fmt.Errorf("%s=%q contains a separator — it names ONE directory", kit.EnvClaimDir, raw)
		}
		if !filepath.IsAbs(raw) {
			return k, fmt.Errorf("%s=%q is not an absolute path — a relative claims directory would "+
				"move with whatever directory the tool was started in", kit.EnvClaimDir, raw)
		}
	}
	if raw := strings.TrimSpace(vals[kit.EnvClaimSingleHost]); raw != "" && raw != "yes" {
		return k, fmt.Errorf("%s=%q is not accepted — the only value is yes (the declaration that "+
			"this cell's repos are dispatched from this host only); leave it unset otherwise", kit.EnvClaimSingleHost, raw)
	}
	return k, nil
}

func parsePerRepo(raw string) (map[string]string, error) {
	out := map[string]string{}
	for _, entry := range strings.FieldsFunc(raw, func(r rune) bool { return strings.ContainsRune(",; \t\n\r", r) }) {
		repo, v, ok := strings.Cut(entry, "=")
		repo = strings.ToLower(repo)
		if !ok {
			return nil, fmt.Errorf("%s: entry %q mixes a cell-wide value into the per-repo form — "+
				"use owner/name=<store> for every entry, or one bare value for the cell", kit.EnvClaimStore, entry)
		}
		if owner, name, _ := strings.Cut(repo, "/"); owner == "" || name == "" || strings.ContainsAny(name, "/") || strings.Contains(repo, "*") {
			return nil, fmt.Errorf("%s: entry %q's repo %q is not a full owner/name slug", kit.EnvClaimStore, entry, repo)
		}
		if err := checkValue(v); err != nil {
			return nil, err
		}
		if out[repo] != "" {
			return nil, fmt.Errorf("%s: repo %q is given a store more than once", kit.EnvClaimStore, repo)
		}
		out[repo] = v
	}
	return out, nil
}

func (k settings) storeFor(repo string) (string, error) {
	if v := k.perRepo[strings.ToLower(strings.TrimSpace(repo))]; v != "" || len(k.perRepo) == 0 {
		return k.single + v, nil
	}
	return "", fmt.Errorf("%s is set per repo but names no store for %s — add %s=%s or %s=%s",
		kit.EnvClaimStore, repo, repo, File, repo, Service)
}
