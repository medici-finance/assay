package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/reviewhome"
)

// provisionedTransport is what `deskwt add --role` (wireRoleTransport) writes into the
// config.worktree of a checkout cut from a given checkout base: exact value lists for the
// keys it resets or rewrites, and the host-scoped key that carries the App helper.
type provisionedTransport struct {
	exact     map[string][]string
	helperKey string // empty when origin uses Git's local transport and no helper is written
	// inheritedKey is helperKey spelled with the default https port. deskwt never writes it; a
	// checkout can carry it copied from the worktree it was cut from (inheritedHelper).
	inheritedKey string
}

// expectedRoleTransport derives provisionedTransport from the checkout base dir with the same
// inputs wireRoleTransport used: origin's resolved fetch URL and the base's repository slug.
// A base whose view cannot be read, or differs from what provisioning saw, yields values that
// do not match, so the checkout is held. A sweep asks through sc.roleTransport, once per base.
func expectedRoleTransport(dir string) (provisionedTransport, error) {
	fetch, err := originURLs(dir, false)
	if err != nil {
		return provisionedTransport{}, err
	}
	if len(fetch) == 0 {
		return provisionedTransport{}, errors.New("origin has no URL")
	}
	host, networked, err := transportHost(fetch[0])
	if err != nil {
		return provisionedTransport{}, err
	}
	p := provisionedTransport{exact: map[string][]string{"credential.helper": {""}}}
	if !networked {
		return p, nil
	}
	_, repo, err := readOrigin(dir)
	if err != nil {
		return provisionedTransport{}, err
	}
	u := roleTransportURL(host, repo)
	for _, k := range transportURLKeys {
		p.exact[k] = []string{"", u}
	}
	p.helperKey = roleHelperKey(host)
	p.inheritedKey = roleHelperKey(host + ":443")
	return p, nil
}

// provisionedHelper reports whether v is exactly the App helper wireRoleCredential writes:
// the fixed command that prints a username and the contents of one absolute file. The file
// path is the one part that cannot be recomputed here (each provisioning resolves its own
// credential file), and it is data inside single quotes, so it cannot choose a program.
func provisionedHelper(v string) bool {
	name, path, ok := deskkit.ParseAppTokenHelper(v)
	return ok && slices.Contains(roleCredUsers, name) && filepath.IsAbs(path) && v == deskkit.AppTokenHelper(name, path)
}

// inheritedHelper reports whether vals, the values under inheritedKey, are the one inherited
// form retirement accepts: an empty reset, then the very helper deskwt wrote for this checkout
// under helperKey. own is that key's whole value list, which must itself pass provisionedHelper.
// Git treats the two keys as the same service, so the pair adds no program and no credential
// file to what the checkout already runs. `git worktree add` copies the invoking worktree's
// config.worktree, so a home that carries the pair passes it to every checkout cut from it.
func inheritedHelper(vals, own []string) bool {
	return len(own) == 1 && provisionedHelper(own[0]) && slices.Equal(vals, []string{"", own[0]})
}

// reviewConfigHold names the first config.worktree key of a review checkout that is neither
// data-only (reviewhome.DataOnlyWorktreeKey) nor exactly as deskwt provisioned it for a
// checkout cut from dir. A missing file holds nothing; one that cannot be read holds.
func reviewConfigHold(sc *sweepCtx, dir, rt, admin string) string {
	return reviewConfigFileHold(sc, dir, rt, filepath.Join(admin, "config.worktree"))
}

func reviewConfigFileHold(sc *sweepCtx, dir, rt, path string) string {
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return ""
	} else if err != nil {
		return "per-worktree configuration is unreadable"
	}
	// `--file` reads the plain file and follows no include, so an include key is listed, not
	// loaded. Each record is the name, then a newline and the value when there is one. It is
	// started in the checkout base, so the judged checkout's links are not followed.
	out, err := reviewInventory(dir, "config", "--file", path, "--null", "--list")
	if err != nil {
		return "per-worktree configuration is unreadable: " + err.Error()
	}
	var order []string
	values := map[string][]string{}
	valueless := map[string]bool{}
	for rec := range strings.SplitSeq(out, "\x00") {
		if rec == "" {
			continue
		}
		name, value, hasValue := strings.Cut(rec, "\n")
		if _, seen := values[name]; !seen {
			order = append(order, name)
			values[name] = nil
		}
		values[name] = append(values[name], value)
		if !hasValue {
			valueless[name] = true
		}
	}
	var want *provisionedTransport
	for _, name := range order {
		if reviewhome.DataOnlyWorktreeKey(name) {
			continue
		}
		if want == nil {
			p, err := sc.roleTransport(dir)
			if err != nil {
				return "per-worktree configuration sets " + strconv.Quote(name) +
					" and the transport deskwt provisions from this checkout base cannot be derived: " + err.Error()
			}
			want = &p
		}
		vals := values[name]
		if !valueless[name] {
			if exact, ok := want.exact[name]; ok && slices.Equal(vals, exact) {
				continue
			}
			if want.helperKey != "" && name == want.helperKey && len(vals) == 1 && provisionedHelper(vals[0]) {
				continue
			}
			if want.helperKey != "" && name == want.inheritedKey && inheritedHelper(vals, values[want.helperKey]) {
				continue
			}
		}
		return "per-worktree configuration sets " + strconv.Quote(name) +
			" other than as deskwt provisioned it, and Git may use it to run a program; remove it to allow retirement"
	}
	return ""
}

// setAsideReviewConfig moves a verified config.worktree out of Git's reach just before the
// removal and checks the moved copy again. It returns a restore function for a removal that
// fails, or a reason to hold. A missing file needs nothing set aside.
func setAsideReviewConfig(sc *sweepCtx, dir, rt, admin string) (restore func(), why string) {
	path := filepath.Join(admin, "config.worktree")
	aside := filepath.Join(admin, "assay-config.worktree.retiring")
	if err := os.Rename(path, aside); errors.Is(err, fs.ErrNotExist) {
		return func() {}, ""
	} else if err != nil {
		return nil, "cannot set aside per-worktree configuration before removal"
	}
	sc.forgetTransports()                           // the last check before the removal takes nothing from an earlier one
	restore = func() { _ = os.Rename(aside, path) } // a failed restore leaves the checkout held: its stamp is gone
	if why := reviewConfigFileHold(sc, dir, rt, aside); why != "" {
		restore()
		return nil, why
	}
	return restore, ""
}
